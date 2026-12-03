package mapkey_errkey

import "x/b"

// Body-side map ops refuse; spec-side has(m,k)/m[k] would otherwise prove.
// @ ensures res == true
func Get() (res bool) {
	m := map[error]int{}
	k := b.Err()
	m[k] = 1
	_, ok := m[k]
	return ok
}
