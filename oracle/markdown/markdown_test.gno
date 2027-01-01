package markdownoracle

import (
	"chain/markdown"
	"testing"
)

func TestMarkdownContracts(t *testing.T) {
	samples := []string{"", "hello", "a\r\nb\r", "*bold* [link](x)", "```code```"}
	for _, s := range samples {
		// assume pure func markdown.StripBidiAndZeroWidth(s string) string
		//   ensures len(result) <= len(s)
		if got := markdown.StripBidiAndZeroWidth(s); len(got) > len(s) {
			t.Fatalf("StripBidiAndZeroWidth(%q) grew: %q", s, got)
		}
		// assume pure func markdown.NormalizeBreaks(s string) string
		//   ensures len(result) <= len(s)
		if got := markdown.NormalizeBreaks(s); len(got) > len(s) {
			t.Fatalf("NormalizeBreaks(%q) grew: %q", s, got)
		}
		// assume pure func markdown.EscapeInline(s string) string
		//   ensures len(result) >= 0
		if got := markdown.EscapeInline(s); len(got) < 0 {
			t.Fatalf("EscapeInline(%q) negative", s)
		}
		// assume pure func markdown.EscapeTitle(s string) string
		//   ensures len(result) >= 0
		if got := markdown.EscapeTitle(s); len(got) < 0 {
			t.Fatalf("EscapeTitle(%q) negative", s)
		}
		// assume pure func markdown.PercentEncodeURL(s string) string
		//   ensures len(result) >= 0
		if got := markdown.PercentEncodeURL(s); len(got) < 0 {
			t.Fatalf("PercentEncodeURL(%q) negative", s)
		}
		// assume pure func markdown.EscapeBlockHazards(s string) string
		//   ensures len(result) >= 0
		if got := markdown.EscapeBlockHazards(s); len(got) < 0 {
			t.Fatalf("EscapeBlockHazards(%q) negative", s)
		}
		// assume pure func markdown.EscapeBlockHazardsRich(s string) string
		//   ensures len(result) >= 0
		if got := markdown.EscapeBlockHazardsRich(s); len(got) < 0 {
			t.Fatalf("EscapeBlockHazardsRich(%q) negative", s)
		}
		for _, mc := range []int{-1, 0, 1, 3, 5, 1023, 1024, 1025, 5000} {
			// assume pure func markdown.CodeFence(content string, minCount int) string
			//   ensures len(result) >= 1 && (1 <= minCount && minCount <= 1024 ==> len(result) >= minCount) && (minCount > 1024 ==> len(result) >= 1024)
			if got := markdown.CodeFence(s, mc); len(got) < 1 || (mc >= 1 && mc <= 1024 && len(got) < mc) || (mc > 1024 && len(got) < 1024) {
				t.Fatalf("CodeFence(%q, %d) = %q", s, mc, got)
			}
		}
	}
	var lo, hi uint64
	for c := byte('a'); c <= 'z'; c++ {
		hi |= 1 << (c - 64)
	}
	// assume pure func markdown.MatchCharsetN(s string, firstLo uint64, firstHi uint64, restLo uint64, restHi uint64, minLen int, maxLen int) bool
	//   ensures result ==> minLen <= len(s) && len(s) <= maxLen
	if ok := markdown.MatchCharsetN("alice", lo, hi, lo, hi, 1, 10); ok && !(1 <= len("alice") && len("alice") <= 10) {
		t.Fatal("MatchCharsetN bounds failed")
	}
}
