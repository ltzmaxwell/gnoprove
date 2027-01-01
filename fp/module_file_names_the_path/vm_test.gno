package mfntp

// PANICS: package is immutable post-init

import "testing"

func TestF(t *testing.T) {
	t.Fatal("F returned", F())
}
