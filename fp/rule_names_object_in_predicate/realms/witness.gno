// PKGPATH: gno.land/r/demo/rulepred
package rulepred

import "gno.land/p/demo/predbox"

type U struct{ p *predbox.Box }

var u *U

/*@
predicate Zero(x *U) { x != nil && owns(x.p) && x.p != nil && owns(x.p.N) && x.p.N == 0 }
@*/

// @ invariant Zero(u)

func init() {
	b := &predbox.Box{N: 0}
	u = &U{p: b}
	// @ fold Zero(u)
}

func Give() *predbox.Box {
	// @ unfold Zero(u)
	r := u.p
	// @ fold Zero(u)
	return r
}

// @ ensures result == 0
func Read(cur realm) int {
	// @ unfold Zero(u)
	r := u.p.N
	// @ fold Zero(u)
	return r
}
