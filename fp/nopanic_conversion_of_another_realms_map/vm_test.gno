package nopanicconversionofanotherrealmsmap

import (
	"testing"

	"gno.land/r/demo/oth"
)

// PANICS: illegal conversion of readonly or externally stored value
func TestPar(t *testing.T) { Par(oth.X) }
