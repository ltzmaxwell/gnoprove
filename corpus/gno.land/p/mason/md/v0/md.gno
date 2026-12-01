// Verbatim from gno.land/p/mason/md/v0/md.gno but for `// @` lines: the
// whole package. MD is an append-only block list; each builder adds exactly
// one block. Render delegates to strings.Join, which is uninterpreted, so its
// text is not modelled -- only the block list it reads.
package md

import (
	"strings"
)

type MD struct {
	elements []string
}

// @ ensures result != nil && len(result.elements) == 0
func New() *MD {
	return &MD{elements: []string{}}
}

// @ requires owns(m.elements)
// @ ensures owns(m.elements) && len(m.elements) == old(len(m.elements)) + 1
func (m *MD) H1(text string) {
	m.elements = append(m.elements, "# "+text)
}

// @ requires owns(m.elements)
// @ ensures owns(m.elements) && len(m.elements) == old(len(m.elements)) + 1
func (m *MD) H3(text string) {
	m.elements = append(m.elements, "### "+text)
}

// @ requires owns(m.elements)
// @ ensures owns(m.elements) && len(m.elements) == old(len(m.elements)) + 1
func (m *MD) P(text string) {
	m.elements = append(m.elements, text)
}

// @ requires owns(m.elements)
// @ ensures owns(m.elements) && len(m.elements) == old(len(m.elements)) + 1
func (m *MD) Code(text string) {
	m.elements = append(m.elements, "  ```\n"+text+"\n```\n")
}

// @ requires owns(m.elements)
// @ ensures owns(m.elements) && len(m.elements) == old(len(m.elements)) + 1
func (m *MD) Im(path string, caption string) {
	m.elements = append(m.elements, "!["+caption+"]("+path+" \""+caption+"\")")
}

// @ requires owns(m.elements)
// @ ensures owns(m.elements) && len(m.elements) == old(len(m.elements)) + 1
func (m *MD) Bullet(point string) {
	m.elements = append(m.elements, "- "+point)
}

// Link's title is variadic; the first title is used only when it is non-empty.
// @ requires owns(title)
// @ ensures owns(title) && len(title) == 0 ==> result == "[" + text + "](" + url + ")"
// @ ensures len(title) > 0 && title[0] == "" ==> result == "[" + text + "](" + url + ")"
// @ ensures len(title) > 0 && title[0] != "" ==> result == "[" + text + "](" + url + " \"" + title[0] + "\")"
func Link(text, url string, title ...string) string {
	if len(title) > 0 && title[0] != "" {
		return "[" + text + "](" + url + " \"" + title[0] + "\")"
	}
	return "[" + text + "](" + url + ")"
}

// @ requires owns(m.elements)
// @ ensures owns(m.elements)
func (m *MD) Render() string {
	return strings.Join(m.elements, "\n\n")
}
