package wsfo169

type T struct{ n int }

/*@
predicate Good(t *T) {
	acc(t.n) && t.n == 0
}
@*/

// @ ensures result != nil
func New(n int) *T { return &T{n: n} }

// @ requires cb != nil
// @ ensures result == 0
func F(cb func(*T)) int {
	t := &T{}
	// @ fold Good(t)
	cb(t)
	// @ unfold Good(t)
	return t.n
}
