char at (char[,] grid, int row, int col) {
  if (row < 0 || row >= grid.length[0] || col < 0 || col >= grid.length[1]) {
    return 'X';
  } else {
    return grid[row,col];
  }
}

void main (string[] args) {
    var input_file = args[1];
    var part = args[2];

    int64 total = 0;
    var queue = new GenericSet<string>(str_hash, str_equal);

    string[] rows;
    string contents = "";
    try {
      FileUtils.get_contents(input_file, out contents);
    } catch (FileError e) {
      stderr.printf("%s\n", e.message);
    }
    rows = contents.split("\n");
    var grid = new char[rows.length,rows[0].length];

    for (int row = 0; row < rows.length; row++) {
      for (int col = 0; col < rows[0].length; col++) {
        grid[row,col] = rows[row][col];
        queue.add("%d,%d".printf(row,col));
      }
    }

    if (grid[0,0] == '.') grid[0,0] = 'F';
    if (grid[grid.length[0]-2,0] == '.') grid[grid.length[0]-2,0] = 'L';
    if (grid[0,grid.length[1]-1] == '.') grid[0,grid.length[1]-1] = '7';
    if (grid[grid.length[0]-2,grid.length[1]-1] == '.') grid[grid.length[0]-2,grid.length[1]-1] = 'J';

    while (queue.length > 0) {
      string node = queue.get_values().first().data;
      queue.remove(node);

      var coord = node.split(",");
      int row = int.parse(coord[0]);
      int col = int.parse(coord[1]);

      if (grid[row,col] == '.') {
        var l = at(grid,row,col-1);
        var u = at(grid,row-1,col);
        var r = at(grid,row,col+1);
        var d = at(grid,row+1,col);

        if (l != '.' || u != '.' || r != '.' || d != '.') {
          var lc = (l == '-' || l == 'L' || l == 'F');
          var uc = (u == '|' || u == '7' || u == 'F');
          var rc = (r == '-' || r == '7' || r == 'J');
          var dc = (d == '|' || d == 'J' || d == 'L');

          var options = new List<char> ();
          options.append('L');
          options.append('F');
          options.append('7');
          options.append('J');
          options.append('-');
          options.append('|');

          if (lc) {
            options.remove('L');
            options.remove('F');
            options.remove('|');
          } else if (l != '.') {
            options.remove('7');
            options.remove('J');
            options.remove('-');
          }

          if (uc) {
            options.remove('-');
            options.remove('F');
            options.remove('7');
          } else if (u != '.') {
            options.remove('|');
            options.remove('J');
            options.remove('L');
          }

          if (rc) {
            options.remove('7');
            options.remove('J');
            options.remove('|');
          } else if (r != '.') {
            options.remove('F');
            options.remove('L');
            options.remove('-');
          }

          if (dc) {
            options.remove('L');
            options.remove('J');
            options.remove('-');
          } else if (d != '.') {
            options.remove('F');
            options.remove('7');
            options.remove('|');
          }

          if (options.length() == 1) {
            grid[row,col] = options.first().data;
          }
        }
        
        if (grid[row,col] != '.') {
          if (at(grid,row,col-1) == '.') queue.add("%d,%d".printf(row,col-1));
          if (at(grid,row-1,col) == '.') queue.add("%d,%d".printf(row-1,col));
          if (at(grid,row+1,col) == '.') queue.add("%d,%d".printf(row+1,col));
          if (at(grid,row,col+1) == '.') queue.add("%d,%d".printf(row,col+1));
        }
      }

      int pf = row + (1000 * col) + 1;
      switch (grid[row,col]) {
        case '|':
          total += 2 * pf;
          break;
        case '-':
          total += 3 * pf;
          break;
        case 'F':
          total += 5 * pf;
          break;
        case '7':
          total += 7 * pf;
          break;
        case 'L':
          total += 11 * pf;
          break;
        case 'J':
          total += 13 * pf;
          break;
      }
    }

    stdout.printf(total.to_string());
    stdout.printf("\n");
}
