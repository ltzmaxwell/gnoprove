# What gnoprove covers, and how it knows

This is the coverage document. It says, in plain words, what the prover
covers of Gno, what it refuses and leaves for you, and how every claim about
the Gno machine is tested against the real VM. It is not the specification;
the specification is [language.md](language.md), and the worked examples are
the [primer](viper-primer.md). Read this one after those two, when you want
to know how far the tool gets and how much of what it says is checked.

One promise runs through the whole document: **no number is typed by hand.**
Every number below sits in the checked block, and `check-coverage.sh`
re-derives that block from the same files the prover is measured against.
If a number drifts, the check fails.

## What it covers

The ground floor is plain Go, the syntax the [primer](viper-primer.md) works
through: values, pointers, structs, slices, maps, calls, loops, closures,
interfaces, panics and termination. Above that sits what Gno adds, and that
is the part this document is about. It falls into three groups, each with a
rule, the fixture that pins it, and the filetest rows that oracle it.

### Realms and ownership

| Rule | Fixture | Filetest rows |
| --- | --- | --- |
| A freshly allocated object is stamped with the realm that allocated it, and a write asserts the object carries the writer's stamp. | `testdata/realms/c108-import-write`, `c108-writekind` | the FAILED-WRITE rows in `oracle/FILETESTS` (the VM panics `cannot directly modify readonly tainted object`) |
| The exposed set is a per-package points-to fixpoint: whatever an entry returns, an exported variable holds, a realm call hands over, or a frame hands out, and whatever those reach, is exposed; an invariant naming an object the holder may change is refused. | `testdata/realms/c110*`, `c104b-*`, `gen-f1-*`, `gen-f2-*` | `oracle/EXPOSURE_GEN` (a miss is a fixture gnoprove accepts and the VM breaks) and `oracle/EXPOSURE_DYN` (a miss is an object the VM exposes that has no static entry) |
| Inferred owned clauses: a pointer whose cell holds only the realm's own objects gets `owned(p)` inferred, asserted at each call; a helper writing through a pointer owes `requires owned(p)`. | `testdata/realms/chal-getter*`, `chal-getter_ann` | `oracle/FILETESTS` FAILED-WRITE rows, and the getter challenger fixtures |
| The write rule: a write to another realm's object fails at the stamp check before any permission question, and a `/p/` call that may write its argument asserts the argument is this realm's. | `testdata/realms/c107c-launder-direct`, `c107c-launder-recv`, `c107c-launder_ok`, `c107c-readonly_ok`, `c107c-libresult_ok` | FAILED-WRITE rows in `oracle/FILETESTS`, and the WRITES-THROUGH lines a certificate carries |
| Laundering: the known-open borrow-rule-#2 gaps, where the VM lets a write pass that the spec says should fail, are scored OTHER, never agree or disagree -- the model follows the spec. | `filetests/loopholes.txt` | the `known-open VM loophole` rows in `oracle/FILETESTS` |

In one sentence each: **stamps** say which realm an object belongs to;
**the exposed set** says which objects can leave the realm; **inferred owned**
says which pointers are provably the realm's own; **the write rule** turns
every write into a stamp check, and **laundering** is the write rule applied
to the paths a foreign realm can smuggle through.

### Identity and frames

The frame and identity model below is now fully merged on this branch (T122):
the fixtures, the `oracle/FILETESTS` rows and the `Previous()`/origin row are
all current.

| Rule | Fixture | Filetest rows |
| --- | --- | --- |
| `cross(r)` asserts `r` is the `cur` of the topmost crossing frame, so a stale `cur` fails there and nowhere later. | `testdata/realms/c120-stale`, `c120-ok`, `c120-sub` | the `cross: r must be the topmost crossing frame's cur` rows in `oracle/FILETESTS` |
| A realm value keeps the frame that minted it: stored in a struct, a closure capture or a package variable, its `frameOf` does not change. | `testdata/realms/c120-closure`, `c120-thread`, `c120-thread_bad` | the frame fixtures, and `oracle/frame` running `speclib/std/realm.spec` on the VM |
| Closure authority: a closure returned by a `/p/` call carries the authority of the realm whose call created it, so the creating call owes the write assertion on the captured argument. | `testdata/realms/c121-closureauth*`, `c121-creator*` | the closure-authority rows in `oracle/FILETESTS` |
| `Previous()`/origin: `callerOf(r)` is `r.Previous().Address()`, and the banker and ownership models read the caller from it. | `speclib/std/realm.spec`, `speclib/ownable/owner.spec` | `oracle/frame` and `oracle/ownable` |

In one sentence each: **cross** binds a call to the frame it came from;
**stale cur** is a cur that no longer names the top frame; **closure
authority** says a closure's writes run under its creator's realm; and
**Previous/origin** is how the model reads who called.

### Coins and bankers

The banker model below is described from `docs/language.md` on this branch; the
banker work is still in progress on other branches, so this section claims no
number for it.

| Rule | Fixture | Filetest rows |
| --- | --- | --- |
| The bank is a ghost ledger: `Bank()` is a permission, `ugnot(a)` is the ugnot balance of `a`, and `SendCoins` moves exactly the amount it is handed. | `speclib/chain/banker.spec` | `oracle/banker` (coin sets, `AmountOf`, `OriginSend`, `SendCoins` run on the VM) |
| `unsafe.OriginSend()` returns the message's coins: the proof may read how much ugnot the transaction sent, and nothing else. | `speclib/chain/banker.spec` | `oracle/banker` `TestOriginSend` |

In one sentence each: the **banker** is the prover's model of the bank's
coins, and **OriginSend** is the one fact a proof may assume about the
message that paid for the transaction.

## The residue

What the prover does not cover falls into three classes. Each has one thing
for you to do about it.

### Refusals

When the translator cannot model a construct honestly it refuses it, and it
never guesses. The full catalogue is the generated refusal table in
[language.md](language.md) -- `gen-specref.sh` finds every `errorf` whose
message says `unsupported` or `refus`, and `check-specref.sh` re-generates
the table and diffs it, so it cannot drift from the source.

The corpus guard for the realm model is `oracle/FILETESTS`; its OTHER block
counts every refusal class the realm corpus hits and why. The aggregate is in
the checked block below (the OTHER rows and the REFUSED verdicts). The
per-class counts live in `oracle/FILETESTS` itself, which `check-filetests.sh`
re-scores, so the document points at the file rather than copying numbers
that would only drift.

What you do about a refusal: read the message, then read the row in the
refusal table. It names the construct and the rewrite that makes it
expressible. A callback with no contract is the common case: bind one with
`is`, and the file translates.

### Loopholes

The VM's own tests admit the borrow-rule-#2 gaps where the VM lets a write
pass that the spec says should fail. They are listed in
`filetests/loopholes.txt`, and the scorer marks those rows OTHER, never agree
and never disagree: the model follows the spec, not the gap. There is nothing
for you to do about a loophole -- it is a known-open VM gap, and the model is
deliberately sound across it.

### Wants specs

A file that translates and is well-formed but does not verify is usually not
a fault: it has no specification, so there is almost nothing to prove. The
README's "Where it stands" table counts these files under "fails for want of
specs", and `check-readme.sh` guards that table. What you do: write the
`requires`, `ensures` and invariant that state what the code is for, then
prove again. The primer's sections 2 through 12 are that, in order.

## Faithfulness

The translation is a model of Gno. A model can be wrong while every proof
succeeds, so the model is tested against the VM the same way a proof is:
differentially. The VM is the oracle; the prover is the candidate; and every
check below runs Gno code on the VM and compares.

### `check-premises.sh`

Every clause a shipped `speclib` module assumes -- `avl/ledger`, `avl/map`,
`std/strings`, `chain/banker`, and the rest -- is restated as a running Gno
test under `oracle/<module>/` and executed on the VM. A wrong assumption
would prove false properties, so this script failing means the model and the
machine disagree. Premises no Gno test can state (a permission, a separation,
a raw Viper inhale) are allowlisted in `oracle/ALLOW`, one line per premise
with the reason no VM test can state it; `oracle/UNTESTED` is the backlog of
those nobody has explained. `check-untested.sh` fails on one in neither.

### The filetest corpus: `oracle/FILETESTS`

`check-filetests.sh` runs every `gnovm/tests/files/zrealm*.gno` and
`*cross*.gno` of the pinned tree, plus the seven `interrealm_*.txtar`, each
as a `-realms` directory with `-verify`, and scores the verdict against the
file's expected ending. AGREE means the panic meets a failing write check or
a realm-model refusal, or a clean run meets no failing write. DISAGREE is a
panic the tool does not report, or a failing write the VM allows. OTHER is an
expected error of another kind, or a refusal outside the realm model. The
scorer is `filetests/score.go`, and `oracle/FILETESTS` records every row.
The full re-score of this corpus on the merged tree is still in progress; the
header below is the one this branch carries, and the check re-derives it.
The header lines are in the checked block below.

The corpus is landed next to this document, not only scored: `corpus/gno.land/`
holds the annotated examples, `corpus/tests/` and `corpus/txtar/` the filetest
and txtar sources above, verbatim. Three sets are deliberately not landed. The
stdlibs are modelled (the banker and the stubs), not authored with `// @` specs
and not excerpted. `examples/quarantined/` is the known-limits set, translated
but not verified. And the filetests and txtars outside the two scored globs
are gno's own tests, not this corpus.

### `EXPOSURE_GEN`

`gen-exposure.sh` checks the exposed set against a grammar of shapes instead
of hand-written challenges: one victim realm whose invariant names an avl
tree, crossed with a catalogue of literal forms, bindings, containers, call
forms and escape routes, composed to depth two. A fixture gnoprove accepts
that the VM breaks is a MISS; a refused fixture is sound. The two holes it
found (an own-typed object handed out whose method returns an unexported
field, and a function literal returned through an own function) are closed
and pinned by `testdata/realms/gen-f1-*`, `gen-f2-*` and `oracle/realms/genf`.
The counts are in the checked block.

### `EXPOSURE_DYN`

`check-exposure-dyn.sh` checks the static exposed set against the VM's actual
object graph: it runs every `oracle/realms/*` filetest, keeps the transaction
store, walks the stored objects each transaction leaves reachable from
another realm, and requires each one to map to a static EXPOSED entry. A unit
with no entry is a MISS; an entry never observed is over-approximation, and a
refused realm is unchecked rather than a miss. The counts are in the checked
block, and `ci.sh unit` runs this check.

### The mainnet replay

`replay/` checks a certificate's proved clauses against real chain history:
`replay/check.sh <realm-path>` reads the annotated corpus source and its
certificate, builds a plan, and runs the realm over blocks fetched from the
chain, comparing what the plan says to what the VM did. The qualified realms
and their proved functions are in `replay/qualify.txt`, summarized in the
checked block below.

### The challenger rounds

The design is also attacked by hand. The challenger fixtures live in
`testdata/realms/chal-*` and `oracle/realms/chal*`: the getter challenger
(`chal-getter*`) found that ownership is not permission -- an unannotated
helper still lacks the field permission its writes need; the T104 challenger
(`chal104*`) found aliases, interface fields, method values and library
arguments that the exposed set had missed; and the closure-authority
challenger (`c121-*`) pinned that a `/p/`-returned closure writes under its
creator's realm. Each finding is fixed, and each fixture now either verifies
or is refused by name.

### What no oracle covers

Four assumptions are the model's own, and no VM test can state them:

* the **frame id** -- `frameOf(r)` is an uninterpreted function minted at each
  crossing frame;
* the **ghost ledger** -- `Bank()` is a ghost permission, not a Gno value a
  test can sample;
* the **loophole policy** -- following the spec across the VM's known-open
  borrow-rule-#2 gaps is a modelling decision, not a VM fact;
* the **assumed stubs still left** -- imported functions whose bodies the
  translator cannot see become bodiless methods that promise nothing. Grep the
  generated Viper for `not translated, so it promises nothing` and `contract
  below is ASSUMED` to list them; each certificate names them in its `assumed`
  and `measures` fields.

These are why a certificate is read, not just filed: the proof is only as
good as these assumptions, and the certificate says exactly which ones it
rests on.

### The checked block

<!-- BEGIN REF coverage -->
```text
FILETESTS        agree 167 of 182 scored
FILETESTS        disagree 15 rows
FILETESTS        other 287
FILETESTS        rows 469
FILETESTS        verdicts FAILED 69 FAILED-WRITE 43 FAULT 1 REFUSED 203 VERIFIES 153
EXPOSURE_GEN     generated 854
EXPOSURE_GEN     refused 854
EXPOSURE_GEN     vm-run 266
EXPOSURE_GEN     vm-confirmed 266
EXPOSURE_GEN     misses 0
EXPOSURE_DYN     scenarios 61
EXPOSURE_DYN     dynamic-units 69
EXPOSURE_DYN     static-entries 164
EXPOSURE_DYN     over-approximation 117
EXPOSURE_DYN     misses 0
loopholes        5 files
certificates     30
refusals         484 templates
modules          62
allowlist        213 premises
replay           5 realms qualified
replay-proved    32 functions
```
<!-- END REF coverage -->

`check-coverage.sh` re-derives every line of that block from the files named
in the sections above and fails on any difference.

## How to read a certificate

A certificate is the file the prover writes when a run proves something:
`testdata/certs/*.json` and the shipped `corpus/**/*.cert.json` — the three
under `corpus/` travelled with the annotated-example move, the rest stayed in
`testdata/`. Read it top to bottom.

1. **package** -- what was proved, and how much of it: the path, the source
   files, and `coverage`, which says "N of M exported functions". Below M, the
   invariant holds between transactions only for the covered entries.
2. **prover / backend** -- the tool, the Viper image, Z3 and the timeout that
   produced the proof. A proof is a claim made by these versions.
3. **result.verdict and summary** -- the one-line answer: VERIFIED, PARTIAL,
   or why not. The summary counts proved functions, premises, reads and
   callbacks.
4. **proved / assumed / notCovered** -- which functions were proved, which were
   taken on trust, and which were not covered.
5. **premises / premisesTested** -- the clauses the proof assumed. Everything
   in `premisesTested` has a VM oracle under `oracle/`; everything in
   `premises` is in `oracle/ALLOW` with its reason or in the backlog
   `oracle/UNTESTED` without one; `check-untested.sh` fails on any other.
6. **invariants / requires** -- the facts the proof keeps or the caller owes.
   These are obligations of the code or its callers, not assumptions.
7. **refused / callbacks / reentrancy / vacuity** -- what the translator
   refused, which callback contracts were bound, what re-enters, and whether
   the contract and the body can each be satisfied (a vacuous proof is not a
   proof).
8. **model** -- the certificate's own honesty paragraph: the Viper is a model
   of Gno, realms/gas/persistence are not modelled, and a proof is only as
   good as its specification.

Read the last field as carefully as the first: it is the certificate saying
what it does not claim.
