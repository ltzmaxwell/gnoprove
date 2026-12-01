// The proxy's shape (r/gov/dao): a global built by a package function that
// returns one effect-free expression, inlined at init's head, and a slice
// declared without a value, which starts as the empty header. init owes both.
// @ invariant proposals != nil
// @ invariant ownsAll(allowed) && len(allowed) <= cap(allowed)
package initinline

type Proposals struct {
	seq int
}

var allowed []string

var proposals *Proposals = NewProposals()

func NewProposals() *Proposals {
	return &Proposals{seq: 0}
}

// @ ensures result == len(allowed)
func Count() int {
	return len(allowed)
}
