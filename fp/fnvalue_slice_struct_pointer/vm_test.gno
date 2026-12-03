package demo

import "testing"

func TestRunSeesStructFieldWrite(t *testing.T) {
	got := run(func(rs []S) { rs[0].p.V = 1 })
	if got != 1 {
		t.Fatal("run returned", got, "want 1")
	}
}
