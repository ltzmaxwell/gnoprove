# Wave 5 — Zero-Edit Formal Verification of 10 More Upstream `gnolang/gno` Packages & Realms (50 Cumulative)

Wave 5 extends zero-edit sidecar formal verification to **10 additional unique unmodified upstream `gnolang/gno` packages & realms** (**3 `p/` libraries + 7 `r/` realms**, **94 functions/items**), pushing cumulative coverage across Waves 1–5 to **50 unique unmodified upstream packages & realms (413 verified functions, 0 findings)**.

Wave 5 is highlighted by **100% full-package verification of two major production targets**:
- **`gno.land/p/onbloc/int256/v0` (all 48 functions)** — complete 256-bit signed integer arithmetic, bitwise, comparison, conversion, and in-place aliasing contracts (`Add`, `Sub`, `Mul`, `Div`, `Quo`, `Rem`, `Mod`, `DivE`, `ModE`, `AddDelta`, `AddDeltaOverflow`, `Sign`, `Abs`, `String`, `FromDecimal`, etc.) over `uint256.Uint`.
- **`gno.land/r/sys/namereg/v0` (all 27 functions, init routines & lifted closures)** — the official Gno.land Open Nym Tier username registry realm (`Register`, `ValidateNymFormat`, `IsReserved`, `Canonicalize`, `Render`, `RenderLatestUsersWidget`, governance executors `ProposeNewName`, `ProposeDeleteUser`, `ProposeNewRegisterPrice`, `NewSetPausedExecutor`, and genesis `init` / `init_3`).

Every target is checked verbatim against unmodified upstream `$GNOROOT` sources under Silicon with `-strict-ai`, `-vacuity`, and `-auto-fold`.

## Wave 5 Scoreboard

| # | Target | Kind | Functions | Verdict | Key Properties Proved |
| ---: | --- | :---: | ---: | :---: | --- |
| 1 | `p/onbloc/int256/v0` | `p/` | 48 | ✅ `verified` | Full 48-function signed 256-bit integer library (`arithmetic`, `bitwise`, `comparison`, `conversion`, `int256`): non-nil `value` invariants, receiver aliasing (`z.Add(z, y)`, `z.Sub(z, x)`), `Sign() ∈ {-1,0,1}`, `Cmp() ∈ {-1,0,1}`, `Abs()`, `String()` non-empty |
| 2 | `r/sys/namereg/v0` | `r/` | 27 | ✅ `verified` | Full official Open Nym Tier username registry realm: `Register` EOA + payment + `ValidateNymFormat` + `fifo.List` append, `Render` (`realmpath.Parse`), `RenderLatestUsersWidget` indexed string-FIFO bounds, `setPaused`, `setRegisterPrice`, governance proposal builders & lifted closures, genesis `init`/`init_3` |
| 3 | `r/tests/issue5736_common` | `r/` | 1 | ✅ `verified` | Cross-realm `uint256.Zero().Lsh(x, n)` non-nil preservation (`uint256/ops`) |
| 4 | `r/tests/vm/variadic` | `r/` | 3 | ✅ `verified` | Variadic parameter forwarding (`Sum`, `Format`, `CallVariadic`) |
| 5 | `r/tests/vm/persistedcap` | `r/` | 2 | ✅ `verified` | Persisted closure capture across realm calls (`MakeAndStore`, `Invoke`) |
| 6 | `r/tests/vm/innerowner` | `r/` | 2 | ✅ `verified` | Inner object realm ownership & mutation (`Create`, `Update`) |
| 7 | `r/tests/vm/tests_foo` | `r/` | 2 | ✅ `verified` | `FooStringer.String()` exact length (`len(fs.FieldA) + 14`) and crossing `AddFooStringer` |
| 8 | `p/demo/tests/p_closurecap/v0` | `p/` | 5 | ✅ `verified` | Borrow-realm closure capture (`Outer`, `(*Inner).loop`, `MakeCounter` + 2 lifted closures) |
| 9 | `p/demo/tests/subtests/v0` | `p/` | 3 | ✅ `verified` | Callback execution and realm frame inspection (`Exec`, `GetCurrentRealm`, `GetPreviousRealm`) |
| 10 | `r/tests/vm/curchain_a` | `r/` | 1 | ✅ `verified` | Cross-realm `cur` chain forwarding (`A` → `curchain_b.B`) |

**Wave 5 Total:** **10/10 targets verified (3 `p/` + 7 `r/`), 94 functions/items, 0 findings.**

## Cumulative Scoreboard (Waves 1–5)

| Wave | Targets | `p/` Libraries | `r/` Realms | Functions Verified | Findings |
| --- | ---: | ---: | ---: | ---: | ---: |
| Wave 1 (`examples/wave1`) | 10 | 7 | 3 | 74 | 0 |
| Wave 2 (`examples/wave2`) | 10 | 6 | 4 | 81 | 0 |
| Wave 3 (`examples/wave3`) | 10 | 6 | 4 | 53 | 0 |
| Wave 4 (`examples/wave4`) | 10 | 5 | 5 | 111 | 0 |
| **Wave 5 (`examples/wave5`)** | **10** | **3** | **7** | **94** | **0** |
| **Cumulative Total** | **50** | **27** | **23** | **413** | **0** |

## Wave 5 Product & Speclib Upgrades

1. **Multi-file package `foreignObjKey` identity fix (`opaque.go`, `translate.go`, `decls.go`, `nopanic.go`, `stubflag.go`):** Because each file in a multi-file package gets its own `checkTypes` `*types.Package`, keying `opaqueReach`'s `own` map (as well as `nopanicObjs`, `stubObjs`, `stubWrites`) by `*types.Func` pointer identity caused every cross-file call inside a multi-file package to be falsely classified as `(a sibling stub)`, injecting spurious `slot_reentry()` + full opaque havoc across every cross-file call. Keying by `foreignObjKey(obj)` eliminates the entire class of false re-entry havocs (cutting `p/onbloc/int256/v0`'s Viper output from 3,294 lines to 1,364 lines and verifying all 48 functions cleanly).
2. **Local-slice `for each` inside loop invariants (`spec.go`):** Propagated `inBody` through `sugarEnv` so `e.collType` resolves local variables declared before a loop (e.g., `for each k, x in entries:` inside `RenderLatestUsersWidget`'s loop invariant).
3. **Package-level slice header bounds (`specexpr.go`):** `acc(s)` / `ownsAll(s)` / `readsAll(s, f)` on a package-level slice variable (`glob_<name>()` / `globals().glob_<name>`) now emits `slice_off >= 0 && 0 <= slice_len && slice_len <= slice_cap`, matching struct slice fields and slice parameters (since `slice_off` cannot be named in Gno).
4. **Immutable global slice-header soundness theorem (`reentrancy.go`):** `immutableSliceHeader` avoids spuriously re-aiming the 4 slice-header cells (`slice_{arr,off,len,cap}`) of an unexported, never-written, never-addressed package-level slice (`glob_<name>()`, when `!pkgRefused`) across re-entering calls, while continuing to havoc backing-array elements whenever reachable/exposed.
5. **5 new GnoVM-oracle-verified speclib modules (46 total) + `users/resolve` extension:**
   - `speclib/uint256/ops.spec` + `oracle/uint256_ops/` (27 operational `uint256.Uint` contracts: `Zero`, `NewUint`, `FromDecimal`, `Set`, `SetUint64`, `Clear`, `Add`, `Sub`, `Mul`, `Div`, `DivMod`, `AddOverflow`, `SubOverflow`, `Neg`, `Not`, `And`, `Or`, `Xor`, `Rsh`, `Lsh`, `IsZero`, `Eq`, `Gt`, `Cmp`, `Uint64`, `BitLen`, `Dec`)
   - `speclib/fifo/strlist.spec` + `oracle/fifo/` (typed string-entry `*fifo.List` model: `StrList`, `listSize`, `New`, `Append`, `Size`, `Entries`)
   - `speclib/regexp/match.spec` + `oracle/regexp/` (`Compile`, `MustCompile`, `MatchString`, `String`)
   - `speclib/realmpath/parse.spec` + `oracle/realmpath/` (`realmpath.Parse` non-nil `Request` + readable `Path`/`Realm`)
   - `speclib/chain/origsend.spec` + `oracle/origsend/` (`unsafe.OriginSend` + `(chain.Coins).AmountOf` for realms not importing `chain/banker`)
   - `speclib/users/resolve.spec` + `oracle/users/`: added `ResolveAddress`, `Canonicalize`, `UserData.Name`, `RegisterUser`, `RegisterUserIgnoreCanonical`

## Reproducing

```sh
GNOROOT=/path/to/gno gnoprove -config examples/wave5/gnoprove.toml -warm -report-md examples/wave5/REPORT.md
gnoprove -warm-stop
```

## Wave 6 Backlog (Honest Limits Surfaced During Wave 5)

- **`p/nt/markdown/sanitize/v0` (34 functions):** Translates 100% cleanly under `-strict-ai` and passes all 63 contract-satisfiability probes, but stalls >8 minutes in Silicon due to 88 nested byte-by-byte string-scanning loops.
- **`r/tests/vm/crossrealm_f` (5 functions):** Translates 100% cleanly, and `NewEntry`/`Add`/`Len` verify, but `Remove`/`Get` range over `[]*Entry` with quantified field permissions (`for each k, x in entries: reads(x.Key, 1/2)`); Silicon's QP solver needs an explicit `viewRef(entries)[i]` trigger grounding step for `e := aloc(...)` element reads.
- **`p/moul/fifo/v0` (11 functions):** Singly-linked list (`node.next`) requires recursive list-segment predicates with body `unfold`/`fold` annotations (cannot be verified zero-edit).
- **`r/demo/profile` (11 functions):** Real upstream type-assertion hazard — `SetStringField`/`SetIntField`/`SetBoolField` share one `*avl.Tree` keyspace without field-name validation while `Get*Field` perform unchecked type assertions (`value.(string)`, `value.(int)`, `value.(bool)`).
- **`r/demo/closuretest` (4 functions):** Mutates a package-level slice inside a lifted closure; needs element-permission forwarding to lifted closures.
