# What "Verified" Covers Across Waves 1–7 and GnoSwap (Mechanically Audited)

A verification count is only as meaningful as the contracts behind it. Every package tier and function count in this document is derived mechanically by [`scripts/audit_tiers.go`](../scripts/audit_tiers.go) directly from the `.spec.gno` sidecar files and the unmodified target `.gno` packages.

Reproduce every number below locally:

```sh
GNOROOT=/path/to/gno GNOSWAP=/path/to/gnoswap go run scripts/audit_tiers.go -md
```

## What Proves Today

Tiers rate how much a rules file promises. They do not say the promise is proved: this does.

<!-- wave-status:begin -->
**48 of 70 packages prove today (449 Viper methods). The other 22 do not, and nothing on this page claims they do.**

| Wave | Prove today | Do not prove today |
| --- | ---: | --- |
| [Wave 1](../examples/wave1/README.md) | 7 of 10 | `p/nt/ownable/exts/authorizable/v0` (`failed`), `p/moul/once/v0` (`failed`), `r/gnoland/wugnot` (`strict_ai_rejected`) |
| [Wave 2](../examples/wave2/README.md) | 7 of 10 | `p/nt/combinederr/v0` (`strict_ai_rejected`), `p/moul/txlink/v0` (`strict_ai_rejected`), `r/demo/defi/foo20` (`strict_ai_rejected`) |
| [Wave 3](../examples/wave3/README.md) | 8 of 10 | `r/sys/names` (`strict_ai_rejected`), `p/nt/markdown/foreign/v0` (`strict_ai_rejected`) |
| [Wave 4](../examples/wave4/README.md) | 9 of 10 | `p/demo/tests/v0` (`strict_ai_rejected`) |
| [Wave 5](../examples/wave5/README.md) | 8 of 10 | `r/sys/namereg/v0` (`strict_ai_rejected`), `r/tests/vm/tests_foo` (`failed`) |
| [Wave 6](../examples/wave6/README.md) | 4 of 10 | `r/gnoland/blog` (`strict_ai_rejected`), `r/tests/vm/crossrealm_f` (`failed`), `p/nt/grc721/royalty/v0` (`failed`), `p/nt/grc721/metadata/v0` (`failed`), `p/nt/grc721/enumerable/v0` (`failed`), `p/demo/tests/launderattack/v0` (`strict_ai_rejected`) |
| [Wave 7](../examples/wave7/README.md) | 5 of 10 | `p/nt/accesscontrol/v0` (`refused`), `p/samcrew/tablesort/v0` (`refused`), `r/demo/closuretest` (`vacuous`), `r/nt/grc20reg/v0` (`strict_ai_rejected`), `r/gnoland/coins` (`strict_ai_rejected`) |

Why a package does not prove: `failed`: the prover cannot prove a rule; `refused`: gnoprove does not translate part of the code; `strict_ai_rejected`: a rule rests on code nobody proved; `vacuous`: a rule can never apply, so it proves nothing.
<!-- wave-status:end -->

## Exact Count Reconciliation

- **Waves 1–7 (70 unmodified upstream `gnolang/gno` packages at `GNO_COMMIT`):**
  - **671 source `func`/method declarations** across the 70 target packages (`661` explicitly annotated in `examples/wave{1..7}/specs/*.spec.gno`, `10` unannotated helpers checked against package/type invariants and safety).
  - Across the **661 annotated functions** (**1022 `ensures` clauses**): **389 functional**, **191 framing/shape-only**, and **81 `ensures true`**.
- **GnoSwap Mainnet (`gnoswap-labs/gnoswap@bd08145`, 9 Viper+Z3 modules + 2 Lean 4 bit-level files):**
  - **168 source `func`/method declarations** in scope (`162` explicitly annotated in `examples/gnoswap/*.spec.gno`, `6` unannotated helpers/inits checked against realm invariants; `referral/v1.Render` excluded), translating to **170 Viper methods** (including lifted closures / combined `init_genesis`).
  - Across the **162 annotated functions** (**406 `ensures` clauses**): **150 functional**, **12 framing/shape-only**, and **0 `ensures true`**.

## Mechanical Classification Rule

`scripts/audit_tiers.go` classifies every annotated function by inspecting its `// @ ensures` clauses (and `// @ pure` marker):

- **Functional:** marked `// @ pure` or has at least one top-level `ensures` conjunct that is neither `true`, nor purely a permission predicate (`acc`/`reads`/`owns`/`readsAll`/`ownsAll`/`accAll`), nor a standalone shape predicate (`x != nil`, `len(x) >= 0`, `len(x) <= cap(x)`).
- **Framing-Only:** zero functional conjuncts, at least one permission or shape conjunct.
- **`ensures true`:** only `ensures true` (or no `ensures` clauses and not `pure`).

Each package's tier is then assigned mechanically from its function counts (no manual overrides):

| Tier | Mechanical Criterion | Waves 1–7 Count | GnoSwap Count |
| --- | --- | ---: | ---: |
| **Tier 1 — Functional** | ≥ 60% of annotated functions are functional, ≤ 15% are `ensures true`, AND ≥ 50% of total source functions are functional | **34** | **9** |
| **Tier 2 — Mixed / Shape, Bounds & Framing** | Has functional and/or framing specs, but does not meet the Tier 1 functional threshold (or > 15% `ensures true`) | **24** | **0** |
| **Tier 3 — Smoke / `ensures true`** | ≥ 50% of annotated functions are `ensures true` (or 0 functional functions with at least one `ensures true`) | **12** | **0** |

## Honest Scope Notes on Flagship & Mixed Packages

"Proves" below describes the rules file. Packages marked *not proved today* are in the table above.

- **`p/nt/grc20/v0` (35 source / 35 annotated / 39 Viper methods — Tier 1):** Every function that writes a ledger requires and ensures `totalSupply == total(balances)` and `0 <= bal(k) <= totalSupply`, and `NewToken` establishes them (not a type invariant: a ledger is also reached through `Token` and `Teller`); exact balance/supply updates and third-party non-interference on `Transfer`, `TransferFrom` (including allowance decrement, error atomicity, and untouched allowance/balance preservation), `Mint`, `Burn`, `Approve`, and `SpendAllowance`. Two helper/callback declarations (`isAlnum`, `IsCanonicalTeller`) use `ensures true`; `fnTeller` write methods keep the same two facts, and `guardHome` lets only the token's own realm through.
- **`r/gnoland/wugnot` (12 source / 12 annotated — Tier 2):** `Deposit` and `Withdraw` prove exact `gsupply`/`gbal`/`ugnot` conservation; however, `Transfer`, `Approve`, and `TransferFrom` delegate through `Token.CallerTeller()` with `ensures true` stubs (3/12 = 25% `ensures true`), so it is classified Tier 2 rather than Tier 1.
- **`r/demo/defi/foo20` (*not proved today*, 12 source / 12 annotated — Tier 2):** `Mint` and `Burn` prove owner authorization only (`callerOf(cur) == ownerOf(Ownable)`), `TotalSupply`/`BalanceOf`/`Allowance` prove `result >= 0`, and `Transfer`/`Approve`/`TransferFrom`/`Faucet` are `ensures true` (4/12 = 33% `ensures true`). It does **not** prove supply/balance conservation on the wrapper realm itself.
- **`r/nt/grc20reg/v0` (*not proved today*, 11 source / 11 annotated — Tier 2):** `Register`, `Get`, `MustGet`, `validateSlug`, and `isAlphanumeric` prove exact registry uniqueness and non-interference; `Transfer`, `Approve`, and `TransferFrom` are `ensures true` (3/11 = 27%), placing the package in Tier 2.
- **`r/sys/namereg/v0` (*not proved today*, 23 source / 22 annotated — Tier 2):** Proves `setPaused`/`setRegisterPrice`/`IsReserved` cross-variable framing and `ProposeNewRegisterPrice` floor check (`newPrice >= MinRegisterPrice`), while `Register` and `ValidateNymFormat` are framing-only (do not verify name-validation logic) and 7 re-entering DAO/user helpers carry `ensures true`.
- **`r/gnoland/blog` (*not proved today*, 24 source / 24 annotated — Tier 2):** Proves `assertIsAdmin`, `assertNotInPause`, and `AdminAddModerator`/`AdminRemoveModerator`/`ModAddCommenter`/`ModDelCommenter` `bptree` updates alongside 9 framing-only functions and 3 `ensures true` DAO/blog helpers.
- **`p/nt/fixed/v0` (62 source / 62 annotated — Tier 2):** 42 functions prove exact `Dec` constructors, ordering algebra, and rounding bounds, while 17 bit-level/internal helpers carry `ensures true` (27.4% `ensures true`), placing the package in Tier 2.
- **`p/onbloc/int256/v0` (48 source / 48 annotated — Tier 2):** Proves non-nil `z.value`, receiver aliasing (`result == z`), `Sign()`/`Cmp()` range `{-1, 0, 1}`, and memory framing. Does **not** prove bit-exact 256-bit arithmetic (`uint256` limb operations are abstracted via `speclib/uint256/ops.spec`).
- **`p/leon/coinsort/v0` (8 source — Tier 1) & `p/samcrew/tablesort/v0` (*not proved today*, 6 source — Tier 2):** Prove exact `Swap`, `Less`, and `Len` behavior plus framing; neither proves end-to-end sortedness of `sort.Sort` (abstracted via `speclib/sort/sort.spec`).

## Per-Package Mechanical Breakdown

### Waves 1–7 (70 Upstream gnolang/gno Packages)

| Wave | Package | Source Funcs | Annotated | Functional | Framing-Only | `ensures true` | `ensures` Clauses | Mechanical Tier |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | --- |
| wave1 | `p/nt/ownable/v0` | 6 | 6 | 6 | 0 | 0 | 14 | **Tier 1** |
| wave1 | `p/nt/ownable2step/v0` | 8 | 8 | 8 | 0 | 0 | 16 | **Tier 1** |
| wave1 | `p/nt/pausable/v0` | 5 | 5 | 5 | 0 | 0 | 14 | **Tier 1** |
| wave1 | `p/nt/ownable/exts/authorizable/v0` | 10 | 10 | 10 | 0 | 0 | 34 | **Tier 1** |
| wave1 | `p/nt/seqid/v0` | 6 | 4 | 4 | 0 | 0 | 8 | **Tier 1** |
| wave1 | `p/moul/once/v0` | 10 | 10 | 10 | 0 | 0 | 14 | **Tier 1** |
| wave1 | `p/moul/helplink/v0` | 7 | 7 | 6 | 1 | 0 | 11 | **Tier 1** |
| wave1 | `r/demo/counter` | 2 | 2 | 1 | 1 | 0 | 2 | **Tier 2** |
| wave1 | `r/gnoland/home` | 5 | 3 | 3 | 0 | 0 | 5 | **Tier 1** |
| wave1 | `r/gnoland/wugnot` | 12 | 12 | 8 | 1 | 3 | 28 | **Tier 2** |
| wave2 | `p/nt/checkpoint/v0/checkpoint.gno` | 9 | 9 | 4 | 5 | 0 | 14 | **Tier 2** |
| wave2 | `p/nt/combinederr/v0` | 3 | 3 | 3 | 0 | 0 | 7 | **Tier 1** |
| wave2 | `p/moul/txlink/v0` | 9 | 9 | 7 | 2 | 0 | 17 | **Tier 1** |
| wave2 | `p/moul/md/v0` | 32 | 32 | 13 | 19 | 0 | 33 | **Tier 2** |
| wave2 | `p/nt/fqname/v0` | 4 | 4 | 2 | 2 | 0 | 5 | **Tier 2** |
| wave2 | `p/moul/realmpath/v0` | 5 | 5 | 1 | 4 | 0 | 5 | **Tier 2** |
| wave2 | `r/archive/echo` | 1 | 1 | 1 | 0 | 0 | 1 | **Tier 1** |
| wave2 | `r/sys/users/init` | 2 | 2 | 1 | 0 | 1 | 2 | **Tier 3** |
| wave2 | `r/demo/defi/foo20` | 12 | 12 | 7 | 1 | 4 | 18 | **Tier 2** |
| wave2 | `r/gnops/valopers/proposal` | 4 | 4 | 0 | 0 | 4 | 4 | **Tier 3** |
| wave3 | `r/sys/names` | 9 | 9 | 8 | 0 | 1 | 14 | **Tier 1** |
| wave3 | `r/docs/security_patterns` | 6 | 6 | 6 | 0 | 0 | 6 | **Tier 1** |
| wave3 | `r/sys/txfees` | 1 | 1 | 1 | 0 | 0 | 1 | **Tier 1** |
| wave3 | `r/demo/draftrealm` | 1 | 1 | 1 | 0 | 0 | 1 | **Tier 1** |
| wave3 | `p/nt/markdown/foreign/v0` | 8 | 8 | 4 | 2 | 2 | 8 | **Tier 2** |
| wave3 | `p/mason/md/v0` | 9 | 9 | 8 | 1 | 0 | 9 | **Tier 1** |
| wave3 | `p/nt/nestedpkg/v0` | 7 | 7 | 4 | 1 | 2 | 7 | **Tier 2** |
| wave3 | `p/demo/gnorkle/storage/simple/v0` | 4 | 4 | 3 | 1 | 0 | 8 | **Tier 1** |
| wave3 | `p/demo/gnorkle/ingesters/single/v0` | 3 | 3 | 2 | 1 | 0 | 5 | **Tier 1** |
| wave3 | `p/demo/gnorkle/message/v0` | 3 | 3 | 0 | 3 | 0 | 3 | **Tier 2** |
| wave4 | `p/demo/gnorkle/agent/v0` | 5 | 5 | 5 | 0 | 0 | 16 | **Tier 1** |
| wave4 | `r/gov/dao/loader/v0` | 1 | 1 | 0 | 0 | 1 | 1 | **Tier 3** |
| wave4 | `p/sunspirit/md/v0` | 27 | 27 | 2 | 25 | 0 | 28 | **Tier 2** |
| wave4 | `p/nt/testutils/v0` | 7 | 7 | 5 | 0 | 2 | 7 | **Tier 2** |
| wave4 | `p/nt/grc20/v0` | 35 | 35 | 24 | 9 | 2 | 117 | **Tier 1** |
| wave4 | `r/tests/vm/crossrealm_e` | 5 | 5 | 5 | 0 | 0 | 5 | **Tier 1** |
| wave4 | `r/tests/vm/crossrealm_d` | 6 | 6 | 6 | 0 | 0 | 6 | **Tier 1** |
| wave4 | `r/tests/vm/subhost` | 3 | 3 | 1 | 0 | 2 | 3 | **Tier 3** |
| wave4 | `r/tests/vm/subtests` | 6 | 6 | 0 | 1 | 5 | 6 | **Tier 3** |
| wave4 | `p/demo/tests/v0` | 12 | 12 | 6 | 0 | 6 | 14 | **Tier 3** |
| wave5 | `p/onbloc/int256/v0` | 48 | 48 | 28 | 20 | 0 | 51 | **Tier 2** |
| wave5 | `r/sys/namereg/v0` | 23 | 22 | 5 | 10 | 7 | 22 | **Tier 2** |
| wave5 | `r/tests/issue5736_common` | 1 | 1 | 0 | 1 | 0 | 1 | **Tier 2** |
| wave5 | `r/tests/vm/variadic` | 3 | 3 | 0 | 3 | 0 | 3 | **Tier 2** |
| wave5 | `r/tests/vm/persistedcap` | 2 | 2 | 1 | 0 | 1 | 2 | **Tier 3** |
| wave5 | `r/tests/vm/innerowner` | 2 | 2 | 2 | 0 | 0 | 2 | **Tier 1** |
| wave5 | `r/tests/vm/tests_foo` | 2 | 2 | 1 | 0 | 1 | 2 | **Tier 3** |
| wave5 | `p/demo/tests/p_closurecap/v0` | 3 | 3 | 0 | 1 | 2 | 3 | **Tier 3** |
| wave5 | `p/demo/tests/subtests/v0` | 3 | 3 | 0 | 0 | 3 | 3 | **Tier 3** |
| wave5 | `r/tests/vm/curchain_a` | 1 | 1 | 0 | 0 | 1 | 1 | **Tier 3** |
| wave6 | `r/gnoland/blog` | 24 | 24 | 12 | 9 | 3 | 27 | **Tier 2** |
| wave6 | `r/tests/vm/crossrealm_f` | 5 | 5 | 4 | 1 | 0 | 8 | **Tier 1** |
| wave6 | `r/tests/issue5736_bar` | 1 | 1 | 0 | 1 | 0 | 1 | **Tier 2** |
| wave6 | `r/tests/vm/test20` | 1 | 1 | 0 | 0 | 1 | 1 | **Tier 3** |
| wave6 | `p/nt/grc721/royalty/v0` | 18 | 16 | 13 | 3 | 0 | 24 | **Tier 1** |
| wave6 | `p/nt/grc721/metadata/v0` | 13 | 11 | 4 | 7 | 0 | 14 | **Tier 2** |
| wave6 | `p/nt/grc721/enumerable/v0` | 15 | 15 | 9 | 6 | 0 | 26 | **Tier 1** |
| wave6 | `p/leon/coinsort/v0` | 8 | 8 | 5 | 2 | 1 | 14 | **Tier 1** |
| wave6 | `p/moul/mdtable/v0` | 2 | 2 | 2 | 0 | 0 | 3 | **Tier 1** |
| wave6 | `p/demo/tests/launderattack/v0` | 15 | 14 | 12 | 0 | 2 | 15 | **Tier 1** |
| wave7 | `p/nt/fixed/v0` | 62 | 62 | 42 | 3 | 17 | 77 | **Tier 2** |
| wave7 | `p/jeronimoalbi/mdform/v0` | 11 | 11 | 11 | 0 | 0 | 43 | **Tier 1** |
| wave7 | `p/nt/markdown/sanitize/v0` | 34 | 34 | 7 | 24 | 3 | 41 | **Tier 2** |
| wave7 | `p/moul/addrset/v0` | 13 | 13 | 8 | 5 | 0 | 26 | **Tier 1** |
| wave7 | `p/nt/addrset/v0` | 12 | 12 | 8 | 4 | 0 | 24 | **Tier 1** |
| wave7 | `p/nt/accesscontrol/v0` | 9 | 9 | 9 | 0 | 0 | 25 | **Tier 1** |
| wave7 | `p/samcrew/tablesort/v0` | 6 | 6 | 3 | 3 | 0 | 15 | **Tier 2** |
| wave7 | `r/demo/closuretest` | 4 | 4 | 4 | 0 | 0 | 5 | **Tier 1** |
| wave7 | `r/nt/grc20reg/v0` | 11 | 11 | 6 | 2 | 3 | 14 | **Tier 2** |
| wave7 | `r/gnoland/coins` | 9 | 9 | 2 | 6 | 1 | 12 | **Tier 2** |
| **Total** | **70 packages** | **671** | **661** | **389** | **191** | **81** | **1021** | **34 T1 / 24 T2 / 12 T3** |

### GnoSwap Mainnet (Viper+Z3 Sidecars)

4 of these 9 pass with `v0.7.3`: `gov/xgns` (it assumes the rules of `access/v1`, which do not prove), `safe_math`, `sqrt_price_math` and `liquidity_math`. [Why the others stop](../examples/gnoswap/README.md#what-proves-today).

| Group | Package | Source Funcs | Annotated | Functional | Framing-Only | `ensures true` | `ensures` Clauses | Mechanical Tier |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | --- |
| gnoswap | `p/gnoswap/rbac/v1` | 29 | 29 | 29 | 0 | 0 | 87 | **Tier 1** |
| gnoswap | `r/gnoswap/access/v1` | 25 | 25 | 25 | 0 | 0 | 47 | **Tier 1** |
| gnoswap | `r/gnoswap/gov/xgns` | 8 | 8 | 8 | 0 | 0 | 16 | **Tier 1** |
| gnoswap | `r/gnoswap/referral/v1` | 20 | 16 | 11 | 5 | 0 | 30 | **Tier 1** |
| gnoswap | `r/gnoswap/emission` | 49 | 47 | 40 | 7 | 0 | 100 | **Tier 1** |
| gnoswap | `p/gnoswap/gnsmath/v1 (safe_math)` | 11 | 11 | 11 | 0 | 0 | 24 | **Tier 1** |
| gnoswap | `p/gnoswap/gnsmath/v1 (sqrt_price_math)` | 14 | 14 | 14 | 0 | 0 | 42 | **Tier 1** |
| gnoswap | `p/gnoswap/gnsmath/v1 (swap_math)` | 3 | 3 | 3 | 0 | 0 | 22 | **Tier 1** |
| gnoswap | `p/gnoswap/gnsmath/v1 (liquidity_math)` | 9 | 9 | 9 | 0 | 0 | 35 | **Tier 1** |
| **Total** | **9 modules** | **168** | **162** | **150** | **12** | **0** | **403** | **9 T1 / 0 T2 / 0 T3** |

## Reproducing Any Spec & Inspecting Its Clauses

Every sidecar contract lives verbatim under `examples/wave{1..7}/specs/*.spec.gno` and `examples/gnoswap/*.spec.gno`, and can be re-checked against an unmodified `gnolang/gno` checkout:

```sh
GNOROOT=/path/to/gno gnoprove -config examples/wave7/gnoprove.toml -warm
```
