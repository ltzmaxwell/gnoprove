package nest2

import "x/fnlib2"

type T struct{ N int }

// @ requires acc(p.N)
// @ ensures  acc(p.N) && res0 == 0
func FieldPtr(p *T) int {
	p.N = 0
	fnlib2.TakeH(fnlib2.H{F: func() { p.N = 5 }})
	return p.N
}

// @ requires acc(p.N)
// @ ensures  acc(p.N) && res0 == 0
func SlicePtr(p *T) int {
	p.N = 0
	fnlib2.TakeSlice([]func(){func() { p.N = 6 }})
	return p.N
}

// @ requires acc(p.N)
// @ ensures  acc(p.N) && res0 == 0
func RecvPtr(p *T) int {
	r := fnlib2.NewR()
	r.Add(func() { p.N = 7 })
	p.N = 0
	r.Serve()
	return p.N
}

// @ ensures res0 == 0
func RecvLocal() int {
	x := 0
	r := fnlib2.NewR()
	r.Add(func() { x = 8 })
	r.Serve()
	return x
}
