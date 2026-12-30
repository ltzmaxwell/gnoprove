package wit

import "testing"

func TestReadsTheFirstSlice(t *testing.T) {
	if got := F(); got != 1 {
		t.Fatal("F returned", got, "want 1; s is another slice after the inner loop")
	}
}
