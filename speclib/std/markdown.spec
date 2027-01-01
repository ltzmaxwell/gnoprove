// Pure byte-level primitives from chain/markdown used by markdown sanitizers
// (p/nt/markdown/sanitize/v0). Every clause is restated in oracle/markdown and
// run on the real GnoVM.

assume pure func markdown.StripBidiAndZeroWidth(s string) string
  ensures len(result) <= len(s)

assume pure func markdown.NormalizeBreaks(s string) string
  ensures len(result) <= len(s)

assume pure func markdown.EscapeInline(s string) string
  ensures len(result) >= 0

assume pure func markdown.EscapeTitle(s string) string
  ensures len(result) >= 0

assume pure func markdown.PercentEncodeURL(s string) string
  ensures len(result) >= 0

assume pure func markdown.MatchCharsetN(s string, firstLo uint64, firstHi uint64, restLo uint64, restHi uint64, minLen int, maxLen int) bool
  ensures result ==> minLen <= len(s) && len(s) <= maxLen

assume pure func markdown.CodeFence(content string, minCount int) string
  ensures len(result) >= 1 && (1 <= minCount && minCount <= 1024 ==> len(result) >= minCount) && (minCount > 1024 ==> len(result) >= 1024)

assume pure func markdown.EscapeBlockHazards(s string) string
  ensures len(result) >= 0

assume pure func markdown.EscapeBlockHazardsRich(s string) string
  ensures len(result) >= 0
