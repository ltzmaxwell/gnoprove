package main

func openOf(id string) int {
	v := deposits.Get(id)
	if v == nil {
		return 0
	}
	return int(v.(int64))
}

func main() {
	Deposit("a", 7719)
	Deposit("b", 1)
	first := Release("b")
	second := Release("b")
	println("release1", first, "release2", second, "held", held, "open(b)", openOf("b"))
}
