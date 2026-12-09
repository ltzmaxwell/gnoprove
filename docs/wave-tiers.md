# What "Verified" Covers Across Waves 1–7 (70 Upstream Packages, 698 Functions)

A verification count is only as meaningful as the contracts behind it. Across the 70 unmodified upstream `examples/gno.land/{p,r}` packages proved in Waves 1–7 (**941 `ensures` clauses**, **81 `ensures true` frame-only stubs**), specs fall into three distinct proof-depth tiers.

## Proof-Depth Tiers

| Tier | What is proved | What is **not** claimed | Count | Representative Packages |
| --- | --- | --- | ---: | --- |
| **Tier 1 — Functional, Conservation & Access Control** | Exact state transitions, supply/balance conservation, non-interference across unrelated keys, ownership/authorization state machines, monotonicity, or exact return semantics | Bit-exact arithmetic unless `-check-overflow` is enabled; gas or persistence | **32** | `p/nt/grc20/v0`, `p/nt/fixed/v0`, `p/nt/accesscontrol/v0`, `p/nt/markdown/sanitize/v0`, `p/nt/addrset/v0`, `p/moul/addrset/v0`, `p/jeronimoalbi/mdform/v0`, `p/samcrew/tablesort/v0`, `r/nt/grc20reg/v0`, `p/nt/ownable/v0`, `p/nt/ownable2step/v0`, `p/nt/pausable/v0`, `r/gnoland/wugnot`, `r/demo/defi/foo20`, `r/sys/namereg/v0`, `r/sys/names`, `r/gnoland/blog`, `p/nt/seqid/v0`, `p/nt/checkpoint/v0`, `p/moul/realmpath/v0`, `p/nt/fqname/v0`, `p/moul/txlink/v0`, `p/moul/helplink/v0`, `p/moul/once/v0`, `r/demo/counter`, `r/gnoland/home`, `p/demo/tests/launderattack/v0`, `r/tests/vm/crossrealm_{d,e,f}` |
| **Tier 2 — Shape, Nil-Safety, Bounds & Framing** | Memory/permission framing, non-nil invariants, receiver aliasing (`result == z`), slice bounds & length preservation, sign/enum range bounds, getter/setter consistency, re-entrancy preservation | Full functional output (e.g., `int256` does **not** prove bit-exact 256-bit arithmetic; `coinsort`/`tablesort` do **not** prove `sort.Sort` output is sorted; `r/gnoland/coins` proves framing + `getSortField` normalization, not full HTML formatting) | **33** | `p/onbloc/int256/v0`, `r/gnoland/coins`, `r/demo/closuretest`, `p/nt/grc721/{royalty,metadata,enumerable}/v0`, `p/leon/coinsort/v0`, `p/moul/md/v0`, `p/sunspirit/md/v0`, `p/moul/mdtable/v0`, `p/demo/gnorkle/{agent,ingester,message,storage}`, `p/nt/markdown/foreign/v0`, `r/sys/users/init`, `r/tests/vm/subhost`, `r/tests/vm/r_subtests` |
| **Tier 3 — Smoke / Frame-Only (`ensures true`)** | Clean translation, absence of unsafe unmodeled writes/aliasing, and vacuity-checked satisfiability; postconditions are `ensures true` | Functional behavior of return values or external side effects | **5** | `r/gnops/valopers/proposal`, `r/gov/dao/loader/v0`, `r/tests/vm/curchain_a`, `p/demo/tests/subtests/v0`, `r/tests/vm/test20` |

## Honest Scope Notes on Flagship Packages

- **`p/nt/grc20/v0` (39/39 functions — Tier 1):** Proves `PrivateLedger` type invariants (`totalSupply == total(balances)`, `0 <= bal(k) <= totalSupply`), exact `Transfer`/`Mint`/`Burn`/`Approve`/`SpendAllowance` updates, and non-interference on all untouched accounts. Two helper predicates (`isAlnum` + callback slot `AccountFn`) use `ensures true`.
- **`p/nt/fixed/v0` (62/62 functions — Tier 1):** Proves exact `Dec` constructors (`Zero`/`One`/`Smallest`/`FromUnits`/`FromInt64`/`FromUint64`), sign/ordering algebra (`Sign`/`Cmp`/`Equal`/`Lt`/`Lte`/`Gt`/`Gte`/`Min`/`Max`), rounding/truncation bounds, and 128/256-bit helper framing; bit-level 64-bit limb ops are abstracted via oracle-checked `speclib/std/bits.spec`.
- **`p/nt/accesscontrol/v0` (9/9 functions — Tier 1) & `r/nt/grc20reg/v0` (12/12 functions — Tier 1):** Prove full RBAC role/holder state transitions (`GrantRole`, `RevokeRole`, `HasRole`, `HasAccount`, `validRoleName`) and GRC20 token registry uniqueness + non-interference (`Register`, `Get`, `MustGet`, `Render`).
- **`r/gnoland/coins` (14/14 functions — Tier 2):** Proves `getSortField` exact normalization (`"denom"` or `"balance"`), non-nil query-slice preservation, and re-entrancy safety across `mux` and `r/sys/users`; does **not** prove rendered markdown string contents.
- **`r/sys/namereg/v0` (27/27 items — Tier 1/2 mix):** Proves core registry invariants, `setPaused`/`setRegisterPrice`/`IsReserved` cross-variable frame preservation, `ProposeNewRegisterPrice` floor check (`newPrice >= MinRegisterPrice`), and lookup/registration framing; 7 helpers calling re-entering external packages (`dao`/`susers`/`ufmt`) carry `ensures true` stubs because `dao` holds `setPaused`/`setRegisterPrice` callbacks.
- **`r/gnoland/blog` (25/25 functions — Tier 1/2 mix):** Proves `assertIsAdmin()` (`originCaller() == adminAddr`), `isAdmin`/`assertIsModerator`/`assertIsCommenter` admin-preservation, `assertNotInPause()`, `AdminAddModerator`/`AdminRemoveModerator`/`ModAddCommenter`/`ModDelCommenter` exact `bptree` updates, and re-entrancy safety across all 25 functions; 3 re-entering DAO/blog helpers carry `ensures true` stubs.
- **`p/onbloc/int256/v0` (48/48 functions — Tier 2):** Proves non-nil `z.value`, receiver aliasing (`result == z`), `Sign()`/`Cmp()` range `{-1, 0, 1}`, and memory framing across all 48 methods. Does **not** prove bit-exact 256-bit arithmetic (`uint256` limb operations are abstracted via `speclib/uint256/ops.spec`). The real `Int64()` sign-flip bug on `[2^63, 2^64)` is pinned separately in [examples/annotated/01_int256_int64.gno](../examples/annotated/01_int256_int64.gno).
- **`p/leon/coinsort/v0` (8/8 functions — Tier 1/2 mix) & `p/samcrew/tablesort/v0` (6/6 functions — Tier 1/2 mix):** Prove exact element swaps (`Swap`) and comparison predicates (`Less`) plus `Len()` and framing. Do **not** prove end-to-end sortedness of `sort.Sort` (which is abstracted via `speclib/sort/sort.spec`).

## Reproducing Any Spec & Inspecting Its Clauses

Every sidecar contract lives verbatim under `examples/wave{1..7}/specs/*.spec.gno` and can be inspected directly or re-checked against an unmodified `gnolang/gno` checkout:

```sh
GNOROOT=/path/to/gno gnoprove -config examples/wave7/gnoprove.toml -warm
```
