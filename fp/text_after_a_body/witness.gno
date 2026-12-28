package taab

/*@
pure func Pos(x int) int { x }
  ensures result > 0
@*/

// @ ensures result == Pos(n)
func F(n int) int { return n }
