package requiresinabundlethroughafunctionvalue

// @ invariant total >= 0
var total int

type E struct{ n int }

/*@
predicate Pos(e *E) { owns(e.n) && e.n >= 0 }
@*/

// @ requires owns(Pos(e))
func set(e *E) {
	// @ unfold owns(Pos(e))
	total = e.n
}

// @ ensures result >= 0
func F() int {
	f := set
	f(&E{-5})
	return total
}
