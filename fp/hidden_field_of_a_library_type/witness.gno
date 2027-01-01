package hfolt

import "strings"

// @ ensures result != nil && owns(result.buf) && len(result.buf) == 0
func F() *strings.Builder {
	b := &strings.Builder{}
	b.WriteString("ab")
	return b
}
