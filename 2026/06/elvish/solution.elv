use str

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
  echo "!aoc skip"
  echo "Not yet implemented"
}
