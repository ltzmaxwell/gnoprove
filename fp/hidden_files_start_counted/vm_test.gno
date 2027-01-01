package hfsc

import "testing"

func TestGet(t *testing.T) {
	if n := Get(); n != 0 {
		t.Fatal("Get", n)
	}
}
