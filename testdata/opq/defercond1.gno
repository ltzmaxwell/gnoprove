package defercond1

import "x/lib"

// @ ensures acc(res0.X) && res0.X == 5
func TopEarlyBad(b bool) *lib.T {
	q := &lib.T{X: 1}
	if b {
		return q
	}
	defer func() { q.X = 5 }()
	return q
}

// @ ensures acc(res0.X) && (res0.X == 1 || res0.X == 5)
func TopEarlyOk(b bool) *lib.T {
	q := &lib.T{X: 1}
	if b {
		return q
	}
	defer func() { q.X = 5 }()
	return q
}

// @ ensures acc(res0.X) && (b ==> res0.X == 1)
func TopEarlyPrecise(b bool) *lib.T {
	q := &lib.T{X: 1}
	if b {
		return q
	}
	defer func() { q.X = 5 }()
	return q
}

// @ ensures acc(res0.X) && res0.X == 5
func TopCondBad(b bool) *lib.T {
	q := &lib.T{X: 1}
	if b {
		defer func() { q.X = 5 }()
	}
	return q
}

// @ ensures acc(res0.X) && (res0.X == 1 || res0.X == 5)
func TopCondOk(b bool) *lib.T {
	q := &lib.T{X: 1}
	if b {
		defer func() { q.X = 5 }()
	}
	return q
}

// @ ensures acc(res0.X) && (!b ==> res0.X == 1)
func TopCondPrecise(b bool) *lib.T {
	q := &lib.T{X: 1}
	if b {
		defer func() { q.X = 5 }()
	}
	return q
}
