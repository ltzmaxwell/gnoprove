package main

// The rule's x is the float: x == x is false for a NaN.
//
// @ requires x > 0
func bug(x int, y float64) bool {
	if x > 0 {
		x := y
		// @ assert x == x
		return x == x
	}
	return true
}
