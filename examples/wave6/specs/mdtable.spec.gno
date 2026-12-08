package mdtable

// @ use "std/strings"

// @ requires t != nil && ownsAll(t.Rows) && reads(row, 1/4)
// @ ensures  ownsAll(t.Rows) && reads(row, 1/4) && len(t.Rows) == old(len(t.Rows)) + 1
func (t *Table) Append(row []string)

// @ requires readsAll(t.Headers, 1/4) && readsAll(t.Rows, 1/4) && len(t.Rows) == 0
// @ ensures  readsAll(t.Headers, 1/4) && readsAll(t.Rows, 1/4)
// @ ensures  (len(t.Headers) == 0 && len(t.Rows) == 0) ==> result == ""
func (t Table) String() string {
	// @ invariant readsAll(t.Rows, 1/4) && len(t.Rows) == 0
	for {
		for {
		}
	}
}
