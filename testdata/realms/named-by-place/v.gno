// PKGPATH: gno.land/r/demo/wit
package wit

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

type L []int

type M map[string]int

type H struct{ F L }

var mine = []int{1, 2}

func take(l L)   {}
func ret() L     { return oth.S } // CUT
func own() L     { return mine }
func give(n int) {}

func F(cur realm) {
	var a L = oth.S // CUT
	a = oth.S       // CUT
	take(oth.S)     // CUT
	_ = H{F: oth.S} // CUT
	_ = []L{oth.S}  // CUT
	var m M = oth.M // CUT
	_ = append([]int{}, oth.NS...) // CUT
	var b []int = oth.S
	var c L = mine
	take(c[:0])
	give(oth.S[0])
	_, _, _, _ = a, b, c, m
}

type X struct{}

func (X) Get() []int { return oth.S }

type Y struct{ n int }

func (Y) Get() []int { return mine }

type Z struct{}

func (Z) Get() []int { return []int{1} }

func G(cur realm) {
	num.Read(X{})
	num.Set(Y{})
	num.Set(Z{})
	num.Set(X{}) // REFUSED
	num.SetAny(oth.N)
	num.SetAny(oth.I) // REFUSED
}
