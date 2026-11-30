package main

// AST.

type Expr interface{}

type (
	NumLit  struct{ V float64 }
	StrLit  struct{ S string }
	RealRef struct{ Name string }
	ListRef struct{ Name string }
	StrRef  struct{ Name string }
	MatRef  struct{ Name string }
	WinRef  struct{ Name string }
	ConstE  struct{ Name string }
	ListLit struct{ Items []Expr }
	MatLit  struct{ Rows [][]Expr }
	IndexE  struct {
		Base Expr // ListRef or MatRef
		Args []Expr
	}
	CallE struct {
		Fn   string
		Args []Expr
	}
	UnaryE struct {
		Op string
		X  Expr
	}
	BinE struct {
		Op   string
		L, R Expr
	}
	PostE struct {
		Op string
		X  Expr
	}
)

// Target is where → stores. Kind: real, list, listelem, str, mat, matelem, dim, win.
type Target struct {
	Kind string
	Name string
	Args []Expr
	Of   *Target // for dim(
}

type Stmt struct {
	Line   int
	Cmd    string // "" for an expression statement
	Args   []Expr
	Target *Target   // → target, or the variable for For(/IS>(/DS<(
	Vars   []*Target // Input/Prompt/DelVar/ClrList/SortA(
	Label  string
	Prompt Expr
}

type parser struct {
	toks []Token
	pos  int
	line int
}

func (p *parser) peek() *Token {
	if p.pos < len(p.toks) {
		return &p.toks[p.pos]
	}
	return nil
}

func (p *parser) next() *Token {
	t := p.peek()
	if t != nil {
		p.pos++
	}
	return t
}

func (p *parser) is(kind int, text string) bool {
	t := p.peek()
	return t != nil && t.Kind == kind && t.Text == text
}

func (p *parser) fail() { panic(errAt("SYNTAX", p.line)) }

// atClose: an omitted closing bracket is allowed at the end of the statement or before →.
func (p *parser) atClose() bool {
	t := p.peek()
	return t == nil || (t.Kind == TOp && t.Text == "→")
}

func (p *parser) close(text string) {
	if p.is(TPunc, text) {
		p.pos++
		return
	}
	if p.atClose() {
		return
	}
	p.fail()
}

func (p *parser) expect(kind int, text string) {
	if !p.is(kind, text) {
		p.fail()
	}
	p.pos++
}

// Parse splits tokens into statements.
func Parse(toks []Token) []*Stmt {
	var out []*Stmt
	var cur []Token
	flush := func(line int) {
		if len(cur) == 0 {
			return
		}
		p := &parser{toks: cur, line: cur[0].Line}
		for p.pos < len(p.toks) {
			out = append(out, p.stmt())
		}
		cur = nil
	}
	for _, t := range toks {
		if t.Kind == TSep {
			flush(t.Line)
			continue
		}
		cur = append(cur, t)
	}
	flush(0)
	return out
}

func (p *parser) stmt() *Stmt {
	t := p.peek()
	s := &Stmt{Line: t.Line}
	if t.Kind != TCmd {
		e := p.expr()
		s.Args = []Expr{e}
		if p.is(TOp, "→") {
			p.pos++
			s.Target = p.target()
		}
		return s
	}
	p.pos++
	s.Cmd = t.Text
	switch t.Text {
	case "Then", "Else", "End", "Stop", "Return", "ClrHome", "ClrDraw", "DispGraph", "AxesOn", "AxesOff":
	case "Disp":
		if p.peek() != nil {
			s.Args = p.exprList()
		}
	case "Pause":
		if p.peek() != nil {
			s.Args = []Expr{p.expr()}
		}
	case "If", "While", "Repeat", "Horizontal", "Vertical":
		s.Args = []Expr{p.expr()}
	case "Lbl", "Goto":
		lt := p.next()
		if lt == nil || lt.Kind != TLabel || lt.Text == "" || len([]rune(lt.Text)) > 2 {
			p.fail()
		}
		s.Label = lt.Text
	case "For(":
		s.Target = p.target()
		if s.Target.Kind != "real" {
			p.fail()
		}
		p.expect(TPunc, ",")
		s.Args = p.exprList()
		if len(s.Args) < 2 || len(s.Args) > 3 {
			p.fail()
		}
		p.close(")")
	case "IS>(", "DS<(":
		s.Target = p.target()
		if s.Target.Kind != "real" {
			p.fail()
		}
		p.expect(TPunc, ",")
		s.Args = []Expr{p.expr()}
		p.close(")")
	case "Input":
		if pt := p.peek(); pt != nil && pt.Kind == TStr && p.pos+1 < len(p.toks) && p.toks[p.pos+1].Kind == TPunc && p.toks[p.pos+1].Text == "," {
			s.Prompt = StrLit{pt.Text}
			p.pos += 2
		}
		if p.peek() == nil {
			p.fail()
		}
		s.Vars = []*Target{p.target()}
	case "Prompt", "DelVar", "ClrList":
		s.Vars = []*Target{p.target()}
		for p.is(TPunc, ",") && t.Text != "DelVar" {
			p.pos++
			s.Vars = append(s.Vars, p.target())
		}
	case "SortA(", "SortD(":
		s.Vars = []*Target{p.target()}
		for p.is(TPunc, ",") {
			p.pos++
			s.Vars = append(s.Vars, p.target())
		}
		p.close(")")
	case "Fill(":
		s.Args = []Expr{p.expr()}
		p.expect(TPunc, ",")
		s.Vars = []*Target{p.target()}
		p.close(")")
	default: // Output(, Pxl-*(, Pt-*(, Line(, Text(
		s.Args = p.exprList()
		p.close(")")
	}
	return s
}

func (p *parser) exprList() []Expr {
	l := []Expr{p.expr()}
	for p.is(TPunc, ",") {
		p.pos++
		l = append(l, p.expr())
	}
	return l
}

func (p *parser) target() *Target {
	t := p.next()
	if t == nil {
		p.fail()
	}
	switch t.Kind {
	case TReal:
		return &Target{Kind: "real", Name: t.Text}
	case TStrVar:
		return &Target{Kind: "str", Name: t.Text}
	case TWin:
		return &Target{Kind: "win", Name: t.Text}
	case TList:
		if p.is(TPunc, "(") {
			p.pos++
			e := p.expr()
			p.close(")")
			return &Target{Kind: "listelem", Name: t.Text, Args: []Expr{e}}
		}
		return &Target{Kind: "list", Name: t.Text}
	case TMat:
		if p.is(TPunc, "(") {
			p.pos++
			a := p.expr()
			p.expect(TPunc, ",")
			b := p.expr()
			p.close(")")
			return &Target{Kind: "matelem", Name: t.Text, Args: []Expr{a, b}}
		}
		return &Target{Kind: "mat", Name: t.Text}
	case TFunc:
		if t.Text == "dim(" {
			of := p.target()
			if of.Kind != "list" && of.Kind != "mat" {
				p.fail()
			}
			p.close(")")
			return &Target{Kind: "dim", Of: of}
		}
	}
	p.fail()
	return nil
}

// Precedence, lowest first: or/xor, and, relational, + -, × ÷ (and implied), nPr nCr, negation, ^, postfix.

func (p *parser) expr() Expr { return p.orE() }

func (p *parser) orE() Expr {
	l := p.andE()
	for p.is(TOp, "or") || p.is(TOp, "xor") {
		op := p.next().Text
		l = BinE{op, l, p.andE()}
	}
	return l
}

func (p *parser) andE() Expr {
	l := p.relE()
	for p.is(TOp, "and") {
		p.pos++
		l = BinE{"and", l, p.relE()}
	}
	return l
}

func (p *parser) relE() Expr {
	l := p.addE()
	for {
		t := p.peek()
		if t == nil || t.Kind != TOp {
			return l
		}
		switch t.Text {
		case "=", "≠", "<", ">", "≤", "≥":
			p.pos++
			l = BinE{t.Text, l, p.addE()}
		default:
			return l
		}
	}
}

func (p *parser) addE() Expr {
	l := p.mulE()
	for p.is(TOp, "+") || p.is(TOp, "-") {
		op := p.next().Text
		l = BinE{op, l, p.mulE()}
	}
	return l
}

func (p *parser) startsPrimary() bool {
	t := p.peek()
	if t == nil {
		return false
	}
	switch t.Kind {
	case TNum, TStr, TReal, TList, TStrVar, TMat, TWin, TFunc, TConst:
		return true
	case TPunc:
		return t.Text == "(" || t.Text == "{" || t.Text == "["
	case TOp:
		return t.Text == "neg"
	}
	return false
}

func (p *parser) mulE() Expr {
	l := p.combE()
	for {
		if p.is(TOp, "*") || p.is(TOp, "/") {
			op := p.next().Text
			l = BinE{op, l, p.combE()}
		} else if p.startsPrimary() {
			l = BinE{"*", l, p.combE()} // implied multiplication
		} else {
			return l
		}
	}
}

func (p *parser) combE() Expr {
	l := p.negE()
	for p.is(TOp, "nPr") || p.is(TOp, "nCr") {
		op := p.next().Text
		l = BinE{op, l, p.negE()}
	}
	return l
}

func (p *parser) negE() Expr {
	if p.is(TOp, "neg") || p.is(TOp, "-") {
		p.pos++
		return UnaryE{"neg", p.negE()}
	}
	return p.powE()
}

func (p *parser) powE() Expr {
	l := p.postE()
	for p.is(TOp, "^") {
		p.pos++
		var r Expr
		if p.is(TOp, "neg") || p.is(TOp, "-") {
			p.pos++
			r = UnaryE{"neg", p.postE()}
		} else {
			r = p.postE()
		}
		l = BinE{"^", l, r}
	}
	return l
}

func (p *parser) postE() Expr {
	x := p.primary()
	for p.is(TOp, "²") || p.is(TOp, "⁻¹") || p.is(TOp, "!") {
		x = PostE{p.next().Text, x}
	}
	return x
}

func (p *parser) primary() Expr {
	t := p.next()
	if t == nil {
		p.fail()
	}
	switch t.Kind {
	case TNum:
		return NumLit{t.Num}
	case TStr:
		return StrLit{t.Text}
	case TReal:
		return RealRef{t.Text}
	case TStrVar:
		return StrRef{t.Text}
	case TWin:
		return WinRef{t.Text}
	case TConst:
		return ConstE{t.Text}
	case TList:
		if p.is(TPunc, "(") {
			p.pos++
			e := p.expr()
			p.close(")")
			return IndexE{ListRef{t.Text}, []Expr{e}}
		}
		return ListRef{t.Text}
	case TMat:
		if p.is(TPunc, "(") {
			p.pos++
			a := p.expr()
			p.expect(TPunc, ",")
			b := p.expr()
			p.close(")")
			return IndexE{MatRef{t.Text}, []Expr{a, b}}
		}
		return MatRef{t.Text}
	case TFunc:
		var args []Expr
		if !p.is(TPunc, ")") && !p.atClose() {
			args = p.exprList()
		}
		p.close(")")
		return CallE{t.Text, args}
	case TPunc:
		switch t.Text {
		case "(":
			e := p.expr()
			p.close(")")
			return e
		case "{":
			var items []Expr
			if !p.is(TPunc, "}") && !p.atClose() {
				items = p.exprList()
			}
			p.close("}")
			return ListLit{items}
		case "[":
			var rows [][]Expr
			for p.is(TPunc, "[") {
				p.pos++
				rows = append(rows, p.exprList())
				p.close("]")
			}
			if len(rows) == 0 {
				p.fail()
			}
			p.close("]")
			return MatLit{rows}
		}
	}
	p.fail()
	return nil
}
