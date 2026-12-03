package mapkey_param

import "x/b"

type P struct{ e error }

// Body-side map ops refuse; spec-side has(m,k)/m[k] would otherwise prove.
// @ requires acc(m)
// @ ensures res == true
func Lookup(m map[P]int) (res bool) {
	p := P{b.Err()}
	m[p] = 1
	_, ok := m[p]
	return ok
}
