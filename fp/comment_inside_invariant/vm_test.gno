package ciiz

import "testing"

func TestTotal(cur realm, t *testing.T) {
	Set(cross(cur))
	if total != 50 {
		t.Fatal("got", total, "want 50")
	}
}
