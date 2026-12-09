// Opt-in byte/rune scanning helpers from stdlib strings (IndexByte,
// ContainsAny, ContainsRune) used by sanitizers and parsers. Every clause is
// restated in oracle/strings_scan and run on the real GnoVM.

assume pure func strings.IndexByte(s string, c byte) int
  ensures -1 <= result && result < len(s)
  ensures result >= 0 ==> s[result] == c

assume pure func strings.ContainsAny(s string, chars string) bool
  ensures chars == "" ==> !result

assume pure func strings.ContainsRune(s string, r rune) bool
  ensures s == "" ==> !result

assume pure func strings.ReplaceAll(s string, oldStr string, newStr string) string
  ensures len(result) >= 0
  ensures len(oldStr) >= 1 && len(newStr) >= 1 ==> len(result) <= len(s) * len(newStr)
