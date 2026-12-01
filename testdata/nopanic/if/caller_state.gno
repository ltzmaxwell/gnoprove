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

// @ requires total >= 0 && total < 1000
// @ nopanic
func Add() {
	total = 9223372036854775807
	Deposit(5)
}

func main() { println(total) }
