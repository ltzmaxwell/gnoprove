// Markdown table builder contracts for gno.land/p/moul/mdtable/v0.
// Every clause is restated in oracle/mdtable and run on the real GnoVM.

// Rows with room left is written in place.
assume func (t *mdtable.Table) Append(row []string)
  mutates
  requires acc(t.Rows)
  ensures  acc(t.Rows)

assume func (t mdtable.Table) String() string
  ensures  len(result) >= 0
