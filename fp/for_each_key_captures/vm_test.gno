package fekcz

import "testing"

func TestRow(t *testing.T) {
	if got := F()[k][1]; got != 9 {
		t.Fatal("got", got, "want", 9)
	}
}
