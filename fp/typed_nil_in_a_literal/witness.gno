package typednilinal

type T struct{ n int }
type W struct{ V any }

// @ ensures result == (W{p}.V == nil)
func F(p *T) bool { return p == nil }
