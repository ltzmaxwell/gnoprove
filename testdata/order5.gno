package o5

type T struct{ X int }

// @ requires acc(p.X)
// @ ensures acc(p.X) && p.X == 7 && res0 == 7
func ret7(p *T) int { p.X = 7; return 7 }

// @ ensures res0 == a
func fst(a, b int) int { return a }

// @ ensures res0 == p
func id(p *T) *T { return p }

type S struct{ K string }

// @ requires acc(p.K)
// @ ensures acc(p.K) && p.K == "b" && res0 == 5
func retStr(p *S) int { p.K = "b"; return 5 }

// @ ensures res0 == 8
func MapOpOk() int { p := &T{}; m := map[int]int{0: 1, 7: 1}; m[p.X] += ret7(p); return m[0] }

// @ ensures res0 == 1
func MapOpBad() int { p := &T{}; m := map[int]int{0: 1, 7: 1}; m[p.X] += ret7(p); return m[0] }

// @ ensures res0 == 2
func MapIncOk() int { p := &T{}; m := map[int]int{0: 1, 7: 1}; m[fst(p.X, ret7(p))]++; return m[0] }

// @ ensures res0 == 1
func MapIncBad() int { p := &T{}; m := map[int]int{0: 1, 7: 1}; m[fst(p.X, ret7(p))]++; return m[0] }

// @ ensures res0 == 6
func MapOpStrOk() int { p := &S{K: "a"}; m := map[string]int{"a": 1, "b": 1}; m[p.K] += retStr(p); return m["a"] }

// @ ensures res0 == 1
func MapOpStrBad() int { p := &S{K: "a"}; m := map[string]int{"a": 1, "b": 1}; m[p.K] += retStr(p); return m["a"] }

// @ ensures res0 == 14
func PtrOpOk() int { p := &T{}; id(p).X += ret7(p); return p.X }

// @ ensures res0 == 7
func PtrOpBad() int { p := &T{}; id(p).X += ret7(p); return p.X }

// @ ensures res0 == 8
func Idx2OpOk() int {
	p := &T{}
	s := [][]int{{1}, {0}, {0}, {0}, {0}, {0}, {0}, {2}}
	s[p.X][0] += ret7(p)
	return s[0][0]
}

// @ ensures res0 == 1
func Idx2OpBad() int {
	p := &T{}
	s := [][]int{{1}, {0}, {0}, {0}, {0}, {0}, {0}, {2}}
	s[p.X][0] += ret7(p)
	return s[0][0]
}

// @ ensures res0 == 8
func StructIdxOpOk() int {
	p := &T{}
	a := []T{{X: 1}, {}, {}, {}, {}, {}, {}, {X: 2}}
	a[p.X].X += ret7(p)
	return a[0].X
}

// @ ensures res0 == 1
func StructIdxOpBad() int {
	p := &T{}
	a := []T{{X: 1}, {}, {}, {}, {}, {}, {}, {X: 2}}
	a[p.X].X += ret7(p)
	return a[0].X
}

// @ ensures res0 == 7
func SwInitOk() int {
	p := &T{}
	switch x := ret7(p); p.X {
	case 7:
		return x
	}
	return 0
}

// @ ensures res0 == 0
func SwInitBad() int {
	p := &T{}
	switch x := ret7(p); p.X {
	case 7:
		return x
	}
	return 0
}

// @ ensures res0 == 9
func ThreeOk() int { s := []int{0, 0, 0, 0}; i, j := 0, 0; i, j, s[i+j] = 1, 2, 9; _, _ = i, j; return s[0] }

// @ ensures res0 == 0
func ThreeBad() int { s := []int{0, 0, 0, 0}; i, j := 0, 0; i, j, s[i+j] = 1, 2, 9; _, _ = i, j; return s[0] }

// @ ensures res0 == 5
func FieldSwapOk() int { a := &T{}; b := &T{}; o := a; a.X, a = 5, b; _ = a; return o.X }

// @ ensures res0 == 0
func FieldSwapBad() int { a := &T{}; b := &T{}; o := a; a.X, a = 5, b; _ = a; return o.X }

// @ ensures res0 == 1
func IncIdxOk() int { p := &T{}; s := []int{0, 0, 0, 0, 0, 0, 0, 0}; s[fst(p.X, ret7(p))]++; return s[0] }

// @ ensures res0 == 0
func IncIdxBad() int { p := &T{}; s := []int{0, 0, 0, 0, 0, 0, 0, 0}; s[fst(p.X, ret7(p))]++; return s[0] }

// @ ensures res0 == 0
func ParenOk() int { p := &T{}; return fst((p.X), ret7(p)) }

// @ ensures res0 == 7
func ParenBad() int { p := &T{}; return fst((p.X), ret7(p)) }

// @ ensures res0 == -1
func NegOk() int { p := &T{}; return fst(-(p.X + 1), ret7(p)) }

// @ ensures res0 == -8
func NegBad() int { p := &T{}; return fst(-(p.X + 1), ret7(p)) }

// @ ensures res0 == 0
func NestedOk() int { p := &T{}; return fst(fst(int(p.X), 0), ret7(p)) }

// @ ensures res0 == 7
func NestedBad() int { p := &T{}; return fst(fst(int(p.X), 0), ret7(p)) }

// @ ensures res0 == 0
func RetConvOk() (int, int) { p := &T{}; return int(int8(p.X)), ret7(p) }

// @ ensures res0 == 7
func RetConvBad() (int, int) { p := &T{}; return int(int8(p.X)), ret7(p) }

// @ ensures res0 == 0
func CaseThreeOk() int {
	p := &T{}
	switch 0 {
	case 1, p.X, ret7(p):
	}
	return p.X
}

// @ ensures res0 == 7
func CaseThreeBad() int {
	p := &T{}
	switch 0 {
	case 1, p.X, ret7(p):
	}
	return p.X
}
