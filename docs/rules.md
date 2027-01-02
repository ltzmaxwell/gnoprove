# gnoprove Rules & Quick Reference

This page is the short, practical guide to writing verified Gno code and contracts — for both humans and AI agents. For deep internals, see [language.md](language.md) and [design.md](design.md).

## 1. Contract Clauses (`// @`)

Contracts are Gno comments placed directly above a function or method. The code runs unchanged on the Gno VM.

| Clause | Meaning |
| --- | --- |
| `// @ requires P` | Caller must ensure `P` holds on entry. |
| `// @ ensures Q` | Function promises `Q` holds on return (`result` names a single return value; `old(e)` reads entry state). |
| `// @ preserves P` | Shorthand for `requires P` **and** `ensures P`. Ideal for struct permissions and predicates. |
| `// @ owns(x.f)` | Full read/write permission (`acc(x.f)`). Accepts multiple locations (`owns(a, b)`) and whole-struct pointers (`owns(*p)` frames every field of `*p`). |
| `// @ reads(x.f)` | Shared read-only permission (`1/2`, or explicit trailing share `reads(a, b, 1/4)`). Supports multiple locations and whole-struct pointers (`reads(*p, 1/4)`). |
| `// @ invariant I` | Package-level (margin) realm invariant: `init` establishes it, every exported/escaping entry preserves it. Indented inside a function = loop invariant. |
| `// @ nopanic` | Function never panics and always terminates (requires `decreases` on loops/recursion). |
| `// @ nopanic if C` | Function never panics when entry condition `C` holds. |
| `// @ decreases E` | Termination measure for loops and recursive functions (`// @ decreases` alone = no recursion). |
| `// @ pure` | Single-`return` side-effect-free function usable inside specifications. |
| `// @ use "mod"` | Import a shipped specification module (run `gnoprove -speclist` to list them). |

### Ghost Predicates & Functions (`/*@ ... */`)
Define reusable invariants and predicates in block comments:
```go
/*@
predicate Valid(v *Vault) {
    owns(v.balance) && v.balance >= 0
}
*/
```
*(Note: `nopanic` files restrict inline `/*@ ... */` Viper declarations; use shipped `// @ use` modules or field permissions when combining with `nopanic`.)*

## 2. Ergonomics: What You Do NOT Have to Write

1. **Zero-edit `.spec.gno` sidecar files (`-spec`)** keep production `.gno` files untouched (generate a starter skeleton with `gnoprove -init-spec`).
2. **`// @ preserves P`** replaces paired `requires P` + `ensures P` lines (works with nil guards like `v != nil ==> Valid(v)` and inside `/*@ assume func @*/` / `contract` blocks).
3. **Compact permission shorthand**: group multiple locations (`owns(a, b)`, `reads(a, b, 1/4)`, `readsAll(xs, ys, 1/4)`) and frame every field of a declared struct pointer in one call (`owns(*p)`, `reads(*p, 1/4)`).
4. **`-auto-fold`** automatically inserts `unfold` on entry and `fold` before every `return` for bodied predicates (including `p != nil ==> P(p)` and realm-global `g != nil ==> P(g)` guards), exit `fold` for constructors (`ensures result != nil && owns(P(result))`), **and** auto-wraps direct field reads in contracts (`result == n.size`) with `unfolding ... in` so contracts need no Viper syntax. It runs *before* `selfCheck` and Silicon, so it never bypasses soundness.
5. **Canonical Gno-native syntax**: both `// @` and `//@` are accepted; prefer `owns(...)`, `reads(...)`, `unchanged(x)`, `MaxInt64`, and `MinInt64` over raw Viper `acc(...)` or magic numbers. Type invariants (`// @ invariant T(x): E`) automatically grant permissions for all fields of `T` touched by the invariant, contract, or method body.
6. **Automatic permission inference** infers `reads`/`owns` for pointer parameters/receivers of annotated functions **and** unexported helpers transitively called by them — so small private helpers don't need boilerplate permission annotations.

## 3. Soundness Rules: Why gnoprove Refuses Code

gnoprove **refuses by name** rather than guessing whenever a construct could hide a false proof:

* **Opaque calls (contract-less external calls)**: If a function calls an unverified/external function and passes a mutable pointer, slice, or map, gnoprove forgets every reachable heap location (and refuses if reach cannot be bounded, e.g. `*float64` or unknown Go type). Empty structs (`struct{}`, `map[string]struct{}`) carry no fields and are safe.
* **Re-entrancy**: Calls through interfaces or function values may re-enter the realm. Package state reachable by exported entries is havocked at the call site unless guarded.
* **Double-grant / aliasing**: A `requires` that grants more than whole permission (`> 1`) to the same location is rejected immediately because an unsatisfiable precondition would prove anything.
* **Vacuity (`-verify -vacuity`)**: `-verify` refuses to run without `-vacuity`. Both precondition satisfiability and body reachability are checked so contradictory assumptions can never produce a green `verified`.

## 4. AI-Verified Realm Loop (`-strict-ai`, `-output-json`, `-repro`)

Recommended command for AI agents and CI:

```sh
# One-command security audit preset (-verify -vacuity -strict-ai -auto-fold -counterexample):
gnoprove -audit -warm -output-json -repro-run path/to/pkg

# Stop the persistent warm Silicon container when done (or set GNOPROVE_WARM=1):
gnoprove -warm-stop

# Scaffold CI workflow (.github/workflows/gnoprove-audit.yml) + AI skill (.gnoprove/SKILL.md) in any Gno repo:
gnoprove -init .

# CI / GitHub Code Scanning SARIF 2.1.0 output (see docs/ci-audit.yml):
gnoprove -audit -sarif path/to/pkg > gnoprove.sarif
```

* **`-strict-ai`** blocks anti-reward-hacking shortcuts: rejects `// @raw`, `/*@raw*/`, body `assume`/`inhale`, local `assume func`, assumed bodies, and `-partial`.
* **`-output-json`** emits strictly valid JSON on `stdout` (`verdict`, `covered`, `dropped`, `diagnostics[]` with `file`, `line`, `kind`, `rule`, `func`, `message`, `where`, `hint`, `repro_file`) while routing cache/vacuity logs to `stderr`.
* **`-repro`** turns failing Silicon counterexamples into runnable `<input>_repro_test.gno` tests.
* **MCP Server**: Build `bin/gnoprove-mcp` (`go build -o bin/gnoprove-mcp ./cmd/gnoprove-mcp`) to give AI assistants direct access to `gnoprove_verify`, `run_host_cmd`, `start_job`, and `poll_job` with `~/.claude/settings.json` deny-rule enforcement.

- `//@ preserves readsAll(s)` grants shared read-only permission (`1/2`) to a slice's header and all elements (use instead of `ownsAll(s)` for read-only helpers).
- Both `for _, v := range s` and indexed `for i := 0; i < len(s); i++` loops automatically carry slice header/element framing when user loop invariants only constrain values (no `acc`/`owns`/`reads`).

## 5. Plain-English Flag & Terms Glossary

This is the single central reference for every `gnoprove` CLI flag and verification term.

| Flag / Term | Plain-English Meaning |
| --- | --- |
| **`-verify`** | Runs the math solver (Viper/Silicon + Z3) to check your functions against their rules for **every possible input at once**, not just test cases you wrote by hand. |
| **`-vacuity`** | Catches bogus "impossible" rules (like `requires x > 10 && x < 5`). Without this, broken code could look "verified" just because no input can ever enter the function. |
| **`-strict-ai`** | Locks out escape hatches (`assume`, `// @raw`, `-partial`) that an AI could otherwise use to tell the solver *"just trust me"* and skip proving the code. |
| **`-audit`** | One-command preset that turns on `-verify -vacuity -strict-ai -auto-fold -counterexample` all at once. |
| **`-check-overflow`** | Checks that every `+`, `-`, `*`, and unary `-` stays inside `int64`/`uint64` bounds instead of silently wrapping around (e.g. `MaxInt64 + 1` becoming negative). |
| **`-counterexample`** | When a check fails, prints exact numbers that break your function (e.g. `claimed = 6754, height = 0`) instead of a vague warning. |
| **`-spec <file>`** | Loads rules (`// @` contracts and invariants) from a separate `.spec.gno` file (`-spec a,b` or `-spec a -spec b` for two) so your production `.gno` code needs zero edits and line numbers stay intact. |
| **`-init-spec <file>`** | Generates a starter companion `.spec.gno` skeleton (package globals + bodyless function/method stubs) for any `.gno` file or package directory so you don't have to write one from scratch. |
| **`-config <gnoprove.toml>`** | Runs `gnoprove` sequentially across every `[[target]]` listed in a project-wide `gnoprove.toml` config file, printing one summary table (or one merged `-sarif` / `-output-json` report). |
| **`-auto-frame`** | Automatically infers default struct-field and slice permissions for unannotated functions so you can scan existing Gno packages (e.g. with `-check-overflow`) without writing permission boilerplate. |
| **`-auto-fold`** | Automatically inserts Viper `unfold`/`fold` steps around reusable struct `predicate` rules so you don't have to write them by hand inside function bodies. |
| **`-warm` / `-warm-stop`** | Normally each run boots a fresh Docker container and starts the Java verifier from scratch. `-warm` keeps one container alive in the background (~2–3x faster repeat runs); `-warm-stop` shuts it down. |
| **`-incremental`** | Caches proofs per function: when you edit one function's body without changing contracts, only that function is re-verified while unchanged functions are skipped cleanly. |
| **`-isolate-methods`** | Verifies each function individually so if one complex function times out, you see **which exact function** stalled while all other functions still report pass/fail and populate the cache. |
| **`-local`** | Runs Silicon directly on your host JVM + host Z3 (`sh get-solver.sh`) with **zero Docker daemon** required. |
| **`-doctor`** | Checks your local machine for Go, Docker, pinned Z3, native `-local` solver, `gno` CLI, `GNOROOT`, and Lean 4, printing exact 1-line fix commands for anything missing. |
| **`-report-md <file.md>`** | Writes a GitHub-ready Markdown audit summary with root-cause triage badges (`confirmed_bug`, `overflow_risk`, `missing_permission`, etc.) and collapsible step-by-step counterexample traces. |
| **`-sarif`** | Outputs **SARIF 2.1.0** — the standard JSON security-report format used by GitHub Code Scanning so bugs appear as inline alerts on PR diffs. |
| **`-output-json`** | Prints a clean machine-readable JSON summary (`verdict`, `diagnostics[]`, `where`, `hint`) on `stdout` for scripts and AI agents. |
| **`-repro` / `-repro-run`** | Turns failing solver counterexamples into a runnable `<file>_repro_test.gno` test (`-repro-run` also executes it on the real GnoVM via `gno test` to confirm the bug triggers at runtime). |
| **`-init .`** | Scaffolds a starter GitHub Actions CI workflow (`.github/workflows/gnoprove-audit.yml`), project config (`gnoprove.toml`), and AI agent guide (`.gnoprove/SKILL.md`) in the current repository. |
| **`-mutate`** | Spec-strength mutation testing on a `.gno` file or multi-file package directory (like Certora Gambit): verifies the baseline, then injects single-site bugs (boundary flips, arithmetic flips, bool literal flips, dropped guards/updates), using per-function modular verification for 5–10× faster kill-rate measurement. Pair with `-only Fn1,Fn2`, `-mutate-file a.gno`, `-mutate-limit N`, `-mutate-dry-run`, or `-report-md`. |
| **`-func <Fn1,Type.M>`** | Selectively verifies only the named functions/methods in seconds (leaving siblings as modular contracts, preserving exact line numbers; refused with `-cert` and labeled partial). |
| **`-profile`** | Runs per-method isolated verification and prints a slowest-first solver timing table flagging `>=5s` quantifier/QP hotspots. |
| **`// @ rule <name>: <expr>`** | Certora-style parametric entry rule declared at package margin (inline or `-spec`): automatically enforced as a postcondition on every exported entry point (and refuses non-crossing entries that write a rule's global without `cur`). |
| **`-emit-spec <out.spec>`** | With `-verify -vacuity`: exports a package's machine-verified public contracts as a reusable `.spec` module. In `gnoprove.toml`, pair `export_spec` + `depends_on` for compositional multi-package proofs that block downstream targets if an upstream dependency fails. |
| **`-scan`** | Fast (`<50ms`, zero-Docker, zero-spec) static security & DoS scanner catching unchecked type assertions, unbounded storage/tree loops in exported entries, nil map writes, ignored error returns, unguarded div/0, and unauthenticated state writes (CLI, `-output-json`, `-sarif`). |
| **`-lsp`** | Starts a zero-dependency JSON-RPC 2.0 Language Server over stdio providing live diagnostics (`-scan` + fast translation/refusals), `// @` keyword hover docs, and clickable per-function verify CodeLenses (`editors/vscode/`). |
