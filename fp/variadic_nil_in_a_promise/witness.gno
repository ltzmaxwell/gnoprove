package gatherednil

type T struct{ n int }

// @ pure
func None(xs ...*T) bool { return xs == nil }

// @ requires p == nil
// @ ensures result == None(p)
func F(p *T) bool { return true }
