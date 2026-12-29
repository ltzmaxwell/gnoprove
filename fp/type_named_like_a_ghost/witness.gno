package typenamedlikeaghost

type lim uint8

/*@
pure func lim(n int) int { n }
@*/

// @ ensures result == int(lim(n))
func F(n int) int { return n }
