package mdoracle

import (
	"testing"

	"gno.land/p/moul/md/v0"
)

func TestClausesHoldOnTheMachine(t *testing.T) {
	// assume pure func md.HorizontalRule() string
	//   ensures len(result) > 0
	if hr := md.HorizontalRule(); len(hr) == 0 {
		t.Errorf("HorizontalRule() was empty")
	}
	for _, s := range []string{"", "hello", "a *b* [c](d)"} {
		// assume pure func md.Bold(text string) string
		if md.Bold(s) != md.Bold(s) {
			t.Error("Bold not pure")
		}
		// assume pure func md.Italic(text string) string
		if md.Italic(s) != md.Italic(s) {
			t.Error("Italic not pure")
		}
		// assume pure func md.Strikethrough(text string) string
		if md.Strikethrough(s) != md.Strikethrough(s) {
			t.Error("Strikethrough not pure")
		}
		// assume pure func md.H1(text string) string
		if md.H1(s) != md.H1(s) {
			t.Error("H1 not pure")
		}
		// assume pure func md.H2(text string) string
		if md.H2(s) != md.H2(s) {
			t.Error("H2 not pure")
		}
		// assume pure func md.H3(text string) string
		if md.H3(s) != md.H3(s) {
			t.Error("H3 not pure")
		}
		// assume pure func md.H4(text string) string
		if md.H4(s) != md.H4(s) {
			t.Error("H4 not pure")
		}
		// assume pure func md.H5(text string) string
		if md.H5(s) != md.H5(s) {
			t.Error("H5 not pure")
		}
		// assume pure func md.H6(text string) string
		if md.H6(s) != md.H6(s) {
			t.Error("H6 not pure")
		}
		// assume pure func md.BulletItem(item string) string
		if md.BulletItem(s) != md.BulletItem(s) {
			t.Error("BulletItem not pure")
		}
		// assume pure func md.Blockquote(text string) string
		if md.Blockquote(s) != md.Blockquote(s) {
			t.Error("Blockquote not pure")
		}
		// assume pure func md.InlineCode(code string) string
		if md.InlineCode(s) != md.InlineCode(s) {
			t.Error("InlineCode not pure")
		}
		// assume pure func md.CodeBlock(content string) string
		if md.CodeBlock(s) != md.CodeBlock(s) {
			t.Error("CodeBlock not pure")
		}
		// assume pure func md.LanguageCodeBlock(language string, content string) string
		if md.LanguageCodeBlock("gno", s) != md.LanguageCodeBlock("gno", s) {
			t.Error("LanguageCodeBlock not pure")
		}
		// assume pure func md.Link(text string, url string) string
		if md.Link(s, "/r/demo") != md.Link(s, "/r/demo") {
			t.Error("Link not pure")
		}
		// assume pure func md.UserLink(user string) string
		if md.UserLink(s) != md.UserLink(s) {
			t.Error("UserLink not pure")
		}
		// assume pure func md.Image(altText string, url string) string
		if md.Image(s, "/img.png") != md.Image(s, "/img.png") {
			t.Error("Image not pure")
		}
		// assume pure func md.Paragraph(content string) string
		if md.Paragraph(s) != md.Paragraph(s) {
			t.Error("Paragraph not pure")
		}
		// assume pure func md.CollapsibleSection(title string, content string) string
		if md.CollapsibleSection("t", s) != md.CollapsibleSection("t", s) {
			t.Error("CollapsibleSection not pure")
		}
		// assume pure func md.EscapeURL(url string) string
		if md.EscapeURL(s) != md.EscapeURL(s) {
			t.Error("EscapeURL not pure")
		}
		// assume pure func md.EscapeText(text string) string
		if md.EscapeText(s) != md.EscapeText(s) {
			t.Error("EscapeText not pure")
		}
	}
}
