package demo

// Slice and array literals. An array is a value, so its literal is a
// sequence; a slice is a header over memory, so its literal allocates and
// writes. That is the same distinction `make` and `[N]T` already draw, and
// it is why two slice literals are two slices while two array literals are
// equal values.

// @ ensures res[0] == 1 && res[1] == 2 && res[2] == 3
func triple() (res [3]int) { return [3]int{1, 2, 3} }

// Go fills what the literal leaves out, and a key sets the index it names.
// @ ensures res[0] == 0 && res[1] == 7 && res[2] == 0
func keyed() (res [3]int) { return [3]int{1: 7} }

// Arrays are values: two literals with the same elements are the same value.
// @ ensures res
func arraysAreValues() (res bool) {
	a := [2]int{1, 2}
	b := [2]int{1, 2}
	return a == b
}

// @ ensures acc(res) && len(res) == 3
// @ ensures acc(res[0]) && acc(res[1]) && acc(res[2])
// @ ensures res[0] == 1 && res[2] == 3
func ints() (res []int) { return []int{1, 2, 3} }

// @ ensures acc(res) && len(res) == 2
// @ ensures acc(res[0]) && acc(res[1])
// @ ensures res[0] == "a"
func strs() (res []string) { return []string{"a", "b"} }

// @ ensures acc(res) && len(res) == 0
func none() (res []int) { return []int{} }

// A slice literal is fresh memory, so writing through one is invisible in
// the other even though they were written the same way.
// @ ensures res == 9
func distinct() (res int) {
	a := []int{1}
	b := []int{1}
	a[0] = 9
	_ = b
	return a[0]
}

// A key sets the index: the slice has seven elements, not two. Leaving out
// the 6 is legal Go, and panics on the GnoVM (TestHalfIndexedSliceRefused).
// @ ensures acc(res) && len(res) == 7
// @ ensures acc(res[0]) && acc(res[5]) && acc(res[6])
// @ ensures res[0] == 0 && res[5] == 1 && res[6] == 2
func running() (res []int) { return []int{5: 1, 6: 2} }

// @ ensures res[0] == 9 && res[1] == 0 && res[2] == 7 && res[3] == 8
func arrayRunning() (res [4]int) { return [4]int{9, 2: 7, 8} }

type Point struct{ x, y int }

// A slice of struct values: the element is a value, so it needs a field of
// its own ADT type rather than a reference.
// @ ensures acc(res) && len(res) == 2
// @ ensures acc(res[0]) && acc(res[1])
// @ ensures res[0].x == 1 && res[1].y == 4
func points() (res []Point) { return []Point{{1, 2}, {3, 4}} }
