package isa

// @ invariant p == r
var x = 5
var p = box(x)
var r = box(x)

func box(v int) *int { return &v }

// @ ensures result
func Same() bool { return p == r }
