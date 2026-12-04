# Issue: `r/demo/disperse/util.gno`: `splitString("100")` returns `("", "100")` and `strconv.Atoi` errors are silently swallowed as `0`

**Target:** `gnolang/gno`
**Severity:** Low

---

### Summary
Two input-parsing bugs in `examples/gno.land/r/demo/disperse/util.gno`:
1. **`splitString` (lines 24–33)**: `pos` starts at `0` and is only updated when a non-digit is seen. On all-digit input like `"100"`, `pos` stays `0`, so `splitString("100")` returns `("", "100")` instead of `("100", "")`.
2. **Swallowed `strconv.Atoi` errors (lines 41 & 57)**: `parseTokens` and `parseAmounts` do `amount, _ := strconv.Atoi(...)`, silently converting invalid or overflowing strings into `0` with `err == nil` (live GnoVM: `parseAmounts("notanumber,100")` returns `[0 100], err == nil`).

### Minimal Verification Showcase (`gnoprove`)

Save the following as `split.gno` and run `gnoprove -audit split.gno`:

```go
package disperse

//@ ensures result == (b >= '0' && b <= '9')
func isDigit(b byte) bool { return b >= '0' && b <= '9' }

// Whenever input starts with a digit, the numeric prefix must be non-empty.
//@ requires len(input) > 0 && '0' <= input[0] && input[0] <= '9'
//@ ensures  len(result) > 0
func splitString(input string) (string, string) {
	var pos int = 0 // BUG: should be pos := len(input)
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

- **Before (`var pos int = 0`)** — `gnoprove -audit split.gno`:
  ```text
  verdict: "failed"
  Postcondition of splitString might not hold. Assertion |res0| > 0 might not hold.
  where: pos = 0, i = 0
  ```
- **After (`pos := len(input)` with `//@ invariant 0 <= i && i <= len(input) && pos == len(input)`)** — `gnoprove -audit split.gno`:
  ```text
  verdict: "verified"  (2/2 functions, vacuity PASS/PASS)
  ```

### Suggested Fix
1. Initialize `pos := len(input)` in `splitString`.
2. Check and return `err` from `strconv.Atoi` (or `strconv.ParseInt(..., 10, 64)`) in `parseAmounts` and `parseTokens`.

*(Verified with [gnoprove](https://github.com/ltzmaxwell/gnoprove).)*
