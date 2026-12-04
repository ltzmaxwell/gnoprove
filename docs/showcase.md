# Real-World Public Gno Findings (Annotated Showcase)

Self-contained, live-verified `gnoprove` proofs and witnesses extracted from public `gnolang/gno` packages and realms (pinned at `GNO_COMMIT` `7c0d7e340b42a168d7ce96c212f0c4595a712505`).

Each file under `examples/annotated/` pairs the buggy public logic (`*Buggy`) with the minimal fix (`*Fixed`) so you can reproduce both the failure and the passing proof in a single command.

| # | Public Gno Target | Bug Summary | Repro File |
| --- | --- | --- | --- |
| 1 | `gno.land/p/onbloc/int256/v0/conversion.gno` (`Int.Int64`) | `BitLen() > 64` guard lets `[2^63, 2^64-1]` and `[-(2^64-1), -(2^63+1)]` silently flip sign instead of panicking | [01_int256_int64.gno](../examples/annotated/01_int256_int64.gno) |
| 2 | `gno.land/p/nt/checkpoint/v0/checkpoint.gno:130` (`History.Add`) | Exported `History.Add(height, delta)` performs unchecked `h.Latest() + delta`, silently wrapping `MaxInt64 + 1` to `MinInt64` | [02_checkpoint_add.gno](../examples/annotated/02_checkpoint_add.gno) |
| 3 | `gno.land/r/demo/defi/atomicswap/swap.gno:74` (`Swap.Status`) | `TimeRemaining()` clamps negatives to `0`, making `case s.TimeRemaining() < 0: return "expired"` unreachable dead code | [03_atomicswap_status.gno](../examples/annotated/03_atomicswap_status.gno) |
| 4 | `gno.land/p/nt/avl/pager/v0/pager.gno:76` & `p/nt/bptree/pager/v0/pager.gno:79` | On an empty tree (`totalPages == 0`), `GetPageWithSize(1, 10)` sets `HasPrev = pageNumber > 0` (`true`) | [04_pager_empty_hasprev.gno](../examples/annotated/04_pager_empty_hasprev.gno) |
| 5 | `gno.land/p/moul/fifo/v0/fifo.gno` (`New`, `Append`, `Prepend`) | `New(maxSize)` does not clamp negative `maxSize` (unlike `SetMaxSize`), and `Append`/`Prepend` only guard `maxSize == 0` | [05_fifo_negative_maxsize.gno](../examples/annotated/05_fifo_negative_maxsize.gno) |
| 6 | `gno.land/r/demo/disperse/util.gno:23` (`splitString`, `parseTokens`) | `splitString` leaves `pos = 0` on all-digit strings (`"100"` -> `("", "100")`), and `parseTokens` discards `strconv.Atoi` errors | [06_disperse_splitstring.gno](../examples/annotated/06_disperse_splitstring.gno) |
| 7 | `gno.land/r/demo/counter/counter.gno:7` (`Increment`) | Unchecked `counter++` wraps from `MaxInt64` to `MinInt64` | [07_counter_overflow.gno](../examples/annotated/07_counter_overflow.gno) |
| 8 | `gno.land/r/gnoland/boards2/v0/public_ban.gno:36,89` (`Ban`, `IsBanned`) | `Ban` overflows `time.Duration` on large `hours` (setting `until` in the past); `IsBanned` ignores expiry | [08_boards2_ban_overflow_and_expiry.gno](../examples/annotated/08_boards2_ban_overflow_and_expiry.gno) |

---

## 1. `p/onbloc/int256/v0` — `Int.Int64()` silent sign-flip overflow

- **Source**: `gno.land/p/onbloc/int256/v0/conversion.gno:41-54`
- **Command**:
  ```sh
  gnoprove -verify -vacuity examples/annotated/01_int256_int64.gno
  ```
- **Silicon output**:
  ```text
  no vacuity: all 4 contracts are satisfiable
  examples/annotated/01_int256_int64.gno:20: in Int64Buggy: [0] Postcondition of Int64Buggy might not hold. Assertion result >= 0 might not hold.
      generated: ensures res0 >= 0
  no vacuity: all 4 bodies can be run to the end
  ```
  `Int64Fixed` (`if bitLen > 63`) verifies with zero errors.
- **GnoVM witness**:
  - `int256(+MaxUint64).Int64() == -1` (no panic)
  - `int256(MaxInt64+1).Int64() == -9223372036854775808` (no panic)
  - `int256(-MaxUint64).Int64() == 1` (no panic)

## 2. `p/nt/checkpoint/v0` — `History.Add()` unchecked `int64` overflow

- **Source**: `gno.land/p/nt/checkpoint/v0/checkpoint.gno:129-135`
- **Command**:
  ```sh
  gnoprove -check-overflow -verify -vacuity examples/annotated/02_checkpoint_add.gno
  ```
- **Silicon output**:
  ```text
  no vacuity: all 4 contracts are satisfiable
  examples/annotated/02_checkpoint_add.gno:18: in AddBuggy: [0] Assert might fail. Assertion int64 bounds(latest + delta) might not hold. (integer overflow/underflow)
      generated: assert inI64((latest + delta)) // overflow
  no vacuity: all 4 bodies can be run to the end
  ```
  `AddFixed` (guarded signed addition, matching `votes.gno`'s `addChecked`) verifies with zero errors.
- **GnoVM witness**: `h.Add(1, math.MaxInt64)` followed by `h.Add(2, 1)` returns `(-9223372036854775808, <nil>)`.

## 3. `r/demo/defi/atomicswap` — `Swap.Status()` unreachable `"expired"` branch

- **Source**: `gno.land/r/demo/defi/atomicswap/swap.gno:74-94`
- **Command**:
  ```sh
  gnoprove -verify -vacuity examples/annotated/03_atomicswap_status.gno
  ```
- **Silicon output**:
  ```text
  no vacuity: all 8 contracts are satisfiable
  examples/annotated/03_atomicswap_status.gno:50: in Swap_StatusFixed: [0] Postcondition of Swap_StatusFixed might not hold. Assertion result != Seq(101, 120, 112, 105, 114, 101, 100) might not hold.
      generated: ensures res0 != Seq(101, 120, 112, 105, 114, 101, 100)
  no vacuity: all 5 bodies can be run to the end
  ```
  Verbatim `Swap.StatusBuggy` proves both `assert false` inside `case s.TimeRemaining() < 0:` and `ensures result != "expired"` (proving `"expired"` is dead code). Once fixed to `s.TimeRemaining() == 0`, `Swap_StatusFixed` rejects `result != "expired"`, confirming `"expired"` is reachable.

## 4. `p/nt/avl/pager/v0` & `p/nt/bptree/pager/v0` — Empty-tree `HasPrev = true`

- **Source**: `gno.land/p/nt/avl/pager/v0/pager.gno:74-78`, `gno.land/p/nt/bptree/pager/v0/pager.gno:77-81`
- **Command**:
  ```sh
  gnoprove -verify -vacuity examples/annotated/04_pager_empty_hasprev.gno
  ```
- **Silicon output**:
  ```text
  no vacuity: all 4 contracts are satisfiable
  examples/annotated/04_pager_empty_hasprev.gno:16: in HasPrevBuggy: [0] Postcondition of HasPrevBuggy might not hold. Assertion totalPages == 0 ==> !result might not hold.
      generated: ensures (totalPages == 0 ==> !(res0))
  no vacuity: all 4 bodies can be run to the end
  ```
  `HasPrevFixed` verifies with zero errors.
- **GnoVM witness**: `avl/pager` on an empty tree at page 1 returns `HasPrev = true` with `TotalPages = 0`.

## 5. `p/moul/fifo/v0` — Negative `maxSize` bypass in `New` / `Append` / `Prepend`

- **Source**: `gno.land/p/moul/fifo/v0/fifo.gno:49-121`
- **Command**:
  ```sh
  gnoprove -verify -vacuity examples/annotated/05_fifo_negative_maxsize.gno
  ```
- **Silicon output**:
  ```text
  no vacuity: all 4 contracts are satisfiable
  examples/annotated/05_fifo_negative_maxsize.gno:15: in AppendSizeBuggy: [0] Postcondition of AppendSizeBuggy might not hold. Assertion result == 0 might not hold.
      generated: ensures res0 == 0
  no vacuity: all 4 bodies can be run to the end
  ```
  `AppendSizeFixed` (`if maxSize <= 0`) verifies with zero errors.
- **GnoVM witness**: `fifo.New(-5)` after `Append("a")` + `Prepend("b")` has `Size() == 1, MaxSize() == -5`.

## 6. `r/demo/disperse` — `splitString` / `parseTokens` all-digit misparse

- **Source**: `gno.land/r/demo/disperse/util.gno:23-49`
- **Command**:
  ```sh
  gnoprove -verify -vacuity examples/annotated/06_disperse_splitstring.gno
  ```
- **Silicon output**:
  ```text
  no vacuity: all 4 contracts are satisfiable
  examples/annotated/06_disperse_splitstring.gno:17: in SplitPosBuggy: [0] Postcondition of SplitPosBuggy might not hold. Assertion result == |s| might not hold.
      generated: ensures res0 == |s|
  no vacuity: all 4 bodies can be run to the end
  ```
  `SplitPosFixed` (`pos := len(s)`) verifies with zero errors.
- **GnoVM witness**: `splitString("100") == ("", "100")` and `parseTokens("100") == ([0], ["100"], <nil>)`.

## 7. `r/demo/counter` — `Increment()` unchecked `int64` overflow

- **Source**: `gno.land/r/demo/counter/counter.gno:7-10`
- **Command**:
  ```sh
  gnoprove -check-overflow -verify -vacuity examples/annotated/07_counter_overflow.gno
  ```
- **Silicon output**:
  ```text
  no vacuity: all 4 contracts are satisfiable
  examples/annotated/07_counter_overflow.gno:14: in IncrementBuggy: [0] Assert might fail. Assertion int64 bounds(counter + 1) might not hold. (integer overflow/underflow)
      generated: assert inI64(counter_l + 1) // overflow
  no vacuity: all 4 bodies can be run to the end
  ```
  `IncrementFixed` verifies with zero errors.

## 8. `r/gnoland/boards2/v0` — `Ban` `time.Duration` overflow & `IsBanned` ignoring expiry

- **Source**: `gno.land/r/gnoland/boards2/v0/public_ban.gno:36,89-92`
- **Command**:
  ```sh
  gnoprove -check-overflow -verify -vacuity examples/annotated/08_boards2_ban_overflow_and_expiry.gno
  ```
- **Silicon output**:
  ```text
  no vacuity: all 6 contracts are satisfiable
  examples/annotated/08_boards2_ban_overflow_and_expiry.gno:23: in BanDurationBuggy: [0] Assert might fail. Assertion int64 bounds(3600000000000 * wrapI64(hours)) might not hold. (integer overflow/underflow)
      generated: assert inI64((3600000000000 * wrapI64(hours))) // overflow
  examples/annotated/08_boards2_ban_overflow_and_expiry.gno:37: in IsBannedBuggy: [1] Postcondition of IsBannedBuggy might not hold. Assertion now >= until ==> !result might not hold.
      generated: ensures (now >= until ==> !(res0))
  no vacuity: all 6 bodies can be run to the end
  ```
  Both `BanDurationFixed` and `IsBannedFixed` verify with zero errors.
