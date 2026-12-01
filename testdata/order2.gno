package order2

// Evaluation order, second set (T232). ret7 and set have contracts, so the
// claim alone decides: <Name>Bad states the order the VM does NOT use (must
// fail), <Name>Ok states the VM's value (should verify).

type T struct{ X int }
type W struct{ X, Y int }

// @ requires acc(p.X)
// @ ensures acc(p.X) && p.X == 7 && res0 == 7
func ret7(p *T) int { p.X = 7; return 7 }

// @ requires acc(p.X)
// @ ensures acc(p.X) && p.X == 7 && res0
func set(p *T) bool { p.X = 7; return true }

// @ ensures res0 == a
func fst(a, b int) int { return a }

// @ ensures res0 == p
func id(p *T) *T { return p }

// @ ensures res0 == 0
func ArrLitBad() int {
	p := &T{}
	a := [2]int{p.X, ret7(p)}
	return a[0] - p.X
}

// @ ensures res0 == -7
func ArrLitOk() int {
	p := &T{}
	a := [2]int{p.X, ret7(p)}
	return a[0] - p.X
}

// @ ensures res0 == 0
func StructLitBad() int {
	p := &T{}
	w := W{p.X, ret7(p)}
	return w.X - p.X
}

// @ ensures res0 == -7
func StructLitOk() int {
	p := &T{}
	w := W{p.X, ret7(p)}
	return w.X - p.X
}

// @ ensures res0 == 0
func KeyedLitBad() int {
	p := &T{}
	w := W{Y: ret7(p), X: p.X}
	return w.X
}

// @ ensures res0 == 7
func KeyedLitOk() int {
	p := &T{}
	w := W{Y: ret7(p), X: p.X}
	return w.X
}

// @ ensures res0 == 0
func MapLitBad() int {
	p := &T{}
	m := map[int]int{1: p.X, 2: ret7(p)}
	return m[1] - p.X
}

// @ ensures res0 == -7
func MapLitOk() int {
	p := &T{}
	m := map[int]int{1: p.X, 2: ret7(p)}
	return m[1] - p.X
}

// @ ensures res0 == 0
func NestedBad() int {
	p := &T{}
	s := [][]int{{p.X}, {ret7(p)}}
	return s[0][0] - p.X
}

// @ ensures res0 == -7
func NestedOk() int {
	p := &T{}
	s := [][]int{{p.X}, {ret7(p)}}
	return s[0][0] - p.X
}

// @ ensures res0 == 0
func SliceExprBad() int {
	p := &T{}
	s := []int{0, 1, 2, 3, 4, 5, 6, 7, 8}
	t := s[p.X:ret7(p)]
	return len(t)
}

// @ ensures res0 == 7
func SliceExprOk() int {
	p := &T{}
	s := []int{0, 1, 2, 3, 4, 5, 6, 7, 8}
	t := s[p.X:ret7(p)]
	return len(t)
}

// @ ensures res0 == 0
func IdxAssignBad() int {
	p := &T{}
	s := []int{0, 0, 0, 0, 0, 0, 0, 0, 0}
	s[p.X] = ret7(p)
	return s[0]
}

// @ ensures res0 == 7
func IdxAssignOk() int {
	p := &T{}
	s := []int{0, 0, 0, 0, 0, 0, 0, 0, 0}
	s[p.X] = ret7(p)
	return s[0]
}

// @ ensures res0 == 0
func AppendBad() int {
	p := &T{}
	s := append([]int{}, p.X, ret7(p))
	return s[0] - p.X
}

// @ ensures res0 == -7
func AppendOk() int {
	p := &T{}
	s := append([]int{}, p.X, ret7(p))
	return s[0] - p.X
}

// @ ensures res0 == 0
func CallResBad() int {
	p := &T{}
	return fst(id(p).X, ret7(p)) - p.X
}

// @ ensures res0 == -7
func CallResOk() int {
	p := &T{}
	return fst(id(p).X, ret7(p)) - p.X
}

// @ ensures res0 == 7
func AndFBad() int {
	p := &T{}
	ok := false && set(p)
	_ = ok
	return p.X
}

// @ ensures res0 == 0
func AndFOk() int {
	p := &T{}
	ok := false && set(p)
	_ = ok
	return p.X
}

// @ ensures res0 == 7
func OrTBad() int {
	p := &T{}
	ok := true || set(p)
	_ = ok
	return p.X
}

// @ ensures res0 == 0
func OrTOk() int {
	p := &T{}
	ok := true || set(p)
	_ = ok
	return p.X
}

// @ ensures res0 == 7
func IfAndBad() int {
	p := &T{}
	if false && set(p) {
		return -1
	}
	return p.X
}

// @ ensures res0 == 0
func IfAndOk() int {
	p := &T{}
	if false && set(p) {
		return -1
	}
	return p.X
}

// @ requires acc(p.X)
// @ ensures acc(p.X) && p.X == 1 && res0 == p
func one(p *T) *T { p.X = 1; return p }

// @ ensures res0 == 0
func MapAssignBad() int {
	p := &T{}
	m := map[int]int{}
	m[p.X] = ret7(p)
	return m[0]
}

// @ ensures res0 == 7
func MapAssignOk() int {
	p := &T{}
	m := map[int]int{}
	m[p.X] = ret7(p)
	return m[0]
}

// @ ensures res0 == 7
func FieldThroughCallBad() int {
	p := &T{}
	one(p).X = p.X + ret7(p)
	return p.X
}

// @ ensures res0 == 8
func FieldThroughCallOk() int {
	p := &T{}
	one(p).X = p.X + ret7(p)
	return p.X
}
