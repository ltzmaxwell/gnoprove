package ciiz

var total int

// @ invariant total >= 0
// the upper end:
// @   && total < 10

func Set(cur realm) { total = 50 }
