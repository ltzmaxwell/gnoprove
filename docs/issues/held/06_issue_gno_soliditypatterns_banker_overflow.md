# Issue: `r/docs/soliditypatterns/banker`: `Deposit` balance addition `currentBalance + amount` can wrap `int64`

**Target:** `gnolang/gno`
**Severity:** Info
**Check:** Checked 2026-12-04 against gnolang/gno master 4c8ca191a. Real code, unreachable: it needs > 9.2e18 ugnot actually deposited (more than the supply), and the file is a quarantined docs example.

---

### Summary
In `examples/quarantined/gno.land/r/docs/soliditypatterns/banker/banker.gno:47`:
```go
deposits.Set(caller.String(), currentBalance+amount)
```
There is no overflow check before `currentBalance + amount`. Because Gno wraps signed `int64` on overflow, a cumulative deposit exceeding `math.MaxInt64` wraps the stored balance negative.

### Minimal Showcase (`gnoprove`)
```go
const maxInt64 = 9223372036854775807

//@ requires currentBalance >= 0 && amount > 0
//@ ensures  result >= currentBalance
func nextBalance(currentBalance, amount int64) int64 {
	return currentBalance + amount // BUG: wraps negative on overflow
}
```
```sh
gnoprove -audit deposit.gno
```
- **Before**: `verdict: "failed"` — Z3 produces a concrete `int64` overflow counterexample (e.g., `currentBalance + amount > 9223372036854775807` wrapping negative).
- **After** adding `if amount > maxInt64-currentBalance { panic("deposit overflow") }`: `verdict: "verified"` (`vacuity PASS/PASS`).

### Suggested Fix
Guard `currentBalance + amount` with `if amount > math.MaxInt64-currentBalance { panic("deposit overflow") }` before calling `deposits.Set`.

*(Verified with [gnoprove](https://github.com/ltzmaxwell/gnoprove).)*
