# Wave 5: Rules for 10 Upstream `gnolang/gno` Packages

10 packages from `examples/gno.land/{p,r}`, with no source line changed. Each has a rules file
in [`specs/`](./specs/), and [`gnoprove.toml`](./gnoprove.toml) runs them all with `-strict-ai`,
`-vacuity` and `-auto-fold`. [`REPORT.md`](./REPORT.md) is the last measured run.

<!-- wave-status:begin -->
**7 of 10 prove today.** Not proved: `r/sys/namereg/v0` (`strict_ai_rejected`), `r/tests/issue5736_common` (`failed`), `r/tests/vm/tests_foo` (`failed`).

Why: `failed`: the prover cannot prove a rule; `refused`: gnoprove does not translate part of the code; `strict_ai_rejected`: a rule rests on code nobody proved; `vacuous`: a rule can never apply, so it proves nothing.
<!-- wave-status:end -->

## Scoreboard

The last column says what each rules file promises. The promise is proved only on ✅ rows.

| # | Package | Verdict today | What the rules promise |
| ---: | --- | --- | --- |
| 1 | `p/onbloc/int256/v0` | ✅ `experimental_pass` | Full 48-function signed 256-bit integer library (`arithmetic`, `bitwise`, `comparison`, `conversion`, `int256`): non-nil `value` invariants, receiver aliasing (`z.Add(z, y)`, `z.Sub(z, x)`), `Sign() ∈ {-1,0,1}`, `Cmp() ∈ {-1,0,1}`, `Abs()`, `String()` non-empty |
| 2 | `r/sys/namereg/v0` | ❌ `strict_ai_rejected` | Full official Open Nym Tier username registry realm: `Register` EOA + payment + `ValidateNymFormat` + `fifo.List` append, `Render` (`realmpath.Parse`), `RenderLatestUsersWidget` indexed string-FIFO bounds, `setPaused`, `setRegisterPrice`, governance proposal builders & lifted closures, genesis `init`/`init_3` |
| 3 | `r/tests/issue5736_common` | ❌ `failed` | Cross-realm `uint256.Zero().Lsh(x, n)` non-nil preservation (`uint256/ops`) |
| 4 | `r/tests/vm/variadic` | ✅ `experimental_pass` | Variadic parameter forwarding (`Sum`, `Format`, `CallVariadic`) |
| 5 | `r/tests/vm/persistedcap` | ✅ `experimental_pass` | Persisted closure capture across realm calls (`MakeAndStore`, `Invoke`) |
| 6 | `r/tests/vm/innerowner` | ✅ `experimental_pass` | Inner object realm ownership & mutation (`Create`, `Update`) |
| 7 | `r/tests/vm/tests_foo` | ❌ `failed` | `FooStringer.String()` exact length (`len(fs.FieldA) + 14`) and crossing `AddFooStringer` |
| 8 | `p/demo/tests/p_closurecap/v0` | ✅ `experimental_pass` | Borrow-realm closure capture (`Outer`, `(*Inner).loop`, `MakeCounter` + 2 lifted closures) |
| 9 | `p/demo/tests/subtests/v0` | ✅ `experimental_pass` | Callback execution and realm frame inspection (`Exec`, `GetCurrentRealm`, `GetPreviousRealm`) |
| 10 | `r/tests/vm/curchain_a` | ✅ `experimental_pass` | Cross-realm `cur` chain forwarding (`A` → `curchain_b.B`) |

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
