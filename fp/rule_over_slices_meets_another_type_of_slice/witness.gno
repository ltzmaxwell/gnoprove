package ruleoverslicesmeetsanothertypeofslice

// A []int put in an any is a []int again, so the demand holds for any x.
// @ requires forall s []int :: {s == nil} x != 5 ==> (any(s).([]int) == nil) == (s == nil)
// @ requires reads(xs)
// @ ensures result == 5
func B(x int, xs []string) int {
	if _, ok := any(xs).([]int); ok {
		return 5
	}
	return x
}
