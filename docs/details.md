# gnoprove in detail

The short overview is in [README.md](../README.md).

## Status

`gnoprove` translates `gno.land/p`, `gno.land/r`, and `gnovm/stdlibs` to Viper and checks them with Silicon (default) or Carbon (`-backend carbon`). Every proof records a certificate naming its verdict, coverage, and every assumption it rests on.

- **Cross-package mutation soundness:** Contract-less calls into another package havoc all reachable heap state (pointers, slices, maps, structs, and interfaces) or refuse by name when reach cannot be bounded (`TestOpaque*`, `TestForget*`).
- **Checked metrics:** Coverage and oracle counts live in [docs/coverage.md](coverage.md), Silicon/Carbon agreement in [docs/backends.md](backends.md), and the Wave 1–7 proof-depth breakdown in [docs/wave-tiers.md](wave-tiers.md).
- **Working on the tool:** [AGENTS.md](../AGENTS.md) holds build/test rules and [docs/design.md](design.md) explains the architecture and encoding.

## Contents

- [docs/guide.md](guide.md) — install, CLI usage, certificates, cache, and external repos
- [docs/specs.md](specs.md) — writing specifications, the ten shapes, and `speclib/` modules
- [docs/language.md](language.md) — generated clause, module, and refusal reference
- [docs/design.md](design.md) — translation pipeline, Viper encoding, and soundness rules
- [docs/trust.md](trust.md) — written trust statement (TCB, assumptions, output lines, and pinning tests)
- [docs/vm-core.md](vm-core.md) — GnoVM core subset rules and graded verdicts (`proved` vs `conditional`)
- [docs/stability.md](stability.md) — core vs experimental CLI flags and verdict rules
- [docs/benchmarks.md](benchmarks.md) — speed and container peak-RAM baseline on standard `ubuntu-24.04` CI runners
- [SECURITY.md](../SECURITY.md) — reporting wrong proofs, advisories, version bumps, and void certificates
- [docs/coverage.md](coverage.md) — VM oracle coverage and the checked coverage block
- [docs/backends.md](backends.md) — Silicon vs Carbon agreement table
- [docs/wave-tiers.md](wave-tiers.md) — honest proof-depth classification across Waves 1–7
- [docs/rules.md](rules.md) — one-page flag glossary and AI/audit workflow
- Here: [What it does not promise](#what-it-does-not-promise), [Where it stands](#where-it-stands)

## What it does not promise

Read this before trusting an answer.

- **A proof is only as strong as its specification.** A function with `ensures true` or framing-only postconditions proves memory/permission framing, not functional correctness. Always inspect the sidecar `.spec.gno` or check [docs/wave-tiers.md](wave-tiers.md) and run `gnoprove -mutate` to measure specification strength.
- **The generated Viper is a model of Gno.** If the model disagrees with the VM, the prover will prove the wrong thing. Every shipped `speclib/` contract is tested against the real GnoVM via `scripts/check-premises.sh`, and inter-realm semantics are cross-checked against `gnovm`'s own test suite (`oracle/FILETESTS`, `oracle/EXPOSURE_GEN`, `oracle/EXPOSURE_DYN`, and `filetests/loopholes.txt`).
- **Certificates issued by `v0.6.2` or earlier are void**, those kept in this repository included, until re-issued ([CHANGELOG.md](../CHANGELOG.md)).
- **Four pre-fix legacy certificates remain unproved:** `testdata/certs/dao-govdao.json`, `testdata/certs/dao-proxy.json`, `testdata/certs/grc20factory.json`, and `testdata/certs/names-namereg.json` were issued before the 2026-11-12 cross-package opaque-call havoc fix and fail `-recheck` until their foreign calls carry VM-tested contracts and they are re-issued. The `wugnot` and `dao` certificates were re-issued with `v0.7.2` and say `FAILED`.
- **Assumed premises and uninterpreted operations:**
  - `speclib/` contracts (`assume func`, `assume pure func`) are trusted premises listed on the `PREMISES` / `READS` lines of every run and certificate.
  - Bitwise operations (`&`, `|`, `^`, `<<`, `>>`) and floating-point arithmetic/equality (`fEq`, `fRound32`) are uninterpreted.
  - Sized integers wrap (`wrapI64`, `wrapU64`, `wrapI8`, ...), matching the GnoVM; overflow is not an error unless `-check-overflow` is passed.
  - Parameters are assumed to fit their Go integer width; values read from the heap are not unless stated in a contract.
- **A pointer converted to another type:** after `*(*my)(p) = 3` the GnoVM gives the place `p` leads to the type `my`, so even `*p == 3` is false. Such a conversion is refused in the package and in library code it may reach. A caller outside the run may still hand in a pointer whose place was changed that way: that is assumed not to happen.
- **A rune constant with an int constant:** `'a' + 1` has the type `int` on the GnoVM and `rune` in Go. Where that type matters (`x := 'a' + 1`, an `any`), the function is refused; write `rune('a') + 1`.
- **Outside the model:** Gas metering, on-chain persistence/storage limits, concurrency, and `recover()` are not modelled. Termination is proved only for functions with a `decreases` measure (unannotated functions are proved for partial correctness only, noted on the `TERMINATES` line).
- **Refusals:** Constructs the model cannot safely approximate (such as recursive/unbounded opaque reaches, `recover()`, unsupported promoted-field writes, or `cur`-calls to foreign crossing methods) are refused by name rather than guessed. See [language.md#refusals](language.md#refusals).

## Where it stands

Three corpora: `examples/gno.land/p` (libraries), `examples/gno.land/r` (realms), and `gnovm/stdlibs`. Annotated excerpts live under [`corpus/`](../corpus/), and zero-edit Wave 1–7 proofs live under [`examples/`](../examples/) (summarized in [docs/wave-tiers.md](wave-tiers.md)).

Front-end rows (marked `checked`) are at gno corpus `0b32dcfaf`; `sh scripts/check-readme.sh` re-derives them with `-report` and fails on any difference.
Backend rows are stamped `e8177a4`, before the v0.7.0 soundness fixes, so today's counts may be lower: only a `-check` measure reproduces them.

```
                          p/ (libraries)  r/ (realms)     stdlibs
packages                      94              62              51             checked
  no refusals at all          36              26              22             checked
  once callbacks bound        36              26              22             checked
files                        230             163             161             checked
  parsed                     230             163             161             checked
  translated                 136  (59.1%)     75  (46.0%)     96  (59.6%)    checked
functions                   1862            1137            1605             checked
  translated                1506  (80.9%)    715  (62.9%)   1235  (76.9%)    checked
the backend, at the stamp (percentages are of that measure's own counts)
  files checked              137              77              96             `e8177a4`
  functions well-formed     1499 (100.0%)    834  (99.9%)   1136  (93.7%)    `e8177a4`
files the backend accepts
  verifies                    77              43              62             `e8177a4`
  fails for want of specs     60              33              33             `e8177a4`
  ill-typed (our fault)        0               0               0             `e8177a4`
  parse error (our fault)      0               0               1             `e8177a4`
  backend fault (our fault)    0               1               0             `e8177a4`
  internal fault (our fault)   0               0               0             `e8177a4`
```

Inter-realm filetest agreement (`sh scripts/check-filetests.sh`, `oracle/FILETESTS`, with known-open VM loopholes tracked in `filetests/loopholes.txt`):

```
filetests   agree 167 of 182 scored, disagree 15, other 287   of 469 rows (390 distinct files)   `0b32dcfaf`
```

All 15 are refusals of code the VM runs (over-strict); none is a proof of something the VM breaks.

`translated` only means Viper came out; **`well-formed`** means the backend accepted the file; neither means *verified* without a meaningful specification.
