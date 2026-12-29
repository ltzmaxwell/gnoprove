// PKGPATH: gno.land/r/x/slib185
package slib185

import "sort"

// @ invariant ownsAll(xs) && len(xs) == 2 && xs[0] == 3
var xs = []int{3, 1}

// @ ensures result == 3
func Total() int { return xs[0] }

type R interface{ Run() }

func Do(cur realm, r R) { r.Run() }

var stop = true

func Sorted() {
	sort.Ints(xs)
	if stop {
		panic("x")
	}
	xs = []int{3, 1}
}

type ints []int

func Converted() {
	y := ints(xs)
	y[0] = 1
	if stop {
		panic("x")
	}
	xs = []int{3, 1}
}
