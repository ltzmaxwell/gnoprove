package clib182

type T struct{ n int }

type I interface{ Set(n int) }

/*@
predicate Own(t *T) { acc(t.n) }

contract Zero() int
  requires (acc(Own(self)) && (unfolding acc(Own(self)) in self.n == 0)) && true
  ensures  (acc(Own(self)) && (unfolding acc(Own(self)) in self.n == 0)) && true
  ensures  result == 0
@*/

// @ requires t != nil && owns(t.n)
// @ ensures owns(t.n)
func (t *T) Set(n int) { t.n = n }

// @ requires f is Zero
// @ ensures result == 0
func call(i I, f func() int) int {
	i.Set(5)
	return f()
}

// @ requires acc(Own(t)) && (unfolding acc(Own(t)) in t.n == 0)
// @ ensures (acc(Own(t)) && (unfolding acc(Own(t)) in t.n == 0)) && result == 0
func (t *T) Get() int {
	// @ unfold Own(t)
	r := t.n
	// @ fold Own(t)
	return r
}

// @ ensures result == 0
func R() int {
	t := &T{}
	// @ fold Own(t)
	return call(t, t.Get)
}
