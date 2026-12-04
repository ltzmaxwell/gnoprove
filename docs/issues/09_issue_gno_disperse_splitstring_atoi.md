# Issue: `r/demo/disperse/util.gno`: `splitString("100")` returns `("", "100")` and `strconv.Atoi` errors are silently swallowed as `0`

**Target:** `gnolang/gno`
**Severity:** Low

---

### Summary
Two input-parsing bugs in `examples/gno.land/r/demo/disperse/util.gno`:
1. **`splitString` (lines 24–33)**: `pos` starts at `0` and is only assigned when a non-digit rune is found. On all-digit input (e.g. `"100"`), `pos` stays `0`, so `splitString("100")` returns `("", "100")` instead of `("100", "")`.
2. **Swallowed `strconv.Atoi` errors (lines 41 & 57)**: `parseTokens` and `parseAmounts` do `amount, _ := strconv.Atoi(...)`, silently converting invalid or overflowing strings (e.g. `"notanumber"` or `"99999999999999999999"`) into `0` with `err == nil`.

### Live GnoVM Repro
```go
amts, err := parseAmounts("notanumber,100")
// Returns: [0 100], err == nil
```

### `gnoprove -audit` Showcase (Before → After)

**Before (verbatim `splitString` logic):**
```go
//@ ensures result == (b >= '0' && b <= '9')
func isDigit(b byte) bool { return b >= '0' && b <= '9' }

//@ requires len(input) > 0 && '0' <= input[0] && input[0] <= '9'
//@ ensures  len(result) > 0
func splitString(input string) (string, string) {
	var pos int = 0
	//@ invariant 0 <= i && i <= len(input) && 0 <= pos && pos <= len(input)
	for i := 0; i < len(input); i++ {
		if !isDigit(input[i]) {
			pos = i
			break
		}
	}
	return input[:pos], input[pos:]
}
```
`gnoprove -audit` output:
```text
verdict: "failed"
Postcondition of splitString might not hold. Assertion |res0| > 0 might not hold.
where: pos = 0, i = 0
```

**After (initialize `pos := len(input)`):**
```go
//@ requires len(input) > 0 && '0' <= input[0] && input[0] <= '9'
//@ ensures  len(result) > 0
func splitString(input string) (string, string) {
	pos := len(input)
	//@ invariant 0 <= i && i <= len(input) && pos == len(input)
	for i := 0; i < len(input); i++ {
		if !isDigit(input[i]) {
			pos = i
			break
		}
	}
	return input[:pos], input[pos:]
}
```
`gnoprove -audit` output: **`verdict: "verified"`** (`2/2` functions, `vacuity PASS/PASS`).

### Suggested Fix
1. Initialize `pos := len(input)` in `splitString`.
2. Check and return `err` from `strconv.Atoi` (or `strconv.ParseInt(..., 10, 64)`) in both `parseAmounts` and `parseTokens`.
