package main

import (
	"fmt"
	"io"
	"sort"
	"strings"
)

// Run executes the program. It returns a *TIError if the program stopped on an error.
func (it *Interp) Run() (err error) {
	defer func() {
		if r := recover(); r != nil {
			te, ok := r.(TIError)
			if !ok {
				panic(r)
			}
			if te.Line == 0 {
				te.Line = it.line
			}
			err = te
		}
		it.out.Flush()
		it.screen.Flush(true)
	}()
	n := 0
	for it.pc < len(it.prog) {
		s := it.prog[it.pc]
		it.line = s.Line
		if s.Cmd == "Stop" || s.Cmd == "Return" {
			return nil
		}
		it.exec(s)
		n++
		if n&1023 == 0 {
			it.screen.Flush(false)
		}
	}
	return nil
}

func (it *Interp) push(f frame) {
	it.charge(fmt.Sprintf("frame:%d", len(it.stack)), FrameCost)
	it.stack = append(it.stack, f)
}

func (it *Interp) pop() (frame, bool) {
	if len(it.stack) == 0 {
		return frame{}, false
	}
	f := it.stack[len(it.stack)-1]
	it.stack = it.stack[:len(it.stack)-1]
	it.charge(fmt.Sprintf("frame:%d", len(it.stack)), 0)
	return f, true
}

func opens(s *Stmt) bool {
	return s.Cmd == "Then" || s.Cmd == "For(" || s.Cmd == "While" || s.Cmd == "Repeat"
}

// matchEnd finds the End that closes the block opened at i (and an Else at depth 0, if any).
func (it *Interp) matchEnd(i int) (end, els int) {
	if e, ok := it.ends[i]; ok {
		return e, it.elses[i]
	}
	depth := 0
	els = -1
	for j := i + 1; j < len(it.prog); j++ {
		s := it.prog[j]
		switch {
		case opens(s):
			depth++
		case s.Cmd == "Else" && depth == 0 && els < 0:
			els = j
		case s.Cmd == "End":
			if depth == 0 {
				it.ends[i], it.elses[i] = j, els
				return j, els
			}
			depth--
		}
	}
	it.ends[i], it.elses[i] = len(it.prog), els
	return len(it.prog), els
}

func truthy(v interface{}) bool {
	x, ok := v.(float64)
	if !ok {
		fail("DATA TYPE")
	}
	return x != 0
}

func (it *Interp) exec(s *Stmt) {
	i := it.pc
	it.pc++
	switch s.Cmd {
	case "":
		v := it.eval(s.Args[0])
		if s.Target != nil {
			it.store(s.Target, v)
		}
		it.ans = v
	case "Disp":
		for _, a := range s.Args {
			fmt.Fprintln(it.out, Format(it.eval(a)))
		}
	case "Output(":
		if len(s.Args) != 3 {
			fail("ARGUMENT")
		}
		r, c := intArg(it.eval(s.Args[0])), intArg(it.eval(s.Args[1]))
		if r < 1 || r > 8 || c < 1 || c > 16 {
			fail("DOMAIN")
		}
		fmt.Fprintln(it.out, Format(it.eval(s.Args[2])))
	case "Pause":
		if len(s.Args) == 1 {
			fmt.Fprintln(it.out, Format(it.eval(s.Args[0])))
		}
		it.screen.Flush(true)
	case "ClrHome":
	case "If":
		cond := truthy(it.eval(s.Args[0]))
		if it.pc < len(it.prog) && it.prog[it.pc].Cmd == "Then" {
			then := it.pc
			if cond {
				it.push(frame{kind: "if", start: then})
				it.pc = then + 1
				return
			}
			end, els := it.matchEnd(then)
			if els >= 0 {
				it.push(frame{kind: "if", start: then})
				it.pc = els + 1
			} else {
				it.pc = end + 1
			}
			return
		}
		if !cond {
			it.pc++
		}
	case "Then":
		// A Then without If: TI treats it as a syntax error.
		fail("SYNTAX")
	case "Else":
		// Reached the end of a true branch: skip to the End.
		end, _ := it.matchEnd(it.findOpener(i))
		it.pop()
		it.pc = end + 1
	case "End":
		f, ok := it.pop()
		if !ok {
			return
		}
		switch f.kind {
		case "for":
			v := fix(it.reals[f.vr] + f.step)
			it.setReal(f.vr, v)
			if (f.step > 0 && v <= f.end) || (f.step < 0 && v >= f.end) {
				it.push(f)
				it.pc = f.start + 1
			}
		case "while":
			it.pc = f.start
		case "repeat":
			if !truthy(it.eval(it.prog[f.start].Args[0])) {
				it.push(f)
				it.pc = f.start + 1
			}
		}
	case "For(":
		start := real(it.eval(s.Args[0]))
		end := real(it.eval(s.Args[1]))
		step := 1.0
		if len(s.Args) == 3 {
			step = real(it.eval(s.Args[2]))
		}
		if step == 0 {
			fail("INCREMENT")
		}
		it.setReal(s.Target.Name, start)
		if (step > 0 && start > end) || (step < 0 && start < end) {
			e, _ := it.matchEnd(i)
			it.pc = e + 1
			return
		}
		it.push(frame{kind: "for", start: i, end: end, step: step, vr: s.Target.Name})
	case "While":
		if truthy(it.eval(s.Args[0])) {
			it.push(frame{kind: "while", start: i})
		} else {
			e, _ := it.matchEnd(i)
			it.pc = e + 1
		}
	case "Repeat":
		it.push(frame{kind: "repeat", start: i})
	case "Lbl":
	case "Goto":
		j, ok := it.labels[s.Label]
		if !ok {
			fail("LABEL")
		}
		it.pc = j + 1
	case "IS>(", "DS<(":
		lim := real(it.eval(s.Args[0]))
		v := it.reals[s.Target.Name]
		if s.Cmd == "IS>(" {
			v = fix(v + 1)
		} else {
			v = fix(v - 1)
		}
		it.setReal(s.Target.Name, v)
		if (s.Cmd == "IS>(" && v > lim) || (s.Cmd == "DS<(" && v < lim) {
			it.pc++
		}
	case "Input", "Prompt":
		for _, t := range s.Vars {
			it.input(s, t)
		}
	case "DelVar":
		it.delVar(s.Vars[0])
	case "ClrList":
		for _, t := range s.Vars {
			if t.Kind != "list" {
				fail("DATA TYPE")
			}
			it.setList(t.Name, []float64{})
		}
	case "SortA(", "SortD(":
		it.sortLists(s.Vars, s.Cmd == "SortD(")
	case "Fill(":
		x := real(it.eval(s.Args[0]))
		t := s.Vars[0]
		switch t.Kind {
		case "list":
			l := it.getList(t.Name)
			for k := range l {
				l[k] = x
			}
		case "mat":
			m := it.eval(MatRef{t.Name}).(*Matrix)
			for k := range m.D {
				m.D[k] = x
			}
		default:
			fail("DATA TYPE")
		}
	case "ClrDraw":
		it.screen.Clear()
	case "DispGraph":
		it.screen.Prepare()
		it.screen.Flush(true)
	case "AxesOn", "AxesOff":
		it.screen.axes = s.Cmd == "AxesOn"
		it.screen.dirty = true
	default:
		it.draw(s)
	}
}

// findOpener finds the Then that an Else at index i belongs to.
func (it *Interp) findOpener(i int) int {
	depth := 0
	for j := i - 1; j >= 0; j-- {
		s := it.prog[j]
		switch {
		case s.Cmd == "End":
			depth++
		case opens(s):
			if depth == 0 {
				return j
			}
			depth--
		}
	}
	fail("SYNTAX")
	return 0
}

func (it *Interp) input(s *Stmt, t *Target) {
	if it.prompt {
		p := "?"
		if s.Prompt != nil {
			p = Format(it.eval(s.Prompt))
		} else if s.Cmd == "Prompt" {
			p = t.Name + "=?"
		}
		fmt.Fprint(it.errw, p)
	}
	it.out.Flush()
	line, err := it.in.ReadString('\n')
	if err == io.EOF && line == "" {
		panic(TIError{Name: "BREAK", Note: "end of input"})
	}
	line = strings.TrimRight(line, "\r\n")
	if t.Kind == "str" {
		it.setStr(t.Name, line)
		return
	}
	if strings.TrimSpace(line) == "" {
		fail("SYNTAX")
	}
	it.store(t, it.evalString(line))
}

func (it *Interp) sortLists(ts []*Target, desc bool) {
	for _, t := range ts {
		if t.Kind != "list" {
			fail("DATA TYPE")
		}
	}
	key := it.getList(ts[0].Name)
	deps := make([][]float64, len(ts)-1)
	for k, t := range ts[1:] {
		deps[k] = it.getList(t.Name)
		if len(deps[k]) != len(key) {
			fail("DIM MISMATCH")
		}
	}
	idx := make([]int, len(key))
	for k := range idx {
		idx[k] = k
	}
	less := func(a, b int) bool {
		if desc {
			return key[idx[a]] > key[idx[b]]
		}
		return key[idx[a]] < key[idx[b]]
	}
	sortStable(idx, less)
	apply := func(l []float64) {
		c := append([]float64(nil), l...)
		for k, j := range idx {
			l[k] = c[j]
		}
	}
	apply(key)
	for _, d := range deps {
		apply(d)
	}
}

func sortStable(idx []int, less func(a, b int) bool) { sort.SliceStable(idx, less) }
