// PKGPATH: gno.land/r/realmbyaswitchname
package realmbyaswitchname

var saved any

var n int

func id(x any) any {
	var w any
	switch v := x.(type) {
	case int:
		w = v
	default:
		w = v
	}
	return w
}

// @ ensures n == 5
func F(cur realm) {
	saved = id(cur)
	n = 5
}
