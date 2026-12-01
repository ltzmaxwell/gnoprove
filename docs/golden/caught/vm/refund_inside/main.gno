package main

// Just inside Refund's nopanic condition: requested 1, on an open deposit
// and on an unknown id. Both calls return.
func main() {
	Deposit("a", 10)
	println("refund a", Refund("a", 1), "refund x", Refund("x", 1), "held", held)
}
