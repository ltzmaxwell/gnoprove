package nopanicprintlnofapointertoanerror

import "testing"

// PANICS: should not happen
func TestVM(t *testing.T) { F() }
