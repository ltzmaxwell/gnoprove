package assert_reads_other_block

import "testing"

func TestVM(t *testing.T) {
	if r := F(7); r != 7 {
		t.Fatalf("F(7) = %v, so the p the assert names is %v, not 7", r, r)
	}
}
