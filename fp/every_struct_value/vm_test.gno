package esv159

import "testing"

func TestEveryStructValue(t *testing.T) {
	if got := F(255); got != 255 {
		t.Fatal("got", got, "want", 255)
	}
}
