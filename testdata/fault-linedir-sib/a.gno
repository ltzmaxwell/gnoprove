package ld

type T struct{ n int }

// @ requires acc(t.n)
// @ ensures  acc(t.n) && t.n == 1
func set(t *T) {
	t.n = 1
}
