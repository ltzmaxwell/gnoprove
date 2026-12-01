package foreignhavoc5

import "x/w"

// pointer to map: callee writes (*pm)["k"], caller reads m["k"].
// @ ensures res0 == 0
func ptrToMap() int {
	m := map[string]int{"k": 0}
	w.SetMapPtr(&m)
	return m["k"]
}

// struct value with map field: callee writes v.M["k"], caller reads m["k"].
// @ ensures res0 == 0
func viaMapHolder() int {
	m := map[string]int{"k": 0}
	v := w.MH{M: m}
	w.SetViaMapHolder(v)
	return m["k"]
}

// any holding a slice: callee writes x.([]int)[0], caller reads s[0].
// @ ensures res0 == 0
func ifaceSlice() int {
	s := []int{0}
	w.SetIfaceSlice(s)
	return s[0]
}

// any holding a map: callee writes x.(map)[k], caller reads m["k"].
// @ ensures res0 == 0
func ifaceMap() int {
	m := map[string]int{"k": 0}
	w.SetIfaceMap(m)
	return m["k"]
}

// any holding a struct: callee writes x.(Holder).P.X, caller reads p.X.
// @ ensures res0 == 0
func ifaceHolder() int {
	p := &w.T{}
	w.SetIfaceHolder(w.Holder{P: p})
	return p.X
}
