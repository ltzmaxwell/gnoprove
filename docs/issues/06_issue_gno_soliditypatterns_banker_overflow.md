# Issue: `r/docs/soliditypatterns/banker`: `Deposit` balance addition `currentBalance + amount` can wrap `int64`

**Target:** `gnolang/gno`
**Severity:** Low

---

### Summary
In `examples/quarantined/gno.land/r/docs/soliditypatterns/banker/banker.gno:47`:
```go
deposits.Set(caller.String(), currentBalance+amount)
```
There is no overflow guard before `currentBalance + amount`. Since Gno wraps signed `int64` on overflow, a cumulative deposit exceeding `math.MaxInt64` wraps the stored balance negative.

### How `gnoprove` shows it
Running `gnoprove -audit` with a non-negative balance invariant fails directly on `currentBalance + amount` with a concrete `int64` overflow counterexample (see `examples/verified/vault/broken_overflow.gno` for the identical pattern caught with `amount = 9223372036854774665`).

### Suggested Fix
Guard the addition before storing:
```go
if amount > math.MaxInt64-currentBalance {
	panic("deposit overflow")
}
deposits.Set(caller.String(), currentBalance+amount)
```
