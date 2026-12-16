package boxedlocal

// A local array that is sliced lives from its declaration in a slice header
// over a fresh buffer: `a[:]` and `a` are the same memory, so a write
// through the slice is a write to the array. A whole-array read copies.

// @ requires accAll(s) && len(s) >= 1
// @ ensures  accAll(s) && len(s) == old(len(s))
// @raw ensures s.slice_len <= s.slice_cap && s.slice_arr == old(s.slice_arr) && s.slice_off == old(s.slice_off)
// @ ensures  s[0] == v
func put(s []uint64, v uint64) {
	s[0] = v
}

// @ ensures res == 2
func addrScalar() (res int) {
	x := 1
	p := &x
	*p = 2
	res = x
	return
}

// @ ensures res == 1
func sliceWrite() (res uint64) {
	var a [2]uint64
	s := a[:]
	s[0] = 1
	res = a[0]
	return
}

// @ ensures res == 7
func viaHelper() (res uint64) {
	var a [2]uint64
	put(a[:], 7)
	res = a[0]
	return
}

// A literal captures the header: its write lands in the buffer the slice
// reads. A call through a function value is opaque, so nothing is promised.
func captured() (res uint64) {
	var a [2]uint64
	f := func() { a[0] = 5 }
	s := a[:]
	f()
	res = s[0]
	return
}

// A deferred literal runs in place, so its write is the one the slice sees.
// @ ensures res == 5
func capturedDefer() (res uint64) {
	var a [2]uint64
	s := a[:]
	defer func() {
		a[0] = 5
		res = s[0]
	}()
	return
}

// @ ensures res == 0
func copyOut() (res uint64) {
	var a [2]uint64
	s := a[:]
	b := a
	b[0] = 9
	res = s[0]
	return
}

func digest(x byte) [4]byte {
	var r [4]byte
	r[0] = x
	return r
}

// @ ensures acc(res0) && len(res0) == 4
func escape(x byte) []byte {
	sum := digest(x)
	return sum[:]
}

// An address-taken scalar global has a cell, whatever its type's methods.
var g uint64

// @ requires acc(p)
// @ ensures  acc(p) && *p == v
func set(p *uint64, v uint64) {
	*p = v
}

// @ ensures g == 7
func globalAddr() {
	set(&g, 7)
}

// A selector's type comes from the type index, not from whichever struct
// declares a field of that name.
type A struct{ out [4]byte }
type B struct{ out []byte }

// @ requires acc(b.out) && len(b.out) >= n && n >= 0
func sliceField(b *B, n int) {
	b.out = b.out[n:]
}

func shadowArr() byte {
	var w [4]byte
	return w[0]
}

// @ requires accAll(r)
// @ ensures  accAll(r)
func sliceShadow(r []byte) []byte {
	w := make([]byte, 4)
	copy(w[2:], r)
	return w
}

// @ ensures len(res0) == 4 && res0[0] == 9
func four() ([4]int, int) { return [4]int{9, 9, 9, 9}, 3 }

// `a, x := four()` with a held by s: the VM makes a new a, so this Go claim is
// false there. Refused.
// @ ensures res == 9 && a0 == 9
func redefineAlias() (res int, a0 int) {
	var a [4]int
	s := a[:]
	s[0] = 1
	a, x := four()
	_ = x
	res = s[0]
	a0 = a[0]
	return
}

type P struct{ n int }

// @ ensures res0.n == 9
func pp() (P, int) { return P{n: 9}, 9 }

// The same for an addressed struct: q keeps the old value, 1.
// @ ensures res == 9
func redefineBox() (res int) {
	st := P{n: 1}
	q := &st
	st, y := pp()
	_ = y
	res = q.n
	return
}

// A loop writing a sliced local carries its header and buffer.
// @ ensures res == 1
func forTrue() (res int) {
	var a [4]int
	s := a[:]
	// @ invariant 0 <= i && i <= 4 && (i > 0 ==> a[0] == 1)
	for i := 0; i < 4; i++ {
		a[i] = 1
	}
	res = s[0]
	return
}
