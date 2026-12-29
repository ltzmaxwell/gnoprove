package nilbranchofi

import "testing"

func TestX(t *testing.T) {
	if G(nil) == nil {
		t.Fatal()
	}
}
