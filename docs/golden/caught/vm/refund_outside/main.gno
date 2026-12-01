package main

// Just outside Refund's nopanic condition: requested 0 panics.
func main() {
	Deposit("a", 10)
	Refund("a", 0)
	println("unreachable")
}
