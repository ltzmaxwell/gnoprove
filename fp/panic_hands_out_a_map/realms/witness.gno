// PKGPATH: gno.land/r/demo/thrownmap
package thrownmap

import "gno.land/p/demo/calm"

var m = map[string]int{}

// @ invariant owns(m) && len(m) == 0

func Give(ok bool) {
	if !ok {
		panic(m)
	}
}

func Do(cur realm) { calm.V{F: Give}.Run() }

// @ ensures result == 0
func Read() int { return len(m) }
