# tibasic

A headless TI-83 Plus BASIC interpreter for this harness. It runs programs written as text and keeps the calculator's limits, because fitting the puzzle into the calculator is part of the game.

```
tibasic [-screen out.pbm] [-ram bytes] [-prompts] program.tib < input
tibasic -watch out.pbm      # render the graph screen in a terminal as it changes
```

## Harness contract

The run command pipes the part, then the input's line count, then the input lines:

```
(echo $part; grep -c ^ $input_file; cat $input_file) | tibasic solution.tib
```

A calculator has no end-of-file, so the program reads `Input P`, `Input N`, then `N` lines with `Input Str1`. Reading past the end is `ERR:BREAK`. `Disp` prints a line to stdout, and the last line is the answer.

## Limits (TI-83 Plus)

- **Variables:** only the real set. A–Z and θ, `Ans`, lists `L1`–`L6` and custom `⌊NAME` (up to 5 characters), `Str0`–`Str9`, matrices `[A]`–`[J]`, and `Xmin`/`Xmax`/`Ymin`/`Ymax`.
- **Lists:** at most 999 elements (`ERR:INVALID DIM`).
- **Matrices:** at most 99×99 (`ERR:INVALID DIM`).
- **Memory:** 24,276 bytes of user RAM, counted roughly the way the calculator counts it. It's approximate. `ERR:MEMORY` when it runs out.
  - The program itself counts, at its token size.
  - A real costs 15 bytes, a list 12 + 9 per element, a string 12 + its token bytes (lowercase letters take two), and a matrix 12 + 9 per element.
  - Two full lists fit; three don't. A 99×99 matrix is a legal size, but it doesn't fit in memory.
  - Every open `If`-`Then`/`For(`/`While`/`Repeat` costs stack memory until its `End`. Jumping out of a block with `Goto` leaks it, just as it does on the calculator.
- **Precision:** results are rounded to 14 significant digits. Display is Normal/Float: 10 significant digits, scientific notation from 1E10 up and below .001, leading zero dropped (`.5`).
  - An answer of 10 or more digits prints as `1.234567891E12`, just like on the calculator. Build those answers as strings, digit by digit.
- **Errors:** they use the calculator's names, printed to stderr with the line number, and the exit status is 1.
  - SYNTAX, DATA TYPE, DIM MISMATCH, INVALID DIM, MEMORY, UNDEFINED, DOMAIN, DIVIDE BY 0, OVERFLOW, NONREAL ANS, LABEL, ARGUMENT, INCREMENT, BREAK.

## Language

- **Statements:** separated by `:` or newlines.
- **Calculator quirks:**
  - Closing `)`, `}`, `]` and `"` may be omitted at the end of a line or before `→`.
  - Implied multiplication works (`2A`, `AB`, `A(B+1)`).
  - `-2²` is `-4`, and `^` is left-associative.
- **Commands:**
  - Output and input: `Disp`, `Output(` (prints its value), `Pause`, `Input`, `Prompt`.
  - Control flow: `If`/`Then`/`Else`/`End`, `For(`, `While`, `Repeat`, `Lbl`, `Goto`, `IS>(`, `DS<(`, `Stop`, `Return`.
  - Variables and lists: `DelVar`, `ClrList`, `SortA(`, `SortD(`, `Fill(`, `ClrHome`.
- **Functions:**
  - Math: `abs( int( iPart( fPart( round( not( min( max( √( log( ln( e^( 10^( sin( cos( tan( gcd( lcm( remainder( randInt(`.
  - Lists: `dim( sum( prod( mean( median( cumSum( ΔList( augment( seq(`.
  - Strings: `length( sub( inString( expr(`.
  - Other: `pxl-Test(`, `rand`, `getKey` (always 0).
  - Operators: `nPr`, `nCr`, `!`, `²`, `⁻¹`, `and`, `or`, `xor`.
- **ASCII aliases:**
  - Symbols: `->` (→), `<=` (≤), `>=` (≥), `!=` (≠), `sqrt(` (√(), `pi` (π), `theta` (θ), `~` (negation ⁻), `deltaList(` (ΔList().
  - Names and numbers: `|L` (⌊), `|E` (ᴇ, the exponent: `1|E5`). A plain `E` is the variable E, so `1E5` means 1×E×5, as it would on the calculator.
- **Not included:**
  - Function graphing (Y=, window and zoom commands).
  - Complex numbers.
  - Programs calling programs.
  - `Menu(`.
  - The home-screen layout. `Output(` just prints its value.

## Graph screen sidecar

The 96×64 LCD is a buffer that the drawing commands write to:

- `ClrDraw`, `AxesOn`/`AxesOff`, `DispGraph`
- `Pxl-On(`/`Pxl-Off(`/`Pxl-Change(`
- `Pt-On(`/`Pt-Off(`/`Pt-Change(` (marks 1–3)
- `Line(`, `Horizontal`, `Vertical`
- `Text(` (a 3×5 small font that erases behind itself)

`pxl-Test(` reads the buffer back. Axes are on by default, using the standard −10..10 window. Changing a setting regenerates the screen and erases your drawings, the same as on the calculator.

With `-screen out.pbm` (or `TIBASIC_SCREEN`), the buffer is written as a plain PBM (`P1`, width and height, then 0s and 1s, with 1 meaning a dark pixel). It's written atomically, at most every 50 ms while drawing, on `DispGraph` and `Pause`, and on exit. Anything can read or watch the file at any time: `tibasic -watch out.pbm` draws it in a terminal, and an image model can look at it.
