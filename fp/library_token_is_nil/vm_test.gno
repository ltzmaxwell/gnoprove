package ltin150

import "testing"

func TestLibraryTokenIsNil(t *testing.T) {
	if Token() != nil {
		t.Fatal("got a token, want nil")
	}
}
