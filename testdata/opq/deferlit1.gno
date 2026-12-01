package dl1

import "x/lib"

// @ ensures acc(res0.X) && res0.X == 1
func mk() *lib.T {
	q := &lib.T{}
	lib.Keep(q)
	q.X = 1
	return q
}

/*@
contract Mk() *lib.T
  requires true
  ensures acc(result.X) && result.X == 1
@*/

// @ requires cb is Mk
// @ ensures res0 == 1
func use(cb func() *lib.T) int {
	r := cb()
	return r.X
}

// (C1) a literal with an unnamed result and a deferred foreign opaque call.
// @ ensures res0 == 7
func C1Ok() int {
	return use(func() *lib.T {
		defer lib.Fire()
		return mk()
	})
}

// @ ensures res0 == 1
func C1Bad() int {
	return use(func() *lib.T {
		defer lib.Fire()
		return mk()
	})
}

// (a) the same with a NAMED result.
// @ ensures res0 == 7
func NamedOk() int {
	return use(func() (r *lib.T) {
		defer lib.Fire()
		return mk()
	})
}

// @ ensures res0 == 1
func NamedBad() int {
	return use(func() (r *lib.T) {
		defer lib.Fire()
		return mk()
	})
}

// (b) a literal returning a struct VALUE that holds the kept pointer.
/*@
contract MkH() lib.H
  requires true
  ensures acc(result.P.X) && result.P.X == 1
@*/

// @ requires cb is MkH
// @ ensures res0 == 1
func useH(cb func() lib.H) int {
	r := cb()
	return r.P.X
}

// @ ensures res0 == 7
func HValOk() int {
	return useH(func() lib.H {
		defer lib.Fire()
		return lib.H{P: mk()}
	})
}

// @ ensures res0 == 1
func HValBad() int {
	return useH(func() lib.H {
		defer lib.Fire()
		return lib.H{P: mk()}
	})
}

// (c) a literal with a defer of an OWN function that reaches lib.Fire.
func ownFire() {
	lib.Fire()
}

// @ ensures res0 == 7
func OwnOk() int {
	return use(func() *lib.T {
		defer ownFire()
		return mk()
	})
}

// @ ensures res0 == 1
func OwnBad() int {
	return use(func() *lib.T {
		defer ownFire()
		return mk()
	})
}

// (e) a top-level METHOD with a deferred opaque call and a hoisted return.
type M struct{ n int }

// @ ensures acc(res0.X) && res0.X == 1
func (m *M) GBad() *lib.T {
	defer lib.Fire()
	return mk()
}

// @ ensures acc(res0.X) && res0.X == 7
func (m *M) GOk() *lib.T {
	defer lib.Fire()
	return mk()
}

// (f) a literal whose deferred call is a closure writing a captured pointer.
// @ requires acc(p.X) && p.X == 1
// @ ensures acc(p.X) && p.X == 1 && res0 == 1
func WBad(p *lib.T) int {
	return use(func() *lib.T {
		defer func() { p.X = 7 }()
		return p
	})
}

// @ requires acc(p.X) && p.X == 1
// @ ensures acc(p.X) && p.X == 7 && res0 == 7
func WOk(p *lib.T) int {
	return use(func() *lib.T {
		defer func() { p.X = 7 }()
		return p
	})
}
