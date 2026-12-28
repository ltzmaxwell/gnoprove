package blbb184

type T struct{ n int }

type I interface{ Set(n int) }

/*@raw
function isz(t: Ref): Bool
  requires acc (t.T_n, wildcard)
{ t.T_n == 0 }
@*/

/*@
contract Zero() int
  requires owns(self.n) && isz(self)
  ensures  owns(self.n) && isz(self)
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

// @ requires owns(t.n) && isz(t)
// @ ensures owns(t.n) && isz(t) && result == 0
func (t *T) Get() int { return t.n }

// @ ensures result == 0
func R() int {
	t := &T{}
	return call(t, t.Get)
}
