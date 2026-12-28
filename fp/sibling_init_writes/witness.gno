package siw

// @ invariant n == 0

var n int

// @ ensures result == 0
func Look() int { return n }
