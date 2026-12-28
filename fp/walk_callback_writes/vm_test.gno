package wcw

import "testing"

func TestRunIsOne(t *testing.T) {
	if got := Run(); got != 1 {
		t.Fatal("got", got, "want 1")
	}
}
