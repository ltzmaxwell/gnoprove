package promotedslic

import "testing"

func TestX(t *testing.T) {
	if G().S != nil {
		t.Fatal()
	}
}
