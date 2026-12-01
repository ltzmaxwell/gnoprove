package avl

// A struct-typed field whose address is taken lives in the heap, so that
// &x.f and x.f.M() name one location. Gno still COPIES on assignment:
// o.a = o.b followed by o.a.Bump() must leave o.b alone. Getting this
// wrong aliases the two, and nothing in the output would look amiss.

type Inner struct{ n int }

type Outer struct {
	a Inner
	b Inner
}

// @ requires acc(i.n)
// @ requires i.n < 9223372036854775807
// @ ensures  acc(i.n) && i.n == old(i.n) + 1
func (i *Inner) Bump() { i.n = i.n + 1 }

// Bumping b as well makes it a heap object too, so that o.a = o.b is a
// reference-to-reference assignment: that is the shape where aliasing
// type-checks and nothing but the proof would notice.
// @ requires acc(o.b) && acc(o.b.n) && o.b.n < 9223372036854775807
// @ ensures  acc(o.b) && acc(o.b.n)
func touchB(o *Outer) { o.b.Bump() }

// @ requires acc(o.a) && acc(o.b) && acc(o.a.n) && acc(o.b.n)
// @ requires o.b.n < 9223372036854775807
// @ ensures  acc(o.a) && acc(o.b) && acc(o.a.n) && acc(o.b.n)
// @ ensures  o.a.n == old(o.b.n) + 1
// @ ensures  o.b.n == old(o.b.n)
func Copy(o *Outer) {
	o.a = o.b
	o.a.Bump()
}
