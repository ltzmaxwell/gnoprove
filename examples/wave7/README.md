# Wave 7: Rules for 10 Upstream `gnolang/gno` Packages

10 packages from `examples/gno.land/{p,r}`, with no source line changed. Each has a rules file
in [`specs/`](./specs/), and [`gnoprove.toml`](./gnoprove.toml) runs them all with `-strict-ai`,
`-vacuity` and `-auto-fold`. [`REPORT.md`](./REPORT.md) is the last measured run.

<!-- wave-status:begin -->
**5 of 10 prove today.** Not proved: `p/nt/accesscontrol/v0` (`refused`), `p/samcrew/tablesort/v0` (`refused`), `r/demo/closuretest` (`vacuous`), `r/nt/grc20reg/v0` (`strict_ai_rejected`), `r/gnoland/coins` (`strict_ai_rejected`).

Why: `failed`: the prover cannot prove a rule; `refused`: gnoprove does not translate part of the code; `strict_ai_rejected`: a rule rests on code nobody proved; `vacuous`: a rule can never apply, so it proves nothing.
<!-- wave-status:end -->

## Scoreboard

The last column says what each rules file promises. The promise is proved only on ✅ rows.

| # | Package | Verdict today | What the rules promise |
| ---: | --- | --- | --- |
| 1 | `p/nt/fixed/v0` | ✅ `experimental_pass` | Exact `Dec` constructors (`Zero`/`One`/`Smallest`/`FromUnits`/`FromInt64`/`FromUint64`), sign/ordering algebra (`Sign`/`Cmp`/`Equal`/`Lt`/`Lte`/`Gt`/`Gte`/`Min`/`Max`), arithmetic/rounding bounds & 128/256-bit helpers |
| 2 | `p/jeronimoalbi/mdform/v0` | ✅ `experimental_pass` | `formatAttribute` length lower bound, `assertEvenAttributes` parity, `assertIsValidAttribute` non-empty allowlist, `New` exact attr/field counts, `Input`/`Radio`/`Checkbox`/`Textarea`/`Select` receiver aliasing + exact field append, `String` envelope length `>= 23` |
| 3 | `p/nt/markdown/sanitize/v0` | ✅ `experimental_pass` | Safe-URL scheme classification (`IsSafeURL`/`SanitizeURL`), HTML/Markdown stripping & escaping bounds, scanner progress & slice safety across 1,761 LOC |
| 4 | `p/moul/addrset/v0` | ✅ `experimental_pass` | Exact AVL address-set semantics (`Add`/`Remove`/`Has`/`Size`/`List`/`IterateByOffset`/`ReverseIterateByOffset` + `ReadonlySet` delegation, 13 named + 4 closures) |
| 5 | `p/nt/addrset/v0` | ✅ `experimental_pass` | Exact B+Tree address-set semantics (`Add`/`Remove`/`Has`/`Size`/`List`/`IterateByOffset`/`ReverseIterateByOffset` + `ReadonlySet` delegation, 12 named + 4 closures) |
| 6 | `p/nt/accesscontrol/v0` | ❌ `refused` | Full RBAC authorization state machine (`NewRole`/`NewRoles`, `HasAccount`/`AddAccount`/`RemoveAccount`, `GetRole`/`HasRole`/`GrantRole`/`RevokeRole`, `validRoleName`) with dual-structure framing |
| 7 | `p/samcrew/tablesort/v0` | ❌ `refused` | Exact `rowSorter.{Len,Less,Swap}` (`Less` asc/desc `colIndex` comparison, `Swap` transposition) + `SortRows`/`buildHeader`/`Render` framing (`sort.Sort` abstracted via `sort/sort`) |
| 8 | `r/demo/closuretest` | ❌ `vacuous` | Captured-variable closure & global state framing (`init`, `Step`, `Record`, `GetState`, `Render`, 4 named + 2 closures) |
| 9 | `r/nt/grc20reg/v0` | ❌ `strict_ai_rejected` | Official GRC20 registry: `Register` unique-key insertion + non-interference, `Get`/`MustGet` exact lookup, `Render` typed token iteration (11 named + 1 closure) |
| 10 | `r/gnoland/coins` | ❌ `strict_ai_rejected` | Official coin balance explorer realm: `getSortField` exact `"denom"`/`"balance"` normalization, `init`/`Render`/`renderBalances`/`renderSortLink` framing & re-entrancy preservation across `mux` and `r/sys/users` (9 named + 5 closures) |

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
