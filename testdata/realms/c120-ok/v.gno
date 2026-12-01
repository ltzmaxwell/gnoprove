// PKGPATH: gno.land/r/gnoprove/realms/c120ok
// A crossing function's own cur is the top frame's cur: cross(cur) and
// cur.IsCurrent() both hold at entry (T120).
package c120ok

func Own(cur realm) bool {
	cross(cur)
	return cur.IsCurrent()
}
