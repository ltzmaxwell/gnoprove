# Wave 7 — Zero-Edit Formal Verification of 10 More Upstream `gnolang/gno` Packages & Realms (70 Cumulative)

Wave 7 extends zero-edit sidecar formal verification to **10 additional unique unmodified upstream `gnolang/gno` packages & realms** (**7 `p/` libraries + 3 `r/` realms**, **187 verified functions**), pushing cumulative coverage across Waves 1–7 to **70 unique unmodified upstream packages & realms (698 verified functions, 0 findings)**.

Wave 7 clears two of the hardest items from the Wave 6 backlog (**`p/nt/accesscontrol/v0`** RBAC and **`r/nt/grc20reg/v0`** GRC20 registry) and adds flagship core Gno.land packages & realms:
- **`gno.land/p/nt/fixed/v0` (62 functions, 822 LOC)** — official fixed-point decimal math library (`Dec` constructors, sign/predicate/ordering algebra, rounding/truncation, 128/256-bit helpers via oracle-checked `std/bits`).
- **`gno.land/p/nt/markdown/sanitize/v0` (34 functions, 1,761 LOC)** — official Gno-Flavored Markdown & HTML sanitizer (`Sanitize`, `Strip*`, `SanitizeURL`, `IsSafeURL`, tag/attribute/entity scanners).
- **`gno.land/r/gnoland/coins` (14 functions: 9 named + 5 closures)** — official core Gno.land coin balance explorer realm (`init`, `Render`, `renderBalances`, `renderSortLink`, `getSortField` exact `"denom"`/`"balance"` normalization, `mux` route handlers & re-entering `r/sys/users` calls).
- **`gno.land/r/nt/grc20reg/v0` (12 functions: 11 named + 1 closure)** — official GRC20 token registry realm (`Register` unique-key insertion + non-interference, `Get`/`MustGet`, `Render` typed token iteration).
- **`gno.land/p/nt/accesscontrol/v0` (9 functions, 305 LOC)** — official role-based access control library (`Roles`/`Role` dual-tree holder/user indexing, `GrantRole`, `RevokeRole`, `HasRole`, `HasAccount`, `validRoleName`).
- **Both upstream `addrset` implementations (`p/moul/addrset/v0` AVL & `p/nt/addrset/v0` B+Tree, 33 functions total)** plus **`p/jeronimoalbi/mdform/v0` (11 functions)**, **`p/samcrew/tablesort/v0` (6 functions)**, and **`r/demo/closuretest` (6 functions)**.

Every target is checked verbatim against unmodified upstream `$GNOROOT` sources under Silicon with `-strict-ai`, `-vacuity`, and `-auto-fold`.

## Wave 7 Scoreboard

| # | Target | Kind | Tier | Functions | Verdict | Key Properties Proved |
| ---: | --- | :---: | :---: | ---: | :---: | --- |
| 1 | `p/nt/fixed/v0` | `p/` | Tier 1 | 62 | ✅ `verified` | Exact `Dec` constructors (`Zero`/`One`/`Smallest`/`FromUnits`/`FromInt64`/`FromUint64`), sign/ordering algebra (`Sign`/`Cmp`/`Equal`/`Lt`/`Lte`/`Gt`/`Gte`/`Min`/`Max`), arithmetic/rounding bounds & 128/256-bit helpers |
| 2 | `p/jeronimoalbi/mdform/v0` | `p/` | Tier 1 | 11 | ✅ `verified` | `formatAttribute` length lower bound, `assertEvenAttributes` parity, `assertIsValidAttribute` non-empty allowlist, `New` exact attr/field counts, `Input`/`Radio`/`Checkbox`/`Textarea`/`Select` receiver aliasing + exact field append, `String` envelope length `>= 23` |
| 3 | `p/nt/markdown/sanitize/v0` | `p/` | Tier 1 | 34 | ✅ `verified` | Safe-URL scheme classification (`IsSafeURL`/`SanitizeURL`), HTML/Markdown stripping & escaping bounds, scanner progress & slice safety across 1,761 LOC |
| 4 | `p/moul/addrset/v0` | `p/` | Tier 1 | 17 | ✅ `verified` | Exact AVL address-set semantics (`Add`/`Remove`/`Has`/`Size`/`List`/`IterateByOffset`/`ReverseIterateByOffset` + `ReadonlySet` delegation, 13 named + 4 closures) |
| 5 | `p/nt/addrset/v0` | `p/` | Tier 1 | 16 | ✅ `verified` | Exact B+Tree address-set semantics (`Add`/`Remove`/`Has`/`Size`/`List`/`IterateByOffset`/`ReverseIterateByOffset` + `ReadonlySet` delegation, 12 named + 4 closures) |
| 6 | `p/nt/accesscontrol/v0` | `p/` | Tier 1 | 9 | ✅ `verified` | Full RBAC authorization state machine (`NewRole`/`NewRoles`, `HasAccount`/`AddAccount`/`RemoveAccount`, `GetRole`/`HasRole`/`GrantRole`/`RevokeRole`, `validRoleName`) with dual-structure framing |
| 7 | `p/samcrew/tablesort/v0` | `p/` | Tier 1/2 | 6 | ✅ `verified` | Exact `rowSorter.{Len,Less,Swap}` (`Less` asc/desc `colIndex` comparison, `Swap` transposition) + `SortRows`/`buildHeader`/`Render` framing (`sort.Sort` abstracted via `sort/sort`) |
| 8 | `r/demo/closuretest` | `r/` | Tier 2 | 6 | ✅ `verified` | Captured-variable closure & global state framing (`init`, `Step`, `Record`, `GetState`, `Render`, 4 named + 2 closures) |
| 9 | `r/nt/grc20reg/v0` | `r/` | Tier 1 | 12 | ✅ `verified` | Official GRC20 registry: `Register` unique-key insertion + non-interference, `Get`/`MustGet` exact lookup, `Render` typed token iteration (11 named + 1 closure) |
| 10 | `r/gnoland/coins` | `r/` | Tier 2 | 14 | ✅ `verified` | Official coin balance explorer realm: `getSortField` exact `"denom"`/`"balance"` normalization, `init`/`Render`/`renderBalances`/`renderSortLink` framing & re-entrancy preservation across `mux` and `r/sys/users` (9 named + 5 closures) |

**Wave 7 Total:** **10/10 targets verified (7 `p/` + 3 `r/`), 187 functions/items, 0 findings.**

## Cumulative Scoreboard (Waves 1–7)

| Wave | Targets | `p/` Libraries | `r/` Realms | Functions Verified | Findings |
| --- | ---: | ---: | ---: | ---: | ---: |
| Wave 1 (`examples/wave1`) | 10 | 7 | 3 | 74 | 0 |
| Wave 2 (`examples/wave2`) | 10 | 6 | 4 | 81 | 0 |
| Wave 3 (`examples/wave3`) | 10 | 6 | 4 | 53 | 0 |
| Wave 4 (`examples/wave4`) | 10 | 5 | 5 | 111 | 0 |
| Wave 5 (`examples/wave5`) | 10 | 3 | 7 | 94 | 0 |
| Wave 6 (`examples/wave6`) | 10 | 6 | 4 | 98 | 0 |
| **Wave 7 (`examples/wave7`)** | **10** | **7** | **3** | **187** | **0** |
| **Cumulative Total** | **70** | **40** | **30** | **698** | **0** |

## Mutation Testing Spot-Check (`gnoprove -mutate`)

- **`r/demo/closuretest/closuretest.gno` (Tier 2):** 8 mutants evaluated — **5 killed, 3 survived (62.5% kill rate)**, 0 refused, 0 timed out. All 5 structural/assignment/rendering mutations (`drop_assign` on `stepper`/`history`/`accumulator`/`append`, `Render` concatenation) were killed; the 3 survivors (`count += step` arithmetic inside the lifted closure and `len(history) < maxLen` vs `<= maxLen`) honestly reflect that `closuretest.spec.gno` is a Tier 2 framing spec rather than a full functional spec of closure-internal arithmetic.

## Wave 7 Product & Speclib Upgrades

1. **Named array lengths (`encoding.go`, `decls.go`, `stmt.go`, `globals.go`):** `arrayLenOfExpr` resolves named array types (`type u256 [4]uint64`) so sequence length invariants emit on receivers, parameters, results, and locals.
2. **Sound auto loop invariants (`stmt.go`):** `forAutoInvariants` preserves read-only slice/field bounds and permissions across unannotated loops where safe.
3. **Confined unexported read-only basic-slice globals (`globalias.go`, `translate.go`, `globals.go`):** Unexported, freshly initialized, never-written, non-escaping basic-slice globals (`var formAttributes = []string{...}`) no longer trigger false aliasing refusals against slice parameters; exported or leaking globals remain refused.
4. **Shadowed captured local cell allocation (`body.go`, `assign.go`, `stmt.go`, `decls.go`, `prelude.go`, `translate.go`):** Distinct mutated captured variables with the same name in sibling branches each allocate a fresh cell (`cellAllocObj`).
5. **Slice type-assertion tags, indexed `accAll`, and predicate slice bounds (`slices.go`, `specexpr.go`, `spec.go`, `ghostdecl.go`):** Slice literals/allocations inhale their `typeOf` tag for `v.([]T)` assertions; `accAll` supports `v.([]T)`, `s[i]`, and `m[k]` via `let`-bound triggers (never wrapping `globals()`); `accAll` inside ghost predicates emits slice header bounds (`slice_off >= 0 && 0 <= slice_len <= slice_cap`).
6. **Range-loop snapshot & outer range-var typing (`stmt.go`, `specexpr.go`, `autofold.go`):** Range loops over struct-field slices with explicit invariants tie their snapshot temp/length back to the field unless the body reassigns it; `localGoType` resolves enclosing `RangeStmt` variables; `applyAutoFold` unfolds/folds quantified loop-element predicates around range bodies.
7. **Init-only unexported global re-entry soundness & nested-slice wide forget (`reentrancy.go`, `globals.go`, `calls_reach.go`):** `isInitOnlyGlobal` avoids falsely havocking unexported, unaddressed globals written exclusively in `init()` (such as `router` in `r/gnoland/coins`) when zero functions are refused; `elemReach` forgets nested slices (`[][]T`, `map[K][]T`) type-wide with `perm()` (matching T331's nested-pointer forget); `specexpr.go` resolves `boxedStruct` locals (`table.Rows` → `table_c.mdtable_Table_Rows`) in loop invariants; `pkgFuncNamed` + `fitDecl` support sibling-file package functions passed as callbacks in frame/invariant mode.
8. **Warm Silicon crash auto-recovery (`warm.go`):** Waits for Docker `--rm` teardown before container restart and retries once on mid-session JVM EOF/reset during multi-target `-config -warm` runs.
9. **14 new GnoVM-oracle-verified speclib modules (62 total):**
   - `bptree/set`, `chain/banker_slice`, `coinsort/sort`, `ctg/convert`, `fqname/parse`, `grc20/teller`, `md/mason`, `mdtable/table`, `mux/router`, `rotree/readonly`, `std/bits`, `std/html`, `std/markdown`, `strings/scan` — plus expanded oracle-checked contracts in `avl/set`, `neturl/values`, `std/strconv`, and `users/resolve`.

## Bonus Audit Finding Confirmed During Wave 7

- **`r/demo/profile` (`GetStringField` / `GetIntField` / `GetBoolField`):** Silicon independently caught the real upstream type-confusion panic (`Assert might fail: typeOf(value) == -3 / -2 / -1`): `SetStringField`/`SetIntField`/`SetBoolField` write arbitrary `field` names into one shared `fields` `*avl.Tree` without validating against `stringFields`/`intFields`/`boolFields`, so calling `SetStringField(cur, "Age", "x")` causes `GetIntField(addr, "Age", 0)` and `Render(":u/" + addr)` to panic on `value.(int)`.

## Reproducing

```sh
GNOROOT=/path/to/gno gnoprove -config examples/wave7/gnoprove.toml -warm -report-md examples/wave7/REPORT.md
gnoprove -warm-stop
```
