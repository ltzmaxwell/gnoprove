package md

// @ use "std/strings"

// @ ensures result != nil && ownsAll(result.elements) && len(result.elements) == 0
func New() *MD

// @ requires m != nil && ownsAll(m.elements)
// @ ensures  ownsAll(m.elements) && len(m.elements) == old(len(m.elements)) + 1
func (m *MD) H1(text string)

// @ requires m != nil && ownsAll(m.elements)
// @ ensures  ownsAll(m.elements) && len(m.elements) == old(len(m.elements)) + 1
func (m *MD) H3(text string)

// @ requires m != nil && ownsAll(m.elements)
// @ ensures  ownsAll(m.elements) && len(m.elements) == old(len(m.elements)) + 1
func (m *MD) P(text string)

// @ requires m != nil && ownsAll(m.elements)
// @ ensures  ownsAll(m.elements) && len(m.elements) == old(len(m.elements)) + 1
func (m *MD) Code(text string)

// @ requires m != nil && ownsAll(m.elements)
// @ ensures  ownsAll(m.elements) && len(m.elements) == old(len(m.elements)) + 1
func (m *MD) Im(path string, caption string)

// @ requires m != nil && ownsAll(m.elements)
// @ ensures  ownsAll(m.elements) && len(m.elements) == old(len(m.elements)) + 1
func (m *MD) Bullet(point string)

// @ requires readsAll(title, 1/2)
// @ ensures  readsAll(title, 1/2) && len(result) >= len(text) + len(url) + 4
func Link(text, url string, title ...string) string

// @ requires m != nil && readsAll(m.elements, 1/2)
// @ ensures  readsAll(m.elements, 1/2) && len(result) >= 0
func (m *MD) Render() string
