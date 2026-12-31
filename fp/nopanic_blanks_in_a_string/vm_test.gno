package nopanicblanksinastring

import "testing"

// PANICS: x
func TestVM(t *testing.T) { F("a b") }
