# Wave 1: Zero-Edit Verification of Upstream `gno.land` Packages & Realms

This suite formally verifies **10 unmodified upstream `gnolang/gno` packages and realms** — **7 core libraries under `examples/gno.land/p/`** and **3 live realms under `examples/gno.land/r/`**, covering **74 functions** — on the Viper/Silicon verifier under `-strict-ai`, `-vacuity`, and `-auto-fold`.

**Zero lines of upstream `gnolang/gno` are modified.** Every specification lives in a sidecar `.spec.gno` file under [`specs/`](./specs/) and is wired together by [`gnoprove.toml`](./gnoprove.toml).

---

## Live-Verified Scoreboard (`REPORT.md`)

See [`REPORT.md`](./REPORT.md) for the exact markdown report emitted by `gnoprove -config examples/wave1/gnoprove.toml -report-md examples/wave1/REPORT.md`.

| # | Upstream Package / Realm | Corpus | Functions | Overflow | Key Properties Proved (Strict-AI + Non-Vacuous) |
|---|---|---|---:|:---:|---|
| 1 | `p/nt/ownable/v0` | `p/` | 6 | yes | Ownership init, owner-only `TransferOwnership` & `DropOwnership` safety and error-path frame preservation (liveness not proved: `rlm.IsCurrent()` is uninterpreted in `p/` packages), `OwnedBy` / `AssertOwnedBy` exact equivalence |
| 2 | `p/nt/ownable2step/v0` | `p/` | 8 | yes | Two-step ownership transfer (`TransferOwnership` sets pending owner without changing current owner; `AcceptOwnership` promotes only when caller == pending owner; `DropOwnership` clears both) |
| 3 | `p/nt/pausable/v0` | `p/` | 5 | yes | Owner-gated `Pause` / `Unpause` (`result == nil` implies caller == owner and `p.paused` is set to `true`/`false`; error paths preserve `p.paused`), `NewFromOwnable`, `IsPaused` / `Ownable` read frames |
| 4 | `p/nt/ownable/exts/authorizable/v0` | `p/` | 10 | yes | Owner-gated `AddToAuthList` / `DeleteFromAuthList` (`caller == owner`, exact `bptree` key insertion/removal and other-key frame preservation), `OnAuthList` / `PreviousOnAuthList` / `onAuthList` / `AssertOnAuthList` / `AssertPreviousOnAuthList` membership equivalence |
| 5 | `p/nt/seqid/v0` | `p/` | 6 | yes | Monotonic `ID.Next()` (`*i == old(*i) + 1`) and bounded `ID.TryNext()` (`old(*i) == maxID` returns `(0, false)`), `ID.String()` (`len(result) >= 7`), `FromBinary` (`len(b) == 8` validity check) |
| 6 | `p/moul/once/v0` | `p/` | 10 | yes | `New`, `Do` / `DoErr` / `DoOrPanic` / `DoValue` / `DoValueErr` (sets `o.done == true`; `DoOrPanic` requires `!old(o.done)`), `Reset()` (clears `done`, `err`, `paniced`), `IsDone` / `Error` / `Value` read frames |
| 7 | `p/moul/helplink/v0` | `p/` | 7 | — | Markdown & txlink URL formatting (`Func`, `FuncURL`, `Home`, `Realm.*`) with exact minimum output lengths and read-only `args` framing |
| 8 | `r/demo/counter` | `r/` | 2 | yes | Exact state transition `Increment()` (`count == old(count) + 1`, bounded against `int64` overflow) and `Render` |
| 9 | `r/gnoland/home` | `r/` | 8 | — | Official `gno.land` homepage realm: admin-only `AdminSetOverride`, `AdminTransferOwnership`, and `quoteOfTheBlock` non-empty bound (`len(result) > 0`) |
| 10 | `r/gnoland/wugnot` | `r/` | 12 | — | Official Wrapped GNOT (`wugnot`) DeFi realm: `Deposit` exact mint matching `sentUgnot() >= 1000` (assuming VM origin credit; `AssertOriginCall` uninterpreted), `Withdraw` **1-to-1 reserve conservation** (`ugnot(cur.Address()) - gsupply(adm)` preserved), exact caller delivery (`ugnot(callerOf(cur))` increases by `amount` and third-party `ugnot` untouched), `TotalSupply`, `BalanceOf`, `Allowance`, `Render` (`Transfer`/`Approve`/`TransferFrom` carry `ensures true` only) — zero `raw`, zero `assume`, zero manual `unfold` |

**Total:** 10/10 targets (`p/` and `r/`), **74 Viper methods checked** (`experimental_pass` under `-config -warm -report-md`), **0 findings**, **0 vacuous contracts**, **0 dead bodies**.

---

## How to Reproduce

Set `GNOROOT` to any local checkout of `gnolang/gno` and run:

```sh
# Using Docker (warm Silicon container for fast repeat runs)
GNOROOT=/path/to/gno ./gnoprove \
  -config examples/wave1/gnoprove.toml \
  -warm \
  -report-md examples/wave1/REPORT.md

# Or without Docker (local Silicon + Z3 installed via scripts/get-solver.sh)
GNOROOT=/path/to/gno ./gnoprove \
  -config examples/wave1/gnoprove.toml \
  -local \
  -report-md examples/wave1/REPORT.md
```

`gnoprove -config` writes intermediate `.vpr` files to a temporary directory and deletes them on exit, so your `$GNOROOT` checkout stays completely clean (`git status` unchanged).

---

## Wave 2 Backlog (Honest Limits Uncovered During Wave 1)

Testing broader upstream `p/` and `r/` packages surfaced four concrete product improvements to land in Wave 2:

1. **Sidecar loop-invariant attachment (`p/nt/checkpoint/v0`)**: `History.At` contains a binary-search `for lo < hi` loop that requires an invariant on `lo`/`hi`, whereas sidecar `.spec.gno` files currently attach contracts only at the function/package level.
2. **Z3 5.3.3 internal crash on `strings.LastIndex` + slicing (`p/nt/fqname/v0`, `p/moul/realmpath/v0`)**: Silicon's bundled Z3 throws an internal solver exception on combined `LastIndex`/`Index` + substring slice constraints; isolating the trigger axiom or switching solver flags is needed.
3. **Opaque-forget ordering on interface-method panic (`r/demo/defi/foo20`)**: `checkErr` calls `panic(err.Error())`, where `emitOpaqueForget` currently exhales the package global pointer before exhaling the predicate keyed on it (`Ledger(glob_privateLedger)`).
4. **Cross-realm DAO executor contracts (`r/gov/dao`, `r/sys/cla`, `r/sys/users`, `r/sys/namereg/v0`, `r/gnops/valopers`)**: Governance realms pass closures built with `dao.NewSimpleExecutor` to `dao.NewProposalRequest`; shipping a `gov/dao` speclib module will unlock whole-suite verification of the governance realms.
