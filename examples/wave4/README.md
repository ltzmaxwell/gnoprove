# Wave 4 — Zero-Edit Formal Verification of 10 More Upstream `gnolang/gno` Packages & Realms

Wave 4 extends zero-edit sidecar formal verification to **10 additional unmodified upstream `gnolang/gno` packages & realms** (a balanced **5 `p/` libraries + 5 `r/` realms**, **111 functions**), highlighted by **100% full-package verification of the official `gno.land/p/nt/grc20/v0` token standard (all 39 functions across `token.gno`, `tellers.gno`, `types.gno`, and `mock.gno`)** alongside production GovDAO bootstrap (`r/gov/dao/loader/v0`), Bech32 address encoding (`p/nt/testutils/v0`), AVL membership whitelists (`p/demo/gnorkle/agent/v0`), and inter-realm authority & `realm.Sub` crossing realms (`r/tests/vm/crossrealm_e`, `r/tests/vm/crossrealm_d`, `r/tests/vm/subhost`, `r/tests/vm/subtests`).

Every target is checked verbatim against unmodified upstream `$GNOROOT` sources under Silicon with `-strict-ai`, `-vacuity`, and `-auto-fold`.

## Wave 4 Scoreboard

| # | Target | Kind | Functions | Verdict (`-config -warm`) | Key Properties Proved |
| ---: | --- | :---: | ---: | :---: | --- |
| 1 | `p/demo/gnorkle/agent/v0` | `p/` | 5 | ✅ `experimental_pass` | Exact `avl/set` membership (`inSet`, `setSize`) and other-key frame preservation across `AddAddresses`, `RemoveAddress`, `ClearAddresses`, `HasAddress`, `HasDefinition` |
| 2 | `r/gov/dao/loader/v0` | `r/` | 1 | ✅ `experimental_pass` | GovDAO v0 bootstrap `init()` via `dao.NewUpdateRequest` and `dao.UpdateImpl` |
| 3 | `p/sunspirit/md/v0` | `p/` | 27 | ✅ `experimental_pass` | All 27 Markdown builder, list, quote, heading, image, link, and formatting functions |
| 4 | `p/nt/testutils/v0` | `p/` | 7 | ✅ `experimental_pass` | Bech32 `TestAddress` encoding (`bech32/bech32`) and test helper utilities |
| 5 | `p/nt/grc20/v0` | `p/` | 39 | ✅ `experimental_pass` | Full official GRC20 standard: `PrivateLedger` conservation invariants (`totalSupply == total(balances)`, `0 <= bal <= totalSupply`), exact `Transfer`/`Mint`/`Burn`/`Approve`/`SpendAllowance`/`TransferFrom`, `NewToken`, and `fnTeller` with verified `AccountFn` slot |
| 6 | `r/tests/vm/crossrealm_e` | `r/` | 5 | ✅ `experimental_pass` | Ownership initialization (`balance == 1000`), `TransferOwnership`, and `TransferToken` balance decrement without int64 underflow |
| 7 | `r/tests/vm/crossrealm_d` | `r/` | 6 | ✅ `experimental_pass` | Crossing/non-crossing state setters, overflow-guarded `DoubleCounter`, and realm-owned slice write (`owned(bz)`) in `MutateBytes` |
| 8 | `r/tests/vm/subhost` | `r/` | 3 | ✅ `experimental_pass` | `realm.Sub` sub-identity crossing (`ActAsSub` → `Observe`) and `chain.SplitPkgSubPath` host extraction (`chain/subpath`) |
| 9 | `r/tests/vm/subtests` | `r/` | 6 | ✅ `experimental_pass` | Inter-realm `CurrentRealm`, `PreviousRealm`, `AssertOriginCall`, `IsUser`, and `OriginSend().String()` (`std/chain`) |
| 10 | `p/demo/tests/v0` | `p/` | 12 | ✅ `experimental_pass` | Cross-realm value/pointer mutation (`Modify`, `ModifyVal`, `clearField`, `init`, `ModifyTestRealmObject2a/b/c`) and realm/callback helpers |

**Wave 4 Total:** **10/10 targets (`5 p/ + 5 r/`), 111 Viper methods checked (`experimental_pass` under `-config -warm -report-md`), 0 findings.**

## Cumulative Scoreboard (Waves 1–4)

| Wave | Targets | `p/` Libraries | `r/` Realms | Functions Verified | Findings |
| --- | ---: | ---: | ---: | ---: | ---: |
| Wave 1 (`examples/wave1`) | 10 | 7 | 3 | 74 | 0 |
| Wave 2 (`examples/wave2`) | 10 | 6 | 4 | 81 | 0 |
| Wave 3 (`examples/wave3`) | 10 | 6 | 4 | 53 | 0 |
| **Wave 4 (`examples/wave4`)** | **10** | **5** | **5** | **111** | **0** |
| **Cumulative Total** | **40** | **24** | **16** | **319** | **0** |

## Wave 4 Product & Speclib Upgrades

1. **Sidecar `// @ slot` support (`sidecarspec.go`):** Sidecar `.spec.gno` files can now attach `// @ slot C` contracts to unexported struct fields and package-level variables without editing target `.gno` files (used to formally verify all 4 `fnTeller.accountFn` closures in `p/nt/grc20/v0`).
2. **Sidecar Viper-keyword method matching (`sidecarspec.go`):** `astFuncDeclKey` now applies `ident`/`methodName` escaping identically to `translator.declName`, fixing sidecar attachment for methods whose names collide with Viper keywords (e.g., `Set`, `Seq`, `Map`).
3. **Zero-value `avl.Tree` struct field initialization (`encoding.go`):** Value-typed `avl.Tree` fields inside zero-initialized struct literals (`&PrivateLedger{}`) now initialize via `avl_NewTree()` when an AVL model is active, matching Gno's `avl.NewTree() == &avl.Tree{}` semantics and preserving `Tree`/`SetTree`/`MapTree` empty-tree invariants.
4. **Slice header ownership in `owned(s)` (`specexpr.go`):** Aligned `owned(s)` for slice arguments with T108's slice-header write-check (`rlm(s) == ctx` instead of the stale `rlm(s.slice_arr) == ctx`).
5. **Implied-module override (`speclib.go` `dropImpliedForSpec`):** Explicitly `use`-ing `"avl/set"` now cleanly supersedes the implied `"avl/ledger"` module for `gno.land/p/nt/avl`.
6. **4 new GnoVM-oracle-verified speclib modules (41 total) + `gov/proposal` extension:**
   - `speclib/avl/set.spec` + `oracle/avl_set/` (membership set model `SetTree`/`inSet`/`setSize`)
   - `speclib/bech32/bech32.spec` + `oracle/bech32/` (`bech32.ConvertBits`, `bech32.Encode`)
   - `speclib/chain/subpath.spec` + `oracle/chain_subpath/` (`chain.SplitPkgSubPath`)
   - `speclib/seqid/seqid.spec` + `oracle/seqid/` (`seqid.ID.String`, `seqid.ID.Binary`)
   - `speclib/gov/proposal.spec`: added `dao.NewUpdateRequest` and `dao.UpdateImpl`

## Reproducing

```sh
GNOROOT=/path/to/gno gnoprove -config examples/wave4/gnoprove.toml -warm -report-md examples/wave4/REPORT.md
gnoprove -warm-stop
```

## Wave 5 Backlog (Honest Limits Surfaced During Wave 4)

- **`p/onbloc/int256/v0` (48 functions):** Translates 100% cleanly, but timed out (>10 min) on Silicon because 15 `uint256` bitwise/shift/decimal methods (`Rsh`, `Lsh`, `Not`, `And`, `Or`, `Xor`, `Clear`, `BitLen`, `Dec`, `Neg`, `DivMod`, `FromDecimal`, `SetUint64`) are not yet in `speclib/uint256/uint256.spec`, causing per-call re-entrancy havoc across all 48 methods. Extending `uint256/uint256` will unlock `p/onbloc/int256/v0` in seconds.
- **`r/sys/namereg/v0` (23 functions):** Translates 100% cleanly with `gov/proposal`, but `RenderLatestUsersWidget` indexes `latestUsers.Entries()[i].(string)` on `*fifo.List` — needs a typed `fifo/list` speclib module.
- **`r/demo/profile` (11 functions):** Stores heterogeneous `string`/`int`/`bool` values into one `*avl.Tree` — needs a typed-by-key or heterogeneous `avl/any` model.
- **`r/demo/closuretest` (4 functions):** Mutates a package-level slice inside a lifted closure; `globals.go` currently auto-grants only the slice header (not element permissions) to lifted closures, and `reentrancy.go` snapshots the pre-havoc global slice Ref.
- **`p/moul/mdtable/v0` (2 functions):** Needs `for each` over 2D slices (`[][]string`) to expand `readsAll` on inner slice elements without generating `viewRef(...).slice_arr`.
