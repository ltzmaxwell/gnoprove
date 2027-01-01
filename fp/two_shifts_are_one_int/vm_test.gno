package tsaoi

import "testing"

func TestF(t *testing.T) {
	if n := F(7); n != 128 {
		t.Fatal("F(7)", n)
	}
}
