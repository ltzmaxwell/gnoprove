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
  ensures base == 10 ==> len(result) >= 1 && (len(result) == 1) == (i < 10)
  ensures forall k int :: base == 10 && 0 <= k && k < len(result) ==> 48 <= result[k] && result[k] <= 57
  ensures base == 10 && i > 0 ==> len(result) >= 1 && result[0] != 48
  ensures base == 10 && i <= 9223372036854775807 ==> result == strconv.Itoa(i)
