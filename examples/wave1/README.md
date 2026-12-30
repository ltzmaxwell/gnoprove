# Wave 1: Rules for 10 Upstream `gnolang/gno` Packages

10 packages from `examples/gno.land/{p,r}`, with no source line changed. Each has a rules file
in [`specs/`](./specs/), and [`gnoprove.toml`](./gnoprove.toml) runs them all with `-strict-ai`,
`-vacuity` and `-auto-fold`. [`REPORT.md`](./REPORT.md) is the last measured run.

<!-- wave-status:begin -->
**7 of 10 prove today.** Not proved: `p/nt/ownable/exts/authorizable/v0` (`failed`), `p/moul/once/v0` (`failed`), `r/gnoland/wugnot` (`strict_ai_rejected`).

Why: `failed`: the prover cannot prove a rule; `refused`: gnoprove does not translate part of the code; `strict_ai_rejected`: a rule rests on code nobody proved; `vacuous`: a rule can never apply, so it proves nothing.
<!-- wave-status:end -->

## Scoreboard

The last column says what each rules file promises. The promise is proved only on ✅ rows.

| # | Package | Verdict today | What the rules promise |
| ---: | --- | --- | --- |
| 1 | `p/nt/ownable/v0` | ✅ `experimental_pass` | Ownership init, owner-only `TransferOwnership` & `DropOwnership` safety and error-path frame preservation (liveness not proved: `rlm.IsCurrent()` is uninterpreted in `p/` packages), `OwnedBy` / `AssertOwnedBy` exact equivalence |
| 2 | `p/nt/ownable2step/v0` | ✅ `experimental_pass` | Two-step ownership transfer (`TransferOwnership` sets pending owner without changing current owner; `AcceptOwnership` promotes only when caller == pending owner; `DropOwnership` clears both) |
| 3 | `p/nt/pausable/v0` | ✅ `experimental_pass` | Owner-gated `Pause` / `Unpause` (`result == nil` implies caller == owner and `p.paused` is set to `true`/`false`; error paths preserve `p.paused`), `NewFromOwnable`, `IsPaused` / `Ownable` read frames |
| 4 | `p/nt/ownable/exts/authorizable/v0` | ❌ `failed` | Owner-gated `AddToAuthList` / `DeleteFromAuthList` (`caller == owner`, exact `bptree` key insertion/removal and other-key frame preservation), `OnAuthList` / `PreviousOnAuthList` / `onAuthList` / `AssertOnAuthList` / `AssertPreviousOnAuthList` membership equivalence |
| 5 | `p/nt/seqid/v0` | ✅ `experimental_pass` | Monotonic `ID.Next()` (`*i == old(*i) + 1`) and bounded `ID.TryNext()` (`old(*i) == maxID` returns `(0, false)`), `ID.String()` (`len(result) >= 7`), `FromBinary` (`len(b) == 8` validity check) |
| 6 | `p/moul/once/v0` | ❌ `failed` | `New`, `Do` / `DoErr` / `DoOrPanic` / `DoValue` / `DoValueErr` (sets `o.done == true`; `DoOrPanic` requires `!old(o.done)`), `Reset()` (clears `done`, `err`, `paniced`), `IsDone` / `Error` / `Value` read frames |
| 7 | `p/moul/helplink/v0` | ✅ `experimental_pass` | Markdown & txlink URL formatting (`Func`, `FuncURL`, `Home`, `Realm.*`) with exact minimum output lengths and read-only `args` framing |
| 8 | `r/demo/counter` | ✅ `experimental_pass` | Exact state transition `Increment()` (`count == old(count) + 1`, bounded against `int64` overflow) and `Render` |
| 9 | `r/gnoland/home` | ✅ `experimental_pass` | Official `gno.land` homepage realm: admin-only `AdminSetOverride`, `AdminTransferOwnership`, and `quoteOfTheBlock` non-empty bound (`len(result) > 0`) |
| 10 | `r/gnoland/wugnot` | ❌ `strict_ai_rejected` | Official Wrapped GNOT (`wugnot`) DeFi realm: `Deposit` exact mint matching `sentUgnot() >= 1000` (assuming VM origin credit; `AssertOriginCall` uninterpreted), `Withdraw` **1-to-1 reserve conservation** (`ugnot(cur.Address()) - gsupply(adm)` preserved), exact caller delivery (`ugnot(callerOf(cur))` increases by `amount` and third-party `ugnot` untouched), `TotalSupply`, `BalanceOf`, `Allowance`, `Render` (`Transfer`/`Approve`/`TransferFrom` carry `ensures true` only) — zero `raw`, zero `assume`, zero manual `unfold` |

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
