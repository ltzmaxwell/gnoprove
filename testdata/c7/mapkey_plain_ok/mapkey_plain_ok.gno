package mapkey_plain_ok

type K struct{ n int }

// @ ensures found == true
func Lookup() (found bool) {
	m := map[K]int{}
	k := K{n: 5}
	m[k] = 1
	_, ok := m[k]
	return ok
}
