package lc

type T struct{ N int }

type F struct{ k int }

var fac = &F{}

func (f *F) set(x *T) { x.N = 5 }

func Set(x *T) { fac.set(x) }
