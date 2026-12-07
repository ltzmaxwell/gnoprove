package md

// @ use "std/slicesplit"
// @ use "std/strings"

// @ ensures result != nil
func NewBuilder() *Builder

// @ requires m != nil && ownsAll(m.elements) && readsAll(md, 1/2)
// @ ensures  ownsAll(m.elements) && readsAll(md, 1/2) && result == m
// @ ensures  len(m.elements) == old(len(m.elements)) + len(md)
func (m *Builder) Add(md ...string) *Builder

// @ requires m != nil && readsAll(m.elements, 1/2)
// @ ensures  readsAll(m.elements, 1/2) && len(result) >= 0
func (m *Builder) Render(separator string) string

// @ ensures len(result) >= 0
func Bold(text string) string

// @ ensures len(result) >= 0
func Italic(text string) string

// @ ensures len(result) >= 0
func Strikethrough(text string) string

// @ ensures len(result) >= 0
func H1(text string) string

// @ ensures len(result) >= 0
func H2(text string) string

// @ ensures len(result) >= 0
func H3(text string) string

// @ ensures len(result) >= 0
func H4(text string) string

// @ ensures len(result) >= 0
func H5(text string) string

// @ ensures len(result) >= 0
func H6(text string) string

// @ requires readsAll(items, 1/2)
// @ ensures  readsAll(items, 1/2) && len(result) >= 0
func BulletList(items []string) string

// @ requires readsAll(items, 1/2)
// @ ensures  readsAll(items, 1/2) && len(result) >= 0
func OrderedList(items []string) string

// @ requires readsAll(items, 1/2) && readsAll(done, 1/2) && len(done) >= len(items)
// @ ensures  readsAll(items, 1/2) && readsAll(done, 1/2) && len(result) >= 0
func TodoList(items []string, done []bool) string {
	// @ invariant readsAll(items, 1/2) && len(items) == old(len(items)) && len(items) <= cap(items)
	// @ invariant readsAll(done, 1/2) && len(done) <= cap(done) && len(done) >= len(items)
	for {}
}

// @ ensures len(result) >= 0
func Blockquote(text string) string

// @ ensures len(result) >= 0
func InlineCode(code string) string

// @ ensures len(result) >= 0
func CodeBlock(content string) string

// @ ensures len(result) >= 0
func LanguageCodeBlock(language, content string) string

// @ ensures len(result) >= 0
func LineBreak(count uint) string

// @ ensures result == "---\n"
func HorizontalRule() string

// @ ensures len(result) >= 0
func Link(text, url string) string

// @ ensures len(result) >= 0
func Image(altText, url string) string

// @ ensures len(result) >= 0
func Footnote(reference, text string) string

// @ ensures len(result) >= 0
func Paragraph(content string) string

// @ requires table != nil
// @ ensures  len(result) >= 0
func Table(table MdTable) string

// @ ensures len(result) >= 0
func EscapeMarkdown(text string) string
