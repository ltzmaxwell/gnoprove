package ticketsthatneedtwoobjectsthroughaninterface

// @ invariant total >= 0
var total int

type T struct{ n int }

type I interface{ Put(a, d *T) }

type impl struct{ k int }

// @ requires owns(a.n) && owns(d.n)
func (i *impl) Put(a, d *T) {
	d.n = a.n + d.n
	if a == d {
		total = -5
	}
}

// @ ensures result >= 0
func F() int {
	var i I = &impl{}
	x := &T{}
	i.Put(x, x)
	return total
}
