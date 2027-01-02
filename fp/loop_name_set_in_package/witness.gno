// PKGPATH: gno.land/r/loopnamepkg
package loopnamepkg

var total int

// @ invariant total == 0

func Count() {
	a := [3]int{4, 7, 9}
	for total := 0; total < 1; total++ {
		for total = range a {
		}
	}
}

func Total() int { return total }
