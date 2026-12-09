(de subl (list start len)
  (head len (nth list start)))

(de substr (str start len)
  (pack (subl (chop str) start len)))

(de password (seed step start len)
  (if (>= (length seed) (+ start len))
      (substr seed start len)
      (password 
        (pack seed (reverse (subl (chop seed) step step)))
        (+ step 1)
        start
        len)))

(let (F (opt) P (opt))
  (in F 
    (let (
      seed (trim (nth (line) 7))
      start (format (nth (line) 17))
      len (format (nth (line) 18)))
    (prinl (password seed 1 start len)))))

(bye)
