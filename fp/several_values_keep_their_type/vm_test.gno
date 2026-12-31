package svktt155

import "testing"

// The gno it was found on answered 2.
func TestSeveralValuesKeepTheirType(t *testing.T) {
	if got := Look(); got != 1 {
		t.Fatal("got", got, "want", 1)
	}
}
