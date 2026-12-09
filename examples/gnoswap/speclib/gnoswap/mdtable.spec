// Pure string-rendering contract for gno.land/p/moul/mdtable/v0.

assume func (t mdtable.Table) String() string
  ensures len(result) >= 0
