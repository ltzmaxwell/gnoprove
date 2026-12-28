package tihwz

// @ invariant n == 0
var n int

var _ = cnt()

func cnt() int { n = 5; return 7 }

func init() { println("x") }
func init() { println("y") }

// @ ensures result == 0
func Look() int { return n }
