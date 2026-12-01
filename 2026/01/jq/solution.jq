[inputs] | group_by(.) | sort_by(if $part=="1" then -length else length end) | .[0:3] | map(.[0]) | map(tonumber) | reduce .[] as $item (1; . * $item)
