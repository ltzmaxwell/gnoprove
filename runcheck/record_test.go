//go:build runcheck

package runcheck

import (
	"strings"
	"testing"
)

func TestRecord(t *testing.T) {
	r, err := Record(Root(), "../fp/type_rule_address_handed_out", "gno.land/r/traho137", nil, func(p string) bool { return true })
	if err != nil {
		t.Log(err)
	}
	for _, a := range r.acts {
		t.Logf("%s.%s line %d kids %d done %v panic %v in %v res %+v", a.Pkg, a.Fn, a.Line, len(a.Kids), a.Done, a.Panicked, len(a.In.Objs), len(a.Res))
	}
}

// A function the VM stops in every run is named; one that got through once, or
// was stopped by a value, is not.
func TestStopped(t *testing.T) {
	const frozen = "cannot mutate p/x: package is immutable post-init"
	got := stopped([]*Act{
		{Fn: "always", Panicked: true, Why: frozen}, {Fn: "always", Panicked: true, Why: frozen},
		{Fn: "once", Panicked: true, Why: frozen}, {Fn: "once", Done: true},
		{Fn: "value", Panicked: true, Why: "division by zero"},
		{Fn: "init", Start: true, Panicked: true, Why: frozen},
	})
	if len(got) != 1 || !strings.HasPrefix(got[0], "always: ") {
		t.Errorf("stopped = %q", got)
	}
}
