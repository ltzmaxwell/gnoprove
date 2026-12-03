---
name: gnoprove-realm
description: Write, annotate, and formally verify Gno realms with gnoprove using the strict AI loop (-strict-ai, -output-json, -auto-fold, -verify -vacuity -repro).
---

# Verifying Gno Realms with `gnoprove`

Use this workflow whenever writing or auditing a Gno realm with formal verification.

## 1. Standard AI Verification Command

Always run `gnoprove` with the AI soundness gate, structured JSON output, and auto-fold enabled:

```sh
gnoprove -strict-ai -output-json -auto-fold -verify -vacuity -repro path/to/realm.gno
```

For fast front-end translation + spec checks before invoking the backend:

```sh
gnoprove -strict-ai -output-json -auto-fold path/to/realm.gno
```

## 2. Hard Rules Under `-strict-ai`

Never use proof escape hatches — `-strict-ai` rejects them automatically:
- No `// @raw` or `/*@raw ... @*/` raw Viper blocks.
- No `// @ assume ...` or `// @ inhale ...` inside function bodies.
- No local `assume func ...` declarations; use shipped specification modules via `// @ use "..."` (`gnoprove -speclist` lists all shipped modules).
- No `-partial` flag and no `ASSUMED` function bodies.

## 3. Idiomatic Gno Specification Sugar

Prefer readable Gno spec sugar over low-level Viper terms:
- **Realm invariants**: `// @ invariant total >= 0` at the top of the file (holds after `init` and across every exported entry point).
- **Type invariants**: `// @ invariant Vault(v): v.total >= 0`. Permissions are auto-granted (`owns` on writers, `reads` + frame on readers) for every field of `Vault` referenced in the invariant, method contracts, or method bodies. Both `// @` and `//@` prefixes are accepted; prefer `MaxInt64`, `MinInt64`, `unchanged(x)`, `owns(...)`, and `reads(...)` over raw Viper `acc(...)` or magic numbers.
- **Ownership & permissions**: `// @ owns(p.field)`, `// @ reads(p.field)`, `// @ ownsAll(slice)`. Use `// @ preserves P` instead of duplicating `requires P` + `ensures P`. Simple struct/pointer permissions are inferred automatically for annotated functions and any unexported helpers they call.
- **Predicates**: With `-auto-fold`, preserved predicates (including nil-guarded `n != nil ==> reads(Mem(n))` and realm-global `g != nil ==> owns(P(g))`) auto-`unfold`/`fold` in bodies, constructors auto-`fold` at exit, and direct field reads in contracts (`result == n.size`) are auto-wrapped in `unfolding ... in`.
- **Quantifiers**: `for each x in s: x >= 0` or `for each k, v in tree: ...`.
- **Frame preservation**: `unchanged(a, b)` instead of `a == old(a) && b == old(b)`.
- **Re-entrancy**: Guard re-entrant state with `// @ noreentry busy` (and `// @ requires !busy` / `// @ ensures !busy`), or restore the realm invariant before external/interface calls.
- **Panic freedom**: Mark entry points with `// @ nopanic` or `// @ nopanic if <cond>`.

## 4. Iterative Repair Loop

1. Parse the JSON output (`verdict`, `diagnostics[]`).
2. For each item in `diagnostics[]`:
   - `kind == "strict_ai"`: Remove the forbidden escape hatch noted in `rule` and follow `hint`.
   - `kind == "refusal"`: Adjust the Gno construct or add a shipped `// @ use` module / `// @ slot` contract per `hint`.
   - `kind == "verification_failure"`: Inspect `where` (concrete counterexample values) and `hint`. If `repro_file` (`*_repro_test.gno`) was generated, run `gno test .` to observe the concrete failure on the GnoVM, then fix either the implementation bug or the missing precondition/loop invariant.
   - `kind == "vacuity"`: A precondition or invariant is contradictory, or a body cannot reach its exit; relax the contradictory clause.
3. Repeat until `"verdict": "verified"` with `"diagnostics": []` and `"dropped": 0`.
