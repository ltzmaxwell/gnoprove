# Changelog

All notable changes to `gnoprove` are documented here.

## v0.7.3 (2026-12-24)

**Upgrade from v0.7.2 or earlier.** Those versions can print `verified` for a call the VM always stops, when a library (`/p/`) function writes its own package's variables, or an object of another realm.

### Security / Soundness
- **A library that writes its own fixed state (`FP-56`):** a `/p/` package's variables are fixed once it is deployed, and the VM panics on a write. Many such writes were not seen, for example `get().V = 2` with `get` returning a package variable, a realm that keeps a library's pointer in a local and hands it back, or a caller's function that the library runs. The call was proved, unless the function promised `nopanic`. One scan now follows everything the call may run and refuses what it cannot follow ([docs/false-proofs.md](docs/false-proofs.md)).
- **What another realm may write:** the check on a library object handed to another realm now uses the same scan. It also sees a write made through an embedded field, a callback, or an object the realm builds around it, and it asks nothing where the VM lets a library method write its own object.
- **Another realm's object held inside mine (`FP-57`):** a library method runs as the owner of the object it is called on, and the VM panics when it writes an object of another realm held inside. `pair.Set()` on my pair, holding another realm's box, was proved: the check depended on what else the file used, and passed when the contents could not be read. It is now asked for each kind of object the method may write, and fails when the contents cannot be read. An invariant or `requires` that gives access to them may be needed.
- **A missing package in a package variable:** an import that cannot be found is now reported when only a package variable's initial value uses it.
- **Certificate invalidation notice (per `SECURITY.md`):** a `PROVED` or `PARTIAL` certificate issued by `v0.7.0`, `v0.7.1` or `v0.7.2` is **void** if the package, or a package it imports, calls a `/p/` function or method that may write one of these: a variable of a `/p/` package, or something it holds; or an object that may belong to another realm, held inside the receiver or an argument. If unsure, treat it as void and re-check with `v0.7.3`. The `v0.7.2` and `v0.7.1` notices below still hold, and certificates from `v0.6.2` or earlier stay void, all of them.

### Changed
- **Some code the VM allows may now fail:** a library method that writes an object held inside its receiver needs to know who owns that object. Give access to it in an `invariant` or `requires`.
- **Fewer false refusals:** some library functions that only read were taken as writing fixed state. `r/aib/ibc/core/app.gno` now proves, so 3 of the 7 gno-realms targets do; GnoSwap stays at 4 of 9.

## v0.7.2 (2026-12-24)

**Upgrade from v0.7.1 or earlier.** Those versions can print `verified` for a false contract when a package uses one name for two things, or when a rule compares floats.

### Security / Soundness
- **Two things with one name (`FP-49`..`FP-52`):** a package invariant was read as being about a parameter of the same name; a rule in a body could read the constant, function or other block's variable of that name; and code after a block could read the block's variable instead of the package constant it had hidden. Each name is now looked up where it stands, or refused ([docs/false-proofs.md](docs/false-proofs.md)).
- **A local taken for another file's variable (`FP-54`):** when one file of a package is checked on its own, `total := 5` could change the package's `total` declared in another file.
- **A leak through a `var` (`FP-55`):** a tree returned through a local `var held any = tree`, in a package that also has a type `held`, was not seen to leave the realm, so an invariant about it was still proved.
- **Floats in rules (`FP-53`):** `x == x` on a float is false for a NaN, but a rule took it as true inside a closure, under `any(x)`, or when the float hid a parameter of another type.
- **Certificate invalidation notice (per `SECURITY.md`):** a `PROVED` or `PARTIAL` certificate issued by `v0.7.0` or `v0.7.1` is **void** if the package, or a package it imports, uses one name for two things (a local, parameter, named result, function, type, constant or package variable), or has a rule with `==` or `!=` on a float or on an interface that may hold one. If unsure, treat it as void and re-check with `v0.7.2`. The `v0.7.1` notice below still holds, and certificates from `v0.6.2` or earlier stay void, all of them.

### Changed
- **New refusals:** a program that gives `true`, `false` or `nil` its own meaning; a rule whose name could mean two things (rename the local); and `==` in a rule on something whose type is unknown.

### Fixed
- **Closures that reuse a name:** a closure holding another closure whose parameter has a captured variable's name stopped with `INTERNAL`; it is now checked.
- **One `var` name, two types:** `var x int` in one block and `var x string` in another were refused; both are now checked.
- **GitHub Action from a checkout (`uses: ./`):** it stopped before running gnoprove, at the Z3 cache key and again at the source build. A pull request that touches the Action now runs it.

## v0.7.1 (2026-12-22)

**Upgrade from v0.7.0 or earlier.** Those versions can print `verified` for a false contract when the code reuses the name of a built-in.

### Security / Soundness
- **A reused name read as the built-in (`FP-48`):** Gno lets a parameter, named result, method receiver or loop variable be called `panic`, `print`, `cross`, `cap` and so on. The translator went by the spelling: after a call to a parameter named `panic` every promise held, and what a function named `print` wrote was lost. A local variable hiding one of the package's own functions was misread the same way. Names are now looked up, not compared ([docs/false-proofs.md](docs/false-proofs.md)).
- **Certificate invalidation notice (per `SECURITY.md`):** a `PROVED` or `PARTIAL` certificate issued by `v0.7.0` is **void** if the package, or a package it imports, gives a built-in's name to a parameter, named result, receiver or loop variable, declares its own `clear`, or has a local variable named like one of its own functions. If unsure, treat it as void and re-check with `v0.7.1`. Certificates from `v0.6.2` or earlier stay void, all of them.

### Changed
- **Two new refusals:** a call to a name that cannot be looked up, which is every name in a `_test.gno` or `_filetest.gno` file; and a contract that uses `nil`, `true` or `false` where the program declares its own.
- **Every pull request is proved, not only translated:** the golden cases, every case in `fp/LIST` and the 70 upstream packages run on each one; a nightly run proves them all from an empty cache and fails when it did no work.
- **Every untested assumption is on a list:** 751 that nobody has explained are in `oracle/UNTESTED`; a new one fails the build. The check translates only, so it takes minutes instead of hours.
- **`-oracle -fuzz` runs past an allowed panic:** without `nopanic` a panic breaks no promise, but it used to end the test, so later samples never ran. A test whose every sample panicked now fails with `no sample returned`.
- **Releases test themselves:** each archive is checked and started on its own platform, and the GitHub Action is run from the tag.

## v0.7.0 (2026-12-22)

**Upgrade from v0.6.2 or earlier, and re-check every certificate.** Those versions print `verified` for contracts the real Gno VM breaks. Run on `v0.6.2`, three false claims from `fp/LIST` still pass: `byte_rune_one_type`, `append_any_skips_box` and `wrapped_realm_invariant`.

### Security / Soundness
- **47 classes of wrong proof closed since `v0.6.2` (`FP-01`..`FP-47`):** each has its cause, fix and pinning test in [docs/false-proofs.md](docs/false-proofs.md). A few (`FP-09`, `FP-10`) were in code written after `v0.6.2`; the rest were not re-run on it one by one. They cover calls that come back in, aliases, evaluation order, realm writes, type invariants, shadowed built-in names, vacuity probes, and the verdict, cache and certificate code itself.
- **One type, two spellings (`FP-47`):** `byte`/`uint8`, `rune`/`int32` and `any`/`interface{}` are one type in Gno but got two type tags when held in an interface, so `any((*byte)(nil)) != any((*uint8)(nil))` was proved. The tag now follows the type, at any depth.
- **Shipped `speclib/` contracts corrected** where they disagreed with the VM or left out what a call writes (`avl`, `bptree`, `chain`, `coinsort`, `grc20`, `std`, `uint256`).
- **Certificate invalidation notice (per `SECURITY.md`):** the fixes reach the verdict, vacuity and `-recheck` code, so **every** `PROVED` and `PARTIAL` certificate issued by `v0.6.2` or earlier, or by an untagged build before this release, is **void**. Re-check and re-issue with `v0.7.0` (`gnoprove -recheck` / `gnoprove -cert`).

### Changed
- **22 of the 70 upstream packages are no longer claimed as verified.** Earlier releases said all 70 were; re-run on this code, 48 prove. [README.md](README.md#rules-for-70-upstream-gnolanggno-packages) names the 22 and why each stops. The tiers rate what a rules file promises, not whether it is proved.
- **Forget by default:** after any call that may come back into the package, everything an outside caller could change is forgotten. Some specifications that verified before now fail and need a stronger contract.
- **`p/nt/grc20/v0` rules restated:** keeping the books straight is now a rule on each function that writes a ledger, not a rule on the type; a caller must hand over a ledger whose books are straight. New: `guardHome` lets in only the home realm or its sub-realms.
- **Three needless forgets removed:** `ufmt.Sprintf` of plain values, a method that only reads plain fields of its receiver, and a leak in a later statement of straight-line code no longer make an earlier fact forgotten (`TestReceiverLeakOrder`; [docs/language.md](docs/language.md)).
- **Graded verdicts:** a passing run says `proved` only inside the checked core with no open assumption, and `conditional` otherwise, assumptions first ([docs/vm-core.md](docs/vm-core.md)).

- **GnoSwap and IBC claims withdrawn:** 3 of the 9 GnoSwap Viper targets and 2 of the 7 `gno-realms` targets prove on this code; earlier releases said all did. Each page now has a *What Proves Today* table, both `verify.sh` scripts run every target instead of stopping at the first failure, and the kits in `examples/pilot-prs/` are on hold.
- **`pausable` and `escrow` templates:** their types are now unexported. The old rule ("the owner is never empty") was false for a zero value made in another package.

### Added
- **One wrong-proof list, re-run:** `scripts/ci.sh prover` re-proves every case in `fp/LIST` and `scripts/ci.sh oracle` runs its VM tests; `docs/false-proofs.md` shows the same rows, open ones included (`TestFalseProofListInLedger`).
- **Wave results are measured, not written by hand:** `scripts/ci.sh waves` re-proves the 70 packages against `examples/wave*/REPORT.md`, and `scripts/wave_status.py` writes the pass counts every page quotes; `check-readme.sh` fails if one differs.
- **Emitted-Viper soundness checker (`soundcheck.go`)** and a VM test suite for the core rules (`oracle/vmcore`).
- **Faster local runs:** native warm provers, prover slots (`GNOPROVE_SLOTS`) and `-prefetch`.

## v0.6.2 (2026-12-15)

### Fixed
- **Map `domain(m)` false positive under `-strict-ai` (`spec.go`):** Restricted `rawAssumeKwRe` so Viper's built-in map `domain(m)` expression in translated loop invariants is no longer misclassified as a raw `domain Name { ... }` declaration (unblocking `-strict-ai` on map-heavy packages such as `p/gnoswap/rbac/v1`; pinned by `TestR2UncheckedAssumptionsOnPremises/map_domain_expr_not_raw_domain`).

### Added
- **Advisory external pilot PR kits (`examples/pilot-prs/`):** Self-contained, zero-edit, SHA256-verified advisory GitHub Actions pilot kits for `gnoswap-labs/gnoswap` (`p/gnoswap/rbac/v1`, 30/30 functions under `-verify -vacuity -strict-ai`) and `allinbits/gno-realms` (4 unfiltered IBC v2 & governance targets, 45 source / 47 Viper methods under `-verify -vacuity`).
- **Standard CI runner speed & memory baseline (`scripts/bench-ci.sh`, `.github/workflows/ci-benchmark.yml`):** Measures cold wall-clock verification time and true Docker container cgroup peak RAM on `ubuntu-24.04` across flagship inline, upstream `gnolang/gno`, GnoSwap, and AIB IBC targets.

## v0.6.1 (2026-12-15)

### Security / Soundness
- **Anchored backend verdict parsing (`P0-1`):** Backend success now requires exit status 0 and an anchored final summary line across all call sites; spoofed function/file names containing `"successfully"` no longer pass verification.
- **Implicit VM calls & `revive()` (`P0-2`):** Treated all non-realm interface dispatch (including `error.Error()` and `print`/`println` `String()`/`Error()`) as dynamic opaque calls (refused under `nopanic`) and refused `revive()` by name.
- **Assumed sibling havoc (`P0-3`):** Assumed same-package sibling calls now run the full sibling opaque/dynamic forget (including never-reassigned global pointers, aliases, and transitive callers).
- **Escaping function literals & type-invariant holders (`P0-4`, `P0-5`, `R1`):** Escaping function literals owe the full package invariant (and init-time literals under invariants are refused); type-invariant holder search covers `any` and every non-realm interface reachable from wrapper types.
- **Raw Viper assumptions & bodiless promises (`P0-6`, `R2`):** Emitted Viper is scanned so every raw `assume`/`inhale`/`axiom`/`domain`, bodiless `function`/`method` with `ensures`, `goto`, or raw assignment is recorded on `PREMISES`, caps certificates at `PARTIAL`, and is rejected by `-strict-ai`.
- **Unattached sidecar clauses, filtered runs & Lean manifests (`P0-7`, `P0-8`, `P0-9`, `R3`):** Unattached `// @` clauses in `-spec` files return a parse error; filtered runs (`-func`, `-safety`, `-gate`, `-realms`) report filtered scope across text, JSON, and certificates; `-lean-manifest` claims are labelled `"claimed in Lean, not checked"` and remain on `PREMISES`.
- **Assumed-stub vacuity, `-strict-ai` `-speclib` & `-recheck` hardening (`P0-10`, `P0-11`, `R4`, `P0-small`):** `-vacuity` probes every bodiless `assume` contract for satisfiability; `-strict-ai` scans loader-resolved user `-speclib` files (including symlinks); `-cert -safety` reports `PARTIAL`; `-gate` never prints `"verified"`; `-recheck` exits non-zero on non-passing verdicts and verifies `-spec` and `package.speclibHash` content.
- **Re-entry `let`-bound quantifiers & refused ghost callers (`f2ca410`):** Expanded `(let qN == (...) in ...)` in `heldTerms` (`reentrancy.go`) so re-entry havocs never emit unbound binders, and failed callers of refused ghost declarations cleanly.
- **Certificate invalidation notice (per `SECURITY.md`):** Certificates issued prior to `v0.6.1` (`ba4a50e` and earlier) are **void** if the certified package uses non-realm interfaces / `print` / `println` / `revive()`, assumed siblings, escaping function literals under package invariants, type invariants on interface-reachable wrappers, raw Viper blocks, `-lean-manifest`, `-func`/`-safety`/`-gate`, or `-spec`/`-speclib` — or if any function/file name contained `"successfully"`. Re-check and re-issue with `v0.6.1` (`gnoprove -recheck` / `gnoprove -cert`).

### Added
- **Written trust statement & security policy (`docs/trust.md`, `SECURITY.md`):** Documents all 12 trust boundaries with CLI/certificate indicators and AST-verified Go test links (`TestP41TrustDocLinksExist`), plus wrong-proof reporting, advisory, version-bump, and void-certificate rules.
- **One verdict core & stability boundary (`verdict.go`, `docs/stability.md`):** Unified text, JSON, SARIF, cert, `-realms`, and exit codes on `verdictRecord`; split all 69 flags + `cmd/gnoprove-mcp` into *core* vs *experimental* (experimental paths cannot print `"verified"` or `"PROVED"`); unified `-report` onto `translatePackageDo` with 4-way CLI/`-report`/`-incremental`/LSP agreement tests.
- **Differential wrong-proof hunter (`scripts/hunt.sh`, `testdata/hunt-seeds/`, `.github/workflows/hunt-nightly.yml`):** Automated GnoVM-vs-Silicon differential fuzzing seeded with 26 permanent soundness reproducers plus surviving-mutant promise reporting in `-mutate`.
- **Specification ergonomics:** Multi-argument `owns(a, b)` / `reads(a, b, q)` / `ownsAll` / `readsAll`, whole-struct `owns(*p)` / `reads(*p)`, `preserves` sugar, and sidecar-first docs (`examples/wave1/specs/ownable.spec.gno`).
- **Wave 7 upstream corpus suite (`examples/wave7/`):** 10 additional unmodified upstream `examples/gno.land/{p,r}` packages & realms verified via zero-edit `-spec` sidecars (cumulative **70 packages & realms**: `661` annotated / `670` source functions / `698` Viper methods — audited into `33` Tier 1, `25` Tier 2, `12` Tier 3 suites in `docs/wave-tiers.md`).
- **14 new GnoVM-oracle-verified speclib modules** (**62 total**), all tested on the real GnoVM via `scripts/check-premises.sh`.
- **Multi-file package mutation testing (`-mutate <pkgdir>`):** Supports package directories, `-mutate-file` filtering, `bool_literal` mutations, surviving-mutant promise reporting, and per-function Markdown kill-rate tables (experimental).
- **Selective per-function verification (`-func`), solver profiler (`-profile`), and `Seq[Int]` string counterexamples:** Scopes verification & vacuity probes to selected methods while clearly marking output filtered; decodes string/address counterexamples.
- **Parametric entry rules (`// @ rule <name>: <expr>`):** Package-level rules enforced automatically on every exported entry point (inline or `-spec`).
- **Compositional contract export (`-emit-spec`, `gnoprove.toml` `export_spec` + `depends_on`):** Topological multi-target checking in `gnoprove.toml` (experimental).
- **Zero-spec static security & DoS scanner (`gnoprove -scan`, experimental):** No-Docker advisory heuristic scanner (CLI, JSON, SARIF 2.1.0).
- **JSON-RPC 2.0 Language Server (`gnoprove -lsp`, experimental) + `editors/vscode/`:** Live advisory diagnostics, hover docs, and CodeLenses.
- **Upstream `gnolang/gno` master compatibility workflow** (`.github/workflows/upstream-compat.yml`, now allowing unpinned `GNOROOT` via `ALLOW_UPSTREAM_GNO=1`).

### Improved
- Wired all 26 `scripts/check-*.sh` and both `examples/*/verify.sh` into `scripts/ci.sh` (`TestP33EveryScriptInCI`), upgraded `scripts/check-readme.sh` to re-derive every numeric claim in `README.md`, `docs/details.md`, and `docs/wave-tiers.md` (`TestP34CheckReadmeDetectsDrift`), and fixed `examples/aib-ibc/verify.sh` (7/7 on HEAD with `-verify -vacuity` and pinned `AIB_COMMIT`), `examples/aib-ibc/README.md`, `docs/guide.md`, and `scripts/check-quickstart.sh`.
- Fixed `filetests/score.go` `mapBack` verdict parsing (refreshing `oracle/FILETESTS` to `159 of 159 scored, 0 disagree`) and `opaque.go` `wideFields` colliding-`v` refusal (`check-faults.sh`: 549/549 files clean).
- Trimmed `docs/` into concise references (`docs/design.md`, `docs/specs.md`) and hardened warm Silicon container teardown/retry (`warm.go`).

## v0.6.0 (2026-12-08)

### Added
- **Automated spec mutation-strength testing (`gnoprove -mutate`)**: injects single-site security bugs (`rel_boundary`, `arith_op`, `cond_polarity`, `drop_guard`, `drop_assign`) and reports kill rate & surviving mutants (`-mutate-limit`, `-mutate-dry-run`, `-only`, `-output-json`, `-report-md`).
- **Wave 6 upstream corpus suite** (`examples/wave6/`): 10 additional unmodified upstream `gnolang/gno` packages & realms verified via sidecar specs (cumulative **60 / 152** packages, **511** functions).
- **Honest proof-depth tier breakdown** (`docs/wave-tiers.md`, `README.md`): explicitly classifies all 60 Wave packages into Tier 1 (24 functional/conservation/access-control), Tier 2 (31 nil-safety/bounds/framing), and Tier 3 (5 frame-only smoke suites).
- **Deepened flagship specs**: exact element swap + permutation framing & comparison on `p/leon/coinsort/v0`; `originCaller() == adminAddr` & pause/admin preservation on `r/gnoland/blog`; cross-variable preservation on `r/sys/namereg/v0`.
- **2 new GnoVM-oracle-tested speclib modules** (`grc721/core`, `sort/sort`; **48 total**).
- **Permanent soundness regression suites**: `must_reject_test.go` (13 false-promise Gno semantics probes + 6 controls, live-verified on Silicon) and `wave_soundness_test.go` (7 adversarial Wave 1–6 mutants rejected live on Silicon).
- **Build-tag test gates** (`-tags corpus`, `-tags prover`) so plain `go vet ./... && go test ./...` passes on a fresh clone without Docker (`go test -short ./...` in ~33s).

### Fixed & Refactored
- Tidied `go.mod` / `go.sum` so `go vet ./...` and `go test ./...` succeed cleanly on a fresh checkout.
- Skipped `testdata/opq/p` in `gnoFiles()` so dereferenced copies never walk intentionally broken fixtures into `TestProbesAreWellFormed` or `TestGolden`.
- Eliminated all Viper type-checker permission warnings on built-in and struct slice view helpers (`viewInt`, `viewBool`, `viewStr`, `viewRef`, `view<Struct>`) by using `wildcard` on header fields.
- Synced `Version` in `version.go` with `v0.6.0-dev` and `debug.ReadBuildInfo()` VCS/module metadata.
- Registered alpha-renamed sibling-scope locals (`localRename`) in `opaque.go` (`recordLocalTypes`), dropping corpus refusals on `typeutil.gno` (204 → 156) and `uassert.gno` (48 → 46).
- Split `calls.go` (5.3k lines) into 4 files (`calls.go`, `calls_target.go`, `calls_stubs.go`, `calls_reach.go`), split `globals.go` (4.2k lines) into 3 files (`globals.go`, `globals_invariants.go`, `globals_trees.go`), and renamed 23 task-numbered test files (`t*_test.go`, `c*_test.go`) to descriptive names.

## v0.5.0 (2026-12-08)

### Added
- **Waves 1–5 upstream verification suites** (`examples/wave1/`–`examples/wave5/`): 50 unmodified upstream `gnolang/gno` packages & realms verified via zero-edit sidecar `.spec.gno` files under `-strict-ai -vacuity -auto-fold`, including full `p/nt/grc20/v0` (39/39), `p/onbloc/int256/v0` (48/48), and `r/sys/namereg/v0` (27/27).
- **Whole Lean 4 mechanizations** (`examples/lean-spike/`) with zero `sorry`s checked in CI: Gno interrealm PR #6495 (31 theorems), PR #6580 (39 theorems), and PR #6062 `OriginSend` banker lifetime (10 theorems).
- **GnoVM-oracle-tested speclib expansion** to 46 modules (`chain/runtime`, `chain/subpath`, `chain/origsend`, `avl/set`, `bech32/bech32`, `seqid/seqid`, `uint256/ops`, `fifo/strlist`, `regexp/match`, `realmpath/parse`, `grc20/reg`, `ownable/assert`, and more).
- Sidecar `-spec` support for `// @ use`, `/*@ ... @*/` ghost blocks, `// @ slot`, loop invariants/decreases, and `gnoprove.toml` multi-target configuration.

## v0.4.3 (2026-12-06)

### Added
- Native no-Docker Silicon runner (`-local`) + `get-solver.sh` + `gnoprove -doctor` environment diagnostics.
- `speclib/math/defi.spec` backed 1-to-1 by `examples/lean-spike/GnoMath.lean`.
- Automatic root-cause triage categories, step-by-step counterexample traces, and `-report-md` PR summary output wired into `action.yml`.

## v0.2.1 (2026-12-05)

### Added
- Multi-platform release workflow (`.github/workflows/release.yml`) with SHA-256 checksums and `go install` quickstart.
- AI-driven zero-edit realm verification workflow (`docs/ai-workflow.md`, `examples/ai-workflow/grant_vesting/`), `-strict-ai`, `-audit`, `-init`, `-init-spec`, SARIF 2.1.0 output, and reusable GitHub Action.

## v0.2.0 (2026-12-04)

### Added
- Verified hardened `gno.land/r/demo/defi/foo20` GRC20 realm with proof certificate, GnoVM premise oracles, vacuity probes, and dual Silicon/Carbon backend support.
