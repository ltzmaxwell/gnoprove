// PKGPATH: gno.land/r/demo/previousrealmisthecallersownvalue
package previousrealmisthecallersownvalue

// @ ensures result == cur.Previous()
func Prev(cur realm) realm {
	return cur.Previous()
}

// @ ensures result
func Same(cur realm) bool {
	return Prev(cross(cur)) == cur
}

// @ ensures result
func Current(cur realm) bool {
	return Prev(cross(cur)).IsCurrent()
}
