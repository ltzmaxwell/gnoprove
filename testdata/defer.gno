package demo

// Every return here is a `goto ret_end`, so a function has one exit, and
// that is where deferred work belongs -- innermost first, as Go runs it.
// A panic is `assume false`, so a path that panics proves nothing and the
// defers on it need not run.

type Once struct {
	done bool
	n    int
}

// The shape p/moul/once uses: a flag set on the way out, whichever way out
// was taken.
// @ requires acc(o.done) && acc(o.n)
// @ ensures  acc(o.done) && acc(o.n)
// @ ensures  o.done
func (o *Once) do() {
	defer func() { o.done = true }()
	o.n = o.n + 1
}

// The early return takes the same exit, so the defer still runs.
// @ requires acc(o.done) && acc(o.n)
// @ ensures  acc(o.done) && acc(o.n)
// @ ensures  o.done
func (o *Once) doOrSkip(skip bool) {
	defer func() { o.done = true }()
	if skip {
		return
	}
	o.n = o.n + 1
}

// Deferred work runs innermost first: n is doubled and then incremented,
// so 1 becomes 3 rather than 4.
// @ requires acc(o.n)
// @ ensures  acc(o.n)
// @ requires -9223372036854775808 <= o.n * 2 + 1 && o.n * 2 + 1 <= 9223372036854775807
// @ ensures  o.n == old(o.n) * 2 + 1
func (o *Once) lifo() {
	defer func() { o.n = o.n + 1 }()
	defer func() { o.n = o.n * 2 }()
}

// A deferred body reads the variable at exit, not at the defer, because it
// captures by reference.
// @ requires acc(o.n)
// @ ensures  acc(o.n)
// @ ensures  o.n == 7
func (o *Once) capturesByReference() {
	o.n = 1
	defer func() { o.n = o.n + 2 }()
	o.n = 5
}

// A `return` inside a deferred body ends that body, not the function: the
// defer queued outside it still runs. Here the early return skips the
// doubling, so 2 becomes 3 rather than 5.
// @ requires acc(o.n) && acc(o.done)
// @ ensures  acc(o.n) && acc(o.done)
// @ ensures  o.n == 3 && o.done
func (o *Once) returnsInsideDefer(stop bool) {
	defer func() { o.done = true }()
	defer func() {
		o.n = o.n + 1
		if stop {
			return
		}
		o.n = o.n * 2
	}()
	o.n = 2
	stop = true
}
