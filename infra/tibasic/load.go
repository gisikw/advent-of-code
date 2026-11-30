package main

import "io"

// Load lexes and parses a program and sets up an interpreter. Syntax and memory errors come back as errors.
func Load(src string, in io.Reader, out, errw io.Writer, ram int) (it *Interp, err error) {
	defer func() {
		if r := recover(); r != nil {
			te, ok := r.(TIError)
			if !ok {
				panic(r)
			}
			it, err = nil, te
		}
	}()
	toks := Lex(src)
	size := 0
	for _, t := range toks {
		size += t.Size
	}
	prog := Parse(toks)
	return NewInterp(prog, size, in, out, errw, ram), nil
}
