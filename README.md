# gnoprove

> **Attribution & License:** `gnoprove` is built on [**gno.land**](https://gno.land) (`gnolang/gno`) and licensed under the **GNO Network General Public License (GNGL v6)**, including the **gno.land Strong Attribution** terms — see [`LICENSE.md`](LICENSE.md) and [`NOTICE`](NOTICE).

## TL;DR — Install, Run & Integrate

![gnoprove AI Realm Verification Loop](docs/assets/ai-workflow-demo.gif)
*Prefer a pause/scrub timeline? Open [docs/assets/ai-workflow-demo.mp4](docs/assets/ai-workflow-demo.mp4).*

**Requirements:** Go 1.25+, plus either Docker (default, runs the pinned solver image) or a local JVM + Silicon (`./get-solver.sh`, run with `-local`). Check your setup anytime with `gnoprove -doctor`.

### 1. Install (once)

```sh
# Install gnoprove (or grab a prebuilt binary from GitHub Releases)
go install github.com/ltzmaxwell/gnoprove@latest

# Download the pinned Z3 solver into ~/.gnoprove/z3/bin (auto-detected)
curl -fsSL https://raw.githubusercontent.com/ltzmaxwell/gnoprove/main/get-z3.sh | sh

# Optional: no-Docker local Silicon solver (for -local)
curl -fsSL https://raw.githubusercontent.com/ltzmaxwell/gnoprove/main/get-solver.sh | sh
gnoprove -doctor
```

### 2. Instant Zero-Spec Scan, Sidecar Proofs, Mutation Strength & IDE LSP

```sh
# 0. Instant (zero-Docker, zero-spec) security & gas-DoS scan (CLI / -sarif / -output-json)
gnoprove -scan path/to/pkg

# 1. Generate a starter companion rules file (.spec.gno) for any .gno file or package (zero edits to source)
gnoprove -init-spec -o path/to/file.spec.gno path/to/file.gno

# 2. Check an UNMODIFIED .gno file or package using its separate rules file (-spec); iterate fast with -func / -profile
gnoprove -audit -warm -check-overflow -spec path/to/file.spec.gno path/to/pkg
gnoprove -verify -vacuity -warm -func Transfer,Mint -profile -spec path/to/file.spec.gno path/to/pkg

# 3. Check a multi-realm repo (including compositional depends_on / export_spec) declared in gnoprove.toml
gnoprove -config gnoprove.toml

# 4. Measure how strong your .spec.gno rules are via multi-file mutation testing (-mutate)
gnoprove -mutate -warm -strict-ai -auto-fold -spec path/to/file.spec.gno path/to/pkg

# 5. Start the JSON-RPC 2.0 Language Server for VS Code / Neovim / Zed (see editors/vscode/)
gnoprove -lsp
```

*(If your file imports Gno stdlibs or `gno.land/...` packages, run inside a `gno` checkout or pass `GNOROOT=/path/to/gno`.)*

### 3. Integrate into an external repository (e.g. `gnolang/gno` or your realm repo)

Drop the reusable GitHub Action into `.github/workflows/gnoprove.yml` (uploads findings to **Security -> Code scanning** via SARIF):

```yaml
- uses: ltzmaxwell/gnoprove@main
  with:
    config: gnoprove.toml            # or pass `target: path/to/realm.gno` + `spec: ...`
    warm: 'true'                     # reuse one solver container across targets
    upload-sarif: 'true'             # show alerts on PR diffs
```

Or run `gnoprove -init .` inside any Gno repository to scaffold `gnoprove.toml`, the CI workflow, and `.gnoprove/SKILL.md` automatically.

**Where to read next (central docs):**
- **Every flag & term in plain English:** [docs/rules.md#5-plain-english-flag--terms-glossary](docs/rules.md#5-plain-english-flag--terms-glossary)
- **End-to-end AI realm coding + proof walkthrough:** [docs/ai-workflow.md](docs/ai-workflow.md)
- **Full install, cache & external-repo guide:** [docs/guide.md](docs/guide.md)

## Overview

gnoprove proves that Gno code keeps its promises. You write contracts and
invariants in a **separate `.spec.gno` sidecar file** (zero edits to production
`.gno` code) — or inline in `// @` comments if you prefer; gnoprove checks that
they hold for **every** input and every caller, not only the ones a test
happens to try.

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

`gnoprove` ships **62 GnoVM-oracle-verified specification modules** (`speclib/`), **mutation-strength testing (`-mutate`)**, **rules files for 70 unmodified upstream `gnolang/gno` packages & realms** (`examples/gno.land/{p,r}` at `GNO_COMMIT`: 661 annotated / 671 source functions; [which of them prove today](#rules-for-70-upstream-gnolanggno-packages)), **Lean 4 mechanizations of GnoVM interrealm PRs #6495, #6580, and #6062 (`examples/lean-spike/`)**, and an MCP server (`cmd/gnoprove-mcp`). `scripts/check-readme.sh` re-derives the counts on this page.

## How gnoprove works

A **contract** states what a function needs (`requires`), what holds on return
(`ensures`), which data stays framed (`preserves`, `owns(*p)`, `reads(a, b, 1/4)`),
and package-wide `invariant` / `rule` properties. Production `.gno` files run
unchanged on the Gno VM: contracts live either in a separate `.spec.gno` sidecar
file (`-spec`) so implementation files stay clutter-free, or inline in `// @`
comments.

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

From upstream [`gno.land/p/nt/ownable/v0`](examples/wave1/specs/ownable.spec.gno) — proved with **zero edits** to the `.gno` source using a companion `.spec.gno` sidecar file:

### Write the companion rules file (`ownable.spec.gno`)

```go
package ownable

// @ use "std/realm"
// @ use "std/address"

// @ ensures result != nil && owns(*result) && result.owner == addr
func NewWithAddress(addr address) *Ownable

// @ preserves o != nil ==> reads(o.owner, 1/4)
// @ ensures   result == (o != nil && addr == o.owner)
func (o *Ownable) OwnedBy(addr address) bool

// @ preserves o != nil ==> owns(o.owner)
// @ ensures   result == nil ==> o != nil && callerOf(rlm) == old(o.owner) && o.owner == newOwner && newOwner.IsValid()
// @ ensures   result != nil && o != nil ==> unchanged(o.owner)
func (o *Ownable) TransferOwnership(_ int, rlm realm, newOwner address) error
```

`// @ preserves` avoids duplicating `requires`/`ensures`, `owns(*result)` frames every field of a returned struct pointer at once, and `unchanged(o.owner)` states frame preservation concisely. (Because `rlm.IsCurrent()` is an uninterpreted havoc stub in non-realm `p/` packages, `TransferOwnership` and `DropOwnership` prove authorization safety and unchanged-on-error framing rather than liveness that a valid call returns `nil`. You can also place the same `// @` clauses inline above functions, as in [`docs/golden/ownable/ownable.gno`](docs/golden/ownable/ownable.gno).)

### Prove it

```sh
# Zero-edit sidecar proof against unmodified upstream ownable/v0:
gnoprove -verify -vacuity -spec examples/wave1/specs/ownable.spec.gno $GNOROOT/examples/gno.land/p/nt/ownable/v0

# Or prove the self-contained inline golden case directly:
gnoprove -verify -vacuity docs/golden/ownable/ownable.gno
```

All functions are proved. Both runs say `conditional`, not `verified`: the word `verified` is kept for
programs inside the [tested range](docs/vm-core.md#2-the-tested-range), the part of Gno on which this
tool is tested most, and the run names what lies outside. `-vacuity` also checks that the assumptions do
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

## Rules for 70 Upstream `gnolang/gno` Packages

Seven waves of 10 packages from `examples/gno.land/{p,r}`. The upstream source is not changed:
the promises sit in separate rules files, run with `-strict-ai`, `-vacuity` and `-auto-fold`.

<!-- wave-status:begin -->
**48 of 70 packages prove today (449 Viper methods). The other 22 do not, and nothing on this page claims they do.**

| Wave | Prove today | Do not prove today |
| --- | ---: | --- |
| [Wave 1](examples/wave1/README.md) | 7 of 10 | `p/nt/ownable/exts/authorizable/v0` (`failed`), `p/moul/once/v0` (`failed`), `r/gnoland/wugnot` (`strict_ai_rejected`) |
| [Wave 2](examples/wave2/README.md) | 7 of 10 | `p/nt/combinederr/v0` (`strict_ai_rejected`), `p/moul/txlink/v0` (`strict_ai_rejected`), `r/demo/defi/foo20` (`strict_ai_rejected`) |
| [Wave 3](examples/wave3/README.md) | 8 of 10 | `r/sys/names` (`strict_ai_rejected`), `p/nt/markdown/foreign/v0` (`strict_ai_rejected`) |
| [Wave 4](examples/wave4/README.md) | 9 of 10 | `p/demo/tests/v0` (`strict_ai_rejected`) |
| [Wave 5](examples/wave5/README.md) | 8 of 10 | `r/sys/namereg/v0` (`strict_ai_rejected`), `r/tests/vm/tests_foo` (`failed`) |
| [Wave 6](examples/wave6/README.md) | 4 of 10 | `r/gnoland/blog` (`strict_ai_rejected`), `r/tests/vm/crossrealm_f` (`failed`), `p/nt/grc721/royalty/v0` (`failed`), `p/nt/grc721/metadata/v0` (`failed`), `p/nt/grc721/enumerable/v0` (`failed`), `p/demo/tests/launderattack/v0` (`strict_ai_rejected`) |
| [Wave 7](examples/wave7/README.md) | 5 of 10 | `p/nt/accesscontrol/v0` (`refused`), `p/samcrew/tablesort/v0` (`refused`), `r/demo/closuretest` (`vacuous`), `r/nt/grc20reg/v0` (`strict_ai_rejected`), `r/gnoland/coins` (`strict_ai_rejected`) |

Why a package does not prove: `failed`: the prover cannot prove a rule; `refused`: gnoprove does not translate part of the code; `strict_ai_rejected`: a rule rests on code nobody proved; `vacuous`: a rule can never apply, so it proves nothing.
<!-- wave-status:end -->

How much each rules file promises, proved or not ([per-package table](docs/wave-tiers.md), derived by `scripts/audit_tiers.go`):
- **Tier 1 — Functional (34 pkgs):** at least 60% of functions promise a result, and at most 15% promise nothing (`ensures true`).
- **Tier 2 — Mixed (24 pkgs):** some result promises, some that only say what stays unchanged, such as `p/nt/fixed/v0` (42 functional + 17 `ensures true` helpers) and `p/onbloc/int256/v0` (not bit-exact 256-bit arithmetic).
- **Tier 3 — Smoke (12 pkgs):** at least half the functions promise nothing (`ensures true`).

Across all 70: `389` functional, `191` framing/shape-only, `81` `ensures true`, of `661` annotated functions.

| Wave | Packages | `p/` | `r/` | Source functions (annotated) |
| --- | ---: | ---: | ---: | ---: |
| [Wave 1](examples/wave1/README.md) | 10 | 7 | 3 | 71 (67) |
| [Wave 2](examples/wave2/README.md) | 10 | 6 | 4 | 81 (81) |
| [Wave 3](examples/wave3/README.md) | 10 | 6 | 4 | 51 (51) |
| [Wave 4](examples/wave4/README.md) | 10 | 5 | 5 | 107 (107) |
| [Wave 5](examples/wave5/README.md) | 10 | 3 | 7 | 88 (87) |
| [Wave 6](examples/wave6/README.md) | 10 | 6 | 4 | 102 (97) |
| [Wave 7](examples/wave7/README.md) | 10 | 7 | 3 | 171 (171) |
| **Total** | **70** | **40** | **30** | **671 (661)** |

Reproduce any wave against a clean `gnolang/gno` checkout:

```sh
GNOROOT=/path/to/gno gnoprove -config examples/wave7/gnoprove.toml -warm -report-md examples/wave7/REPORT.md
```

## Mechanized GnoVM Security Proofs in Lean 4 ([examples/lean-spike](examples/lean-spike/README.md))

Checked with zero `sorry`s in CI (`.github/workflows/ci.yml`):
- [`Interrealm6495.lean`](examples/lean-spike/Interrealm6495.lean) — Whole mechanization of **Gno PR #6495** (31 theorems: storage=authority, borrowing/loans, `IsCurrent`, `Realm.Sub`, panic unwind, end-to-end soundness).
- [`InterrealmV3_6580.lean`](examples/lean-spike/InterrealmV3_6580.lean) — Whole mechanization of **Gno PR #6580** (39 theorems: interrealm v3).
- [`OriginSendBankerPin.lean`](examples/lean-spike/OriginSendBankerPin.lean) — **Gno PR #6062** `OriginSend` banker lifetime & treasury solvency (10 theorems).

## Six Golden Mutation Suites ([docs/golden](docs/golden))

| Case | What is proved | Broken copies caught |
| --- | --- | --- |
| [avl](docs/golden/avl/README.md) | reads answer correctly; writes keep the tree ordered, sized and balanced (20 of 20 functions) | 7 |
| [grc20](docs/golden/grc20/README.md) | the ledger's books stay consistent across all six methods (10 of 10) | 9 |
| [grc721](docs/golden/grc721/README.md) | the read functions return the stored owner or approval, or the right error (8 of 8) | 4 |
| [ownable](docs/golden/ownable/README.md) | the constructor stores the owner; the reads report it (4 of 4) | 5 |
| [escrow](docs/golden/caught/README.md) | what the escrow holds always equals the sum of open deposits (4 of 4) | 4 |
| [crossrealm](docs/golden/crossrealm/README.md) | realm A's rule holds whatever realm calls it; realm B cannot write A's data (4 of 4) | 6 |

Some golden cases also keep a copy that gnoprove says it *cannot* prove, to show where it stops.

## Notes

- **Cross-package mutation soundness:** when a pointer, slice, or map is passed to a contract-less foreign function, gnoprove forgets reachable facts (or refuses unbounded reaches) rather than assuming no mutation.
- **VM-tested specification library:** all **62** shipped modules under `speclib/` are tested on the real GnoVM via `scripts/check-premises.sh`, alongside **22** realm-soundness challenge oracles under `oracle/realms/`.
- The full list of limits: [What it does not promise](docs/details.md#what-it-does-not-promise).

## Quickstart (Audit, CI & AI Loop)

```sh
# 1. Scaffold CI SARIF workflow + AI skill in any Gno repository:
gnoprove -init .

# 2. Run a full security audit (-verify -vacuity -strict-ai -auto-fold -counterexample)
#    using a persistent warm Silicon container + live GnoVM repro:
gnoprove -audit -warm -output-json -repro-run path/to/realm.gno

# 3. Emit SARIF 2.1.0 for GitHub Code Scanning / CI:
gnoprove -audit -sarif path/to/realm.gno > gnoprove.sarif
```

More: [docs/ai-workflow.md](docs/ai-workflow.md) (end-to-end AI realm coding + out-of-band `-spec` + Silicon proof walkthrough),
[docs/rules.md](docs/rules.md) (1-page rules, ergonomics, `-audit`/`-sarif`, and AI workflow),
[examples/verified/](examples/verified/) (verified realm templates + CI workflow in [docs/ci-audit.yml](docs/ci-audit.yml)),
[docs/details.md](docs/details.md) (status, contents, limits, where it stands),
and [docs/guide.md](docs/guide.md) (install and use).

## Acknowledgments

`gnoprove` builds directly on foundational formal-verification research and open-source infrastructure:

- **Viper Verification Infrastructure:** Peter Müller, Malte Schwerhoff, Alexander J. Summers, and the Programming Methodology Group at ETH Zurich ([Viper](https://viper.ethz.ch) — Silicon & Carbon/Boogie, plus the upstream `ghcr.io/viperproject/gobra` container image used to run Silicon in default Docker mode).
- **SMT & Theorem Proving:** [Z3](https://github.com/Z3Prover/z3) (Leonardo de Moura & Nikolaj Bjørner, Microsoft Research) and [Lean 4](https://lean-lang.org) (Leonardo de Moura, Sebastian Ullrich, et al.).
- **Gno Ecosystem:** [`gnolang/gno`](https://github.com/gnolang/gno) and [`gno.land`](https://gno.land) contributors.

## License

Licensed under the **GNO Network General Public License (GNGL), Version 6 (or later)**, including the **gno.land Strong Attribution** clause — see [`LICENSE.md`](LICENSE.md) and [`NOTICE`](NOTICE). Built on [gno.land](https://gno.land).
