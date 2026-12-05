# gnoprove

## TL;DR — Install & Usage

**Requirements:** Go 1.23+, Docker (runs the pinned Viper/Silicon verifier).

```sh
# 1. Install (or grab a prebuilt binary from GitHub Releases)
go install github.com/ltzmaxwell/gnoprove@latest

# Optional: download pinned Z3 into ~/.gnoprove/z3/bin (auto-detected when installed)
curl -fsSL https://raw.githubusercontent.com/ltzmaxwell/gnoprove/main/get-z3.sh | sh

# 2. Audit any annotated .gno file (verify + vacuity + strict-ai + auto-fold + counterexample)
gnoprove -audit -warm path/to/file.gno

# 3. Zero-edit verification: keep rules in a separate .spec.gno file (or scan unannotated code with -auto-frame)
gnoprove -audit -warm -check-overflow -spec specs/vesting.spec.gno vesting.gno
gnoprove -auto-frame -check-overflow -verify -vacuity -counterexample -warm path/to/unannotated.gno

# 4. CI / IDE integration: SARIF 2.1.0, JSON, runnable GnoVM repro, or GitHub Action (`uses: ltzmaxwell/gnoprove@main`)
gnoprove -audit -warm -check-overflow -sarif -repro path/to/file.gno
gnoprove -init   # scaffolds .github/workflows/gnoprove-audit.yml + .gnoprove/SKILL.md
```

Write promises as `//@` comments directly above Gno functions or out-of-band in `-spec` files — your `.gno` realm runs unchanged on GnoVM.

**AI Realm Coding + Proof Walkthrough:** See [docs/ai-workflow.md](docs/ai-workflow.md) for a full end-to-end example where an AI writes a DAO grant-vesting realm, `gnoprove` catches a solvency bug with a concrete counterexample, and the fixed realm verifies 100% under `-strict-ai` and passes `gno test` on GnoVM.

**Plain-English Flag & Terms Glossary:** See [docs/rules.md#5-plain-english-flag--terms-glossary](docs/rules.md#5-plain-english-flag--terms-glossary) for one central reference explaining every flag (`-warm`, `-sarif`, `-strict-ai`, `-vacuity`, `-spec`, `-auto-frame`, `-repro-run`, etc.).

## Overview

gnoprove proves that Gno code keeps its promises. You write what a function
promises in a `// @` comment above it; gnoprove checks that the promise holds
for **every** input and every caller, not only the ones a test happens to try.

Smart contracts hold money and ownership, and they cannot be patched quietly
once deployed. That changes what a check should optimize for:

| Testing | gnoprove |
| --- | --- |
| Checks the inputs you thought of | Covers every input the promise allows |
| Shows what changed | Also proves what did *not* change (no third balance touched) |
| A green run says "these cases passed" | A certificate says "proved, resting on exactly these assumptions" |
| Cheap to write, cheap to run | Costs effort once, when the code is written; the guarantee lasts |

Writing promises is work. That trade is worth making for contract code, and
it gets cheaper as agents write more of the code and the promises with it.

gnoprove is early research code, not yet released. This
note shows what it can do today through six worked cases.

## How gnoprove works

A **contract** is the promise above a function: what it needs (`requires`),
what is true when it returns (`ensures`), and which data it may touch. The
program runs unchanged on the Gno VM; contracts are comments.

gnoprove reads the Gno file with Go's own parser and type checker, translates
the code and its contracts into [Viper](https://viper.ethz.ch), a checking
language from ETH Zurich, and runs two independent Viper checkers (Silicon and
Carbon) on the result. Gno's own rules come along: which realm may write which
data, calls between realms, panics.

Every proof writes a **certificate**: the verdict, and every assumption the
proof rests on. Each assumption about how the Gno VM behaves has a test that
runs the real VM. When a piece of code is outside what the model handles
safely, gnoprove **refuses it by name** instead of guessing.

## Example

From the `ownable` golden case (`gno.land/p/nt/ownable/v0`).

### Write the contract

```go
// @ nopanic
// @ requires o != nil ==> reads(o.owner)
// @ ensures  o != nil ==> reads(o.owner) && result == (addr == o.owner)
// @ ensures  o != nil ==> o.owner == old(o.owner)
// @ ensures  o == nil ==> result == false
func (o *Ownable) OwnedBy(addr address) bool {
	if o == nil {
		return false
	}
	return addr == o.owner
}
```

It promises four things: it always returns (`nopanic`), it answers whether
`addr` is the owner, it leaves the owner unchanged, and a nil `Ownable` owns
nothing.

### Prove it

```sh
gnoprove -verify -vacuity docs/golden/ownable/ownable.gno
```

All four functions are proved. `-vacuity` also checks that the assumptions do
not contradict each other, since a proof resting on contradictory assumptions
would prove anything.

### Break it, and see it caught

Change one line, `return addr == o.owner` to `return addr == address("")`:

```
Postcondition of Ownable_OwnedBy might not hold.
Assertion res0 == (addr == o.Ownable_owner) might not hold.
```

### Check it against the VM

The same files run on the real Gno VM. The proof and the machine must agree:
the broken copy fails its VM test too.

## What we have now: six golden cases ([docs/golden](docs/golden))

| Case | What is proved | Broken copies caught |
| --- | --- | --- |
| [avl](docs/golden/avl/README.md) | reads answer correctly; writes keep the tree ordered, sized and balanced (20 of 20 functions) | 7 |
| [grc20](docs/golden/grc20/README.md) | the ledger's books stay consistent across all six methods (10 of 10) | 9 |
| [grc721](docs/golden/grc721/README.md) | the read functions return the stored owner or approval, or the right error (8 of 8) | 4 |
| [ownable](docs/golden/ownable/README.md) | the constructor stores the owner; the reads report it (4 of 4) | 5 |
| [escrow](docs/golden/caught/README.md) | what the escrow holds always equals the sum of open deposits (4 of 4) | 4 |
| [crossrealm](docs/golden/crossrealm/README.md) | realm A's rule holds whatever realm calls it; realm B cannot write A's data | 6 |

Some cases also keep a copy that gnoprove says it *cannot* prove, to show
where it stops. The cases cover excerpts of the packages, not whole packages, and
their certificates say so.

## Notes

- **Cross-package mutation soundness:** fixed — when a pointer, slice, or map
  is passed to a contract-less foreign function, gnoprove now forgets reachable
  facts (or refuses unbounded reaches) rather than assuming no mutation. Older
  certificates whose foreign calls lack contracts fail `-recheck` until those
  calls are specified and re-certified.
- Proofs cover excerpts; whole-package proofs are next.
- The full list of limits: [What it does not promise](docs/details.md#what-it-does-not-promise).

## Quickstart (Audit, CI & AI Loop)

```sh
# 1. Scaffold CI SARIF workflow + AI skill in any Gno repository:
gnoprove -init .

# 2. Run a full security audit (-verify -vacuity -strict-ai -auto-fold -counterexample)
#    using a persistent warm Silicon container (~2.75x faster) + live GnoVM repro:
gnoprove -audit -warm -output-json -repro-run path/to/realm.gno

# 3. Emit SARIF 2.1.0 for GitHub Code Scanning / CI:
gnoprove -audit -sarif path/to/realm.gno > gnoprove.sarif
```

More: [docs/ai-workflow.md](docs/ai-workflow.md) (end-to-end AI realm coding + out-of-band `-spec` + Silicon proof walkthrough),
[docs/rules.md](docs/rules.md) (1-page rules, ergonomics, `-audit`/`-sarif`, and AI workflow),
[examples/verified/](examples/verified/) (verified realm templates + CI workflow in [docs/ci-audit.yml](docs/ci-audit.yml)),
[docs/details.md](docs/details.md) (status, contents, limits, where it stands),
and [docs/guide.md](docs/guide.md) (install and use).
