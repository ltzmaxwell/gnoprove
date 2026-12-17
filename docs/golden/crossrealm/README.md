# crossrealm: realm A's invariant for any caller, and a realm B that may not write A's state

A two-realm excerpt rebuilt from the realm fixture shape used by the golden
cases: a realm with a package invariant and a second realm that acts on it,
plus a direct write to a value of another realm's type (a gno filetest whose
expected verdict is a refused write). Realm A
(`gno.land/r/gnoprove/golden/crossrealm`, `crossrealm.gno`) keeps a counter
under the invariant `total >= 0` and exports a crossing entry `Deposit`; realm
B (`gno.land/r/gnoprove/golden/crossrealmb`, `crossrealm_b.gno`) calls it with
`cross(cur)`. It is an excerpt: the types and functions are cut to what the
claims need and the names are shortened. The contracts, the package invariant
and the run-time checks are written for this page (upstream's fixtures are
contract-less). In the SOURCE files there is no `assume`, no `inhale`, no trusted clause and no
extra specification module. The tool's own translation does add assumptions: the
caller assumption of the two-realm run quoted under "What it rests on", and a
`panic` is translated as a path on which nothing more is proved.

This case is the `-realms` gate: the tool proves each `.gno` file of a
directory as one realm, with the other realms abstracted, and the main run is
the pair in this folder. The any-caller claim is proved on `a_alone/`, which
holds A's file alone, because the pair run quietly assumes who the caller is:
see "What it rests on". The `// @ nopanic` claims are read off a package run of
`crossrealm.gno` (`-verify -vacuity`), not a realm run: `certificate.json`
records that run and `-recheck` re-runs it. The realm runs themselves still
have no certificate, no `-recheck` and no `-vacuity`.

## What is proved

- **If `Deposit` returns, then the counter is `old(total) + n`, it is still
  non-negative, and A's invariant holds -- for every caller and every `int`
  `n`.** The evidence is the `a_alone/` run (`verified 4 functions`, exit 0):
  its emitted `Deposit` has no caller fact (no `inhale frameRealmPath(...)`
  line), so `cur` stands for any caller, not for B. The run-time checks are in
  the body, not required of the caller: `if n < 0 { panic(...) }` and
  `if n > 9223372036854775807-total { panic(...) }`.
  `// @ ensures total == old(total) + n`
  `// @ ensures total >= 0`
  `// @ invariant total >= 0`
- **`Deposit` returns whenever `n >= 0` and `n <= 9223372036854775807 -
  total`.** This is the package run's `nopanic if` claim: inside the condition
  neither check fires, and the `ensures` above still hold on every return,
  whatever the condition. It is not a `requires`: a caller outside it owes
  nothing, and the body's checks are still what the `ensures` are proved
  from. `broken_deposit_panic/` panics at `n == 7`, inside the condition,
  and the claim fails.
  `// @ nopanic if n >= 0 && n <= 9223372036854775807 - total`
- **`Count` returns for every caller; when it returns it is the counter and it
  is non-negative.** It has no panic path, so its `nopanic` claim needs no
  `requires`; `broken_count_panic/` adds one and the claim fails.
  `// @ nopanic`
  `// @ ensures res0 == total && res0 >= 0`
- **`Box` returns for every caller; when it returns it is A's own object.** The
  tool also infers `ensures owned(result)`, which is not written by hand.
  `// @ nopanic`
  `// @ ensures res0 == book`

The `-verify -vacuity` run proves all four functions (`Deposit`, `Count`,
`Box` and `init`); `certificate.json` records `"nopanic": ["Box", "Count",
"Deposit if n >= 0 && n <= 9223372036854775807 - total"]`, `"requires": []`
and `"vacuity": {"contracts": "PASS", "bodies": "PASS"}`; its verdict is
`PARTIAL` only because the source is an excerpt. The `NOPANIC` line names the
three functions, `Deposit (if n >= 0 && n <= 9223372036854775807 - total; ...)`
with its condition as written; each parenthetical also lists what the tool
generated (permissions and the invariant). The
`a_alone/` run verifies 4 functions. The pair run verifies A (4 functions) and
B (1 function), exit 0; B's `Pay` calls `Deposit` and `Count` and makes no
claim of its own. The pair run is kept for what it does show: B's crossing
call goes through the model's re-entry point, and B cannot write A's state
(the write twin below).

## What it rests on

- **The pair run assumes who calls A.** When one realm file in the directory
  calls A's exported function, the tool puts this into `Deposit`'s emitted
  body:

      inhale framePrev(frameOf(cur)) == tmp0
      inhale frameRealmPath(tmp0) == Seq(103, 110, 111, 46, 108, 97, 110, 100, 47, 114, 47, 103, 110, 111, 112, 114, 111, 118, 101, 47, 103, 111, 108, 100, 101, 110, 47, 99, 114, 111, 115, 115, 114, 101, 97, 108, 109, 98)

  The sequence is the bytes of `gno.land/r/gnoprove/golden/crossrealmb`. In
  plain words: in this run the tool assumes the only caller of A's exported
  functions is the realm(s) in the directory. No status line names it. That is
  why the caller-checking variant verifies in the pair run
  (`notproved_other_caller_in_pair_run/`) and why the any-caller claim above
  uses `a_alone/`: there the emitted `Deposit` has `inhale frameOf(cur) == top`
  and no `framePrev`/`frameRealmPath` line at all.
- `INFERRED`: `Box: ensures owned(result)`. The model concludes from the
  points-to result that the object `Box` returns is A's, and assumes that
  clause after calls to `Box`. Nothing checks it against the VM.
- `EXPOSED`: `book (returned by Box)`. `Box` hands A's object out (realm gap
  1); the model forgets it at every re-entry point.
- `RE-ENTERED`: a static call into `gno.land/r/.../crossrealm` is a re-entry
  point, so the model forgets whatever a realm holds. A call into another
  realm is not assumed to run only its own code.
- The invariant at each exported entry is a checked induction, not a promise
  to the caller: the tool proves `init` establishes `total >= 0`, assumes it
  on entry to `Deposit`, `Count` and `Box`, and proves it again at every exit.
- `inI64`: Gno `int` is a 64-bit value, and the model emits `inI64` on
  parameters and on the global. That is the type, not a caller obligation.
- `Deposit` owes the caller nothing: its range is checked in the body, not a
  `requires` of the contract, so the certificate records no `requires`.
  `Count` and `Box` carry no condition either. The range is the `nopanic if`
  condition instead: it bounds only the claim that `Deposit` returns, so every
  `ensures` and the checks themselves are still proved for any `n`. The
  condition reads `total` at entry, where the invariant `total >= 0` holds.
- **The write check is on the type, not on the object.** The emitted check
  before B's write in `broken_write/` is

      inhale rlm(tmp1) == 2
      assert rlm(tmp1) == 1 // write check: cannot directly modify readonly tainted object

  `tmp1` is a fresh reference with no link to the object being written, so the
  tool rejects *any* write by B to a field of an object of A's type, whatever
  the object. It does not rest on a stamp of `book`, nor on the inferred
  `owned(result)`. The VM panics on the same write.
- Realms, gas and persistence are not modelled; this page claims nothing about
  them.

## Not proved here

- **`Deposit` outside its condition.** For `n < 0` or an overflowing `n` the
  page claims nothing about returning; the VM shows those calls abort
  (`vm/no_check`, `vm/abort`, `vm/npif_outside`). `init` is not claimed.
- **The realm runs have no vacuity probe.** The package run's `-vacuity`
  passes (`all 6 contracts are satisfiable`, `all 5 bodies can be run to the
  end`), so the new contracts are not vacuous and a returning body exists; the
  realm runs print no such line.
- **A plain user call was not examined.** No run here has a user (a
  non-realm caller) call A; the frame model has a user path, but this page
  does not use it. **Re-entry through a third realm was not examined**
  (gap 2), so the page says nothing about it.
- **The pair run covers only B as the caller** (the assumption above). The
  any-caller claim comes from `a_alone/`, and even that is conditional: it
  proves "if `Deposit` returns, then ...", not that any third realm's call
  returns. The VM program below shows one third-realm call that does.
- **B's call is not part of a proof.** `-realms` proves each file on its own
  and abstracts the imported realm: B's emitted file says of A's
  functions "no contract, so it promises nothing". So `Pay` has no
  postcondition and the page does not claim one. What is proved is A's own
  exported entry `Deposit`; that B calls it with real values is the VM
  filetest below, and a test is not the proof. `Pay` can also abort when
  `Deposit` refuses an argument, and nothing is proved about that path.
- **Gap 1, handing out a pointer:** an object of a `/p/` named type with
  methods leaves the realm by pointer and any holder runs its methods with
  the realm's authority. This page hands out A's own `/r/` object and the VM does
  panic on a direct field write, but a holder could still run an exported
  method on it; `Book` has no methods, so that route is absent here, and the
  gap is not modelled. Its oracle directory is `oracle/realms/handout`: there
  the VM stores the object in tx 1 and writes through the holder in tx 2
  (`handout_twotx.txtar`); `oracle/REALMS_GAP` lists the gap.
- **Gap 3, who the caller is:** a stored function value that A cur-calls with
  its own `cur` crosses into A's entries as A (`Previous() == self`). This page
  has no stored function value and never asks who the caller is; the gap is
  not covered. Its oracle directory is `oracle/realms/curcall`: there the VM
  stores the function value and calls it with our `cur`, so `Previous()` is
  self and the call enters as us; `oracle/REALMS_GAP` lists the gap.
- The `TERMINATES` line prints `NO TERMINATION PROOF (no decreases clause;
  proved only if it returns)` for the entries; none loops or recurses, so the
  `nopanic` claim's termination is the absence of a loop, not a measure.
- The value of `book.Note` is A's init value; nothing proves a read of it, and
  the VM test only shows `1`.

## The broken twins

Each twin is the good file with one small code change and the contracts
unchanged. `expect.txt` records the method and the assertion each fails on;
`want.frag` names the methods. All prover lines below were produced by the
runs in `Reproduce`.

**`broken_count_panic/` -- `Count` panics under its `nopanic` claim.** It is
the good file with one branch added to `Count` and the contracts unchanged:

    if total > 5 {
        panic("big")
    }

`Count` carries `// @ nopanic`, so the emitted body has `assert false //
nopanic: panic` on that branch, and the run must fail there. The prover's
line:

    docs/golden/crossrealm/broken_count_panic/crossrealm.gno: in Count: [0] Assert might fail. Assertion false might not hold. (crossrealm.vpr@369.12--369.17)

This twin and `broken_deposit_panic/` test the page's `nopanic` claims: the
other failing twins test the invariant. `run.want` and `want.frag` pin the method
`Count`, `gate.frag` pins the clause `// nopanic: panic`, and `expect.txt`
records `Count` and `Assertion false might not hold.`

**`broken_deposit_panic/` -- `Deposit` panics inside its condition.** It is
the good file with one branch added before `total += n` and the contracts
unchanged:

    if n == 7 {
        panic("seven")
    }

`n == 7` is inside `n >= 0 && n <= 9223372036854775807 - total` whenever
`total` is at most the maximum minus 7, so the emitted body has `assert
(npc_entry) ==> false // nopanic: panic` on that branch and the run must fail
there. The prover's line:

    docs/golden/crossrealm/broken_deposit_panic/crossrealm.gno: in Deposit: [0] Assert might fail. Assertion npc_entry ==> false might not hold. (crossrealm.vpr@351.12--351.33)

`run.want` and `want.frag` pin `Deposit`, `gate.frag` pins `// nopanic:
panic`, and `expect.txt` records `Deposit` and `Assertion npc_entry ==> false
might not hold.` On the VM, `vm/npif_inside/main.gno` (deposit 7, then the
largest returning deposit) passes on the good file and fails on this one with
`unexpected panic: seven`.

**`broken_no_check/` -- the checks are gone.** It is the good file with both
`if ... { panic(...) }` blocks removed and the contracts unchanged. A negative
`n` or an overflow then reaches `total += n`, breaking `ensures total >= 0` and
the invariant. The prover's line:

    docs/golden/crossrealm/broken_no_check/crossrealm.gno: in Deposit: [0] Postcondition of Deposit might not hold. Assertion globals().glob_total >= 0 might not hold. (crossrealm.vpr@332.11--332.36)

`vm/no_check/main.gno`, run against the good code and against this code:

    good:  before count 0
           unexpected panic: negative deposit   (the transaction aborts)
    twin:  before count 0
           after count -5

The overflow edge is `vm/abort/main.gno`: it fills the counter to
`9223372036854775807` and then deposits `1`; on the good code the filetest
passes with `// Error: deposit overflows`, while on this code the same call
wraps and prints `unreachable count -9223372036854775808`.

The checks' two edges are `vm/boundary/main.gno` (inside: with the counter at
0, `Deposit(9223372036854775807)` returns and leaves it there) and
`vm/abort/main.gno` (outside: the next deposit aborts). The `nopanic if`
condition's edges at a non-zero counter are `vm/npif_inside/main.gno` (counter
7, `Deposit(9223372036854775800)` returns: `after count
9223372036854775807`) and `vm/npif_outside/main.gno` (one more: `// Error:
deposit overflows`). These are the VM's word for the code's behaviour, not
the proof.

**`broken_other_caller/` -- A trusts that the caller is B.** This is the twin
for the any-caller claim. `broken_other_caller/crossrealm.gno` is A alone
(there is no B file in that folder, so the run has no caller fact) with this
added to `Deposit` after the two argument checks:

    if cur.Previous().PkgPath() != "gno.land/r/gnoprove/golden/crossrealmb" {
        total = -1
        return
    }

A third realm (not B) that calls `Deposit(3)` then leaves the counter at
`-1`, breaking `ensures total >= 0` and the invariant. Proved A alone, the
twin fails; the prover's line:

    docs/golden/crossrealm/broken_other_caller/crossrealm.gno: in Deposit: [0] Postcondition of Deposit might not hold. Assertion globals().glob_total >= 0 might not hold. (crossrealm.vpr@375.11--375.36)

`vm/other/main.gno`, a third realm calling `Deposit(3)`, run against the good
code and against this twin:

    good:  ok ./mod/other
    twin:  before count 0
           after count -1   (the expected line is "after count 3")

**`notproved_other_caller_in_pair_run/`** is not a twin: it is the same bad A
plus B, shipped to show what the pair run does not cover. The pair run
**accepts** it -- `verified 4 functions` for A, `verified 1 functions` for B,
exit 0 -- because its `inhale frameRealmPath(...)` line says the caller is B.
The A-alone run of `broken_other_caller/` rejects the same A. So "A's
invariant holds for every caller" is not what the pair run proves.

**`broken_write/` -- B writes A's box directly.** In
`broken_write/crossrealm_b.gno`, after `Deposit`, `Pay` adds:

    p := a.Box()
    p.Note = 9

The tool rejects the write with the fresh-reference check quoted above. The
prover's line:

    docs/golden/crossrealm/broken_write/crossrealm_b.gno: in Pay: [0] Assert might fail. Assertion rlm(tmp1) == 1 might not hold. (crossrealm_b.vpr@351.10--351.24) (the VM panics here: cannot directly modify readonly tainted object)

`vm/write/main.gno`, run against the good code and against the twin, prints:

    good:  ok ./mod/write;  before count 0 box 1 / after count 5 box 1
    twin:  before count 0 box 1
           panic: cannot directly modify readonly tainted object (use a method or crossing function): p<VPBlock(1,2)>.Note

**`broken_invariant/` -- A's exported function breaks A's own invariant.**
`broken_invariant/crossrealm.gno` changes `Deposit`'s body from `total += n`
to `total += n - 10`; its own checks still pass a valid `n`, so the shipped
invariant is broken by A's own exported entry. The prover's line:

    docs/golden/crossrealm/broken_invariant/crossrealm.gno: in Deposit: [0] Postcondition of Deposit might not hold. Assertion globals().glob_total >= 0 might not hold. (crossrealm.vpr@332.11--332.36)

`vm/invariant/main.gno`, run against the good code and against the twin:

    good:  before count 0 box 1
           after count 5 box 1
    twin:  before count 0 box 1
           after count -5 box 1

`-realms` has no `-counterexample` (the flag is for `-verify` on a package),
so no counterexample output is pasted for any twin.

## Reproduce

The prover is one at a time; `run.sh`'s `acquire`/`release` does the lock, and
the `-recheck` line is inside it too. Set `<z3dir>` to a directory holding
`z3`.

```sh
./gnoprove -verify -vacuity -z3 <z3dir> docs/golden/crossrealm/crossrealm.gno
./gnoprove -verify -vacuity -z3 <z3dir> docs/golden/crossrealm/broken_count_panic/crossrealm.gno  # must fail: Count, // nopanic: panic
./gnoprove -verify -vacuity -z3 <z3dir> docs/golden/crossrealm/broken_deposit_panic/crossrealm.gno  # must fail: Deposit, // nopanic: panic
./gnoprove -cert docs/golden/crossrealm/certificate.json \
    -pkgpath gno.land/r/gnoprove/golden/crossrealm -excerpt \
    -z3 <z3dir> docs/golden/crossrealm/crossrealm.gno
./gnoprove -recheck docs/golden/crossrealm/certificate.json \
    -z3 <z3dir> docs/golden/crossrealm/crossrealm.gno
./gnoprove -realms docs/golden/crossrealm -verify -vacuity -z3 <z3dir>
./gnoprove -realms docs/golden/crossrealm/a_alone -verify -vacuity -z3 <z3dir>
./gnoprove -realms docs/golden/crossrealm/broken_write -verify -vacuity -z3 <z3dir>
./gnoprove -realms docs/golden/crossrealm/broken_invariant -verify -vacuity -z3 <z3dir>
./gnoprove -realms docs/golden/crossrealm/broken_no_check -verify -vacuity -z3 <z3dir>
./gnoprove -realms docs/golden/crossrealm/broken_other_caller -verify -vacuity -z3 <z3dir>
./gnoprove -realms docs/golden/crossrealm/notproved_other_caller_in_pair_run -verify -vacuity -z3 <z3dir>
```

The VM evidence is Gno code under `vm/` (one module; a `gnowork.toml` sits
beside it). Each `vm/<what>/main.gno` is a filetest program; rename it to
`z_<what>_filetest.gno` in a scratch copy against the good code and against
the twin's file. `vm/claims/claims_test.gno` is a hand-written test, not the
proof.

```sh
GNO=<gno-checkout>
BIN=$(mktemp -d)/gno   # go build -C "$GNO" -o "$BIN" ./gnovm/cmd/gno
R=docs/golden/crossrealm
S=$(mktemp -d)
stage() { rm -rf "$S/mod" && cp -R $R/vm "$S/mod" && : > "$S/gnowork.toml" &&
  for d in write invariant no_check abort other boundary npif_inside npif_outside; do
    mv "$S/mod/$d/main.gno" "$S/mod/$d/z_${d}_filetest.gno"; done; }
# good: the six filetests and the hand-written claims test
stage && (cd "$S" && GNOROOT=$GNO $BIN test ./mod/write/ ./mod/invariant/ ./mod/other/ ./mod/boundary/ \
  ./mod/npif_inside/ ./mod/npif_outside/ ./mod/claims/)
# good: the overflow abort (passes: // Error: deposit overflows)
stage && (cd "$S" && GNOROOT=$GNO $BIN test ./mod/abort/)
# good: the negative abort (fails on purpose: unexpected panic: negative deposit)
stage && (cd "$S" && GNOROOT=$GNO $BIN test ./mod/no_check/)
# twin: no sign check (passes: after count -5)
stage && cp $R/broken_no_check/crossrealm.gno "$S/mod/crossrealm/crossrealm.gno" &&
  (cd "$S" && GNOROOT=$GNO $BIN test ./mod/no_check/)
# twin: B writes A's box
stage && cp $R/broken_write/crossrealm_b.gno "$S/mod/crossrealmb/crossrealm_b.gno" &&
  (cd "$S" && GNOROOT=$GNO $BIN test ./mod/write/)
# twin: A subtracts 10
stage && cp $R/broken_invariant/crossrealm.gno "$S/mod/crossrealm/crossrealm.gno" &&
  (cd "$S" && GNOROOT=$GNO $BIN test ./mod/invariant/)
# twin: Deposit panics at n == 7 (fails: unexpected panic: seven)
stage && cp $R/broken_deposit_panic/crossrealm.gno "$S/mod/crossrealm/crossrealm.gno" &&
  (cd "$S" && GNOROOT=$GNO $BIN test ./mod/npif_inside/)
# twin: A trusts that the caller is B, and a third realm calls
stage && cp $R/broken_other_caller/crossrealm.gno "$S/mod/crossrealm/crossrealm.gno" &&
  (cd "$S" && GNOROOT=$GNO $BIN test ./mod/other/)
```

The good runs printed `ok ./mod/write`, `ok ./mod/invariant`, `ok ./mod/other`,
`ok ./mod/boundary`, `ok ./mod/npif_inside`, `ok ./mod/npif_outside`,
`ok ./mod/claims` and `ok ./mod/abort`; the good
`no_check` run printed the panic above, and the four runs against twin files
printed the values shown in "The broken twins" (the overflow edge on
`broken_no_check` wraps instead of aborting). The gate lines are in
`gate.frag`, the expected failing methods in `want.frag` and the exact
assertions in `expect.txt`; no VM run is needed for `broken_count_panic`,
whose failure is in the proof, not in a transaction. The `broken_deposit_panic`
run against `vm/npif_inside` fails with `unexpected panic: seven` at
`crossrealm.gno:32`.

## Tool

```
gnoprove 0.0.0-dev
image ghcr.io/viperproject/gobra@sha256:866c80ba6435841e106896f414a4a38cda71e4bb85de25e9bd00bc2d718843f4
carbon sha256:89ee98b4e6eec2038a11b79f623702288a57335dd3619b795242c8a4b24d87d3
z3 5.3.3
```
