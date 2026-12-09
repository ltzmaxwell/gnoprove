# gnoprove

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
# 0. Instant (<50ms, zero-Docker, zero-spec) security & gas-DoS scan (CLI / -sarif / -output-json)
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

As of **`v0.6.0`+ (Wave 7)**, `gnoprove` ships **62 GnoVM-oracle-verified specification modules**, **automated mutation-strength testing (`-mutate`)**, **zero-edit sidecar proofs across 70 unmodified upstream `gnolang/gno` packages & realms (698 functions — spanning functional/conservation proofs, nil/bounds/framing proofs, and 5 frame-only smoke suites; see [proof-depth breakdown](docs/wave-tiers.md))**, **whole Lean 4 mechanizations of GnoVM interrealm PRs #6495, #6580, and #6062**, and an MCP server (`cmd/gnoprove-mcp`).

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

## Verified Upstream `gnolang/gno` Corpus — 70 Packages & Realms (698 Functions)

Every wave below checks **10 unique, unmodified upstream `examples/gno.land/{p,r}` packages & realms** end-to-end on Silicon using out-of-band `-spec` sidecar files under `-strict-ai`, `-vacuity`, and `-auto-fold` (**zero edits to upstream `gnolang/gno`**, **0 findings**, **0 vacuity**).

**What "verified" covers (honest proof-depth breakdown — full table in [docs/wave-tiers.md](docs/wave-tiers.md)):**
- **Tier 1 — Functional / Conservation / Access-Control (32 pkgs):** exact supply/balance conservation & non-interference (`p/nt/grc20/v0`, `r/gnoland/wugnot`, `r/demo/defi/foo20`, `r/nt/grc20reg/v0`), RBAC & owner/pause state machines (`p/nt/accesscontrol/v0`, `ownable`, `ownable2step`, `pausable`), decimal/sanitizer/set/store invariants (`p/nt/fixed/v0`, `p/nt/markdown/sanitize/v0`, `p/{nt,moul}/addrset/v0`, `r/sys/namereg/v0`, `r/sys/names`, `r/gnoland/blog`), and exact value/monotonicity laws (`seqid`, `checkpoint`, `realmpath`, `fqname`, `mdform`, `tablesort`).
- **Tier 2 — Shape, Nil-Safety, Bounds & Framing (33 pkgs):** non-nil invariants, slice bounds, receiver aliasing, and re-entrancy framing without full functional specs (e.g., `p/onbloc/int256/v0` proves non-nil/aliasing/framing, not bit-exact 256-bit arithmetic; `p/leon/coinsort/v0` and `p/samcrew/tablesort/v0` prove `Swap`/`Less`/framing, not end-to-end `sort.Sort` sortedness; `r/gnoland/coins` proves `getSortField` normalization and re-entrancy framing, not rendered HTML).
- **Tier 3 — Smoke / Frame-Only (5 pkgs):** clean translation & framing with `ensures true` stubs (81 of 941 `ensures` clauses across all 70 specs are `ensures true`).

| Wave | Targets | `p/` Libraries | `r/` Realms | Functions Checked | Flagship Highlights |
| --- | ---: | ---: | ---: | ---: | --- |
| [Wave 1](examples/wave1/README.md) | 10 | 7 | 3 | 74 | `p/nt/ownable/v0` (T1), `p/nt/pausable/v0` (T1), `r/gnoland/wugnot` (T1), `p/nt/seqid/v0` (T1) |
| [Wave 2](examples/wave2/README.md) | 10 | 6 | 4 | 81 | `r/demo/defi/foo20` (T1), `p/nt/checkpoint/v0` (T1), `p/moul/realmpath/v0` (T1), `r/sys/users/init` (T2) |
| [Wave 3](examples/wave3/README.md) | 10 | 6 | 4 | 53 | `r/sys/names` (T1), `p/nt/markdown/foreign/v0` (T2), `p/demo/gnorkle/*` (T2), `r/sys/txfees` (T1) |
| [Wave 4](examples/wave4/README.md) | 10 | 5 | 5 | 111 | Full **`p/nt/grc20/v0`** (39/39, T1 conservation & non-interference), `p/sunspirit/md/v0` (T2), `r/tests/vm/subhost` (T2) |
| [Wave 5](examples/wave5/README.md) | 10 | 3 | 7 | 94 | Full **`r/sys/namereg/v0`** (27/27, T1/T2), **`p/onbloc/int256/v0`** (48/48, T2 nil-safety & framing) |
| [Wave 6](examples/wave6/README.md) | 10 | 6 | 4 | 98 | Full **`r/gnoland/blog`** (25/25, T1/T2), **`p/nt/grc721/{royalty,metadata,enumerable}/v0`** (42 funcs, T2) |
| [Wave 7](examples/wave7/README.md) | 10 | 7 | 3 | 187 | **`p/nt/fixed/v0`** (62, T1), **`p/nt/markdown/sanitize/v0`** (34, T1), **`p/nt/accesscontrol/v0`** (9, T1), **`r/nt/grc20reg/v0`** (12, T1), **`r/gnoland/coins`** (14, T2) |
| **Total** | **70** | **40** | **30** | **698** | **46.1% of all 152 upstream `examples/gno.land/{p,r}` packages** ([tiers](docs/wave-tiers.md)) |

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
| [crossrealm](docs/golden/crossrealm/README.md) | realm A's rule holds whatever realm calls it; realm B cannot write A's data | 6 |

Some golden cases also keep a copy that gnoprove says it *cannot* prove, to show where it stops.

## Notes

- **Cross-package mutation soundness:** when a pointer, slice, or map is passed to a contract-less foreign function, gnoprove forgets reachable facts (or refuses unbounded reaches) rather than assuming no mutation.
- **VM-tested specification library:** all **62** shipped modules under `speclib/` are tested on the real GnoVM via `scripts/check-premises.sh`, alongside 20 realm-soundness challenge oracles.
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
