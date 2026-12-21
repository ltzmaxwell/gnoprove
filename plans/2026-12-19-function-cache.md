# Plan: a verdict per method, keyed on what the method needs

## Why

A verdict is cached per file. A translator change that touches the shared
part of every file (prelude, a helper, a domain) changes every key, so the
next round re-proves everything: ~1h45 on this machine, CPU-bound. Most
methods did not change in any way that matters to their proof.

## The idea

For each method, function and predicate check `m` in a file `F`:

1. `slice(F, m)` = `m` plus the declarations it depends on, transitively:
   called methods' headers (contract, no body), functions (with body and
   contract), predicates, fields, domains and the axioms that mention any
   symbol in the slice (to a fixpoint), and every axiom that names no
   symbol of the file at all (it may constrain `Ref`, `Int`, ...).
2. Prove `slice(F, m)` as a file of its own, through the existing verdict
   cache: key = hash(slice), so nothing new is trusted in the cache.
3. `F` passes when every slice passes and `F` itself parses and typechecks.

## Why replay is sound

The stored verdict is about the slice's exact text. On a later file `F'`
the slice is rebuilt from `F'`; a hit means `F'` contains those very
declarations. Replay is sound if Viper is monotone: adding declarations to
a file (axioms, functions, predicates, fields, other methods) never makes
a proved method unproved in the logic. A slice that misses a dependency
can only fail to typecheck or fail to prove: refusal, never a false pass.

So the whole argument rests on two claims, each with a test before use:

- **Monotone.** No Viper construct weakens an assumption when another
  declaration is added. To check: `unique` domain functions (distinctness
  is over all of them: more assumptions, still monotone), function
  well-definedness (checked as its own slice), termination checks,
  `--exhaleMode`, anything Silicon enables by what the file contains.
  Any construct we cannot argue is monotone puts the whole file back on
  the per-file path.
- **Contained.** Every declaration of the slice occurs verbatim in `F'`.
  Checked at replay, not assumed from the slicer.

## Found by the blind challenge (checked on Silicon)

- **Termination is not monotone.** A call is checked to decrease only
  inside its recursive group, computed over the whole file. Cut a callee
  to its header and the cycle vanishes: lemmas `lemA`/`lemB` with
  `ensures false; decreases n` calling each other fail whole (2 errors)
  and every slice passes, so a caller proves anything. Fix: a slice keeps
  the bodies of every method in its group (whole-file call graph), and
  those bodies are in the key. Same hole in today's `-incremental`,
  `-isolate-methods` and `-func`; fix them first.
- **Checks after typechecking.** Plugin rewriting reports errors
  ("function decreasing is required") a slice can miss: F' gets Viper's
  full front-end, plugins included, every round.
- **A failure is never replayed from a slice.** A slice only shows a
  pass; vacuity probes, `bad.gno`, `broken_*` and run.want's expected
  errors are confirmed on the whole file (or a probe's slice contains
  the slice of the check it guards).
- **Counting and certificates.** A bodied function in many slices is
  counted once; a certificate names slice digests, never claims a
  whole-file run.
- Not yet argued: magic wands, `refute`, a function failing its own check.

## Steps

1. Slicer over emitted Viper (reuse `parseMethodBodies`, the selfcheck's
   name index). Pure function, no prover: unit tests on goldens.
2. Containment check and the monotonicity list, with a refusal for every
   construct not argued.
3. Output: one slice per check, run through `backendRun`; errors carry
   positions per declaration and are re-based to `F'` lines, so output
   and `run.want` matching are unchanged. Same format, same counts.
4. Behind a flag (`-slices`), then the default in `run.sh` once parity
   holds: same verdict as the per-file path on every file in `run.sh`,
   the corpus and the attack fixtures.
5. Measure the case it is for: a prelude-only change, re-run `run.sh`.

## Tests that must fail without the design

- An inconsistent axiom outside every slice: the per-file run proves
  everything; the slices must not prove the method that does not hold.
- An axiom over `Ref` alone (`forall r: Ref :: r == null`): kept in every
  slice, so a proof relying on it still holds and one hurt by it fails.
- Change only a callee's contract: the caller's slice key changes.
- Change an unrelated method's body: the caller replays.
- A slice missing a dependency: backend error, reported, never a pass.

## Cost and risk

- More, smaller Silicon runs: per-run overhead is what warm JVMs remove;
  Silicon's per-method parallelism moves to running slices side by side.
- Vacuity and body probes are files too: they slice the same way.
- Biggest risk: a monotonicity case missed. Mitigation: the refusal list,
  the parity run, and a blind challenger on the argument before default.

## Expected gain (estimate)

Prelude or helper change: from ~1h45 to the methods that use what changed,
likely minutes. Unchanged rounds stay as today (~35 min, of which 20 is
`testdata/longstring.gno`, fixed separately).
