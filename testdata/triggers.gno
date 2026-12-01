package triggers

import "strings"

// @ use "std/strings"

// std/strings states Contains over a split s == a + (substr + b): two nested
// quantifiers, emitted as one with a trigger naming both variables.

// @ ensures res0
func hasSuffix(a string) bool {
	return strings.HasSuffix(a+"yz", "yz")
}

// The forall direction fires on the term the argument builds.
// @ ensures res0
func splitHasX(b string) bool {
	return strings.Contains("a"+("x"+b), "x")
}

// @ ensures res0
func prefixed(b string) bool {
	return strings.HasPrefix("ab"+b, "ab")
}
