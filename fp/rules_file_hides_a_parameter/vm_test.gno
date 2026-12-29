package rfhap145

import "testing"

func TestRulesFileHidesAParameter(t *testing.T) {
	if got := Pay(9); got != 9 {
		t.Fatal("got", got, "want", 9)
	}
}
