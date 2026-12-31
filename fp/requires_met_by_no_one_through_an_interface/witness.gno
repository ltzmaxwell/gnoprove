package requiresmetbynoonethroughaninterface

type W interface{ Set() }

type T struct{ n int }

// @ invariant total >= 0
var total int

// @ requires owns(t.n)
func (t *T) Set() {
	if t == nil {
		total = -5
	}
}

func F() {
	var t *T
	var a W = t
	a.Set()
}
