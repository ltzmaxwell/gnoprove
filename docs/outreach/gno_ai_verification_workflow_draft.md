<!-- =========================================================================
     DRAFT FOR REVIEW (NOT POSTED YET)
     Target: gnolang/gno (GitHub Issue or Discussion)
     Companion Video (989 KB, H.264 MP4, 70s, 1080x660):
       docs/outreach/ai-workflow-outreach.mp4
     Companion GIF (1.1 MB, looping):
       docs/outreach/ai-workflow-outreach.gif

     Before posting:
       1. Pick one title below (Option A is recommended for an Issue;
          Option B fits a Discussion / RFC).
       2. Drag & drop `docs/outreach/ai-workflow-outreach.mp4` into the
          video slot below so GitHub renders an inline scrubbable player.
       3. Remove this comment block and the "Draft Checklist" at the bottom.
     ========================================================================= -->

### Selected Title

- `RFC: Zero-edit formal verification for Gno realms via .spec.gno files (60/152 gno.land packages proved)`

---

## Summary

AI coding agents make writing Gno realms fast, and `gno test` catches happy-path regressions quickly — but unit tests only check the handful of inputs someone thought to write down. On-chain realms hold funds and ownership and cannot be patched quietly once deployed.

I've been building **[gnoprove](https://github.com/ltzmaxwell/gnoprove)** to add a **zero-edit verification step** to the normal Gno dev & AI-coding workflow:

1. **Keep production `.gno` files 100% untouched** (no inline comments or macros required).
2. **Put safety rules in a companion `.spec.gno` file** — just like `_test.go`, except checked by a math solver (Viper/Silicon + Z3) across **every possible input at once**, not a few sample values.
3. **Get exact breaking numbers when a bug exists** (e.g., `height = 0, claimed = 6754`), hand them straight back to the developer or AI agent to fix, and re-run until every function passes.
4. **Gate PRs in CI** (and inside AI agents via MCP) while running the exact same untouched `.gno` code on `gno test`.

### 70-Second Visual Walkthrough

<!-- DRAG AND DROP `docs/outreach/ai-workflow-outreach.mp4` HERE IN THE GITHUB EDITOR -->
*(Attach `docs/outreach/ai-workflow-outreach.mp4` here — GitHub renders it as an inline HTML5 player with pause/scrub.)*

---

## Concrete Example: Catching a Double-Spend Bug in an AI-Written Vesting Realm

Suppose an AI agent drafts a DAO grant vesting realm (`vesting.gno`) where a contributor claims linearly unlocked funds and the DAO can revoke the unvested remainder. Happy-path `gno test` cases pass.

We attach a separate rules file (`specs/vesting.spec.gno`) by function name:

```go
package grant_vesting

// Always true after every transaction (never pay out more than the grant):
// @ invariant claimed <= totalGrant

// @ requires !revoked
// @ ensures  revoked && claimed <= totalGrant
func Revoke(_ realm, height int64) int64
```

Running one command checks **every possible input**, checks for **`int64` wraparound**, blocks AI proof shortcuts (like inserting *"just trust me"* assumptions), and checks that the rules aren't accidentally self-contradictory:

```sh
gnoprove -audit -check-overflow -spec specs/vesting.spec.gno draft_v1/vesting.gno
```

**What `gnoprove` prints immediately:**

```text
draft_v1/vesting.gno:57: in Revoke: Postcondition of Revoke might not hold.
  Rule broken: claimed <= totalGrant
  where: totalGrant = 0, old(totalGrant) = 6754, claimed = 6754, height = 0, vested = 0, refund = 6754
```

Zero guesswork: the solver found a concrete exploit where the contributor already claimed `6754`, `Revoke(height=0)` computes `vested = 0`, refunds `6754` back to the DAO, and leaves `claimed = 6754 > totalGrant = 0` — a double-spend.

Feeding that trace back to the AI produces a targeted 3-line guard (`if vested < claimed { panic("vested below claimed") }`) plus safe domain caps in `InitGrant` so multiplication never overflows `int64`. Re-running the exact same command verifies all 5 functions (`EXIT = 0`), and the unmodified `vesting.gno` passes `gno test -v .` on GnoVM.

---

## Beyond Toy Examples: Already Verified on Unmodified `gnolang/gno`

To make sure this works on real Gno code (not just toy demos), we ran this exact zero-edit `-spec` workflow against the unmodified upstream `gnolang/gno` repository (**zero edits to upstream `.gno` files**, **zero proof shortcuts**):

| Metric | Result |
| --- | --- |
| Unmodified upstream `examples/gno.land/{p,r}` packages checked | **60 / 152** (39.5% of the repo — 33 `p/` libraries + 27 `r/` realms) |
| Functions checked across Waves 1–6 | **511 functions** (0 findings, 0 empty/contradictory rules) |
| Proof depth breakdown (honest scope) | **24** functional/conservation/access-control · **31** nil-safety/bounds/framing · **5** frame-only smoke suites |
| Stdlib & GnoVM rule modules checked on real `gno test` | **48 modules** (every assumption has a live GnoVM test) |

**Flagship unmodified upstream packages (and what each actually proves):**
- `gno.land/p/nt/grc20/v0` — **39 / 39 functions** (supply conservation `totalSupply == sum(balances)`, exact transfer/mint/burn/allowance updates, and non-interference on untouched accounts)
- `gno.land/r/sys/namereg/v0` — **27 / 27 items** (core registry store invariants + lookup/registration rules; render helpers are framing-only)
- `gno.land/r/gnoland/blog` — **25 / 25 functions** (ownership, post/comment store consistency, and re-entrancy framing)
- `gno.land/p/nt/ownable/v0`, `ownable2step/v0`, `pausable/v0`, `r/gnoland/wugnot`, `r/demo/defi/foo20`, `p/nt/seqid/v0`, `p/nt/checkpoint/v0` — ownership, pause, conservation, and monotonicity state machines
- `gno.land/p/onbloc/int256/v0` (**48 / 48 functions**) & `p/nt/grc721/{royalty,metadata,enumerable}/v0` (**42 functions**) — non-nil invariants, receiver aliasing, and memory/re-entrancy framing (does **not** claim bit-exact 256-bit arithmetic)

**Real upstream edge-case bugs already surfaced & confirmed on `gno test`:**
- `p/onbloc/int256/v0`: `Int64()` silently flips sign for values in `[2^63, 2^64)` instead of panicking
- `r/gnoland/boards2/v0`: `Ban()` overflows `time.Duration` on large `hours`; `IsBanned()` ignores expiry
- `r/demo/defi/atomicswap`: `Status()` `"expired"` branch is unreachable dead code
- `p/nt/{avl,bptree}/pager/v0`: empty tree page 1 returns `HasPrev == true`
- `p/moul/fifo/v0`: `New(-5)` bypasses the `maxSize` guard and stores items
- `r/demo/disperse`: `splitString("100")` misparses all-digit inputs into amount `0`

*(On the VM design side, the repo also includes machine-checked Lean 4 proofs with zero `sorry`s covering Gno's interrealm proposals #6495, #6580, and `OriginSend` banker #6062.)*

---

## How to Try It (Local, No-Docker, AI Agents, or GitHub CI)

Repo: **[https://github.com/ltzmaxwell/gnoprove](https://github.com/ltzmaxwell/gnoprove)**

```sh
# 1. Install
go install github.com/ltzmaxwell/gnoprove@latest

# 2. Scaffold gnoprove.toml, GitHub Action, and AI agent skill inside any Gno repo
gnoprove -init .

# 3. Check your setup (supports Docker by default, or no-Docker local JVM via -local)
gnoprove -doctor

# 4. Run against any .gno file with a separate .spec.gno rules file
gnoprove -audit -check-overflow -spec path/to/file.spec.gno path/to/file.gno
```

- **Multi-realm repos:** Declare targets once in `gnoprove.toml` and run `gnoprove -config gnoprove.toml`.
- **AI coding agents:** Ships an MCP server (`gnoprove-mcp`) + agent skill file so Claude Code / Cursor / Antigravity can run the verify-and-fix loop directly without weakening proofs.
- **GitHub Actions:** Drop `uses: ltzmaxwell/gnoprove@main` into a workflow to flag bugs right on PR diffs (with structured triage & counterexample traces).
- **Honest scope:** When code uses a construct the model does not cover safely, `gnoprove` refuses it by name instead of guessing; gas, floats, and persistence are currently out of scope, and every assumption about stdlib/VM behavior is printed in the output and tested against real `gno test`.

---

## Feedback Welcome

Sharing this here to gather early feedback from Gno core devs and realm authors:

1. **Priority targets:** Which core `gno.land/p` or `gno.land/r` realms/packages would be most valuable to cover next (we're currently at 60/152)?
2. **Convention:** Does keeping verification rules in companion `.spec.gno` files (parallel to `_test.go`, keeping production `.gno` files untouched) fit how you'd want to review realms?
3. **Ergonomics / CI:** What would make this easiest to adopt in real realm repos (e.g., `gno.land` template integration, specific stdlib modules, or PR comment formatting)?

---

<!-- =========================================================================
     DRAFT REVIEW CHECKLIST (DELETE BEFORE POSTING)
     - [ ] Preview `docs/outreach/ai-workflow-outreach.mp4` (70s, 989 KB)
     - [ ] Choose Issue vs Discussion on `gnolang/gno` & pick Title Option A/B/C
     - [ ] Drag & drop `docs/outreach/ai-workflow-outreach.mp4` into the video slot
     - [ ] Check whether to include or trim any upstream bug bullet points
           (especially if any bug issues from `docs/issues/` are filed separately first)
     ========================================================================= -->
