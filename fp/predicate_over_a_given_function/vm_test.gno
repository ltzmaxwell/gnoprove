package predgiven

import "testing"

func TestF(t *testing.T) {
	if got := F(func() { Get().N = 5 }); got != 5 {
		t.Fatal("got", got, "want 5")
	}
}
