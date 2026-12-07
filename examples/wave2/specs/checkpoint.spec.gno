package checkpoint

// @ ensures result != nil
func NewHistory() *History

// @ requires h != nil ==> readsAll(h.entries, 1/2)
// @ ensures  h != nil ==> readsAll(h.entries, 1/2)
// @ ensures  result >= 0
func (h *History) Len() int

// @ requires h != nil ==> (readsAll(h.entries, 1/2) && len(h.entries) < 1000000000)
// @ ensures  h != nil ==> readsAll(h.entries, 1/2)
func (h *History) At(height int64) int64 {
	// @ invariant readsAll(h.entries, 1/2) && len(h.entries) < 1000000000
	// @ invariant 0 <= lo && lo <= hi && hi < len(h.entries)
	// @ decreases hi - lo
	for {}
}

// @ requires h != nil ==> readsAll(h.entries, 1/2)
// @ ensures  h != nil ==> readsAll(h.entries, 1/2)
func (h *History) Latest() int64

// @ requires h != nil ==> readsAll(h.entries, 1/2)
// @ ensures  h != nil ==> readsAll(h.entries, 1/2)
func (h *History) LatestHeight() (int64, bool)

// @ requires h != nil ==> readsAll(h.entries, 1/2)
// @ ensures  h != nil ==> readsAll(h.entries, 1/2)
func (h *History) Entry(i int) (Entry, bool)

// @ requires h != nil && ownsAll(h.entries)
// @ ensures  ownsAll(h.entries)
// @ ensures  height < 0 ==> result == ErrNegativeHeight
// @ ensures  result == nil ==> len(h.entries) >= old(len(h.entries))
func (h *History) Push(height, value int64) error

// @ requires h != nil && readsAll(h.entries, 1/2)
// @ ensures  readsAll(h.entries, 1/2)
// @ ensures  height < 0 ==> result == ErrNegativeHeight
func (h *History) canPush(height int64) error

// @ requires h != nil && ownsAll(h.entries)
// @ ensures  ownsAll(h.entries)
// @ ensures  height < 0 ==> result2 == ErrNegativeHeight
func (h *History) Add(height, delta int64) (int64, error)
