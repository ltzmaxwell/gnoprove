package fqnameoracle

import (
	"testing"

	"gno.land/p/nt/fqname/v0"
)

func TestFqnameContracts(t *testing.T) {
	// assume pure func fqname.Construct(pkgpath string, name string) string
	//   ensures name == "" ==> result == pkgpath
	//   ensures name != "" ==> result == pkgpath + "." + name
	if got := fqname.Construct("gno.land/r/foo", ""); got != "gno.land/r/foo" {
		t.Fatalf("Construct empty name = %q", got)
	}
	if got := fqname.Construct("gno.land/r/foo", "BAR"); got != "gno.land/r/foo.BAR" {
		t.Fatalf("Construct = %q", got)
	}

	// assume func fqname.Parse(s string) (string, string)
	//   ensures len(result0) >= 0 && len(result1) >= 0
	if p, n := fqname.Parse("gno.land/r/foo.BAR"); len(p) < 0 || len(n) < 0 {
		t.Fatalf("Parse = %q, %q", p, n)
	}

	// assume pure func fqname.RenderLink(pkgPath string, slug string) string
	//   ensures len(result) >= 0
	if got := fqname.RenderLink("gno.land/r/foo", "BAR"); len(got) < 0 {
		t.Fatalf("RenderLink = %q", got)
	}
}
