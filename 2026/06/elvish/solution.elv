use str
use math

var f p = $args[0] $args[1]

var edges = [&]
for line [(from-lines < $f)] {
  var src dsts = (str:split - $line)
  for dst [(str:split , $dsts)] {
    var src_out = []; nop ?(set src_out = $edges[$src])
    var dst_out = []; nop ?(set dst_out = $edges[$dst])
    if (not (has-value $src_out $dst)) {
      set edges[$src] = [$dst $@src_out]
    }
    if (not (has-value $dst_out $src)) {
      set edges[$dst] = [$src $@dst_out]
    }
  }
}

var corners = []
for node [(keys $edges)] {
  if (== 2 (count $edges[$node])) {
    set corners = [[$node] $@corners]
  }
}

if (== $p "1") {
  while (not (== $corners[0][0] $corners[1][0] $corners[2][0] $corners[3][0])) {
    for i [0 1 2 3] {
      var corner = $corners[$i]
      var neighbors = [(keep-if {|n| not (has-value $corner $n)} $edges[$corner[0]])]
      var next = (keep-if {|n| and (!= $corner[0] $n) (has-value $edges[$neighbors[0]] $n)} $edges[$neighbors[1]])
      set corners[$i] = [$next $@neighbors $@corner]
    }
  }
  echo $corners[0][0]
} else {
  var layer = $edges[$corners[0][0]]
  var grid = [
    &$corners[0][0]=[0 0]
    &$layer[0]=[0 1]
    &$layer[1]=[1 0]
  ]

  while (not (eq $true (has-key $grid 1) (has-key $grid 2) (has-key $grid 3) (has-key $grid 2026))) {
    var next_layer = []
    var size = (count $layer)

    if (> $size 1) {
      var left = [(keep-if { |n| not (has-value $edges[$layer[1]] $n) } $edges[$layer[0]])]
      if (> (count $left) 0) {
        set grid[$left[0]] = [0 (+ 1 $grid[$layer[0]][1])]
        set next_layer = [$left[0]]
      }
    }

    var i = 0
    while (< $i (- $size 1)) {
      var shared = [(keep-if { |n| and (has-value $edges[$layer[$i]] $n) (not (has-key $grid $n)) } $edges[$layer[(+ 1 $i)]])]
      if (> (count $shared) 0) {
        set grid[$shared[0]] = [$grid[$layer[(+ 1 $i)]][0] $grid[$layer[$i]][1]]
        set next_layer = [$@next_layer $shared[0]]
      }
      set i = (+ 1 $i)
    }

    if (> $size 1) {
      var bottom = [(keep-if { |n| not (has-value $edges[$layer[(- $size 2)]] $n) } $edges[$layer[(- $size 1)]])]
      if (> (count $bottom) 0) {
        set grid[$bottom[0]] = [(+ 1 $grid[$layer[(- $size 1)]][0]) 0]
        set next_layer = [$@next_layer $bottom[0]]
      }
    }
  
    set layer = $next_layer
  }

  var a = $grid[1]
  var b = $grid[2]
  var c = $grid[3]
  var d = $grid[2026]

  while $true {
    set a = [(* -1 $a[1]) $a[0]]
    set b = [(* -1 $b[1]) $b[0]]
    set c = [(* -1 $c[1]) $c[0]]
    set d = [(* -1 $d[1]) $d[0]]

    var dx = (- 47 $a[0])
    var dy = (- 30 $a[1])

    if (and (== (+ $b[0] $dx) 29) (== (+ $b[1] $dy)) (== (+ $c[0] $dx)) (== (+ $c[1] $dy))) {
      echo (+ $d[0] $dx)","(+ $d[1] $dy)
      break
    }

    set a = [$a[0] (* -1 $a[1])]
    set b = [$b[0] (* -1 $b[1])]
    set c = [$c[0] (* -1 $c[1])]
    set d = [$d[0] (* -1 $d[1])]

    set dx = (- 47 $a[0])
    set dy = (- 30 $a[1])

    if (and (== (+ $b[0] $dx) 29) (== (+ $b[1] $dy)) (== (+ $c[0] $dx)) (== (+ $c[1] $dy))) {
      echo (+ $d[0] $dx)","(+ $d[1] $dy)
      break
    }

    set a = [$a[0] (* -1 $a[1])]
    set b = [$b[0] (* -1 $b[1])]
    set c = [$c[0] (* -1 $c[1])]
    set d = [$d[0] (* -1 $d[1])]
  }
}
