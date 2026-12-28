package hsu

type In struct{ x int }

var g In

// @ ensures unchanged(g)
func Set() { g.x = 99 }
