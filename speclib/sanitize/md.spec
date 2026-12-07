// Pure string sanitizers from gno.land/p/nt/markdown/sanitize/v0.
assume pure func sanitize.InlineCode(content string) string
  ensures len(result) >= 0

assume pure func sanitize.InlineText(s string) string
  ensures len(result) >= 0

assume pure func sanitize.Block(s string) string
  ensures len(result) >= 0

assume pure func sanitize.Blockquote(text string) string
  ensures len(result) >= 0

assume pure func sanitize.CodeBlock(content string) string
  ensures len(result) >= 0

assume pure func sanitize.LanguageCodeBlock(language string, content string) string
  ensures len(result) >= 0

assume pure func sanitize.URL(s string) string
  ensures len(result) >= 0

assume pure func sanitize.ImageURL(s string) string
  ensures len(result) >= 0

assume pure func sanitize.UserName(s string) string
  ensures len(result) >= 0

assume pure func sanitize.FootnoteDefinition(name string, text string) string
  ensures len(result) >= 0

assume pure func sanitize.LinkReferenceDefinition(label string, url string, title string) string
  ensures len(result) >= 0

assume pure func sanitize.HTMLEscape(s string) string
  ensures len(result) >= 0

assume pure func sanitize.TableCell(s string) string
  ensures len(result) >= 0

assume pure func sanitize.BechString(s string, prefix string) string
  ensures len(result) >= 0
