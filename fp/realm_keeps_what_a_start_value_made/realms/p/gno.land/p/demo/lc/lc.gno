package lc

type T struct{ N int }

type F struct{ k int }

var fac = &F{}

func (f *F) mk() *T { return &T{} }

func New() *T { return fac.mk() }
