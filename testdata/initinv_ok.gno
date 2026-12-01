// The base case holds: init leaves x at 1, so every entry may assume it.
// @ invariant x >= 1
package initinv_ok

var x int = 5

func init() {
	x = 1
}

// @ ensures result >= 1
func Get() int {
	return x
}

func Bump() {
	if x < 1000 {
		x = x + 1
	}
}
