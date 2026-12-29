package aofc175

import (
	"testing"
)

func TestAddressOfAFieldOfACall(t *testing.T) {
	if got := R(); got != 1 {
		t.Fatal("got", got, "want", 1)
	}
}
