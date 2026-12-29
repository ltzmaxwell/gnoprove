package ghostresulta

type T struct{ n int }

/*@
pure func up(p *T) any { p }
@*/

// @ ensures result == (up(p) == nil)
func F(p *T) bool { return p == nil }
