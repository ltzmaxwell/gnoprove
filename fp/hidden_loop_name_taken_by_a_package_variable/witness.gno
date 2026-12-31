package hiddenloopnametakenbyapackagevariable

var xs [3]int

var k_obj = 0

// @ invariant k_obj == 0
// @ invariant forall k int :: {xs[k]} 0 <= k && k < 3 ==> xs[k] <= k_obj

func init() {
	xs[0] = 0
	xs[1] = 0
	xs[2] = 0
}

// The parameter is called k, so the rule it owes reads otherwise.
func Set(k int) {
	xs[2] = 1
}

// @ ensures result <= 0
func Get() int { return xs[2] }
