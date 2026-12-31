package requiresinabundlethroughaninterface

// @ invariant total >= 0
var total int

type E struct{ n int }

/*@
predicate Pos(e *E) { owns(e.n) && e.n >= 0 }
@*/

type I interface{ Go() }

// @ requires owns(Pos(e))
func (e *E) Go() {
	// @ unfold owns(Pos(e))
	total = e.n
}

// @ ensures result >= 0
func F() int {
	var i I = &E{-5}
	i.Go()
	return total
}
