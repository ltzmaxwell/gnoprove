# ownable, at gno.land/p/nt/ownable/v0

`ownable.gno` is an excerpt of the upstream package: the constructor and the
three read functions this page makes claims about. `TransferOwnership` and
`DropOwnership` are cut (see **Not proved here**). The certificate for it says
`4 of 4 functions proved`, `vacuity PASS/PASS`, lists the three functions
it proves return under `nopanic`, and `AssertOwnedBy` under `nopanic if`; its verdict is `PARTIAL` because it proves an
**excerpt**, not the deployed package.

## What is proved

- **`NewWithAddress` always returns, and when it does it stores the address it is given**: `// @ nopanic` `// @ ensures result != nil && owns(result.owner) && result.owner == addr`
- **`Owner` always returns, and when it does it reports the stored address, or the empty address on a nil receiver**: `// @ nopanic` `// @ requires o != nil ==> reads(o.owner)` `// @ ensures  o != nil ==> reads(o.owner) && result == o.owner` `// @ ensures  o == nil ==> result == ""`
- **`OwnedBy` always returns, and when it does it reports whether its argument is the stored owner, or false on a nil receiver, and leaves the stored owner unchanged**: `// @ nopanic` `// @ requires o != nil ==> reads(o.owner)` `// @ ensures  o != nil ==> reads(o.owner) && result == (addr == o.owner)` `// @ ensures  o != nil ==> o.owner == old(o.owner)` `// @ ensures  o == nil ==> result == false`
- **`AssertOwnedBy` returns whenever the receiver is non-nil and its argument is the owner, and if it returns, its argument is the owner**; on a nil receiver it panics and so never returns: `// @ nopanic if o != nil && addr == o.owner` `// @ requires o != nil ==> reads(o.owner)` `// @ ensures  o != nil ==> reads(o.owner) && addr == o.owner` `// @ ensures  o == nil ==> false`

The `// @ nopanic` lines are the half the page did not have before: the old
bullets said only what holds **if** the function returns. `NewWithAddress`,
`Owner` and `OwnedBy` now return whenever their `requires` hold (for `Owner`
and `OwnedBy` that is every receiver, nil included). `AssertOwnedBy` **panics
by design when `addr` is not the owner**, so its claim is `nopanic if o != nil
&& addr == o.owner`: the condition limits only the claim that it returns. It is
not a `requires`, so a caller outside it owes nothing and every `ensures` still
holds for every call. The proof needs `OwnedBy`'s
`ensures o != nil ==> o.owner == old(o.owner)`: `OwnedBy` takes all of the
caller's read share of `o.owner`, and without that line the caller loses the
owner's value across the call. That line is proved for `OwnedBy`, not assumed. The
clause covers termination too: none of these bodies has a loop or a recursive
call, so the tool accepts them without a `decreases` measure.

The nil case is **proved, not excluded** for `Owner` and `OwnedBy`: each
contract states what the function does on a nil receiver, `-vacuity` finds
every contract satisfiable, and the nopanic claim says those calls return.
`AssertOwnedBy` is the exception: its contract says `false` on a nil receiver,
so a nil call never returns normally, and the VM shows it panics. The nil
behaviours are exercised by `vm/ownable/claims_test.gno`, whose
`TestNilOwnableReportsNobody` and `TestAssertOwnedByBoundary` check all of them
with concrete values and pass on this file; the latter also calls
`AssertOwnedBy` for the owner (returns) and for a stranger (panics). The tool's
old line "all N bodies can be run to the end" is **not** used as evidence: the
nopanic report names the three functions it proved return, which the old line
could not distinguish.

**The contracts differ from the corpus copy.** The repo's
`corpus/gno.land/p/nt/ownable/v0/ownable.gno` states unconditional `requires`
lines for `OwnedBy` and `AssertOwnedBy`. What changed, described from the
corpus copy:

- `(*Ownable).OwnedBy`: the read permission and the result postcondition are now conditional on a non-nil receiver, and it gained `// @ ensures  o == nil ==> result == false`.
- `(*Ownable).AssertOwnedBy`: the read permission is now `// @ requires o != nil ==> reads(o.owner)`, the ownership postcondition is conditional on a non-nil receiver, and it gained `// @ ensures  o == nil ==> false` (a nil receiver never returns normally).
- `NewWithAddress`, `Owner` and `OwnedBy` gained `// @ nopanic`, which the corpus copy does not state; `AssertOwnedBy` gained `// @ nopanic if o != nil && addr == o.owner`, since it panics for a non-owner.
- `(*Ownable).OwnedBy` also gained `// @ ensures  o != nil ==> o.owner == old(o.owner)`, which `AssertOwnedBy`'s nopanic proof needs.

`NewWithAddress` and `Owner` already carry the rest of these exact lines in the
corpus copy.

`owns(f)` means permission to read and write field `f`; `reads(f)` means
permission to read it. Both name permissions in the prover's model, not Gno.

## What it rests on

The certificate's `premises` list, copied verbatim — these are **assumed:
nothing checks them**:

- `separation: o assumed disjoint from package state and from the other permissions of (*Ownable).AssertOwnedBy`
- `separation: o assumed disjoint from package state and from the other permissions of (*Ownable).OwnedBy`
- `separation: o assumed disjoint from package state and from the other permissions of (*Ownable).Owner`

It also lists `errors_New` under `premisesTested`: assumed, and tested on the VM
by `oracle/errors_new/errors_new_test.gno`.

Every `requires` in the file, and what a caller who ignores it gets:

- `NewWithAddress`: none.
- `(*Ownable).Owner` — `requires o != nil ==> reads(o.owner)`: on a non-nil
  receiver, a caller who ignores it holds no read share of `o.owner`, so the
  call is outside the proof (the prover reports insufficient permission, not a
  verified call); "the caller may read `o.owner`" is exactly the read share the
  certificate's separation premise assumes, and the proof does not cover
  another party changing `o.owner` meanwhile — realms and concurrency are not
  modelled, so nothing here says the owner stays the same across a call.
- `(*Ownable).OwnedBy` — the same clause, the same caller obligation, the same
  gap.
- `(*Ownable).AssertOwnedBy` — `requires o != nil ==> reads(o.owner)`: on a
  non-nil receiver, the same caller obligation and the same gap as `Owner` and
  `OwnedBy`; the body panics for a caller whose argument is not the owner.

The certificate lists the conditional read clause for `OwnedBy`, `Owner` and
`AssertOwnedBy`; its nopanic list records `(*Ownable).AssertOwnedBy if o != nil
&& addr == o.owner`.
`premisesTested` is `[]`, so no premise is tested by an oracle. The `-oracle` test
(`vm/ownable/ownable_oracle_test.gno`) still runs the one `errors.New` value
premise on the VM, plus the parts of `NewWithAddress`'s contract that are not
about permissions.

- The code is upstream's, unchanged except for the cut functions, the package-level error it no longer needs, and the contracts described above.
- The model's own words, from the certificate: "realms, gas and persistence are not modelled at all"; "the generated Viper is a model of Gno; if the model is wrong the prover proves the wrong thing".

## Not proved here

- **`AssertOwnedBy` outside its condition.** For a non-owner or a nil
  receiver nothing is claimed about returning; it **panics by design** there,
  and the VM tests `TestAStrangerIsStopped` and `TestNilIsStopped` show it.
- "Who the real caller is across realms" is not shown here: realms are not
  modelled, so neither is the identity of `rlm.Previous().Address()`.
- `TransferOwnership` and `DropOwnership` are not in the excerpt. Run
  `GNOPROVE_CACHE=off ./gnoprove -partial -verify -vacuity corpus/gno.land/p/nt/ownable/v0/ownable.gno`
  against that full corpus file, the prover fails both; first failing line for
  each (quoted from this run, exit 1):
  - `corpus/gno.land/p/nt/ownable/v0/ownable.gno: in Ownable_TransferOwnership: [0] Postcondition of Ownable_TransferOwnership might not hold. Assertion res0 == null ==> callerOf(rlm) == old(o.Ownable_owner) && (o.Ownable_owner == newOwner && gno0p9_address_IsValid(newOwner)) might not hold. (ownable.vpr@426.12--426.133)`
  - `corpus/gno.land/p/nt/ownable/v0/ownable.gno: in Ownable_DropOwnership: [1] Postcondition of Ownable_DropOwnership might not hold. Assertion res0 == null ==> callerOf(rlm) == old(o.Ownable_owner) && o.Ownable_owner == Seq[Int]() might not hold. (ownable.vpr@474.12--474.99)`
  The repo's stored certificate `testdata/certs/ownable-ownable.json` still says
  all six are proved ("6 of 6 functions proved"); it no longer rechecks and is
  not part of this page.
- Gas and the allocation limit are outside the nopanic claim: the claim is
  "returns whenever its `requires` hold -- or the transaction runs out of gas
  or allocation". The tool still prints `NO TERMINATION PROOF (no decreases
  clause; proved only if it returns)` for each function: that line is about a
  measure for a loop or recursion, and there is none here, so the clause's
  termination half rests on the bodies having no loop and no recursive call.
- The verdict is `PARTIAL` only because the source is an excerpt; the four functions in it are all proved.
- Vacuity fields, verbatim: `contracts: PASS`, `bodies: PASS`, `vacuous: []`, `unread: []`.

## The broken twins

Each is `ownable.gno` with a small change; contracts and comments are
otherwise identical, so a `diff` against `ownable.gno` is one hunk. Each fails
on the method and message in `expect.txt`, and the gate pins the failing Viper
line by the clause named here.

- **`broken_ownedby.gno`** — `return addr == o.owner` becomes `return addr == address("")`, so `OwnedBy` compares against the empty address instead of the stored owner. Prover (exit 1): `Postcondition of Ownable_OwnedBy might not hold. Assertion res0 == (addr == o.Ownable_owner) might not hold.` `-counterexample` adds: `where: result = false`. VM (`vm/ownedby`): passes on the good file; on the twin it fails with `OwnedBy(the stored owner) = false, want true`.
- **`broken_constructor.gno`** — `owner: addr` becomes `owner: address("")`: the constructor never stores its argument (the upstream constructor has no caller to store, so this is the zero-value form of the same forgotten wiring). Prover (exit 1): `Postcondition of NewWithAddress might not hold. Assertion res0.Ownable_owner == addr might not hold.` VM (`vm/constructor`): passes on the good file; on the twin it fails with `Owner() = "", want the constructor's argument "g1jg8mtutu9khhfwc4nxmuhcpftf0pajdhfvsqf5"`.
- **`broken_nil_owner.gno`** — in `OwnedBy`'s nil branch, `return false` becomes `return true`, so a nil `*Ownable` reports any stranger as its owner. Prover (exit 1): `Postcondition of Ownable_OwnedBy might not hold. Assertion o == null ==> res0 == false might not hold.` `-counterexample` adds: `where: result = true`. VM (`vm/nil_owner`): passes on the good file; on the twin it fails with `nil OwnedBy(a stranger) = true: a stranger is reported as owner of a nil Ownable`.
- **`broken_always_panics.gno`** — the old `notproved_always_panics.gno`, moved to a function that carries the new clause: `OwnedBy`'s body is one unconditional `panic(ErrUnauthorized)`. It fails the nopanic claim for `OwnedBy`: the tool generates `assert false // nopanic: panic` on that path, and the prover reports `Assert might fail. Assertion false might not hold.` (exit 1). This is the twin the old page could not have: before `// @ nopanic`, the tool accepted an always-panicking body; now it must fail. VM (`vm/always_panics`): the owner's own `AssertOwnedBy` call panics through `OwnedBy`, with `panic: ownable: caller is not owner`.
- **`broken_assert_panics.gno`** — `AssertOwnedBy` first panics with `ErrUnauthorized` when `addr` is the empty address, so the owner `address("")` is stopped although it is inside the condition. Prover (exit 1): `in Ownable_AssertOwnedBy: [0] Assert might fail. Assertion npc_entry ==> false might not hold.` on the `// nopanic: panic` line. VM (`vm/always_panics`): `TestTheEmptyOwnerIsLetThrough` passes on the good file; on the twin it fails with `panic: ownable: caller is not owner`.

## Reproduce

```sh
# front-end
go build -o gnoprove .

# prover (one backend run at a time)
./gnoprove -verify -vacuity docs/golden/ownable/ownable.gno
# the full corpus file: TransferOwnership and DropOwnership fail (see above)
GNOPROVE_CACHE=off ./gnoprove -partial -verify -vacuity corpus/gno.land/p/nt/ownable/v0/ownable.gno
./gnoprove -verify -vacuity -counterexample docs/golden/ownable/broken_ownedby.gno
./gnoprove -verify -vacuity -counterexample docs/golden/ownable/broken_constructor.gno
./gnoprove -verify -vacuity -counterexample docs/golden/ownable/broken_nil_owner.gno
./gnoprove -verify -vacuity docs/golden/ownable/broken_always_panics.gno
./gnoprove -verify -vacuity docs/golden/ownable/broken_assert_panics.gno
./gnoprove -cert docs/golden/ownable/certificate.json -pkgpath gno.land/p/nt/ownable/v0 -excerpt docs/golden/ownable/ownable.gno
./gnoprove -recheck docs/golden/ownable/certificate.json -pkgpath gno.land/p/nt/ownable/v0 docs/golden/ownable/ownable.gno

# VM: build the gno binary from the pinned checkout at ../gno (the same steps
# the repository's premise script uses), then run each directory's test with
# GNOROOT pointing at that checkout.
go build -C ../gno -o "$PWD/gno-bin" ./gnovm/cmd/gno
export GNOROOT="$PWD/../gno"
GNOBIN="$PWD/gno-bin"
(cd docs/golden/ownable/vm/ownable && "$GNOBIN" test .)        # ok
(cd docs/golden/ownable/vm/ownedby && "$GNOBIN" test .)       # ok on good code
(cd docs/golden/ownable/vm/constructor && "$GNOBIN" test .)   # ok on good code
(cd docs/golden/ownable/vm/nil_owner && "$GNOBIN" test .)     # ok on good code
(cd docs/golden/ownable/vm/always_panics && "$GNOBIN" test .) # ok on good code
# twin runs: copy a vm/<what> directory to a scratch directory, replace its
# ownable.gno with the twin, and run "$GNOBIN" test . there; each twin fails.
```

The good-file VM run is `ok`; `-oracle` said `expressed 1 contracts,
skipped 3` because three contracts name `reads`, a permission, which a Gno test
cannot observe. The hand-written `vm/ownable/claims_test.gno` states one test
per claim above, including the nil cases and each nopanic claim (the three
functions return on the VM; `AssertOwnedBy` returns for the owner and panics
for a stranger; `vm/always_panics` adds the empty-address owner just inside the
condition and a stranger and a nil receiver just outside); it is a test on the VM, not the proof.

## Tool

```
$ ./gnoprove -version
gnoprove 0.0.0-dev
image ghcr.io/viperproject/gobra@sha256:866c80ba6435841e106896f414a4a38cda71e4bb85de25e9bd00bc2d718843f4
carbon sha256:89ee98b4e6eec2038a11b79f623702288a57335dd3619b795242c8a4b24d87d3
z3 5.3.3
```
