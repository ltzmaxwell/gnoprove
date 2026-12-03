package mapkey_len

import "x/b"

type P struct{ e error }

// Body-side map ops refuse; spec-side has(m,k)/m[k] would otherwise prove.
// @ ensures res == 1
func Len() (res int) {
	m := map[P]int{}
	p := P{b.Err()}
	m[p] = 1
	m[p] = 2
	return len(m)
}
