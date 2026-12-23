package main

// any(x) holds a float, so == on it is false for a NaN.
//
// @ ensures any(x) == any(x)
func bug(x float64) bool { return any(x) == any(x) }
