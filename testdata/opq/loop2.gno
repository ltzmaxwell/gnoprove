package g1

import "x/lib"

/*@
predicate P(q *lib.T) { acc(q.X) }
@*/

// @ ensures res == 0
func G1() (res int) {
	q := &lib.T{}
	lib.Keep(q)
	v := q.X
	// @ fold acc(P(q))
	ok := v == 0 && lib.FireB()
	_ = ok
	// @ unfold acc(P(q))
	return q.X - v
}

// @ ensures res == 0
func G2() (res int) {
	q := &lib.T{}
	lib.Keep(q)
	v := q.X
	// @ fold acc(P(q))
	for i := 0; i < 1 && lib.FireB(); i++ {
	}
	// @ unfold acc(P(q))
	return q.X - v
}

// @ ensures res == 0
func G3() (res int) {
	q := &lib.T{}
	lib.Keep(q)
	v := q.X
	// @ fold acc(P(q))
	switch lib.FireI() {
	case 1:
	}
	// @ unfold acc(P(q))
	return q.X - v
}

func helper() { lib.Fire() }

// @ ensures res == 0
func G6() (res int) {
	q := &lib.T{}
	lib.Keep(q)
	v := q.X
	// @ fold acc(P(q))
	helper()
	// @ unfold acc(P(q))
	return q.X - v
}

// @ ensures res == 0
func G7() (res int) {
	q := &lib.T{}
	lib.Keep(q)
	v := q.X
	// @ fold acc(P(q))
	func() { lib.Fire() }()
	// @ unfold acc(P(q))
	return q.X - v
}

// @ ensures res == 0
func G8() (res int) {
	q := &lib.T{}
	lib.Keep(q)
	v := q.X
	// @ fold acc(P(q))
	x := []int{lib.FireI()}
	_ = x
	// @ unfold acc(P(q))
	return q.X - v
}

// @ ensures res == 0
func G9() (res int) {
	q := &lib.T{}
	lib.Keep(q)
	v := q.X
	// @ fold acc(P(q))
	for lib.FireI() == 0 {
	}
	// @ unfold acc(P(q))
	return q.X - v
}
