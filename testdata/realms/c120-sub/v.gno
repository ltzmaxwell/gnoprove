// PKGPATH: gno.land/r/gnoprove/realms/c120sub
// sub := cur.Sub("y") keeps cur's frame; a crossing function receiving it
// as a plain parameter cannot know it is its own frame (T120).
package c120sub

func Main(cur realm) {
	sub := cur.Sub("y")
	Use(cur, sub)
}

func Use(cur realm, sub realm) {
	cross(sub)
}
