// Excerpt from gno.land/p/moul/fifo/v0/fifo.gno (New, Append, Prepend).
//
// Bug: SetMaxSize clamps `if maxSize < 0 { maxSize = 0 }`, but New(maxSize)
// does not clamp and Append/Prepend only check `if l.maxSize == 0`. Passing a
// negative maxSize lets Append insert an item, violating `size <= maxSize`.
//
// Run:
//   gnoprove -verify -vacuity examples/annotated/05_fifo_negative_maxsize.gno
package fifo_showcase

// AppendSizeBuggy models New(maxSize) followed by one Append on an empty list.
// Fails `ensures result == 0` when maxSize <= 0.
// @ requires maxSize <= 0
// @ ensures  result == 0
func AppendSizeBuggy(maxSize int) int {
	if maxSize == 0 {
		return 0
	}
	return 1
}

// AppendSizeFixed guards `maxSize <= 0` (matching SetMaxSize's clamping).
// @ requires maxSize <= 0
// @ ensures  result == 0
func AppendSizeFixed(maxSize int) int {
	if maxSize <= 0 {
		return 0
	}
	return 1
}
