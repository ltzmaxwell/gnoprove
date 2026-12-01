package main

var total int

// @ requires n >= 0
// @ nopanic if total <= 9223372036854775807 - n
func Deposit(n int) {
	if total+n < total {
		panic("overflow")
	}
	total += n
}

// @ requires x >= 0
// @ nopanic
func Add(x int) { Deposit(x) }

func main() { Add(1) }
