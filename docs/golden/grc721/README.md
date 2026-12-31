# grc721: the read side (OwnerOf, GetApproved, IsApprovedForAll)

Source: `corpus/gno.land/p/nt/grc721/v0/token.gno` (the read side, lines
133-161 in the pinned tree). `grc721.gno` is an excerpt: it keeps the three
getters and the ledger reads they call. The contracts are the corpus's,
strengthened so they also say when a call succeeds and what it returns on
failure: `OwnerOf` and `GetApproved` now fix the zero address and the error
value on failure, and `GetApproved` now says a live token with a stored
approval returns that approval with no error. The code is unchanged; the
functions the claims do not need were cut. Every function carries
`// @ nopanic` (eight lines, no condition). The VM tests and the four twins
are new.

## What is proved

- Every function of the excerpt returns whenever its `requires` hold: no
  reachable panic, and it terminates (gas and the allocation limit excluded,
  as for every nopanic claim). Each carries a bare `// @ nopanic`, no
  condition, and the certificate lists all eight under `nopanic`:
  `(*PrivateLedger).exists`, `(*PrivateLedger).isApprovedForAll`,
  `(*PrivateLedger).ownerOf`, `(*Token).GetApproved`,
  `(*Token).IsApprovedForAll`, `(*Token).OwnerOf`, `(TokenID).String`,
  `operatorKey`. The only panic sources in the bodies are the type assertions
  `owner.(address)`, `addr.(address)` and `approved.(bool)`; the existing
  `// @ requires for each ...` lines rule them out, and no `requires` was added.
  The ledger's trees are value fields (`owners            avl.Tree // TokenID -> owner address`),
  so the avl stub's `t != nil` holds at each call. So the claims below are no
  longer only "if it returns": `OwnerOf`, `GetApproved` and `IsApprovedForAll`
  return, with the values below.
- When its `requires` hold, `OwnerOf` returns, and it returns the owner the ledger stores for an
  existing token, and the zero address with `ErrInvalidTokenId` when no owner
  is stored. And when it returns with a stored owner, the error is nil.
  `// @ ensures  stored(tok.ledger.owners, string(tid)) == nil ==> result == zeroAddress && result2 == ErrInvalidTokenId`
  `// @ ensures  stored(tok.ledger.owners, string(tid)) != nil ==> result2 == nil && stored(tok.ledger.owners, string(tid)) == any(result)`
- When its `requires` hold, `GetApproved` returns, and it returns the approval the ledger stores for
  a live, approved token; the zero address with `ErrInvalidTokenId` when the
  token does not exist; and the zero address with `ErrTokenIdNotApproved` when
  a live token has no approval (it never invents one). And when it returns with
  a stored approval, the error is nil.
  `// @ ensures  result2 == nil ==> stored(tok.ledger.owners, string(tid)) != nil && stored(tok.ledger.tokenApprovals, string(tid)) == any(result)`
  `// @ ensures  stored(tok.ledger.owners, string(tid)) != nil && stored(tok.ledger.tokenApprovals, string(tid)) != nil ==> result2 == nil && stored(tok.ledger.tokenApprovals, string(tid)) == any(result)`
  `// @ ensures  stored(tok.ledger.owners, string(tid)) == nil ==> result == zeroAddress && result2 == ErrInvalidTokenId`
  `// @ ensures  stored(tok.ledger.owners, string(tid)) != nil && stored(tok.ledger.tokenApprovals, string(tid)) == nil ==> result == zeroAddress && result2 == ErrTokenIdNotApproved`
- When its `requires` hold, `IsApprovedForAll(owner, operator)` returns, and it returns true exactly
  when the ledger stores true under the key `owner:operator`, and false when
  nothing is stored; the two arguments are not interchangeable, because
  `operatorKey` builds the key as `owner.String() + ":" + operator.String()`
  (`grc721.gno:120-121`), so swapping them asks a different question; the VM
  test `vm/claims_test.gno` `TestSwappedOperatorsDiffer` checks that the two
  directions differ. No contract clause says this.
  `// @ ensures  result == (stored(tok.ledger.operatorApprovals, operatorKey(owner, operator)) == any(true))`
- When its `requires` hold, each getter returns, and reading changes nothing: it returns every read
  permission it was given and writes no state. `// @ ensures  reads(tok.ledger) && reads(tok.ledger.owners) && reads(MapTree(tok.ledger.owners))`
  `// @ ensures  reads(tok.ledger) && reads(tok.ledger.owners) && reads(MapTree(tok.ledger.owners)) && reads(tok.ledger.tokenApprovals) && reads(MapTree(tok.ledger.tokenApprovals))`
  `// @ ensures  reads(tok.ledger) && reads(tok.ledger.operatorApprovals) && reads(MapTree(tok.ledger.operatorApprovals))`

The certificate `result.verdict` is `PARTIAL` and `result.summary` is:

> 8 of 8 functions proved on 6 premises assumed that nothing checks, 20 premises assumed and tested on the VM by an oracle (check-premises.sh), 12 nopanic stub premises, 1 read assumed to be a function, 4 callback contracts bound; vacuity PASS/PASS; an excerpt of gno.land/p/nt/grc721/v0, not the package

The `result.vacuity` field, verbatim:

```json
{
  "contracts": "PASS",
  "bodies": "PASS",
  "vacuous": [],
  "unread": []
}
```

`PARTIAL` is the tool word for "an excerpt whose every function is proved", not a refusal: 8 of 8 functions prove and both vacuity probes pass. The prover also printed `verified 8 functions` and `no vacuity: all 29 contracts are satisfiable`, `no vacuity: all 9 bodies can be run to the end`.

The `-recheck` run printed:

```
reproduced: PARTIAL
  8 of 8 functions proved on 6 premises assumed that nothing checks, 20 premises assumed and tested on the VM by an oracle (check-premises.sh), 12 nopanic stub premises, 1 read assumed to be a function, 4 callback contracts bound; vacuity PASS/PASS; an excerpt of gno.land/p/nt/grc721/v0, not the package
cache: 0 hits, 4 runs
```

`0 hits, 4 runs` means this was a fresh proof. A second run on the unchanged
file replays the stored verdict and says so (`cache: verdict replayed`).
`./gnoprove -no-cache -recheck docs/golden/grc721/certificate.json -pkgpath gno.land/p/nt/grc721/v0
docs/golden/grc721/grc721.gno` forces the backend to run again (the run is
still stored); `GNOPROVE_CACHE=off` disables the cache for every command.

## What it rests on

The certificate lists these under `premisesTested` (the tool names an oracle that `check-premises.sh` runs on the VM):

- `ErrInvalidTokenId is not nil (errors.New never returns it)`
- `ErrTokenIdNotApproved is not nil (errors.New never returns it)`
- `avl_NewTree`
- `avl_Tree_Get`
- `avl_Tree_GetByIndex`
- `avl_Tree_Get_PrivateLedger`
- `avl_Tree_Has`
- `avl_Tree_Has_PrivateLedger`
- `avl_Tree_Iterate`
- `avl_Tree_IterateByOffset`
- `avl_Tree_Remove`
- `avl_Tree_Remove_PrivateLedger`
- `avl_Tree_ReverseIterate`
- `avl_Tree_ReverseIterateByOffset`
- `avl_Tree_Set_PrivateLedger`
- `avl_Tree_Set_g`
- `avl_Tree_Size`
- `avl_Tree_Size_PrivateLedger`
- `errors_New`
- `gno0p9_address_String`

It lists these under `premises`, and nothing checks them (the proof reaches no
`avl/ledger` function here, so `bal`, `sum`, `countOf`, `keyCount` and `keyRank`
are listed nowhere: a pure function is a premise only when a proof reaches it):

- ErrInvalidTokenId holds a pointer (errors.New returns *errorString)
- ErrTokenIdNotApproved holds a pointer (errors.New returns *errorString)
- separation: tok assumed disjoint from package state and from the other permissions of (*Token).GetApproved
- separation: tok assumed disjoint from package state and from the other permissions of (*Token).IsApprovedForAll
- separation: tok assumed disjoint from package state and from the other permissions of (*Token).OwnerOf
- separation: tok.ledger.owners != tok.ledger.tokenApprovals assumed by (*Token).GetApproved (grants on MapTree() sum above whole): the caller
  owes it, and no caller here is checked

Its `nopanicPremises` list has 12 entries: the library flags `(*avl.Tree).Get`
and `Has` (`if t != nil`), `(address).IsValid` and `(address).String`, per
function that relies on them, each tested on the VM by an oracle.

The certificate lists these under `reads` (a read assumed to be a function of
its argument and nothing more; `check-premises.sh` has an oracle for it):

- `gno0p9_address_IsValid`

It lists these under `callbacks` (a callback contract bound for a callback the
excerpt does not define; an external callback is only assumed to meet it):

- `cb is LedgerIterCb(t, start, end)`
- `cb is LedgerIterCbOffset(t, offset, count)`
- `cb is LedgerReverseIterCb(t, start, end)`
- `cb is LedgerReverseIterCbOffset(t, offset, count)`


The `// @ requires for each ...` lines in `grc721.gno` are the source's own
invariants restated as caller obligations. This excerpt did not add them, but
the caller must ensure them on entry:

- `OwnerOf`: `// @ requires for each k, o in tok.ledger.owners: o == nil || (o == any(o.(address)) && o.(address).IsValid())`
  Ignoring it: if the `owners` tree holds a value that is not an address,
  `owner.(address)` panics on the VM with an interface-conversion panic. If it
  holds an address that fails `IsValid`, `OwnerOf` does not panic: it returns
  that address, because the lookup does no validity check (`grc721.gno:96` is
  `return owner.(address), nil`; `vm/claims_test.gno`
  `TestOwnerOfInvalidAddressIsReturned` stores an invalid address and gets it
  back). The proof says nothing about a call made in either state.
- `GetApproved`: `// @ requires for each k, a in tok.ledger.tokenApprovals: a == nil || (a == any(a.(address)) && stored(tok.ledger.owners, k) != nil)`
  Ignoring it: a stored value that is not an address makes `addr.(address)`
  panic the same way on the VM.
- `IsApprovedForAll`: `// @ requires for each k, b in tok.ledger.operatorApprovals: b == nil || b == any(true)`
  Ignoring it: a stored value that is not a bool makes `approved.(bool)` panic
  on the VM.

The `reads(...)` lines in `grc721.gno` are the share of the ledger the prover
needs to hand the getter its view. A caller who ignores one gets a call that is
not proved, not a runtime failure, because the VM models no permissions at all.

## Not proved here

- That a call returns when a `requires` is broken: the nopanic claims hold
  only on entries that meet them (see "What it rests on" for what each broken
  `for each` does on the VM). The nopanic claims also rest on the stub flags
  the prover prints, each tested on the VM by an oracle, not proved:
  `(*avl.Tree).Get if t != nil`, `(*avl.Tree).Has if t != nil`,
  `(address).IsValid`, `(address).String`.
- The ledger side (`TransferFrom`, `Approve`, `SetApprovalForAll`, `Mint`, `Burn`) is not in this excerpt and does not verify at this commit. `run.want` records the failing methods:

  `corpus/gno.land/p/nt/grc721/v0/ledger.gno PrivateLedger_Approve PrivateLedger_Burn PrivateLedger_Mint PrivateLedger_SetApprovalForAll PrivateLedger_TransferFrom PrivateLedger_transfer`

  One run of `./gnoprove -partial -verify -vacuity corpus/gno.land/p/nt/grc721/v0/ledger.gno` at this commit prints, first failing line per method:

```
corpus/gno.land/p/nt/grc721/v0/ledger.gno: in PrivateLedger_Mint: [0] Precondition of function stored might not hold. There might be insufficient permission to access MapTree(led.PrivateLedger_owners) (ledger.vpr@1156.77--1156.112)
corpus/gno.land/p/nt/grc721/v0/ledger.gno: in PrivateLedger_Approve: [1] Precondition of function stored might not hold. There might be insufficient permission to access MapTree(led.PrivateLedger_owners) (ledger.vpr@1610.75--1610.110)
corpus/gno.land/p/nt/grc721/v0/ledger.gno: in PrivateLedger_SetApprovalForAll: [2] Precondition of function stored might not hold. There might be insufficient permission to access MapTree(led.PrivateLedger_owners) (ledger.vpr@1825.75--1825.110)
corpus/gno.land/p/nt/grc721/v0/ledger.gno: in PrivateLedger_TransferFrom: [3] Precondition of function stored might not hold. There might be insufficient permission to access MapTree(led.PrivateLedger_owners) (ledger.vpr@2150.75--2150.110)
corpus/gno.land/p/nt/grc721/v0/ledger.gno: in PrivateLedger_Burn: [4] Contract might not be well-formed. There might be insufficient permission to access led.PrivateLedger_owners (ledger.vpr@2329.12--2329.79)
```

  These are the ledger's invariant obligations, not its postconditions. In the same run `PrivateLedger_transfer` is listed as `ASSUMED (body not translated, contract taken on trust)`, so this run does not fail it. That is the honest limit of this page: the read side is proved, the write side is not.

- The certificate verdict is `PARTIAL`, not `PROVED`, because the source is an excerpt (`-excerpt`): all 8 functions it declares are proved, but it is not the whole package `gno.land/p/nt/grc721/v0`. The write side above is the rest.
- `-oracle` expressed 0 contracts: it skips contracts that name `reads` (heap permissions), so the getters are not restated as a Gno test. It restated 2 premises only. The VM evidence is the hand-written `vm/claims_test.gno`; that is a test with concrete values, not the proof.
- No function of this excerpt is refused (nopanic included), and no vacuity probe is INCONCLUSIVE.


## The broken twins

`broken_getapproved_returns_zero.gno` changes one line of `GetApproved`: instead of returning the stored approval (`return addr.(address), nil`) it returns the zero address with a nil error (`return zeroAddress, nil`); the contracts are unchanged. On the VM the good file prints `owner: g1owner stored approval: g1approved GetApproved: g1approved is zero: false`; the twin prints `owner: g1owner stored approval: g1approved GetApproved:  is zero: true`. The prover refuses it in `Token_GetApproved` on that function's own `ensures` clause, the page's success claim, not a helper's:

```
docs/golden/grc721/broken_getapproved_returns_zero.gno: in Token_GetApproved: [0] Postcondition of Token_GetApproved might not hold. Assertion res1 == null ==> stored(tok.Token_ledger.PrivateLedger_owners, tid) != null && stored(tok.Token_ledger.PrivateLedger_tokenApprovals, tid) == boxN_address(res0) might not hold. (broken_getapproved_returns_zero.vpr@544.12--544.171)
```

The rejected first attempt at this twin had `GetApproved` call `ownerOf` and return the owner; it failed on the helper's precondition, which the rule for twins on these pages forbids (a twin must fail on a claim of the page, not on a side condition). The direct owners-tree lookup is also refused by the tool (a translation error, `avl_Tree_v` where `Ref` is expected), so the zero-address twin states the value claim instead.

`broken_isapproved_swapped.gno` swaps the two arguments of `isApprovedForAll`; the contracts are unchanged. The prover refuses it in `Token_IsApprovedForAll` on the pages own postcondition:

```
docs/golden/grc721/broken_isapproved_swapped.gno: in Token_IsApprovedForAll: [0] Postcondition of Token_IsApprovedForAll might not hold. Assertion res0 == (stored(tok.Token_ledger.PrivateLedger_operatorApprovals, operatorKey(owner, operator)) == boxBool(true)) might not hold. (broken_isapproved_swapped.vpr@579.11--579.124)
```

The shared VM program prints `IsApprovedForAll(owner, operator): true` against the good file and `...: false` against the twin. No `-counterexample` transcript was captured: the counterexample run did not get the shared prover lock in time.

`broken_getapproved_always_error.gno` is a further variant: after the two checks, `GetApproved` returns the zero address with `ErrTokenIdNotApproved` instead of the stored approval. With the old contract it verified, because that contract only spoke about the no-error case; with the strengthened success clause it fails on the page's claim:

```
docs/golden/grc721/broken_getapproved_always_error.gno: in Token_GetApproved: [0] Postcondition of Token_GetApproved might not hold. Assertion stored(tok.Token_ledger.PrivateLedger_owners, tid) != null && stored(tok.Token_ledger.PrivateLedger_tokenApprovals, tid) != null ==> res1 == null && stored(tok.Token_ledger.PrivateLedger_tokenApprovals, tid) == boxN_address(res0) might not hold. (broken_getapproved_always_error.vpr@545.12--545.241)
```

On the VM, the good file prints `owner: g1owner stored approval: g1approved GetApproved: g1approved`; the twin prints `GetApproved error: token id not approved for anyone`.


`broken_ownerof_panics.gno` is the old `notproved_ownerpanic.gno` (an
`OwnerOf` body that is only `panic("unreachable")`, which the page used to
accept), now with the page's `// @ nopanic` lines. It fails the nopanic claim
of `OwnerOf`: the tool generates `assert false // nopanic: panic` on that
path, and the prover reports

```
docs/golden/grc721/broken_ownerof_panics.gno: in Token_OwnerOf: [0] Assert might fail. Assertion false might not hold. (broken_ownerof_panics.vpr@611.10--611.15)
```

On the VM, `vm/broken_ownerof_panics/main.gno` prints `OwnerOf returned: g1owner error is nil: true` against the good file; against the twin it stops with `panic running expression main(): unreachable`.

The three older twins carry no `nopanic` line and fail on the same method and
assertion as before; `run.sh` pins each by the failing `.vpr` line's text.

## Reproduce

```sh
# From the repository root as checked out. GNO is the pinned gno checkout;
# check-premises.sh resolves it the same way (default ../gno, made absolute).
GNO=$(cd "${GNO:-../gno}" && pwd)
GNOBIN=${GNOBIN:-$PWD/gnoprove-gno}
test -x "$GNOBIN" || go build -C "$GNO" -o "$GNOBIN" ./gnovm/cmd/gno
go build -o gnoprove .
./gnoprove -verify -vacuity docs/golden/grc721/grc721.gno
./gnoprove -verify -vacuity docs/golden/grc721/broken_getapproved_returns_zero.gno
./gnoprove -verify -vacuity docs/golden/grc721/broken_isapproved_swapped.gno
./gnoprove -verify -vacuity docs/golden/grc721/broken_getapproved_always_error.gno
./gnoprove -verify -vacuity docs/golden/grc721/broken_ownerof_panics.gno
./gnoprove -partial -verify -vacuity corpus/gno.land/p/nt/grc721/v0/ledger.gno
./gnoprove -cert docs/golden/grc721/certificate.json -pkgpath gno.land/p/nt/grc721/v0 -excerpt docs/golden/grc721/grc721.gno
./gnoprove -recheck docs/golden/grc721/certificate.json -pkgpath gno.land/p/nt/grc721/v0 docs/golden/grc721/grc721.gno
./gnoprove -no-cache -recheck docs/golden/grc721/certificate.json -pkgpath gno.land/p/nt/grc721/v0 docs/golden/grc721/grc721.gno
./gnoprove -oracle -o docs/golden/grc721/vm/oracle_test.gno docs/golden/grc721/grc721.gno
(cd docs/golden/grc721/vm && GNOROOT="$GNO" "$GNOBIN" test .)
```

The twin drivers are the same `main.gno` run against the good file and against
the twin: strip the `package` line from the driver and give the code file the
name `package main`.

## Tool

```
gnoprove 0.0.0-dev
image ghcr.io/viperproject/gobra@sha256:866c80ba6435841e106896f414a4a38cda71e4bb85de25e9bd00bc2d718843f4
carbon sha256:89ee98b4e6eec2038a11b79f623702288a57335dd3619b795242c8a4b24d87d3
z3 5.3.3
```
