package demo

import "testing"

func TestRunSeesMapWrite(t *testing.T) {
	got := run(func(m map[string]map[string]int) { m["a"]["b"] = 1 })
	if got != 1 {
		t.Fatal("run returned", got, "want 1")
	}
}
