package p

type B struct{ S []int }

// @ requires reads(m)
func MapSel(m map[string]*B) int {
	n := 0
	for _, v := range m["a"].S {
		n += v
	}
	return n
}

// @ requires reads(m)
func MapIdx2(m map[string][][]int) int {
	n := 0
	for _, v := range m["a"][0] {
		n += v
	}
	return n
}

// @ requires reads(m)
func MapParen(m map[string][]int) int {
	n := 0
	for _, v := range (m["a"]) {
		n += v
	}
	return n
}

// The map read is an argument or an element, evaluated once before the loop,
// so it is not in the quantifier and the loop keeps its permission.
// @ requires reads(m)
func MapMake(m map[string]int) int {
	n := 0
	for _, v := range make([]int, m["k"]) {
		n += v
	}
	return n
}

// @ requires reads(m)
func MapLit(m map[string]int) int {
	n := 0
	for _, v := range []int{m["k"], 1} {
		n += v
	}
	return n
}

// The translator inlines a conversion, so the map read stays in the
// quantifier and the loop must not carry a slice permission.
// @ requires reads(m)
func MapConv(m map[string][]int) int {
	n := 0
	for _, v := range []int(m["a"]) {
		n += v
	}
	return n
}

// @ pure
func pf(x int) int { return x }

// Arithmetic, a builtin len and a pure call are inlined into the index, so
// the map read is still in the quantifier: no loop permission.
// @ requires reads(m)
func MapIdxAdd(m map[string]int, s [][]int) int {
	n := 0
	for _, v := range s[m["k"]+1] {
		n += v
	}
	return n
}

// @ requires reads(m)
func MapIdxNeg(m map[string]int, s [][]int) int {
	n := 0
	for _, v := range s[-m["k"]] {
		n += v
	}
	return n
}

// @ requires reads(m)
func MapIdxLen(m map[string][]int, s [][]int) int {
	n := 0
	for _, v := range s[len(m["k"])] {
		n += v
	}
	return n
}

// @ requires reads(m)
func MapIdxPure(m map[string]int, s [][]int) int {
	n := 0
	for _, v := range s[pf(m["k"])] {
		n += v
	}
	return n
}

type S struct {
	I int
	A [2]int
}

// The subject is s[...], a slice element, so the permission's trigger would
// nest aloc inside aloc: no loop permission.
// @ requires reads(m)
func MapArrIdx(m map[string]int, s [][][]int) int {
	n := 0
	for _, v := range s[[2]int{m["k"], 0}[0]] {
		n += len(v)
	}
	return n
}

// A struct value inlined into the index still leaves the subject a slice
// element (nested aloc): no loop permission.
// @ requires reads(m)
func MapStructIdx(m map[string]int, s [][][]int) int {
	n := 0
	for _, v := range s[S{I: m["k"]}.I] {
		n += len(v)
	}
	return n
}

// &T{...} is hoisted, but the subject is s[...], a slice element, so the
// permission's trigger would nest aloc: no loop permission.
// @ requires reads(m)
func MapPtrIdx(m map[string]int, s [][][]int) int {
	n := 0
	for _, v := range s[(&S{A: [2]int{m["k"], 0}}).A[0]] {
		n += len(v)
	}
	return n
}

// The map literal is hoisted, but the subject is s[...], a slice element, so
// its trigger would nest aloc: no loop permission.
// @ requires reads(m)
func MapLitIdx(m map[string]int, s [][][]int) int {
	n := 0
	for _, v := range s[len(map[int]int{0: m["k"]})] {
		n += len(v)
	}
	return n
}

// An array literal subject is evaluated once before the loop, so its map read
// stays outside the walk and the array range needs no slice permission.
// @ requires reads(m)
func MapArrSubj(m map[string]int) int {
	n := 0
	for _, v := range [2]int{m["k"], 1} {
		n += v
	}
	return n
}

type Ints []int

// A defined (named) slice literal is hoisted to a temp like the unnamed one,
// so its emitted subject is a simple path and the loop keeps its permission.
// @ requires reads(m)
func NamedLit(m map[string]int) int {
	n := 0
	for _, v := range (Ints{m["k"], 1}) {
		n += v
	}
	return n
}
