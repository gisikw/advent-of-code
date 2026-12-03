import ballerina/io;

configurable string inputFile = ?;
configurable string part = ?;

public function main() returns error? {
    string[] lines = check io:fileReadLines(inputFile);
    int sum = 0;
    int size = lines.length();
    foreach var row in 0..<size {
      foreach var col in 0..<size {
        if (lines[row][col] == "#" && col < size - 1) {
          foreach var col2 in col+1..<size {
            if (lines[row][col2] == "#") {
              int row2 = row+col2-col;
              if (row2 < size && lines[row2][col] == "#" && lines[row2][col2] == "#") {
                sum += 1;
              }
            }
          }
          if (part == "2" && col < size - 1) {
            foreach var row2 in row+1..<lines.length() {
              foreach var col2 in col+1..<size {
                if (lines[row2][col2] == "#") {
                  int dx = col2 - col;
                  int dy = row2 - row;
                  int col3 = col2 - dy;
                  int row3 = row2 + dx;
                  int col4 = col - dy;
                  int row4 = row + dx;
                  if (col3 >= 0 && col3 < size && row3 >= 0 && row3 < size &&
                      col4 >= 0 && col4 < size && row4 >= 0 && row4 < size &&
                      lines[row3][col3] == "#" && lines[row4][col4] == "#") {
                    sum += 1;
                  }
                }
              }
            }
          }
        }
      }
    }
    io:println(sum);
}
