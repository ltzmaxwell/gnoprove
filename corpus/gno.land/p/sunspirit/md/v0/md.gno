// Verbatim from gno.land/p/sunspirit/md/v0 (md.gno) but for `// @`
// lines: the whole package. Every helper is a pure string builder, so its
// postcondition is the literal shape it wraps its argument in.
package md

import (
	"strings"

	"gno.land/p/nt/ufmt/v0"
)

// Builder helps to build a Markdown string from individual elements
type Builder struct {
	elements []string
}

// NewBuilder creates a new Builder instance
// @ ensures result != nil
func NewBuilder() *Builder {
	return &Builder{}
}

// Add adds a Markdown element to the builder
// @ requires reads(m.elements)
// @ ensures  reads(m.elements) && result == m && len(m.elements) == old(len(m.elements)) + len(md)
func (m *Builder) Add(md ...string) *Builder {
	m.elements = append(m.elements, md...)
	return m
}

// Render returns the final Markdown string joined with the specified separator
// @ requires reads(m.elements)
// @ ensures  reads(m.elements)
func (m *Builder) Render(separator string) string {
	return strings.Join(m.elements, separator)
}

// Bold returns bold text for markdown
// @ ensures result == "**" + text + "**"
func Bold(text string) string {
	return ufmt.Sprintf("**%s**", text)
}

// Italic returns italicized text for markdown
// @ ensures result == "*" + text + "*"
func Italic(text string) string {
	return ufmt.Sprintf("*%s*", text)
}

// Strikethrough returns strikethrough text for markdown
// @ ensures result == "~~" + text + "~~"
func Strikethrough(text string) string {
	return ufmt.Sprintf("~~%s~~", text)
}

// H1 returns a level 1 header for markdown
// @ ensures result == "# " + text + "\n"
func H1(text string) string {
	return ufmt.Sprintf("# %s\n", text)
}

// H2 returns a level 2 header for markdown
// @ ensures result == "## " + text + "\n"
func H2(text string) string {
	return ufmt.Sprintf("## %s\n", text)
}

// H3 returns a level 3 header for markdown
// @ ensures result == "### " + text + "\n"
func H3(text string) string {
	return ufmt.Sprintf("### %s\n", text)
}

// H4 returns a level 4 header for markdown
// @ ensures result == "#### " + text + "\n"
func H4(text string) string {
	return ufmt.Sprintf("#### %s\n", text)
}

// H5 returns a level 5 header for markdown
// @ ensures result == "##### " + text + "\n"
func H5(text string) string {
	return ufmt.Sprintf("##### %s\n", text)
}

// H6 returns a level 6 header for markdown
// @ ensures result == "###### " + text + "\n"
func H6(text string) string {
	return ufmt.Sprintf("###### %s\n", text)
}

// BulletList returns an bullet list for markdown
// @ ensures len(items) == 0 ==> result == ""
func BulletList(items []string) string {
	var sb strings.Builder
	for _, item := range items {
		sb.WriteString(ufmt.Sprintf("- %s\n", item))
	}
	return sb.String()
}

// OrderedList returns an ordered list for markdown
// @ ensures len(items) == 0 ==> result == ""
func OrderedList(items []string) string {
	var sb strings.Builder
	for i, item := range items {
		sb.WriteString(ufmt.Sprintf("%d. %s\n", i+1, item))
	}
	return sb.String()
}

// TodoList returns a list of todo items with checkboxes for markdown
// @ requires len(done) >= len(items)
// @ ensures  len(items) == 0 ==> result == ""
func TodoList(items []string, done []bool) string {
	var sb strings.Builder

	for i, item := range items {
		checkbox := " "
		if done[i] {
			checkbox = "x"
		}
		sb.WriteString(ufmt.Sprintf("- [%s] %s\n", checkbox, item))
	}
	return sb.String()
}

// Blockquote returns a blockquote for markdown
// @ ensures len(text) == 0 ==> result == "> \n"
func Blockquote(text string) string {
	lines := strings.Split(text, "\n")
	var sb strings.Builder
	for _, line := range lines {
		sb.WriteString(ufmt.Sprintf("> %s\n", line))
	}

	return sb.String()
}

// InlineCode returns inline code for markdown
// @ ensures result == "`" + code + "`"
func InlineCode(code string) string {
	return ufmt.Sprintf("`%s`", code)
}

// CodeBlock creates a markdown code block
// @ ensures result == "```\n" + content + "\n```"
func CodeBlock(content string) string {
	return ufmt.Sprintf("```\n%s\n```", content)
}

// LanguageCodeBlock creates a markdown code block with language-specific syntax highlighting
// @ ensures result == "```" + language + "\n" + content + "\n```"
func LanguageCodeBlock(language, content string) string {
	return ufmt.Sprintf("```%s\n%s\n```", language, content)
}

// LineBreak returns the specified number of line breaks for markdown
// @ ensures count == 0 ==> result == ""
// @ ensures count > 0 ==> result != ""
func LineBreak(count uint) string {
	if count > 0 {
		return strings.Repeat("\n", int(count)+1)
	}
	return ""
}

// HorizontalRule returns a horizontal rule for markdown
// @ ensures result == "---\n"
func HorizontalRule() string {
	return "---\n"
}

// Link returns a hyperlink for markdown
// @ ensures result == "[" + text + "](" + url + ")"
func Link(text, url string) string {
	return ufmt.Sprintf("[%s](%s)", text, url)
}

// Image returns an image for markdown
// @ ensures result == "![" + altText + "](" + url + ")"
func Image(altText, url string) string {
	return ufmt.Sprintf("![%s](%s)", altText, url)
}

// Footnote returns a footnote for markdown
// @ ensures result == "[" + reference + "]: " + text
func Footnote(reference, text string) string {
	return ufmt.Sprintf("[%s]: %s", reference, text)
}

// Paragraph wraps the given text in a Markdown paragraph
// @ ensures result == content + "\n"
func Paragraph(content string) string {
	return ufmt.Sprintf("%s\n", content)
}

// MdTable is an interface for table types that can be converted to Markdown format
type MdTable interface {
	String() string
}

// Table takes any MdTable implementation and returns its markdown representation
func Table(table MdTable) string {
	return table.String()
}

// EscapeMarkdown escapes special markdown characters in a string
// @ ensures result == "``" + text + "``"
func EscapeMarkdown(text string) string {
	return ufmt.Sprintf("``%s``", text)
}
