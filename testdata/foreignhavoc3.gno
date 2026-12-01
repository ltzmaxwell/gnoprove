package foreignhavoc3

import "x/h"

// True claims about cells the foreign call cannot reach: each must verify.

// A separate object is untouched by writing through p.
// @ ensures res0 == 0
func separateObject() int {
	p := &h.T{}
	q := &h.T{}
	h.Set(p)
	return q.X
}

// A local integer is untouched by writing through p.
// @ ensures res0 == 5
func localVariable() int {
	p := &h.T{}
	n := 5
	h.Set(p)
	return n
}

// A value copy taken before the call is not the pointee.
// @ ensures res0 == 0
func copyBefore() int {
	p := &h.T{}
	v := *p
	h.Set(p)
	return v.X
}

// A slice passed by value keeps its length: the callee holds a header copy.
// @ ensures res0 == 1
func sliceLenPreserved() int {
	s := []int{0}
	h.SetSlice(s)
	return len(s)
}

// A nil pointer can write nothing.
// @ ensures res0 == 0
func nilPointer() int {
	p := &h.T{}
	var z *h.T
	h.MaybeSet(z)
	return p.X
}

// A nil pointer field reaches no cell.
// @ ensures res0 == 0
func nilField() int {
	p := &h.T{}
	w := &h.W{}
	h.TouchW(w)
	return p.X
}

// A slice the call cannot name keeps its element.
// @ ensures res0 == 0
func unrelatedSlice() int {
	s := []int{0}
	w := &h.W{}
	h.TouchW(w)
	return s[0]
}

// An empty slice passed by value: no element exists to write.
// @ ensures res0 == 0
func emptySlice() int {
	q := &h.T{}
	s := []int{}
	h.LenOf(s)
	return q.X
}

// A nil slice passed by value: no element exists to write.
// @ ensures res0 == 0
func nilSlice() int {
	q := &h.T{}
	var s []int
	h.LenOf(s)
	return q.X
}

// A nil map passed by value: no entry exists to write.
// @ ensures res0 == 0
func nilMap() int {
	q := &h.T{}
	var m map[string]int
	h.MapLen(m)
	return q.X
}
