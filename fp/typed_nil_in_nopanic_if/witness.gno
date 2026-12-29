package typednilinno

type T struct{ n int }

// @ pure
func IsNil(v any) bool { return v == nil }

// @ requires !IsNil(p)
// @ nopanic
func F(p *T) int { return 1 }

// @ nopanic if !IsNil(p)
func G(p *T) int {
	if p == nil {
		panic("nil")
	}
	return 1
}
