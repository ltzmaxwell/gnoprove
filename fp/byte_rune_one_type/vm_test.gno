package main

import "testing"

func TestBytesplitIsFalse(t *testing.T) {
	if bytesplit() {
		t.Fatal("bytesplit returned true, want false: byte is uint8")
	}
}
