package fltnarrow

// @ requires x == 200
// @ ensures r > 100
func F(x int) (r int8) { return int8(float64(x)) }
