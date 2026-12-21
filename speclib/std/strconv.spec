// The strconv functions realm code calls most, over a string as its bytes.
// Every clause is restated in oracle/strconv and run on the VM. Bounds are
// the VM's int: a Viper Int is unbounded, an int is 64 bits.

assume pure func strconv.Itoa(i int) string
  ensures len(result) >= 1 && (result[0] == 45) == (i < 0)
  ensures forall k int :: 0 <= k && k < len(result) && (k > 0 || i >= 0) ==> 48 <= result[k] && result[k] <= 57

// Atoi undoes Itoa on every int.
assume func strconv.Atoi(s string) (int, error)
  ensures forall n int :: {strconv.Itoa(n)} -9223372036854775808 <= n && n <= 9223372036854775807 && s == strconv.Itoa(n) ==> result0 == n && result1 == nil

// FormatUint in base 10: decimal digits, no leading zero, Itoa's text.
assume pure func strconv.FormatUint(i uint64, base int) string
  requires i >= 0
  ensures base == 10 ==> len(result) >= 1 && len(result) <= 20 && (len(result) == 1) == (i < 10)
  ensures forall k int :: base == 10 && 0 <= k && k < len(result) ==> 48 <= result[k] && result[k] <= 57
  ensures base == 10 && i > 0 ==> len(result) >= 1 && result[0] != 48
  ensures base == 10 && i <= 9223372036854775807 ==> result == strconv.Itoa(i)

assume pure func strconv.FormatInt(i int64, base int) string
  ensures base == 10 ==> len(result) >= 1 && (result[0] == 45) == (i < 0)
  ensures base == 10 ==> result == strconv.Itoa(i)

assume pure func strconv.FormatBool(b bool) string
  ensures b ==> result == "true"
  ensures !b ==> result == "false"

assume func strconv.ParseBool(str string) (bool, error)
  ensures str == "true" ==> result0 && result1 == nil
  ensures str == "false" ==> !result0 && result1 == nil

assume func strconv.ParseInt(s string, base int, bitSize int) (int64, error)
  ensures base == 10 && bitSize == 64 && s == "0" ==> result0 == 0 && result1 == nil

assume func strconv.ParseUint(s string, base int, bitSize int) (uint64, error)
  ensures base == 10 && bitSize == 64 && s == "0" ==> result0 == 0 && result1 == nil
