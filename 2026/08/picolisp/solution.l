(de find-step (target seed)
  (let x (- target (+ (length seed) 1))
    (inc (/ (- (sqrt (+ 1 (* 8 x))) 1) 2))))

(de termial (n)
  (/ (* n (+ 1 n)) 2))

(de val-at-index (i seed)
  (let l (length seed)
    (if (<= i l)
      (get (chop seed) i)
      (let (step (find-step i seed)
            t (termial (- step 1))
            o (- i (+ t l))
            pos (- (+ step step) o))
        (val-at-index pos seed)))))

(de password (seed start len)
  (let (
    nums (range start (+ start (- len 1)))
    cs (mapcar val-at-index nums seed))
    (pack cs)))

(let (F (opt) P (opt))
  (in F 
    (let (
      seed (pack (trim (nth (line) 7)))
      start (format (nth (line) 17))
      len (format (nth (line) 18)))
    (prinl (password seed (+ (if (= 1 (format P)) 0 100000000000000) start) len)))))

(bye)
