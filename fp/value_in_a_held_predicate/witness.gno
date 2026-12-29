package viahp168

type T struct{ n int }

/*@
predicate Good(t *T) {
	acc(t.n) && t.n == 0
}
@*/

// @ requires t != nil
func (t *T) Set(n int) { t.n = n }

type I interface{ Set(n int) }

// @ ensures result == 0
func R() int {
	t := &T{}
	// @ fold Good(t)
	var i I = t
	i.Set(5)
	// @ unfold Good(t)
	return t.n
}
