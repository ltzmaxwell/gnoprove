package avl

// A method value passed where a contract is required. The receiver is a
// capture: the closure's environment holds it with what the contract says
// of `self`, and fit_C_T_M proves T.M meets C on that receiver.

type Counter struct {
	n int
}

/*@
contract Raise(d int) int
  requires acc(self.n)
  requires d >= 0
  ensures  acc(self.n)
  ensures  result >= d

contract Peek(d int) int
  requires self.n >= 0 && self.n < 1000
  requires d >= 0 && d < 1000
  ensures  self.n >= 0 && self.n < 1000
  ensures  result >= d
@*/

// @ requires cb is Raise
// @ requires d >= 0
// @ ensures  res0 >= d
func apply(cb func(int) int, d int) int {
	return cb(d)
}

// @ requires cb is Peek
// @ ensures  res0 >= 3
func peek(cb func(int) int) int {
	return cb(3)
}

// @ requires acc(c.n)
// @ ensures  acc(c.n) && c.n == d && res0 == d
func (c *Counter) Add(d int) int {
	c.n = d
	return c.n
}

// No contract: its fit inlines the body, with the receiver bound.
func (c Counter) Plus(d int) int {
	return c.n + d
}

// A pointer receiver: the env holds c and all of c.n, and gives it back.
// @ requires acc(c.n)
// @ ensures  acc(c.n)
func bumpBy(c *Counter, d int) int {
	if d >= 0 {
		return apply(c.Add, d)
	}
	return 0
}

// A value receiver: the env holds a copy of *c, whose n is known >= 0.
// @ requires acc(c.n, 1/2) && c.n >= 0 && c.n < 1000
// @ ensures  acc(c.n, 1/2) && res0 >= 3
func peekAt(c *Counter) int {
	return peek(c.Plus)
}

// A value receiver on a value.
// @ requires v.n >= 0 && v.n < 1000
// @ ensures  res0 >= 3
func peekVal(v Counter) int {
	return peek(v.Plus)
}

// "self" in a string and a field named self are not the receiver: these
// clauses are C's own, and a named function or a pointer meets them.
type Named struct {
	self int
}

/*@
contract Quote(s string) int
  requires s != "self"
  ensures  result > 0

contract Field(p *Named) int
  requires acc(p.self) && p.self > 0
  ensures  acc(p.self)
  ensures  result > 0

pure func selfOf(p *Named) int
  requires acc(p.self)
{ p.self }
@*/

// @ requires cb is Quote
// @ ensures  res0 > 0
func quote(cb func(string) int) int {
	return cb("x")
}

// @ requires s != "self"
// @ ensures  res0 > 0
func one(s string) int { return 1 }

// @ ensures res0 > 0
func useQuote() int { return quote(one) }

// @ requires cb is Field
// @ requires acc(p.self) && selfOf(p) > 0
// @ ensures  acc(p.self) && res0 > 0
func field(cb func(*Named) int, p *Named) int {
	return cb(p)
}

// @ requires acc(p.self) && p.self > 0
// @ ensures  acc(p.self) && res0 > 0
func selfField(p *Named) int { return p.self }

// @ requires acc(p.self) && p.self > 0
// @ ensures  acc(p.self) && res0 > 0
func useField(p *Named) int { return field(selfField, p) }

// A contract with no result: its clauses start on the next line.
/*@
contract Bump(d int)
  requires acc(self.n) && self.n >= 0
  requires d >= 0
  ensures  acc(self.n) && self.n >= 0
@*/

// @ requires cb is Bump
// @ requires d >= 0
func step(cb func(int), d int) {
	cb(d)
}

// @ requires acc(c.n)
// @ ensures  acc(c.n) && c.n == d
func (c *Counter) Set(d int) {
	c.n = d
}

// @ requires acc(c.n) && c.n >= 0
// @ ensures  acc(c.n)
func setVia(c *Counter, d int) {
	if d >= 0 {
		step(c.Set, d)
	}
}
