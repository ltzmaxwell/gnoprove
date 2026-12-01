package c1b

// Evaluation order, third set (T241). ret7 has a contract, so the claim alone
// decides: <Name> states an order the VM does NOT use (must fail), <Name>Ok
// states the VM's value.

type T struct{ X int }
type W struct{ X, Y int }
type Q struct{ S string }

// @ requires acc(p.X)
// @ ensures acc(p.X) && p.X == 7 && res0 == 7
func ret7(p *T) int { p.X = 7; return 7 }

// @ ensures res0 == a
func fst(a, b int) int { return a }

// @ ensures res0 == a
func fstW(a W, b int) W { return a }

// @ ensures res0 == a
func fstS(a, b string) string { return a }

// @ requires acc(a.X)
// @ ensures acc(a.X) && a.X == old(a.X) && res0 == a.X
func fstP(a *T, b int) int { return a.X }

// @ ensures res0 == 14
func Conv() int {
	p := &T{}
	return int(int64(p.X) + int64(ret7(p)))
}

// @ ensures res0 == 7
func ConvOk() int {
	p := &T{}
	return int(int64(p.X) + int64(ret7(p)))
}

// @ ensures res0 == 7
func ConvArg() int {
	p := &T{}
	return fst(int(p.X), ret7(p))
}

// @ ensures res0 == 0
func ConvArgOk() int {
	p := &T{}
	return fst(int(p.X), ret7(p))
}

// @ ensures res0 == 7
func LitArg() int {
	p := &T{}
	return fstW(W{p.X, 0}, ret7(p)).X
}

// @ ensures res0 == 0
func LitArgOk() int {
	p := &T{}
	return fstW(W{p.X, 0}, ret7(p)).X
}

// @ ensures res0 == 7
func SwCase() int {
	p := &T{}
	tag := 1
	switch tag {
	case 1, ret7(p):
	}
	return p.X
}

// @ ensures res0 == 0
func SwCaseOk() int {
	p := &T{}
	tag := 1
	switch tag {
	case 1, ret7(p):
	}
	return p.X
}

// @ ensures res0 == 0
func SwTag() int {
	p := &T{}
	switch p.X {
	case ret7(p) - 7:
		return 1
	}
	return 0
}

// @ ensures res0 == 1
func SwTagOk() int {
	p := &T{}
	switch p.X {
	case ret7(p) - 7:
		return 1
	}
	return 0
}

// @ ensures res0 == 0
func OpIdx() int {
	p := &T{}
	s := []int{0, 0, 0, 0, 0, 0, 0, 0, 0}
	s[p.X] += ret7(p)
	return s[0]
}

// @ ensures res0 == 7
func OpIdxOk() int {
	p := &T{}
	s := []int{0, 0, 0, 0, 0, 0, 0, 0, 0}
	s[p.X] += ret7(p)
	return s[0]
}

// @ ensures res0 == 0
func MultiIdx() int {
	p := &T{}
	s := []int{0, 0, 0, 0, 0, 0, 0, 0, 0}
	y := 0
	s[p.X], y = 1, ret7(p)
	_ = y
	return s[0]
}

// @ ensures res0 == 1
func MultiIdxOk() int {
	p := &T{}
	s := []int{0, 0, 0, 0, 0, 0, 0, 0, 0}
	y := 0
	s[p.X], y = 1, ret7(p)
	_ = y
	return s[0]
}

// @ ensures res0 == 0
func SwapIdx() int {
	s := []int{0, 0, 0}
	i := 0
	i, s[i] = 1, 5
	return s[0]
}

// @ ensures res0 == 5
func SwapIdxOk() int {
	s := []int{0, 0, 0}
	i := 0
	i, s[i] = 1, 5
	return s[0]
}

// @ ensures res0 == 0
func ArrConvBad() int {
	p := &T{}
	a := [2]int{int(p.X), ret7(p)}
	return a[0] - p.X
}

// @ ensures res0 == -7
func ArrConvOk() int {
	p := &T{}
	a := [2]int{int(p.X), ret7(p)}
	return a[0] - p.X
}

// @ ensures res0 == 0
func SliceConvBad() int {
	p := &T{}
	s := make([]int, 10)
	t := s[int(p.X):ret7(p)]
	return len(t)
}

// @ ensures res0 == 7
func SliceConvOk() int {
	p := &T{}
	s := make([]int, 10)
	t := s[int(p.X):ret7(p)]
	return len(t)
}

// @ ensures res0 == 7
func AddrArgBad() int {
	p := &T{}
	return fstP(&T{p.X}, ret7(p))
}

// @ ensures res0 == 0
func AddrArgOk() int {
	p := &T{}
	return fstP(&T{p.X}, ret7(p))
}

// @ requires acc(q.S)
// @ ensures acc(q.S) && q.S == "b" && res0 == "c"
func setSstr(q *Q) string { q.S = "b"; return "c" }

// @ ensures res0 == "bc"
func StrCatBad() string {
	q := &Q{S: "a"}
	return fstS(q.S+"x", setSstr(q))
}

// @ ensures res0 == "ax"
func StrCatOk() string {
	q := &Q{S: "a"}
	return fstS(q.S+"x", setSstr(q))
}
