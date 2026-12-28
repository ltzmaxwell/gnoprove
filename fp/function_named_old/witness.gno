package fno

// @ pure
func old(n int) int { return n + 1 }

// @ ensures result == old(n)
func F(n int) int { return n }
