package r06

import "x/lib"

var g int

type R struct{}

func (R) Set() { g = 7 }

// @ ensures g == 0
func Good(i lib.I) {
	g = 0
	i.Set()
}

// @ ensures g == 0
func Good2(i lib.I) {
	g = 0
	lib.Call(i)
}
