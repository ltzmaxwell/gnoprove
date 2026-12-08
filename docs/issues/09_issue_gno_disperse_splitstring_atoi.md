# Issue: `r/demo/disperse`: malformed amounts are read as `0` instead of rejected

**Target:** `gnolang/gno` (same realm as open `gno-fixes` PR #389; could be folded into it)
**Severity:** Low
**Checked:** 2026-12-04, live results and gnoprove output below reproduced on master `4c8ca191a`.

---

### Summary
Two parsing bugs in `examples/gno.land/r/demo/disperse/util.gno`:

1. `splitString` starts `pos` at `0` and only moves it on a non-digit, so an all-digit input is split wrong: `splitString("100")` returns `("", "100")` instead of `("100", "")`.
2. `parseTokens` and `parseAmounts` drop the error from `strconv.Atoi`, so a bad or overflowing number becomes `0` with no error.

On master (`gno test`):
```text
splitString("100")              -> ("", "100")
parseAmounts("notanumber,100")  -> [0 100], err == nil
parseTokens("100")              -> amounts [0], symbols ["100"], err == nil
```
A typo in the input therefore sends `0` (or a coin named `"100"`) instead of failing the transaction.

### Showcase (`gnoprove -verify -vacuity`)
The split position on all-digit input:
```go
// @ requires len(s) > 0
// @ requires forall i int :: 0 <= i && i < len(s) ==> '0' <= s[i] && s[i] <= '9'
// @ ensures  result == len(s)
func SplitPos(s string) int {
	pos := 0
	// @ invariant 0 <= i && i <= len(s)
	// @ invariant pos == 0
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			pos = i
			break
		}
	}
	return pos
}
```
```text
in SplitPos: [0] Postcondition of SplitPos might not hold. Assertion result == |s| might not hold.
```
With `pos := len(s)` (invariant `pos == len(s)`): `verified 1 functions`, no vacuity.

### Suggested fix
1. Start with `pos := len(input)` in `splitString`.
2. Return the `strconv.Atoi` error (or use `strconv.ParseInt(s, 10, 64)`) in `parseTokens` and `parseAmounts`, and reject an empty symbol.
