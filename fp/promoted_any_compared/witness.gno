package promotedanyc

type T struct{ n int }
type B struct{ V any }
type A struct{ B }

// @ ensures result.V == p
func F(p *T) A {
	if p == nil {
		return A{}
	}
	return A{B{p}}
}
