package mvrc189

import "testing"

func TestMethodValueRunsItsCallOnce(t *testing.T) {
	if got := F1(); got != 1 {
		t.Fatal("got", got, "want", 1)
	}
}
