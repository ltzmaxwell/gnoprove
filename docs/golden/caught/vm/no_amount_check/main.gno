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
	Deposit("x", -5)
	println("after bad deposit: held", held, "open(x)", openOf("x"))
	paid := Release("a")
	println("release", paid, "held", held)
}
