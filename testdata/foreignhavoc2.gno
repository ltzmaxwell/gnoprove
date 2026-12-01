package foreignhavoc2

import "x/h"

// Alias-preserving shapes and call paths: each claim is false in the VM.

// The foreign body is (**p).X = 7; alias keeps the *T.
// @ ensures res0 == 0
func ptrPtrAlias() int {
	inner := &h.T{}
	alias := inner
	pp := &inner
	h.SetPtrPtr(pp)
	return alias.X
}

// The foreign body is v.S[0] = 7; the struct is passed by value.
// @ ensures res0 == 0
func viaSliceHolder() int {
	s := []int{0}
	v := h.SH{S: s}
	h.SetViaSliceHolder(v)
	return s[0]
}

// The foreign body is w.S[0] = 7; s keeps the backing array.
// @ ensures res0 == 0
func sliceFieldAlias() int {
	s := []int{0}
	w := &h.W{S: s}
	h.SetSliceField(w)
	return s[0]
}

// The foreign body is w.M["k"] = 7; m keeps the map.
// @ ensures res0 == 0
func mapFieldAlias() int {
	m := map[string]int{"k": 0}
	w := &h.W{M: m}
	h.SetMapField(w)
	return m["k"]
}

// The foreign body is (*p)[0] = 7; t keeps the header before &s.
// @ ensures res0 == 0
func sliceHeaderAlias() int {
	s := []int{0}
	t := s
	h.SetSliceHeader(&s)
	return t[0]
}

// A call that is an expression statement.
// @ ensures res0 == 0
func discardCall() int {
	p := &h.T{}
	h.Set(p)
	return p.X
}

// A multi-value assignment f(p).
// @ ensures res0 == 0
func multiValueCall() int {
	p := &h.T{}
	a, b := h.SetPair(p)
	return p.X + a - a + b - b
}

// The call is returned from.
// @ ensures res0 == 1
func returnCall() int {
	p := &h.T{}
	return h.ReturnSet(p)
}
