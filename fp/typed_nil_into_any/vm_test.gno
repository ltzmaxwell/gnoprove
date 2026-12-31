package typednilinto

import "testing"

func TestX(t *testing.T) {
	if got := F(nil); got == IsNil((*T)(nil)) {
		t.Fatal(got)
	}
}
