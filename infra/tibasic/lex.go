package main

import (
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Token kinds.
const (
	TNum    = iota // number literal
	TStr           // string literal
	TReal          // real variable A-Z, θ
	TList          // list name L1-L6 or ⌊NAME
	TStrVar        // Str0-Str9
	TMat           // [A]-[J]
	TWin           // window variable (Xmin...)
	TFunc          // function token that includes its "(" (sub(, dim(, ...)
	TCmd           // command token (Disp, If, For(, ...)
	TOp            // operator (+ - * / ^ = ≠ < > ≤ ≥ and or xor nPr nCr → neg ² ⁻¹ !)
	TPunc          // ( ) , { } [ ]
	TConst         // π e Ans rand getKey
	TLabel         // label text after Lbl/Goto
	TSep           // statement separator (: or newline)
)

type Token struct {
	Kind int
	Text string // canonical text
	Num  float64
	Line int
	Size int // bytes this token would take on the calculator
}

type entry struct {
	form  string
	canon string
	kind  int
	size  int
}

var table []entry

func add(kind, size int, canon string, forms ...string) {
	table = append(table, entry{canon, canon, kind, size})
	for _, f := range forms {
		table = append(table, entry{f, canon, kind, size})
	}
}

func init() {
	// Commands.
	for _, c := range []string{"Disp", "If", "Then", "Else", "End", "While", "Repeat", "Lbl", "Goto",
		"Stop", "Return", "DelVar", "Input", "Prompt", "ClrHome", "ClrDraw", "Pause", "DispGraph",
		"AxesOn", "AxesOff", "Horizontal", "Vertical", "ClrList"} {
		add(TCmd, 1, c)
	}
	for _, c := range []string{"For(", "Output(", "Pxl-On(", "Pxl-Off(", "Pxl-Change(", "Pt-On(", "Pt-Off(",
		"Pt-Change(", "Line(", "Text(", "SortA(", "SortD(", "Fill(", "IS>(", "DS<("} {
		add(TCmd, 1, c)
	}
	// Functions (one byte unless noted).
	for _, f := range []string{"dim(", "abs(", "int(", "iPart(", "fPart(", "round(", "not(", "min(", "max(",
		"sum(", "prod(", "seq(", "mean(", "median(", "cumSum(", "augment(", "randInt(", "log(", "ln(",
		"sin(", "cos(", "tan(", "pxl-Test("} {
		add(TFunc, 1, f)
	}
	for _, f := range []string{"sub(", "inString(", "length(", "expr(", "remainder(", "gcd(", "lcm("} {
		add(TFunc, 2, f)
	}
	add(TFunc, 1, "√(", "sqrt(")
	add(TFunc, 1, "e^(")
	add(TFunc, 1, "10^(")
	add(TFunc, 2, "ΔList(", "deltaList(")
	// Constants.
	add(TConst, 1, "Ans")
	add(TConst, 1, "π", "pi")
	add(TConst, 1, "e")
	add(TConst, 1, "rand")
	add(TConst, 2, "getKey")
	// Window variables.
	for _, w := range []string{"Xmin", "Xmax", "Ymin", "Ymax"} {
		add(TWin, 2, w)
	}
	// Variables.
	add(TReal, 1, "θ", "theta")
	for i := 0; i < 10; i++ {
		add(TStrVar, 2, "Str"+strconv.Itoa(i))
	}
	subs := []string{"₁", "₂", "₃", "₄", "₅", "₆"}
	for i := 1; i <= 6; i++ {
		add(TList, 2, "L"+strconv.Itoa(i), "L"+subs[i-1])
	}
	for c := 'A'; c <= 'J'; c++ {
		add(TMat, 2, "["+string(c)+"]")
	}
	// Operators.
	add(TOp, 1, "→", "->")
	add(TOp, 1, "≤", "<=")
	add(TOp, 1, "≥", ">=")
	add(TOp, 1, "≠", "!=")
	for _, o := range []string{"=", "<", ">", "+", "-", "*", "/", "^", "²", "!"} {
		add(TOp, 1, o)
	}
	add(TOp, 1, "/", "÷")
	add(TOp, 1, "*", "×")
	add(TOp, 1, "⁻¹")
	add(TOp, 1, "neg", "⁻", "~")
	add(TOp, 1, "and")
	add(TOp, 1, "or")
	add(TOp, 1, "xor")
	add(TOp, 1, "nPr")
	add(TOp, 1, "nCr")
	for _, p := range []string{"(", ")", ",", "{", "}", "[", "]"} {
		add(TPunc, 1, p)
	}
	sort.SliceStable(table, func(i, j int) bool { return len(table[i].form) > len(table[j].form) })
}

func isUpper(r rune) bool { return r >= 'A' && r <= 'Z' }
func isDigit(r rune) bool { return r >= '0' && r <= '9' }

// stringBytes is how many bytes a string takes on the calculator: lowercase letters are two-byte tokens.
func stringBytes(s string) int {
	n := 0
	for _, r := range s {
		if r >= 'a' && r <= 'z' {
			n += 2
		} else {
			n++
		}
	}
	return n
}

// Lex turns program text into tokens. Errors are ERR:SYNTAX.
func Lex(src string) []Token {
	var toks []Token
	line := 1
	i := 0
	emit := func(t Token) { t.Line = line; toks = append(toks, t) }
	for i < len(src) {
		r, w := utf8.DecodeRuneInString(src[i:])
		switch {
		case r == '\n':
			emit(Token{Kind: TSep, Text: "\n", Size: 1})
			line++
			i += w
			continue
		case r == ':':
			emit(Token{Kind: TSep, Text: ":", Size: 1})
			i += w
			continue
		case r == ' ' || r == '\t' || r == '\r':
			i += w
			continue
		case r == '"':
			// String: ends at ", →, ->, or end of line.
			j := i + 1
			for j < len(src) {
				if src[j] == '"' || src[j] == '\n' || strings.HasPrefix(src[j:], "→") || strings.HasPrefix(src[j:], "->") {
					break
				}
				j++
			}
			s := src[i+1 : j]
			size := 1 + stringBytes(s)
			if j < len(src) && src[j] == '"' {
				j++
				size++
			}
			emit(Token{Kind: TStr, Text: s, Size: size})
			i = j
			continue
		case isDigit(r) || r == '.' || strings.HasPrefix(src[i:], "ᴇ") || strings.HasPrefix(src[i:], "|E"):
			if n, j, ok := lexNumber(src, i); ok {
				emit(Token{Kind: TNum, Num: n, Text: src[i:j], Size: j - i})
				i = j
				continue
			}
			panic(errAt("SYNTAX", line))
		case strings.HasPrefix(src[i:], "⌊") || strings.HasPrefix(src[i:], "|L"):
			j := i + len("⌊")
			if strings.HasPrefix(src[i:], "|L") {
				j = i + 2
			}
			k := j
			for k < len(src) && k-j < 5 {
				c := rune(src[k])
				if isUpper(c) || (k > j && isDigit(c)) {
					k++
					continue
				}
				if strings.HasPrefix(src[k:], "θ") {
					k += len("θ")
					continue
				}
				break
			}
			if k == j {
				panic(errAt("SYNTAX", line))
			}
			emit(Token{Kind: TList, Text: "⌊" + src[j:k], Size: 1 + (k - j)})
			i = k
			continue
		}
		matched := false
		for _, e := range table {
			if strings.HasPrefix(src[i:], e.form) {
				emit(Token{Kind: e.kind, Text: e.canon, Size: e.size})
				i += len(e.form)
				matched = true
				if e.kind == TCmd && (e.canon == "Lbl" || e.canon == "Goto") {
					j := i
					for j < len(src) && src[j] != ':' && src[j] != '\n' {
						j++
					}
					lbl := strings.TrimSpace(src[i:j])
					emit(Token{Kind: TLabel, Text: lbl, Size: len(lbl)})
					i = j
				}
				break
			}
		}
		if matched {
			continue
		}
		if isUpper(r) {
			emit(Token{Kind: TReal, Text: string(r), Size: 1})
			i += w
			continue
		}
		panic(errAt("SYNTAX", line))
	}
	return toks
}

func lexNumber(src string, i int) (float64, int, bool) {
	j := i
	mant := ""
	for j < len(src) && (isDigit(rune(src[j])) || src[j] == '.') {
		mant += string(src[j])
		j++
	}
	if strings.Count(mant, ".") > 1 {
		return 0, j, false
	}
	exp := ""
	if strings.HasPrefix(src[j:], "ᴇ") || strings.HasPrefix(src[j:], "|E") {
		if strings.HasPrefix(src[j:], "ᴇ") {
			j += len("ᴇ")
		} else {
			j += 2
		}
		if strings.HasPrefix(src[j:], "⁻") {
			exp = "-"
			j += len("⁻")
		} else if j < len(src) && (src[j] == '-' || src[j] == '~') {
			exp = "-"
			j++
		}
		k := j
		for j < len(src) && isDigit(rune(src[j])) {
			j++
		}
		if j == k {
			return 0, j, false
		}
		exp += src[k:j]
	}
	if mant == "" {
		mant = "1"
	}
	if mant == "." {
		return 0, j, false
	}
	s := mant
	if exp != "" {
		s += "e" + exp
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, j, false
	}
	return v, j, true
}
