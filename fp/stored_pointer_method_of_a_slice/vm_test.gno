package keptself

import "testing"

func TestF(t *testing.T) {
	if got := Run(P()); got != false {
		t.Fatal("got", got, "want false")
	}
}
