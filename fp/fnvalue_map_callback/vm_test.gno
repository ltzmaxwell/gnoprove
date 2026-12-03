package demo

import "testing"

func TestRunSeesCallbackWrite(t *testing.T) {
	got := run(func(rs []map[string]int) { rs[0]["k"] = 7 })
	if got != 7 {
		t.Fatal("run returned", got, "want 7")
	}
}
