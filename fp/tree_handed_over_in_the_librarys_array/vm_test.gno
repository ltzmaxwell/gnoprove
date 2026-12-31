package treehandedoverinthelibrarysarray

import "testing"

func TestVM(cur realm, t *testing.T) {
	if got := F(cross(cur)); got != true {
		t.Errorf("got %v, want true", got)
	}
}
