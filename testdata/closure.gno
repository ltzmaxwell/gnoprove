package avl

// Viper has no function values. A function literal becomes a top-level
// method, and its value becomes an object: a tag saying which literal it
// is, and a field per captured variable. One predicate, ClosureEnv, holds
// that environment; its body is keyed by the tag, so unfolding it inside a
// literal yields that literal's captures and no other's. Assigning a
// captured variable is still refused -- that needs the variable to live in
// a cell for its whole life, decided before the enclosing body is read.

type Box struct{ n int }

/*@
contract Reader(b *Box) bool
  requires acc(b.n, 1/2)
  ensures  acc(b.n, 1/2)
@*/

// @ requires cb is Reader
// @ requires acc(b.n, 1/2)
// @ ensures  acc(b.n, 1/2)
func call(b *Box, cb func(*Box) bool) bool {
	return cb(b)
}

// A literal with nothing to capture: the environment is empty.
// @ requires acc(b.n, 1/2)
// @ ensures  acc(b.n, 1/2)
func plainCall(b *Box) bool {
	return call(b, func(x *Box) bool { return x.n > 0 })
}

// A literal that captures a value. The capture is read-only -- half the
// permission -- which is what keeps its value known to the creator after
// the call hands the closure back.
// @ requires acc(b.n, 1/2)
// @ ensures  acc(b.n, 1/2)
func capturesValue(b *Box, limit int) bool {
	return call(b, func(x *Box) bool { return x.n < limit })
}

// The shape avl's Tree.Iterate has: a literal that captures another
// callback and calls it. Capturing a callback captures what it closed over
// too, or the body could hold the function value and not be able to call
// it. The closure is opened again when the call it was made for returns,
// which is what lets this function still promise to give cb back.
// @ requires cb is Reader
// @ requires acc(b.n, 1/2)
// @ ensures  acc(b.n, 1/2)
func capturesCallback(b *Box, cb func(*Box) bool) bool {
	return call(b, func(x *Box) bool {
		return cb(x)
	})
}

// A literal that ASSIGNS a captured variable. That variable is a location
// shared with the enclosing scope, so it lives in a cell for its whole
// life -- decided before this body is read, the same rule &x follows --
// and the closure captures the cell rather than a copy. Half of the
// reference, which never moves, and all of what it holds, which is written.
//
// What the contract does not say is how often the callback runs, so the
// value afterwards is unknown. That it MOVED is the thing being checked;
// bad.gno holds the other half, where claiming it did not must fail.
// @ requires acc(b.n, 1/2)
// @ ensures  acc(b.n, 1/2)
func assigns(b *Box) int {
	total := 0
	call(b, func(x *Box) bool { total = total + x.n; return true })
	return total
}

// A NAMED result a closure assigns. Viper declares it in `returns`, so
// it is neither a parameter nor a local declaration -- and the cell
// the capture needs was used without ever being declared, which costs
// the whole file. Six files of r/nt/commondao were lost to it.
// @ requires acc(b.n, 1/2)
// @ ensures  acc(b.n, 1/2)
func namedResultCaptured(b *Box) (res0 int) {
	call(b, func(x *Box) bool { res0 = res0 + 1; return true })
	return res0
}
