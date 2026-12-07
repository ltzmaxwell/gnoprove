package sanitizeoracle

import (
	"testing"

	"gno.land/p/nt/markdown/sanitize/v0"
)

func TestSanitizeClausesHoldOnTheMachine(t *testing.T) {
	for _, s := range []string{"", "hello", "a `b` [c](d)\n> quote"} {
		// assume pure func sanitize.InlineCode(content string) string
		//   ensures len(result) >= 0
		if got := sanitize.InlineCode(s); len(got) < 0 || got != sanitize.InlineCode(s) {
			t.Errorf("InlineCode(%q) = %q", s, got)
		}
		// assume pure func sanitize.InlineText(s string) string
		//   ensures len(result) >= 0
		if got := sanitize.InlineText(s); len(got) < 0 || got != sanitize.InlineText(s) {
			t.Error("InlineText not pure")
		}
		// assume pure func sanitize.Block(s string) string
		//   ensures len(result) >= 0
		if got := sanitize.Block(s); len(got) < 0 || got != sanitize.Block(s) {
			t.Error("Block not pure")
		}
		// assume pure func sanitize.Blockquote(text string) string
		//   ensures len(result) >= 0
		if got := sanitize.Blockquote(s); len(got) < 0 || got != sanitize.Blockquote(s) {
			t.Error("Blockquote not pure")
		}
		// assume pure func sanitize.CodeBlock(content string) string
		//   ensures len(result) >= 0
		if got := sanitize.CodeBlock(s); len(got) < 0 || got != sanitize.CodeBlock(s) {
			t.Error("CodeBlock not pure")
		}
		// assume pure func sanitize.LanguageCodeBlock(language string, content string) string
		//   ensures len(result) >= 0
		if got := sanitize.LanguageCodeBlock("gno", s); len(got) < 0 || got != sanitize.LanguageCodeBlock("gno", s) {
			t.Error("LanguageCodeBlock not pure")
		}
		// assume pure func sanitize.URL(s string) string
		//   ensures len(result) >= 0
		if got := sanitize.URL(s); len(got) < 0 || got != sanitize.URL(s) {
			t.Error("URL not pure")
		}
		// assume pure func sanitize.ImageURL(s string) string
		//   ensures len(result) >= 0
		if got := sanitize.ImageURL(s); len(got) < 0 || got != sanitize.ImageURL(s) {
			t.Error("ImageURL not pure")
		}
		// assume pure func sanitize.UserName(s string) string
		//   ensures len(result) >= 0
		if got := sanitize.UserName(s); len(got) < 0 || got != sanitize.UserName(s) {
			t.Error("UserName not pure")
		}
		// assume pure func sanitize.FootnoteDefinition(name string, text string) string
		//   ensures len(result) >= 0
		if got := sanitize.FootnoteDefinition("fn", s); len(got) < 0 || got != sanitize.FootnoteDefinition("fn", s) {
			t.Error("FootnoteDefinition not pure")
		}
		// assume pure func sanitize.LinkReferenceDefinition(label string, url string, title string) string
		//   ensures len(result) >= 0
		if got := sanitize.LinkReferenceDefinition("lbl", "/r/demo", s); len(got) < 0 || got != sanitize.LinkReferenceDefinition("lbl", "/r/demo", s) {
			t.Error("LinkReferenceDefinition not pure")
		}
		// assume pure func sanitize.HTMLEscape(s string) string
		//   ensures len(result) >= 0
		if got := sanitize.HTMLEscape(s); len(got) < 0 || got != sanitize.HTMLEscape(s) {
			t.Error("HTMLEscape not pure")
		}
		// assume pure func sanitize.TableCell(s string) string
		//   ensures len(result) >= 0
		if got := sanitize.TableCell(s); len(got) < 0 || got != sanitize.TableCell(s) {
			t.Error("TableCell not pure")
		}
		// assume pure func sanitize.BechString(s string, prefix string) string
		//   ensures len(result) >= 0
		if got := sanitize.BechString(s, "g"); len(got) < 0 || got != sanitize.BechString(s, "g") {
			t.Error("BechString not pure")
		}
	}
}
