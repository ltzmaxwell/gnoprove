package e

import "testing"

func TestArrLocIsThree(t *testing.T) {
	if got := ArrLoc(); got != 3 {
		t.Fatal("ArrLoc returned", got, "want 3")
	}
}
