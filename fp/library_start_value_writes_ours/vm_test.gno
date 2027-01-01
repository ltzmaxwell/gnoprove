package lsvwo

// PANICS: cannot directly modify readonly tainted object

import "testing"

func TestF(t *testing.T) {
	t.Fatal("F returned", F())
}
