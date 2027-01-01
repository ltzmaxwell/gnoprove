# gnoprove — Flag Stability & Trusted Surface

gnoprove separates its CLI and tool surface into two tiers:

- **core**: the trusted verification pipeline whose verdicts go through the
  single `verdictRecord` in `verdict.go` (`-verify -vacuity`, `-cert`,
  `-recheck`, `-spec`, `-speclib`). Only core paths may print `"verified"`, `"conditional"`
  or `"PROVED"`.
- **experimental**: editor integrations, heuristic scanners, alternate
  execution/cache modes, SARIF/Markdown reporters, Lean manifest helpers,
  mutation testing, oracle/repro generation, and project scaffolding.
  **Experimental paths cannot print `"verified"` or `"PROVED"`** — passing
  runs emit `"experimental check passed"` / `"experimental_pass"` / `"passed"`
  (and certificates are capped at `"PARTIAL"`).

This table is pinned against `main.go` by `TestP22StabilitySurfacePinned`.

## Core flags

| Flag | Tier | Role |
|---|---|---|
| `-audit` | core | Preset enabling `-verify -vacuity -strict-ai -auto-fold -counterexample` |
| `-auto-fold` | core | Automatically unfold/fold bodied predicates required and ensured by a function |
| `-backend` | core | Select Viper backend (`silicon` or `carbon`) |
| `-cache-only` | core | With `-gate`: replay stored verdict only; exit 3 on cache miss |
| `-callargs` | core | Print the `gnokey` call for filing a certificate |
| `-cert` | core | Run backend + both vacuity probes and write a JSON proof certificate |
| `-check-overflow` | core | Assert signed and unsigned integer arithmetic does not overflow/underflow |
| `-counterexample` | core | Print counterexample values under failing assertions |
| `-excerpt` | core | Mark `-cert` target as a package excerpt (forces `PARTIAL`, never `PROVED`) |
| `-exposed-only` | core | With `-realms`: print each realm's `EXPOSED` set and stop |
| `-func` | core | Filter `-verify` to named functions (always reported as filtered; forbidden with `-cert`) |
| `-gate` | core | Backend check without vacuity probes (prints `gate passed`, never `verified`; forbidden with `-cert`) |
| `-image` | core | Pin Silicon Docker image by digest |
| `-image-carbon` | core | Pin Carbon Docker image by digest |
| `-no-cache` | core | Bypass verdict cache lookup while still storing results |
| `-o` | core | Output path for emitted Viper `.vpr` |
| `-output-json` | core | Emit machine-readable JSON verdict and diagnostics from `verdictRecord` |
| `-partial` | core | Emit Viper even when some functions are refused (untranslated functions listed as not covered) |
| `-pkgpath` | core | Package path recorded on a `-cert` certificate |
| `-realms` | core | Verify a multi-realm directory using the same `verdictRecord` path |
| `-recheck` | core | Re-run and verify a certificate against source, `-spec`, and `-speclib` |
| `-recheck-any-image` | core | Allow `-recheck` under a different image digest |
| `-registry` | core | Registry realm path for `-callargs` |
| `-replay` | core | Emit a replay plan for a certificate's proved clauses |
| `-safety` | core | Safety-only mode (div/0 and bounds; drops author contracts; always filtered / `PARTIAL`) |
| `-spec` | core | Attach out-of-band `.spec.gno` sidecar contracts |
| `-speclib` | core | User `.spec` module directory searched before shipped modules |
| `-speclist` | core | List shipped specification modules and exit |
| `-strict-ai` | core | Reject raw Viper, body assumptions, local `assume func`, assumed bodies, and `-partial` |
| `-vacuity` | core | Run contract, assumed-stub, and body vacuity probes |
| `-verify` | core | Run Viper backend over emitted `.vpr` (requires `-vacuity` unless `-gate`) |
| `-version` | core | Print prover version, pinned image digests, and Z3 version |
| `-z3` | core | Path to Z3 binary directory |

## Experimental flags and binaries

| Flag / Surface | Tier | Role (cannot print `"verified"` or `"PROVED"`) |
|---|---|---|
| `cmd/gnoprove-mcp` | experimental | MCP server wrapper; forces `GNOPROVE_EXPERIMENTAL=1` so tool output never claims `"verified"` or `"PROVED"` |
| `-auto-frame` | experimental | Heuristic receiver/parameter permission inference |
| `-check` | experimental | With `-report`: run backend across corpus files |
| `-config` | experimental | Multi-target `gnoprove.toml` runner |
| `-doctor` | experimental | Local toolchain diagnostic helper |
| `-emit-lean-manifest` | experimental | Generate Lean 4 premise manifest JSON from `lake exe check-axioms` |
| `-emit-spec` | experimental | Export verified public contracts as a `.spec` module |
| `-errors` | experimental | With `-report -check`: write backend error log |
| `-fuzz` | experimental | With `-oracle`: number of seeded random sample tuples |
| `-gno` | experimental | Path to `gno` binary for `-repro-run` |
| `-incremental` | experimental | Per-method incremental proof cache |
| `-init` | experimental | Project workflow/config scaffolding |
| `-init-spec` | experimental | Generate companion `.spec.gno` skeleton |
| `-isolate-methods` | experimental | Verify each uncached method individually |
| `-lean-dir` | experimental | Path to Lean 4 companion project for `-emit-lean-manifest` |
| `-lean-manifest` | experimental | Load Lean 4 premise manifest (labelled claimed-in-Lean, not checked; stays on `PREMISES`) |
| `-local` | experimental | Native host JVM + Z3 solver without Docker |
| `-lsp` | experimental | JSON-RPC 2.0 Language Server (advisory diagnostics, hovers, CodeLenses) |
| `-mutate` | experimental | Spec mutation-strength testing (`KILLED`/`SURVIVED` report only) |
| `-mutate-dry-run` | experimental | List generated mutants without running backend |
| `-mutate-file` | experimental | Filter `-mutate` to specific `.gno` basenames |
| `-mutate-limit` | experimental | Cap number of mutants evaluated |
| `-needs` | experimental | Zero-Docker translation/spec readiness report |
| `-no-stamps` | experimental | Internal soundness test hook (drops post-allocation stamps) |
| `-only` | experimental | Filter `-oracle` / `-mutate` to specific function labels |
| `-oracle` | experimental | Generate `gno test` VM oracle from contracts |
| `-profile` | experimental | Per-method solver timing profiler |
| `-report` | experimental | Multi-root corpus coverage sweep |
| `-report-md` | experimental | GitHub-flavored Markdown triage summary |
| `-repro` | experimental | Generate runnable `_repro_test.gno` counterexample tests |
| `-repro-run` | experimental | Run generated counterexample tests on GnoVM |
| `-sarif` | experimental | Emit SARIF 2.1.0 JSON (`passed`/`failed`, never `"verified"` or `"PROVED"`) |
| `-scan` | experimental | Fast advisory zero-spec AST heuristic scanner (capped below `HIGH`) |
| `-seed` | experimental | PRNG seed for `-oracle -fuzz` |
| `-typestats` | experimental | Print `go/types` lookup statistics |
| `-warm` | experimental | Persistent warm Silicon JVM container |
| `-warm-stop` | experimental | Stop and remove warm Silicon containers |
| `-prefetch` | experimental | Replay recorded calls in parallel to fill the verdict cache |
| `-j` | experimental | With `-prefetch`: calls at a time |
