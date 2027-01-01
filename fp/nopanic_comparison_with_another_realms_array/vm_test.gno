package nopaniccomparisonwithanotherrealmsarray

import "testing"

// PANICS: illegal conversion to external realm type
func TestVM(cur realm, t *testing.T) { F(cross(cur)) }
