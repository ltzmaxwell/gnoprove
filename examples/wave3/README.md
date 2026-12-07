# Wave 3: Zero-Edit Verification of 10 More Upstream `gno.land` Packages & Realms

This suite formally verifies **10 additional unmodified upstream `gnolang/gno` packages and realms** — **4 realms under `examples/gno.land/r/`** and **6 libraries under `examples/gno.land/p/`**, covering **53 functions** — on the Viper/Silicon verifier under `-strict-ai`, `-vacuity`, and `-auto-fold`.

Combined with [Wave 1](../wave1/README.md) (10 targets, 74 functions) and [Wave 2](../wave2/README.md) (10 targets, 81 functions), the zero-edit upstream verification suites now formally prove **30 unmodified upstream `gno.land` packages and realms (19 `p/` libraries + 11 `r/` realms, 208 functions)** with **zero modifications to `gnolang/gno`**. Every specification lives in a sidecar `.spec.gno` file under [`specs/`](./specs/) and is wired together by [`gnoprove.toml`](./gnoprove.toml).

---

## Live-Verified Scoreboard (`REPORT.md`)

See [`REPORT.md`](./REPORT.md) for the exact markdown report emitted by `gnoprove -config examples/wave3/gnoprove.toml -report-md examples/wave3/REPORT.md`.

| # | Upstream Package / Realm | Corpus | Functions | Overflow | Key Properties Proved (Strict-AI + Non-Vacuous) |
|---|---|---|---:|:---:|---|
| 1 | `r/sys/names` | `r/` | 10 | yes | **Official namespace-authorization system realm**: one-way admin-only `Enable`, emergency halt `paused` dominating PA and registered-name paths (`isEnabled && isPaused ==> !result`), invalid-input rejection, PA authorization (`addr.String() == namespace ==> result`), non-idempotent GovDAO T1-filtered `ProposeSetPaused`, `resolveCurrentName`, `setPaused`, `Render` |
| 2 | `r/docs/security_patterns` | `r/` | 6 | yes | **Official Gno.land security-patterns showcase realm**: immediate-caller admin check (`old(callerOf(cur) == admin)`) on `SetMessage` & `TransferAdmin`, `next.IsValid()` guard on `TransferAdmin`, `assertAdmin` frame preservation, sanitized `Render` |
| 3 | `r/sys/txfees` | `r/` | 1 | yes | **Official system transaction-fees bucket realm**: read-only `Banker.GetCoins(cur.Address()).String()` rendering under `acc(Bank(), wildcard)` |
| 4 | `r/demo/draftrealm` | `r/` | 1 | yes | Exact identity `Render(path) == "draft"` |
| 5 | `p/nt/markdown/foreign/v0` | `p/` | 9 | — | **Official `<gno-foreign>` sandbox sanitizer**: exact minimum envelope length (`len(result) >= 33` on `Foreign`, `ForeignWithLabel`, `wrapForeign`), loop termination (`decreases len(prefix) - i`, `decreases 3 - i`, `decreases len(s)`) via zero-edit sidecar loop invariants |
| 6 | `p/mason/md/v0` | `p/` | 9 | — | Markdown builder (`New`, `H1`, `H3`, `P`, `Code`, `Im`, `Bullet`, `Link`, `Render`) with exact `len(elements) == old(len(elements)) + 1` and `Link` minimum length `len(text) + len(url) + 4` |
| 7 | `p/nt/nestedpkg/v0` | `p/` | 7 | yes | **Official namespace-hierarchy access-control library**: `IsCallerSubPath` / `AssertCallerIsSubPath`, `IsCallerParentPath` / `AssertCallerIsParentPath`, `IsSameNamespace` / `AssertIsSameNamespace`, `nsFromPath` |
| 8 | `p/demo/gnorkle/storage/simple/v0` | `p/` | 4 | — | Gnorkle oracle bounded ring storage: `NewStorage` (`maxValues >= 1`), `Put` ring bound (`len(s.values) <= s.maxValues`), value-receiver `GetLatest` & `GetHistory` |
| 9 | `p/demo/gnorkle/ingesters/single/v0` | `p/` | 3 | yes | Gnorkle single-value oracle ingester: `Type`, nil-safe `Ingest` (`i.value == value`), `CommitValue` |
| 10 | `p/demo/gnorkle/message/v0` | `p/` | 3 | yes | Gnorkle message tokenizer (`ParseFunc`, `ParseID`, `parseFirstToken`) backed by GnoVM-tested `strings.SplitN` non-empty slice bound |

**Wave 3 Total:** 10/10 targets (`4 r/` + `6 p/`), **53 functions verified**, **0 findings**, **0 vacuous contracts**, **0 dead bodies**.
**Waves 1 + 2 + 3 Combined:** 30/30 targets (`19 p/` + `11 r/`), **208 functions verified**, **0 findings**.

---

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
