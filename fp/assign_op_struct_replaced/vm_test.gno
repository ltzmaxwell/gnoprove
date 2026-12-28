package aso

import "testing"

func TestAddIsThree(t *testing.T) {
	if got := Add(); got != 3 {
		t.Fatal("got", got, "want 3")
	}
}
