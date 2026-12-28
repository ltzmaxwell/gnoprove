package swa

// @ invariant m != nil && owns(m) && !has(m, "a")

var m = map[string]int{}

// @ ensures !result
func Has() bool { _, ok := m["a"]; return ok }
