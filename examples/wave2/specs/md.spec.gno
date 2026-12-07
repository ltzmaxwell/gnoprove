package md

// @ use "std/slicesplit"
// @ use "std/strings"
// @ use "std/strconv"
// @ use "sanitize/md"

// @ ensures len(result) == len(text) + 4
func Bold(text string) string

// @ ensures len(result) == len(text) + 2
func Italic(text string) string

// @ ensures len(result) == len(text) + 4
func Strikethrough(text string) string

// @ ensures len(result) == len(text) + 3
func H1(text string) string

// @ ensures len(result) == len(text) + 4
func H2(text string) string

// @ ensures len(result) == len(text) + 5
func H3(text string) string

// @ ensures len(result) == len(text) + 6
func H4(text string) string

// @ ensures len(result) == len(text) + 7
func H5(text string) string

// @ ensures len(result) == len(text) + 8
func H6(text string) string

// @ requires readsAll(items, 1/2)
// @ ensures  readsAll(items, 1/2) && len(result) >= 0
func BulletList(items []string) string

// @ ensures len(result) >= 0
func BulletItem(item string) string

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
func TodoItem(item string, done bool) string

// @ ensures len(result) >= 0
func Nested(content, prefix string) string

// @ ensures len(result) >= 0
func Blockquote(text string) string

// @ ensures len(result) >= 0
func InlineCode(code string) string

// @ ensures len(result) >= 0
func CodeBlock(content string) string

// @ ensures len(result) >= 0
func LanguageCodeBlock(language, content string) string

// @ ensures len(result) == 4
func HorizontalRule() string

// @ ensures len(result) >= 4
func Link(text, url string) string

// @ ensures len(result) >= 0
func UserLink(user string) string

// @ ensures len(result) >= 0
func InlineImageWithLink(altText, imageUrl, linkUrl string) string

// @ ensures len(result) >= 5
func Image(altText, url string) string

// @ ensures len(result) >= 0
func FootnoteDefinition(name, text string) string

// @ ensures len(result) >= 0
func LinkReferenceDefinition(label, url, title string) string

// @ ensures len(result) == len(content) + 2
func Paragraph(content string) string

// @ ensures len(result) >= 0
func CollapsibleSection(title, content string) string

// @ ensures len(result) >= 0
func EscapeURL(url string) string

// @ ensures len(result) >= 0
func EscapeText(text string) string

// @ requires readsAll(contentByColumn, 1/2)
// @ requires padded ==> readsAll(contentByColumn, 1/2)
// @ ensures  !padded ==> readsAll(contentByColumn, 1/2)
// @ ensures  len(result) >= 0
func Columns(contentByColumn []string, padded bool) string

// @ requires ownsAll(content) && !padded && len(content) < 1000000000 && colsPerRow < 1000000000
// @ ensures  len(result) >= 0
func ColumnsN(content []string, colsPerRow int, padded bool) string {
	// @ invariant 0 <= i && colsPerRow > 0 && !padded && len(content) < 1000000000 && colsPerRow < 1000000000
	for {}
}
