package nopanicmethodvalueofatypetest

import "testing"

// PANICS: int is not of type
func TestVM(t *testing.T) { G(1) }
