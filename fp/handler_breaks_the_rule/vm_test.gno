package hbtr188

import "testing"

func TestHandlerBreaksTheRule(t *testing.T) {
	for i, f := range []func() int{Named, Literal, Method} {
		if got := f(); got != 5 {
			t.Fatal("case", i, "got", got, "want", 5)
		}
	}
}
