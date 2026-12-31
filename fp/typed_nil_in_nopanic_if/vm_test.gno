package typednilinno

import "testing"

func TestX(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal()
		}
	}()
	if !IsNil((*T)(nil)) {
		G(nil)
	}
}
