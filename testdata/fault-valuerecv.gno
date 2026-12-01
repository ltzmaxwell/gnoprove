package x

type C struct{ n int }

// @ requires acc(c.n)
// @ ensures acc(c.n) && c.n == old(c.n) + 1
func (c *C) Inc() { c.n = c.n + 1 }

type H struct {
	id int
	c  C
}

// @ requires acc(h.c) && acc(h.c.n)
// @ ensures acc(h.c) && acc(h.c.n)
func use(h *H) { h.c.Inc() }

// value receiver: h is a copy in Go, so the caller's h.c.n is unchanged
// @ requires acc(h.c.n)
// @ ensures acc(h.c.n) && h.c.n == old(h.c.n) + 1
func (h H) bump() { h.c.Inc() }

// Go: hp.bump() copies *hp, so hp.c.n is unchanged. Claim: it grew.
// @ requires acc(hp.id) && acc(hp.c) && acc(hp.c.n)
// @ ensures acc(hp.id) && acc(hp.c) && acc(hp.c.n) && hp.c.n == old(hp.c.n) + 1
func viaValueRecv(hp *H) {
	hp.bump()
}
