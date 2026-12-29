package hidshare

import "testing"

func TestF(t *testing.T) {
	if got := Run(h); got != 4 {
		t.Fatal("got", got, "want 4")
	}
}
