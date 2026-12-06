// Bounded-capacity slice split contracts for strings.Split/SplitN/Fields:
// adds len(result) <= cap(result) so callers indexing parts[0] verify cleanly
// without raw inhales.
assume func strings.Split(s string, sep string) []string
  ensures ownsAll(result) && len(result) >= 0 && len(result) <= cap(result)

assume func strings.SplitN(s string, sep string, n int) []string
  ensures ownsAll(result) && len(result) >= 0 && len(result) <= cap(result)

assume func strings.Fields(s string) []string
  ensures ownsAll(result) && len(result) >= 0 && len(result) <= cap(result)
