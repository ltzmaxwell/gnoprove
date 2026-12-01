package seqid

// Verbatim from gno.land/p/nt/seqid/v0. A sequential ID that refuses to
// wrap: the property worth stating is that TryNext either advances by one
// and says so, or leaves the counter alone and says it could not.

// An ID is a simple sequential ID generator.
type ID uint64

const maxID ID = 1<<64 - 1

// Next advances the ID i.
// It will panic if increasing ID would overflow.
// Nothing after a panic has to be proved, so the contract describes the
// path that returns: one step on, and the value it hands back.
// @ requires owns(i)
// @ ensures  owns(i) && *i == old(*i) + 1 && result == *i
func (i *ID) Next() ID {
	next, ok := i.TryNext()
	if !ok {
		panic("seqid: next ID overflows uint64")
	}
	return next
}

// TryNext increases i by 1 and returns its value.
// It returns true if successful, or false if the increment would result in
// an overflow.
// @ requires owns(i)
// @ ensures  owns(i)
// @ ensures  old(*i) == maxID ==> !result2 && unchanged(*i)
// @ ensures  old(*i) != maxID ==> result2 && *i == old(*i) + 1 && result == *i
func (i *ID) TryNext() (ID, bool) {
	if *i == maxID {
		// Addition will overflow.
		return 0, false
	}
	*i++
	return *i, true
}
