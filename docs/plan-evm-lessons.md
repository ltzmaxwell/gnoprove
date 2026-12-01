# What to take from EVM verification

Plan items drawn from comparing gnoprove with Certora, Kontrol/KEVM, Halmos
and hevm. Only the transferable parts; not a full roadmap.

## The framing that changed

The soundness limit is not the prover. It is the hand-written model: Silicon
never sees Gno, only the generated `.vpr`. Every EVM tool hand-writes its
model too, so the method is not what separates them. What separates them is
**how small the thing being modelled is** and **whether something outside the
model checks it**. An automatic translator addresses neither.

Correct target: not "the translation is correct" — the model is abstract on
purpose — but **over-approximation**:

    for every program P and input I:
        behaviours(GnoVM, P, I)  ⊆  behaviours(model, P)

Allowing more than the VM costs precision. Allowing less costs soundness.
Only search in the second direction.

## P1 — Conformance harness against GnoVM

The one that buys trust. Kontrol's credibility comes from KEVM running
against `ethereum/tests`, not from its logic.

No second GnoVM is needed, and an abstract model cannot have one. Ethereum
needed KEVM because it had no single executable authority; GnoVM already is
that authority. So skip the KEVM-shaped work and do membership checking:

    pre, post := runOnGnoVM(P, I)        # the truth
    vpr       := translate(P)            # the model
    Silicon:  assume pre; run model; assert state != post
      assertion FAILS   -> model admits real behaviour (healthy)
      assertion VERIFIES-> model excludes it -> under-approximation -> bug

Inverted reading, same shape as the existing vacuity probes.

Three parts, none optional:

- **Generator per construct, not a corpus.** Real packages walk common paths.
  Hand-written rules break on edges: empty slice, nil receiver, shadowed
  name, `append` at capacity, a closure assigning a captured variable.
- **Per-rule coverage.** "200 packages tested" is meaningless if forty rules
  were never reached. Instrument the translator to report which rules fired.
- **Real packages as a secondary smoke test only.**

## P2 — Make each construct's encoding callable in isolation

Design prerequisite for P1. Today the encoding is reachable only by
translating a whole file, so no harness can ask one question about one rule
with a concrete pre/post state. This is the real architectural gap, and it is
what K gets right: it keeps the semantics separate from the prover.

## P3 — Gobra as a cheap differential oracle

For the Go-shaped subset, run the same annotated file through Gobra and
gnoprove and compare. The image is already pulled and `// @` is their syntax.

Limits, stated up front: Gobra is not a VM, so this compares two models, not
a model against the truth. If encodings were taken from Gobra's papers the
errors are correlated. Supplements P1; cannot replace it.

## P4 — Build the ladder

One specification, consumed by engines of increasing strength, is EVM's
adoption architecture: fuzzing → bounded symbolic (Halmos) → deductive
(Certora) → full semantics (Kontrol). Stages share the Foundry test format,
so the same text flows through and high cost is paid only where it is worth
paying.

gnoprove is a single rung at the expensive end with its own notation — the
Certora position, including its adoption cost.

- Bottom rung already exists: `gno test`.
- **Missing middle: run `_test.gno` on symbolic inputs.** Halmos's whole
  strategy is "no new language, symbolically execute the tests you have".
  Probably the shortest path to anyone outside us using this.

## P5 — Keep publishing unsoundness, and formalise it

Certora publishes its unsound settings. The certificates already carry
premises, assumed contracts and vacuity. Next step: state the
over-approximation claim for **each abstraction** explicitly, as the README
already does for uninterpreted `typeOf` — "what is lost is precision about
which arm runs, not soundness."

## P6 — Keep the model small on purpose

Complexity is a budget we control, not only a condition inherited. Every
refusal and every abstraction keeps the model checkable, and the harness cost
scales with model size.

**Explicit non-goal: "handles all of Gno".** Translating everything grows the
unchecked surface and lowers soundness. The mature tool covers a deliberately
chosen subset with a harness proving over-approximation on that subset.

## P7 — Match Gobra's specification syntax

It is the de-facto standard for Go verification. Every divergence costs
readers, transferable papers, and the P3 oracle. Diverge only where Gno
genuinely differs.

## Do not do

- **Fork Gobra.** It carries its own Go front end; gnoprove parses with
  `gnolang.Go2Gno`, the same AST GnoVM runs. A fork makes the model gap
  worse, not better.
- **Write Gno semantics in K, Coq or Ott.** A second definition to reconcile
  with GnoVM, which is already the authority. Multi-year, wrong road here.
- **Try to derive the translation from GnoVM's evaluator.** It relocates the
  hand-written step rather than removing it, and a faithful model would be
  sound and useless — the prover would drown in it.

## Advantages to preserve

- **No compiler between the proof and what executes.** Certora must model
  what `solc` produced; we parse the AST GnoVM runs. Do not give this up.
- **The specification lives inside the source**, so one hash covers code and
  contract. CVL is a separate file with nothing binding it to a deployment.
- **Viper is the right target for Gno**, not a copy of Gobra's choice: Gno
  has pointers, aliasing slices, closures over cells. Framing is the hard
  part, and permissions are built for it. EVM has no heap, which is also part
  of why its model is small enough to hand-write safely.

## Out of scope for this section

Realms, gas and persistence stay unmodelled; no amount of harness work
extends the model to them. Authorization and reentrancy are tracked
separately — both are within-transaction properties, so neither needs the
persistence model.
