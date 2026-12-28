package aso

type In struct{ X int }
type T struct{ In In }

// @ requires owns(p.In)
// @ ensures owns(p.In) && p.In.X == 3 && result == 7
func (p *T) renew() int { p.In = In{3}; return 7 }

// @ ensures result == 10
func Add() int {
	p := &T{In{1}}
	p.In.X += p.renew()
	return p.In.X
}
