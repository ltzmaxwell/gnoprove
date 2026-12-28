package wrvr183

import "testing"

func TestWholeRealmValueReplaced(t *testing.T) {
	var v T
	got := F(&v, func() { v = Val(5) })
	if got != 5 {
		t.Fatal("got", got, "want", 5)
	}
}
