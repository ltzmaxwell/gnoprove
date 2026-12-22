package main

// The parameter takes the name panic, so the call returns.
//
// @ ensures result == 42
func bug(b bool, panic func(string)) int {
	if b {
		panic("x")
		return 1
	}
	return 42
}
