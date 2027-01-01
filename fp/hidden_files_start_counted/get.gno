package hfsc

var n int

// @ invariant n == 5

// @ ensures result == 5
func Get() int { return n }
