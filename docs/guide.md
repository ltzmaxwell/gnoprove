# gnoprove: user guide

Back to [README.md](../README.md) · [Plain-English Flag & Terms Glossary](rules.md#5-plain-english-flag--terms-glossary) · [AI Realm Workflow](ai-workflow.md)

## Quick Start (for Issue Readers & Realm Authors)

You only need **Go 1.23+** and **Docker** running.

```sh
# 1. Install gnoprove and the pinned Z3 solver (auto-detected in ~/.gnoprove/z3/bin)
go install github.com/ltzmaxwell/gnoprove@latest
curl -fsSL https://raw.githubusercontent.com/ltzmaxwell/gnoprove/main/get-z3.sh | sh

# 2. Run on any annotated .gno file (for example, a snippet from a Gno GitHub issue)
gnoprove -audit -warm -check-overflow path/to/file.gno

# 3. Or check an unmodified .gno file with out-of-band rules (-spec) or zero annotations (-auto-frame)
gnoprove -audit -warm -check-overflow -spec path/to/file.spec.gno path/to/file.gno
gnoprove -auto-frame -check-overflow -verify -vacuity -counterexample -warm path/to/file.gno
```

**Note on imports (`GNOROOT`):** If the file imports `gno.land/...` packages or Gno stdlibs, either run `gnoprove` on a file inside a local `gnolang/gno` checkout (it walks up automatically) or set `GNOROOT=/path/to/gno`.

**First-time flag questions?** Every flag (`-audit`, `-warm`, `-strict-ai`, `-vacuity`, `-sarif`, `-spec`, `-auto-frame`, `-repro-run`) is explained in plain English in one central place: [docs/rules.md#5-plain-english-flag--terms-glossary](rules.md#5-plain-english-flag--terms-glossary).

## Integrating into an External Project (e.g. `gnolang/gno` or Your Realm Repo)

You do **not** have to copy `gnoprove` into your repository or edit production `.gno` files:

1. **GitHub Actions (recommended):** Use `ltzmaxwell/gnoprove@main` in `.github/workflows/gnoprove.yml` (see the copy-paste snippet in [README.md](../README.md#3-integrate-into-an-external-repository-eg-gnolanggno-or-your-realm-repo) or [docs/ai-workflow.md](ai-workflow.md#step-5-enforce-in-ci-with-the-reusable-github-action)).
2. **One-command repo setup:** Run `gnoprove -init .` in your repo root to generate `.github/workflows/gnoprove-audit.yml` and `.gnoprove/SKILL.md`.
3. **Keep production `.gno` files clean:** Store contracts in `specs/<pkg>.spec.gno` and attach them with `-spec`, or scan unannotated packages with `-auto-frame -check-overflow`.


## Try it on your package

Needs Go and Docker; gno is read from `../gno` (the replace in `go.work`).
`check-quickstart.sh` runs each command and checks the line printed under it.

```
$ git clone https://github.com/gnolang/gno
Cloning into 'gno'...
$ git clone https://github.com/ltzmaxwell/gnoprove && cd gnoprove
Cloning into 'gnoprove'...
$ docker pull ghcr.io/viperproject/gobra@sha256:866c80ba6435841e106896f414a4a38cda71e4bb85de25e9bd00bc2d718843f4
ghcr.io/viperproject/gobra@sha256:866c80ba6435841e106896f414a4a38cda71e4bb85de25e9bd00bc2d718843f4
$ sh get-z3.sh
get-z3: z3 5.3.3 at ~/.gnoprove/z3/bin
$ printf 'go 1.25.9\nuse .\nreplace github.com/gnolang/gno => ../gno\n' > go.work && go build -o gnoprove . && ./gnoprove -verify -vacuity -o ownable.vpr docs/golden/ownable/ownable.gno
conditional 4 functions (outside the tested range: nopanic)
$ ./gnoprove -cert ownable.json -pkgpath gno.land/p/nt/ownable/v0 -excerpt docs/golden/ownable/ownable.gno
ownable.json: PARTIAL
$ sh scripts/check-premises.sh
frame oracle: the model's clauses hold on the VM
```

`ownable.gno` is an excerpt of `gno.land/p/nt/ownable/v0`; put your own file there. `conditional`, not `verified`: it uses `nopanic`, outside the [tested range](vm-core.md#2-the-tested-range).
Add `-z3 ~/.gnoprove/z3/bin` to `-verify` and `-cert` (the scripts do): the image's Z3 4.16 crashes.

### Install

Without a clone, from a release tag (gno source is still read from a gno
checkout: set `GNOROOT`):

```sh
go install github.com/ltzmaxwell/gnoprove@<tag>
sh "$(go env GOMODCACHE)/github.com/ltzmaxwell/gnoprove@<tag>/get-z3.sh"
docker pull ghcr.io/viperproject/gobra@sha256:866c80ba6435841e106896f414a4a38cda71e4bb85de25e9bd00bc2d718843f4
gnoprove -version
```

`gnoprove -version` prints what a certificate from that binary records: the
release version (`-ldflags -X main.version=<tag>` overrides it), the pinned
Silicon image digest, the pinned Carbon image id, and the Z3 label from
`$GNOPROVE_Z3/VERSION` (default `~/.gnoprove/z3`), which `get-z3.sh` writes:

```
gnoprove 0.0.0-dev
image ghcr.io/viperproject/gobra@sha256:866c80ba6435841e106896f414a4a38cda71e4bb85de25e9bd00bc2d718843f4
carbon sha256:89ee98b4e6eec2038a11b79f623702288a57335dd3619b795242c8a4b24d87d3
z3 5.3.3
```

After the walk above, `check-quickstart.sh` installs this tree into a temp
`GOBIN` (`go install .`, offline with a warm module cache), checks that
binary's `-version` names the digest in `main.go` and the Z3 in `VERSION`,
pulls the image, and proves `examples/`' first file with it.
`GNOPROVE_OFFLINE=1` skips the walk and the pull.

## Running it

Needs Docker (for the Viper toolchain) and, in practice, a recent Z3:

```sh
go build -o gnoprove .
./gnoprove -verify -vacuity ./path/to/package          # a directory: the whole package
./gnoprove -verify -vacuity -z3 /path/to/z3/bin  pkg/  # strongly recommended
```

The Viper image is pinned by digest (`ghcr.io/viperproject/gobra@sha256:866c80ba…`;
`-image` names another), and it ships Z3 4.16. **Use a newer Z3 if you have
one.** On one quantifier-heavy proof, 4.16 crashed after 1h54m and 5.3.2
finished it in 17 seconds. Nothing above Z3 changed; only the solver.

**Verdict cache.** A prover run is keyed by the image digest, the Z3 version,
the extra backend arguments and the exact Viper text. A definite verdict --
Silicon finishing with `successfully`, or with a list of verification errors --
is stored under that key in `$GNOPROVE_CACHE` (default
`~/.gnoprove/verdicts`); `GNOPROVE_CACHE=off` disables the cache, and
`-no-cache` forces a run while still storing it. A later run whose four inputs
are unchanged prints `cache: verdict replayed (<key>)` on stderr and returns
the stored answer instead of re-proving. Timeouts, crashes, unreachable
Docker, internal errors and empty output are never stored. The same cache
serves `-verify`, `-cert` and `-report -check`. `-recheck` runs the prover
again unless given `-no-cache=false`; it and `-report` end with
`cache: N hits, M runs`.

The generated `x.vpr` is never written through a link, and the prover reads a
private copy of it, so a link planted in a checked repo changes nothing.

gnoprove resolves imports from a **gno source tree**, not from the Go
module: point `GNOROOT` at your checkout, or run it on files inside one and
it will walk up to find it. The pinned `github.com/gnolang/gno` in `go.mod`
is the library it builds against; if your checkout is far from that commit,
expect import resolution to disagree. To develop against a local tree, put a
`go.work` beside `go.mod` (it is ignored by git):

```
go 1.25.9
use .
replace github.com/gnolang/gno => ../gno
```

`GNO_COMMIT` names the one gno commit everything here is measured against:
the stdlib stubs, the premise oracles, and the README's corpus rows. The rule:
the gno tree's HEAD is `GNO_COMMIT`, and go.mod's `github.com/gnolang/gno`
commit is that commit or an ancestor of it. `sh scripts/check-gnoroot.sh` resolves the
tree the tool would use (`GNOROOT`, else the walk up, else the `go.work`
replace) and fails unless both hold; `check-readme.sh` and `check-premises.sh`
run it first. Moving either pin is a deliberate change, followed by re-running
both scripts and the corpus rows' `-report`. It names the version gno.land
runs (`v1.10.0`), and must be fetchable from github.

`sh scripts/gno-tree.sh DIR` puts a clone of gno there and adds seven `p/nt`
packages that the corpus proves and `v1.10.0` does not have yet. The tests need
that tree; checking your own code does not.

`check-verbatim.sh` diffs the excerpts under `testdata/real/` against the
packages they came from, so it needs that checkout too: `GNO=<dir> sh
check-verbatim.sh`.

**CI.** `sh scripts/ci.sh <stage>...` runs the checks in sequence, one stage per
argument: `unit` (go build, vet and test, here and in `replay/`), `front`
(check-gnoroot, check-readme, check-verbatim, check-faults, check-quickstart,
and check-links when present), `oracle` (check-premises and the `fp/LIST` VM tests
against a `gno` built from `GNOROOT`), `untested` (check-untested: every assumption is tested, explained or in the
backlog), `golden` (the golden cases, then every case in `fp/LIST`), `prover` (`run.sh -positive`: the proofs and
certificate rechecks with get-z3.sh's Z3; fails without Docker; a file's
expected failures live in `run.want`, and any other result fails; then every
case in `fp/LIST`; `PART=i/n` does every n-th proof and vacuity file, so n machines share it), `waves` (check-waves.sh: re-proves the 70 upstream packages
against `examples/wave*/REPORT.md`; `-update` rewrites the reports and the pass
counts the READMEs quote) and
`measure` (measure.sh). `WAVES="1 2"` limits `waves` to those. Prover runs wait for `/tmp/prover-free`,
which the stage creates on a GitHub runner. `.github/workflows/ci.yml` lays out gno at `GNO_COMMIT` beside
`tools/` (`GNO_REPO` variable, default gnolang/gno). Every pull request and
push to `main` runs the unit tests over the full corpus, the no-prover checks,
`golden`, and `waves` with one runner per wave; the job `gate` is green only
when all of them are. A package whose Viper did not change replays the verdict
`main` cached, so only changed ones are proved. The nightly run starts from an
empty cache and proves everything. `front`, `cache`, `prover` and `measure` stay
on `workflow_dispatch`.

Other flags: `-o out.vpr` to keep the generated Viper, `-partial` to emit it
even when some functions did not translate, `-report <dir>` to measure a tree
of packages, `-check` to run the backend over each file in a report.

`-counterexample` (with `-verify` or `-cert`) asks the backend for a model of
each failure and prints, under the failing assertion, the values it gives
names the source declares, in Gno spelling -- `where: a =
9223372036854775807, result = -9223372036854775808` under `incBound` in
`testdata/bad.gno`. Parameters, results (an unnamed one is `result`, a named
one is marked `(result)`), locals, `old(...)` entry values, struct fields,
pointers and package variables are named; temporaries and references are
left out. Floats, strings, maps and heap shapes nested deeper than one
field are not printed. It runs Silicon with `--exhaleMode 1`, which the
model needs. With `-cert` the lines go into an optional
`counterexamples` list, which `-recheck` does not compare: a model is one
witness among many. Each entry is keyed by `file.gno:LINE` of the Gno
declaration and the backend's message, never by the generated file.

`-vacuity` asks the question `-verify` cannot: of every contract, whether
anything can satisfy it. A contract that nothing can meet makes every proof
under it succeed and mean nothing, and it reports as cleanly as a real one:

```sh
$ ./gnoprove -verify  testdata/vacuous.gno
verified 2 functions
$ ./gnoprove -vacuity testdata/vacuous.gno
VACUOUS: 1 of 4 contracts cannot be satisfied, so nothing proved under
them means anything: unreachable
```

It asks two questions. The first replaces each method body with `assert
false` -- and gives each `// @ pure` function, emitted as a Viper
`function`, a synthetic method to ask the same of it -- and drops the
postconditions: can the contract be met at all? The second keeps
everything and adds `assert false` last: can the body be run to the end, or
do the invariants and inhales along the way contradict each other? A loop
invariant that cannot survive its own exit passes the first and fails the
second. Both readings are inverted -- a probe that *fails* is the healthy
one -- and a function that panics is left out of the second, since Gno's
panic is what makes an end unreachable on purpose.

Silence from a probe means "no fault here", and that reading only holds if
the backend got through the file. A parse error, a prover crash, or no
probe reporting at all is **inconclusive**, not a finding -- real vacuity
is rare and localised, so "all of them" is a failed run. A contract the
backend rejects before reaching the body is reported apart too, because
that leaves the question open rather than answering it.
`check-vacuity.sh` runs both probes over testdata and names what it could
not run through, so an unchecked file is visible rather than silent. An
inconclusive result is a gap to report, not a fault to fail on: all three
of the ways the check can fail to run say so the same way.

What neither covers: a branch inside a body that nothing reaches. Minting
a tag for a type the model cannot see would be the easy way to create
one -- a case nothing can enter verifies and says nothing. It does not,
because `typeOf` is uninterpreted: `typeOf(x) == tag` is satisfiable for
any tag, so both arms are reachable and both are proved. What is lost is
precision about which arm runs, not soundness.

## Nightly property fuzz

`nightly.sh` takes the files `run.sh` hands to `prove`/`provemsg` with
`-verify`, asks the prover which functions it does not reject (one cached
`gnoprove -verify -gate -partial` per file), restates each surviving contract
`-oracle` can express as a `gno test`, and runs it with the fixed samples plus
`-fuzz N` seeded ones on the VM. Before the random draws, a deterministic
sweep tries the whole byte domain 0..255 at every integer width, every int in
-16..16, each integer type's edges (0, 1, min, max, max-1), and the values 0..8
paired across two integer arguments, so a contract false at one small value or
a small pair is caught every night rather than on a lucky draw. A function the
prover rejects is not fuzzed, and a file whose restatable contracts all fail
prints `skip <file> (not verified)`. A `run.want` twin loses only the methods
its row names and keeps fuzzing the rest, so one known-false function no longer
hides a checkable one. A cold verdict cache is never counted as verified: the
file prints `skip <file>: cache miss`. `-prove`, which CI passes, runs the
prover for such a file instead. The run exits non-zero on
any failure, when nothing passed, or when more than a tenth of the files that
reached the verdict check were skipped for a cache miss (a file with no
restatable contract never reaches it), so a cold cache cannot look green.
A sample that
breaks an ensures clause, or panics in a way the contract does not allow, is a
failed sample: the seed and the generated test are kept in
`nightly-fail/<date>/`. A file with a contract whose requires held on no
sample, or whose every sample panicked as the contract allows, prints
`vacuous` and is counted separately; `skip` means no restatable contract, no
verified function, a cache miss, or a file that cannot be built on the VM.
Files with package-level state run under `gno.land/r/`, where the VM allows
writes. The last line counts files in four buckets; the two lines before it
count the functions fuzzed, not verified and dropped as `run.want` methods,
and the cache misses over the files that reached the verdict check.

```sh
$ sh scripts/nightly.sh -seed 1 -n 3
seed: 1
skip corpus/gno.land/p/moul/once/v0/once.gno (no restatable contract)
ok corpus/gno.land/p/nt/grc20/v0/token.gno
...
skip testdata/fnarg4.gno (not verified)
skip testdata/opq/bind_q.gno (not verified)
nightly: 128 functions fuzzed, 2 not verified, 204 run.want methods skipped
nightly: 18 of 58 files reached the verdict check with a cache miss
nightly: 0 failed, 40 passed, 0 vacuous, 376 skipped
```

That is a real `-seed 1 -n 3` run. This machine's verdict cache held no entry
for 18 of the 58 files that reached the verdict check, so they were skipped;
that is over a tenth, so the run exits 1 -- a partial cache is not green either.
Against CI's restored cache most files are fuzzed instead.
`fnarg4` translates nothing and `bind_q`'s `Call` fails the prover, so neither
is fuzzed.

`-inject FILE` and `-inject-all` run the `run.want` twins as if they
verified; the run must catch them. The score counts only twins it could
build, and prints both the caught and the buildable restatable counts; twins
whose imports cannot be resolved or that `-oracle` cannot restate are listed
with a reason. What it cannot check: heap permissions, `old` over a heap
location, and ghost calls -- none of those has a Gno form, so the contracts
depending on them are skipped and counted.

## Certificates

`-cert` records what a run established and, in every other field, what it
cost. A record that drops the premises is a sticker; one that carries them
is evidence.

```sh
$ ./gnoprove -cert out.json -pkgpath gno.land/p/nt/ownable/v0 -excerpt -z3 ~/.gnoprove/z3/bin testdata/real/ownable.gno
...
out.json: PARTIAL
  3 of 3 functions proved on 4 premises assumed that nothing checks, 6 premises
  assumed and tested on the VM by an oracle (check-premises.sh), 7 reads assumed
  to be functions; vacuity PASS/PASS; an excerpt of gno.land/p/nt/ownable/v0, not the package
```

It is not reachable without the backend: the flag runs Silicon and both
vacuity probes, because a certificate written from a translation alone
would claim a proof that never ran. The verdict is computed from the lists
rather than taken from the backend, and it is the weakest link -- an
excerpt is never `PROVED`, nor is a run resting on a premise.

```sh
$ ./gnoprove -recheck out.json -pkgpath gno.land/p/nt/ownable/v0 testdata/real/ownable.gno
reproduced: PARTIAL
```

`-recheck` is the whole trust model. The certificate names the prover
revision, the solver image by digest and the canonical source hash, so
anyone with Docker can run it again and say the record is wrong; a
difference in the source hash, the verdict or any of the lists exits
non-zero and names what moved.

Give `-pkgpath` when the source does not say which package it is (no
`// PKGPATH:` line, no `gnomod.toml`, no on-chain twin `check-verbatim.sh`
pairs it with): the certificate's own word for it is not taken.

Two fields say what the proof is worth to a caller. `requires`, and a
run's `REQUIRES` line, lists each entry's author-written preconditions
other than permission, in the sugar as written: an obligation checked at
every call inside the package and owed by every caller outside it, never a
premise (`check-untested.sh` does not count it). For an excerpt that
`check-verbatim.sh` pairs with its on-chain package, `package.coverage`,
and each `INVARIANT` line, says how many of that package's exported
functions the run proves; below all of them, the invariant holds between
transactions only for the covered entries. "Exported" is the name's own:
a method with an exported name on an unexported type counts, as an entry
and in the coverage. A package-scope certificate whose files are paired,
as the replay ones are, gets the coverage too.

```sh
$ ./gnoprove -o /tmp/store.vpr testdata/real/users/store.gno
REQUIRES (what a caller owes before each entry): (*UserData).Delete: u != nil ==> bstored(addressStore, bkeyOf(addressStore, u)) == u; ...
INVARIANT (..., so it holds between transactions for the covered entries; coverage: 25 of 29 exported functions of gno.land/r/sys/users): ...
```

A certificate splits what the proof assumes in two: `premisesTested`,
clauses an oracle under `oracle/` runs on the VM (`check-premises.sh`;
`ErrX is not nil` for a `var ErrX = errors.New(...)` is one, and `-oracle`
restates it per file), and `premises`, which nothing runs. `check-untested.sh`
holds the second list to account: over the shipped certificates and every
`corpus/gno.land` and `examples` file (translated, not proved), each untested
premise must appear in the allowlist `oracle/ALLOW` as
`<premise> -- <why no VM test can state it>` -- a permission-only contract,
a raw Viper `assume`/`inhale`, a stub with no clause -- or in the backlog
`oracle/UNTESTED`, which nobody has explained yet. A premise in neither
fails, and so does a line nothing assumes any more. A VM-checkable premise is given an oracle, never an entry.
A file-local raw contract over a stdlib call is a documented gap listed in
`oracle/ALLOW`, not a free pass: no oracle runs it, so it must be true of
the VM (registry.gno's `SplitN` once claimed two pieces where one comes back).

Premises name the realm gaps (`oracle/REALMS_GAP`, gnoprove-realms.md §3): gap 1, a handed-out
`/p/` object, is retired by T104's exposed set (havocked at re-entry; an invariant naming it is refused), and
since T109 no certificate prints its premise; gap 2, a third realm's code in a realm we call, is retired
by T103: every static call into a `/r/` package is a re-entry point, so no premise is printed for it; gap 3, a stored
function value called with our `cur`, listed but not yet printed. `check-premises.sh` runs
`oracle/realms/<gap>/`, a `gnowork.toml` workspace whose filetests print each proved claim false on the VM.

The image is recorded by digest only. `-cert` refuses a tag that resolves
to no local digest; `-image <ref@sha256:…>` is what then runs and is
recorded. `-recheck` refuses a certificate whose digest differs from the
image it would run (`IMAGE DIFFERS`), unless `-recheck-any-image` is passed.

`realm/` is a registry for these records on gno.land, and `-callargs`
prints the `gnokey` call that files one. The chain checks neither the proof
nor the binding to the package -- a realm cannot read another package's
source and a solver cannot run in the VM -- so what the registry offers is
a signed, reproducible claim, which is what every badge it renders says.


## What needs no annotation at all

`-safety` drops the author's contracts and proves only what needs nothing
from them: division by zero, index bounds on a slice the function owns, and
termination. That is the tier-0 claim -- the one where a user writes
nothing -- and the adoption note said to measure the set before promising
it. Over every package under `examples/gno.land/p`, at `0ecad02`:

```
230 files parsed, 140 translated
 73 verify with nothing written at all
 67 reach the backend well-formed and fail for want of a specification
  0 ill-typed, 0 parse errors
```

Of the 129 files with any error, **98 fail only for want of a permission**:
the function reads a field through a pointer and nothing granted it. That
is not a missing feature. It is the adoption note's own claim with a number
behind it -- Gno cannot give away as much as Move, because a pointer forces
`acc(...)` and `acc(...)` is an annotation.

So the tier-0 promise is **73 files out of 230**, and it is worth saying
plainly that this is small. It is small for a structural reason rather than
an immature one, and no amount of work on the translator moves it: what
moves it is someone writing `acc(...)`.

One caveat on every number above and below. Until `091ac80` a prover that
hit the ten-minute limit kept running: the limit killed the `docker run`
client and `--rm` detached the container from it. One such orphan held a
core and 6GB of a 7.75GB machine, and the next file queued behind it until
its own limit fired -- counted as a failure though it never started. So
earlier counts may be pessimistic by an unknown amount, and the direction
of the error is known: never optimistic.

`well-formed` has gone 613 -> 641 -> 688 -> 717 -> 725 -> 776 -> 766 -> 870
-> 932 -> 949 -> 957 -> 1050 -> 1068 -> 1109 -> 1198 -> 1421 -> 1576 across
seventeen runs of this suite. The last step is the one described above: no
file is ill-typed any more, so the share of what translates that the
backend accepts is 97.4% rather than 91.0%.

Several of those steps were each one bug. The step to 688: `if x := f(); cond`
dropped its init statement, and lines reading `undeclared identifier err`
fell from 47 to 3. The step to 1050: a synthetic literal shared an
identifier's span, so `l.size++` read a constant where a field was meant.
The step to 1109 was another: `s += t` reached for Viper's `+`, which on a
sequence is not concatenation. The largest, to 1421, was mostly one fact
about the target language -- Viper's locals are block-scoped while the
blocks here are flattened, so a `var` emitted in one arm of an if/else
chain was not in scope in the next. One file had 263 undeclared
identifiers from it, 154 of them `i`.

Most of the largest steps were single bugs rather than features, and none
of them was found by looking for it. Each surfaced when unrelated work let
some file translate far enough to reach the backend and be told.

The dip to 766 is the one worth reading. Slice literals raised `translated`
and lowered this, because files whose first blocker was gone then reached
the backend and failed there on bugs nothing had exercised before: `0xC2`
passed through to Viper verbatim, two `range` loops in one method shared an
index name, and a quantifier binding collided with a Gno local called `i`.
Fixing those took it to 870. Coverage going up is not the same as the
output getting better, and only the second number says which happened.

The top blocker needs reading carefully, twice over. 309 functions stop at
"calling a function value is unsupported without a contract bound to it" --
and that is the author's work, not the tool's: bind a contract with `is`
and it goes. The corpus carries no annotations, so every such call is
refused by design. What a measurement over unannotated code can show is
how far the translator gets before it needs a human, not how much is
provable.

What is left that is the tool's own is now short: slicing a *local* array
(18, all in two files), assigning to a package-level variable (5), `delete`
on a map (3), `new` of a type from an unmodelled package (3), `&x[i]` (2),
and then a tail of ones. The seven "declared as both" entries are not a
missing feature but the refusal described above.

Measure it yourself with `-report <dir> -check`. The counting is per
function, not per file, because one unsupported construct used to hide every
other function in its file.

So far this has found a great many bugs in gnoprove and none in Gno. Running
it over the whole corpus produced 74 verification failures: 72 were missing
specifications, and 2 were unchecked type assertions on container contents
that a package-private invariant makes safe. On mature, well-tested code,
verification mostly buys coverage of the input space and precision of
statement, not defect discovery.

The bugs it finds in *gnoprove* are the ones worth watching, because they
are silent. Writing the GRC20 proof turned up `led.totalSupply += amount`
being translated as `led.totalSupply = amount`: compound assignment dropped
its operator, in 168 places across the corpus. A proof about that output
would have been a proof about a different program. Extending it to
`TransferFrom` turned up a second: `if x := f(); cond` dropped its init
statement, in 183 places. That one the backend caught as an undeclared
identifier, which is the difference between a bug that wastes a day and a
bug that invalidates a result.

Adding `&x.f` turned up two more of the silent kind, both about pointers to
structs. `*c = *d` was emitted as `c := d`, which rebinds a local and loses
a write the caller can see; it now copies field by field. And `*p` on a
`**T` was treated as the identity, because the test for "points at a struct"
stripped a pointer first and so could not tell `*T` from `T`.

[design.md](design.md) is the design journal: the encoding, what was
tried, and what went wrong.
