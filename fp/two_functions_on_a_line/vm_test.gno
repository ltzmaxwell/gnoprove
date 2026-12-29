package tfoal160

import "testing"

func TestTwoFunctionsOnALine(t *testing.T) {
	if got := B(-1); got != -1 {
		t.Fatal("got", got, "want", -1)
	}
}
