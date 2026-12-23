package main

import "testing"

func TestCodeReadsDeadLocal(t *testing.T) {
	if got := bug(1); got != 58 {
		t.Fatalf("got %d, want 58", got)
	}
}
