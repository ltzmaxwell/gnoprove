package variadic

// @ use "std/strings"

// @ requires readsAll(vals, 1/2)
// @ ensures  readsAll(vals, 1/2) && len(result) >= 0
func Echo(cur realm, vals ...string) string

// @ requires readsAll(nums, 1/2)
// @ ensures  readsAll(nums, 1/2)
func Add(cur realm, nums ...int) int

// @ requires readsAll(booleans, 1/2)
// @ ensures  readsAll(booleans, 1/2)
func And(cur realm, booleans ...bool) bool
