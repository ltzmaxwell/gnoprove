# Issue: `r/gnoland/boards2/v0/public_ban.gno`: `Ban` overflows `time.Duration` on large `hours` (wrapping `until` into the past) and `IsBanned` ignores expiry

**Target:** `gnolang/gno`
**Severity:** Low (only a board member with the ban permission can pass a huge `hours`; `IsBanned` has no in-tree caller besides filetests)
**Checked:** 2026-12-04, live result and gnoprove output below reproduced on master `4c8ca191a`.

---

### Summary
Two bugs in `examples/gno.land/r/gnoland/boards2/v0/public_ban.gno`:

1. **Unchecked `time.Duration` (`int64`) overflow in `Ban` (line 36)**:
   ```go
   until := time.Now().Add(time.Minute * 60 * time.Duration(hours))
   ```
   `hours` is an unbounded `uint`. When `hours >= 2_562_048`, `time.Minute * 60 * time.Duration(hours)` overflows signed `int64` (`time.Duration`) and wraps negative, setting `until` **in the past**. `Ban` succeeds and emits `UserBanned` with a past timestamp, yet `assertUserIsNotBanned` (`time.Now().Before(until)`) immediately lets the user post. On master, `time.Minute * 60 * time.Duration(2562048)` is `-2562047h34m33.709551616s` and `until.Before(now)` is `true`.

2. **`IsBanned` ignores ban expiry (lines 89–92)**:
   ```go
   func IsBanned(boardID boards.ID, user address) bool {
       banned, found := getBannedUsers(boardID)
       return found && banned.Has(user.String())
   }
   ```
   Unlike `assertUserIsNotBanned` (lines 100–115), `IsBanned` never checks `time.Now().Before(until)`. Once a ban expires, the user can post normally while `IsBanned(boardID, user)` continues returning `true` forever until someone manually calls `Unban`.

### Minimal Verification Showcase (`gnoprove`)

Save the following as `boards2_ban.gno` and run `gnoprove -check-overflow -verify -vacuity boards2_ban.gno`:

```go
package boards2_showcase

const (
	hourNs      = int64(3600000000000) // time.Minute * 60
	maxBanHours = uint(2562047)        // floor(MaxInt64 / 3.6e12)
)

// @ requires hours > 0
func BanDuration(hours uint) int64 {
	return hourNs * int64(hours) // BUG: overflows int64 for hours >= 2_562_048
}

// @ ensures now >= until ==> !result
func IsBanned(hasEntry bool, now, until int64) bool {
	return hasEntry // BUG: ignores now < until
}
```

- **Before** — `gnoprove -check-overflow -verify -vacuity boards2_ban.gno`:
  ```text
  in BanDuration: [0] Assert might fail. Assertion int64 bounds(3600000000000 * wrapI64(hours)) might not hold. (integer overflow/underflow)
  in IsBanned: [1] Postcondition of IsBanned might not hold. Assertion now >= until ==> !result might not hold.
  ```
- **After (`hours <= maxBanHours` in `Ban`, and `hasEntry && now < until` in `IsBanned`)** — `gnoprove -check-overflow -verify -vacuity boards2_ban.gno`:
  ```text
  no vacuity: all 4 contracts are satisfiable
  verified 2 functions
  ```

### Suggested Fix
1. Bound `hours` in `Ban` (e.g. `if hours == 0 || hours > maxBanHours { panic(...) }`) before multiplying into `time.Duration`.
2. In `IsBanned`, read the stored `until` timestamp and return `time.Now().Before(until)` (matching `assertUserIsNotBanned`).

