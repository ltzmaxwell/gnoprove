package chainsubpathoracle

import (
	"chain"
	"testing"
)

func TestChainSubPathContracts(t *testing.T) {
	cases := []string{
		"",
		"gno.land/r/demo/foo",
		"gno.land/r/demo/foo#sub",
		"gno.land/r/demo/foo#a/b",
		"a#b",
		"#onlysub",
		"trailing#",
		"gno.land/r/demo/foo:colon",
	}
	seenSplit := false
	for _, p := range cases {
		// assume func chain.SplitPkgSubPath(p string) (string, string, bool)
		//   ensures result2 ==> p == result0 + "#" + result1
		//   ensures !result2 ==> result0 == p && result1 == ""
		if host, sub, ok := chain.SplitPkgSubPath(p); (ok && p != host+"#"+sub) || (!ok && (host != p || sub != "")) {
			t.Fatalf("SplitPkgSubPath(%q) = (%q, %q, %v)", p, host, sub, ok)
		} else if ok {
			seenSplit = true
		}
	}
	if !seenSplit {
		t.Fatal("expected at least one '#' subpath to split")
	}
}
