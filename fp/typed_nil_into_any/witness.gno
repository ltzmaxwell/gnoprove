package typednilinto

type T struct{ n int }

// @ pure
func IsNil(v any) bool { return v == nil }

// @ ensures result == IsNil(p)
func F(p *T) bool { return p == nil }
