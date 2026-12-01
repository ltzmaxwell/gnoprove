// PKGPATH: gno.land/r/gnoprove/realms/c120iscurrent
// `!cur.IsCurrent()` must negate the parenthesised frame equality, not
// `frameOf(cur)` (T120 round 5).
package c120iscurrent

func Main(cur realm) bool {
	if !cur.IsCurrent() {
		panic("x")
	}
	ok := cur.IsCurrent() && true
	return ok
}
