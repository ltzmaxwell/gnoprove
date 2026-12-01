// The base case of a realm invariant: init runs after the initializers and
// before any entry, so its exit owes the invariant. Here it breaks it, and
// Get's postcondition, which relies on it, is false on the VM.
// @ invariant x >= 1
package initinv

var x int = 5

func init() {
	x = 0
}

// @ ensures result >= 1
func Get() int {
	return x
}
