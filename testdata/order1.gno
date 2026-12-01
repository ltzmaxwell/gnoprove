package order1

import "x/lib"

// Evaluation order (T231): lib.Ret7(p) sets p.X = 7 and has no contract.
// Each claim holds only under the order the VM does NOT use: must fail.

// @ ensures res0 == 0
func Bin() int {
	p := &lib.T{}
	return (p.X + lib.Ret7(p)*0) - p.X
}

// @ ensures res0 == a
func fst(a, b int) int { return a }

// @ ensures res0 == 0
func Args() int {
	p := &lib.T{}
	return fst(p.X, lib.Ret7(p)) - p.X
}

type W struct{ X int }

// @ ensures res0 == w.X
func (w W) Get(_ int) int { return w.X }

// @ requires acc(p.X)
// @ ensures acc(p.X)
func setW(p *W) int {
	p.X = 7
	return 0
}

// @ ensures res0 == 0
func Recv() int {
	p := &W{}
	return (*p).Get(setW(p)) - p.X
}

// The VM reads p.X AFTER the call here (it returns 14): the claim is the
// read-before order.
// @ ensures res0 == 7
func OpAssign() int {
	p := &lib.T{}
	p.X += lib.Ret7(p)
	return p.X
}

// @ ensures res0 == 0
func Multi() int {
	p := &lib.T{}
	a, _ := p.X, lib.Ret7(p)
	return a - p.X
}

// @ ensures res0 == res1
func RetList() (int, int) {
	p := &lib.T{}
	return p.X, lib.Ret7(p)*0 + p.X
}

type S struct{ A, B int }

// @ ensures res0 == 0
func Lit() int {
	p := &lib.T{}
	s := S{A: p.X, B: lib.Ret7(p)}
	return s.A - p.X
}

// @ ensures res0 == 0
func Index() int {
	p := &lib.T{}
	m := map[int]int{0: 5}
	return m[p.X] + lib.Ret7(p)*0 - m[p.X]
}

var out int

// @ ensures out == a
func h(a, b int) { out = a }

// @ ensures out == res0
func Defer() int {
	p := &lib.T{}
	defer h(p.X, lib.Ret7(p))
	return p.X
}

// @ requires acc(p.X)
// @ ensures acc(p.X) && res0 == p.X
func ret7(p *lib.T) int {
	p.X = 7
	return 7
}

// @ ensures res0 == 1
func Cond() int {
	p := &lib.T{}
	if p.X == ret7(p) {
		return 1
	}
	return 0
}

// @ ensures res0 == 1
func Lazy() int {
	p := &lib.T{}
	if p.X == 0 && lib.Ret7(p) == 7 && p.X == 0 {
		return 1
	}
	return 0
}
