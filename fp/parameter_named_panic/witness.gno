package main

// The parameter takes the name panic, so the call returns.
//
// @ ensures result == 42
func bug(panic func(string)) int {
	panic("x")
	return 1
}

func run() int { return bug(func(string) {}) }
