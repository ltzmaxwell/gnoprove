---
name: gnoprove-realm
description: Write, annotate (out-of-band via .spec.gno), and formally verify Gno realms with gnoprove using the strict AI loop (-audit, -spec, -check-overflow, -warm, -incremental, -repro-run).
---

# Verifying Gno Realms with `gnoprove`

Use this workflow whenever writing or auditing a Gno realm with formal verification.

## 1. Preferred Zero-Edit Workflow (Companion `.spec.gno`)

Keep production `.gno` files 100% clean (zero `// @` comments) by putting rules in a separate `.spec.gno` file:

```sh
# 1. Scaffold a companion .spec.gno skeleton (detected globals + bodyless stubs):
gnoprove -init-spec -o specs/realm.spec.gno path/to/realm.gno

# 2. Verify with the full AI audit preset + overflow checks + fast incremental cache:
gnoprove -audit -check-overflow -warm -incremental -output-json -repro-run \
  -spec specs/realm.spec.gno path/to/realm.gno

# 3. For multi-realm repositories, run the project config:
gnoprove -config gnoprove.toml -warm -output-json
```

Useful quick modes:
- **Fast front-end translation check (no Docker):**
  `gnoprove -strict-ai -auto-fold -output-json -spec specs/realm.spec.gno path/to/realm.gno`
- **Scan an unannotated `.gno` file for integer overflows (`-auto-frame`):**
  `gnoprove -auto-frame -check-overflow -verify -vacuity -counterexample -warm path/to/realm.gno`
- **Pinpoint slow/timing-out functions in large realms:**
  `gnoprove -audit -warm -isolate-methods -spec specs/realm.spec.gno path/to/realm.gno`

## 2. Hard Rules Under `-strict-ai` (included in `-audit`)

Never use proof escape hatches — `-strict-ai` rejects them automatically:
- No `// @raw` or `/*@raw ... @*/` raw Viper blocks.
- No `// @ assume ...` or `// @ inhale ...` inside function bodies.
- No local `assume func ...` declarations; use shipped specification modules via `// @ use "..."` (`gnoprove -speclist` lists all shipped modules).
- No `-partial` flag and no `ASSUMED` function bodies.

## 3. Idiomatic Gno Specification Sugar

Prefer readable Gno spec sugar over low-level Viper terms:
- **Realm invariants**: `// @ invariant total >= 0` at the top of the `.spec.gno` file (holds after `init` and across every exported entry point).
- **Type invariants**: `// @ invariant Vault(v): v.total >= 0`. Permissions are auto-granted (`owns` on writers, `reads` + frame on readers) for every field of `Vault` referenced in the invariant, method contracts, or method bodies. Prefer `MaxInt64`, `MinInt64`, `unchanged(x)`, `owns(...)`, and `reads(...)` over raw Viper `acc(...)` or magic numbers.
- **Ownership & permissions**: `// @ owns(p.field)`, `// @ reads(p.field)`, `// @ ownsAll(slice)`, `// @ readsAll(slice)`. Use `// @ preserves P` instead of duplicating `requires P` + `ensures P`.
- **Predicates**: With `-auto-fold`, preserved predicates (including nil-guarded `n != nil ==> reads(Mem(n))` and realm-global `g != nil ==> owns(P(g))`) auto-`unfold`/`fold` in bodies, constructors auto-`fold` at exit, and direct field reads in contracts (`result == n.size`) are auto-wrapped in `unfolding ... in`.
- **Quantifiers**: `for each x in s: x >= 0` or parenthesized `p != nil ==> (forall k string :: {bal(p.t, k)} ...)`.
- **Frame preservation**: `unchanged(a, b)` instead of `a == old(a) && b == old(b)`.
- **Re-entrancy**: Guard re-entrant state with `// @ noreentry busy` (and `// @ requires !busy` / `// @ ensures !busy`), or restore the realm invariant before external/interface calls.
- **Panic freedom**: Mark entry points with `// @ nopanic` or `// @ nopanic if <cond>`.

## 4. Iterative Repair Loop

1. Parse the JSON output (`verdict`, `diagnostics[]`, `repro_status`).
2. For each item in `diagnostics[]`:
   - `kind == "strict_ai"`: Remove the forbidden escape hatch noted in `rule` and follow `hint`.
   - `kind == "refusal"`: Adjust the Gno construct or add a shipped `// @ use` module / `// @ slot` contract per `hint`.
   - `kind == "verification_failure"`: Inspect `where` (concrete Z3 counterexample values) and `hint`. With `-repro-run`, `gnoprove` automatically runs the generated `*_repro_test.gno` on GnoVM (`repro_status == "confirmed_bug"` confirms a real bug on crossing realms too). Fix either the implementation bug or the missing precondition/loop invariant.
   - `kind == "vacuity"`: A precondition or invariant is contradictory, or a body cannot reach its exit; relax the contradictory clause.
3. Repeat with `-warm -incremental` until `"verdict": "verified"` (or `"conditional"`: proved, and `outside_range` names what the tool is less tested on) with `"diagnostics": []` and `"dropped": 0`.
