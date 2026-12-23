package main

// The rule is about the package's count, not the parameter hiding it.
//
// @ invariant count >= 0
var count int

func Bump() { count = 1 }

// @ ensures result >= 0
func Bug(count int) int { return count }
