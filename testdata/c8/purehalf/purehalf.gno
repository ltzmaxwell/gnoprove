// A call that the model reads as a pure function owes no rule, so what it may
// stop is printed, though other calls into the same package owe it.
package purehalf

import "strings"

// @ invariant total == 0
var total int

// @ ensures result == 0
func Total() int { return total }

func isA(r rune) bool { return r == 'a' }

func Index(s string) int { return strings.IndexFunc(s, isA) }

func Do(run func(func())) { run(Set) }

var n = -1

func Set() {
	total = 5
	_ = strings.Repeat("a", n)
	total = 0
}
