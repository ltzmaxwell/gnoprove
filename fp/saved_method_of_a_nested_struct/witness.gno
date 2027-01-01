package smnest

type N int

// @ requires s != nil
func (s *N) Set() { *s = 9 }

type S struct{ X N }

// @ requires s != nil
func (s *S) Put() { s.X = 9 }

type D struct{ in S }

// @ ensures result == 6
func P() int {
	d := D{in: S{3}}
	f := d.in.Put
	d.in.X = 6
	f()
	return int(d.in.X)
}
