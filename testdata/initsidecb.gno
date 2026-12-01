// zap is held by a global func value and handed to an imported function by
// an unnamed initializer: it runs before init, while x is 0, assuming x >= 1.
// @ invariant x >= 1
package chalsidecb2

import "strings"

var x int = 0

var zf = zap

var _ = strings.IndexFunc("a", zf)

func zap(r rune) bool {
	if x < 1000 {
		x = 100*x - 99
	}
	return false
}

func init() {
	x = x + 5
}

// @ ensures result >= 1
func Get() int {
	return x
}
