# Changelog

All notable changes to `gnoprove` are documented here.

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
