package g

import "x/lib"

// @ ensures acc(res0.X) && res0.X == 2
func GotoBad() *lib.T {
	q := &lib.T{X: 1}
	i := 0
L:
	defer func() { q.X = q.X + 1 }()
	i++
	if i < 2 {
		goto L
	}
	return q
}

// @ ensures acc(res0.X) && res0.X == 3
func GotoOk() *lib.T {
	q := &lib.T{X: 1}
	i := 0
L:
	defer func() { q.X = q.X + 1 }()
	i++
	if i < 2 {
		goto L
	}
	return q
}
