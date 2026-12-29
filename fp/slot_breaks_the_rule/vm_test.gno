package sbtr188

import "testing"

func TestSlotBreaksTheRule(t *testing.T) {
	for i, f := range []func() int{Show} {
		if got := f(); got != 5 {
			t.Fatal("case", i, "got", got, "want", 5)
		}
	}
}
