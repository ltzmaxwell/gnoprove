package main

func F(i int, l int64, u uint64, b int8) (int, int64, uint64, int8) {
	return i + 1, l + 1, u + 1, b + 1
}

func main() {
	i, l, u, b := F(9223372036854775807, 9223372036854775807, 18446744073709551615, 127)
	println(i, l, u, b)
}
