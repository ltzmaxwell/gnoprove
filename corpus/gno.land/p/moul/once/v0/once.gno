package once

// Verbatim from gno.land/p/moul/once. The property a one-time guard exists
// for has two halves, and both are stated here: after Do the guard is set,
// and a Do that finds it set changes nothing. Together they say the second
// call does not run the callback.

// Once represents a one-time execution guard
type Once struct {
	done    bool
	paniced bool
}

// fn takes no argument, so there is nothing it can be given permission to:
// an empty footprint is the whole contract, and it is what makes the guard
// provable -- the callback cannot reach the flag that guards it.
/*@
contract Work()
@*/

// @ requires fn is Work
// @ requires owns(o.done)
// @ ensures  owns(o.done) && o.done
func (o *Once) Do(fn func()) {
	if o.done {
		return
	}
	defer func() { o.done = true }()
	fn()
}

// IsDone returns whether the Once has been executed
// @ requires reads(o.done)
// @ ensures  reads(o.done) && result == o.done
func (o *Once) IsDone() bool {
	return o.done
}
