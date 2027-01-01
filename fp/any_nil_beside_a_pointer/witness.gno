package anynilbesideapointer

type P struct{ n int }

// @ ensures !result
func F(p *P) bool { return any(nil) == p }
