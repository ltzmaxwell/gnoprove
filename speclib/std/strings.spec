// The strings functions realm code calls most, over a string as its bytes.
// Every clause is restated in oracle/strings and run on the VM. A clause
// names another function as the code does: strings.Contains.

// Contains: substr occurs in s at some split s == a + (substr + b).
assume pure func strings.Contains(s string, substr string) bool
  ensures exists a string :: exists b string :: result ==> s == a + (substr + b)
  ensures forall a string :: forall b string :: s == a + (substr + b) ==> result

assume pure func strings.HasPrefix(s string, prefix string) bool
  ensures exists b string :: result ==> s == prefix + b
  ensures forall b string :: s == prefix + b ==> result

assume pure func strings.HasSuffix(s string, suffix string) bool
  ensures exists a string :: result ==> s == a + suffix
  ensures forall a string :: s == a + suffix ==> result

// Index: -1 exactly when there is no match, else a match starts there.
assume pure func strings.Index(s string, substr string) int
  ensures -1 <= result
  ensures result >= 0 ==> result + len(substr) <= len(s)
  ensures forall k int :: result >= 0 && 0 <= k && k < len(substr) ==> result + k < len(s) && s[result + k] == substr[k]
  ensures (result == -1) == !strings.Contains(s, substr)

// Repeat: count copies of s. A negative count panics; nothing is said of it.
assume pure func strings.Repeat(s string, count int) string
  ensures count >= 0 ==> len(result) == len(s) * count
  ensures forall k int :: count > 0 && 0 <= k && k < len(s) ==> k < len(result) && result[k] == s[k]
  ensures forall k int :: count >= 0 && 0 <= k && k + len(s) < len(result) ==> result[k + len(s)] == result[k]

// TrimSpace: what is checked is byte-level. The result is a contiguous
// piece of s that neither starts nor ends with an ASCII space byte (9..13,
// 32), and s comes back whole when its first and last bytes are ASCII and
// not spaces. Which non-ASCII spaces were cut is not stated.
assume pure func strings.TrimSpace(s string) string
  ensures exists a string :: exists b string :: s == a + (result + b)
  ensures len(result) > 0 ==> result[0] != 32 && (result[0] < 9 || result[0] > 13)
  ensures len(result) > 0 ==> result[len(result) - 1] != 32 && (result[len(result) - 1] < 9 || result[len(result) - 1] > 13)
  ensures len(s) > 0 && s[0] < 128 && s[0] != 32 && (s[0] < 9 || s[0] > 13) && s[len(s) - 1] < 128 && s[len(s) - 1] != 32 && (s[len(s) - 1] < 9 || s[len(s) - 1] > 13) ==> result == s

assume pure func strings.TrimPrefix(s string, prefix string) string
  ensures strings.HasPrefix(s, prefix) ==> s == prefix + result
  ensures !strings.HasPrefix(s, prefix) ==> result == s

assume pure func strings.TrimSuffix(s string, suffix string) string
  ensures strings.HasSuffix(s, suffix) ==> s == result + suffix
  ensures !strings.HasSuffix(s, suffix) ==> result == s

assume pure func strings.ToLower(s string) string
  ensures len(s) == 0 ==> len(result) == 0

assume pure func strings.ToUpper(s string) string
  ensures len(s) == 0 ==> len(result) == 0

assume pure func strings.EqualFold(s string, t string) bool
  ensures s == t ==> result

assume func (b *strings.Builder) WriteString(s string) (int, error)
  ensures result0 == len(s) && result1 == nil

assume func (b *strings.Builder) WriteRune(r rune) (int, error)
  ensures result0 >= 1 && result1 == nil

assume pure func (b *strings.Builder) Len() int
  ensures result >= 0

assume pure func strings.Count(s string, substr string) int
  ensures result >= 0
  ensures s == "" && substr == "" ==> result == 1

assume pure func strings.LastIndex(s string, substr string) int
  ensures -1 <= result
  ensures result >= 0 ==> result + len(substr) <= len(s)

assume pure func strings.Compare(a string, b string) int
  ensures (result == 0) == (a == b)
  ensures result == -1 || result == 0 || result == 1

assume pure func strings.Replace(s string, old string, newStr string, n int) string
  ensures n == 0 ==> result == s

assume pure func strings.ReplaceAll(s string, old string, newStr string) string
  ensures old == newStr ==> result == s

assume pure func strings.Trim(s string, cutset string) string
  ensures len(result) <= len(s)

assume pure func strings.TrimLeft(s string, cutset string) string
  ensures len(result) <= len(s)

assume pure func strings.TrimRight(s string, cutset string) string
  ensures len(result) <= len(s)

assume func strings.Cut(s string, sep string) (string, string, bool)
  ensures result2 ==> s == result0 + sep + result1
  ensures !result2 ==> result0 == s && result1 == ""

assume func strings.CutPrefix(s string, prefix string) (string, bool)
  ensures result1 ==> s == prefix + result0
  ensures !result1 ==> result0 == s

assume func strings.CutSuffix(s string, suffix string) (string, bool)
  ensures result1 ==> s == result0 + suffix
  ensures !result1 ==> result0 == s

assume func strings.Join(elems []string, sep string) string
  ensures len(result) >= 0

assume func strings.Split(s string, sep string) []string
  ensures ownsAll(result) && len(result) >= 0

assume func strings.SplitN(s string, sep string, n int) []string
  ensures ownsAll(result) && len(result) >= 0

assume func strings.Fields(s string) []string
  ensures ownsAll(result) && len(result) >= 0

assume pure func (b *strings.Builder) String() string
  ensures len(result) >= 0

assume func (b *strings.Builder) WriteByte(c byte) error
  ensures result == nil

assume func (b *strings.Builder) Grow(n int)
  ensures true

assume func (b *strings.Builder) Reset()
  ensures true
