// PKGPATH: gno.land/r/x/aipl187
package aipl187

// @ invariant owned(xs) && ownsAll(xs) && len(xs) == 1 && xs[0] == 0
var xs = []int{0}

// @ ensures result == 0
func Total() int { return xs[0] }

type R interface{ Run() }

func Do(cur realm, r R) { r.Run() }

var stop = true

func Bad() {
	_ = append(xs[:0], 5)
	if stop {
		panic("x")
	}
	xs = []int{0}
}
