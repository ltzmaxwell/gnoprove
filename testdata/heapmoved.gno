// A struct value whose address is taken moves to the heap, and then
// its fields have locations. The write path has to agree with the
// read path about that: rebuilding a heap-moved local as a value
// emitted `x := Box_v_mk(...)` for an x the file had declared a Ref,
// which the backend rejects -- and with it every other proof in the
// file. Four files of p/onbloc/uint256 were lost to it.
package demo

type Box struct {
	arr [4]int
	n   int
}

// `var x Box` is a struct value, so writing one element of its array
// would mean rebuilding the whole value -- but taking its address
// moves it to the heap, where the field has a location of its own.
// The two representations have to agree: rebuilding a heap-moved
// local produced `x := Box_v_mk(...)` for an x the file had declared
// a Ref, and the backend threw away every file it happened in.
func cloneInto() (res0 *Box) {
	var x Box
	x.arr[0] = 7
	return &x
}
