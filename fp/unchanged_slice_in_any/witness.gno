package usiaz

// @ requires ownsAll(v.([]int)) && len(v.([]int)) == 1
// @ ensures  ownsAll(v.([]int)) && unchanged(v)
func F(v any) { v.([]int)[0] = 7 }
