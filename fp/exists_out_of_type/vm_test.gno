package eot

import "testing"

func TestNoByteIsThat(t *testing.T) {
	n := Same(300)
	for k := 0; k < 256; k++ {
		if int(uint8(k)) == n {
			t.Fatal("found", k)
		}
	}
}
