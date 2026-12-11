(defun words (str &optional (so-far '()))
  (let ((pos (position #\Space str)))
    (if pos
      (words (subseq str (1+ pos)) (cons (subseq str 0 pos) so-far))
      (nreverse (cons str so-far)))))

(defun read-next-line (stream lines)
  (let ((line (read-line stream nil)))
    (if line
      (read-next-line stream (cons line lines))
      (nreverse lines))))

(defun read-lines (filename)
  (with-open-file (stream filename)
    (read-next-line stream '())))

(defun run-lines (acc lines)
  (if lines
    (run-lines (run-line acc (car lines)) (cdr lines))
    acc))

(defun run-line (acc line)
  (let* ((tokens (words line))
         (comp (nth 7 tokens))
         (pivot (nth 8 tokens))
         (op (nth 3 tokens)))
    (cond
      ((and (string= comp "<") (>= acc (parse-integer pivot))) acc)
      ((and (string= comp ">") (<= acc (parse-integer pivot))) acc)
      ((string= op "+") (+ acc (parse-integer (nth 4 tokens))))
      (t (- (parse-integer (nth 2 tokens)) acc)))))

(defun main ()
  (let* (
         (input-file (second *posix-argv*))
         (part (third *posix-argv*))
         (lines (read-lines input-file)))
    (format t "~D~%" (reduce #'run-line lines :initial-value 2026))))

(main)
