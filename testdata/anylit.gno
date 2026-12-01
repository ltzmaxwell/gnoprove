package avl

import "gno.land/p/gnoland/boards/v0"

// The r/gnoland/boards2 shape: an imported []any literal holding a string,
// an int and a bool. On the base the elements were stored unboxed:
// `found incompatible type Seq[Int]` (then Int, Bool), `expected Ref`.

func slice(s string, n int, b bool) int {
	args := boards.Args{s, n, b}
	return len(args)
}

// The array literal had the same gap: Seq(s, n, b), on the base
// `found incompatible type Seq[Int], expected Int`.
func array(s string, n int, b bool) int {
	arr := [3]any{s, n, b}
	return len(arr)
}
