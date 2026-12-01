package g1

import "x/lib"

func h() { lib.Fire() }

// @ ensures true
func hc() { lib.Fire() }

// @ ensures res0 == 0
func G1() int {
	q := &lib.T{}
	lib.Keep(q)
	q.X = 0
	for i := 0; i < 1; i++ {
		h()
	}
	return q.X
}

// @ ensures res0 == 0
func G2() int {
	q := &lib.T{}
	lib.Keep(q)
	q.X = 0
	for i := 0; i < 1; i++ {
		hc()
	}
	return q.X
}

// @ requires acc(q.X)
// @ ensures acc(q.X) && q.X == 0
func G3(q *lib.T) {
	lib.Keep(q)
	q.X = 0
	for i := 0; i < 1; i++ {
		defer lib.Fire()
	}
}

// @ ensures res0 == 0
func G5() int {
	q := &lib.T{}
	lib.Keep(q)
	q.X = 0
	f := lib.Fire
	for i := 0; i < 1; i++ {
		f()
	}
	return q.X
}

// @ requires acc(q.X)
// @ ensures acc(q.X) && q.X == 0
func G6(q *lib.T) {
	lib.Keep(q)
	q.X = 0
	for i := 0; i < 1; i++ {
		hc()
		return
	}
}

// @ requires acc(q.X)
// @ ensures acc(q.X) && q.X == 0
func G7(q *lib.T) {
	lib.Keep(q)
	q.X = 0
	for i := 0; i < 1; i++ {
		for j := 0; j < 1; j++ {
			lib.Fire()
		}
		return
	}
}
