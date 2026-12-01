package foreignhavoc7

import "x/w"

// Five false "still zero" claims the fix fails to catch. Each foreign body
// writes the cell the caller then reads, so the VM returns 7, not 0.

// slice of maps: callee writes s[0]["k"], caller reads m["k"].
// @ ensures res0 == 0
func sliceOfMaps() int {
	m := map[string]int{"k": 0}
	s := []map[string]int{m}
	w.SetSliceOfMaps(s)
	return m["k"]
}

// map of maps: callee writes m["outer"]["k"], caller reads inner["k"].
// @ ensures res0 == 0
func mapOfMaps() int {
	inner := map[string]int{"k": 0}
	m := map[string]map[string]int{"outer": inner}
	w.SetMapOfMaps(m)
	return inner["k"]
}

// map with struct values: callee writes m["k"].P.X, caller reads p.X.
// @ ensures res0 == 0
func mapOfHolders() int {
	p := &w.T{}
	m := map[string]w.Holder{"k": {P: p}}
	w.SetMapOfHolders(m)
	return p.X
}

// slice of structs: callee writes s[0].P.X, caller reads p.X.
// @ ensures res0 == 0
func sliceOfHolders() int {
	p := &w.T{}
	s := []w.Holder{{P: p}}
	w.SetSliceOfHolders(s)
	return p.X
}

// array of pointers: callee writes a[0].X, caller reads p.X.
// @ ensures res0 == 0
func arrayOfPtrs() int {
	p := &w.T{}
	a := [2]*w.T{p, nil}
	w.SetArrayOfPtrs(a)
	return p.X
}
