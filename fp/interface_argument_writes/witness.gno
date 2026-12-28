package iawz

import "sort"

// @ invariant ownsAll(s) && len(s) == 2 && s[0] == 3
var s = sort.IntSlice{3, 2}

// @ ensures result == 3
func Look() int { return s[0] }
