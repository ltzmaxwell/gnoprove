package htmloracle

import (
	"html"
	"testing"
)

func TestHTMLContracts(t *testing.T) {
	samples := []string{"", "hello", `<a href="x&y">'z'</a>`, "&amp;&lt;&gt;&#34;&#39;"}

	for _, s := range samples {
		// assume pure func html.EscapeString(s string) string
		//   ensures len(result) >= len(s)
		//   ensures s == "" ==> result == ""
		if out := html.EscapeString(s); len(out) < len(s) || (s == "" && out != "") {
			t.Fatalf("EscapeString(%q) = %q", s, out)
		}
		// assume pure func html.UnescapeString(s string) string
		//   ensures len(result) <= len(s)
		//   ensures s == "" ==> result == ""
		if out := html.UnescapeString(s); len(out) > len(s) || (s == "" && out != "") {
			t.Fatalf("UnescapeString(%q) = %q", s, out)
		}
	}
}
