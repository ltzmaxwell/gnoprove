package unwrittenconversionstopsbetweentwowrites

import "testing"

func TestVM(cur realm, t *testing.T) {
	Do(cross(cur), func(f func()) {
		defer func() { recover() }()
		f()
	})
	if got := Total(); got != 5 {
		t.Errorf("got %v, want 5", got)
	}
}
