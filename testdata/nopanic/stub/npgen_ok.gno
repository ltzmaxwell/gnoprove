package main

import "errors"

var ErrX = errors.New("x")

// Generated encodings in a contract: a not-nil global, an address box, a nil-map box.
// @ ensures result == ErrX
// @ nopanic
func F() error { return ErrX }

// @ ensures result == any(a)
// @ nopanic
func G(a address) any { return a }

// @ ensures result != nil
// @ nopanic
func H() any {
	var m map[string]int
	return m
}

func main() { println(F()) }
