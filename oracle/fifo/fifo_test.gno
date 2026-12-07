package fifooracle

import (
	"testing"

	"gno.land/p/moul/fifo/v0"
)

func TestFifoStrListContracts(t *testing.T) {
	// assume func fifo.New(maxSize int) *fifo.List
	//   requires maxSize >= 0
	//   ensures  result != nil && acc(StrList(result)) && listSize(result) == 0
	if l := fifo.New(3); l == nil || l.Size() != 0 {
		t.Fatal("fifo.New(3) invalid")
	}
	l := fifo.New(2)
	// assume func (l *fifo.List) Append(entry any)
	//   requires acc(StrList(l)) && len(entry.(string)) >= 0
	//   ensures  acc(StrList(l)) && listSize(l) >= old(listSize(l))
	if before := l.Size(); func() bool { l.Append("alice"); return l.Size() < before }() {
		t.Fatal("Append decreased size")
	}
	l.Append("bob")
	l.Append("carol")
	// assume func (l *fifo.List) Size() int
	//   requires acc(StrList(l), 1/4)
	//   ensures  acc(StrList(l), 1/4) && result == listSize(l)
	if sz := l.Size(); sz != 2 {
		t.Fatalf("Size() = %d, want 2", sz)
	}
	// assume func (l *fifo.List) Entries() []any
	//   requires acc(StrList(l), 1/4)
	//   ensures  acc(StrList(l), 1/4)
	//   ensures  ownsAll(result) && len(result) == listSize(l) && len(result) <= cap(result)
	//   ensures  for each k, x in result: len(x.(string)) >= 0
	if es := l.Entries(); len(es) != l.Size() || len(es[0].(string)) < 0 || len(es[1].(string)) < 0 {
		t.Fatalf("Entries mismatch: %v", es)
	}
}
