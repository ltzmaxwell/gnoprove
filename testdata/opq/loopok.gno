package ok1

import "x/lib"

type S struct{ N int }

// (a) no call: a local and a field summed with an invariant
// @ requires acc(s.N) && s.N == 0
// @ ensures res == 3
func SumLoop(s *S) (res int) {
	res = 0
	// @ invariant acc(s.N) && 0 <= i && i <= 3 && res == i && s.N == i
	for i := 0; i < 3; i = i + 1 {
		res = res + 1
		s.N = s.N + 1
	}
	return
}

// @ pure
// @ ensures res0 == n
func same(n int) int { return n }

// (b) the body calls an own contracted pure helper
// @ ensures res == 3
func PureLoop() (res int) {
	res = 0
	// @ invariant 0 <= i && i <= 3 && res == i
	for i := 0; i < 3; i = i + 1 {
		res = res + 1
		_ = same(i)
	}
	return
}

// (c) an opaque call in the loop, then a write and read of the own field
// @ ensures res == 1
func OpaqueThenWrite() (res int) {
	q := &lib.T{}
	lib.Keep(q)
	for i := 0; i < 1; i = i + 1 {
		lib.Fire()
	}
	q.X = 1
	return q.X
}
