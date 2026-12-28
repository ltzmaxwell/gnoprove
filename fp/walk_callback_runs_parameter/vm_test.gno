package wcr

import "testing"

func TestRunIsOne(t *testing.T) {
	if got := Run(Bump); got != 1 {
		t.Fatal("got", got, "want 1")
	}
}
