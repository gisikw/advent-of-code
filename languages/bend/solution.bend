def main(input_file, part):
  with IO:
    bytes <- IO/FS/read_file(input_file)
    lines = String/split(String/decode_utf8(Result/unwrap(bytes)), '\n')
    (count, lines) = List/length(lines)
    * <- IO/print("Received ")
    * <- IO/print(u24/to_string(count))
    * <- IO/print(" lines of input for part ")
    * <- IO/print(u24/to_string(part))
    * <- IO/print("\n")
    return wrap(0)
