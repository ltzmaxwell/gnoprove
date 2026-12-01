// PKGPATH: gno.land/p/demo/peter

package peter

// Obj is a plain struct a realm can hold and hand out.
type Obj struct {
	N int
}

// F returns a closure that writes the struct the pointer names. The closure
// runs later, under the realm of the call that created it (borrow rule #3),
// so a creating call hands out its own object or asserts it may.
//
// @ requires owns(o.N)
func F(o *Obj) func() {
	return func() {
		o.N = 5
	}
}
