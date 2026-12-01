package defercond2

import "x/lib"

/*@
contract P1() *lib.T
  requires true
  ensures acc(result.X) && result.X == 1

contract P5() *lib.T
  requires true
  ensures acc(result.X) && result.X == 5

contract PB() *lib.T
  requires true
  ensures acc(result.X) && (result.X == 1 || result.X == 5)
@*/

// @ requires cb is P1
func useP1(cb func() *lib.T) int { r := cb(); return r.X }

// @ requires cb is P5
func useP5(cb func() *lib.T) int { r := cb(); return r.X }

// @ requires cb is PB
func usePB(cb func() *lib.T) int { r := cb(); return r.X }

func EarlyBad(b bool) int {
	return useP5(func() *lib.T { q := &lib.T{X: 1}; if b { return q }; defer func() { q.X = 5 }(); return q })
}

func CondBad(b bool) int {
	return useP5(func() *lib.T { q := &lib.T{X: 1}; if b { defer func() { q.X = 5 }() }; return q })
}

func BareNamedBad() int {
	return useP1(func() (r *lib.T) { q := &lib.T{X: 1}; lib.Keep(q); defer lib.Fire(); r = q; return })
}

func LoopZeroBad(n int) int {
	return useP5(func() *lib.T { q := &lib.T{X: 1}; for i := 0; i < n; i++ { defer func() { q.X = 5 }() }; return q })
}

func EarlyOk(b bool) int {
	return usePB(func() *lib.T { q := &lib.T{X: 1}; if b { return q }; defer func() { q.X = 5 }(); return q })
}

func CondOk(b bool) int {
	return usePB(func() *lib.T { q := &lib.T{X: 1}; if b { defer func() { q.X = 5 }() }; return q })
}
