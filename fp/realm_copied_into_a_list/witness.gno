// PKGPATH: gno.land/r/realmcopiedintoalist
package realmcopiedintoalist

var saved []any

var n int

func mk(x any) []any {
	a := make([]any, 1)
	copy(a, []any{x})
	return a
}

// @ ensures n == 5
func F(cur realm) {
	saved = mk(cur)
	n = 5
}
