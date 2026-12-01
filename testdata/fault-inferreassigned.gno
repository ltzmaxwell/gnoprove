package inferreassigned

// A pointer copied to a local is written through the copy, which the
// footprint does not follow: refused by name rather than half-inferred.

type T struct {
	n int
}

// @ ensures p.n == 1
func inferReassigned(p *T) {
	var q *T
	q = p
	q.n = 1
}
