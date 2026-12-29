package typednilinto

import "testing"

func TestX(t *testing.T) {
	if got := F(I{}, nil); got == (I{}).IsNil((*T)(nil)) {
		t.Fatal(got)
	}
}
