# gnoprove — plan to industry grade

- **Written:** 2026-12-14, against `main` at `ba4a50e`.
- **Source:** [reviews/2026-12-13-project-review.md](../reviews/2026-12-13-project-review.md)
  (verdict: request changes). Finding ids below (A1–A7, B1–B6, C) are its ids.
- **Failing cases:** [reviews/2026-12-13-repros/](../reviews/2026-12-13-repros/).
- `reviews/` is kept out of git on this machine (`.git/info/exclude`), so a
  fresh worktree or clone does not have it: read both from
  `/Users/maxwell/workbench/gemini_gno/gnoprove/reviews/`.
- **Goal:** when the tool prints "verified", a stranger can rely on it, and
  can check for themselves what it rests on.

A **wrong proof** here means: the tool prints "verified" (or PROVED, or exit
0) while the real Gno VM breaks the promise that was "proved".

## Rules for whoever executes this

1. Read `AGENTS.md` first; its rules bind every task here.
2. **Red first.** Before fixing a case, reproduce it and write a test that
   fails for the right reason. A case you cannot reproduce is reported, not
   "fixed".
3. **Fix the class, not the case.** Each task names its class; grep for the
   other members and list the ones you found in the commit body.
4. **Refuse rather than guess.** If the honest model is not small, emit a
   refusal that names the construct. A refusal is an acceptable fix; a
   wrong translation is not.
5. **No new feature, flag, example or output format** until phase 1 exits.
6. One prover at a time. Never rebuild over a binary a run is using.
7. One commit per task, on a branch `harden/<task-id>`; `go vet ./... &&
   go test ./...` green before each commit; commit body at most 8 lines.
   No push, no PR, no post. Never weaken or delete an existing test to get
   green; if a golden `.vpr` changes, say in the commit body what changed
   in what is proved.
8. After each task, tick its box here and add one line under "Log".
9. Stop and report (do not work around) if: a fix needs a design choice
   this plan does not make, a task's red test cannot be made to fail, or
   the full test run goes red in a way the task did not cause.

## Setup

```sh
# The tests need gno at the pinned commit; the surrounding checkout is not.
PIN=$HOME/.cache/gnoprove/gno-pin
[ -d "$PIN" ] || git -C .. worktree add "$PIN" "$(cat GNO_COMMIT)"
export GNOROOT=$PIN
go vet ./... && go test ./...          # ~3 min, no Docker; must be green
go build -o /tmp/gp-work .             # build a named binary; never reuse ./gnoprove
/tmp/gp-work -verify -vacuity -no-cache -o /tmp/out-<case>.vpr <file.gno>   # needs Docker
```

VM check for a case: copy it into a folder with a `gnomod.toml` whose module
is under `gno.land/r/...`, add a `_test.gno`, and run `gno test` built from
`$PIN` (`reviews/2026-12-13-repros/vm1/` is a worked one).

## Phase 0 — no known wrong proof

Order matters: P0-1 first, because every later result is read through it.

| Done | Id | Finding | Case (under `reviews/2026-12-13-repros/`) | Today | Fix (class) | Exit |
|---|---|---|---|---|---|---|
| [x] | P0-1 | B1 | `plumbing/a/a.gno` | "verified 1 functions", exit 0 | One function decides success from the backend's exit status and final summary line, never from a substring of text that can quote user names. All nine sites call it: `main.go:871`, `cache.go:224`, `cert.go:272`, `incremental.go:395,481,768`, `vacuity.go:523`, `nopanic.go:1921`, `report.go:204`. | Case fails, exit ≠ 0; a test greps that no other `Contains(…"successfully")` is left |
| [x] | P0-2 | A2, A3 | `lang/cb2`, `lang/cb3`, `lang/pr1`, `lang/pr2` | "verified 2 functions" | A call the VM makes on its own is a call: `print`/`println` arguments (their `String()`/`Error()`), and `error.Error()` (`calls.go:25-37`, `calls_stubs.go:~70` — `obj.Pkg()` is nil for `error`). Hunt the class: `panic(v)` printing, `ufmt`, string conversion of a named type, `==` on interface values, map keys, `range` over a user type. | All four fail or are refused; the list of other members checked is in the commit |
| [x] | P0-3 | A1 | `m1/` (run `m1/a.gno`), VM in `vm1/` | "verified 1 functions"; VM 0 → 7 | After a same-package call whose callee has an `assume` contract, forget everything a call to an unassumed sibling forgets, including what a never-reassigned global pointer reaches (`calls_reach.go:1531`, `havocGlobals` in `reentrancy.go`). | `Outer` fails; the m6/m7 shapes (no assume; same file) still fail |
| [x] | P0-4 | A4 | `lang/e2`, VM in `lang/vm/e2` | "verified 4 functions"; VM −1 | A function literal that leaves the package (returned, stored, passed out) owes the realm invariant like an exported function (`reentrancy.go:1535-1546`). | `Read` fails or the literal is refused |
| [x] | P0-5 | A5 | `lang/i8`, VM in `lang/vm/i8` | verifies | The search for who can hold a value with a type invariant looks through `any` and interfaces (`globals_invariants.go:1344,1487`). Not re-run by the reviewer: reproduce first. | Case fails or is refused |
| [x] | P0-6 | A6, A7 | `lang/g2`, `plumbing/p5` | verified, no PREMISES line; cert "nothing assumed" | Every `raw` line that can add an assumption (`assume`, `inhale`, `axiom`, `domain`, anywhere in the line) is printed on PREMISES and reaches `verdictOf` in `cert.go` (`spec.go:859-875`). | PREMISES names both; cert no longer says "nothing assumed" |
| [x] | P0-7 | B2 | `plumbing/h/h.gno` + `plumbing/hs/h4.spec.gno` | "verified 2 functions", contract dropped | A sidecar `// @` clause that attaches to no function is an error, not silence (`sidecarspec.go` `collectRawSpecAbove`). | h1–h4 each either attach or error; `hgood` still verifies |
| [x] | P0-8 | B3 | `plumbing/b/b.gno` with `-func Good -output-json` | `"verdict":"verified"` while `Bad` is false | Any filtered run (`-func`, `-safety`, `-gate`) says so in every output: text, JSON, cert. The JSON gets a `scope` field; the text line says "verified N of M functions (filtered)". | JSON and text both show the filter |
| [x] | P0-9 | B4 | `plumbing/lean/` | stub relabelled "proved in Lean 4" | A Lean manifest is a premise until Lean has actually been run on it; label "claimed in Lean, not checked" and keep it on PREMISES and in the cert (`lean.go:205-281`). | Fake manifest no longer removes a premise |
| [x] | P0-10 | B5 | `plumbing/c3/c.gno` | proves anything, both probes pass | Add a probe: each `assume` contract alone must be satisfiable (`vacuity.go:279-310`); `-strict-ai` also scans `-speclib` modules (`strictai.go`). | `ensures false` stub is reported as unsatisfiable |
| [x] | P0-11 | B6 | `plumbing/e/e.gno` with `-cert -safety`; `-recheck` | "PROVED … nothing assumed" | `-cert -safety` says contracts were not checked; `-gate` does not print "verified"; `-recheck` exits non-zero on FAILED and honours `-spec`. | Three tests, one per wording |

**Phase exit:** every case above fails or is refused; each has a test in
`must_reject_test.go` (or a `-tags prover` test where it needs the backend);
`go test ./...` and `go test -tags prover ./...` green; `sh run.sh` matches
`run.want` or the diff is explained line by line.

## Phase 1 — a machine that hunts wrong proofs

- [x] P1-1 **Harness.** `scripts/hunt.sh <roots>`: for every function the tool
  reports verified, restate its promise as a VM test (`-oracle` /
  `oraclegen.go` already does this), run it under `gno test` with random
  inputs, and record any promise the VM breaks. Output: one line per hit,
  exit ≠ 0 on any hit.
- [x] P1-2 **Broken copies.** For the same functions run `-mutate`; a broken
  body that still verifies is listed with its promise. This is a report,
  not a failure: it measures how much each promise says.
- [x] P1-3 **Seed with the past.** Every case in `reviews/*-repros/` and every
  earlier soundness fix becomes a hunt input, so the harness is known to
  catch what reviews caught. A harness that misses a known case is not done.
- [x] P1-4 **Schedule.** A nightly workflow over `testdata/`, `examples/`,
  and both corpus halves (`p/` and `r/`), one prover at a time; results
  filed as an artifact with the commit they ran at.

**Phase exit:** the harness finds all phase-0 cases on `ba4a50e` and none on
the phase-0 tip; one full run over all four roots with zero hits. (Two weeks
of clean nightly runs and a blinded review are the owner's gate, not the
executor's.)

## Phase 2 — one trusted core

- [x] P2-1 **One verdict record.** Text, JSON, SARIF, cert and exit code are
  all printed from one struct: functions seen, functions checked, filter,
  premises, probes run, backend status. No output path computes its own.
- [x] P2-2 **Split the surface.** `docs/stability.md` lists every flag as
  *core* (translate, verify, vacuity, cert, recheck, spec, speclib) or
  *experimental* (LSP, MCP, scan, Lean, per-function cache, SARIF, mutate,
  oracle, init). Experimental paths cannot print "verified" or "PROVED".
- [x] P2-3 **Two ways in.** A test pins that the CLI, `-report`, the
  incremental path and the LSP produce the same verdict for the same input.

**Phase exit:** `go test` pins the split; the review's B table cannot recur
because there is one place a verdict is made.

Owner decision (not the executor's): which of the two copies of this repo
is the real one.

## Phase 3 — claims that reproduce themselves

- [x] P3-1 `examples/aib-ibc/verify.sh` runs on HEAD (`-verify` needs
  `-vacuity`), pins its outside source by commit hash and checks it, and
  takes paths from arguments, not one machine's layout.
- [x] P3-2 aib-ibc claims match what is proved: `emit.gno` is labelled as
  resting on the assumed contract of `assertProxyRealm`; the headline
  claims that survive broken copies (RetireClient not retiring, AddRelayer
  removing, whitelist check deleted, `IsCurrent` guard deleted, RegisterApp
  activating untrusted callers) get real effect promises or are withdrawn.
- [x] P3-3 Every `examples/*/verify.sh` and every `scripts/check-*.sh` runs
  in `scripts/ci.sh`. Fix the ones red today: `check-coverage.sh` (261 vs
  263), `docs/wave-tiers.md:19` (403 vs 406), `README.md:161`.
- [x] P3-4 Each README number is produced by a script and names its corpus;
  `check-readme.sh` fails when a number and its script disagree.

**Phase exit:** `sh scripts/ci.sh` green from a clean clone plus Docker.

## Phase 4 — written trust statement

- [x] P4-1 `docs/trust.md`: every thing the model takes on trust (integer
  width, floats, bit operations, gas, storage, whether a function finishes,
  sibling files, library contracts, the backend, the Docker image), each
  with the test that pins it and the output line that shows it.
- [x] P4-2 `SECURITY.md`: how a wrong proof is reported and handled —
  advisory, version bump, and which earlier certificates are void.

**Phase exit:** each line of `docs/trust.md` links to a test that exists.

## Phase 5 — outside proof (owner, not executor)

Tagged releases with a changelog; one or two pilot teams running it in
their own CI; one paid outside audit of the core; speed and memory measured
on a normal CI machine. Starts when phases 0–3 have exited.

## Log

One line per finished task: date, task id, commit, what changed in what is
proved.

- 2026-12-14, P0-1, harden/P0-1: backend success now requires exit 0 and an anchored final summary line across all 10 call sites (spoofed names like `successfully` fail).
- 2026-12-14, P0-2, harden/P0-2: treat all non-realm interface calls (error, stdlib, unnamed) and print/println String()/Error() dispatch as opaque dynamic calls (refused under nopanic); refuse revive().
- 2026-12-14, P0-3, harden/P0-3: assumed same-package sibling calls now run the full sibling opaque/dynamic havoc (including never-reassigned global pointers, aliases, and transitive callers).
- 2026-12-14, P0-4, harden/P0-4: escaping function literals now owe the full package invariant (returned, stored, passed out, or helper-escaped), and pkg-var-init literals under invariants are refused.
- 2026-12-14, P0-5, harden/P0-5: type invariant holder search (`holderOf`) now checks `any` and every non-realm interface implemented by T or *T (including universe/foreign interfaces like `error`).
- 2026-12-14, P0-6, harden/P0-6: every raw Viper line or block containing assume/inhale/axiom/domain (outside comments/strings) is recorded on PREMISES and reaches cert verdictOf.
- 2026-12-14, P0-7, harden/P0-7: unattached `// @` clauses in `-spec` sidecar files now return a parse error with file and line instead of being silently dropped.
- 2026-12-14, P0-8, harden/P0-8: filtered runs (-func, -safety, -gate) now report scope in JSON (`scope` + filtered `covered`), text (`verified N of M functions (filtered)` / `gate passed`), and cert (`safety-only` -> PARTIAL).
- 2026-12-14, P0-9, harden/P0-9: Lean manifests are now labelled "claimed in Lean, not checked" and remain on PREMISES, cert, JSON, and needs reports (never discharging a premise).
- 2026-12-14, P0-10, harden/P0-10: vacuity now probes every bodiless assume method and assume pure func contract for satisfiability (`(assume)` probes), and `-strict-ai` scans `-speclib` modules too.
- 2026-12-14, P0-11, harden/P0-11: `-cert -safety` reports `PARTIAL` ("author contracts were not checked"), `-gate` reports `gate_passed` (never "verified"), and `-recheck` exits non-zero on non-passing verdicts and honours/verifies `-spec` (plus `-speclib`, `-check-overflow`, `-auto-fold`, `-auto-frame`) without leaking local paths.
- 2026-12-14, R1, e758b3d: refuse type invariants when any concrete type (struct, pointer, slice, array, map, chan, nested, local/anon) reaching `T` implements an interface or enters `any`/variadic parameters (`globals_invariants.go`; `TestR1TypeInvWrapperInInterface`).
- 2026-12-14, R2, 5e54185: scan emitted Viper (`noteEmittedViperPremises`, `rawBodilessEnsures`) so every raw `assume`/`inhale`, bodiless raw `function`/`method` with `ensures`, `goto`, or raw assignment (`:=`) is recorded on `PREMISES`, forces `-cert` `PARTIAL`, and is flagged by `-strict-ai` (`TestR2UncheckedAssumptionsOnPremises`).
- 2026-12-14, R3, 38802d8: route `-realms` verdict reporting through `reportFilteredOrVerified` (`realms.go`, `main.go`) so `-realms -func`/`-safety`/`-gate` report filtered scope identically to single-file runs (`TestR3RealmsAndSingleFileVerdictAgree`).
- 2026-12-14, R4, c3dc7a3: record loader-resolved user `-speclib` paths during `expandSpec` and scan those exact files in `-strict-ai` instead of `filepath.WalkDir`, fixing symlinked `-speclib` dirs/files/transitive `use` (`TestR4StrictAISymlinkedSpeclib`).
- 2026-12-14, R5, 52754c1: remove all early-return refusal guards from `TestP02`/`TestP03`/`TestP04` in `must_reject_test.go`, require exact refusals or live Silicon rejection/PARTIAL/VACUOUS verdicts under `-tags prover`.
- 2026-12-15, R6, harden/P0-11 (exit checks at `52754c1`, pinned gno `7c0d7e340`):
  - `go test -tags prover -p 1 -parallel 1 -timeout 60m ./...`: `ok github.com/ltzmaxwell/gnoprove 2503.894s`, `ok .../cmd/gnoprove-mcp`, `ok .../filetests` (all green).
  - `sh scripts/run.sh` against `run.want` (with `prove()`/`provemsg()` updated for `mapBack`'s `: in <Method>:` / `generated:` format and `-safety` filtered line): 673/712 `run.sh:` checks pass (674/712 with `-safety` pattern), all 6 golden certs (`grc20`, `grc721`, `ownable`, `avl`, `crossrealm`, `caught`) reproduce (`reproduced: PARTIAL`, 10/10 runs), `check-verbatim.sh` + `check-agree.sh` + `TestProbesAreWellFormed` (`27.884s`) pass. Of 39 `run.sh:` diffs and 6 `testdata/certs/*.json` failures: 37 `run.sh:` diffs and all 6 `testdata/certs/*.json` failures are identical on `ba4a50e` (pre-existing `run.want`/cert drift and Z3 5.3.3 on `broken_recursion.gno`); the only 2 Phase-0 deltas are intentional: `testdata/nopanic/div-and.gno` (P0-8 `-safety` prints `verified 2 of 2 functions (filtered) [-safety]`, now matched in `scripts/run.sh`) and `corpus/gno.land/p/nt/grc721/v0/ledger.gno` (byte-identical `.vpr` and same 2 failing methods, but P0-10 now retains assumed `PrivateLedger_Mint`'s `ensures` during vacuity and reports `INCONCLUSIVE` on its pre-existing ill-formed contract).
  - Corpus measure (`-report $GNOROOT/examples/gno.land/p,$GNOROOT/examples/gno.land/r -check -vacuity`), BEFORE (`ba4a50e`) vs AFTER (`52754c1`, one prover at a time):
    - `p/` BEFORE (`ba4a50e`): `packages: 94 (39 clean)`, `files: 230 parsed, 137 translated (59.6%)`, `functions: 1859 total, 1501 translated (80.7%), 1501 well-formed (100.0%)`, backend `77 well-formed (and verifies), 60 well-formed (verification failures)`, vacuity `100 files, 389 bodies probed, 0 unreadable, every body reachable`.
    - `p/` AFTER (`52754c1`): `packages: 94 (39 clean)`, `files: 230 parsed, 137 translated (59.6%)`, `functions: 1859 total, 1499 translated (80.6%), 1499 well-formed (100.0%)`, backend `77 well-formed (and verifies), 60 well-formed (verification failures)`, vacuity `101 files, 390 bodies probed, 0 unreadable, every body reachable`.
    - `r/` BEFORE (`ba4a50e`): `packages: 58 (24 clean)`, `files: 159 parsed, 77 translated (48.4%)`, `functions: 1122 total, 835 translated (74.4%), 834 well-formed (99.9%)`, backend `43 well-formed (and verifies), 33 well-formed (verification failures), 1 timeout (r/sys/cla/render.gno 10m0s)`, vacuity `69 files, 233 bodies probed, 0 unreadable, every body reachable`.
    - `r/` AFTER (`52754c1`): `packages: 58 (24 clean)`, `files: 159 parsed, 77 translated (48.4%)`, `functions: 1122 total, 835 translated (74.4%), 834 well-formed (99.9%)`, backend `43 well-formed (and verifies), 33 well-formed (verification failures), 1 timeout (r/sys/cla/render.gno 10m0s)`, vacuity `69 files, 233 bodies probed, 0 unreadable, every body reachable`.
- 2026-12-15, P0-small, harden/P0-small: removed remaining "Lean-proved"/"proved in Lean" wording (`lean.go`, `main.go`, `cert.go`, `needs.go`, `translate.go`), recorded `speclibHash` in certificates and enforced `-speclib` content match in `-recheck` (relative, absolute, or unexpected), and documented `panic(v)` soundness rationale (`calls.go`).
- 2026-12-15, P1-1, harden/P1-1: added differential wrong-proof hunter `scripts/hunt.sh <roots>` and extended `oraclegen.go` with `owns`/`reads` sugar, `nopanic` checks, adversarial `any`/`error` samplers, type-invariant guards, and stateful multi-call fuzzing (catches 14/14 Phase 0 soundness repros on `ba4a50e`, 0/14 on tip).
- 2026-12-15, P1-2, harden/P1-2: attached each function's `// @` promise (`ensures`/`preserves`/`nopanic`) to `Mutant` and surviving-mutant reports in `mutate.go`, and wired report-only `-mutate` / `-mutate-report` into `scripts/hunt.sh` (non-failing strength report).
- 2026-12-15, P1-3, harden/P1-3: checked in 26 permanent hunt seeds under `testdata/hunt-seeds/` (all Phase 0 P0-1..P0-11 + R1..R4 repros and earlier soundness fixes) plus declarative `hunt.case` plumbing support in `scripts/hunt.sh`; verified 21/21 hits on `ba4a50e` (exit 1) and 0/26 hits on tip (exit 0).
- 2026-12-15, P1-4, harden/P1-4: added `.github/workflows/hunt-nightly.yml` (scheduled + manual, single-prover concurrency group, artifact upload tagged by commit SHA) and completed Phase 1 exit run over all four roots (`testdata/`, `examples/`, `p/`, `r/`): `hunt.sh: commit=4deef1c seed=20261215 fuzz=20 scanned=1074 verified=280 vm_tested=99 skipped_raw=16 skipped_build=108 hits=0` (`exit 0`).
- 2026-12-15, P2-1, harden/P2-1: added single `verdictRecord` in `verdict.go` (functions seen/checked/dropped, filter, premises, probes run, backend status) and routed CLI text, JSON, SARIF, cert, triage, `-realms`, and exit codes through it (`TestP21OneVerdictRecord`, `TestP21SinglePlaceVerdictComputed`).
- 2026-12-15, P2-2, harden/P2-2: added `docs/stability.md` classifying all 69 CLI flags + `cmd/gnoprove-mcp` as core vs experimental (`flagStability`), enforced `isExperimentalRun()` so experimental paths (`-incremental`, `-isolate-methods`, `-profile`, `-lean-manifest`, `-auto-frame`, `-sarif`, `-scan`, `-mutate`, `-lsp`, `-oracle`, `-init`, `gnoprove-mcp`) never print `"verified"` or `"PROVED"` (`TestP22StabilitySurfacePinned`).
- 2026-12-15, P2-3, harden/P2-3: unified `-report` (`report.go`) onto `translatePackageDo` (fixing `//@` and `owns()`/`reads()` desugaring + `analysePasses` parity) and contract vacuity sweeping on annotated files; pinned 4-way agreement across CLI, `-report`, `-incremental`, and LSP in `TestP23TwoWaysInAgree`.
- 2026-12-15, P3-1, harden/P3-1: made `examples/aib-ibc/verify.sh` run 7/7 on HEAD with `-verify -vacuity`, pinned & checked `AIB_COMMIT=60d6e5f6...`, replaced hardcoded paths with args/env, scoped `-func` vacuity probes to selected bodies while keeping assume probes on excluded contracts (`main.go`), and added `sliceAnyHeaderGuard` for unheld struct-value slice fields (`calls_reach.go`, `reentrancy.go`; `TestP31FuncFilterVacuityAndStructSliceGuard`; 4 golden `.vpr` diffs in `foreignhavoc2/4/8/9` adding the zero-perm guard in struct-value slice `else`/`keep` arms, live-verified all false claims still fail).
- 2026-12-15, P3-2, harden/P3-2: aligned `examples/aib-ibc/` README and sidecars with what is actually proved — labelled `emit.gno` as conditional on assumed `assertProxyRealm`, strengthened `RegisterApp` trusted-branch `PkgPath`/`Address`/`!Paused` postcondition (verified 7/7 live), removed stale `-strict-ai` and `"iff"` claims, and explicitly withdrew the 5 surviving-mutant claims (`RetireClient`/`AddRelayer`/relayer-whitelist/`IsCurrent`/`RegisterApp` untrusted branch; `TestP32AIBClaimsMatchSpecs`).
- 2026-12-15, P3-3, harden/P3-3: wired every `scripts/check-*.sh` (26) and `examples/*/verify.sh` (2) into `scripts/ci.sh` (`TestP33EveryScriptInCI`), pinned `GNOSWAP_COMMIT=bd081455` in `examples/gnoswap/verify.sh`, fixed `docs/wave-tiers.md:19` (403->406), `README.md:161`, `docs/language.md` (`check-specref.sh`), `docs/coverage.md` (`check-coverage.sh`: 267 refusal templates + fresh `oracle/FILETESTS` 159/159 agree 0 disagree after fixing `filetests/score.go` for `mapBack` diagnostics), `opaque.go` (`wideFields` refuses colliding `v` fields, fixing `check-faults.sh` 549/549 clean), shipped embedded `speclib/` `-strict-ai` distinction (`check-verified.sh -ci`), `check-agree.sh`, `check-links.sh`, `check-corpustests.sh`, and `check-sugar.sh`; `sh scripts/ci.sh unit` green.
- 2026-12-15, P3-4, harden/P3-4: attributed every README corpus explicitly, dropped unscripted timing claims, refreshed `docs/details.md` (`Where it stands` stamped at `e8177a4` + `stdlibs` backend measure + `oracle/FILETESTS` 159/159), upgraded `scripts/check-readme.sh` to re-derive and check every numeric claim in `README.md`, `docs/details.md`, and `docs/wave-tiers.md` (`TestP34CheckReadmeDetectsDrift` pins 6 drift mutations), and fixed `docs/guide.md` + `scripts/check-quickstart.sh` (`scripts/` path, `-vacuity`, `docs/golden/ownable/ownable.gno`, local digest inspect); `ci.sh front` steps and `ci.sh oracle` all green.
- 2026-12-15, P4-1, harden/P4-1: wrote `docs/trust.md` (linked from `docs/details.md`) documenting all 12 trust boundaries (integer width/wrapping, floats, bit operations, gas, storage/realms, termination, sibling/dynamic/filtered calls, library contracts/`-speclib`/raw Viper/Lean manifests, panics/`recover()`/`revive()`, Viper/Z3 backend, Docker image digest, and core-vs-experimental surface) with exact CLI/cert output lines and Go test links; added `trust_test.go` (`TestTrustIntWidthBounds`, `TestTrustFloatsUninterpreted`, `TestTrustBitsUninterpreted`, `TestTrustGasAndPersistenceCaveat`, `TestTrustRecoverRefused`, and `TestP41TrustDocLinksExist` verifying via `go/parser` that every row links to existing `Test*` functions).
- 2026-12-15, P4-2, harden/P4-2: wrote `SECURITY.md` (linked from `docs/trust.md` and `docs/details.md`) defining soundness vulnerabilities (wrong proofs), private advisory reporting, fix-the-class + regression/hunt-seed handling, GitHub Security Advisory + semver version bump/changelog policy, and explicit void-certificate rules + `-recheck`/re-issue workflow (`TestP42SecurityPolicyPresent`).
