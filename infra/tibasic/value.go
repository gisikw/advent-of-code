package main

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"math/rand"
	"sort"
	"strconv"
	"strings"
)

// TIError is a calculator error such as ERR:DIM MISMATCH.
type TIError struct {
	Name string
	Line int
	Note string
}

func (e TIError) Error() string {
	s := "ERR:" + e.Name
	if e.Line > 0 {
		s += fmt.Sprintf(" (line %d)", e.Line)
	}
	if e.Note != "" {
		s += ": " + e.Note
	}
	return s
}

func errAt(name string, line int) TIError { return TIError{Name: name, Line: line} }
func fail(name string)                    { panic(TIError{Name: name}) }

// Values: float64 (real), []float64 (list), string, *Matrix.
type Matrix struct {
	R, C int
	D    []float64
}

func (m *Matrix) at(i, j int) float64 { return m.D[i*m.C+j] }

// Limits of a TI-83 Plus.
const (
	MaxListDim  = 999
	MaxMatDim   = 99
	DefaultRAM  = 24276 // free RAM after a reset, in bytes
	RealVarCost = 15
	FrameCost   = 9 // approximate cost of an open If-Then/For/While/Repeat block on the parser stack
)

type frame struct {
	kind  string // if, for, while, repeat
	start int    // statement index of the opener
	end   float64
	step  float64
	vr    string
}

type Interp struct {
	prog   []*Stmt
	pc     int
	line   int
	reals  map[string]float64
	lists  map[string][]float64
	strs   map[string]string
	mats   map[string]*Matrix
	win    map[string]float64
	ans    interface{}
	costs  map[string]int
	used   int
	ram    int
	stack  []frame
	labels map[string]int
	ends   map[int]int
	elses  map[int]int
	in     *bufio.Reader
	out    *bufio.Writer
	errw   io.Writer
	prompt bool
	screen *Screen
	rng    *rand.Rand
}

func NewInterp(prog []*Stmt, progSize int, in io.Reader, out, errw io.Writer, ram int) *Interp {
	it := &Interp{
		prog: prog, reals: map[string]float64{}, lists: map[string][]float64{}, strs: map[string]string{},
		mats: map[string]*Matrix{}, win: map[string]float64{"Xmin": -10, "Xmax": 10, "Ymin": -10, "Ymax": 10},
		costs: map[string]int{}, ram: ram, labels: map[string]int{}, ends: map[int]int{}, elses: map[int]int{},
		in: bufio.NewReader(in), out: bufio.NewWriter(out), errw: errw, ans: 0.0,
		rng: rand.New(rand.NewSource(0)),
	}
	for i := 1; i <= 6; i++ {
		it.lists["L"+strconv.Itoa(i)] = []float64{}
	}
	it.screen = NewScreen(it)
	it.charge("prgm", 12+progSize)
	for i, s := range prog {
		if s.Cmd == "Lbl" {
			if _, ok := it.labels[s.Label]; !ok {
				it.labels[s.Label] = i
			}
		}
	}
	return it
}

// charge sets the memory cost of a named object, failing with ERR:MEMORY if it doesn't fit.
func (it *Interp) charge(name string, cost int) {
	delta := cost - it.costs[name]
	if delta > 0 && it.used+delta > it.ram {
		fail("MEMORY")
	}
	it.used += delta
	if cost == 0 {
		delete(it.costs, name)
	} else {
		it.costs[name] = cost
	}
}

func listCost(name string, n int) int {
	if strings.HasPrefix(name, "⌊") {
		return 12 + len(name) - len("⌊") + 9*n
	}
	return 9 * n // L1-L6 exist from reset; only their elements count
}

func (it *Interp) setReal(name string, v float64) {
	if _, ok := it.reals[name]; !ok {
		it.charge("real:"+name, RealVarCost)
	}
	it.reals[name] = v
}

func (it *Interp) setList(name string, l []float64) {
	if len(l) > MaxListDim {
		fail("INVALID DIM")
	}
	it.charge("list:"+name, listCost(name, len(l)))
	it.lists[name] = l
}

func (it *Interp) setStr(name, s string) {
	it.charge("str:"+name, 12+stringBytes(s))
	it.strs[name] = s
}

func (it *Interp) setMat(name string, m *Matrix) {
	if m.R < 1 || m.C < 1 || m.R > MaxMatDim || m.C > MaxMatDim {
		fail("INVALID DIM")
	}
	it.charge("mat:"+name, 12+9*m.R*m.C)
	it.mats[name] = m
}

func (it *Interp) getList(name string) []float64 {
	l, ok := it.lists[name]
	if !ok {
		fail("UNDEFINED")
	}
	return l
}

// ---- numbers ----

// fix rounds to the calculator's 14 significant digits and checks the range.
func fix(x float64) float64 {
	if math.IsNaN(x) {
		fail("DOMAIN")
	}
	if math.IsInf(x, 0) || math.Abs(x) >= 1e100 {
		fail("OVERFLOW")
	}
	if math.Abs(x) < 1e-99 {
		return 0
	}
	if x == math.Trunc(x) && math.Abs(x) < 1e14 {
		return x
	}
	v, _ := strconv.ParseFloat(strconv.FormatFloat(x, 'g', 14, 64), 64)
	return v
}

// FormatReal formats like the home screen in Normal/Float mode: 10 significant digits.
func FormatReal(x float64) string {
	if x == 0 {
		return "0"
	}
	es := strconv.FormatFloat(x, 'e', 9, 64)
	k := strings.IndexByte(es, 'e')
	mant, exp := es[:k], es[k+1:]
	e, _ := strconv.Atoi(exp)
	if e >= 10 || e < -3 {
		if strings.Contains(mant, ".") {
			mant = strings.TrimRight(strings.TrimRight(mant, "0"), ".")
		}
		return mant + "E" + strconv.Itoa(e)
	}
	dec := 9 - e
	if dec < 0 {
		dec = 0
	}
	s := strconv.FormatFloat(x, 'f', dec, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	if strings.HasPrefix(s, "0.") {
		s = s[1:]
	} else if strings.HasPrefix(s, "-0.") {
		s = "-" + s[2:]
	}
	return s
}

func Format(v interface{}) string {
	switch x := v.(type) {
	case float64:
		return FormatReal(x)
	case string:
		return x
	case []float64:
		parts := make([]string, len(x))
		for i, n := range x {
			parts[i] = FormatReal(n)
		}
		return "{" + strings.Join(parts, " ") + "}"
	case *Matrix:
		var b strings.Builder
		for i := 0; i < x.R; i++ {
			if i == 0 {
				b.WriteString("[[")
			} else {
				b.WriteString("\n [")
			}
			for j := 0; j < x.C; j++ {
				if j > 0 {
					b.WriteString(" ")
				}
				b.WriteString(FormatReal(x.at(i, j)))
			}
			b.WriteString("]")
		}
		b.WriteString("]")
		return b.String()
	}
	return "?"
}

func real(v interface{}) float64 {
	x, ok := v.(float64)
	if !ok {
		fail("DATA TYPE")
	}
	return x
}

func isInt(x float64) bool { return x == math.Trunc(x) }

func intArg(v interface{}) int {
	x := real(v)
	if !isInt(x) {
		fail("DOMAIN")
	}
	return int(x)
}

func boolf(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

// ---- evaluation ----

func (it *Interp) eval(e Expr) interface{} {
	switch x := e.(type) {
	case NumLit:
		return x.V
	case StrLit:
		return x.S
	case RealRef:
		return it.reals[x.Name]
	case WinRef:
		return it.win[x.Name]
	case StrRef:
		s, ok := it.strs[x.Name]
		if !ok {
			fail("UNDEFINED")
		}
		return s
	case ListRef:
		return it.getList(x.Name)
	case MatRef:
		m, ok := it.mats[x.Name]
		if !ok {
			fail("UNDEFINED")
		}
		return m
	case ConstE:
		switch x.Name {
		case "Ans":
			return it.ans
		case "π":
			return math.Pi
		case "e":
			return math.E
		case "rand":
			return fix(it.rng.Float64())
		case "getKey":
			return 0.0
		}
	case ListLit:
		l := make([]float64, 0, len(x.Items))
		for _, item := range x.Items {
			l = append(l, real(it.eval(item)))
		}
		if len(l) > MaxListDim {
			fail("INVALID DIM")
		}
		return l
	case MatLit:
		m := &Matrix{R: len(x.Rows), C: len(x.Rows[0])}
		for _, row := range x.Rows {
			if len(row) != m.C {
				fail("INVALID DIM")
			}
			for _, item := range row {
				m.D = append(m.D, real(it.eval(item)))
			}
		}
		if m.R > MaxMatDim || m.C > MaxMatDim {
			fail("INVALID DIM")
		}
		return m
	case IndexE:
		switch b := x.Base.(type) {
		case ListRef:
			l := it.getList(b.Name)
			i := intArg(it.eval(x.Args[0]))
			if i < 1 || i > len(l) {
				fail("INVALID DIM")
			}
			return l[i-1]
		case MatRef:
			m := it.eval(b).(*Matrix)
			i, j := intArg(it.eval(x.Args[0])), intArg(it.eval(x.Args[1]))
			if i < 1 || j < 1 || i > m.R || j > m.C {
				fail("INVALID DIM")
			}
			return m.at(i-1, j-1)
		}
	case UnaryE:
		return mapReal(it.eval(x.X), func(a float64) float64 { return -a })
	case PostE:
		v := it.eval(x.X)
		switch x.Op {
		case "²":
			if m, ok := v.(*Matrix); ok {
				return matMul(m, m)
			}
			return mapReal(v, func(a float64) float64 { return fix(a * a) })
		case "⁻¹":
			return mapReal(v, func(a float64) float64 {
				if a == 0 {
					fail("DIVIDE BY 0")
				}
				return fix(1 / a)
			})
		case "!":
			return mapReal(v, factorial)
		}
	case BinE:
		if x.Op == "and" || x.Op == "or" || x.Op == "xor" {
			return binary(x.Op, it.eval(x.L), it.eval(x.R))
		}
		return binary(x.Op, it.eval(x.L), it.eval(x.R))
	case CallE:
		return it.call(x)
	}
	fail("SYNTAX")
	return nil
}

func factorial(a float64) float64 {
	if a < 0 || !isInt(a) || a > 69 {
		if a > 69 && isInt(a) {
			fail("OVERFLOW")
		}
		fail("DOMAIN")
	}
	r := 1.0
	for i := 2.0; i <= a; i++ {
		r *= i
	}
	return fix(r)
}

func mapReal(v interface{}, f func(float64) float64) interface{} {
	switch x := v.(type) {
	case float64:
		return f(x)
	case []float64:
		out := make([]float64, len(x))
		for i, a := range x {
			out[i] = f(a)
		}
		return out
	case *Matrix:
		m := &Matrix{R: x.R, C: x.C, D: make([]float64, len(x.D))}
		for i, a := range x.D {
			m.D[i] = f(a)
		}
		return m
	}
	fail("DATA TYPE")
	return nil
}

func zip(a, b interface{}, f func(x, y float64) float64) interface{} {
	switch x := a.(type) {
	case float64:
		switch y := b.(type) {
		case float64:
			return f(x, y)
		case []float64:
			out := make([]float64, len(y))
			for i := range y {
				out[i] = f(x, y[i])
			}
			return out
		}
	case []float64:
		switch y := b.(type) {
		case float64:
			out := make([]float64, len(x))
			for i := range x {
				out[i] = f(x[i], y)
			}
			return out
		case []float64:
			if len(x) != len(y) {
				fail("DIM MISMATCH")
			}
			out := make([]float64, len(x))
			for i := range x {
				out[i] = f(x[i], y[i])
			}
			return out
		}
	}
	fail("DATA TYPE")
	return nil
}

func arith(op string, a, b float64) float64 {
	switch op {
	case "+":
		return fix(a + b)
	case "-":
		return fix(a - b)
	case "*":
		return fix(a * b)
	case "/":
		if b == 0 {
			fail("DIVIDE BY 0")
		}
		return fix(a / b)
	case "^":
		if a == 0 && b == 0 {
			fail("DOMAIN")
		}
		if a < 0 && !isInt(b) {
			fail("NONREAL ANS")
		}
		if a == 0 && b < 0 {
			fail("DIVIDE BY 0")
		}
		return fix(math.Pow(a, b))
	case "=":
		return boolf(a == b)
	case "≠":
		return boolf(a != b)
	case "<":
		return boolf(a < b)
	case ">":
		return boolf(a > b)
	case "≤":
		return boolf(a <= b)
	case "≥":
		return boolf(a >= b)
	case "and":
		return boolf(a != 0 && b != 0)
	case "or":
		return boolf(a != 0 || b != 0)
	case "xor":
		return boolf((a != 0) != (b != 0))
	case "nPr", "nCr":
		if a < 0 || b < 0 || !isInt(a) || !isInt(b) {
			fail("DOMAIN")
		}
		if b > a {
			return 0
		}
		r := 1.0
		for i := 0.0; i < b; i++ {
			r *= a - i
			if op == "nCr" {
				r /= i + 1
			}
		}
		return fix(math.Round(r))
	}
	fail("SYNTAX")
	return 0
}

func binary(op string, a, b interface{}) interface{} {
	sa, aStr := a.(string)
	sb, bStr := b.(string)
	if aStr || bStr {
		if !(aStr && bStr) {
			fail("DATA TYPE")
		}
		switch op {
		case "+":
			return sa + sb
		case "=":
			return boolf(sa == sb)
		case "≠":
			return boolf(sa != sb)
		}
		fail("DATA TYPE")
	}
	ma, aMat := a.(*Matrix)
	mb, bMat := b.(*Matrix)
	if aMat || bMat {
		return matBinary(op, a, b, ma, mb, aMat, bMat)
	}
	return zip(a, b, func(x, y float64) float64 { return arith(op, x, y) })
}

func matBinary(op string, a, b interface{}, ma, mb *Matrix, aMat, bMat bool) interface{} {
	switch {
	case aMat && bMat:
		switch op {
		case "*":
			return matMul(ma, mb)
		case "+", "-":
			if ma.R != mb.R || ma.C != mb.C {
				fail("DIM MISMATCH")
			}
			m := &Matrix{R: ma.R, C: ma.C, D: make([]float64, len(ma.D))}
			for i := range ma.D {
				m.D[i] = arith(op, ma.D[i], mb.D[i])
			}
			return m
		case "=", "≠":
			eq := ma.R == mb.R && ma.C == mb.C
			for i := 0; eq && i < len(ma.D); i++ {
				eq = ma.D[i] == mb.D[i]
			}
			return boolf(eq == (op == "="))
		}
	case aMat && op == "*" || aMat && op == "/":
		y := real(b)
		return mapReal(ma, func(x float64) float64 { return arith(op, x, y) })
	case bMat && op == "*":
		x := real(a)
		return mapReal(mb, func(y float64) float64 { return arith(op, x, y) })
	}
	fail("DATA TYPE")
	return nil
}

func matMul(a, b *Matrix) *Matrix {
	if a.C != b.R {
		fail("DIM MISMATCH")
	}
	m := &Matrix{R: a.R, C: b.C, D: make([]float64, a.R*b.C)}
	for i := 0; i < a.R; i++ {
		for j := 0; j < b.C; j++ {
			s := 0.0
			for k := 0; k < a.C; k++ {
				s += a.at(i, k) * b.at(k, j)
			}
			m.D[i*m.C+j] = fix(s)
		}
	}
	return m
}

func list(v interface{}) []float64 {
	l, ok := v.([]float64)
	if !ok {
		fail("DATA TYPE")
	}
	return l
}

func str(v interface{}) string {
	s, ok := v.(string)
	if !ok {
		fail("DATA TYPE")
	}
	return s
}

func (it *Interp) call(c CallE) interface{} {
	if c.Fn == "seq(" {
		return it.seq(c.Args)
	}
	args := make([]interface{}, len(c.Args))
	for i, a := range c.Args {
		args[i] = it.eval(a)
	}
	n := len(args)
	need := func(lo, hi int) {
		if n < lo || n > hi {
			fail("ARGUMENT")
		}
	}
	unary := func(f func(float64) float64) interface{} {
		need(1, 1)
		return mapReal(args[0], f)
	}
	switch c.Fn {
	case "abs(":
		return unary(math.Abs)
	case "int(":
		return unary(math.Floor)
	case "iPart(":
		return unary(math.Trunc)
	case "fPart(":
		return unary(func(x float64) float64 { return fix(x - math.Trunc(x)) })
	case "not(":
		return unary(func(x float64) float64 { return boolf(x == 0) })
	case "√(":
		return unary(func(x float64) float64 {
			if x < 0 {
				fail("NONREAL ANS")
			}
			return fix(math.Sqrt(x))
		})
	case "log(", "ln(":
		return unary(func(x float64) float64 {
			if x == 0 {
				fail("DOMAIN")
			}
			if x < 0 {
				fail("NONREAL ANS")
			}
			if c.Fn == "ln(" {
				return fix(math.Log(x))
			}
			return fix(math.Log10(x))
		})
	case "e^(":
		return unary(func(x float64) float64 { return fix(math.Exp(x)) })
	case "10^(":
		return unary(func(x float64) float64 { return fix(math.Pow(10, x)) })
	case "sin(":
		return unary(func(x float64) float64 { return fix(math.Sin(x)) })
	case "cos(":
		return unary(func(x float64) float64 { return fix(math.Cos(x)) })
	case "tan(":
		return unary(func(x float64) float64 { return fix(math.Tan(x)) })
	case "round(":
		need(1, 2)
		d := 9
		if n == 2 {
			d = intArg(args[1])
			if d < 0 || d > 9 {
				fail("DOMAIN")
			}
		}
		p := math.Pow(10, float64(d))
		return mapReal(args[0], func(x float64) float64 { return fix(math.Round(x*p) / p) })
	case "gcd(", "lcm(", "remainder(":
		need(2, 2)
		return zip(args[0], args[1], func(a, b float64) float64 {
			if !isInt(a) || !isInt(b) || (c.Fn != "remainder(" && (a < 0 || b < 0)) {
				fail("DOMAIN")
			}
			switch c.Fn {
			case "remainder(":
				if b == 0 {
					fail("DIVIDE BY 0")
				}
				return fix(a - b*math.Trunc(a/b))
			case "gcd(":
				return gcd(a, b)
			}
			if a == 0 || b == 0 {
				return 0
			}
			return fix(a / gcd(a, b) * b)
		})
	case "min(", "max(":
		pick := math.Min
		if c.Fn == "max(" {
			pick = math.Max
		}
		if n == 1 {
			l := list(args[0])
			if len(l) == 0 {
				fail("INVALID DIM")
			}
			r := l[0]
			for _, x := range l[1:] {
				r = pick(r, x)
			}
			return r
		}
		need(2, 2)
		return zip(args[0], args[1], pick)
	case "sum(", "prod(":
		need(1, 3)
		l := list(args[0])
		lo, hi := 1, len(l)
		if n >= 2 {
			lo = intArg(args[1])
		}
		if n == 3 {
			hi = intArg(args[2])
		}
		if lo < 1 || hi > len(l) && len(l) > 0 {
			fail("INVALID DIM")
		}
		r := 0.0
		if c.Fn == "prod(" {
			r = 1
		}
		for i := lo; i <= hi && i <= len(l); i++ {
			if c.Fn == "sum(" {
				r = fix(r + l[i-1])
			} else {
				r = fix(r * l[i-1])
			}
		}
		return r
	case "mean(", "median(":
		need(1, 1)
		l := list(args[0])
		if len(l) == 0 {
			fail("INVALID DIM")
		}
		if c.Fn == "mean(" {
			s := 0.0
			for _, x := range l {
				s += x
			}
			return fix(s / float64(len(l)))
		}
		s := append([]float64(nil), l...)
		sort.Float64s(s)
		if len(s)%2 == 1 {
			return s[len(s)/2]
		}
		return fix((s[len(s)/2-1] + s[len(s)/2]) / 2)
	case "cumSum(":
		need(1, 1)
		l := list(args[0])
		out := make([]float64, len(l))
		s := 0.0
		for i, x := range l {
			s = fix(s + x)
			out[i] = s
		}
		return out
	case "ΔList(":
		need(1, 1)
		l := list(args[0])
		if len(l) < 2 {
			fail("INVALID DIM")
		}
		out := make([]float64, len(l)-1)
		for i := range out {
			out[i] = fix(l[i+1] - l[i])
		}
		return out
	case "augment(":
		need(2, 2)
		if ma, ok := args[0].(*Matrix); ok {
			mb, ok := args[1].(*Matrix)
			if !ok {
				fail("DATA TYPE")
			}
			if ma.R != mb.R {
				fail("DIM MISMATCH")
			}
			m := &Matrix{R: ma.R, C: ma.C + mb.C}
			if m.C > MaxMatDim {
				fail("INVALID DIM")
			}
			for i := 0; i < ma.R; i++ {
				m.D = append(m.D, ma.D[i*ma.C:(i+1)*ma.C]...)
				m.D = append(m.D, mb.D[i*mb.C:(i+1)*mb.C]...)
			}
			return m
		}
		out := append(append([]float64(nil), list(args[0])...), list(args[1])...)
		if len(out) > MaxListDim {
			fail("INVALID DIM")
		}
		return out
	case "dim(":
		need(1, 1)
		switch x := args[0].(type) {
		case []float64:
			return float64(len(x))
		case *Matrix:
			return []float64{float64(x.R), float64(x.C)}
		}
		fail("DATA TYPE")
	case "length(":
		need(1, 1)
		return float64(len([]rune(str(args[0]))))
	case "sub(":
		need(3, 3)
		s := []rune(str(args[0]))
		st, ln := intArg(args[1]), intArg(args[2])
		if st < 1 || ln < 1 || st+ln-1 > len(s) {
			fail("DOMAIN")
		}
		return string(s[st-1 : st-1+ln])
	case "inString(":
		need(2, 3)
		s, sub := []rune(str(args[0])), str(args[1])
		st := 1
		if n == 3 {
			st = intArg(args[2])
		}
		if st < 1 {
			fail("DOMAIN")
		}
		if st > len(s) {
			return 0.0
		}
		k := strings.Index(string(s[st-1:]), sub)
		if k < 0 {
			return 0.0
		}
		return float64(st + len([]rune(string(s[st-1:])[:k])))
	case "expr(":
		need(1, 1)
		return it.evalString(str(args[0]))
	case "randInt(":
		need(2, 3)
		lo, hi := intArg(args[0]), intArg(args[1])
		if lo > hi {
			lo, hi = hi, lo
		}
		pick := func() float64 { return float64(lo + it.rng.Intn(hi-lo+1)) }
		if n == 3 {
			k := intArg(args[2])
			if k < 1 || k > MaxListDim {
				fail("DOMAIN")
			}
			out := make([]float64, k)
			for i := range out {
				out[i] = pick()
			}
			return out
		}
		return pick()
	case "pxl-Test(":
		need(2, 2)
		return boolf(it.screen.Test(intArg(args[0]), intArg(args[1])))
	}
	fail("SYNTAX")
	return nil
}

func gcd(a, b float64) float64 {
	for b != 0 {
		a, b = b, math.Mod(a, b)
	}
	return a
}

func (it *Interp) seq(args []Expr) interface{} {
	if len(args) < 4 || len(args) > 5 {
		fail("ARGUMENT")
	}
	v, ok := args[1].(RealRef)
	if !ok {
		fail("SYNTAX")
	}
	lo, hi, step := real(it.eval(args[2])), real(it.eval(args[3])), 1.0
	if len(args) == 5 {
		step = real(it.eval(args[4]))
	}
	if step == 0 {
		fail("DOMAIN")
	}
	saved, had := it.reals[v.Name]
	defer func() {
		if had {
			it.reals[v.Name] = saved
		} else {
			delete(it.reals, v.Name)
		}
	}()
	var out []float64
	for x := lo; (step > 0 && x <= hi) || (step < 0 && x >= hi); x = fix(x + step) {
		if len(out) >= MaxListDim {
			fail("INVALID DIM")
		}
		it.reals[v.Name] = x
		out = append(out, real(it.eval(args[0])))
	}
	if out == nil {
		out = []float64{}
	}
	return out
}

// evalString evaluates text as an expression (expr( and Input).
func (it *Interp) evalString(s string) interface{} {
	toks := Lex(s)
	for _, t := range toks {
		if t.Kind == TSep || t.Kind == TCmd || (t.Kind == TOp && t.Text == "→") {
			fail("SYNTAX")
		}
	}
	if len(toks) == 0 {
		fail("SYNTAX")
	}
	p := &parser{toks: toks}
	e := p.expr()
	if p.pos != len(toks) {
		fail("SYNTAX")
	}
	return it.eval(e)
}

// ---- storing ----

func (it *Interp) store(t *Target, v interface{}) {
	switch t.Kind {
	case "real":
		it.setReal(t.Name, real(v))
	case "win":
		it.win[t.Name] = real(v)
		it.screen.dirty = true
	case "str":
		it.setStr(t.Name, str(v))
	case "list":
		it.setList(t.Name, append([]float64(nil), list(v)...))
	case "listelem":
		x := real(v)
		i := intArg(it.eval(t.Args[0]))
		l, ok := it.lists[t.Name]
		if !ok && i == 1 {
			l, ok = []float64{}, true
		}
		if !ok {
			fail("UNDEFINED")
		}
		if i < 1 || i > len(l)+1 {
			fail("INVALID DIM")
		}
		if i == len(l)+1 {
			it.setList(t.Name, append(l, x))
		} else {
			l[i-1] = x
		}
	case "mat":
		m, ok := v.(*Matrix)
		if !ok {
			fail("DATA TYPE")
		}
		it.setMat(t.Name, &Matrix{R: m.R, C: m.C, D: append([]float64(nil), m.D...)})
	case "matelem":
		m, ok := it.mats[t.Name]
		if !ok {
			fail("UNDEFINED")
		}
		i, j := intArg(it.eval(t.Args[0])), intArg(it.eval(t.Args[1]))
		if i < 1 || j < 1 || i > m.R || j > m.C {
			fail("INVALID DIM")
		}
		m.D[(i-1)*m.C+j-1] = real(v)
	case "dim":
		if t.Of.Kind == "list" {
			n := intArg(v)
			if n < 0 || n > MaxListDim {
				fail("INVALID DIM")
			}
			l := it.lists[t.Of.Name]
			nl := make([]float64, n)
			copy(nl, l)
			it.setList(t.Of.Name, nl)
			return
		}
		d := list(v)
		if len(d) != 2 {
			fail("INVALID DIM")
		}
		r, c := intArg(d[0]), intArg(d[1])
		m := &Matrix{R: r, C: c, D: make([]float64, maxInt(r, 0)*maxInt(c, 0))}
		if old, ok := it.mats[t.Of.Name]; ok {
			for i := 0; i < r && i < old.R; i++ {
				for j := 0; j < c && j < old.C; j++ {
					m.D[i*c+j] = old.at(i, j)
				}
			}
		}
		it.setMat(t.Of.Name, m)
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func (it *Interp) delVar(t *Target) {
	switch t.Kind {
	case "real":
		delete(it.reals, t.Name)
		it.charge("real:"+t.Name, 0)
	case "str":
		delete(it.strs, t.Name)
		it.charge("str:"+t.Name, 0)
	case "list":
		delete(it.lists, t.Name)
		it.charge("list:"+t.Name, 0)
	case "mat":
		delete(it.mats, t.Name)
		it.charge("mat:"+t.Name, 0)
	default:
		fail("SYNTAX")
	}
}
