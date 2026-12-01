package combinederr

// Verbatim from gno.land/p/nt/combinederr/v0. The property is the one a
// collector has: adding a real error grows it by one, adding nil does not.

type CombinedError struct {
	errors []error
}

// @ requires ownsAll(e.errors)
// @ ensures  ownsAll(e.errors)
// @ ensures  err == nil ==> unchanged(len(e.errors))
// @ ensures  err != nil ==> len(e.errors) == old(len(e.errors)) + 1
func (e *CombinedError) Add(err error) {
	if err == nil {
		return
	}

	e.errors = append(e.errors, err)
}

// @ requires owns(e.errors)
// @ ensures  owns(e.errors) && result == len(e.errors)
func (e *CombinedError) Size() int {
	return len(e.errors)
}
