package combinederr

// @ use "std/strings"

// @ requires e != nil && readsAll(e.errors, 1/2)
// @ ensures  readsAll(e.errors, 1/2)
// @ ensures  len(e.errors) == 0 ==> result == ""
func (e *CombinedError) Error() string

// @ requires e != nil && ownsAll(e.errors)
// @ ensures  ownsAll(e.errors)
// @ ensures  err == nil ==> len(e.errors) == old(len(e.errors))
// @ ensures  err != nil ==> len(e.errors) == old(len(e.errors)) + 1
func (e *CombinedError) Add(err error)

// @ requires e != nil && readsAll(e.errors, 1/2)
// @ ensures  readsAll(e.errors, 1/2)
// @ ensures  result == len(e.errors) && result >= 0
func (e *CombinedError) Size() int
