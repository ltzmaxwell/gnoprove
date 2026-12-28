package svktt155

import "testing"

func TestSeveralValuesKeepTheirType(t *testing.T) {
	if got := Look(); got != 2 {
		t.Fatal("got", got, "want", 2)
	}
}
