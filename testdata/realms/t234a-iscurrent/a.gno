// PKGPATH: gno.land/r/demo/chalx

package chalx

// @ ensures res0.IsCurrent()
func Get(cur realm) realm {
	return cur
}

// @ ensures res0 == true
func Caller(cur realm) bool {
	r := Get(cross(cur))
	return r.IsCurrent()
}

// @ requires r.IsCurrent()
// @ requires !r.IsCurrent()
func Vac(cur realm, r realm) int {
	return 1
}
