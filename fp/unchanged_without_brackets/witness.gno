package uwb

var a, b bool

// @ ensures unchanged(a || b)
func F() { a = true }
