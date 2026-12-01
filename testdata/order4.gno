package c5

// Evaluation order, fourth set (T241). ret7, set and setS have contracts, so
// the claim alone decides: <Name> states an order the VM does NOT use (must
// fail), <Name>Ok states the VM's value.

type T struct{ X int }
type Q struct{ S string }

var out int
var iv any

// @ requires acc(p.X)
// @ ensures acc(p.X) && p.X == 7 && res0 == 7
func ret7(p *T) int { p.X = 7; return 7 }

// @ requires acc(p.X)
// @ ensures acc(p.X) && p.X == 7 && res0
func set(p *T) bool { p.X = 7; return true }

// @ requires acc(q.S)
// @ ensures acc(q.S) && q.S == "ab" && res0 == 0
func setS(q *Q) int { q.S = "ab"; return 0 }

// @ ensures res0 == a
func fst(a, b int) int { return a }

// @ ensures out == a
func h(a, b int) { out = a }

// @ ensures res0 == 2
func LenArg() int {
	q := &Q{}
	return fst(len(q.S), setS(q))
}

// @ ensures res0 == 0
func LenArgOk() int {
	q := &Q{}
	return fst(len(q.S), setS(q))
}

// @ ensures res0 == 0
func IdxConv() int {
	p := &T{}
	s := []int{0, 0, 0, 0, 0, 0, 0, 0, 0}
	s[int(p.X)] = ret7(p)
	return s[0]
}

// @ ensures res0 == 7
func IdxConvOk() int {
	p := &T{}
	s := []int{0, 0, 0, 0, 0, 0, 0, 0, 0}
	s[int(p.X)] = ret7(p)
	return s[0]
}

// @ ensures out == 7
func DeferConv() {
	p := &T{}
	defer h(int(p.X), ret7(p))
}

// @ ensures out == 0
func DeferConvOk() {
	p := &T{}
	defer h(int(p.X), ret7(p))
}

// @ ensures res0 == 7
func SwCase3() int {
	p := &T{}
	switch {
	case p.X == 0, set(p):
	}
	return p.X
}

// @ ensures res0 == 0
func SwCase3Ok() int {
	p := &T{}
	switch {
	case p.X == 0, set(p):
	}
	return p.X
}

// @ ensures res0 == 0
func PtrSwap() int {
	p := &T{}
	q := &T{}
	o := p
	p, p.X = q, 5
	_ = p
	return o.X
}

// @ ensures res0 == 5
func PtrSwapOk() int {
	p := &T{}
	q := &T{}
	o := p
	p, p.X = q, 5
	_ = p
	return o.X
}

// @ ensures res0 == 0
func setIv2() int { iv = 2; return 0 }

// @ ensures res0 == 2
func AssertArgBad() int {
	iv = 1
	return fst(iv.(int), setIv2())
}

// @ ensures res0 == 1
func AssertArgOk() int {
	iv = 1
	return fst(iv.(int), setIv2())
}
