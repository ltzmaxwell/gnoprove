# Changelog

All notable changes to `gnoprove` are documented here.

## Unreleased

### Added
- **Wave 6 upstream corpus suite** (`examples/wave6/`): 10 additional unmodified upstream `gnolang/gno` packages & realms verified via sidecar specs (cumulative 60 / 152 packages, 511 functions).
- **2 new GnoVM-oracle-tested speclib modules** (`grc721/core`, `sort/sort`; 48 total).
- **Adversarial Wave 1–6 soundness mutant suite** (`wave_soundness_test.go`, 7/7 broken mutants rejected live on Silicon).
- **Build-tag test gates** (`-tags corpus`, `-tags prover`) so plain `go vet ./... && go test ./...` passes on a fresh clone without Docker.

### Fixed
- Tidied `go.mod` / `go.sum` so `go vet ./...` and `go test ./...` succeed cleanly on a fresh checkout.
- Skipped `testdata/opq/p` in `gnoFiles()` so dereferenced copies never walk intentionally broken fixtures into `TestProbesAreWellFormed` or `TestGolden`.
- Eliminated the 12 Viper type-checker permission warnings on built-in slice view helpers (`viewInt`, `viewBool`, `viewStr`, `viewRef`) by using `wildcard` on header fields.
- Synced `Version` in `version.go` with `v0.5.0-dev` and `debug.ReadBuildInfo()` VCS/module metadata.
- Registered alpha-renamed sibling-scope locals (`localRename`) in `opaque.go` (`recordLocalTypes`), dropping corpus refusals on `typeutil.gno` (204 → 156) and `uassert.gno` (48 → 46).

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
