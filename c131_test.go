package main

import (
	"strings"
	"testing"
)

// TestRuntimeRealmRef pins T131: a value from unsafe.CurrentRealm() is the
// realm Ref in frame mode, so no classification method builds runtime_Realm_v.
func TestRuntimeRealmRef(t *testing.T) {
	vpr, tr := realmRun(t, "c131-runtime-realm", "v.gno")
	if len(tr.errs) > 0 {
		t.Fatalf("refused: %v", tr.errs)
	}
	if strings.Contains(vpr, "runtime_Realm_v") {
		t.Errorf("the runtime realm value is still the value struct:\n%s", vpr)
	}
	if !strings.Contains(vpr, "var rc: Ref") {
		t.Errorf("rc is not the realm Ref:\n%s", vpr)
	}
	if !strings.Contains(vpr, "runtime_Realm_IsEphemeral(rc)") {
		t.Errorf("the method does not get the Ref:\n%s", vpr)
	}
}
