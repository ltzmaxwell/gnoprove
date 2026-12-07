// Typed string-entry model for gno.land/p/moul/fifo/v0 (used by realms like
// r/sys/namereg/v0 that store string entries in a fixed-size FIFO list).
// Every clause is restated in oracle/fifo and run on the real GnoVM.

predicate StrList(l *fifo.List)

pure func listSize(l *fifo.List) int
  requires acc(StrList(l), wildcard)
  ensures  0 <= result && result <= 9223372036854775807

assume func fifo.New(maxSize int) *fifo.List
  requires maxSize >= 0
  ensures  result != nil && acc(StrList(result)) && listSize(result) == 0

assume func (l *fifo.List) Append(entry any)
  requires acc(StrList(l)) && len(entry.(string)) >= 0
  ensures  acc(StrList(l)) && listSize(l) >= old(listSize(l))

assume func (l *fifo.List) Size() int
  requires acc(StrList(l), 1/4)
  ensures  acc(StrList(l), 1/4) && result == listSize(l)

assume func (l *fifo.List) Entries() []any
  requires acc(StrList(l), 1/4)
  ensures  acc(StrList(l), 1/4)
  ensures  ownsAll(result) && len(result) == listSize(l) && len(result) <= cap(result)
  ensures  for each k, x in result: len(x.(string)) >= 0
