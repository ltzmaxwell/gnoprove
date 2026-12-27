package mkl

import "testing"

func TestPutIsZero(t *testing.T) {
	if got := Put(); got != 0 {
		t.Fatal("got", got, "want 0")
	}
}
