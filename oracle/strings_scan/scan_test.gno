package stringsscanoracle

import (
	"strings"
	"testing"
)

func TestStringsScanContracts(t *testing.T) {
	for _, s := range []string{"", "g1abc", "mailto:a?b"} {
		// assume pure func strings.IndexByte(s string, c byte) int
		//   ensures -1 <= result && result < len(s)
		//   ensures result >= 0 ==> s[result] == c
		if idx := strings.IndexByte(s, '1'); idx < -1 || idx >= len(s) || (idx >= 0 && s[idx] != '1') {
			t.Fatalf("IndexByte(%q, '1') = %d", s, idx)
		}
		// assume pure func strings.ContainsAny(s string, chars string) bool
		//   ensures chars == "" ==> !result
		if strings.ContainsAny(s, "") {
			t.Fatalf("ContainsAny(%q, \"\") = true", s)
		}
		// assume pure func strings.ContainsRune(s string, r rune) bool
		//   ensures s == "" ==> !result
		if strings.ContainsRune("", 'a') {
			t.Fatal("ContainsRune(\"\", 'a') = true")
		}
		// assume pure func strings.ReplaceAll(s string, oldStr string, newStr string) string
		//   ensures len(result) >= 0
		//   ensures len(oldStr) >= 1 && len(newStr) >= 1 ==> len(result) <= len(s) * len(newStr)
		if got := strings.ReplaceAll(s, "a", "xyz"); len(got) > len(s)*len("xyz") {
			t.Fatalf("ReplaceAll(%q) too long: %q", s, got)
		}
	}
}
