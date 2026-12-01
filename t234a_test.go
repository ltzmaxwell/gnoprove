package main

import (
	"strings"
	"testing"
)

// TestIsCurrentInCrossingContractRefused: a crossing function's contract runs
// before the callee mints its frame, and the frame it would mint is not the
// caller's, so IsCurrent there is refused rather than translated.
func TestIsCurrentInCrossingContractRefused(t *testing.T) {
	const dir = "testdata/realms/t234a-iscurrent"
	const file = dir + "/a.gno"
	if _, err := loadRealms(dir); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{file}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	if strings.Contains(vpr, "frameOf(res0) == frameOf(cur)") {
		t.Errorf("the crossing contract still equates the callee's frame with the caller's:\n%s", vpr)
	}
	for _, line := range strings.Split(vpr, "\n") {
		if strings.Contains(line, "ensures") && strings.Contains(line, "frameOf") {
			t.Errorf("Get still carries a frameOf promise: %s", line)
		}
	}
	refused := false
	for _, e := range tr.refusals() {
		if strings.Contains(e, "IsCurrent") {
			refused = true
		}
	}
	if !refused {
		t.Errorf("Get is not refused naming IsCurrent: %v", tr.refusals())
	}
	if faults := selfCheck(vpr); len(faults) > 0 {
		t.Errorf("the emitted Viper is not self-consistent: %v", faults)
	}
}
