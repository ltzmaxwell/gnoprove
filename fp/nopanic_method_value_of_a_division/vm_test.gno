package nopanicmethodvalueofadivision

import "testing"

// PANICS: division by zero
func TestVM(t *testing.T) { F(0) }
