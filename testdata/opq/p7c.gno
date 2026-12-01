package p7c

type T struct{ X int }

// literal body: captured parameter, opaque call inside
// @ requires acc(p.X)
// @ ensures acc(p.X) && res0 == 1
func Run(p *T, fire func()) int {
	f := func() int {
		p.X = 1
		fire()
		return p.X
	}
	return f()
}
