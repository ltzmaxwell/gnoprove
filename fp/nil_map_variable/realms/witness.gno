// PKGPATH: gno.land/r/x/aipl192
package aipl192

var m map[int]int

// @ ensures result == false
func IsNil() bool {
	if m != nil {
		_ = m[1]
	}
	return m == nil
}

func Drop(cur realm) { delete(m, 2) }
