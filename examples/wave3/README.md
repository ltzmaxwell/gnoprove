# Wave 3: Rules for 10 Upstream `gnolang/gno` Packages

10 packages from `examples/gno.land/{p,r}`, with no source line changed. Each has a rules file
in [`specs/`](./specs/), and [`gnoprove.toml`](./gnoprove.toml) runs them all with `-strict-ai`,
`-vacuity` and `-auto-fold`. [`REPORT.md`](./REPORT.md) is the last measured run.

<!-- wave-status:begin -->
**7 of 10 prove today.** Not proved: `r/sys/names` (`strict_ai_rejected`), `r/sys/txfees` (`failed`), `p/nt/markdown/foreign/v0` (`strict_ai_rejected`).

Why: `failed`: the prover cannot prove a rule; `refused`: gnoprove does not translate part of the code; `strict_ai_rejected`: a rule rests on code nobody proved; `vacuous`: a rule can never apply, so it proves nothing.
<!-- wave-status:end -->

## Scoreboard

The last column says what each rules file promises. The promise is proved only on ✅ rows.

| # | Package | Verdict today | What the rules promise |
| ---: | --- | --- | --- |
| 1 | `r/sys/names` | ❌ `strict_ai_rejected` | **Official namespace-authorization system realm**: one-way admin-only `Enable`, emergency halt `paused` dominating PA and registered-name paths (`isEnabled && isPaused ==> !result`), invalid-input rejection, PA authorization (`addr.String() == namespace ==> result`), non-idempotent GovDAO T1-filtered `ProposeSetPaused`, `resolveCurrentName`, `setPaused`, `Render` |
| 2 | `r/docs/security_patterns` | ✅ `experimental_pass` | **Official Gno.land security-patterns showcase realm**: immediate-caller admin check (`old(callerOf(cur) == admin)`) on `SetMessage` & `TransferAdmin`, `next.IsValid()` guard on `TransferAdmin`, `assertAdmin` frame preservation, sanitized `Render` |
| 3 | `r/sys/txfees` | ❌ `failed` | **Official system transaction-fees bucket realm**: read-only `Banker.GetCoins(cur.Address()).String()` rendering under `acc(Bank(), wildcard)` |
| 4 | `r/demo/draftrealm` | ✅ `experimental_pass` | Exact identity `Render(path) == "draft"` |
| 5 | `p/nt/markdown/foreign/v0` | ❌ `strict_ai_rejected` | **Official `<gno-foreign>` sandbox sanitizer**: exact minimum envelope length (`len(result) >= 33` on `Foreign`, `ForeignWithLabel`, `wrapForeign`), loop termination (`decreases len(prefix) - i`, `decreases 3 - i`, `decreases len(s)`) via zero-edit sidecar loop invariants |
| 6 | `p/mason/md/v0` | ✅ `experimental_pass` | Markdown builder (`New`, `H1`, `H3`, `P`, `Code`, `Im`, `Bullet`, `Link`, `Render`) with exact `len(elements) == old(len(elements)) + 1` and `Link` minimum length `len(text) + len(url) + 4` |
| 7 | `p/nt/nestedpkg/v0` | ✅ `experimental_pass` | **Official namespace-hierarchy access-control library**: `IsCallerSubPath` / `AssertCallerIsSubPath`, `IsCallerParentPath` / `AssertCallerIsParentPath`, `IsSameNamespace` / `AssertIsSameNamespace`, `nsFromPath` |
| 8 | `p/demo/gnorkle/storage/simple/v0` | ✅ `experimental_pass` | Gnorkle oracle bounded ring storage: `NewStorage` (`maxValues >= 1`), `Put` ring bound (`len(s.values) <= s.maxValues`), value-receiver `GetLatest` & `GetHistory` |
| 9 | `p/demo/gnorkle/ingesters/single/v0` | ✅ `experimental_pass` | Gnorkle single-value oracle ingester: `Type`, nil-safe `Ingest` (`i.value == value`), `CommitValue` |
| 10 | `p/demo/gnorkle/message/v0` | ✅ `experimental_pass` | Gnorkle message tokenizer (`ParseFunc`, `ParseID`, `parseFirstToken`) backed by GnoVM-tested `strings.SplitN` non-empty slice bound |

## Product Upgrades Landed in Wave 3

Wave 3 closed five real translator and specification bottlenecks encountered on upstream `gno.land` packages and realms:

1. **Canonical package-name matching for aliased imports (`calls.go`)**: When a realm imports a package under a local alias (e.g. `import susers "gno.land/r/sys/users"` in `r/sys/names`), `calls.go` now resolves aliased calls (`susers.ResolveName`) to the canonical package contract (`users_ResolveName`) matching `opaque.go`'s `classifyCall`.
2. **Loop `decreases` expression translation (`body.go`)**: `ghostStmtInner` now translates `// @ decreases <expr>` clauses through `specStmt` (passing `*` / `_` through verbatim), so loop termination measures like `decreases len(s)` and `decreases len(prefix) - i` lower to `|s|` and `|prefix| - i` instead of failing self-check with undeclared `len` (unlocks `p/nt/markdown/foreign/v0`).
3. **Value-receiver struct slice & map permissions (`specexpr.go`)**: `access` now allows `acc`/`readsAll`/`ownsAll` on a slice or map field read off a struct value (ADT destructor), emitting permissions on the heap slice header / map contents without demanding a nonexistent heap location for the ADT field itself (unlocks `p/demo/gnorkle/storage/simple/v0` `GetLatest`).
4. **Prose-heavy unnamed string-literal axiom budget (`translate.go`)**: When a file's unnamed string literals longer than 48 bytes exceed 256 combined bytes (e.g. wrapped Markdown prose lines in `Render`), `strDecl` emits `ensures |result| == N` without expanding hundreds of unused per-byte sequence axioms, turning `r/docs/security_patterns` from a >3-minute Z3 stall into a 13-second proof while keeping exact bytes for any string named in a contract.
5. **Sibling-scope local alpha-renaming on type conflicts (`types.go`, `decls.go`)**: `buildLocalRenames` uses `go/types` object identity to alpha-rename distinct local `*types.Var` objects that share a Gno name with different Go types in sibling blocks of the same function (unlocks translating `r/demo/profile`).
6. **GnoVM-tested speclib modules (`speclib/gov/proposal.spec`, `speclib/users/resolve.spec`, `speclib/std/slicesplit.spec`)**: Added GovDAO proposal/executor builders and `r/sys/users.ResolveName` + `UserData.Addr`, plus the `sep != "" && n > 0 ==> len(result) >= 1` bound on `strings.SplitN`, all verified against the real GnoVM via `scripts/check-premises.sh`.

---

## How to Reproduce

Set `GNOROOT` to any local checkout of `gnolang/gno` and run:

```sh
# Using Docker (warm Silicon container for fast repeat runs)
GNOROOT=/path/to/gno ./gnoprove \
  -config examples/wave3/gnoprove.toml \
  -warm \
  -report-md examples/wave3/REPORT.md

# Or without Docker (local Silicon + Z3 installed via scripts/get-solver.sh)
GNOROOT=/path/to/gno ./gnoprove \
  -config examples/wave3/gnoprove.toml \
  -local \
  -report-md examples/wave3/REPORT.md
```

---

## Honest Findings & Wave 4 Backlog

Probing additional upstream packages during Wave 3 surfaced three genuine findings/limits for Wave 4:

1. **Real upstream type-confusion panic caught in `r/demo/profile`**: After sibling-scope alpha-renaming unlocked full translation of `r/demo/profile`, Silicon rejected `GetStringField` / `GetIntField` / `GetBoolField`'s unchecked type assertions (`value.(string)`, `value.(int)`, `value.(bool)`) on the shared `fields` AVL tree — `SetIntField` does not validate `field` against `intFields`, so calling `SetIntField(cur, "Bio", 42)` followed by `GetStringField(addr, "Bio", "")` panics at runtime with a type-assertion failure.
2. **Pointer-held `*avl.Tree` set model (`p/demo/gnorkle/agent/v0`)**: `Whitelist.store` is a `*avl.Tree` storing `struct{}{}` sentinel values; `avl/ledger` restricts values to `int` and `avl/map` is intentionally scoped to value `avl.Tree` fields. Adding a dedicated `avl/set` module for `*avl.Tree` membership sets will unlock `p/demo/gnorkle/agent/v0`.
3. **Whole-package multi-file realms (`r/sys/cla`, `r/demo/disperse`, `p/nt/markdown/sanitize/v0`, `p/nt/grc20/v0`)**: Struct-value zero resets on opaque imported types (`signatures = addrset.Set{}` in `r/sys/cla`), loop-carried banker contracts (`r/demo/disperse`), and large 34-function libraries (`p/nt/markdown/sanitize/v0`, `p/nt/grc20/v0`) remain prime Wave 4 targets.
