# Core package inventory (T273)

At commit `615aa8c7` (branch pe/T273), on the five core /p packages and the
coins/banker interface. Every status below comes from a run at this commit;
the raw outputs are `.pe-inv-*.out`, `.pe-recheck-*.out` and
`.pe-nopartial-*.out`. `core-inventory.sh` regenerates the function tables and
the summary table from a fresh run (`REUSE=1 sh core-inventory.sh` reuses the
saved outputs).

How the statuses were taken. The command the brief names,
`./gnoprove -partial -verify <dir>`, was run for every corpus directory. Every
directory that holds more than one `.gno` excerpt fails it with
`gnoprove: the generated file failed its own structural check`: the excerpts
redeclare the same type, helpers and fields (`INTERNAL: ... declared N times`),
so a corpus directory is not a compilable package. Only addrset (one file) is
a whole-package run. The per-function statuses therefore come from the
per-file runs `./gnoprove -partial -verify <file>` -- exactly the runs `run.sh`
gates on lines 329-341. Where two excerpts define the same function, the table
shows the strongest defect (FAILS > ASSUMED > REFUSED > VERIFIED) and the
"Gaps" list names the excerpt each verdict came from.

Prover output vocabulary used below: **VERIFIED** (`verified N functions` and
no failure naming it), **FAILS** (first line of the Silicon failure),
**REFUSED** (`not translated` / no-partial run's reason), **ASSUMED**
(`ASSUMED (body not translated, contract taken on trust)`), **NO CONTRACT**
(no `// @` contract, or not present in any excerpt).

## grc20 — gno.land/p/nt/grc20/v0

### Files

| file | kind | what it covers | gate |
|---|---|---|---|
| `ledger.gno` | excerpt (annotated copy of upstream `token.gno` + `types.gno`) | certificate says 6 of 26 exported functions | `run.sh` line 337 |
| `token.gno` | excerpt (annotated copy of upstream `token.gno` + `types.gno`) | 9 of 26 exported functions | `run.sh` line 338 |

The directory run fails structurally: `PrivateLedger_allowance`,
`PrivateLedger_balanceOf`, `PrivateLedger_hasAddr`, `allowanceKey` and the
`PrivateLedger` heap fields are declared twice. No whole-package proof exists.

### Functions

| function | // @ contract | status | run.sh |
|---|---|---|---|
| `(*PrivateLedger).CallerTeller` | no | NO CONTRACT — not in any excerpt | — |
| `(*Token).ReadonlyTeller` | no | NO CONTRACT — not in any excerpt | — |
| `(*Token).RealmTeller` | no | NO CONTRACT — not in any excerpt | — |
| `(*Token).RealmSubTeller` | no | NO CONTRACT — not in any excerpt | — |
| `(*PrivateLedger).ImpersonateTeller` | no | NO CONTRACT — not in any excerpt | — |
| `(*fnTeller).Transfer` | no | NO CONTRACT — not in any excerpt | — |
| `(*fnTeller).Approve` | no | NO CONTRACT — not in any excerpt | — |
| `(*fnTeller).TransferFrom` | no | NO CONTRACT — not in any excerpt | — |
| `NewToken` | no | NO CONTRACT — not in any excerpt | — |
| `(Token).GetName` | yes | VERIFIED | line 338 |
| `(Token).GetSymbol` | yes | VERIFIED | line 338 |
| `(Token).GetDecimals` | yes | VERIFIED | line 338 |
| `(Token).TotalSupply` | yes | VERIFIED | line 338 |
| `(Token).KnownAccounts` | yes | VERIFIED | line 338 |
| `(*Token).ID` | yes | VERIFIED | line 338 |
| `(Token).HasAddr` | yes | VERIFIED | line 338 |
| `(Token).BalanceOf` | yes | VERIFIED | line 338 |
| `(Token).Allowance` | yes | VERIFIED | line 338 |
| `(Token).RenderHome` | no | NO CONTRACT — not in any excerpt | — |
| `(*PrivateLedger).SpendAllowance` | yes | VERIFIED | line 337 |
| `(*PrivateLedger).Transfer` | yes | VERIFIED | line 337 |
| `(*PrivateLedger).TransferFrom` | yes | VERIFIED | line 337 |
| `(*PrivateLedger).Approve` | yes | VERIFIED | line 337 |
| `(*PrivateLedger).Mint` | yes | VERIFIED | line 337 |
| `(*PrivateLedger).Burn` | yes | VERIFIED | line 337 |
| `IsCanonicalTeller` | no | NO CONTRACT — not in any excerpt | — |

### Premises

| excerpt | tested on the VM | nothing checks |
|---|---|---|
| `ledger.gno` | 20 | 6 |
| `token.gno` | 14 | 2 |
| stored certificates | 20 + 14 | 6 + 2 |

The "nothing checks" premises are six `separation: led assumed disjoint from
package state and from the other permissions of (*PrivateLedger).<method>`
(Transfer, Mint, Burn, SpendAllowance, TransferFrom, Approve) and, on
`token.gno`, `inferred ownership: acc(tok.id, 1/2) for (*Token).ID` plus
`separation: tok assumed disjoint ... (*Token).ID`. The "tested on the VM"
side is the avl module, `gno0p9_address_String`, `overflow_Add64p/Sub64p`,
six `Err... is not nil` facts and `gno0p9_address_IsValid` under READS.

### Certificates

| certificate | args | stored verdict | recheck now |
|---|---|---|---|
| `grc20-ledger.json` | `-excerpt=true -z3=...` over `ledger.gno` | PARTIAL, 10/10 proved, 6 unchecked premises | SAME (`reproduced: PARTIAL`) |
| `grc20-token.json` | `-excerpt=true -z3=...` over `token.gno` | PARTIAL, 16/16 proved, 2 unchecked premises | SAME (`reproduced: PARTIAL`) |

### Gaps to done

1. `NewToken`, `RenderHome` are exported but not present in any excerpt: no
   contract, no run.
2. The tellers are exported but not present in any excerpt: `CallerTeller`,
   `ReadonlyTeller`, `RealmTeller`, `RealmSubTeller`, `ImpersonateTeller`,
   `IsCanonicalTeller`, `fnTeller.Transfer`, `fnTeller.Approve`,
   `fnTeller.TransferFrom` (9 functions).
3. The covered 15 functions are split over two excerpts, neither the package:
   there is no certificate over the whole package, and the directory run does
   not compile as one package.
4. Eight premises are left unchecked with no stated reason: the six
   `separation: led ...` premises and the two `(*Token).ID` premises above.
5. `ledger.gno` and `token.gno` each prove a subset; the invariants are
   covered only "over the covered entries" (the run prints coverage 6 of 26
   and 9 of 26).

## grc721 — gno.land/p/nt/grc721/v0

### Files

| file | kind | what it covers | gate |
|---|---|---|---|
| `ledger.gno` | excerpt (upstream `token.gno` + `types.gno`) | 7 of 28 exported functions | `run.sh` line 339 |
| `token.gno` | excerpt (upstream `token.gno` + `types.gno`) | 10 of 28 | `run.sh` line 340 |
| `tellers.gno` | excerpt (upstream `tellers.gno`, `types.gno`, `token.gno`) | 21 of 28 | `run.sh` line 341 |

The directory run fails structurally: 34 names declared 2 or 3 times
(`PrivateLedger_owners`, `Token_id`, `operatorKey`, ...). No whole-package
proof exists.

### Functions

| function | // @ contract | status | run.sh |
|---|---|---|---|
| `(*PrivateLedger).CallerTeller` | yes | VERIFIED | line 341 |
| `(*Token).ReadonlyTeller` | no | NO CONTRACT — no // @ contract | line 341 |
| `(*Token).RealmTeller` | no | REFUSED — an opaque call may write through res0: 507: an opaque call may write through its Token argument, a self-referring type, whose reach the model cannot bound (no // @ contract) | line 341 |
| `(*Token).RealmSubTeller` | no | REFUSED — an opaque call may write through res0: 527: an opaque call may write through its Token argument, a self-referring type, whose reach the model cannot bound (no // @ contract) | line 341 |
| `(*PrivateLedger).ImpersonateTeller` | yes | VERIFIED | line 341 |
| `(*fnTeller).Approve` | yes | ASSUMED — body not translated, contract trusted | line 341 |
| `(*fnTeller).SetApprovalForAll` | yes | ASSUMED — body not translated, contract trusted | line 341 |
| `(*fnTeller).TransferFrom` | yes | ASSUMED — body not translated, contract trusted | line 341 |
| `NewToken` | no | NO CONTRACT — not in any excerpt | — |
| `(*Token).GetName` | yes | VERIFIED | line 341 |
| `(*Token).GetSymbol` | yes | VERIFIED | line 341 |
| `(*Token).ID` | yes | VERIFIED | line 341 |
| `(*Token).TotalSupply` | yes | VERIFIED | line 341 |
| `(*Token).KnownAccounts` | yes | VERIFIED | line 340 |
| `(*Token).BalanceOf` | yes | VERIFIED | line 341 |
| `(*Token).OwnerOf` | yes | VERIFIED | line 341 |
| `(*Token).GetApproved` | yes | VERIFIED | line 341 |
| `(*Token).IsApprovedForAll` | yes | VERIFIED | line 341 |
| `(*Token).RenderHome` | no | NO CONTRACT — not in any excerpt | — |
| `(*PrivateLedger).RegisterExtension` | no | NO CONTRACT — not in any excerpt | — |
| `(*PrivateLedger).ReadToken` | yes | VERIFIED | line 339 |
| `(*PrivateLedger).Mint` | yes | FAILS — [0] Precondition of function stored might not hold. There might be insufficient permission to access MapTree(led.PrivateLedger_owners) (ledger.vpr@1156.77--1156 | line 339 |
| `(*PrivateLedger).Burn` | yes | FAILS — [4] Contract might not be well-formed. There might be insufficient permission to access led.PrivateLedger_owners (ledger.vpr@2329.12--2329.79) | line 339 |
| `(*PrivateLedger).TransferFrom` | yes | FAILS — [3] Precondition of function stored might not hold. There might be insufficient permission to access MapTree(led.PrivateLedger_owners) (ledger.vpr@2150.75--2150 | line 339 |
| `(*PrivateLedger).Approve` | yes | FAILS — [1] Precondition of function stored might not hold. There might be insufficient permission to access MapTree(led.PrivateLedger_owners) (ledger.vpr@1610.75--1610 | line 339 |
| `(*PrivateLedger).SetApprovalForAll` | yes | FAILS — [2] Precondition of function stored might not hold. There might be insufficient permission to access MapTree(led.PrivateLedger_owners) (ledger.vpr@1825.75--1825 | line 339 |
| `(TokenID).String` | yes | VERIFIED | line 339 |
| `IsCanonicalTeller` | no | NO CONTRACT — no // @ contract | line 341 |

### Premises

| excerpt | tested on the VM | nothing checks |
|---|---|---|
| `ledger.gno` | 29 | 6 |
| `token.gno` | 25 | 9 |
| `tellers.gno` | 32 | 16 |
| stored certificates | 29 + 25 + 32 | 6 + 9 + 16 |

The unchecked side is 20 distinct `separation:` premises (the receiver `led`,
`tok`, `ft` assumed disjoint from package state and from the other methods'
permissions); the tested side is the avl/strconv module premises,
`gno0p9_address_String`/`IsValid`, `overflow_*` and the `Err... is not nil`
facts. `tellers.gno` also refuses 10 functions (`25 of 35 functions (10 not
translated)`), because an opaque call may write through its `PrivateLedger` or
`Token` argument, "a self-referring type, whose reach the model cannot bound".

### Certificates

| certificate | args | stored verdict | recheck now |
|---|---|---|---|
| `grc721-ledger.json` | `-excerpt=true` over `ledger.gno` | PARTIAL, 7/28 | DIFFERS: `TRANSLATION FAILED: 171 ... 334: an opaque call may write through its slice or map elements` |
| `grc721-token.json` | `-excerpt=true` over `token.gno` | PARTIAL, 10/28 | SAME (`reproduced: PARTIAL`, 18/18) |
| `grc721-tellers.json` | `-excerpt=true` over `tellers.gno` | PARTIAL, 21/28 | DIFFERS: `TRANSLATION FAILED` (the refusals above) |

### Gaps to done

1. `(*PrivateLedger).Mint`, `.Burn`, `.Approve`, `.SetApprovalForAll`,
   `.TransferFrom` FAIL in `ledger.gno` ("insufficient permission to access
   MapTree(led.PrivateLedger_owners)" / "Contract might not be well-formed").
2. `(*fnTeller).Approve`, `.SetApprovalForAll`, `.TransferFrom` are ASSUMED in
   `tellers.gno` (body not translated, contract trusted); the same exported
   methods are also refused there for the self-referring-type reach.
3. `(*Token).RealmTeller` and `(*Token).RealmSubTeller` are REFUSED for the
   same reason and have no contract.
4. `NewToken`, `RenderHome`, `RegisterExtension`,
   `(*Token).ReadonlyTeller`, `IsCanonicalTeller` carry no contract.
5. 20 separation premises are unchecked; the ledger excerpt's certificate no
   longer translates at all, and the tellers excerpt's certificate no longer
   reproduces (both recheck `TRANSLATION FAILED`).
6. The 28 exported functions are split over three excerpts; no certificate
   covers the package, and the directory run does not compile as one package.

## ownable — gno.land/p/nt/ownable/v0

### Files

| file | kind | what it covers | gate |
|---|---|---|---|
| `ownable.gno` | annotated copy of upstream `ownable.gno` + `errors.gno`; covers all 6 exported functions | 6 of 6 | not run by `run.sh` |
| `ownable_excerpt.gno` | excerpt | 3 of 6 exported functions | `run.sh` line 331 (and recheck line 348) |

The directory run fails structurally: `Ownable_OwnedBy`,
`Ownable_AssertOwnedBy`, `Ownable_TransferOwnership`, `Ownable_owner`,
`Ownable_v` are declared twice.

### Functions

| function | // @ contract | status | run.sh |
|---|---|---|---|
| `NewWithAddress` | yes | VERIFIED | — |
| `(*Ownable).OwnedBy` | yes | VERIFIED | line 331 |
| `(*Ownable).AssertOwnedBy` | yes | VERIFIED | line 331 |
| `(*Ownable).TransferOwnership` | yes | FAILS — [0] Postcondition of Ownable_TransferOwnership might not hold. Assertion res0 == null ==> callerOf(rlm) == old(o.Ownable_owner) && (o.Ownable_owner == newOwner  | line 331 |
| `(*Ownable).DropOwnership` | yes | FAILS — [1] Postcondition of Ownable_DropOwnership might not hold. Assertion res0 == null ==> callerOf(rlm) == old(o.Ownable_owner) && o.Ownable_owner == Seq[Int]() mig | — |
| `(*Ownable).Owner` | yes | VERIFIED | — |

### Premises

| excerpt | tested on the VM | nothing checks |
|---|---|---|
| `ownable.gno` | 6 | 6 |
| `ownable_excerpt.gno` | 6 | 4 |
| stored certificates | 6 + 6 | 6 + 4 |

Nothing checks `gno0p9_realm_IsCurrent` and the `separation: o assumed disjoint
from package state and from the other permissions of (*Ownable).<method>`
premises (OwnedBy, AssertOwnedBy, TransferOwnership, DropOwnership, Owner).
The tested side is the realm/address read oracles and the two `Err... is not
nil` facts.

### Certificates

| certificate | args | stored verdict | recheck now |
|---|---|---|---|
| `ownable.json` | `-excerpt=true` over `ownable_excerpt.gno` | PARTIAL, 3/6 | RESULT DIFFERS: verdict PARTIAL -> FAILED; reentrancy gains `(*Ownable).TransferOwnership: acc(o.Ownable_owner)` |
| `ownable-ownable.json` | `-excerpt=true` over `ownable.gno` | PARTIAL, 6/6 | RESULT DIFFERS: verdict PARTIAL -> FAILED; reentrancy gains `TransferOwnership` and `DropOwnership` |

(`ownable-ownable2step.json` belongs to `gno.land/p/nt/ownable2step/v0`, a
different package, and is not counted here.)

### Gaps to done

1. `(*Ownable).TransferOwnership` and `(*Ownable).DropOwnership` FAIL at this
   commit ("Postcondition ... might not hold") in both excerpts, while the two
   stored certificates differ in coverage: `ownable.json` proves 3 of 3 over an excerpt that covers 3 of the 6 exported functions; `ownable-ownable.json` covers 6 of 6.
2. `ownable.gno` (the only excerpt with 6/6 coverage) is not run or rechecked
   by `run.sh`; only the 3/6 `ownable_excerpt.gno` is gated.
3. Both stored certificates recheck as RESULT DIFFERS; the whole-package
   certificate is stale.
4. Six unchecked premises (`gno0p9_realm_IsCurrent`, five separations) have
   no stated reason.
5. The directory run does not compile as one package (the two excerpts
   redeclare `Ownable`).

## avl — gno.land/p/nt/avl/v0

### Files

| file | kind | what it covers | gate |
|---|---|---|---|
| `avl_iterate.gno` | excerpt (upstream `tree.gno`, `node.gno`) | iterate/read paths; 4 functions proved | `run.sh` line 329 |
| `avl_read.gno` | excerpt (upstream `node.gno`) | recursive read predicate | `run.sh` line 335 |

The directory run fails structurally: `Node_key`, `Node_v`, `Node_leftNode`,
`Tree_node`, ... declared twice (`Node_*`, `Tree_*`).

### Functions

| function | // @ contract | status | run.sh |
|---|---|---|---|
| `NewNode` | yes | VERIFIED | line 335 |
| `(*Node).Size` | yes | VERIFIED | line 335 |
| `(*Node).IsLeaf` | yes | VERIFIED | line 335 |
| `(*Node).Key` | yes | VERIFIED | line 329 |
| `(*Node).Value` | yes | VERIFIED | line 329 |
| `(*Node).Has` | yes | VERIFIED | line 335 |
| `(*Node).Get` | yes | VERIFIED | line 335 |
| `(*Node).GetByIndex` | no | NO CONTRACT — not in any excerpt | — |
| `(*Node).Set` | yes | RESTS ON A FAILING HELPER: no error of its own, but it calls `Node_calcHeightAndSize`, which FAILS its postcondition in this run (the run prints no "verified N functions" line) | line 335 (red) |
| `(*Node).Remove` | no | NO CONTRACT — not in any excerpt | — |
| `(*Node).Iterate` | no | NO CONTRACT — not in any excerpt | — |
| `(*Node).ReverseIterate` | no | NO CONTRACT — not in any excerpt | — |
| `(*Node).TraverseInRange` | no | NO CONTRACT — not in any excerpt | — |
| `(*Node).TraverseByOffset` | no | NO CONTRACT — not in any excerpt | — |
| `NewTree` | no | NO CONTRACT — not in any excerpt | — |
| `(*Tree).Size` | no | NO CONTRACT — not in any excerpt | — |
| `(*Tree).Has` | no | NO CONTRACT — not in any excerpt | — |
| `(*Tree).Get` | yes | VERIFIED | line 335 |
| `(*Tree).GetByIndex` | no | NO CONTRACT — not in any excerpt | — |
| `(*Tree).Set` | yes | RESTS ON A FAILING HELPER: no error of its own, but it calls `Node_calcHeightAndSize`, which FAILS its postcondition in this run (the run prints no "verified N functions" line) | line 335 (red) |
| `(*Tree).Remove` | no | NO CONTRACT — not in any excerpt | — |
| `(*Tree).Iterate` | yes | VERIFIED | line 329 |
| `(*Tree).ReverseIterate` | no | NO CONTRACT — not in any excerpt | — |
| `(*Tree).IterateByOffset` | no | NO CONTRACT — not in any excerpt | — |
| `(*Tree).ReverseIterateByOffset` | no | NO CONTRACT — not in any excerpt | — |

### Premises

| excerpt | tested on the VM | nothing checks |
|---|---|---|
| `avl_iterate.gno` | 0 | 4 |
| `avl_read.gno` | 0 | 8 |
| stored certificates | none | none |

Nothing is tested on the VM for this package: every premise is in the
"nothing checks them" half. `avl_iterate.gno` rests on `Node_TraverseInRange`
(the traversal is assumed, as its header says) and on
`separation: node/tree assumed disjoint ...`; `avl_read.gno` rests on eight
separation premises for `Node.Size/IsLeaf/Key/Has/Get/Set` and
`Tree.Set/Get`.

### Certificates

None. No certificate exists for avl in `testdata/certs/`.

### Gaps to done

1. `Node_calcHeightAndSize` FAILS in `avl_read.gno` (postcondition
   `node.Node_size == S(left) + S(right)`).
2. 14 exported functions have no contract and are not in any excerpt:
   `NewTree`, `Tree.Size/Has/GetByIndex/Remove/ReverseIterate/
   IterateByOffset/ReverseIterateByOffset`, and
   `Node.GetByIndex/Remove/Iterate/ReverseIterate/TraverseInRange/
   TraverseByOffset`.
3. 11 unchecked premises (above), including the assumed traversal
   `Node_TraverseInRange`, with no stated reason beyond the header's
   "the traversal itself is assumed".
4. No certificate at all, so nothing covers the package and nothing rechecks.
5. The directory run does not compile as one package (both excerpts declare
   `Node`/`Tree`).

## avl — whole-package certificate (T344)

Whole-package run over upstream `doc.gno`, `node.gno` and `tree.gno` verbatim
except the `// @` lines taken from `avl_iterate.gno` and `avl_read.gno`, under
`corpus/gno.land/p/nt/avl/v0/whole/`. Certificate:
`corpus/gno.land/p/nt/avl/v0/whole/avl.cert.json` — **FAILED**, "the backend
did not verify this file; vacuity PASS/NOT-CHECKED", so `oracle/CORE` keeps
`# not certified: gno.land/p/nt/avl/v0`. Proved 30, assumed 1, refused 10,
notCovered 6.

Exported functions not in `proved`:

- `(*Node).TraverseInRange`, `(*Node).TraverseByOffset`,
  `(*Tree).IterateByOffset`, `(*Tree).ReverseIterate`,
  `(*Tree).ReverseIterateByOffset` — NOT COVERED: no `// @` contract in
  either excerpt.
- `(*Tree).Iterate` — ASSUMED: body not translated; it passes the caller's
  callback through `Node.TraverseInRange`.

The 10 refusals are the function-value callback ("passing node/Value(...) to
cb is unsupported") and `requires cb is IterCb: no contract named IterCb`; the
`IterCb` and `TraverseInRange` contracts live in a `/*@ ... @*/` block, which
a whole package built only from upstream code plus `// @` lines cannot carry.
Speclib: `avl/node` (the `// @ use` line) supplies `Mem`, `S`, `H`, `inTree`,
`sorted`, the string lemmas, and `memToSkew`/`skewToMem`; the package imports
nothing else.

## ownable — whole-package certificate (T344)

Whole-package run over upstream `doc.gno`, `errors.gno` and `ownable.gno`
verbatim except the `// @` lines taken from `ownable.gno`, under
`corpus/gno.land/p/nt/ownable/v0/whole/`. Certificate:
`corpus/gno.land/p/nt/ownable/v0/whole/ownable.cert.json` — **PARTIAL**,
"6 of 6 functions proved", vacuity PASS/PASS; it reproduces
(`./gnoprove -partial -recheck`). Proved 6, assumed 0, refused 0, notCovered 0.

Every exported function is in `proved`: `NewWithAddress`, `(*Ownable).OwnedBy`,
`AssertOwnedBy`, `TransferOwnership`, `DropOwnership`, `Owner`. Speclib:
`std/realm` and `std/address` (the `// @ use` lines) model the realm and
address imports, `std/calls` models `chain.Emit`, and the `errors.New`
premises are the `oracle/errors_new` VM oracle (`Err... is not nil`).

`oracle/CORE` pins this certificate. `sh check-untested.sh -core` classifies
7 premises tested (the two `errors.New` clauses via the `oracle/errors_new`
VM oracle plus the five realm/address/emit names) and 6 allowed:
`gno0p9_realm_IsCurrent` and the five `separation: o ...` premises, each
`vm: none` in `oracle/CORE-GAPS` for the reason there. `-core -recheck`
reproduces PARTIAL 6/6.

## addrset — gno.land/p/nt/addrset/v0

### Files

| file | kind | what it covers | gate |
|---|---|---|---|
| `addrset.gno` | excerpt (upstream `addrset.gno` + `readonly.gno`) | 5 of 12 exported functions | `run.sh` line 334 |

This is the one package whose directory run is a whole-package run (one file).

### Functions

| function | // @ contract | status | run.sh |
|---|---|---|---|
| `(*Set).Add` | no | NO CONTRACT — not in any excerpt | — |
| `(*Set).Remove` | no | NO CONTRACT — not in any excerpt | — |
| `(*Set).Has` | yes | FAILS — [0] Postcondition of Set_Has might not hold. Assertion s.Set_tree == old(s.Set_tree) might not hold. (addrset.vpr@293.11--293.64) | line 334 |
| `(*Set).Size` | yes | FAILS — [1] Postcondition of Set_Size might not hold. Assertion s.Set_tree == old(s.Set_tree) might not hold. (addrset.vpr@314.11--314.64) | line 334 |
| `(*Set).IterateByOffset` | no | NO CONTRACT — not in any excerpt | — |
| `(*Set).ReverseIterateByOffset` | no | NO CONTRACT — not in any excerpt | — |
| `NewReadonlySet` | yes | VERIFIED | line 334 |
| `(*Set).Readonly` | no | NO CONTRACT — not in any excerpt | — |
| `(ReadonlySet).Has` | yes | FAILS — [2] Postcondition of ReadonlySet_Has might not hold. Assertion get_ReadonlySet_v_ReadonlySet_v_set(r).Set_tree == old(get_ReadonlySet_v_ReadonlySet_v_set(r).Set | line 334 |
| `(ReadonlySet).Size` | yes | FAILS — [3] Postcondition of ReadonlySet_Size might not hold. Assertion get_ReadonlySet_v_ReadonlySet_v_set(r).Set_tree == old(get_ReadonlySet_v_ReadonlySet_v_set(r).Se | line 334 |
| `(ReadonlySet).IterateByOffset` | no | NO CONTRACT — not in any excerpt | — |
| `(ReadonlySet).ReverseIterateByOffset` | no | NO CONTRACT — not in any excerpt | — |

### Premises

| excerpt | tested on the VM | nothing checks |
|---|---|---|
| `addrset.gno` | 0 | 3 |
| stored certificates | none | none |

Nothing is tested on the VM: the three premises are
`separation: s assumed disjoint ... NewReadonlySet`, `(*Set).Has` and
`(*Set).Size`.

### Certificates

None. No certificate exists for addrset in `testdata/certs/`.

### Gaps to done

1. `(*Set).Has`, `(*Set).Size`, `(ReadonlySet).Has`, `(ReadonlySet).Size`
   FAIL: "Postcondition ... Assertion s.Set_tree == old(s.Set_tree) might not
   hold".
2. 7 exported functions have no contract and are not in the excerpt:
   `(*Set).Readonly`, `(*Set).Add/Remove/IterateByOffset/
   ReverseIterateByOffset`, `(ReadonlySet).IterateByOffset/
   ReverseIterateByOffset`.
3. Three unchecked separation premises with no stated reason.
4. No certificate, so nothing covers the package and nothing rechecks.
5. Only `NewReadonlySet` is verified.

## coins/banker — chain/coins and chain/banker

There is no `/p` package for coins or the banker, and no corpus directory for
one. What exists:

- `speclib/chain/banker.spec` -- the shipped model of the chain banker as a
  client realm sees it: a `BankDenom` domain (`validDenom`, `validBaseDenom`,
  `validIssueDenom`), an opaque `predicate Bank()`, and the pure functions
  `coinbal(a,d)`, `coinTotal(d)`, `ugnot(a)`, `sentUgnot()`. It says every
  assumed clause is restated in `oracle/banker` and run.
- `oracle/banker/` -- the VM oracle: `banker_test.gno` runs coin sets through
  `chain.Coins.AmountOf` and `OriginSend` and reads cells through
  `banker.NewReadonlyBanker()`. (This is the only file under `testdata` or
  `oracle` whose name or content is about the banker itself; `testdata/` has
  no `banker` fixture.)
- Corpus files that *use* the banker, not define it:
  `corpus/gno.land/r/gnoland/coins/coins.gno`,
  `corpus/gno.land/p/nt/treasury/v0/banker_coins.gno` and
  `banker_grc20.gno`, and the wugnot excerpts under
  `corpus/gno.land/r/gnoland/wugnot/`.
- `git grep -il banker -- corpus testdata speclib` matches 102 files, but they
  are VPR output, treasury/coins realms and testdata realms; none of them is a
  coins/banker package to be proved as a core package.

What is not there: no annotated excerpt of `chain/coins` or `chain/banker`, no
function table to fill, no certificate, and no `run.sh` line that proves it.
The spec is exercised only through the realm fixtures that call the banker.

## Inter-realm rules

Fixtures and oracles:

| group | count | what it checks (its own header) |
|---|---|---|
| `oracle/FILETESTS` | 1 file, 373 rows (297 distinct files) | written by `check-filetests.sh` from gno's interrealm tests: every `gnovm/tests/files/zrealm*.gno` and `*cross*.gno` and the 7 `interrealm_*.txtar`, each run with `-realms -verify`; the verdict is scored against the file's expected ending. Recorded header at gno `7c0d7e340`, gnoprove `91d10ea8`: agree 166 of 166 scored, disagree 0, other 207; verdicts FAILED 67, FAILED-WRITE 41, REFUSED 124, VERIFIES 141. 287 directories, wall 17s. |
| `oracle/realms` | 20 directories (+ `gnowork.toml`) | the hand-written VM side of the challenger fixtures: each `z_*_filetest.gno` runs the corresponding `testdata/realms` fixture and prints the proved claim false after the foreign action (`chal`, `chal104*` for T104, `chal110*` for T110, `chalfresh`, `chalget`, `chalinit`, `curcall`, `genf`, `handout`, `third`). `check-premises.sh` says: "the VM breaks the claim gnoprove proves (the gap holds)". |
| `testdata/realms` | 184 directories | each is a small realm fixture (`a.gno` holder "not proved" + `v.gno` realm with `// PKGPATH:` and `// @` contracts), or a copied `zrealm_*` file; they exercise cross-realm writes, exposure, persistence/callinit, `cur`/`previous`, launder, stamps and the T114 crossrealm/handout shapes. Proved with `-realms -verify`. |

Lines that run them:

- `check-filetests.sh:4` (description), `:51` (`-realms ... -verify` over every
  distinct directory extracted from the gno filetests/textars), `:59` (`-ci`:
  translation only, fails on drift from `oracle/FILETESTS`), `:63` (score writes
  `oracle/FILETESTS`).
- `check-backends.sh:2`, `:244`, `:248`, `:251`: every `testdata/realms/*`
  directory run with `-realms -verify` on Silicon and on Carbon.
- `check-premises.sh:65-66` compares `oracle/realms/handout/handout_twotx.txtar`
  with `testdata/realms/handout`; `:68-70` runs every `oracle/realms/*/` on the
  VM (`sh check-frame.sh` execs this script).
- `check-exposure-dyn.sh:13` runs every `oracle/realms/*` filetest through the
  dynamic exposure oracle.
- `run.sh` has no line that runs `oracle/FILETESTS`, `oracle/realms` or
  `testdata/realms`; it only runs `go test ./...` (line 10) and the proof gate.

Results at this commit (scripts that need no prover):

- `sh check-frame.sh` (= `check-premises.sh`): last line `oracle/realms/third oracle: the VM breaks the claim gnoprove proves (the gap holds)`.
- `sh check-agree.sh`: last line `checked 22 constructs -- 1 DISAGREE`
  (DISAGREE `quo`: the spec translates to `gnoQuo(a, b)` but the code to
  `(b == -1 ? wrapI64(-(a)) : gnoQuo(a, b))`).

## Summary table

| package | exported | verified | fails | refused | assumed | no contract | premises unchecked | certificate |
|---|---|---|---|---|---|---|---|---|
| grc20 | 26 | 15 | 0 | 0 | 0 | 11 | 8 | 2 excerpts; rechecks: 2/2 SAME |
| grc721 | 28 | 13 | 5 | 2 | 3 | 5 | 20 | 3 excerpts; rechecks: 1/3 SAME (ledger, tellers differ) |
| ownable | 6 | 4 | 2 | 0 | 0 | 0 | 6 | 2 excerpts (3/6, 6/6); rechecks: 0/2 SAME |
| avl | 25 | 9 (+2 resting on a failing helper: `(*Node).Set`, `(*Tree).Set`) | 0 exported (helper `Node_calcHeightAndSize` fails) | 0 | 0 | 14 | 11 | none |
| addrset | 12 | 1 | 4 | 0 | 0 | 7 | 3 | 1 whole-package cert (FAILED, reproduces) |

These per-package numbers are the T273 run at `615aa8c7`. The core premise
ratchet below is the live gate.

## Core premise table

The core packages are pinned in `oracle/CORE-PKGS` and listed in
`oracle/CORE`; the ratchet is `oracle/CORE-GAPS`. A certificate's package is
its path minus `corpus/`, cut after the first `/v<N>` segment, so
`corpus/gno.land/p/nt/avl/v0/whole/avl.cert.json` is `gno.land/p/nt/avl/v0`.
`sh check-untested.sh -core` classifies every premise on the core
certificates and prints one line per premise — `tested <p>` when the
certificate's `premisesTested` holds it and names a real oracle,
`allow-vm <p>` when `oracle/ALLOW` gives a reason containing `vm: <path>` and
that path exists as a `.txtar` or `_filetest.gno` under the gno checkout,
`allow <p>` when the reason names no VM test, `untested <p>` otherwise — then
a summary line. At this commit (T344):

    core: 7 tested, 0 allow-vm, 6 allow, 0 untested, 5 not certified

Rerun it after changing `oracle/CORE`, `oracle/CORE-PKGS`, `oracle/ALLOW`, or
a core certificate:

    sh check-untested.sh -core
    sh check-untested.sh -core -recheck   # needs the prover

`-core` reads only and takes no prover. It exits 1 when the packages named in
`oracle/CORE` (a certificate or `# not certified`) differ from
`oracle/CORE-PKGS`; when `oracle/CORE` has no package lines; when a named
certificate is missing, has `result: null`, a `result.verdict` of `FAILED` or
null, or an empty `result.proved`; when `package.srcHash` no longer matches
its recorded source; when a named certificate's `package.scope` is not
`package` (an excerpt cert proves one file, not the package); when a
`premisesTested` entry names no existing test
file or `vm:` path; when a `CORE-GAPS` `allow`/`untested` line lacks a `vm:`
citation, or cites neither `vm: none — <why>` nor an existing test path under
`oracle/` or the gno checkout; when a printed `allow`, `untested` or `not
certified` line is not in `oracle/CORE-GAPS`; or when any non-comment
`CORE-GAPS` line is one no core certificate produces. `-recheck` runs
`./gnoprove -partial -recheck` on every core certificate, with the directory from its
`package.path`, and dies on any difference; `-recheck-one <cert>` runs that
same path for one certificate. `ci.sh prover` runs the recheck. Full mode
takes no flags, so an unknown one (`-rechek`) dies instead of certifying the
corpus. `sh oracle/core-selftest.sh` exercises those failures, and `-mutate`
replaces one marked check at a time with a no-op and requires a case to catch
it.

Five core packages are not certified. grc20 and grc721 now have
whole-package certificates whose backend runs are FAILED, so `oracle/CORE`
records each tool summary instead of a path (their excerpts still do not run
as one package); avl's whole-package certificate is FAILED too. wugnot is not certified because the current tool refuses
`wugnot.gno:34` (T345: passing `Token` to `grc20reg.Register` is
unsupported), so its stored certificate no longer reproduces and its 23
tested plus 8 allowed premises do not count; `wugnot.cert.json` is unchanged
from the base commit (`PARTIAL`, 12 of 12) because `go test . -run Replay`
needs it. addrset is not certified because its certificate's verdict is
`FAILED` with the summary `the backend did not verify this file; vacuity
PASS/PASS`: a FAILED certificate proves no function, so `oracle/CORE` records
it as `# not certified`, and its three separation premises were dropped from
`oracle/CORE-GAPS` because no certificate produces them any more.


## grc20 — whole-package certificate (T347)

Whole-package run over upstream `mock.gno`, `tellers.gno`, `token.gno` and
`types.gno` verbatim except the `// @` lines taken from the corpus excerpts,
under `corpus/gno.land/p/nt/grc20/v0/whole/`. Certificate:
`corpus/gno.land/p/nt/grc20/v0/whole/grc20.cert.json` — **FAILED**, "the
backend did not verify this file; vacuity PASS/NOT-CHECKED", so `oracle/CORE`
records `# not certified: gno.land/p/nt/grc20/v0` with that summary. Proved 38,
assumed 0, refused 4, notCovered 1. A FAILED certificate's `proved` list is not
verified: the functions below that `./gnoprove -partial -verify -gate
corpus/gno.land/p/nt/grc20/v0/whole` reports are the ones its backend run
failed on, and the rest are only what the front end translated.

Gate report (`in <Name>:`), with each error in a few words:

- `NewToken` — NOT COVERED: its `PrivateLedger` quantified invariants do not
  translate over the returned literal (`cannot parse: 1:30: expected ')',
  found k`; 4 refusals).
- `PrivateLedger_Approve` — method call fails: insufficient permission to
  `led.PrivateLedger_token`.
- `PrivateLedger_Burn` — method call fails: insufficient permission to
  `led.PrivateLedger_token`.
- `PrivateLedger_CallerTeller` — assignment fails: insufficient permission to
  `ledger.PrivateLedger_token`.
- `PrivateLedger_ImpersonateTeller` — assignment fails: insufficient
  permission to `ledger.PrivateLedger_token`.
- `PrivateLedger_Mint` — method call fails: insufficient permission to
  `led.PrivateLedger_token`.
- `PrivateLedger_SpendAllowance` — method call fails: insufficient permission
  to `led.PrivateLedger_token`.
- `PrivateLedger_Transfer` — method call fails: insufficient permission to
  `led.PrivateLedger_token`.
- `PrivateLedger_TransferFrom` — method call fails: insufficient permission to
  `led.PrivateLedger_token`.
- `Token_RenderHome` — inhale fails: insufficient permission to
  `totalSupply`.
- `fnTeller_Approve` — conditional fails: insufficient permission to
  `ft.fnTeller_accountFn`.
- `fnTeller_Transfer` — conditional fails: insufficient permission to
  `ft.fnTeller_accountFn`.
- `fnTeller_TransferFrom` — conditional fails: insufficient permission to
  `ft.fnTeller_accountFn`.
- `fnTeller_guardHome` — conditional fails: insufficient permission to
  `ft.fnTeller_homeGuard`.
- `viewBool`, `viewInt`, `viewRef`, `viewStr` — type-checker warnings: a
  specific permission amount becomes a wildcard.

Speclib: `// @ use "avl/ledger"` models the `gno.land/p/nt/avl/v0` import and
`// @ use "std/overflow"` models `math/overflow`; the premises name
`seqid_ID_String` and `ufmt_Sprintf_*`, which have no shipped spec and are
taken as bodiless assumptions.

## grc721 — whole-package certificate (T347)

Whole-package run over upstream `tellers.gno`, `token.gno` and `types.gno`
verbatim except the `// @` lines and the excerpt's `/*@ contract AccountFn
... @*/` block (with its `// @ slot AccountFn` line), under
`corpus/gno.land/p/nt/grc721/v0/whole/`. Certificate:
`corpus/gno.land/p/nt/grc721/v0/whole/grc721.cert.json` — **FAILED**, "the
backend did not verify this file; vacuity PASS/INCONCLUSIVE", so `oracle/CORE`
records `# not certified: gno.land/p/nt/grc721/v0` with that summary. Proved
40, assumed 3, refused 62, notCovered 2. A FAILED certificate's `proved` list
is not verified: the functions below that `./gnoprove -partial -verify -gate
corpus/gno.land/p/nt/grc721/v0/whole` reports are the ones its backend run
failed on, and the rest are only what the front end translated.

Gate report (`in <Name>:`), with each error in a few words:

- `NewToken` — NOT COVERED: its `PrivateLedger` quantified invariants do not
  translate over the returned literal (`cannot parse: 1:38: missing ',' in
  argument list`, `1:30: expected ')', found k`; 10 refusals).
- `PrivateLedger_Approve` — exhale fails: insufficient permission to
  `MapTree(led.PrivateLedger_balances)`.
- `PrivateLedger_Burn` — contract not well-formed: insufficient permission to
  `led.PrivateLedger_owners`.
- `PrivateLedger_Mint` — contract not well-formed: insufficient permission to
  `led.PrivateLedger_owners`.
- `PrivateLedger_SetApprovalForAll` — exhale fails: insufficient permission to
  `MapTree(led.PrivateLedger_balances)`.
- `PrivateLedger_TransferFrom` — exhale fails: insufficient permission to
  `MapTree(led.PrivateLedger_balances)`.
- `Token_GetApproved` — exhale fails: insufficient permission to
  `tok.Token_ledger.PrivateLedger_owners`.
- `Token_RenderHome` — method call fails: insufficient permission to
  `tok.Token_name`.
- `fnTeller_Approve` — exhale fails: insufficient permission to
  `ft.fnTeller_Token.Token_ledger`.
- `fnTeller_SetApprovalForAll` — assignment fails: insufficient permission to
  `ft.fnTeller_Token.Token_ledger`.
- `fnTeller_TransferFrom` — postcondition fails: insufficient permission to
  `ft.fnTeller_Token.Token_origRealm`.
- `fnTeller_guardHome` — conditional fails: insufficient permission to
  `ft.fnTeller_Token.Token_origRealm`.
- `viewBool`, `viewInt`, `viewRef`, `viewStr` — type-checker warnings: a
  specific permission amount becomes a wildcard.

Exported functions in neither the gate report nor `proved`:
`(*PrivateLedger).RegisterExtension` is NOT COVERED, refused as "an opaque
call inside a loop with a quantified invariant" at `token.gno:200`.

`Mint` and `Burn` are ASSUMED (bodies not translated), refused the same way
at `token.gno:245` and `token.gno:289`. The 52 loop refusals are all that
message at lines 200, 245, 289 and 453. Speclib: `// @ use "avl/map"
PrivateLedger` models the avl import and `std/overflow` models
`math/overflow`; `seqid` and `ufmt` have no shipped spec, so their calls are
bodiless assumptions (`seqid_ID_String`, `ufmt_Sprintf_*`).
