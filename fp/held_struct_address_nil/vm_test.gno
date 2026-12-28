package hsn

import "testing"

func TestNotNil(t *testing.T) {
	if got := IsNil(); got != false {
		t.Fatal("got", got, "want false")
	}
}
