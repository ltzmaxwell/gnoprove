// PKGPATH: gno.land/r/demo/wrvr183
package wrvr183

type T struct{ n int }

/*@
predicate Good(t *T) { owns(t.n) && t.n == 0 }
@*/

func New(n int) *T { return &T{n: n} }

func Val(n int) T { return T{n: n} }

// @ requires t != nil && cb != nil && owns(t.n)
// @ ensures result == 0
func F(t *T, cb func()) int {
	if t.n != 0 {
		return 0
	}
	// @ fold Good(t)
	cb()
	// @ unfold Good(t)
	return t.n
}
