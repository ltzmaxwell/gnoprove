// PKGPATH: gno.land/r/gnoprove/realms/c122localname
package c122localname

// Call is a crossing function whose locals take every bare name the frame
// model once used: realmAddr, realmPath, prev, origin, top and frameOf must
// not shadow a model declaration (T122 round 5).
func Call(cur realm) {
	cross(cur)
	realmAddr := 0
	realmPath := 1
	prev := 2
	origin := 3
	top := 4
	frameOf := 5
	_ = realmAddr
	_ = realmPath
	_ = prev
	_ = origin
	_ = top
	_ = frameOf
	a := cur.Address()
	p := cur.PkgPath()
	q := cur.Previous()
	_ = a
	_ = p
	_ = q
}
