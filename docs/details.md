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
- [docs/coverage.md](coverage.md) — VM oracle coverage and the checked coverage block
- [docs/backends.md](backends.md) — Silicon vs Carbon agreement table
- [docs/wave-tiers.md](wave-tiers.md) — honest proof-depth classification across Waves 1–7
- [docs/rules.md](rules.md) — one-page flag glossary and AI/audit workflow
- Here: [What it does not promise](#what-it-does-not-promise), [Where it stands](#where-it-stands)

## What it does not promise

Read this before trusting an answer.

- **A proof is only as strong as its specification.** A function with `ensures true` or framing-only postconditions proves memory/permission framing, not functional correctness. Always inspect the sidecar `.spec.gno` or check [docs/wave-tiers.md](wave-tiers.md) and run `gnoprove -mutate` to measure specification strength.
- **The generated Viper is a model of Gno.** If the model disagrees with the VM, the prover will prove the wrong thing. Every shipped `speclib/` contract is tested against the real GnoVM via `scripts/check-premises.sh`, and inter-realm semantics are cross-checked against `gnovm`'s own test suite (`oracle/FILETESTS`, `oracle/EXPOSURE_GEN`, `oracle/EXPOSURE_DYN`, and `filetests/loopholes.txt`).
- **Six pre-fix legacy certificates remain unproved:** `testdata/certs/dao-govdao.json`, `testdata/certs/dao-proxy.json`, `testdata/certs/grc20factory.json`, `testdata/certs/names-namereg.json`, `corpus/gno.land/r/gnoland/wugnot/wugnot.cert.json`, and `corpus/gno.land/r/gov/dao/dao.cert.json` were issued before the 2026-11-12 cross-package opaque-call havoc fix and fail `-recheck` until their foreign calls carry VM-tested contracts and they are re-issued.
- **Assumed premises and uninterpreted operations:**
  - `speclib/` contracts (`assume func`, `assume pure func`) are trusted premises listed on the `PREMISES` / `READS` lines of every run and certificate.
  - Bitwise operations (`&`, `|`, `^`, `<<`, `>>`) and floating-point arithmetic/equality (`fEq`, `fRound32`) are uninterpreted.
  - Sized integers wrap (`wrapI64`, `wrapU64`, `wrapI8`, ...), matching the GnoVM; overflow is not an error unless `-check-overflow` is passed.
  - Parameters are assumed to fit their Go integer width; values read from the heap are not unless stated in a contract.
- **Outside the model:** Gas metering, on-chain persistence/storage limits, concurrency, and `recover()` are not modelled. Termination is proved only for functions with a `decreases` measure (unannotated functions are proved for partial correctness only, noted on the `TERMINATES` line).
- **Refusals:** Constructs the model cannot safely approximate (such as recursive/unbounded opaque reaches, `recover()`, unsupported promoted-field writes, or `cur`-calls to foreign crossing methods) are refused by name rather than guessed. See [language.md#refusals](language.md#refusals).

## Where it stands

Three corpora: `examples/gno.land/p` (libraries), `examples/gno.land/r` (realms), and `gnovm/stdlibs`. Annotated excerpts live under [`corpus/`](../corpus/), and zero-edit Wave 1–7 proofs live under [`examples/`](../examples/) (summarized in [docs/wave-tiers.md](wave-tiers.md)).

Front-end rows (marked `checked`) are at gno corpus `7c0d7e340`; `sh scripts/check-readme.sh` re-derives them with `-report` and fails on any difference.
Backend rows are stamped `94172c7`, not re-derived: only a `-check` measure reproduces them.

```
                          p/ (libraries)  r/ (realms)     stdlibs
packages                      94              58              50             checked
  no refusals at all          72              44              26             checked
  once callbacks bound        72              44              26             checked
files                        230             159             160             checked
  parsed                     230             159             160             checked
  translated                 202  (87.8%)    143  (89.9%)    111  (69.4%)    checked
functions                   1941            1227            1608             checked
  translated                1886  (97.2%)   1193  (97.2%)   1377  (85.6%)    checked
the backend, at the stamp (percentages are of that measure's own counts)
  functions well-formed     1880  (99.7%)   1195 (100.0%)   1300  (94.4%)    `94172c7`
files the backend accepts
  verifies                    82              54              66             `94172c7`
  fails for want of specs    120              89              45             `94172c7`
  ill-typed (our fault)        0               0               0              `94172c7`
  parse error (our fault)      0               0               0              `94172c7`
  backend fault (our fault)    0               0               0              `94172c7`
  internal fault (our fault)   0               0               0              `94172c7`
```

Inter-realm filetest agreement (`sh scripts/check-filetests.sh`, `oracle/FILETESTS`, with known-open VM loopholes tracked in `filetests/loopholes.txt`):

```
filetests   agree 166 of 166 scored, disagree 0, other 207   of 373 rows (297 distinct files)   `7c0d7e340`
```

`translated` only means Viper came out; **`well-formed`** means the backend accepted the file; neither means *verified* without a meaningful specification.
