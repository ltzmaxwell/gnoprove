package main

type amount int

// The rule's v is the outer amount, 3, not the first block's int, 7.
//
// @ requires n > 0
func bug(n int) int {
	if n > 0 {
		v := 7
		n = v
	} else {
		return 0
	}
	v := amount(3)
	// @ assert v == 7
	return int(v)
}
