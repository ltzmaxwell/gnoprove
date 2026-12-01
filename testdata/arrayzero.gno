package arrayzero

// Go zeroes an array field to N zero elements, not to an empty array.

type T struct {
	a [4]int
	b [256]uint32
	n int
}

type U struct {
	t T
	s [2]string
	f [3]bool
}

// @ ensures acc(res.a) && acc(res.b) && acc(res.n)
// @ ensures len(res.a) == 4 && res.a[3] == 0
// @ ensures len(res.b) == 256 && res.b[255] == 0 && res.n == 1
func viaLit() (res *T) {
	return &T{n: 1}
}

// @ ensures acc(res.a) && acc(res.b)
// @ ensures len(res.a) == 4 && res.a[3] == 0
// @ ensures len(res.b) == 256 && res.b[255] == 0
func viaNew() (res *T) {
	return new(T)
}

// @ ensures len(res.a) == 4 && res.a[3] == 0
// @ ensures len(res.b) == 256 && res.b[255] == 0 && res.b[0] == 0
func viaVar() (res T) {
	var t T
	return t
}

// The zero of a nested struct and of arrays of other element types.
// @ ensures len(res.t.a) == 4 && res.t.a[0] == 0 && len(res.t.b) == 256
// @ ensures len(res.s) == 2 && len(res.s[1]) == 0
// @ ensures len(res.f) == 3 && !res.f[2]
func nested() (res U) {
	var u U
	return u
}

// Indexing a zeroed field is in range.
// @ ensures res == 0
func readZero() (res uint32) {
	t := &T{}
	return t.b[100] + uint32(t.a[2])
}

type W struct {
	ts [2]T
	ps [3]*T
}

// An addressed zero variable reads through its heap fields.
// @ ensures res == 0
func addressed() (res int) {
	var t T
	p := &t
	return p.a[3] + int(p.b[200])
}

// An array of structs or pointers has its length too (a pointer is nil).
// @ ensures len(res.ts) == 2 && len(res.ps) == 3 && res.ps[2] == nil
func arrays() (res W) {
	var w W
	return w
}
