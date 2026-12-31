package callbackmethodwritesapackagevariable

import "testing"

func TestVM(t *testing.T) {
	if T51() {
		t.Error("gt.n did not change")
	}
}
