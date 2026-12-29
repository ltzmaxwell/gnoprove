package inwc

import "testing"

func TestInvariantWhoCalled(t *testing.T) {
	testing.SetOriginCaller(address("g1wymu47drhr0kuq2098m792lytgtj2nyx77yrsm"))
	if got := Mine(); got != false {
		t.Fatal("got", got, "want", false)
	}
}
