def valid_instructions : List Char → List Char → Bool
  | _, [] => true
  | a :: as, b :: bs =>
    if a == b || b == '?' then valid_instructions as bs 
    else false
  | _, _ => false

def valid_inst (inst : String) (pattern : String) : Bool := Id.run do
  if inst.length == 0 then return false
  let mut i := inst
  while i.length < pattern.length do
    i := i ++ inst
  return valid_instructions i.toList pattern.toList

example : valid_inst "ovyvo" "o??v???y" := by native_decide
example : valid_inst "bvbg" "??bg?v??" := by native_decide
example : valid_inst "b" "??b?????" := by native_decide
example : valid_inst "r" "???" := by native_decide

def find_inst (pattern: String) : Nat :=
  go pattern.toList [""]
where
  go : List Char → List String → Nat
    | [], _ => pattern.length
    | c :: rest, is =>
        if is.any (valid_inst · pattern) then is[0]!.length
        else if c == '?' then go rest (is.flatMap fun s => ["r","o","y","g","b","v"].map (s ++ ·))
        else go rest (is.map (·.push c))

example : find_inst "o??v???y" = 5 := by native_decide
example : find_inst "??bg?v??" = 4 := by native_decide
example : find_inst "??b?????" = 1 := by native_decide
example : find_inst "???" = 1 := by native_decide

def main (args : List String) : IO Unit := do
  let f := args[0]!
  let p := args[1]!
  let ls ← IO.FS.lines f
  if p == "1" then IO.println (ls.map find_inst).sum
  else IO.println (find_inst (String.join ls.toList))
