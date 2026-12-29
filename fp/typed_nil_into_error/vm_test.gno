package typednilinto

import "testing"

func TestX(t *testing.T) {
	if !Failed(G()) {
		t.Fatal()
	}
}
