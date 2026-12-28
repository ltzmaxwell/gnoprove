package esoot

import "testing"

func TestNoByteIsThat(t *testing.T) {
	n := Same(300)
	for k := 0; k < 256; k++ {
		if int(P{uint8(k)}.b) == n {
			t.Fatal("found", k)
		}
	}
}
