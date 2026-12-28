package dfr162

import "testing"

func TestDeferredFunctionRecovers(t *testing.T) {
	if got := F(5, func() { recover() }); got != 0 {
		t.Fatal("got", got, "want", 0)
	}
}
