package main

func openOf(id string) int {
	v := deposits.Get(id)
	if v == nil {
		return 0
	}
	return int(v.(int64))
}

func main() {
	Deposit("a", 10)
	paid := Refund("a", 25)
	println("refund", paid, "held", held, "open(a)", openOf("a"))
}
