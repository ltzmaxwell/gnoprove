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
		"gno.land/r/demo/foo#\xff\x00",
	}
	seenSplit := false
	for _, p := range cases {
		// assume func chain.SplitPkgSubPath(p string) (string, string, bool)
		//   ensures result2 ==> p == result0 + "#" + result1
		//   ensures !result2 ==> result0 == p && result1 == ""
		//   ensures forall k int :: 0 <= k && k < len(result1) ==> 0 <= result1[k] && result1[k] <= 255
		if host, sub, ok := chain.SplitPkgSubPath(p); (ok && p != host+"#"+sub) || (!ok && (host != p || sub != "")) {
			t.Fatalf("SplitPkgSubPath(%q) = (%q, %q, %v)", p, host, sub, ok)
		} else if ok {
			seenSplit = true
			for k := 0; k < len(sub); k++ {
				if b := int(sub[k]); b < 0 || b > 255 {
					t.Fatalf("SplitPkgSubPath(%q): byte %d is %d", p, k, b)
				}
			}
		}
	}
	if !seenSplit {
		t.Fatal("expected at least one '#' subpath to split")
	}
}
