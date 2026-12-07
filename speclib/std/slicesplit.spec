// Opt-in slice-length/capacity/offset bounds for strings.Split, SplitN, and
// Fields so callers indexing or ranging over returned slices verify cleanly
// without raw inhales in user code.
assume func strings.Split(s string, sep string) []string
  ensures ownsAll(result) && len(result) >= 0 && len(result) <= cap(result)
  ensures sep != "" ==> len(result) >= 1
  raw ensures res0.slice_off >= 0

assume func strings.SplitN(s string, sep string, n int) []string
  ensures ownsAll(result) && len(result) >= 0 && len(result) <= cap(result)
  ensures sep != "" && n > 0 ==> len(result) >= 1
  raw ensures res0.slice_off >= 0

assume func strings.Fields(s string) []string
  ensures ownsAll(result) && len(result) >= 0 && len(result) <= cap(result)
  raw ensures res0.slice_off >= 0
