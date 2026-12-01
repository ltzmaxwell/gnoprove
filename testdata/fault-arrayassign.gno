package arrayassign

// The Gno VM gives a variable a NEW array on a whole-array assignment, so a
// slice taken before keeps the old array. Ok states the VM value, Bad the
// value a Go-style in-place overwrite would give; both must be refused.

type W struct{ A [2]int }

// @ ensures res0 == 0
func ReassignOk() int { a := [2]int{}; s := a[:]; a = [2]int{5, 5}; return s[0] }

// @ ensures res0 == 5
func ReassignBad() int { a := [2]int{}; s := a[:]; a = [2]int{5, 5}; return s[0] }

// @ ensures res0 == 6
func AfterOk() int { b := [2]int{}; t := b[:]; c := [2]int{6, 6}; b = c; t[1] = 8; return b[1] }

// @ ensures res0 == 8
func AfterBad() int { b := [2]int{}; t := b[:]; c := [2]int{6, 6}; b = c; t[1] = 8; return b[1] }

// @ ensures res0 == 1
func AssignBothOk() int { a := [2]int{1, 1}; s := a[:]; b := [2]int{7, 7}; a = b; return s[0] }

// @ ensures res0 == 7
func AssignBothBad() int { a := [2]int{1, 1}; s := a[:]; b := [2]int{7, 7}; a = b; return s[0] }

// @ ensures res0 == 0
func StructWholeOk() int { w := W{}; s := w.A[:]; w = W{A: [2]int{5, 5}}; return s[0] }

// @ ensures res0 == 5
func StructWholeBad() int { w := W{}; s := w.A[:]; w = W{A: [2]int{5, 5}}; return s[0] }

// @ ensures res0 == 0
func FieldWholeOk() int { w := W{}; s := w.A[:]; w.A = [2]int{5, 5}; return s[0] }

// @ ensures res0 == 5
func FieldWholeBad() int { w := W{}; s := w.A[:]; w.A = [2]int{5, 5}; return s[0] }

// @ ensures res0 == 0
func ElemWholeOk() int { xs := [][2]int{{}}; p := xs[0][:]; xs[0] = [2]int{5, 5}; return p[0] }

// @ ensures res0 == 5
func ElemWholeBad() int { xs := [][2]int{{}}; p := xs[0][:]; xs[0] = [2]int{5, 5}; return p[0] }

// @ ensures res0 == 0
func PtrWholeOk() int { a := [2]int{}; pa := &a; s := a[:]; *pa = [2]int{5, 5}; return s[0] }

// @ ensures res0 == 5
func PtrWholeBad() int { a := [2]int{}; pa := &a; s := a[:]; *pa = [2]int{5, 5}; return s[0] }

// The same VM behaviour for STRUCTS: a whole-struct assignment gives the
// location a new object, so a pointer to a field taken before keeps the old.

type S struct{ X int }

// @ ensures res0 == 0
func FieldPtrOk() int { st := S{}; px := &st.X; st = S{5}; return *px }

// @ ensures res0 == 5
func FieldPtrBad() int { st := S{}; px := &st.X; st = S{5}; return *px }

// @ requires acc(p.X)
// @ ensures acc(p.X) && res0 == 5
func ThroughPtrBad(p *S) int { px := &p.X; *p = S{5}; return *px }
