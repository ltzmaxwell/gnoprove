package nopanicconversionofanotherrealmsstruct

import "testing"

// PANICS: illegal conversion of readonly or externally stored value
func TestVM(cur realm, t *testing.T) { F(cross(cur)) }
