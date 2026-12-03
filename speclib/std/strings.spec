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
