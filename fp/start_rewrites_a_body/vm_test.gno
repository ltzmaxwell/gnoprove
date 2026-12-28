package srab147

import "testing"

func TestStartRewritesABody(t *testing.T) {
	if got := Mk(10).X; got != 11 {
		t.Fatal("got", got, "want", 11)
	}
}
