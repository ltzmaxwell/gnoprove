package variablenamedold

var old = func(n int) int { return 7 }

// @ ensures result == old(n)
func F(n int) int { return n }
