package attiface

import "x/q"

// @ ensures res0 == 0
func ifaceFieldPtr() int {
	p := &q.T{}
	h := &q.IfaceHolder{V: p}
	q.SetIfaceFieldPtr(h)
	return p.X
}

// @ ensures res0 == 0
func ifaceFieldVal() int {
	p := &q.T{}
	h := q.IfaceHolder{V: p}
	q.SetIfaceFieldVal(h)
	return p.X
}

// @ ensures res0 == 0
func sliceOfIface() int {
	p := &q.T{}
	s := []any{p}
	q.SetSliceOfIface(s)
	return p.X
}

// @ ensures res0 == 0
func mapOfIface() int {
	p := &q.T{}
	m := map[string]any{"k": p}
	q.SetMapOfIface(m)
	return p.X
}

// @ ensures res0 == 0
func arrayOfIface() int {
	p := &q.T{}
	a := [2]any{p, nil}
	q.SetArrayOfIface(a)
	return p.X
}

// @ ensures res0 == 0
func sliceIfaceElem() int {
	s := []int{0}
	c := []any{s}
	q.SetSliceIfaceElem(c)
	return s[0]
}

// @ ensures res0 == 0
func mapIfaceElem() int {
	m := map[string]int{"k": 0}
	c := map[string]any{"k": m}
	q.SetMapIfaceElem(c)
	return m["k"]
}
