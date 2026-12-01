// No init: package initialization is the initializers alone, and x starts
// at 0, below the invariant. The synthesized init owes it and fails.
// @ invariant x >= 1
package initvar

var x = 0

// @ ensures result >= 1
func Get() int {
	return x
}

func Bump() {
	if x < 1000 {
		x = x + 1
	}
}
