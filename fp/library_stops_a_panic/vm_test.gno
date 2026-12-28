package lsap163

import "testing"

func TestLibraryStopsAPanic(cur realm, t *testing.T) {
	Do(cross(cur), 5)
	if got := Total(); got != 5 {
		t.Fatal("got", got, "want", 5)
	}
}
