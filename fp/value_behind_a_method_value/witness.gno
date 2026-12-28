package vbamv168

type T struct{ n int }

type I interface{ Set(n int) }

// @ requires t != nil
func (t *T) Set(n int) { t.n = n }

/*@
contract Zero() int
  requires acc(self.n) && self.n == 0
  ensures  acc(self.n) && self.n == 0
  ensures  result == 0
@*/

// @ requires f is Zero
// @ ensures result == 0
func call(i I, f func() int) int {
	i.Set(5)
	return f()
}

// @ requires acc(t.n) && t.n == 0
// @ ensures acc(t.n) && t.n == 0 && result == 0
func (t *T) Get() int { return t.n }

// @ ensures result == 0
func R() int {
	t := &T{}
	return call(t, t.Get)
}
