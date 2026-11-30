// tibasic runs TI-83 Plus BASIC programs from text, headless, with the calculator's limits.
//
//	tibasic [-screen out.pbm] [-ram bytes] [-prompts] program.tib < input
//	tibasic -watch out.pbm
package main

import (
	"flag"
	"fmt"
	"os"
)

func main() {
	screen := flag.String("screen", os.Getenv("TIBASIC_SCREEN"), "write the graph screen to this PBM (P1) file as it changes")
	watch := flag.String("watch", "", "render a PBM screen file in the terminal whenever it changes")
	ram := flag.Int("ram", DefaultRAM, "user RAM in bytes")
	prompts := flag.Bool("prompts", false, "print Input/Prompt prompts to stderr")
	flag.Parse()
	if *watch != "" {
		Watch(*watch)
		return
	}
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: tibasic [-screen out.pbm] [-ram bytes] [-prompts] program.tib < input")
		fmt.Fprintln(os.Stderr, "       tibasic -watch out.pbm")
		os.Exit(2)
	}
	src, err := os.ReadFile(flag.Arg(0))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	os.Exit(run(string(src), *screen, *ram, *prompts))
}

func run(src, screen string, ram int, prompts bool) (code int) {
	defer func() {
		if r := recover(); r != nil {
			te, ok := r.(TIError)
			if !ok {
				panic(r)
			}
			fmt.Fprintln(os.Stderr, te.Error())
			code = 1
		}
	}()
	it, err := Load(src, os.Stdin, os.Stdout, os.Stderr, ram)
	if err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		return 1
	}
	it.prompt = prompts
	it.screen.path = screen
	if err := it.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		return 1
	}
	return 0
}
