use crate::store;
use crate::utils;
use regex::Regex;
use reqwest::blocking::Client;
use std::collections::HashMap;
use std::env;
use std::io::Read;
use std::process::{exit, Command, Stdio};
use std::sync::{Arc, atomic::{AtomicBool, Ordering}};

/// Detect the nix system string for the current host
fn detect_nix_system() -> Option<String> {
    let os = std::env::consts::OS;
    let arch = std::env::consts::ARCH;

    let nix_arch = match arch {
        "x86_64" => "x86_64",
        "aarch64" => "aarch64",
        _ => return None,
    };

    let nix_os = match os {
        "linux" => "linux",
        "macos" => "darwin",
        _ => return None,
    };

    Some(format!("{}-{}", nix_arch, nix_os))
}

/// Check if nix command is available on the host
fn has_nix() -> bool {
    Command::new("nix")
        .arg("--version")
        .stdout(Stdio::null())
        .stderr(Stdio::null())
        .status()
        .map(|s| s.success())
        .unwrap_or(false)
}

/// Check if a language requires x86 (via force_x86 flag in langMeta)
fn lang_requires_x86(lang: &str, nix_system: &str, infra_path: &std::path::Path) -> bool {
    let output = Command::new("nix")
        .arg("eval")
        .arg("--json")
        .arg(format!("{}#langMeta.{}.{}.force_x86", infra_path.display(), nix_system, lang))
        .output();

    match output {
        Ok(out) if out.status.success() => {
            String::from_utf8_lossy(&out.stdout).trim() == "true"
        }
        _ => false, // If we can't check, assume it doesn't require x86
    }
}

pub fn run(example_name: Option<String>, part: Option<usize>, confirmation: Option<bool>) {
    let mut context = RunContext::new(example_name, part, confirmation);

    context.execute_solution();

    // Skip all post-processing if flagged
    if context.skip_prompts {
        if context.result.is_none() {
            println!("\x1b[33m⏭ No output - skipping verification.\x1b[0m");
        } else {
            println!("\x1b[33m⏭ Skipping verification.\x1b[0m");
        }
        return;
    }

    if context.check_solution().is_none() {
        if context.submit_solution() {
            context.save_solution();
        }
    }
}

struct Settings {
    year: usize,
    day: usize,
    language: String,
    problem_path: String,
    solution_path: String,
    example_name: String,
    part: usize,
    confirmation: Option<bool>,
}

struct RunContext {
    settings: Settings,
    result: Option<String>,
    skip_prompts: bool,
}

impl RunContext {
    fn new(example_name: Option<String>, part: Option<usize>, confirmation: Option<bool>) -> Self {
        let (year, day, lang) = utils::resolve_aoc_settings(None, None, None);
        RunContext {
            settings: Settings {
                year,
                day,
                language: lang.clone(),
                problem_path: format!("./{}/{:02}/inputs", year, day),
                solution_path: format!("./{}/{:02}/{}", year, day, lang),
                example_name: example_name.unwrap_or("input".to_string()),
                part: part.unwrap_or(1),
                confirmation,
            },
            result: None,
            skip_prompts: false,
        }
    }

    fn execute_solution(&mut self) {
        let current_dir = env::current_dir().expect("Failed to get current dir");
        let infra_path = current_dir.join("infra");

        // Determine execution strategy: use native nix if available and not force_x86
        let nix_system = detect_nix_system();
        let use_native = if let Some(ref system) = nix_system {
            has_nix() && !lang_requires_x86(&self.settings.language, system, &infra_path)
        } else {
            false
        };

        let output = if use_native {
            let nix_system = nix_system.unwrap();
            match self.execute_native(&infra_path, &nix_system) {
                Ok(out) => out,
                Err(e) => {
                    eprintln!("Native nix execution failed: {}", e);
                    exit(1);
                }
            }
        } else {
            self.execute_docker(&infra_path)
        };

        self.process_output(&output);
    }

    /// Execute solution using native nix on the host.
    /// Returns Ok(output) on success (including solution failures - those are valid results).
    /// Returns Err only for infrastructure failures (nix not working, shell won't build).
    fn execute_native(&self, infra_path: &std::path::Path, nix_system: &str) -> Result<String, String> {
        let current_dir = env::current_dir().expect("Failed to get current dir");
        let input_path = current_dir
            .join(&self.settings.problem_path)
            .join(format!("{}.txt", &self.settings.example_name));
        let solution_path = current_dir.join(&self.settings.solution_path);

        // Get the run command from langMeta
        let run_cmd_output = Command::new("nix")
            .arg("eval")
            .arg("--raw")
            .arg(format!("{}#langMeta.{}.{}.run", infra_path.display(), nix_system, &self.settings.language))
            .output()
            .map_err(|e| format!("Failed to get run command: {}", e))?;

        if !run_cmd_output.status.success() {
            return Err(format!("Failed to evaluate langMeta: {}",
                String::from_utf8_lossy(&run_cmd_output.stderr)));
        }

        let run_script = String::from_utf8_lossy(&run_cmd_output.stdout);

        // Create temp file for script output (for answer extraction)
        let script_output = tempfile::NamedTempFile::new()
            .map_err(|e| format!("Failed to create temp file: {}", e))?;
        let script_output_path = script_output.path().to_path_buf();
        // Holds the inner command on Linux; kept alive until the run finishes.
        let inner_script = tempfile::NamedTempFile::new()
            .map_err(|e| format!("Failed to create temp file: {}", e))?;

        // Build command that uses script to capture output while streaming
        // The inner command runs the solution; script captures everything
        let inner_command = format!(
            r#"set -euo pipefail
input_file={}
part={}
{}"#,
            input_path.display(),
            self.settings.part,
            run_script
        );

        // Use script to capture output while streaming to terminal
        // macOS: script [-q] file command...
        // Linux: script [-q] [-c command] file
        let full_command = if cfg!(target_os = "macos") {
            format!(
                "script -q {} nix develop {}#{} --command sh -c {}",
                script_output_path.display(),
                infra_path.display(),
                &self.settings.language,
                shell_escape::escape(inner_command.into()),
            )
        } else {
            // util-linux script takes the command as a single -c string, which
            // it hands to $SHELL. Nesting an escaped `sh -c` inside that string
            // breaks any run command with its own quotes or pipes, so write the
            // inner command to a file and escape each piece exactly once.
            std::fs::write(inner_script.path(), &inner_command)
                .map_err(|e| format!("Failed to write inner script: {}", e))?;
            linux_script_command(
                &infra_path.display().to_string(),
                &self.settings.language,
                &inner_script.path().display().to_string(),
                &script_output_path.display().to_string(),
            )
        };

        // Set up SIGINT handler
        let interrupted = Arc::new(AtomicBool::new(false));
        let interrupted_clone = interrupted.clone();
        let _ = ctrlc::set_handler(move || {
            interrupted_clone.store(true, Ordering::SeqCst);
        });

        // Execute - use status() to inherit stdio for streaming
        let status = Command::new("sh")
            .arg("-c")
            .arg(&full_command)
            .current_dir(&solution_path)
            .status()
            .map_err(|e| format!("Failed to execute: {}", e))?;

        if interrupted.load(Ordering::SeqCst) {
            eprintln!("\nInterrupted.");
            exit(130);
        }

        // Read the captured output for answer extraction
        let mut full_output = String::new();
        std::fs::File::open(&script_output_path)
            .and_then(|mut f| f.read_to_string(&mut full_output))
            .map_err(|e| format!("Failed to read script output: {}", e))?;

        // Check if this was an infra failure vs solution failure
        // If output contains "error: building" or similar nix errors, it's infra
        if !status.success() {
            let is_nix_error = full_output.contains("error: builder for")
                || full_output.contains("error: building")
                || full_output.contains("error: attribute")
                || full_output.contains("error: flake");

            if is_nix_error {
                return Err(format!("nix build failed"));
            }
            // Otherwise it's a solution failure - that's fine, we got output
        }

        Ok(full_output)
    }

    fn execute_docker(&self, infra_path: &std::path::Path) -> String {
        let full_command = format!(
            r#"
            run=$(mktemp)
            echo 'set -euo pipefail' > "$run"
            echo 'printf "\033[F\n"' >> "$run"
            echo 'input_file=/problem/{example}.txt' >> "$run"
            echo 'part={part}' >> "$run"
            nix eval --raw /infra#langMeta.x86_64-linux.{lang}.run >> "$run"
            script -q -e -c "nix develop /infra#{lang} --command sh $run" /script_output
            "#,
            lang = self.settings.language,
            example = self.settings.example_name,
            part = self.settings.part,
        );

        // Create temp file for script output
        let script_output = tempfile::NamedTempFile::new().expect("failed to create temp file");
        let script_output_path = script_output
            .path()
            .to_str()
            .expect("failed to generate temp path");

        // Generate a unique container name for cleanup
        let container_name = format!("aoc-run-{}", std::process::id());

        // Set up SIGINT handler to kill the container
        let container_name_clone = container_name.clone();
        let interrupted = Arc::new(AtomicBool::new(false));
        let interrupted_clone = interrupted.clone();
        let _ = ctrlc::set_handler(move || {
            interrupted_clone.store(true, Ordering::SeqCst);
            let _ = Command::new("docker")
                .args(&["kill", &container_name_clone])
                .stdout(Stdio::null())
                .stderr(Stdio::null())
                .status();
        });

        let status = Command::new("docker")
            .args(&["run", "--rm", "-t"])
            .args(&["--name", &container_name])
            .args(&["--platform", "linux/amd64"])
            .args(&["-v", "aoc-nix:/nix"])
            .arg("-v")
            .arg(format!("{}:/infra/", infra_path.display()))
            .arg("-v")
            .arg(format!("{}:/problem", &self.settings.problem_path))
            .arg("-v")
            .arg(format!("{}:/code", &self.settings.solution_path))
            .arg("-v")
            .arg(format!("{}:/script_output", script_output_path))
            .arg("aoc-nix-image")
            .args(&["sh", "-c", &full_command])
            .status()
            .expect("Failed to execute Docker container");

        // If we were interrupted, exit cleanly
        if interrupted.load(Ordering::SeqCst) {
            eprintln!("\nInterrupted.");
            exit(130);
        }

        if !status.success() {
            eprintln!(
                "Docker run failed with exit code {}",
                status.code().unwrap_or(-1)
            );
            exit(1);
        }

        // Read full script output
        let mut script_file = script_output.into_file();
        let mut full_output = String::new();
        script_file
            .read_to_string(&mut full_output)
            .expect("Failed to read script output");

        full_output
    }

    fn process_output(&mut self, full_output: &str) {
        // Check for skip directive
        if full_output.contains("!aoc skip") {
            self.skip_prompts = true;
        }

        // Strip ANSI escape sequences and control characters for answer extraction
        // Replace escape sequences that do cursor movement/erase with newlines
        // to preserve line boundaries, then strip remaining control chars
        let erase_regex = Regex::new(r"\x1b\[K").unwrap();  // Erase to end of line
        let with_newlines = erase_regex.replace_all(full_output, "\n");
        let ansi_regex = Regex::new(r"\x1b\[[0-9;]*[a-zA-Z]|\x1b\].*?\x07|\r|\x08|\^D").unwrap();
        let clean_output = ansi_regex.replace_all(&with_newlines, "");

        // Extract answer as last non-empty line, filtering out:
        // - empty lines
        // - script command metadata lines
        // - nix evaluating derivation lines
        // - nix warning/copying lines
        let filtered_lines: Vec<_> = clean_output
            .lines()
            .filter(|line| {
                let trimmed = line.trim();
                !trimmed.is_empty()
                    && !trimmed.starts_with("Script started on")
                    && !trimmed.starts_with("Script done on")
                    && !trimmed.starts_with("evaluating derivation")
                    && !trimmed.starts_with("warning:")
                    && !trimmed.starts_with("copying")
                    && !trimmed.contains("/1 built")
            })
            .collect();
        let answer = filtered_lines.last().map(|s| s.trim().to_string());

        match answer {
            Some(ans) => self.result = Some(ans),
            None => {
                // No non-empty lines - skip processing
                self.skip_prompts = true;
            }
        }
    }

    fn check_solution(&mut self) -> Option<bool> {
        let result = store::is_correct_answer(
            self.settings.year as u16,
            self.settings.day as u8,
            &self.settings.example_name,
            self.settings.part as u8,
            self.result.as_ref().unwrap(),
        )?;

        if result {
            println!("\x1b[32m✅ Correct answer!\x1b[0m\n")
        } else {
            println!("\x1b[31m❌ Incorrect answer.\x1b[0m\n")
        }

        Some(result)
    }

    fn submit_solution(&mut self) -> bool {
        if &self.settings.example_name != "input" {
            return true;
        }
        let confirmation = self
            .settings
            .confirmation
            .unwrap_or_else(|| utils::confirm("Do you want to submit this answer?"));
        if !confirmation {
            return false;
        }

        let aoc_session = match env::var("AOC_SESSION") {
            Ok(session) => session,
            Err(_) => {
                eprintln!("AOC_SESSION environment variable not set");
                exit(1);
            }
        };

        let client = Client::new();
        let mut data = HashMap::new();
        data.insert("level", self.settings.part.to_string());
        data.insert("answer", self.result.as_ref().unwrap().to_string());

        let url = format!(
            "https://adventofcode.com/{}/day/{}/answer",
            &self.settings.year, &self.settings.day
        );
        let response = client
            .post(&url)
            .header("Cookie", format!("session={}", aoc_session))
            .form(&data)
            .send()
            .unwrap_or_else(|e| {
                eprintln!("Error submitting answer: {}", e);
                exit(1);
            });

        if !response.status().is_success() {
            eprintln!("Failed to submit answer: {}", response.status());
            exit(1);
        }

        let text = response.text().unwrap();
        if text.contains("That's the right answer!") {
            println!("\x1b[32m✅ Correct answer submitted!\x1b[0m");
            return true;
        }

        if text.contains("your answer is too high") {
            println!("\x1b[31m⬇️  Answer is too high.\x1b[0m");
        } else if text.contains("your answer is too low") {
            println!("\x1b[31m⬆️  Answer is too low.\x1b[0m");
        } else if text.contains("That's not the right answer") {
            println!("\x1b[31m❌ Incorrect answer submitted.\x1b[0m");
        } else if text.contains("You gave an answer too recently") {
            let re = Regex::new(r"You have ([^l]+) left to wait").unwrap();
            let wait = re
                .captures(&text)
                .and_then(|caps| caps.get(1).map(|m| m.as_str().trim().to_string()));
            println!(
                "\x1b[33m⏱ Please wait {} before submitting another answer.\x1b[0m",
                wait.unwrap_or("a while".to_string())
            );
        } else if text.contains("You don't seem to be solving the right level") {
            println!("\x1b[33m⚠️  You don't seem to be solving the right level.\x1b[0m");
        } else {
            println!("\x1b[33m⚠️  Unexpected response:\x1b[0m\n{}", text);
        }

        return false;
    }

    fn save_solution(&mut self) {
        let confirmation = self
            .settings
            .confirmation
            .unwrap_or_else(|| utils::confirm("Do you want to save this solution?"));
        if !confirmation {
            return;
        }

        crate::commands::save::run(
            Some(self.settings.example_name.clone()),
            Some(self.settings.part),
            self.result.as_ref().unwrap().to_string(),
        );
    }
}

/// The Linux (util-linux) `script` invocation for a native run. `script -c`
/// takes one command string, so the inner run command lives in a file and
/// every interpolated piece is shell-escaped exactly once.
fn linux_script_command(infra: &str, language: &str, inner_script: &str, output: &str) -> String {
    let esc = |s: &str| shell_escape::escape(s.to_string().into()).into_owned();
    let inner = format!(
        "nix develop {} --command sh {}",
        esc(&format!("{}#{}", infra, language)),
        esc(inner_script),
    );
    format!("script -q -e -c {} {}", esc(&inner), esc(output))
}

#[cfg(test)]
mod tests {
    use super::linux_script_command;
    use std::process::Command;

    #[test]
    fn linux_script_command_survives_pipes_and_quotes() {
        // A pipe-style run command like befunge/intercal/tibasic, with quotes.
        let dir = tempfile::tempdir().unwrap();
        let inner = dir.path().join("inner.sh");
        std::fs::write(
            &inner,
            "set -eu\ninput_file=/dev/null\npart=2\n(echo \"$part\"; printf 'a b\\nc\\n') | wc -l | sed 's/ //g'\n",
        )
        .unwrap();
        let cmd = linux_script_command(
            "/some/infra path",
            "befunge",
            &inner.display().to_string(),
            "/tmp/out",
        );
        // Swap the nix layer for a stub that just runs what follows --command,
        // proving the outer string parses back into the intended argv.
        let stub = cmd
            .replacen("script -q -e -c ", "", 1)
            .rsplit_once(' ')
            .unwrap()
            .0
            .to_string();
        let out = Command::new("sh")
            .arg("-c")
            .arg(format!(
                "nix() {{ shift 2; [ \"$1\" = --command ] && shift; \"$@\"; }}; eval {}",
                stub
            ))
            .output()
            .unwrap();
        assert!(out.status.success(), "stderr: {}", String::from_utf8_lossy(&out.stderr));
        assert_eq!(String::from_utf8_lossy(&out.stdout).trim(), "3");
    }
}
