package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runProg(t *testing.T, src, input string) (string, error) {
	t.Helper()
	var out, errw bytes.Buffer
	it, err := Load(src, strings.NewReader(input), &out, &errw, DefaultRAM)
	if err != nil {
		return "", err
	}
	err = it.Run()
	return out.String(), err
}

func expectOut(t *testing.T, src, input, want string) {
	t.Helper()
	got, err := runProg(t, src, input)
	if err != nil {
		t.Fatalf("%q: unexpected %v", src, err)
	}
	if strings.TrimRight(got, "\n") != strings.TrimRight(want, "\n") {
		t.Fatalf("%q:\n got %q\nwant %q", src, got, want)
	}
}

func expectErr(t *testing.T, src, name string) {
	t.Helper()
	_, err := runProg(t, src, "")
	var te TIError
	if !errors.As(err, &te) || te.Name != name {
		t.Fatalf("%q: got %v, want ERR:%s", src, err, name)
	}
}

func TestDisplay(t *testing.T) {
	cases := map[string]string{
		"1/3":             ".3333333333",
		"2^40":            "1.099511628E12",
		"9999999999":      "9999999999",
		"10000000000":     "1E10",
		"-.5":             "-.5",
		".001":            ".001",
		".0001":           "1E-4",
		"-2²":             "-4",
		"2^3^2":           "64",
		"1|E5":            "100000",
		"2ᴇ⁻3":            ".002",
		"{1,2}*3":         "{3 6}",
		"\"AB\"+\"cd\"":   "ABcd",
		"[[1,2][3,4]]":    "[[1 2]\n [3 4]]",
		"5!":              "120",
		"5 nCr 2":         "10",
		"remainder(17,5)": "2",
		"int(-2.5)":       "-3",
		"iPart(-2.5)":     "-2",
		"√(16)":           "4",
		"sqrt(2)²":        "2",
	}
	for src, want := range cases {
		expectOut(t, "Disp "+src, "", want)
	}
}

func TestPrecision14Digits(t *testing.T) {
	// 14 significant digits survive; the 15th does not.
	expectOut(t, "12345678901234→A:Disp A-12345678901233", "", "1")
	expectOut(t, "1+1|E-14→A:Disp A=1", "", "1")
}

func TestImpliedMultiplicationAndClosing(t *testing.T) {
	expectOut(t, "3→A:4→B:Disp 2A,AB,A(B+1),2(3", "", "6\n12\n15\n6")
	expectOut(t, "\"HELLO→Str1:Disp sub(Str1,2,3", "", "ELL")
}

func TestControlFlow(t *testing.T) {
	expectOut(t, "0→S:For(I,1,10):S+I→S:End:Disp S,I", "", "55\n11")
	expectOut(t, "For(I,10,1,-3):Disp I:End", "", "10\n7\n4\n1")
	expectOut(t, "For(I,5,1):Disp I:End:Disp \"X\"", "", "X")
	expectOut(t, "0→K:While K<3:K+1→K:End:Disp K", "", "3")
	expectOut(t, "0→K:Repeat K≥3:K+1→K:End:Disp K", "", "3")
	expectOut(t, "5→A:If A>2:Then:Disp \"BIG\":Else:Disp \"SMALL\":End", "", "BIG")
	expectOut(t, "1→A:If A>2:Then:Disp \"BIG\":Else:Disp \"SMALL\":End", "", "SMALL")
	expectOut(t, "1→A:If A=2:Disp \"NO\":Disp \"YES\"", "", "YES")
	expectOut(t, "0→A:Lbl 1:A+1→A:If A<3:Goto 1:Disp A", "", "3")
	expectOut(t, "0→A:IS>(A,0):Disp \"SKIP\":Disp A", "", "1")
	expectOut(t, "Disp 1:Stop:Disp 2", "", "1")
	expectOut(t, "For(I,1,2):For(J,1,2):If I=J:Then:Disp I:End:End:End", "", "1\n2")
}

func TestListsStringsMatrices(t *testing.T) {
	expectOut(t, "{3,1,2}→L1:{30,10,20}→L2:SortA(L1,L2):Disp L1,L2", "", "{1 2 3}\n{10 20 30}")
	expectOut(t, "{1,2}→L1:5→L1(3):Disp L1,dim(L1)", "", "{1 2 5}\n3")
	expectOut(t, "3→dim(⌊ABC):Disp ⌊ABC", "", "{0 0 0}")
	expectOut(t, "seq(I²,I,1,4)→L1:Disp L1,sum(L1),cumSum(L1),ΔList(L1)", "", "{1 4 9 16}\n30\n{1 5 14 30}\n{3 5 7}")
	expectOut(t, "\"HELLO→Str1:Disp length(Str1),inString(Str1,\"L\"),inString(Str1,\"L\",4),inString(Str1,\"Z\")", "", "5\n3\n4\n0")
	expectOut(t, "Disp expr(\"2+3*4\"),expr(\"{1,2}\")", "", "14\n{1 2}")
	expectOut(t, "{2,3}→dim([B]):Fill(7,[B]):Disp [B](2,3),dim([B])", "", "7\n{2 3}")
}

func TestLimitsAndErrors(t *testing.T) {
	expectErr(t, "1000→dim(L1)", "INVALID DIM")
	expectOut(t, "999→dim(L1):Disp dim(L1)", "", "999")
	expectErr(t, "seq(I,I,1,1000)", "INVALID DIM")
	expectErr(t, "{100,1}→dim([A])", "INVALID DIM")
	expectOut(t, "{99,2}→dim([A]):Disp dim([A])", "", "{99 2}")
	expectErr(t, "{99,99}→dim([A])", "MEMORY") // 88 KB: the dimension is legal, the memory is not
	expectErr(t, "{1,2}→L1:L1(4)", "INVALID DIM")
	expectErr(t, "{1,2}+{1,2,3}", "DIM MISMATCH")
	expectErr(t, "[[1,2]]*[[1,2]]", "DIM MISMATCH")
	expectErr(t, "\"A\"+1", "DATA TYPE")
	expectErr(t, "1/0", "DIVIDE BY 0")
	expectErr(t, "√(-1)", "NONREAL ANS")
	expectErr(t, "10^(100)", "OVERFLOW")
	expectErr(t, "Goto Q", "LABEL")
	expectErr(t, "Disp Str3", "UNDEFINED")
	expectErr(t, "1+", "SYNTAX")
	expectErr(t, "sub(\"ABC\",3,2)", "DOMAIN")
	expectErr(t, "For(I,1,2,0):End", "INCREMENT")
}

func TestMemory(t *testing.T) {
	// Two full lists fit in 24 KB; a third does not.
	expectOut(t, "999→dim(L1):999→dim(L2):Disp 1", "", "1")
	expectErr(t, "999→dim(L1):999→dim(L2):999→dim(L3)", "MEMORY")
	// Deleting frees memory.
	expectOut(t, "999→dim(L1):999→dim(L2):DelVar L1:999→dim(L3):Disp 1", "", "1")
	// Jumping out of a loop with Goto leaks the block stack until memory runs out.
	expectErr(t, "Lbl A:For(I,1,2):Goto A:End", "MEMORY")
	// Strings count: lowercase letters are two-byte tokens.
	if stringBytes("Ab") != 3 {
		t.Fatal("lowercase should cost 2 bytes")
	}
}

func TestInput(t *testing.T) {
	expectOut(t, "Input A:Input Str1:Input L1:Disp A+1,Str1,L1", "41\nhello world\n{1,2}\n", "42\nhello world\n{1 2}")
	expectOut(t, "Prompt A,B:Disp A*B", "6\n7\n", "42")
	expectErr(t, "Input A", "BREAK")
}

// The harness template: the part, then the line count, then the lines.
func TestTemplate(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "languages", "tibasic", "solution.tib"))
	if err != nil {
		t.Skip("template not found")
	}
	expectOut(t, string(src), "1\n3\nline 1\nline 2\nline 3\n", "Received 3 lines of input for part 1")
	expectOut(t, string(src), "2\n12\n"+strings.Repeat("x\n", 12), "Received 12 lines of input for part 2")
}

func TestScreen(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "s.pbm")
	var out bytes.Buffer
	it, err := Load("AxesOff:ClrDraw:Pxl-On(2,3):Line(-10,10,10,10):Text(10,0,\"1\"):Disp pxl-Test(2,3),pxl-Test(5,5)", strings.NewReader(""), &out, &out, DefaultRAM)
	if err != nil {
		t.Fatal(err)
	}
	it.screen.path = path
	if err := it.Run(); err != nil {
		t.Fatal(err)
	}
	if out.String() != "1\n0\n" {
		t.Fatalf("pxl-Test: %q", out.String())
	}
	px, w, h, ok := readPBM(path)
	if !ok || w != 96 || h != 64 {
		t.Fatalf("pbm: ok=%v %dx%d", ok, w, h)
	}
	if !px[2*w+3] || !px[0*w+50] || px[63*w+95] {
		t.Fatal("pixels wrong")
	}
	expectErr(t, "Pxl-On(63,0)", "DOMAIN")
	// Axes are on by default and regenerate when a setting changes.
	it2, _ := Load("ClrDraw:Disp pxl-Test(31,47)", strings.NewReader(""), &out, &out, DefaultRAM)
	out.Reset()
	it2.Run()
	if out.String() != "1\n" {
		t.Fatalf("axes: %q", out.String())
	}
}
