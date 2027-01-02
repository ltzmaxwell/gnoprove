package num

type E struct{ N int }

type P struct{ E }

type W struct{ *P }

func (e *E) SetN(n int) { e.N = n }

func (e *E) Self() *E { return e }

// Out gives out a place inside p.
func (p *P) Out() *E {
	w := W{p}
	return w.Self()
}
