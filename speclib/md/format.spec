// Pure markdown formatting helpers from gno.land/p/moul/md/v0.
// Every function takes immutable strings and returns a formatted string
// without mutating caller state or re-entering. Verified on GnoVM by oracle/md.

assume pure func md.Bold(text string) string
assume pure func md.Italic(text string) string
assume pure func md.Strikethrough(text string) string
assume pure func md.H1(text string) string
assume pure func md.H2(text string) string
assume pure func md.H3(text string) string
assume pure func md.H4(text string) string
assume pure func md.H5(text string) string
assume pure func md.H6(text string) string
assume pure func md.BulletItem(item string) string
assume pure func md.Blockquote(text string) string
assume pure func md.InlineCode(code string) string
assume pure func md.CodeBlock(content string) string
assume pure func md.LanguageCodeBlock(language string, content string) string
assume pure func md.HorizontalRule() string
  ensures len(result) > 0
assume pure func md.Link(text string, url string) string
assume pure func md.UserLink(user string) string
assume pure func md.Image(altText string, url string) string
assume pure func md.Paragraph(content string) string
assume pure func md.CollapsibleSection(title string, content string) string
assume pure func md.EscapeURL(url string) string
assume pure func md.EscapeText(text string) string
