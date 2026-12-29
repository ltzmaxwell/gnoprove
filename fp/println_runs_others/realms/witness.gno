// PKGPATH: gno.land/r/x/pro171
package pro171

// @ invariant total == 0
var total int

// @ ensures result == 0
func Total() int { return total }

var stop = true

func Set() {
	total = 5
	if stop {
		panic("x")
	}
	total = 0
}

func Do(cur realm, e any) { println(e) }
