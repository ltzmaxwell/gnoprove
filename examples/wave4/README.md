# Wave 4: Rules for 10 Upstream `gnolang/gno` Packages

10 packages from `examples/gno.land/{p,r}`, with no source line changed. Each has a rules file
in [`specs/`](./specs/), and [`gnoprove.toml`](./gnoprove.toml) runs them all with `-strict-ai`,
`-vacuity` and `-auto-fold`. [`REPORT.md`](./REPORT.md) is the last measured run.

<!-- wave-status:begin -->
**9 of 10 prove today.** Not proved: `p/demo/tests/v0` (`strict_ai_rejected`).

Why: `failed`: the prover cannot prove a rule; `refused`: gnoprove does not translate part of the code; `strict_ai_rejected`: a rule rests on code nobody proved; `vacuous`: a rule can never apply, so it proves nothing.
<!-- wave-status:end -->

## Scoreboard

The last column says what each rules file promises. The promise is proved only on ✅ rows.

| # | Package | Verdict today | What the rules promise |
| ---: | --- | --- | --- |
| 1 | `p/demo/gnorkle/agent/v0` | ✅ `experimental_pass` | Exact `avl/set` membership (`inSet`, `setSize`) and other-key frame preservation across `AddAddresses`, `RemoveAddress`, `ClearAddresses`, `HasAddress`, `HasDefinition` |
| 2 | `r/gov/dao/loader/v0` | ✅ `experimental_pass` | GovDAO v0 bootstrap `init()` via `dao.NewUpdateRequest` and `dao.UpdateImpl` |
| 3 | `p/sunspirit/md/v0` | ✅ `experimental_pass` | All 27 Markdown builder, list, quote, heading, image, link, and formatting functions |
| 4 | `p/nt/testutils/v0` | ✅ `experimental_pass` | Bech32 `TestAddress` encoding (`bech32/bech32`) and test helper utilities |
| 5 | `p/nt/grc20/v0` | ✅ `experimental_pass` | Full official GRC20 standard: every function that writes a ledger, tellers included, keeps the books straight (`totalSupply == total(balances)`, `0 <= bal <= totalSupply`) if they were straight when it was called, and `NewToken` starts them so; exact `Transfer`/`Mint`/`Burn`/`Approve`/`SpendAllowance`/`TransferFrom`, `NewToken`, `guardHome` lets only the token's own realm use a caller teller, and `fnTeller` with verified `AccountFn` slot |
| 6 | `r/tests/vm/crossrealm_e` | ✅ `experimental_pass` | Ownership initialization (`balance == 1000`), `TransferOwnership`, and `TransferToken` balance decrement without int64 underflow |
| 7 | `r/tests/vm/crossrealm_d` | ✅ `experimental_pass` | Crossing/non-crossing state setters, overflow-guarded `DoubleCounter`, and realm-owned slice write (`owned(bz)`) in `MutateBytes` |
| 8 | `r/tests/vm/subhost` | ✅ `experimental_pass` | `realm.Sub` sub-identity crossing (`ActAsSub` → `Observe`) and `chain.SplitPkgSubPath` host extraction (`chain/subpath`) |
| 9 | `r/tests/vm/subtests` | ✅ `experimental_pass` | Inter-realm `CurrentRealm`, `PreviousRealm`, `AssertOriginCall`, `IsUser`, and `OriginSend().String()` (`std/chain`) |
| 10 | `p/demo/tests/v0` | ❌ `strict_ai_rejected` | Cross-realm value/pointer mutation (`Modify`, `ModifyVal`, `clearField`, `init`, `ModifyTestRealmObject2a/b/c`) and realm/callback helpers. The last three are refused: they change the library's own variables, and the VM stops every such run after the start |

## Wave 4 Product & Speclib Upgrades

1. **Sidecar `// @ slot` support (`sidecarspec.go`):** Sidecar `.spec.gno` files can now attach `// @ slot C` contracts to unexported struct fields and package-level variables without editing target `.gno` files (used by the rules for the 4 `fnTeller.accountFn` closures in `p/nt/grc20/v0`).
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
