// PKGPATH: gno.land/r/demo/halfwaypointerclearedthroughitsaddress
package halfwaypointerclearedthroughitsaddress

// @ invariant total == 0
var total int

// @ ensures result == 0
func Total() int { return total }

type R interface{ Run() }

func Do(cur realm, r R) { r.Run() }

type T struct{ n string }

func Set() {
	p := &T{"a"}
	pp := &p
	_ = p.n
	*pp = nil
	total = 5
	_ = p.n
	total = 0
}
