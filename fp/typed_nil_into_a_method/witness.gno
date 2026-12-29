package typednilinto

type T struct{ n int }
type I struct{ k int }

// @ pure
func (i I) IsNil(v any) bool { return v == nil }

// @ ensures result == i.IsNil(p)
func F(i I, p *T) bool { return p == nil }
