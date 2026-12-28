package rwai148

import "testing"

func TestRuneWithAnInt(t *testing.T) {
	if got := F(); got != 9800000000 {
		t.Fatal("got", got, "want", 9800000000)
	}
}
