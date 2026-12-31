# grc20: the ledger invariant

`gno.land/p/nt/grc20/v0`'s `PrivateLedger`: the Go code is copied verbatim
into `grc20.gno` from `corpus/gno.land/p/nt/grc20/v0/ledger.gno` at commit
`4e41c407`, and only `// @` lines and the opening comment were added. Sixteen
`// @` lines are new here -- the TransferFrom behaviour contract and ten bare
`// @ nopanic` lines (see "What is proved"); every other clause is the corpus
copy's. There is no `assume`,
`inhale`, trusted clause or extra module. This is an
excerpt. It keeps the whole ledger (`totalSupply`, `balances`, `allowances`)
and all six exported methods, because the invariant is owed by each of them,
plus the four helpers they call. It is not the token side of the package
(`Token`, `NewToken`, the getters); those live in `token.gno` and would
redeclare the same names.

The certificate `certificate.json` says `verdict: PARTIAL` --
`10 of 10 functions proved on 9 premises assumed that nothing checks, 24
premises assumed and tested on the VM by an oracle (check-premises.sh), 42 nopanic
stub premises, 1 read assumed to be a function, 4 callback contracts bound; vacuity PASS/PASS; an
excerpt of gno.land/p/nt/grc20/v0, not the package`. `PARTIAL` is the tool's
word for a fully proved excerpt; the same proof over the whole package would
say `PROVED`. Every function in this file is proved: its contract holds
whenever it returns, and the invariant holds at every return. What each one is
proved *to do* whenever it returns differs: all six have a behaviour
contract -- see the function list under "Not proved here". All ten
functions also carry `// @ nopanic`, with their contracts unchanged: each one
returns whenever its `requires` hold. The invariant is
assumed at entry and proved at exit, so this page shows it is preserved, not
that it is established.

## What is proved

- **The one part of the invariant the functions have to maintain: after every
  exported call returns, the total equals the sum of every balance.**
  `// @ invariant PrivateLedger: led.totalSupply == total(led.balances)`
- **The tool also reports `0 <= b <= totalSupply` for every balance after
  every call returns, but those two clauses are consequences of the tree
  model, not of the ledger's code** (see "What it rests on"); the functions
  maintain the clause above.
  `// @ invariant PrivateLedger: for each b in led.balances: b <= led.totalSupply`
  `// @ invariant PrivateLedger: for each b in led.balances: b >= 0`
- **IF Mint returns nil, it raises the total by exactly `amount` and credits
  the account by `amount`.**
  `// @ ensures  result == nil ==> amount >= 0 &&`
  `// @ balance(led.balances, addr) == old(balance(led.balances, addr)) + amount &&`
  `// @ led.totalSupply == old(led.totalSupply) + amount`
- **IF Burn returns nil, it lowers the total by exactly `amount` and debits
  the account by `amount`, and it only returns nil when the balance covers
  it.**
  `// @ ensures  result == nil ==> amount >= 0 && old(balance(led.balances, addr)) >= amount &&`
  `// @ balance(led.balances, addr) == old(balance(led.balances, addr)) - amount &&`
  `// @ led.totalSupply == old(led.totalSupply) - amount`
- **IF Transfer returns nil, it moves exactly `amount`: `from` loses it and
  `to` gains it.**
  `// @ ensures  result == nil ==> amount >= 0 && old(balance(led.balances, from)) >= amount &&`
  `// @ balance(led.balances, from) == old(balance(led.balances, from)) - amount &&`
  `// @ balance(led.balances, to) == old(balance(led.balances, to)) + amount`
- **IF Transfer returns an error, then no balance changes: `from` and `to`
  are as before, every other key is unchanged, and so is the total.** (The
  first clause below covers `from` and `to`; the next two cover every other
  key and the sum.)
  `// @ ensures  result != nil ==> unchanged(balance(led.balances, from), balance(led.balances, to))`
  `// @ ensures  for each k, b in led.balances where k != from && k != to: b == old(b)`
  `// @ ensures  total(led.balances) == old(total(led.balances))`
- **IF Transfer returns at all, then whenever its inputs are valid and `from`
  can pay, the result is nil.** This is the only method whose contract fixes
  the result of a returning call; the third twin below is rejected for
  returning an error under those inputs.
  `// @ ensures  from.IsValid() && to.IsValid() && from != to && amount >= 0 &&`
  `// @ old(balance(led.balances, from)) >= amount ==> result == nil`
- **IF SpendAllowance returns nil, it lowers that one allowance by exactly
  `amount`; if it returns an error, the allowance is unchanged; and no other
  allowance changes.**
  `// @ ensures  result == nil ==> amount >= 0 &&`
  `// @ old(balance(led.allowances, allowanceKey(owner, spender))) >= amount &&`
  `// @ balance(led.allowances, allowanceKey(owner, spender)) == old(balance(led.allowances, allowanceKey(owner, spender))) - amount`
  `// @ ensures  result != nil ==> unchanged(balance(led.allowances, allowanceKey(owner, spender)))`
  `// @ ensures  for each k, b in led.allowances where k != allowanceKey(owner, spender): b == old(b)`
- **IF Approve returns nil, it sets that one allowance to `amount`; if it
  returns an error, the allowance is unchanged; and no other allowance
  changes.**
  `// @ ensures  result == nil ==> amount >= 0 && balance(led.allowances, allowanceKey(owner, spender)) == amount`
  `// @ ensures  result != nil ==> unchanged(balance(led.allowances, allowanceKey(owner, spender)))`
  `// @ ensures  for each k, b in led.allowances where k != allowanceKey(owner, spender): b == old(b)`
- **IF TransferFrom returns nil, it moves exactly `amount` from `owner` to
  `to`, spends exactly `amount` of `spender`'s allowance, and leaves every
  other balance and allowance unchanged.**
  `// @ ensures  result == nil ==> amount >= 0 &&`
  `// @ balance(led.balances, owner) == old(balance(led.balances, owner)) - amount &&`
  `// @ balance(led.balances, to) == old(balance(led.balances, to)) + amount`
  `// @ ensures  result == nil ==> balance(led.allowances, allowanceKey(owner, spender)) == old(balance(led.allowances, allowanceKey(owner, spender))) - amount`
  `// @ ensures  for each k, b in led.balances where k != owner && k != to: b == old(b)`
  `// @ ensures  for each k, b in led.allowances where k != allowanceKey(owner, spender): b == old(b)`

- **Every function RETURNS (no panic) whenever its `requires` hold, which
  are the contracts above plus the invariant -- no new or stronger
  `requires` was added.** Each of the ten functions (`hasAddr`, `balanceOf`,
  `Transfer`, `Mint`, `Burn`, `allowanceKey`, `allowance`, `SpendAllowance`,
  `TransferFrom`, `Approve`) carries the bare line
  `// @ nopanic`
  and the certificate's `nopanic` list names all ten. No condition is needed:
  every early exit in the code returns an error, not a panic. The overflow
  checks in `Transfer` (`overflow.Add64p(toBalance, amount)` and
  `overflow.Sub64p(fromBalance, amount)`) hold because `fromBalance >= amount`
  and two different balances add up to at most the total, which the invariant
  keeps at most MaxInt64; `Mint`'s `Add64p(currentBalance, amount)` holds
  because a balance is at most the old total and the code has just checked
  `amount <= MaxInt64 - totalSupply`. The `requires reads(led.allowances, ...)`
  each pointer method already has rules out a nil `led`. So "IF it returns"
  above becomes "it returns, and then": for `Transfer` with valid inputs and a
  payable `from`, the result is nil and the money moves.

The certificate's `proved` list also names the helpers `hasAddr`, `balanceOf`,
`allowance`, `allowanceKey`; their contracts are the ones in the file.

The certificate's own verdict and vacuity fields, copied word for word from
`certificate.json`:

```
    "verdict": "PARTIAL",
    "vacuity": {
      "contracts": "PASS",
      "bodies": "PASS",
      "vacuous": [],
      "unread": []
    },
```

`PARTIAL` is the tool's word for a fully proved excerpt; `vacuity` is both
probes: every contract is satisfiable and every body is reachable.

## What it rests on

**The invariant is ASSUMED on entry to every method, not established here.**
The tool assumes it when a method is called and proves it again at every
return, so what is certified is that each method *preserves* it. Nothing in
this excerpt creates a ledger: the constructor `NewToken` lives in `token.gno`
(left out, it would redeclare names), so nothing here shows that a fresh
ledger ever satisfies the invariant. A caller that builds a `PrivateLedger`
by hand owes it.

**Two of the three invariant clauses are free from the tree model.** The
`// @ use "avl/ledger"` module (`speclib/avl/ledger.spec`) declares, with no
body:

```
pure func bal(t *avl.Tree, key string) int
  requires acc(Tree(t), wildcard)
  ensures  result >= 0
  ensures  result <= sum(t)

pure func sum(t *avl.Tree) int
  requires acc(Tree(t), wildcard)
  ensures  result >= 0
```

These are contracts the proof takes on trust: `bal >= 0` holds for any tree,
so `for each b: b >= 0` is free; and `bal <= sum` together with
`totalSupply == sum(balances)` gives `for each b: b <= totalSupply`. Neither
rule is in the certificate's `premises` or `premisesTested` list -- they are
part of the model, assumed, and the oracle does not test them. So of the three
clauses only `totalSupply == total(balances)` is something the functions
maintain.

The premise lists below are copied from the certificate. `premisesTested` is
what an oracle runs on the VM (the module and the file are named); `premises`
is what nothing checks, and is taken on trust.

Tested on the VM by `check-premises.sh` (24 premises):

- `avl_NewTree`, `avl_Tree_Get`, `avl_Tree_GetByIndex`, `avl_Tree_Has`,
  `avl_Tree_Iterate`, `avl_Tree_IterateByOffset`, `avl_Tree_Remove`,
  `avl_Tree_ReverseIterate`, `avl_Tree_ReverseIterateByOffset`,
  `avl_Tree_Set_g`, `avl_Tree_Size` -- tested by `oracle/avl/avl_test.gno`
  (the `avl` oracle).
- `overflow_Add64p`, `overflow_Sub64p` -- tested by
  `oracle/overflow/overflow_test.gno`.
- `ErrCannotTransferToSelf is not nil (errors.New never returns it)`,
  `ErrInsufficientAllowance is not nil (errors.New never returns it)`,
  `ErrInsufficientBalance is not nil (errors.New never returns it)`,
  `ErrInvalidAddress is not nil (errors.New never returns it)`,
  `ErrInvalidAmount is not nil (errors.New never returns it)`,
  `ErrMintOverflow is not nil (errors.New never returns it)`,
  `errors_New` -- tested by
  `oracle/errors_new/errors_new_test.gno`.
- `bal`, `sum`, `keyCount` -- the `avl/ledger` module's bodiless balances and
  their count (named by the contract of `NewTree`), tested by
  `oracle/avl/avl_test.gno`.
- `gno0p9_address_String` -- tested by `oracle/address/address_test.gno`.
- The one read: `gno0p9_address_IsValid` -- tested by
  `oracle/address/address_test.gno`.

Nothing checks these nine premises: they are assumptions of the model, not facts
about the program. The excerpt never reaches `keyRank`, so it is not listed.

- `separation: led assumed disjoint from package state and from the other permissions of (*PrivateLedger).Approve`
- `separation: led assumed disjoint from package state and from the other permissions of (*PrivateLedger).Burn`
- `separation: led assumed disjoint from package state and from the other permissions of (*PrivateLedger).Mint`
- `separation: led assumed disjoint from package state and from the other permissions of (*PrivateLedger).SpendAllowance`
- `separation: led assumed disjoint from package state and from the other permissions of (*PrivateLedger).Transfer`
- `separation: led assumed disjoint from package state and from the other permissions of (*PrivateLedger).TransferFrom`
- `separation: led.allowances != led.balances assumed by (*PrivateLedger).Approve (grants on Tree() sum above whole)`
- `separation: led.allowances != led.balances assumed by (*PrivateLedger).SpendAllowance (grants on Tree() sum above whole)`
- `separation: led.allowances != led.balances assumed by (*PrivateLedger).TransferFrom (grants on Tree() sum above whole)`

The proof also takes the `avl.Tree` itself on trust: the module's `bal`, `sum`,
`Set`, `Get` and `Remove` are contracts, and the tree's own state is never
opened. Four callback contracts are bound: `cb is LedgerIterCb(t, start, end)`,
`cb is LedgerIterCbOffset(t, offset, count)`,
`cb is LedgerReverseIterCb(t, start, end)`,
`cb is LedgerReverseIterCbOffset(t, offset, count)`.

## Not proved here

**What each exported function is proved to do if it returns.** All six have
a behaviour contract.

- `Transfer` -- exact validity and balance biconditional: succeeds iff
  `from.IsValid() && to.IsValid() && from != to && amount >= 0` and
  `old(balance(from)) >= amount`; if it returns nil, moves `amount`; if it
  returns an error, changes no balance; and leaves every other account unchanged.
- `Mint` -- exact validity and overflow biconditional: succeeds iff
  `addr.IsValid() && amount >= 0 && amount <= MaxInt64 - old(totalSupply)`;
  if it returns nil, credits `addr` and raises `totalSupply` by `amount`; if
  it returns an error, leaves `addr` and `totalSupply` unchanged; and leaves
  every other account unchanged.
- `Burn` -- exact validity and balance biconditional: succeeds iff
  `addr.IsValid() && amount >= 0 && old(balance(addr)) >= amount`; if it
  returns nil, debits `addr` and lowers `totalSupply` by `amount`; if it
  returns an error, leaves `addr` and `totalSupply` unchanged; and leaves
  every other account unchanged.
- `SpendAllowance` -- exact validity and allowance biconditional: succeeds iff
  `owner.IsValid() && spender.IsValid() && amount >= 0 && old(allowance) >= amount`;
  on nil, decrements that allowance by `amount`; on error, leaves it unchanged;
  and leaves every other allowance unchanged.
- `Approve` -- exact validity biconditional: succeeds iff
  `owner.IsValid() && spender.IsValid() && amount >= 0`; on nil, sets that
  allowance; on error, leaves it unchanged; and leaves every other allowance
  unchanged.
- `TransferFrom` -- exact validity, balance, and allowance biconditional:
  succeeds iff `owner.IsValid() && spender.IsValid() && to.IsValid() && owner != to && amount >= 0`
  with sufficient balance and allowance; on nil, moves `amount` from `owner`
  to `to` and spends `amount` of `spender`'s allowance; on error, leaves both
  balances and allowance unchanged (full error atomicity); and leaves every
  other balance and allowance unchanged.

**Nothing establishes the invariant.** No ledger is created in the excerpt, so
the certificate's `requires` (the invariant) is assumed at entry; only
preservation at exit is proved.

**What the nopanic claims rest on.** The certificate's `nopanicPremises`
list names, for each function, the library flags it relies on: `(*avl.Tree).Get`,
`Has`, `Set` and `Remove` `if t != nil` (the trees are value fields, so the
tool knows they are not nil), `(address).IsValid`, `(address).String`, and the
exact no-overflow conditions of `overflow.Add64p` and `Sub64p`, each one tested
on the VM by an oracle. The `Transfer` bound also uses the tree model's
assumed pair fact, which `speclib/avl/ledger.spec` puts on `sum` and
`oracle/avl` tests on the VM, like `bal <= sum` above:

```
  ensures  forall a string :: forall b string :: {bal(t, a), bal(t, b)} a != b ==> bal(t, a) + bal(t, b) <= result
```

A nopanic claim says nothing about gas or about a ledger outside the invariant's scope (below).

**Historical weaker-contract examples (`notproved_*_always_error.gno`).**
`notproved_mint_always_error.gno` and `notproved_burn_always_error.gno` retain
the earlier one-way contracts (which constrained only `result == nil`, without
the converse `==> result == nil`), demonstrating why a spec without the
converse lets an always-error implementation verify:

    ./gnoprove -verify -vacuity docs/golden/grc20/notproved_mint_always_error.gno
    verified 10 functions

    ./gnoprove -verify -vacuity docs/golden/grc20/notproved_burn_always_error.gno
    verified 10 functions

`grc20.gno` now carries the full converse, address-validity, frame, and
error-atomicity clauses on all six exported methods (`Transfer`, `Mint`,
`Burn`, `SpendAllowance`, `TransferFrom`, and `Approve`), closing both
always-error and off-by-one gaps.

**The scope of the invariant.** The certificate prints it as "over each
PrivateLedger an exported entry receives or returns; not over an object held
in a tree, shared with another realm, or orphaned". A ledger that is stored
in a tree or shared between realms is outside the claim.

**The nine separation premises** above: nothing checks them, on the VM or in
the proof.

**Termination.** The certificate lists `NO TERMINATION PROOF (no decreases
clause; proved only if it returns)` for every ledger method: no method
has a `decreases` clause. The bodies have no loop and no recursion, and the
library calls they make are stubs taken to return, so the nopanic claims
rule out every panic, but no termination measure is checked.

**A twin that deletes the balance check outright.** The prover then stops on
`avl.Tree.Set`'s precondition (`value >= 0`), which is a helper precondition,
not a claim; that is why `broken_transfer.gno` keeps the branch and makes it
return nil (a claim-level failure).

**The rest of the package.** The excerpt covers 6 of the 26 exported
functions of the upstream package `gno.land/p/nt/grc20/v0`: 26 is the count
over the upstream package in the gno checkout, not over the reduced copy this
excerpt was taken from. `NewToken`, `Token` and its getters, the tellers and
`RenderHome` are not here and nothing is claimed about them.

**`-oracle` restated no contract.** It expressed 0 contracts and skipped 6
(`requires reads(...)` names a ghost name), so the VM evidence for the
claims is `vm/claims_test.gno`, written by hand.

## The broken twins

Each twin is one small change with the contracts unchanged. The first eight
change `grc20.gno` as it was before the ten `// @ nopanic` lines;
`broken_panicking_transfer.gno` changes the current `grc20.gno`. `expect.txt` records the method and the assertion each must fail
on; `want.frag` pins them for `run.sh`.

**`broken_transfer.gno` -- the balance check no longer refuses.** The
insufficient-balance branch returns `nil` instead of `ErrInsufficientBalance`,
so a Transfer that cannot be paid returns nil and moves nothing. The
prover fails the claim that a nil result moves `amount`:

    docs/golden/grc20/broken_transfer.gno: in PrivateLedger_Transfer: [0] Postcondition of PrivateLedger_Transfer might not hold. Assertion res0 == null ==> amount >= 0 && (old(bal(led.PrivateLedger_balances, from)) >= amount && (bal(led.PrivateLedger_balances, from) == old(bal(led.PrivateLedger_balances, from)) - amount && bal(led.PrivateLedger_balances, to) == old(bal(led.PrivateLedger_balances, to)) + amount)) might not hold. (broken_transfer.vpr@543.12--543.284)

`-counterexample` on the same twin prints the values that break it:

      where: led.totalSupply = 1, amount = 8856, toBalance = 0, fromBalance = 0, newToBalance = 0, newFromBalance = 0

On the VM (`vm/transfer/main.gno`, alice holds 5 and is asked to send 10),
good code passes and the twin fails:

    --- FAIL: TestTransferRefusesOverdraft (0.03s)
    Transfer(alice,bob,10) returned nil with alice holding 5

**`broken_mint.gno` -- Mint does not add to the total.** The line
`led.totalSupply += amount` is deleted; the balance is credited and the total
stays put. The prover fails the claim that a Mint returning nil raises the
total:

    docs/golden/grc20/broken_mint.gno: in PrivateLedger_Mint: [0] Postcondition of PrivateLedger_Mint might not hold. Assertion res0 == null ==> amount >= 0 && (bal(led.PrivateLedger_balances, addr) == old(bal(led.PrivateLedger_balances, addr)) + amount && led.PrivateLedger_totalSupply == old(led.PrivateLedger_totalSupply) + amount) might not hold. (broken_mint.vpr@609.12--609.216)

On the VM (`vm/mint/main.gno`, mint 10), good code passes and the twin fails:

    --- FAIL: TestMintAddsToTotal (0.01s)
    Mint(10) left totalSupply 0, want 10

**`broken_transfer_reports_error.gno` -- Transfer moves the money and then
says it failed.** The final `return nil` became
`return ErrInvalidAddress`; the transfer happens and the caller is told it did
not. This is the always-error variant that the prover does catch, because
Transfer's contract, unlike the others, fixes the result of a returning call:

    docs/golden/grc20/broken_transfer_reports_error.gno: in PrivateLedger_Transfer: [0] Postcondition of PrivateLedger_Transfer might not hold. Assertion gno0p9_address_IsValid(from) && (gno0p9_address_IsValid(to) && (from != to && (amount >= 0 && old(bal(led.PrivateLedger_balances, from)) >= amount))) ==> res0 == null might not hold. (broken_transfer_reports_error.vpr@542.12--542.172)

On the VM (`vm/report_error/main.gno`, mint 5 to alice then Transfer 5), good
code passes and the twin fails, because the twin moves the money and then
reports an error:

    good: ok  	. 	0.43s
    --- FAIL: TestTransferReportsSuccess (0.00s)
    Transfer(alice,bob,5) moved the money but returned invalid address: alice=0 bob=5
    failed: "TestTransferReportsSuccess"
    FAIL    . 	0.42s

**`broken_transfer_from_moves.gno` -- TransferFrom moves one token too few.**
`led.Transfer(owner, to, amount)` became `led.Transfer(owner, to, amount-1)`,
so a nil result leaves `owner` and `to` one token off. The prover fails the
page's move clause:

    docs/golden/grc20/broken_transfer_from_moves.gno: in PrivateLedger_TransferFrom: [0] Postcondition of PrivateLedger_TransferFrom might not hold. Assertion res0 == null ==> amount >= 0 && (bal(led.PrivateLedger_balances, owner) == old(bal(led.PrivateLedger_balances, owner)) - amount && bal(led.PrivateLedger_balances, to) == old(bal(led.PrivateLedger_balances, to)) + amount) might not hold. (broken_transfer_from_moves.vpr@792.12--792.230)

On the VM (`vm/transfer_from/main.gno`, mint 5 to alice, approve 5, transfer
3), good code passes and the twin fails the balance test:

    --- FAIL: TestTransferFromMovesAmount (0.00s)

**`broken_transfer_from_spends.gno` -- TransferFrom spends one token too
much.** `led.SpendAllowance(owner, spender, amount)` became
`led.SpendAllowance(owner, spender, amount+1)`. The prover fails the spend
clause:

    docs/golden/grc20/broken_transfer_from_spends.gno: in PrivateLedger_TransferFrom: [0] Postcondition of PrivateLedger_TransferFrom might not hold. Assertion res0 == null ==> bal(led.PrivateLedger_allowances, allowanceKey(owner, spender)) == old(bal(led.PrivateLedger_allowances, allowanceKey(owner, spender))) - amount might not hold. (broken_transfer_from_spends.vpr@793.12--793.173)

On the VM the twin fails the allowance test:

    --- FAIL: TestTransferFromSpendsAllowance (0.00s)

**`broken_transfer_from_other_allowance.gno` -- TransferFrom touches a second
allowance.** A line is added after `SpendAllowance`:
`led.allowances.Set(allowanceKey(to, spender), int64(1))`. The prover fails the
frame that says no other allowance changes:

    docs/golden/grc20/broken_transfer_from_other_allowance.gno: in PrivateLedger_TransferFrom: [0] Postcondition of PrivateLedger_TransferFrom might not hold. Assertion (forall k: Seq[Int] :: { bal(led.PrivateLedger_allowances, k) } k != allowanceKey(owner, spender) ==> bal(led.PrivateLedger_allowances, k) == old(bal(led.PrivateLedger_allowances, k))) might not hold. (broken_transfer_from_other_allowance.vpr@795.12--795.194)

On the VM the twin fails the untouched-allowance test:

    --- FAIL: TestTransferFromTouchesNothingElse (0.00s)

**`broken_transfer_from_other_balance.gno` -- TransferFrom changes the
ledger's total.** A line is added after `Transfer`: `led.balances.Set("gr", int64(1))`.
That write need not keep the tree's total, so it breaks the invariant the
balance postcondition rests on; the prover reports it on the move assertion,
not on the frame, and on the VM it breaks the ledger's total:

    docs/golden/grc20/broken_transfer_from_other_balance.gno: in PrivateLedger_TransferFrom: [0] Postcondition of PrivateLedger_TransferFrom might not hold. Assertion res0 == null ==> amount >= 0 && (bal(led.PrivateLedger_balances, owner) == old(bal(led.PrivateLedger_balances, owner)) - amount && bal(led.PrivateLedger_balances, to) == old(bal(led.PrivateLedger_balances, to)) + amount) might not hold. (broken_transfer_from_other_balance.vpr@792.12--792.230)

    --- FAIL: TestTransferFromTouchesNothingElse (0.00s)

**`broken_transfer_from_frame.gno` -- TransferFrom moves value between two
third balances, keeping the total.** After `Transfer`, when neither `owner`
nor `to` is `gr` or `gs`, `gr` holds at least one unit and `gs` is absent, it
takes one unit from `gr` and gives one to `gs`. The total, the move and the
spend are unchanged, so the only claim it breaks is the balance frame:

    docs/golden/grc20/broken_transfer_from_frame.gno: in PrivateLedger_TransferFrom: [0] Postcondition of PrivateLedger_TransferFrom might not hold. Assertion (forall k: Seq[Int] :: { bal(led.PrivateLedger_balances, k) } k != owner && k != to ==> bal(led.PrivateLedger_balances, k) == old(bal(led.PrivateLedger_balances, k))) might not hold. (broken_transfer_from_frame.vpr@794.12--794.176)

Deleting the frame clause from `grc20.gno` makes this twin verify, while
`broken_transfer_from_other_balance.gno` still fails. The VM program cannot
reach the guarded write (`gr` and `gs` are not valid test addresses), so the
prover alone pins this twin.

**`broken_panicking_transfer.gno` -- Transfer always panics.**
`if amount >= 0 { panic("always") }` is added at the top of `Transfer`, so a
call with valid inputs never returns. Without `// @ nopanic` the tool accepted
this (a call that never returns satisfies every "if it returns" contract);
with it the prover fails at the panic:

    docs/golden/grc20/broken_panicking_transfer.gno: in PrivateLedger_Transfer: [0] Assert might fail. Assertion false might not hold. (broken_panicking_transfer.vpr@606.12--606.17)
        generated: assert false // nopanic: panic

On the VM (`vm/panicking/main.gno`, which calls every exported method on
good, failing and overflowing inputs), good code passes and the twin panics:

    ok      . 	0.62s
    panic: always
    --- FAIL: TestEveryMethodReturns (0.01s)

## Reproduce

The prover is one run at a time; `run.sh`'s `acquire`/`release` does the lock.
Set `<z3dir>` to a directory holding `z3` (the runs below used
`~/.gnoprove/z3/bin`).

```sh
./gnoprove -verify -vacuity -z3 <z3dir> docs/golden/grc20/grc20.gno
./gnoprove -verify -vacuity -z3 <z3dir> docs/golden/grc20/broken_transfer.gno
./gnoprove -verify -vacuity -z3 <z3dir> docs/golden/grc20/broken_mint.gno
./gnoprove -verify -vacuity -z3 <z3dir> docs/golden/grc20/broken_transfer_reports_error.gno
./gnoprove -verify -vacuity -z3 <z3dir> docs/golden/grc20/broken_transfer_from_moves.gno
./gnoprove -verify -vacuity -z3 <z3dir> docs/golden/grc20/broken_transfer_from_spends.gno
./gnoprove -verify -vacuity -z3 <z3dir> docs/golden/grc20/broken_transfer_from_other_allowance.gno
./gnoprove -verify -vacuity -z3 <z3dir> docs/golden/grc20/broken_transfer_from_other_balance.gno
./gnoprove -verify -vacuity -z3 <z3dir> docs/golden/grc20/broken_transfer_from_frame.gno
./gnoprove -verify -vacuity -z3 <z3dir> docs/golden/grc20/broken_panicking_transfer.gno
./gnoprove -verify -vacuity -z3 <z3dir> docs/golden/grc20/notproved_mint_always_error.gno
./gnoprove -verify -vacuity -z3 <z3dir> docs/golden/grc20/notproved_burn_always_error.gno
./gnoprove -verify -vacuity -counterexample -z3 <z3dir> docs/golden/grc20/broken_transfer.gno
./gnoprove -no-cache -cert docs/golden/grc20/certificate.json -pkgpath gno.land/p/nt/grc20/v0 -excerpt -z3 <z3dir> docs/golden/grc20/grc20.gno
./gnoprove -recheck docs/golden/grc20/certificate.json -pkgpath gno.land/p/nt/grc20/v0 -z3 <z3dir> docs/golden/grc20/grc20.gno
```

The VM tests are Gno tests, because `gno run` only resolves packages that are
in the gno tree. Each run is a directory holding the code and one test file;
`gno test` only runs `*_test.gno` names, hence the `main.gno` copies below.

```sh
GNO=/path/to/gno   # a gnolang/gno checkout
BIN=$(mktemp -d)/gnoprove-gno   # go build -C "$GNO" -o "$BIN" ./gnovm/cmd/gno
R=docs/golden/grc20
GR=$(mktemp -d)                 # throwaway directory holding one code file and one test
vm() { rm -rf "$GR" && mkdir -p "$GR" && cp "$1" "$GR/grc20.gno" && cp "$2" "$GR/main_test.gno" &&
  printf 'module = "gno.land/p/gnoprove/golden/gr"\n\ngno = "0.9"\n' > "$GR/gnomod.toml" &&
  (cd "$GR" && GNOROOT=$GNO "$BIN" test .); }
vm $R/grc20.gno $R/vm/claims_test.gno
vm $R/grc20.gno $R/vm/transfer/main.gno
vm $R/broken_transfer.gno $R/vm/transfer/main.gno
vm $R/grc20.gno $R/vm/mint/main.gno
vm $R/broken_mint.gno $R/vm/mint/main.gno
vm $R/grc20.gno $R/vm/report_error/main.gno
vm $R/broken_transfer_reports_error.gno $R/vm/report_error/main.gno
vm $R/grc20.gno $R/vm/transfer_from/main.gno
vm $R/broken_transfer_from_moves.gno $R/vm/transfer_from/main.gno
vm $R/broken_transfer_from_spends.gno $R/vm/transfer_from/main.gno
vm $R/broken_transfer_from_other_allowance.gno $R/vm/transfer_from/main.gno
vm $R/broken_transfer_from_other_balance.gno $R/vm/transfer_from/main.gno
vm $R/grc20.gno $R/vm/panicking/main.gno
vm $R/broken_panicking_transfer.gno $R/vm/panicking/main.gno
vm $R/grc20.gno $R/vm/oracle_test.gno
```

## Tool

```
gnoprove 0.0.0-dev
image ghcr.io/viperproject/gobra@sha256:866c80ba6435841e106896f414a4a38cda71e4bb85de25e9bd00bc2d718843f4
carbon sha256:89ee98b4e6eec2038a11b79f623702288a57335dd3619b795242c8a4b24d87d3
z3 5.3.3
```
