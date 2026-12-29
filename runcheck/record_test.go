//go:build runcheck

package runcheck

import (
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
