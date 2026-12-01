package foreignhavoc4

import "x/h"

// Seven false claims the current model still proves. Each foreign body writes
// the cell the caller then reads, so the VM returns 7, not 0.

// The foreign body is (**p).X = 7; alias holds the same *T.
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

// The foreign body is v.P.X = 7; the struct is passed by value, and its
// pointer field aliases the caller's T.
// @ ensures res0 == 0
func viaHolder() int {
	p := &h.T{}
	v := h.Holder{P: p}
	h.SetViaHolder(v)
	return p.X
}

// The foreign body is x.(*T).X = 7; the *T is boxed for an any parameter.
// @ ensures res0 == 0
func viaIface() int {
	p := &h.T{}
	h.SetViaIface(p)
	return p.X
}
