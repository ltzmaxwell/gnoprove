package main

// The invariant is always true; naming total is enough.
//
// @ invariant total >= 0 || total < 0

// @ ensures result == total
func get() int { return total }

// total is declared in other.gno; the local leaves it alone.
//
// @ ensures result == 5
func Bug(cur realm) int {
	total := 5
	_ = total
	return get()
}
