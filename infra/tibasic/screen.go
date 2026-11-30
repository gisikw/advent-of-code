package main

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"strings"
	"time"
)

// The TI-83 Plus LCD is 96x64. Programs can address rows 0-62 and columns 0-94.
const (
	ScreenW = 96
	ScreenH = 64
	MaxRow  = 62
	MaxCol  = 94
)

type Screen struct {
	it      *Interp
	px      [ScreenH][ScreenW]bool
	axes    bool
	dirty   bool // the graph needs regenerating (clears drawings, redraws axes)
	changed bool // pixels changed since the last write
	path    string
	last    time.Time
}

func NewScreen(it *Interp) *Screen { return &Screen{it: it, axes: true, dirty: true} }

// Prepare regenerates the graph screen if a setting changed (as the calculator does, losing drawings).
func (s *Screen) Prepare() {
	if s.dirty {
		s.Clear()
	}
}

func (s *Screen) Clear() {
	s.px = [ScreenH][ScreenW]bool{}
	s.dirty = false
	s.changed = true
	if s.axes {
		w := s.it.win
		if w["Ymin"] <= 0 && 0 <= w["Ymax"] {
			_, r := s.toPixel(0, 0)
			for c := 0; c <= MaxCol; c++ {
				s.set(r, c, true)
			}
		}
		if w["Xmin"] <= 0 && 0 <= w["Xmax"] {
			c, _ := s.toPixel(0, 0)
			for r := 0; r <= MaxRow; r++ {
				s.set(r, c, true)
			}
		}
	}
}

func (s *Screen) set(r, c int, on bool) {
	if r < 0 || r > MaxRow || c < 0 || c > MaxCol {
		return
	}
	s.px[r][c] = on
	s.changed = true
}

func (s *Screen) Test(r, c int) bool {
	if r < 0 || r > MaxRow || c < 0 || c > MaxCol {
		fail("DOMAIN")
	}
	s.Prepare()
	return s.px[r][c]
}

// toPixel maps window coordinates to (col, row).
func (s *Screen) toPixel(x, y float64) (int, int) {
	w := s.it.win
	dx := (w["Xmax"] - w["Xmin"]) / MaxCol
	dy := (w["Ymax"] - w["Ymin"]) / MaxRow
	if dx <= 0 || dy <= 0 {
		fail("WINDOW RANGE")
	}
	return int(math.Round((x - w["Xmin"]) / dx)), int(math.Round((w["Ymax"] - y) / dy))
}

func (s *Screen) line(c1, r1, c2, r2 int, on bool) {
	dc, dr := abs(c2-c1), -abs(r2-r1)
	sc, sr := 1, 1
	if c1 > c2 {
		sc = -1
	}
	if r1 > r2 {
		sr = -1
	}
	e := dc + dr
	for steps := 0; steps < 10000; steps++ {
		s.set(r1, c1, on)
		if c1 == c2 && r1 == r2 {
			return
		}
		e2 := 2 * e
		if e2 >= dr {
			e += dr
			c1 += sc
		}
		if e2 <= dc {
			e += dc
			r1 += sr
		}
	}
}

func abs(a int) int {
	if a < 0 {
		return -a
	}
	return a
}

// text draws in the small font: 3x5 glyphs in a 4x6 cell, erasing the cell behind them.
func (s *Screen) text(row, col int, str string) {
	for _, ch := range str {
		g, ok := font[toUpperASCII(ch)]
		if !ok {
			g = font['■']
		}
		for dr := 0; dr < 6; dr++ {
			for dc := 0; dc < 4; dc++ {
				on := dr >= 1 && dc < 3 && g[dr-1][dc] == '#'
				s.set(row+dr, col+dc, on)
			}
		}
		col += 4
		if col > MaxCol {
			return
		}
	}
}

func toUpperASCII(r rune) rune {
	if r >= 'a' && r <= 'z' {
		return r - 32
	}
	return r
}

// Flush writes the screen as a plain PBM (P1) if a path was given. Unforced writes are throttled.
func (s *Screen) Flush(force bool) {
	if s.path == "" || !s.changed {
		return
	}
	if !force && time.Since(s.last) < 50*time.Millisecond {
		return
	}
	s.last = time.Now()
	s.changed = false
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, []byte(s.PBM()), 0o644); err == nil {
		os.Rename(tmp, s.path)
	}
}

func (s *Screen) PBM() string {
	var b strings.Builder
	fmt.Fprintf(&b, "P1\n%d %d\n", ScreenW, ScreenH)
	for r := 0; r < ScreenH; r++ {
		for c := 0; c < ScreenW; c++ {
			if c > 0 {
				b.WriteByte(' ')
			}
			if s.px[r][c] {
				b.WriteByte('1')
			} else {
				b.WriteByte('0')
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func (it *Interp) draw(st *Stmt) {
	s := it.screen
	args := func(lo, hi int) []float64 {
		if len(st.Args) < lo || len(st.Args) > hi {
			fail("ARGUMENT")
		}
		out := make([]float64, len(st.Args))
		for i, a := range st.Args {
			out[i] = real(it.eval(a))
		}
		return out
	}
	s.Prepare()
	switch st.Cmd {
	case "Pxl-On(", "Pxl-Off(", "Pxl-Change(":
		a := args(2, 2)
		r, c := int(a[0]), int(a[1])
		if !isInt(a[0]) || !isInt(a[1]) || r < 0 || r > MaxRow || c < 0 || c > MaxCol {
			fail("DOMAIN")
		}
		switch st.Cmd {
		case "Pxl-On(":
			s.set(r, c, true)
		case "Pxl-Off(":
			s.set(r, c, false)
		default:
			s.set(r, c, !s.px[r][c])
		}
	case "Pt-On(", "Pt-Off(", "Pt-Change(":
		a := args(2, 3)
		c, r := s.toPixel(a[0], a[1])
		mark := 1
		if len(a) == 3 {
			mark = int(a[2])
		}
		on := st.Cmd == "Pt-On("
		if st.Cmd == "Pt-Change(" {
			if r >= 0 && r <= MaxRow && c >= 0 && c <= MaxCol {
				s.set(r, c, !s.px[r][c])
			}
			return
		}
		switch mark {
		case 1:
			s.set(r, c, on)
		case 2: // small box
			for d := -1; d <= 1; d++ {
				s.set(r-1, c+d, on)
				s.set(r+1, c+d, on)
				s.set(r+d, c-1, on)
				s.set(r+d, c+1, on)
			}
		case 3: // cross
			for d := -1; d <= 1; d++ {
				s.set(r, c+d, on)
				s.set(r+d, c, on)
			}
		default:
			fail("DOMAIN")
		}
	case "Line(":
		a := args(4, 5)
		on := len(a) == 4 || a[4] != 0
		c1, r1 := s.toPixel(a[0], a[1])
		c2, r2 := s.toPixel(a[2], a[3])
		s.line(c1, r1, c2, r2, on)
	case "Horizontal":
		a := args(1, 1)
		_, r := s.toPixel(0, a[0])
		s.line(0, r, MaxCol, r, true)
	case "Vertical":
		a := args(1, 1)
		c, _ := s.toPixel(a[0], 0)
		s.line(c, 0, c, MaxRow, true)
	case "Text(":
		if len(st.Args) < 3 {
			fail("ARGUMENT")
		}
		r, c := intArg(it.eval(st.Args[0])), intArg(it.eval(st.Args[1]))
		if r < 0 || r > 57 || c < 0 || c > MaxCol {
			fail("DOMAIN")
		}
		var b strings.Builder
		for _, a := range st.Args[2:] {
			b.WriteString(Format(it.eval(a)))
		}
		s.text(r, c, b.String())
	default:
		fail("SYNTAX")
	}
	s.Flush(false)
}

// Watch renders a PBM file in the terminal whenever it changes, using half-block characters.
func Watch(path string) {
	var lastMod time.Time
	for {
		fi, err := os.Stat(path)
		if err == nil && fi.ModTime() != lastMod {
			lastMod = fi.ModTime()
			if px, w, h, ok := readPBM(path); ok {
				var b strings.Builder
				b.WriteString("\x1b[H\x1b[2J")
				for r := 0; r < h; r += 2 {
					for c := 0; c < w; c++ {
						top := px[r*w+c]
						bot := r+1 < h && px[(r+1)*w+c]
						switch {
						case top && bot:
							b.WriteString("█")
						case top:
							b.WriteString("▀")
						case bot:
							b.WriteString("▄")
						default:
							b.WriteString(" ")
						}
					}
					b.WriteString("\n")
				}
				os.Stdout.WriteString(b.String())
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func readPBM(path string) ([]bool, int, int, bool) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, 0, false
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<16), 1<<20)
	sc.Split(bufio.ScanWords)
	var words []string
	for sc.Scan() {
		words = append(words, sc.Text())
	}
	if len(words) < 3 || words[0] != "P1" {
		return nil, 0, 0, false
	}
	var w, h int
	fmt.Sscan(words[1], &w)
	fmt.Sscan(words[2], &h)
	bits := strings.Join(words[3:], "")
	if w <= 0 || h <= 0 || len(bits) < w*h {
		return nil, 0, 0, false
	}
	px := make([]bool, w*h)
	for i := range px {
		px[i] = bits[i] == '1'
	}
	return px, w, h, true
}

// A 3x5 small font. Lowercase draws as uppercase; anything else is a filled box.
var font = map[rune][5]string{
	' ':  {"...", "...", "...", "...", "..."},
	'0':  {"###", "#.#", "#.#", "#.#", "###"},
	'1':  {".#.", "##.", ".#.", ".#.", "###"},
	'2':  {"##.", "..#", ".#.", "#..", "###"},
	'3':  {"##.", "..#", ".#.", "..#", "##."},
	'4':  {"#.#", "#.#", "###", "..#", "..#"},
	'5':  {"###", "#..", "##.", "..#", "##."},
	'6':  {".##", "#..", "###", "#.#", "###"},
	'7':  {"###", "..#", ".#.", ".#.", ".#."},
	'8':  {"###", "#.#", "###", "#.#", "###"},
	'9':  {"###", "#.#", "###", "..#", "##."},
	'A':  {".#.", "#.#", "###", "#.#", "#.#"},
	'B':  {"##.", "#.#", "##.", "#.#", "##."},
	'C':  {".##", "#..", "#..", "#..", ".##"},
	'D':  {"##.", "#.#", "#.#", "#.#", "##."},
	'E':  {"###", "#..", "##.", "#..", "###"},
	'F':  {"###", "#..", "##.", "#..", "#.."},
	'G':  {".##", "#..", "#.#", "#.#", ".##"},
	'H':  {"#.#", "#.#", "###", "#.#", "#.#"},
	'I':  {"###", ".#.", ".#.", ".#.", "###"},
	'J':  {"..#", "..#", "..#", "#.#", ".#."},
	'K':  {"#.#", "#.#", "##.", "#.#", "#.#"},
	'L':  {"#..", "#..", "#..", "#..", "###"},
	'M':  {"#.#", "###", "###", "#.#", "#.#"},
	'N':  {"##.", "#.#", "#.#", "#.#", "#.#"},
	'O':  {".#.", "#.#", "#.#", "#.#", ".#."},
	'P':  {"##.", "#.#", "##.", "#..", "#.."},
	'Q':  {".#.", "#.#", "#.#", "##.", ".##"},
	'R':  {"##.", "#.#", "##.", "#.#", "#.#"},
	'S':  {".##", "#..", ".#.", "..#", "##."},
	'T':  {"###", ".#.", ".#.", ".#.", ".#."},
	'U':  {"#.#", "#.#", "#.#", "#.#", "###"},
	'V':  {"#.#", "#.#", "#.#", "#.#", ".#."},
	'W':  {"#.#", "#.#", "###", "###", "#.#"},
	'X':  {"#.#", "#.#", ".#.", "#.#", "#.#"},
	'Y':  {"#.#", "#.#", ".#.", ".#.", ".#."},
	'Z':  {"###", "..#", ".#.", "#..", "###"},
	'.':  {"...", "...", "...", "...", ".#."},
	',':  {"...", "...", "...", ".#.", "#.."},
	'-':  {"...", "...", "###", "...", "..."},
	'+':  {"...", ".#.", "###", ".#.", "..."},
	'*':  {"...", "#.#", ".#.", "#.#", "..."},
	'/':  {"..#", "..#", ".#.", "#..", "#.."},
	'=':  {"...", "###", "...", "###", "..."},
	':':  {"...", ".#.", "...", ".#.", "..."},
	'?':  {"##.", "..#", ".#.", "...", ".#."},
	'!':  {".#.", ".#.", ".#.", "...", ".#."},
	'(':  {"..#", ".#.", ".#.", ".#.", "..#"},
	')':  {"#..", ".#.", ".#.", ".#.", "#.."},
	'<':  {"..#", ".#.", "#..", ".#.", "..#"},
	'>':  {"#..", ".#.", "..#", ".#.", "#.."},
	'{':  {".##", ".#.", "#..", ".#.", ".##"},
	'}':  {"##.", ".#.", "..#", ".#.", "##."},
	'[':  {"##.", "#..", "#..", "#..", "##."},
	']':  {".##", "..#", "..#", "..#", ".##"},
	'_':  {"...", "...", "...", "...", "###"},
	'\'': {".#.", ".#.", "...", "...", "..."},
	'"':  {"#.#", "#.#", "...", "...", "..."},
	'#':  {"#.#", "###", "#.#", "###", "#.#"},
	'■':  {"###", "###", "###", "###", "###"},
}
