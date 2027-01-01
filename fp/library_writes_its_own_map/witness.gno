// PKGPATH: gno.land/p/demo/lwiom
package lwiom

var m = map[string]int{"a": 1}

// @ ensures result == 5
func F() int {
	m["a"] = 5
	return m["a"]
}
