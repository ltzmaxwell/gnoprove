// PKGPATH: gno.land/r/realmbyacheckedread
package realmbyacheckedread

var saved any

var n int

func id(x any) any {
	m := map[string]any{"a": x}
	var w, ok = m["a"]
	if !ok {
		return nil
	}
	return w
}

// @ ensures n == 5
func F(cur realm) {
	saved = id(cur)
	n = 5
}
