package nopanicanythatpointstoitself

import "testing"

// PANICS: stack overflow
func TestVM(t *testing.T) { F() }
