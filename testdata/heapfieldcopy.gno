package x

// A field whose pointer method is called is its own heap object. Copying
// it into a local reads its heap fields, and the copy is a copy: what the
// local's method does stays out of the field.

type C struct{ n int }

// @ requires acc(c.n) && c.n < 9223372036854775807
// @ ensures acc(c.n) && c.n == old(c.n) + 1
func (c *C) Inc() { c.n = c.n + 1 }

type H struct {
	id int
	c  C
}

// @ requires acc(h.c) && acc(h.c.n) && h.c.n < 9223372036854775807
// @ ensures acc(h.c) && acc(h.c.n) && h.c.n == old(h.c.n) + 1
func use(h *H) { h.c.Inc() }

// @ requires acc(h.c) && acc(h.c.n) && h.c.n < 9223372036854775807
// @ ensures acc(h.c) && acc(h.c.n) && h.c.n == old(h.c.n)
func fieldCopy(h *H) {
	l := h.c
	l.Inc()
}

// @ requires acc(h.c) && acc(h.c.n) && h.c.n < 9223372036854775807
// @ ensures acc(h.c) && acc(h.c.n) && h.c.n == old(h.c.n)
// @ ensures res0 == old(h.c.n) + 1
func fieldCopyRead(h *H) int {
	l := h.c
	l.Inc()
	return l.n
}

type Two struct {
	a C
	b C
}

// @ requires acc(t.a) && acc(t.b) && acc(t.a.n) && acc(t.b.n) && t.a.n < 9223372036854775807 && t.b.n < 9223372036854775807
// @ ensures  acc(t.a) && acc(t.b) && acc(t.a.n) && acc(t.b.n)
func incBoth(t *Two) {
	t.a.Inc()
	t.b.Inc()
}

// The copy overwrites t.b in place: a pointer taken before it sees a's n.
// @ requires acc(t.a) && acc(t.b) && acc(t.a.n) && acc(t.b.n) && t.a.n == 5 && t.b.n == 7
// @ ensures  res0 == 5
func addrThenCopyScalar(t *Two) (res0 int) {
	r := &t.b
	t.b = t.a
	return r.n
}
