package main

// Just outside Deposit's nopanic condition: amount 0, and one more than
// MaxInt64 - held. Each call panics; try reports the panic.
func try(id string, amount int) {
	defer func() { println("Deposit", amount, "panics:", recover()) }()
	Deposit(id, amount)
	println("Deposit", amount, "returned")
}

func main() {
	try("a", 0)
	Deposit("b", 5)
	try("c", 9223372036854775807-held+1)
	println("held", held)
}
