package strings

import (
	"strings"
	"testing"
)

var samples = []string{
	"", "x", "a", ":", " ", "\t", "é", "日本", " ", "ab", "abc", "aab",
	"xax", "a:b:c", "  hi  ", "\t\n x \r\v\f", " é ", " 日 ", "aaaa",
	"héllo", "x y", " a ", "a ",
}

// splits reports whether s == a + mid + b for some strings a and b, by
// trying every a that is a prefix of s and every b that is a suffix.
func splits(s, mid string) bool {
	for i := 0; i <= len(s); i++ {
		for j := i; j <= len(s); j++ {
			if s == s[:i]+(mid+s[j:]) {
				return true
			}
		}
	}
	return false
}

func prefixed(s, prefix string) bool {
	for j := 0; j <= len(s); j++ {
		if s == prefix+s[j:] {
			return true
		}
	}
	return false
}

func suffixed(s, suffix string) bool {
	for i := 0; i <= len(s); i++ {
		if s == s[:i]+suffix {
			return true
		}
	}
	return false
}

func asciiSpace(c byte) bool { return c == 32 || (c >= 9 && c <= 13) }

func indexHolds(s, sub string, r int) bool {
	if r < -1 || (r >= 0 && r+len(sub) > len(s)) {
		return false
	}
	for k := 0; r >= 0 && k < len(sub); k++ {
		if !(r+k < len(s) && s[r+k] == sub[k]) {
			return false
		}
	}
	return (r == -1) == !strings.Contains(s, sub)
}

func repeatHolds(s string, count int, r string) bool {
	if count >= 0 && len(r) != len(s)*count {
		return false
	}
	for k := 0; count > 0 && k < len(s); k++ {
		if !(k < len(r) && r[k] == s[k]) {
			return false
		}
	}
	for k := 0; count >= 0 && k+len(s) < len(r); k++ {
		if r[k+len(s)] != r[k] {
			return false
		}
	}
	return true
}

func trimHolds(s, r string) bool {
	if !splits(s, r) {
		return false
	}
	if len(r) > 0 && (asciiSpace(r[0]) || asciiSpace(r[len(r)-1])) {
		return false
	}
	whole := len(s) > 0 && s[0] < 128 && !asciiSpace(s[0]) &&
		s[len(s)-1] < 128 && !asciiSpace(s[len(s)-1])
	return !whole || r == s
}

// TestClausesHoldOnTheMachine restates `speclib/std/strings.spec`.
func TestClausesHoldOnTheMachine(t *testing.T) {
	for _, s := range samples {
		for _, sub := range samples {
			// assume pure func strings.Contains(s string, substr string) bool
			//   ensures exists a string :: exists b string :: result ==> s == a + (substr + b)
			//   ensures forall a string :: forall b string :: s == a + (substr + b) ==> result
			if got := strings.Contains(s, sub); got != splits(s, sub) {
				t.Errorf("Contains(%q, %q) = %t", s, sub, got)
			}
			// assume pure func strings.HasPrefix(s string, prefix string) bool
			//   ensures exists b string :: result ==> s == prefix + b
			//   ensures forall b string :: s == prefix + b ==> result
			if got := strings.HasPrefix(s, sub); got != prefixed(s, sub) {
				t.Errorf("HasPrefix(%q, %q) = %t", s, sub, got)
			}
			// assume pure func strings.HasSuffix(s string, suffix string) bool
			//   ensures exists a string :: result ==> s == a + suffix
			//   ensures forall a string :: s == a + suffix ==> result
			if got := strings.HasSuffix(s, sub); got != suffixed(s, sub) {
				t.Errorf("HasSuffix(%q, %q) = %t", s, sub, got)
			}
			// assume pure func strings.Index(s string, substr string) int
			//   ensures -1 <= result
			//   ensures result >= 0 ==> result + len(substr) <= len(s)
			//   ensures forall k int :: result >= 0 && 0 <= k && k < len(substr) ==> result + k < len(s) && s[result + k] == substr[k]
			//   ensures (result == -1) == !strings.Contains(s, substr)
			if got := strings.Index(s, sub); !indexHolds(s, sub, got) {
				t.Errorf("Index(%q, %q) = %d", s, sub, got)
			}
		}
		for count := 0; count <= 3; count++ {
			// assume pure func strings.Repeat(s string, count int) string
			//   ensures count >= 0 ==> len(result) == len(s) * count
			//   ensures forall k int :: count > 0 && 0 <= k && k < len(s) ==> k < len(result) && result[k] == s[k]
			//   ensures forall k int :: count >= 0 && 0 <= k && k + len(s) < len(result) ==> result[k + len(s)] == result[k]
			if got := strings.Repeat(s, count); !repeatHolds(s, count, got) {
				t.Errorf("Repeat(%q, %d) = %q", s, count, got)
			}
		}
		// assume pure func strings.TrimSpace(s string) string
		//   ensures exists a string :: exists b string :: s == a + (result + b)
		//   ensures len(result) > 0 ==> result[0] != 32 && (result[0] < 9 || result[0] > 13)
		//   ensures len(result) > 0 ==> result[len(result) - 1] != 32 && (result[len(result) - 1] < 9 || result[len(result) - 1] > 13)
		//   ensures len(s) > 0 && s[0] < 128 && s[0] != 32 && (s[0] < 9 || s[0] > 13) && s[len(s) - 1] < 128 && s[len(s) - 1] != 32 && (s[len(s) - 1] < 9 || s[len(s) - 1] > 13) ==> result == s
		if got := strings.TrimSpace(s); !trimHolds(s, got) {
			t.Errorf("TrimSpace(%q) = %q", s, got)
		}
		for _, sub := range samples {
			// assume pure func strings.TrimPrefix(s string, prefix string) string
			//   ensures strings.HasPrefix(s, prefix) ==> s == prefix + result
			//   ensures !strings.HasPrefix(s, prefix) ==> result == s
			if got := strings.TrimPrefix(s, sub); (strings.HasPrefix(s, sub) && s != sub+got) || (!strings.HasPrefix(s, sub) && got != s) {
				t.Errorf("TrimPrefix(%q, %q) = %q", s, sub, got)
			}
			// assume pure func strings.TrimSuffix(s string, suffix string) string
			//   ensures strings.HasSuffix(s, suffix) ==> s == result + suffix
			//   ensures !strings.HasSuffix(s, suffix) ==> result == s
			if got := strings.TrimSuffix(s, sub); (strings.HasSuffix(s, sub) && s != got+sub) || (!strings.HasSuffix(s, sub) && got != s) {
				t.Errorf("TrimSuffix(%q, %q) = %q", s, sub, got)
			}
			// assume pure func strings.EqualFold(s string, t string) bool
			//   ensures s == t ==> result
			if got := strings.EqualFold(s, sub); s == sub && !got {
				t.Errorf("EqualFold(%q, %q) = %t", s, sub, got)
			}
		}
		// assume pure func strings.ToLower(s string) string
		//   ensures len(s) == 0 ==> len(result) == 0
		if got := strings.ToLower(s); len(s) == 0 && len(got) != 0 {
			t.Errorf("ToLower(%q) = %q", s, got)
		}
		// assume pure func strings.ToUpper(s string) string
		//   ensures len(s) == 0 ==> len(result) == 0
		if got := strings.ToUpper(s); len(s) == 0 && len(got) != 0 {
			t.Errorf("ToUpper(%q) = %q", s, got)
		}
		var b strings.Builder
		// assume func (b *strings.Builder) WriteString(s string) (int, error)
		//   ensures result0 == len(s) && result1 == nil
		if n, err := b.WriteString(s); n != len(s) || err != nil {
			t.Errorf("WriteString(%q) = (%d, %v)", s, n, err)
		}
		// assume func (b *strings.Builder) WriteRune(r rune) (int, error)
		//   ensures result0 >= 1 && result1 == nil
		if n, err := b.WriteRune('x'); n < 1 || err != nil {
			t.Errorf("WriteRune = (%d, %v)", n, err)
		}
		// assume pure func (b *strings.Builder) Len() int
		//   ensures result >= 0
		if l := b.Len(); l < 0 {
			t.Errorf("Len() = %d", l)
		}
	}
}

func TestExtendedStringsContracts(t *testing.T) {
	cases := []string{"", "a", "ab", "aba", "  hello world  ", "a/b/c"}
	for _, s := range cases {
		for _, sub := range cases {
			// assume pure func strings.Count(s string, substr string) int
			//   ensures result >= 0
			//   ensures s == "" && substr == "" ==> result == 1
			if c := strings.Count(s, sub); c < 0 || (s == "" && sub == "" && c != 1) {
				t.Fatalf("Count(%q,%q) = %d", s, sub, c)
			}
			// assume pure func strings.LastIndex(s string, substr string) int
			//   ensures -1 <= result
			//   ensures result >= 0 ==> result + len(substr) <= len(s)
			if li := strings.LastIndex(s, sub); li < -1 || (li >= 0 && li+len(sub) > len(s)) {
				t.Fatalf("LastIndex(%q,%q) = %d", s, sub, li)
			}
			// assume pure func strings.Compare(a string, b string) int
			//   ensures (result == 0) == (a == b)
			//   ensures result == -1 || result == 0 || result == 1
			if cmp := strings.Compare(s, sub); (cmp == 0) != (s == sub) || (cmp != -1 && cmp != 0 && cmp != 1) {
				t.Fatalf("Compare(%q,%q) = %d", s, sub, cmp)
			}
			// assume pure func strings.Replace(s string, old string, newStr string, n int) string
			//   ensures n == 0 ==> result == s
			if strings.Replace(s, sub, "X", 0) != s {
				t.Fatalf("Replace n=0 changed %q", s)
			}
			// assume pure func strings.ReplaceAll(s string, old string, newStr string) string
			//   ensures old == newStr ==> result == s
			if strings.ReplaceAll(s, sub, sub) != s {
				t.Fatalf("ReplaceAll same changed %q", s)
			}
			// assume pure func strings.Trim(s string, cutset string) string
			//   ensures len(result) <= len(s)
			if len(strings.Trim(s, sub)) > len(s) {
				t.Fatalf("Trim grew %q", s)
			}
			// assume pure func strings.TrimLeft(s string, cutset string) string
			//   ensures len(result) <= len(s)
			if len(strings.TrimLeft(s, sub)) > len(s) {
				t.Fatalf("TrimLeft grew %q", s)
			}
			// assume pure func strings.TrimRight(s string, cutset string) string
			//   ensures len(result) <= len(s)
			if len(strings.TrimRight(s, sub)) > len(s) {
				t.Fatalf("TrimRight grew %q", s)
			}
			// assume func strings.Cut(s string, sep string) (string, string, bool)
			//   ensures result2 ==> s == result0 + sep + result1
			//   ensures !result2 ==> result0 == s && result1 == ""
			if before, after, found := strings.Cut(s, sub); (found && s != before+sub+after) || (!found && (before != s || after != "")) {
				t.Fatalf("Cut(%q,%q) mismatch", s, sub)
			}
			// assume func strings.CutPrefix(s string, prefix string) (string, bool)
			//   ensures result1 ==> s == prefix + result0
			//   ensures !result1 ==> result0 == s
			if af, ok := strings.CutPrefix(s, sub); (ok && s != sub+af) || (!ok && af != s) {
				t.Fatalf("CutPrefix(%q,%q) mismatch", s, sub)
			}
			// assume func strings.CutSuffix(s string, suffix string) (string, bool)
			//   ensures result1 ==> s == result0 + suffix
			//   ensures !result1 ==> result0 == s
			if bf, ok := strings.CutSuffix(s, sub); (ok && s != bf+sub) || (!ok && bf != s) {
				t.Fatalf("CutSuffix(%q,%q) mismatch", s, sub)
			}
		}
		var parts []string
		// assume func strings.Split(s string, sep string) []string
		//   ensures ownsAll(result) && len(result) >= 0
		if parts = strings.Split(s, "/"); len(parts) < 0 {
			t.Fatal("Split negative len")
		}
		// assume func strings.SplitN(s string, sep string, n int) []string
		//   ensures ownsAll(result) && len(result) >= 0
		if len(strings.SplitN(s, "/", 2)) < 0 {
			t.Fatal("SplitN negative len")
		}
		// assume func strings.Fields(s string) []string
		//   ensures ownsAll(result) && len(result) >= 0
		if len(strings.Fields(s)) < 0 {
			t.Fatal("Fields negative len")
		}
		// assume func strings.Split(s string, sep string) []string
		//   ensures ownsAll(result) && len(result) >= 0 && len(result) <= cap(result)
		//   ensures sep != "" ==> len(result) >= 1
		//   raw ensures res0.slice_off >= 0
		if sp := strings.Split(s, "/"); len(sp) < 1 || len(sp) > cap(sp) {
			t.Fatal("Split bounds")
		}
		// assume func strings.SplitN(s string, sep string, n int) []string
		//   ensures ownsAll(result) && len(result) >= 0 && len(result) <= cap(result)
		//   ensures sep != "" && n > 0 ==> len(result) >= 1
		//   raw ensures res0.slice_off >= 0
		if sp := strings.SplitN(s, "/", 2); len(sp) < 1 || len(sp) > cap(sp) {
			t.Fatal("SplitN bounds")
		}
		// assume func strings.Fields(s string) []string
		//   ensures ownsAll(result) && len(result) >= 0 && len(result) <= cap(result)
		//   raw ensures res0.slice_off >= 0
		if sp := strings.Fields(s); len(sp) < 0 || len(sp) > cap(sp) {
			t.Fatal("Fields bounds")
		}
		// assume func strings.Join(elems []string, sep string) string
		//   ensures len(result) >= 0
		if len(strings.Join(parts, ",")) < 0 {
			t.Fatal("Join negative len")
		}
	}
	var b strings.Builder
	// assume func (b *strings.Builder) Grow(n int)
	//   ensures true
	if func() bool { b.Grow(8); return false }() {
		t.Fatal("Builder.Grow")
	}
	// assume func (b *strings.Builder) WriteByte(c byte) error
	//   ensures result == nil
	if err := b.WriteByte('x'); err != nil {
		t.Fatal("Builder.WriteByte err")
	}
	// assume pure func (b *strings.Builder) String() string
	//   ensures len(result) >= 0
	if len(b.String()) < 0 {
		t.Fatal("Builder.String negative len")
	}
	// assume func (b *strings.Builder) Reset()
	//   ensures true
	if func() bool { b.Reset(); return false }() {
		t.Fatal("Builder.Reset")
	}
}
