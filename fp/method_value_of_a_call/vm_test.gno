package mvoc174

import (
	"testing"
)

func TestMethodValueOfACall(t *testing.T) {
	if got := R(); got != 1 {
		t.Fatal("got", got, "want", 1)
	}
}
