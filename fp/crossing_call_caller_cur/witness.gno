// PKGPATH: gno.land/r/demo/chaly

package chaly

// @ ensures res0 == cur
func Get2(cur realm) realm {
	return cur
}

// @ ensures res0 == true
func Caller2(cur realm) bool {
	r := Get2(cross(cur))
	return r.IsCurrent()
}
