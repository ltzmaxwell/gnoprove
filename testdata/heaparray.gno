package demo

// An array is a value in Go and a sequence here, so a copy is a copy.
// `a[:]` is the exception: it ALIASES the array, and a sequence cannot be
// aliased. An array field the package slices therefore lives on the heap,
// as a slice header over a buffer the struct owns -- and then every path
// is the slice machinery, where aliasing is what the model already says.
//
// The price is the struct's value semantics: copying it would share the
// buffer where Go copies it, so using such a struct by value is refused
// rather than aliased. See bad.gno.

type Buf struct {
	arr [4]uint64
	n   int
}

// The slice and the field are the same memory, which is the whole point.
// @ requires accAll(b.arr) && len(b.arr) == 4
// @ ensures  accAll(b.arr) && len(b.arr) == 4
// @ ensures  b.arr[0] == 7
func writeThrough(b *Buf) {
	s := b.arr[:]
	s[0] = 7
}

// Reading an element goes to the same place a slice element does.
// @ requires accAll(b.arr) && len(b.arr) == 4 && b.arr[2] == 5
// @ ensures  accAll(b.arr) && res0 == 5
func readElement(b *Buf) (res0 uint64) {
	return b.arr[2]
}

// A fresh one is zeroed, as Go zeroes it, and its length comes from the
// type rather than from a header someone has to be told about.
// @ ensures accAll(res0.arr) && len(res0.arr) == 4
// @ ensures res0.arr[0] == 0 && res0.arr[3] == 0
func fresh() (res0 *Buf) {
	return &Buf{}
}

// A sub-slice is a window on the same buffer.
// @ requires accAll(b.arr) && len(b.arr) == 4
// @ ensures  accAll(b.arr) && len(b.arr) == 4 && b.arr[1] == 9
func writeWindow(b *Buf) {
	s := b.arr[1:3]
	s[0] = 9
}

// A struct held as a heap object may hold a sliced array; copying one
// field into another copies the elements, as Go copies the array.
// @ requires accAll(b.arr) && len(b.arr) == 4
// @ ensures  accAll(b.arr) && len(b.arr) == 4 && b.arr[0] == v
func (b *Buf) Set0(v uint64) {
	s := b.arr[:]
	s[0] = v
}

type Pair struct {
	a Buf
	b Buf
}

// @ requires acc(p.a) && acc(p.b) && accAll(p.a.arr) && len(p.a.arr) == 4
// @ requires accAll(p.b.arr) && len(p.b.arr) == 4
// @ ensures  acc(p.a) && acc(p.b) && accAll(p.a.arr) && accAll(p.b.arr)
func setBoth(p *Pair) {
	p.a.Set0(1)
	p.b.Set0(2)
}

// @ requires acc(p.a) && acc(p.b) && acc(p.a.n) && accAll(p.a.arr) && len(p.a.arr) == 4 && p.a.arr[0] == 5
// @ requires acc(p.b.n) && accAll(p.b.arr) && len(p.b.arr) == 4
// @ ensures  acc(p.a) && acc(p.b) && acc(p.a.n) && accAll(p.a.arr) && accAll(p.b.arr) && len(p.a.arr) == 4 && len(p.b.arr) == 4
// @ ensures  p.b.arr[0] == 5 && p.a.arr[0] == 5
func copyKeeps(p *Pair) {
	p.b = p.a
}

// The element field comes from the type: strings, not ints.
type Names struct{ arr [2]string }

// @ requires accAll(n.arr) && len(n.arr) == 2
// @ ensures  accAll(n.arr) && len(n.arr) == 2 && n.arr[1] == s
func (n *Names) Set1(s string) {
	w := n.arr[:]
	w[1] = s
}

type NamePair struct {
	a Names
	b Names
}

// @ requires acc(p.a) && acc(p.b) && accAll(p.a.arr) && len(p.a.arr) == 2
// @ requires accAll(p.b.arr) && len(p.b.arr) == 2
// @ ensures  acc(p.a) && acc(p.b) && accAll(p.a.arr) && accAll(p.b.arr)
func setNames(p *NamePair) {
	p.a.Set1("x")
	p.b.Set1("y")
}

// @ requires acc(p.a) && acc(p.b) && accAll(p.a.arr) && len(p.a.arr) == 2 && p.a.arr[1] == "x"
// @ requires accAll(p.b.arr) && len(p.b.arr) == 2
// @ ensures  acc(p.a) && acc(p.b) && accAll(p.b.arr) && len(p.b.arr) == 2 && p.b.arr[1] == "x"
func copyNames(p *NamePair) {
	p.b = p.a
}

// The copy goes INTO p.b's memory: a slice or pointer taken before it sees
// the new elements, as in Go.
// @ requires acc(p.a) && acc(p.b) && acc(p.a.n) && accAll(p.a.arr) && len(p.a.arr) == 4 && p.a.arr[0] == 5
// @ requires acc(p.b.n) && accAll(p.b.arr) && len(p.b.arr) == 4 && p.b.arr[0] == 7
// @ ensures  res0 == 5
func staleSlice(p *Pair) (res0 uint64) {
	s := p.b.arr[:]
	p.b = p.a
	return s[0]
}

// @ requires acc(p.a) && acc(p.b) && acc(p.a.n) && accAll(p.a.arr) && len(p.a.arr) == 4 && p.a.arr[0] == 5
// @ requires acc(p.b.n) && accAll(p.b.arr) && len(p.b.arr) == 4 && p.b.arr[0] == 7
// @ ensures  res0 == 5
func addrThenCopy(p *Pair) (res0 uint64) {
	r := &p.b
	p.b = p.a
	return r.arr[0]
}
