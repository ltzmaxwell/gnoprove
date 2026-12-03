package mapkey_nest

import "x/b"

type K struct{ q struct{ e error } }

// Body-side map ops refuse; spec-side has(m,k)/m[k] would otherwise prove.
// @ ensures res == true
func Get() (res bool) {
	m := map[K]int{}
	k := K{q: struct{ e error }{e: b.Err()}}
	m[k] = 1
	_, ok := m[k]
	return ok
}
