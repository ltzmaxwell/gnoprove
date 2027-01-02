// PKGPATH: gno.land/r/realminalistcopiedbyname
package realminalistcopiedbyname

var saved any

var n int

// @ ensures n == 5
func F(cur realm) {
	l := make([]any, 1)
	k := l
	copy(k, []any{cur})
	saved = l[0]
	n = 5
}
