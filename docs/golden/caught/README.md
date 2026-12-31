# caught: an escrow whose books must balance

`caught.gno` is a small escrow: `Deposit` pays money in under a deposit id,
`Release` pays the whole open deposit back and closes it, `Refund` pays back
at most the amount that was deposited. The claim on this page is its books
balance: **what the escrow holds equals the sum of its open deposits**.

The file is a self-contained example realm: these three entry points are the
whole of it. The certificate records it as an excerpt only because it was
written with `-excerpt`.
The `// @` contracts, the package invariant and the overflow bound below are
written for this page; the Go code is the escrow as it runs on the VM. Every
exported function validates its own arguments at run time (a non-positive
amount or request panics, a deposit that would overflow the total panics, an
unknown or closed id is a clean no-op), so no function carries a `requires`:
the certificate's `requires` list is empty. Instead each function says when
it returns: `Release` always, `Deposit` and `Refund` exactly on the inputs
their own checks let through.

## What is proved

- `Deposit` returns whenever the amount is positive and fits under the total:
  `// @ nopanic if amount > 0 && amount <= 9223372036854775807 - held`.
  These are exactly the inputs its two explicit panics let through.
- `Release` returns on every call: `// @ nopanic`.
- `Refund` returns whenever the request is positive:
  `// @ nopanic if requested > 0`.
- "Returns" means no reachable panic (explicit, nil dereference, failed type
  assertion, or inside the avl calls, whose `nopanic if t != nil` flags are
  tested on the VM) and no loop; running out of gas is outside the claim. The
  certificate lists the three under `"nopanic"`.
- If `Deposit` returns, then `amount` was positive and did not overflow,
  it added `amount` to what the escrow holds and to that id's open deposit,
  and left every other deposit unchanged:
  `// @ ensures amount > 0 && amount <= 9223372036854775807 - old(held)`,
  `// @ ensures held == old(held) + amount`,
  `// @ ensures bal(deposits, id) == old(bal(deposits, id)) + amount`,
  `// @ ensures for each k, b in deposits where k != id: b == old(b)`.
- If `Release` returns, then it paid exactly the open deposit, closed it,
  and left every other deposit unchanged:
  the returned amount is that deposit's old balance, what the escrow holds fell
  by it and the deposit is now zero:
  `// @ ensures held == old(held) - old(bal(deposits, id))`,
  `// @ ensures bal(deposits, id) == 0`,
  `// @ ensures for each k, b in deposits where k != id: b == old(b)`,
  `// @ ensures result == old(bal(deposits, id))`.
- If `Refund` returns, then `requested` was positive, it paid the smaller of
  the deposit and the request, the returned amount is that smaller value, the
  books moved by exactly it, and every other deposit is unchanged:
  `// @ ensures  requested > 0`,
  `// @ ensures  held == old(held) - ite(old(bal(deposits, id)) < requested, old(bal(deposits, id)), requested)`,
  `// @ ensures  bal(deposits, id) == old(bal(deposits, id)) - ite(old(bal(deposits, id)) < requested, old(bal(deposits, id)), requested)`,
  `// @ ensures  for each k, b in deposits where k != id: b == old(b)`,
  `// @ ensures  result == ite(old(bal(deposits, id)) < requested, old(bal(deposits, id)), requested)`.
- After every call that returns, the deposits tree exists and the books
  balance, stay non-negative and fit in an `int` (a call that panics returns
  no final state for the tool to check):
  `// @ invariant deposits != nil && held == sum(deposits) && 0 <= held && held <= 9223372036854775807`.
  The `deposits != nil` part is what the three nopanic claims need for the
  avl calls; `init` establishes it from `avl.NewTree()`, whose model says the
  new tree is not nil (checked by `oracle/avl/avl_test.gno` on the VM).

The tool proved all four functions (`Deposit`, `Release`, `Refund`, `init`)
and the certificate records `"verdict": "PARTIAL"` (excerpt scope, see
below), `"vacuity": {"contracts": "PASS", "bodies": "PASS", "vacuous": [], "unread": []}`,
`"nopanic": ["Deposit if amount > 0 && amount <= 9223372036854775807 - held", "Refund if requested > 0", "Release"]`
and no refused function. `-vacuity` also reports that both nopanic conditions
can hold.

## What it rests on

The certificate names 15 premises it assumes, and an oracle that
`check-premises.sh` runs tests every one: its `premises` list (nothing checks
them) is empty. Its `nopanicPremises` list has 6 more, the library flags
`(*avl.Tree).Get` and `Set` `if t != nil` in `Deposit`, `Refund` and `Release`,
also tested by the `avl` oracle. The `avl/ledger` module's bodiless `bal`, `sum` and
`keyCount` (named by the contract of `NewTree`) are quoted and called by
`oracle/avl/avl_test.gno`; `keyRank` is not reached by this excerpt. One read is assumed to be a function:

- `avl_NewTree`, `avl_Tree_Get`, `avl_Tree_Set_g`, `avl_Tree_Remove`,
  `avl_Tree_Has`, `avl_Tree_Size`, `avl_Tree_GetByIndex`,
  `avl_Tree_Iterate`, `avl_Tree_ReverseIterate`, `avl_Tree_IterateByOffset`,
  `avl_Tree_ReverseIterateByOffset`: tested by `oracle/avl/avl_test.gno`.
- `gno0p9_address_String` and read `gno0p9_address_IsValid`: tested by
  `oracle/address/address_test.gno`.

The nopanic claims rest on two more flags of the same model, listed under
`"nopanicPremises"`: `(*avl.Tree).Get if t != nil` and
`(*avl.Tree).Set if t != nil`, both tested on the VM.

No caller must ensure anything: the certificate's `requires` list is empty and
`grep '// @ requires' caught.gno` finds nothing.

The escrow's deposits are an `avl.Tree` seen through the shipped `avl/ledger`
model; the tree's own state is opaque, so the claims are about balances and
their sum, not about how the tree stores them. That model declares `sum`
non-negative for any tree, so the `0 <= held` half of the invariant rests on
that clause as well as on the code's checks; it is not something the Gno code
re-establishes for an arbitrary tree.

## Not proved here

- **There is no caller check.** `Deposit`, `Release` and `Refund` take an id
  and amounts and nothing else: anyone may call `Release` or `Refund` for any
  id. The example is about the books, not about who is allowed to move them.
- **No real coins move.** "pays" is a returned `int`; there is no banker call
  and `Deposit` does not check that any coins were sent. The books are numbers
  in the realm's storage, not funds.
- The certificate verdict is `PARTIAL` because the certificate was written
  with `-excerpt`: it proved 4 of 4 functions in this self-contained example,
  and there is no other code it is an excerpt of.
- The file has no `// PKGPATH:` line: it is proved as a package with a
  package invariant. Realm stamps, taint, persistence and gas are not modelled
  at all, and this page claims nothing about them.
- The tool still prints `NO TERMINATION PROOF (no decreases clause)` for
  `Deposit`, `Release` and `Refund`: that line is about measures, and none of
  them loops or recurses, which the nopanic proof checks.
- The `nopanic if` conditions prove that calls inside them return, and the
  `ensures amount > 0 && amount <= 9223372036854775807 - old(held)` and
  `ensures requested > 0` postconditions prove that calls outside them never
  return normally (so zero-amount deposits and refunds cannot pass silently).
- Gas and the allocation limit are not modelled: a call inside its condition
  can still run out of gas.

## The broken twins

Each twin is `caught.gno` with one code change and the contracts unchanged.
The counterexample values below are the ones the prover printed for this
commit; another run may pick other values for the same failure.

**`broken_panic_deposit.gno`** — `Deposit` starts with `panic("always")`. Its
`ensures` still verify (a panic path returns no state to check), but the
nopanic claim fails on the panic itself, on an input inside the condition:

```
in Deposit: [0] Assert might fail. Assertion npc_entry ==> false might not hold.
  generated: assert (npc_entry) ==> false // nopanic: panic
  where: amount = 9223372036854772810, prev = 0, held = 2997
```

Before the nopanic line, this file verified and stood in "Not proved here" as
the reason the page claimed nothing about returning.

**`broken_double_release.gno`** — `Release` no longer marks the deposit closed
(the `deposits.Set(id, int64(0))` line is gone), so the same deposit can be
paid twice. The prover fails `Release` on the page's own claim:

```
in Release: [0] Postcondition of Release might not hold.
Assertion globals().glob_held == sum(globals().glob_deposits) might not hold.
  where: amount = 5282, result = 5282, held = 2437, old(held) = 7719
```

`vm/double_release/main.gno` runs the same bug on small numbers (deposits of
7719 and 1, then `Release("b")` twice):

```
good:  release1 1 release2 0 held 7719 open(b) 0
twin:  release1 1 release2 1 held 7718 open(b) 1
```

**`broken_refund_amount.gno`** — `Refund` pays the requested amount instead of
the deposited one and closes the deposit; a request larger than the deposit
over-pays. It compiles and runs under both `gno run` and `gno test`. The
prover fails `Refund`:

```
in Refund: [0] Postcondition of Refund might not hold.
Assertion globals().glob_held == sum(globals().glob_deposits) might not hold.
  where: requested = 1, amount = 1, result = 1, held = -1, old(held) = 0
```

`vm/refund_amount/main.gno` deposits 10 and asks for 25:

```
good:  refund 10 held 0 open(a) 0
twin:  refund 25 held -15 open(a) 0
```

**`broken_no_amount_check.gno`** — `Deposit` no longer checks that `amount` is
positive (the `if amount <= 0` panic is gone); the overflow check stays. The
prover fails `Deposit`, but on the ledger model's precondition on the value
being stored, one step before the invariant:

```
in Deposit: [0] The precondition of method avl_Tree_Set_g might not hold.
Assertion unboxInt(boxN_int64(wrapI64(prev + amount))) >= 0 might not hold.
  where: amount = -9223372036854774214, prev = 7629, held = 9957
```

This is the one twin whose reported assertion is not the invariant itself.
`Deposit(-5)` stores a negative value, and the shipped `avl/ledger` model
refuses that at `Set` (its precondition `value >= 0` on the value being stored)
before the method can return an invariant violation. The catch therefore comes
from a rule the model imposes on callers, not from the escrow invariant; on the
VM the negative value is stored and the books go negative. A negative amount
that keeps every balance non-negative also keeps `held == sum`, so no such
amount can break the invariant. The VM still shows the bug in the books, after
a release:

```
good:  panic running expression main(): deposit amount must be positive
twin:  after bad deposit: held 5 open(x) -5
       release 10 held -5
```

`vm/oracle/claims_test.gno` is the same claims as ordinary Gno tests (a test
is not the proof): it passes on the good copy and fails on the twins with
`TestReleaseClosesDeposit`, `TestRefundPaysAtMostDeposit` and
`TestDepositRejectsNegativeAmount`. It also checks the overflow check, which
all three twins keep.

## VM evidence for the nopanic conditions

Each program runs with `gno run vm/<dir>/main.gno caught.gno` from this
directory:

```
vm/deposit_inside:   returned: held 9223372036854775807
vm/deposit_outside:  Deposit 0 panics: deposit amount must be positive
                     Deposit 9223372036854775803 panics: deposit would overflow the escrow total
                     held 5
vm/refund_inside:    refund a 1 refund x 0 held 9
vm/refund_outside:   panic running expression main(): refund request must be positive
```

`deposit_inside` deposits 1 and then exactly `MaxInt64 - held`;
`deposit_outside` tries 0 and `MaxInt64 - held + 1` (after a deposit of 5),
recovering each panic to print it; `refund_inside` asks for 1 on an open and
an unknown id; `refund_outside` asks for 0.

## Reproduce

```sh
./gnoprove -verify -vacuity -z3 ~/.gnoprove/z3/bin docs/golden/caught/caught.gno
./gnoprove -verify -vacuity -counterexample -z3 ~/.gnoprove/z3/bin docs/golden/caught/broken_double_release.gno
./gnoprove -verify -vacuity -counterexample -z3 ~/.gnoprove/z3/bin docs/golden/caught/broken_refund_amount.gno
./gnoprove -verify -vacuity -counterexample -z3 ~/.gnoprove/z3/bin docs/golden/caught/broken_no_amount_check.gno
./gnoprove -verify -vacuity -counterexample -z3 ~/.gnoprove/z3/bin docs/golden/caught/broken_panic_deposit.gno
./gnoprove -cert docs/golden/caught/certificate.json \
    -pkgpath gno.land/r/gnoprove/golden/caught -excerpt \
    -z3 ~/.gnoprove/z3/bin docs/golden/caught/caught.gno
./gnoprove -recheck docs/golden/caught/certificate.json -pkgpath gno.land/r/gnoprove/golden/caught \
    -z3 ~/.gnoprove/z3/bin docs/golden/caught/caught.gno
cd docs/golden/caught/vm/oracle && GNOROOT=/path/to/gno /path/to/gno/bin/gno test .
cd docs/golden/caught && GNOROOT=/path/to/gno /path/to/gno/bin/gno run vm/double_release/main.gno caught.gno
cd docs/golden/caught && GNOROOT=/path/to/gno /path/to/gno/bin/gno run vm/deposit_inside/main.gno caught.gno
```

The hand-written `vm/oracle/claims_test.gno` ran with `gno test` as
`ok . 0.39s` on the good copy (its `caught.gno` is a copy of this page's).

`-oracle` at this commit restates only `Deposit`'s `held` clause and its
sample grid includes amount 0 and repeated `MaxInt64`, which the runtime
checks reject by panicking; the generated test therefore fails on the good
code (`panic: deposit amount must be positive`, then `FAIL`), so it is not
shipped. The hand-written test above is the VM evidence; it is a test, not the
proof.

The `prove` lines for the good file and the four twins, and the `-recheck`
line, are in `gate.frag`; the expected failing methods are in `want.frag`, the
failing Viper line each twin is pinned to in `gate.frag` (`provemsg`), and the
exact assertions in `expect.txt`.

## Tool

```
gnoprove 0.0.0-dev
image ghcr.io/viperproject/gobra@sha256:866c80ba6435841e106896f414a4a38cda71e4bb85de25e9bd00bc2d718843f4
carbon sha256:89ee98b4e6eec2038a11b79f623702288a57335dd3619b795242c8a4b24d87d3
z3 5.3.3
```
