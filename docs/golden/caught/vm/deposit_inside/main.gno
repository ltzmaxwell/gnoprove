package main

// Just inside Deposit's nopanic condition: amount 1, and an amount that
// brings held to exactly MaxInt64. Both calls return.
func main() {
	Deposit("a", 1)
	Deposit("b", 9223372036854775807-held)
	println("returned: held", held)
}
