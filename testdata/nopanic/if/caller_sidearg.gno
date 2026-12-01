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

// @ ensures total == 9223372036854775807 && res0 == 5
// @ nopanic
func bump() int {
	total = 9223372036854775807
	return 5
}

// @ requires total >= 0 && total < 1000
// @ nopanic
func Add() { Deposit(bump()) }

func main() { println(total) }
