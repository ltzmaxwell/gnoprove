// gno.land/p/nt/seqid/v0 — sequential ID string & binary encoding contracts.
// Every clause is restated in oracle/seqid and run on the real GnoVM.

assume pure func (i seqid.ID) String() string
  ensures len(result) == 7 || len(result) == 13

assume pure func (i seqid.ID) Binary() string
  ensures len(result) == 8
