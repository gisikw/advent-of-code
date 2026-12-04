def does_repeat (s: String) (p : Nat) : Bool :=
  let cs := s.toList.zipIdx
  (List.range p).all fun i =>
    let col := (cs.filter (·.2 % p == i)).map (·.1)
    let letters := (col.filter (· != '?')).eraseDups
    letters.length <= 1

def find_period (s: String) : Nat :=
  ((List.range' 1 s.length).find? (does_repeat s)).getD s.length

example : find_period "o??v???y" = 5 := by native_decide
example : find_period "??bg?v??" = 4 := by native_decide
example : find_period "??b?????" = 1 := by native_decide
example : find_period "???" = 1 := by native_decide

def main (args : List String) : IO Unit := do
  let f := args[0]!
  let p := args[1]!
  let ls ← IO.FS.lines f
  if p == "1" then IO.println (ls.map find_period).sum
  else IO.println (find_period (String.join ls.toList))
