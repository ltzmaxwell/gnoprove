# AGENTS.md — working on gnoprove

> Primary entry point for anyone, human or agent, changing this tool.
> [README.md](./README.md) says what it does and what it does not promise.
> [docs/guide.md](./docs/guide.md) is how to install and run it, and certificates;
> [docs/specs.md](./docs/specs.md) is how to write specifications, with worked examples.
> [docs/design.md](docs/design.md) says why it is built the way it is, and is
> where every design decision below is argued out.

---

## Where things are

| File | What is in it |
|---|---|
| `main.go`, `translatepkg.go` | the command, and the front-end minus the backend |
| `decls.go` | packages, types and function declarations |
| `body.go` | what a body is assembled from: frames, locals, cells, captures |
| `stmt.go` | statements, and the ghost statements between them |
| `assign.go` | assignment in all its shapes |
| `translate.go` | expressions |
| `calls.go`, `calls_target.go`, `calls_stubs.go`, `calls_reach.go` | calls, argument boxing, stubs/slots, and argument reachability/havoc |
| `encoding.go` | what a Gno type becomes in Viper |
| `slices.go` | slices, arrays, maps and their literals |
| `prelude.go` | the passes before any body, and closure lifting |
| `spec.go`, `specexpr.go` | the ghost language: how it is written, its clauses, then its expressions |
| `promise.go` | what a promise names, selects, binds and holds tickets for: ask it, never search the text |
| `ghostdecl.go` | predicates, pure functions, assumed and callback contracts |
| `speclib.go`, `speclib/` | `use` resolution, and the shipped modules |
| `globals.go`, `globals_invariants.go`, `globals_trees.go` | package globals, realm/type invariants, and object/map tree models |
| `reentrancy.go` | what a dynamic call makes the model forget |
| `outsiders.go`, `typerules.go` | what code outside the run, or outside the package, may do to a rule |
| `types.go` | the go/types index, keyed by source position |
| `names.go` | what a name refers to; ask it, never compare the spelling |
| `report.go`, `cert.go`, `vacuity.go` | the measure, certificates, vacuity probes |
| `selfcheck.go` | structural checks over the emitted Viper, run on every file |
| `prog-gen/`, `runcheck/` | generated programs, and the runner that compares the emitted Viper with the VM |
| `examples/` | packages proved from the shipped library, verbatim and checked |

## What this is

A front-end: it reads Gno, type-checks the package with go/types, emits
Viper intermediate verification language, and runs the Silicon verifier over
the result. The verifier is a black box. Everything here is translation.

The specification language is Gno written in `// @` comments, next to the
code it constrains.

---

## Build & test

```sh
go vet ./...                            # part of CI; catches dead code and go.mod drift
go test -short ./...                    # ~45s fast unit gate, no Docker -- run before committing
go test ./...                           # ~3m unit + testdata/realms goldens & probes, no Docker
go test -tags corpus -timeout 30m ./... # full ~480-file upstream corpus sweep (what CI runs)
go test -tags prover ./...              # live Docker/Silicon soundness & regression tests
LOCAL=1 sh scripts/run.sh               # daily: native Java 17 + Z3 (sh get-solver.sh), warm JVMs, no certificates;
                                        # ~35 min on a filled cache, ~1h45 on an empty one (CPU-bound)
sh scripts/run.sh                       # before a release: Docker, rechecks certificates; longer
# The corpus measure, BOTH halves -- p/ is the libraries, r/ is the
# realms, and a number that names neither covers neither.
GNO=../gno
./gnoprove -report $GNO/examples/gno.land/p,$GNO/examples/gno.land/r -check -vacuity
```

`sh split-errors.sh <errors.txt>` splits a measure's error log into what a
specification would fix and what we broke. Read the second list.

`./gnoprove -speclist` names the shipped specification modules; `-speclib
<dir>` points at a directory of `.spec` files searched before them. A
module is ghost text of exactly the shape a `/*@ ... @*/` block holds.

`go test -update` rewrites the golden `.vpr` files. A change to them is a
change to what is proved, so read the diff before accepting it.

Set `Z3=<dir>` for a newer Z3; the image ships 4.16, which crashes on some
quantified-permission proofs. Every backend run is capped at 10 minutes
(`GNOPROVE_TIMEOUT`).

### How much to run

Run the smallest row that covers the change; a full round is not the default.

| Change | Run | Time |
|---|---|---|
| docs or comments | `check-links.sh`, `check-readme.sh`, `check-specref.sh`, `check-doc-examples.sh` | minutes |
| code, while editing | `go test -run <the tests it touches> .` | seconds |
| code, before a commit | `go vet ./...` and `go test -short ./...` | ~1 min idle, over 10 on a busy machine (add `-timeout 40m`) |
| emitted Viper or refusals, before a push | `go test -tags corpus -timeout 30m ./...`, and `ci.sh golden` | ~25 min |
| a pull request | nothing by hand: CI runs the no-prover checks, golden and the 70 packages | ~20 min, longer if the Viper changed |
| a full round (below) | `GNOPROVE_PROVER=1 go test -tags corpus -timeout 120m ./...`, then `ci.sh golden prover` | many hours on a busy laptop |

A full round is for: a change that reaches most programs (names, encoding,
heap, calls), a new Silicon, Z3 or gno version, and every release. Do not hold
a local commit for it. Pull request CI does not run `run.sh -positive`, and it
replays the verdict of a package whose Viper did not change. `-positive` is the
long part: on a busy laptop its first 83 proofs took 68 minutes. The `prover`
job in `ci.yml`, started by hand, runs it on 8 GitHub machines; each takes every
8th proof (`PART=2/8 sh scripts/ci.sh prover`), and all 8 must be green.

- Without `GNOPROVE_PROVER=1` (or `-tags prover`) the prover tests are skipped
  and the run still says `ok`; look for `SKIP` with `-v`.
- Start prover stages through `ci.sh`. `run.sh` waits for `/tmp/prover-free`,
  which `ci.sh` creates when no prover runs; called alone it can wait forever.

---

## The rules

**Refuse rather than guess -- but a refusal is a cost, so check
whether the honest model exists.** Calling a function value was
refused for months: 541 call sites in `examples/gno.land/r`, and
every other proof in the files holding them. The model was already
built -- a function value IS the dynamic case, so a stub that
promises nothing and is marked dynamic says exactly what such a call
can do, and the caller forgets whatever an exported function could
reach. Translation went from 141 to 195 files in `p/` and 59 to 105
in `r/`. Ask of every long-standing refusal whether it is still the
only honest answer.

**Refuse rather than guess.** A construct this cannot model earns a message
naming it. A wrong translation is worse than a refusal in every case,
because a wrong translation *verifies* — it is a proof about a different
program, and nothing downstream can tell.

**Run `go vet && go test` before committing.** `pre-commit.sh` in this
directory does it for you: `ln -s pre-commit.sh
.git/hooks/pre-commit` from the repo root. Two seconds. I once committed
a red tree in this repo; the tests exist so that cannot happen quietly.

**Every number says which corpus.** Each figure this project quoted
for its whole life came from `examples/gno.land/p` alone, and nothing
in the README said so -- while `r/` is where the realms are, 58
packages and 159 files that no measure had ever touched. `-report`
takes several roots, comma-separated, and labels each. A number that
does not name its corpus is the same mistake as a gate marked done
without its exit checked: it does not cover what it is read to cover.

**Count by package, not by function.** A function-level ranking over
unannotated code cannot tell a missing feature from a missing specification.
`-report` counts both.

**Read the measure's second table.** Why the backend rejects what already
translated is where the bugs are; the blocker ranking is where the features
are. Most of the largest gains in this project were single bugs found there,
and none was found by looking for it.

**Decompose a count before quoting it.** Maps looked like 156 functions and
were 9 files. Error buckets overlap.

**An error log goes stale the moment you fix something.** Most of the
twelve ill-typed files in the last measure were already fixed; chasing
them from the log wasted a pass. Re-translate the file first, then read.

**Two ways in is the same shape as two names.** `File` and
`translatePackage` were both "translate this", and only one of them
ran the second pass -- so every figure the measure produced came from
a translator no user ran, reporting "insufficient permission" for
code that verifies perfectly when run directly. The same hour, a
`pure func callerOf` in a library module collided with a package
function of that name. When one thing has two entry points, make one
call the other or pin that they agree; a test comparing their output
costs nothing next to a measure that was wrong for a day.

**Two names for one thing is the shape to hunt.** The worst bug found so
far was an imported struct with two sets of heap fields -- `dep_C_W` where
it was allocated, `C_W` where it was read. Both are declared, so Viper
accepts it and proves things about a program whose fields are write-only.
Nothing caught it for months: every check asked "is this declared?", none
asked "is this the same one?". When the same thing can be spelled two ways,
write down which spelling wins and make every site use it.

**A struct's heap fields are named by the QUALIFIED type.** The bare name
is not unique: `p/sunspirit/md` declares its own `Builder` and imports
`strings.Builder`. Only the ADT may key on the qualified name as well; the
two never mix.

**Fix the class, not the instance.** A keyword-named local was mangled at
the range-loop declarations and not at the general one; a watcher matching
its own command line was fixed once and written again the same hour. When
a bug has a shape, grep for the shape.

**Two names for one thing, again: `res0` and `result`.** A contract names
an unnamed result `res0` everywhere in this tool, and Viper calls a
FUNCTION's result `result`. A `// @ pure` function took the first spelling
straight through into the second place, and the backend threw away every
file that held one -- `testdata/agree.gno` among them, so `run.sh` had been
red at that line. Four structural checks now run on every emitted file;
this was the class the fourth was written for.

**Viper has one namespace per file, so a ghost name can eat a local.**
A `pure func caller` in a library module and ownable's own `caller :=
rlm.Previous().Address()` are one identifier to Viper, and the
duplicate cost all three of that file's proofs. The ghost language
lets an author name anything, so this cannot be prevented -- the
fifth structural check catches it instead, and the library module says
in a comment why its function is `callerOf`.

**Permission linearity is not a reachability argument -- find what
earns it, then model what does not.** Viper's permissions are linear,
so a callee given none provably cannot touch what the caller holds,
and an invariant across the call comes out PROVED. The VM has no
permissions, so that needs a reason the model cannot supply. For a
static cross-package call there is one, and it is a theorem: Gno
forbids import cycles, so the callee cannot name its caller. Through
an INTERFACE there is none -- the value holds whatever realm
registered it, and that realm can call an exported function straight
back in.

Reporting that was not enough. The proof still came out verified and a
reader who skipped the line got a false one, so the model says it
instead: at a dynamic call site every permission an exported function
could reach is exhaled and inhaled again, and a postcondition that
depended on it fails. What is left provable is what the body
establishes AFTER the call. The general lesson: when the model
concludes something from the ABSENCE of permission, either name the
theorem that earns it or make the model forget -- a caveat beside a
wrong answer is still a wrong answer.

**A predicate is keyed on a reference, so keep a share of the field that
holds it.** `Tree(v.balances)` reads `v.balances` from the heap. A caller
holding exactly the quarter its callee asks for has none left during the
call; Viper loses its frame on the field, assumes it may have moved, and
hands back a predicate keyed on some other reference. The postcondition
then fails with "insufficient permission" at the END of a body where every
assert inside it passed -- which is what that shape means. Ask for more
than you give away.

**A call is a call whatever catches its results.** Four paths emit a
call; one of them, the multi-value assignment, did neither the havoc a
dynamic callee needs nor the closure reopen. A `a, b := f()` through a
function value therefore left the caller's state believed -- a false
proof, from a path that simply forgot. Likewise `boxedBase` guards the
struct-rebuild decision at five sites and was missing at one. When a
decision has several sites, count them.

**A warning that always fires is noise.** The provenance line asked git
about the whole repository, so every measure said "(modified)" and the
one signal that a run does not match its commit was unreadable.

**Ask whether a change pays.** The first heap-array version traded fifteen
refusals for fifteen others on `p/onbloc/uint256` and gained nothing.
Measure before and after; revert anything that only moves the cause.

---

## Operational rules, learned the hard way

- **Never rebuild over a binary a background run is using.** Copy it to
  `/tmp` and run the copy. `go build -o` over a running measure corrupts it.
- **Never edit a script a shell is executing.** `sh` re-reads from a byte
  offset, so an edit mid-run produces garbage like `AG: command not found`.
- **A watcher must not match its own command line.** `pgrep -f "run.sh"`
  inside an `until ! pgrep -f "run.sh"` loop never terminates. Write
  `[r]un\.sh`.
- **A measure is attributed to a commit, so pin it to one.** Twice in
  one day a run was made with a binary that no longer matched the
  tree: one started before two fixes landed, one was killed when the
  staleness showed. The `(modified)` in the header is the only warning
  and it is easy to read past. Commit first, or measure from a
  worktree at that commit -- a separate session running it gets that
  for free, which is the one thing a separate session is good for
  here. It does NOT buy throughput: one prover at a time, always.
- **Build the measure binary; never copy whatever `./gnoprove` happens to
  be.** `go build -o /tmp/measure-bin .` in one step. Copying a stale
  binary cost a 50-minute run today, and the numbers looked plausible.
- **Comparing two runs needs two fresh paths.** A file the tool refuses
  outright is not written, so `-o /tmp/out.vpr` leaves the previous file
  there and the comparison is against a leftover. Three "differences" I
  chased were stale files.
- **Killing `docker run` does not kill the container.** `--rm` detaches the
  container's life from the client, so a timed-out prover kept a core at
  100% and 6GB of a 7.75GB machine. The next file's `docker run` then
  waited on it, and the 10-minute limit fired on files that were only
  queued -- a corpus measure stalled over an hour and would have reported
  those as timeouts. If a measure is slow, run `docker ps` before believing
  its numbers.
- **The timeout could never fire, because the kill was behind the wait.**
  `CombinedOutput` returns when the output pipe closes; the container holds
  its write end; `docker kill` closes it -- and ran only after that wait
  returned. So the 10-minute cap was unreachable in exactly the case it was
  written for. One stdlibs file held 7.2GB of this machine for an hour with
  the measure parked behind it. A watchdog kills the container on the
  deadline now, and `cmd.WaitDelay` bounds the wait whatever happens. A
  guard that cannot reach its own case is not a guard: test it against a
  run that really hangs.

- **Never chain one long run behind another with a background shell.** A
  `while pgrep ...; do sleep; done; next-run` wrapper started the second
  measure three minutes after the first instead of fifty, and two provers
  on one machine put 7.9GB into swap -- every file slow enough to blow its
  own ten-minute limit and be counted as a failure. The pattern tested
  fine in isolation, which is the point: start the second run yourself,
  once you have seen the first finish.
- **One prover at a time.** Silicon takes up to 6GB of this machine's
  7.75GB. Two is not twice as fast, it is two sets of wrong numbers.
  gnoprove now holds a slot lock (`~/.gnoprove/slots`) around every prover
  run, so its own processes cannot break this; `GNOPROVE_SLOTS` raises it.
  Measured: two slots filled a cold cache no faster, since one Silicon
  already runs a Z3 per core.
- **A cached round is as slow as what cannot be cached.** run.sh records
  its calls and replays them first (`-prefetch`); a timeout is never
  cached, only reused within the round. `testdata/longstring.gno`'s two
  vacuity timeouts are 20 of a cached round's ~35 minutes.
- **One full test run at a time, and a sweep keeps no translator.** Each
  holds its file's syntax trees and type index; caching one per corpus file
  took a run past 20GB, and two runs took a 24GB laptop down. Sweeps share
  strings (`testcache_test.go`), and a run past 5GB ends itself
  (`GNOPROVE_TEST_MEM_GB`; 0 turns that off). Before a full run, look for
  another: `pgrep -fl gnoprove.test`.
- **Issue a certificate from a binary built in a plain clone.** In a worktree
  nested under another checkout, Go stamps the OUTER checkout's commit, so the
  certificate names code that did not write it. Check `gnoprove -version`.
- **A document that names a commit is written after that commit is final.**
  Amending moves the SHA and orphans the reference.

---

## The checks, and what each is for

| Check | Catches |
|---|---|
| `go test` golden files | any change to the emitted Viper |
| `go test` refusal tests | a refusal becoming a translation, or the reverse |
| `check-verbatim.sh` | an excerpt drifting from the upstream package it quotes |
| `check-agree.sh` | the spec translator and the code translator disagreeing |
| `-vacuity` | a contract nothing can satisfy, or a body nothing reaches the end of |
| `testdata/bad.gno` | the prover still rejecting what it should |
| `TestNoNamelessDeclarations` | Viper the backend cannot parse, which loses a whole file |
| `selfcheck.go`, on every run | a call, field, arity, result or name the file itself contradicts |
| `brought.go`, on every run | a ticket an exported function asks an outsider for and takes for apart from the package's state or from another parameter, when no printed premise names the parameter |
| `TestProbesAreWellFormed` | a vacuity probe the backend cannot read, without Docker |
| `TestUntestedPremises` | an assumption no test runs that is neither explained in `oracle/ALLOW` nor in the backlog `oracle/UNTESTED` |
| `fp-count.sh -check`, `-vm` | a wrong proof in `fp/LIST` coming back; the ledger page is generated from the list |
| `go run ./prog-gen -out DIR` | a wrong proof in a random program: it runs each on the VM and asks for `result != ` the answer; by hand, `-only N` repeats one; `-realm` writes realms that share state with another, and asks of every third that a variable never holds what several calls left in it; `-range` keeps every program inside the tested range, whose proofs are the ones we count; `-range -realm` gives a realm of its own, with standing rules |
| `sh scripts/run-check.sh` | a wrong translation, without the prover: runs the emitted Viper beside the VM from the same state, call by call, and reports a belief the VM shows to be false (`runcheck/`) |
| `go run ./prog-gen -pairs -bare -out DIR` | programs for the line above: every type, from every place a value comes from, in every use; run them with `RUNCHECK_PROGS=DIR sh scripts/run-check.sh -run TestPrograms -v`. `-n 6000 -seed K` writes the K-th share of 6000 of all 68,000, shuffled; `run-check.yml` takes six shares a week |
| `go run ./prog-gen -twists -bare -out DIR` | the same for `prog-gen/twists.go`: the short shapes that past wrong proofs inside the tested range had, and the plain forms real packages use most, each in every place a statement can stand. A new cause gets its shape there; its helpers must be proved, or the programs that call them test nothing |
| `go run ./prog-gen -starts -bare -out DIR` | the same for `prog-gen/starts.go`: what a package holds once it has started, after start values that need one another or a call and after `init` functions, over one file or several; with `-realm` too. `-after` runs the `init` functions later, from P: a library must be refused then, and a function the VM stops in every run is reported |
| `go run ./prog-gen -rules -bare -out DIR` | the same for `prog-gen/rules.go`: a rule that is read as something else than it says. Each function computes in Gno what its rule says; the rule stands in front of the function, at a statement, at a loop or on a function it calls, with few brackets, odd names, notes and line breaks. A rule that the runner finds false is red too |
| `scripts/random.sh`, `random-programs` in GitHub Actions | the same inside the tested range, on 10 machines, new seeds every night or by hand for longer; the `total` job adds them up, and a log's first line repeats its seed |
| `scripts/vm-claims.sh`, `vm-claims` in GitHub Actions | a proof that a value printed by one of gno's own tests is another one (`vmclaims/`): every `println` of about 1,700 test files becomes a false claim; weekly, or by hand with `ARGS='-only zrealm'` |
| `check-waves.sh` | an upstream package whose verdict changed; `wave_status.py` writes the counts the READMEs quote |
| `TestNoNewNameTextComparisons` | code that decides by a name's spelling; `oracle/NAMETEXT` lists the sites left |
| `TestNoNewTextPatterns` | one more text pattern where a promise should be read with `promise.go`; `oracle/PATTERNS` holds the counts |
| `TestEveryKindHasAnAnswer` | a new switch over kinds of code without a last answer: end it with `unlisted` (`kinds.go`), which refuses a kind nobody listed; `oracle/OPENKINDS` holds the counts |
| `TestEveryModuleIsExercised` | a library module no file uses, so nothing proves it still works |

`TestEmits` exists because "it did not refuse" is too weak: `case nil:`
compiled to a tag comparison refuses nothing and matches nothing.

---

## Known limits

**A struct value written into a package-level variable is refused.**
The variable is stored as a reference, like every other place a
struct goes; writing the ADT there emits a value where a Ref is
declared and costs the whole file. The fix is the one the
reference-held FIELD path already does -- allocate an object and fill
it -- and until that is wired up here the refusal costs one function
instead of the file. `r/sys/cla` is the case.

**Writing a promoted field is refused more often than it must be.** Where
the embedded field is a pointer (`type Out struct{ *In }`), `o.n = 5` is a
real location and could be emitted. It is refused anyway: no corpus file
writes one, so the path would have no coverage, and a wrong location
verifies.

**Temporary numbering is not quite reproducible.** On
`p/nt/cford32/v0/cford32.gno` two runs can differ by one in every `tmp`
number from one method onward: `fresh` and `bound` share `t.tmp`, so one
extra allocation somewhere shifts the rest. The refusal list and the
structure are identical, so no proof changes -- but a byte comparison of
two runs is not yet a sound check on that file. The flaky *wrong*
translation that lived next to this (`n++` reading a synthetic literal) is
fixed; this is what is left.


Floats, bit operations and integer width are uninterpreted. Realms, gas and
persistence are not modelled at all. Where a proof rests on a contract
nothing checks, the run prints it as a PREMISE — read that line before
believing the result.
