package vubdz

type P struct{ X int }

// @ invariant f != e

var f = e
var e = &P{1}

func Set() { e, f = f, e }

// @ ensures result
func Differ() bool { return f != e }
