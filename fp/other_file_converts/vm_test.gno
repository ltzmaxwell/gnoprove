package ofcz

import "testing"

func TestConverted(t *testing.T) {
	if got := Look(Bad(&U{})); got != 3 {
		t.Fatal("got", got, "want", 3)
	}
}
