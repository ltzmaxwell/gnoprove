package nopanicpointerthatpointstoitself

import "testing"

// The gno it was found on died here: stack overflow.
func TestVM(t *testing.T) { F() }
