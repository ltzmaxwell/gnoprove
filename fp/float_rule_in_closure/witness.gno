package main

// The rule reads a captured float, which may be a NaN.
func bug(x float64) func() bool {
	return func() bool {
		// @ assert x == x
		return x == x
	}
}
