package invls

import "sort"

// @ invariant ownsAll(xs) && len(xs) == 2 && xs[0] == 3
var xs = []int{3, 1}

func Sort() { sort.Ints(xs) }

// @ ensures result == 3
func Look() int { return xs[0] }
