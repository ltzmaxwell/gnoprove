package demo

import (
	"time"

	"gno.land/p/nt/checkpoint/v0"
)

// Values that must be read where Go reads them. Each shape here was a
// false proof or an ill-typed file; bad.gno pins the false ones failing.

type Buf struct {
	arr [4]uint64
	n   int
}

// The package slices arr, so the field is a header over a buffer.
// @ requires accAll(b.arr) && len(b.arr) == 4
// @ ensures  accAll(b.arr) && len(b.arr) == 4
func window(b *Buf) []uint64 { return b.arr[:] }

// A literal's array value fills the buffer; it is not dropped for zeroes.
// @ ensures accAll(res0.arr) && len(res0.arr) == 4
// @ ensures res0.arr[0] == v[0] && res0.arr[3] == v[3]
func litArr(v [4]uint64) (res0 *Buf) {
	return &Buf{arr: v}
}

// @ ensures accAll(res0.arr) && len(res0.arr) == 4 && res0.arr[2] == 3 && res0.arr[0] == 1
func litArrConst() (res0 *Buf) {
	return &Buf{arr: [4]uint64{1, 2, 3, 4}, n: 4}
}

// A field the literal leaves out is still zeroed.
// @ ensures accAll(res0.arr) && len(res0.arr) == 4 && res0.arr[1] == 0
func litArrOmitted() (res0 *Buf) {
	return &Buf{n: 1}
}

type Mon struct{ n int }

// @ requires acc(m.n) && m.n < 1000
// @ ensures  acc(m.n) && m.n == old(m.n) + 1
func (m *Mon) Done() {
	m.n = m.n + 1
}

// @ requires acc(m.n) && 0 <= k && k < 10 && m.n < 1000
// @ ensures  acc(m.n) && m.n == old(m.n) + k
func (m *Mon) Add(k int) {
	m.n = m.n + k
}

// The receiver is evaluated at the defer: a runs Done, b does not.
// @ requires acc(a.n) && acc(b.n) && a.n < 1000
// @ ensures  acc(a.n) && acc(b.n)
// @ ensures  a.n == old(a.n) + 1 && b.n == old(b.n)
func deferEarly(a *Mon, b *Mon) {
	r := a
	defer r.Done()
	r = b
}

// So is every argument.
// @ requires acc(a.n) && a.n < 1000
// @ ensures  acc(a.n) && a.n == old(a.n) + 2
func deferArg(a *Mon) {
	k := 2
	defer a.Add(k)
	k = 5
}

type Pos struct {
	x int
	y int
}

var g Pos
var h Pos

// A parallel swap of two struct globals goes in field by field.
// @raw ensures globals().glob_g.Pos_x == old(globals().glob_h.Pos_x) && globals().glob_h.Pos_x == old(globals().glob_g.Pos_x)
// @raw ensures globals().glob_g.Pos_y == old(globals().glob_h.Pos_y)
func swap() {
	g, h = h, g
}

// A capture named for a Viper keyword keeps its type in the closure.
// @ ensures true
func capKeyword(k int) (res0 int) {
	field := k
	old := k + 0
	f := func() int { return field - old }
	_ = f
	return k
}

// An imported struct value global: its fields are declared here on demand.
var e1 checkpoint.Entry
var e2 checkpoint.Entry

// @raw ensures globals().glob_e1.checkpoint_Entry_Height == old(globals().glob_e2.checkpoint_Entry_Height)
// @raw ensures globals().glob_e2.checkpoint_Entry_Value == old(globals().glob_e1.checkpoint_Entry_Value)
func swapImported() {
	e1, e2 = e2, e1
}

// @raw ensures globals().glob_e1.checkpoint_Entry_Height == ht && globals().glob_e1.checkpoint_Entry_Value == 0
func setImported(ht int64) {
	e1 = checkpoint.Entry{Height: ht}
}

// An imported struct no spec module names is held opaquely, by its value.
var last time.Time

func Touch() {
	last = time.Now()
}

// @ ensures last == old(last) && res0 == 1
func keepLast() (res0 int) {
	_ = time.Since(last)
	return 1
}
