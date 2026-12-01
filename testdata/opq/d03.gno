package d03

import "x/lib"

type T struct{ X int }

// @ requires acc(t.X)
// @ ensures acc(t.X)
func (t *T) Set() { t.X = 7 }

// foreign interface parameter, local concrete type whose method writes its field
// @ ensures res0 == 0
func D03() int {
	t := &T{}
	lib.Call(t)
	return t.X
}
