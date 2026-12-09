// Precise strings.Split contract for non-empty separators:
// In Go/Gno stdlib, strings.Split(s, sep) always returns a valid slice
// (0 <= len <= cap) with at least one element when sep != "".

assume func strings.Split(s string, sep string) []string
  ensures ownsAll(result) && 0 <= len(result) && len(result) <= cap(result)
  ensures len(sep) > 0 ==> len(result) >= 1
