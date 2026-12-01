package structkinds

import "chain"

// A struct reached through a type alias, local or imported, is the struct
// it names; an elided element of a []*T, [N]*T or map[K]*T literal is &T{}.

type point struct {
	x int
	y int
}

type Pt = point

type Coin = chain.Coin

// @ ensures res0.x == a && res0.y == 0
func mkPt(a int) Pt {
	return Pt{x: a}
}

// The callee works on a copy: the caller's value is unchanged.
// @ ensures res0 == p.x
func copyPt(p Pt) int {
	q := p
	q.x = 7
	return p.x
}

// @ ensures res.Denom == d && res.Amount == n
func mkCoin(d string, n int64) (res Coin) {
	return Coin{Denom: d, Amount: n}
}

// @ ensures acc(res0.x) && res0.x == 1
func firstOfSlice() *point {
	s := []*point{{x: 1}, {x: 2}}
	return s[0]
}

// Two elided elements are two objects: a write to one is not seen in the other.
// @ ensures res0 == 1
func distinctElems() int {
	s := []*point{{x: 1}, {x: 1}}
	s[0].x = 5
	return s[1].x
}

// @ ensures acc(res0.y) && res0.y == 4
func lastOfArr() *point {
	a := [3]*point{{x: 1}, {x: 2}, {y: 4}}
	return a[2]
}

// @ ensures acc(res0.x) && res0.x == 3
func fromMap() *point {
	m := map[string]*point{"a": {x: 3}}
	return m["a"]
}
