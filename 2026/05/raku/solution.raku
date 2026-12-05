#!/usr/bin/env raku

sub press($val, $button) {
  if $button ~~ '[bksp]' {
    ($val / 10).floor;
  } elsif $button ~~ '[oct]' {
    +$val.base(8);
  } elsif $button ~~ / \*(\d) / {
    $val * $0;
  } elsif $button ~~ / \/(\d) / {
    ($val / $0).floor;
  } elsif $button ~~ / (\d)\-\>(\d) / {
    +$val.subst($0, $1, :g);
  } elsif $button ~~ / (\d) / {
    $val * 10 + $0;
  } else {
    die "Uh oh";
  }
}

sub MAIN($input-file, $part) {
  my @lines = $input-file.IO.lines;
  my @buttons = @lines.split(" ");

  if $part == "1" {
    my @combos = [];
    for @buttons -> $first {
      @combos.push([$first]);
      for @buttons -> $second {
        @combos.push([$first, $second]);
        for @buttons -> $third {
          @combos.push([$first, $second, $third]);
        }
      }
    }
    my $values = SetHash.new;
    for @combos -> @combo {
      my $state = 0;
      for @combo -> $button {
        $state = press($state, $button);
      }
      $values.set($state);
    }
    say $values.keys.sum;
  } else {
    my $seen = <0>.SetHash;
    my @queue is Array[Int] = 0;
    while (my $state = @queue.shift).defined {
      for @buttons -> $button {
        my $candidate = press($state, $button);
        if $candidate < 10000 && $candidate ∉ $seen {
          $seen.set($candidate);
          @queue.push($candidate);
        }
      }
    }
    say $seen.keys.sum;
  }
}
