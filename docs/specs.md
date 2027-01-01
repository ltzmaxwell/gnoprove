# gnoprove: writing specifications

Back to [README.md](../README.md).

This page is the tour. [docs/language.md](language.md) is the reference: the
clause grammar, the ghost expression language, every shipped module, and every
refusal the translator can print.

## Writing specifications

Clauses are `// @` comments above a declaration. They are *Gno*: field names
are the Gno ones, `nil` is `nil`, and nothing names the translator's
encoding. Almost every clause in the proved corpus is one of ten shapes, and
each shape has a readable form. Each readable form is shorthand for a lower-level
clause, so the Viper is the same whichever form is written:
`testdata/real`, `examples` and `replay` are written in it and their `.vpr`
did not change by a byte. The clause each form stands for is in the
[appendix](#appendix-the-old-form-proof-steps-and-raw).

## The ten shapes

### 1. What it may touch

`owns(e)` is the whole of a location, `reads(e)` half of it (a read share),
`reads(e, q)` a share `q`; `ownsAll(s)` / `readsAll(s)` cover a slice header
and every element. All four accept multiple comma-separated locations
(`owns(a, b)`, `reads(a, b, 1/4)`), and `owns(*p)` / `reads(*p, q)` on a
pointer to a locally declared struct frame every direct field of `*p` at once.
A location is a field, a pointer cell, a `*struct`, a slice, or a predicate.
[corpus/gno.land/p/nt/ownable/v0/ownable.gno](../corpus/gno.land/p/nt/ownable/v0/ownable.gno):27:

```go
// @ requires reads(o.owner)
// @ ensures  reads(o.owner) && result == (addr == o.owner)
func (o *Ownable) OwnedBy(addr address) bool {
```

A lone pointer the author gives no permission is **inferred**: a field the body
writes is `owns`, one it only reads is `reads` (see "Inferred permissions" in
[language.md](language.md#expressions)). Each inferred clause is printed under
PREMISES as `inferred ownership: ...`, because the caller owes it. The certified
excerpts still write their permissions out, so their premises stay exactly what
the certificates record.

An entry's `requires` is assumed, not checked, so one that could name no state
is refused at translation rather than proved vacuous: one location granted more
than whole (`owns(ga.n) && reads(ga.n)`, three `reads`, `reads(ga.n, 2/1)`,
`reads(P(ga), 2/1)` scaling P's body, `owns(ga.n) && reads(ga.n, wildcard)`, or `owns(P(ga, ga))`
whose body owns both; two `reads` make one whole and pass);
one field owned through a pointer parameter and through a package variable
(a caller may pass the variable's object); and one field owned through two
package pointer, map, slice or interface variables unless each only ever holds
a fresh `&T{}`, `new(T)`, literal or `make` (testdata/c7/globalias_*).
A function with a package variable in its frame already owns that variable's
map or slice: writing `owns(m)` for it as well is the duplicate case.

In realm code (a file with a `// PKGPATH:` line or a gnomod.toml naming a `/r/`
path) every write to an object is checked against the object's stamp, as the VM
checks it (`cannot directly modify readonly tainted object`). An object the
realm allocated, an own package variable and a value of the realm's own struct
types pass; a `/p/`-typed or unnamed pointer an entry receives and writes through
owes `owned(p)`, the realm's ownership of it (gnoprove-realms.md §1). An unexported
helper's is inferred and asserted at every call (docs/language.md, inferred owned clauses).
[testdata/realms/owned/v.gno](../testdata/realms/owned/v.gno):9:

```go
// @ requires owned(r)
func SetBps(cur realm, r *royalty.RoyaltyInfo, bps int64) {
```

### 2. What it returns

`result` is the result; with several, `result`, `result2`, … in order.
[corpus/gno.land/p/nt/seqid/v0/seqid.gno](../corpus/gno.land/p/nt/seqid/v0/seqid.gno):29:

```go
// @ requires owns(i)
// @ ensures  owns(i)
// @ ensures  old(*i) == maxID ==> !result2 && unchanged(*i)
// @ ensures  old(*i) != maxID ==> result2 && *i == old(*i) + 1 && result == *i
func (i *ID) TryNext() (ID, bool) {
```

### 3. What changed

`old(e)` is `e` on entry; `unchanged(a, b)` says both kept their value. `old`
goes back to what memory held, so it says nothing about a variable: inside a
body, `old(n)` of a local or a parameter the body assigns is refused. Keep the
first value in a variable of its own.
[examples/checkpoint_votes.gno](../examples/checkpoint_votes.gno):74 and
[corpus/gno.land/p/nt/ownable/v0/ownable.gno](../corpus/gno.land/p/nt/ownable/v0/ownable.gno):54:

```go
// @ ensures  total(v.balances) == old(total(v.balances)) - old(balance(v.balances, account)) + amount
// @ ensures  result != nil ==> unchanged(o.owner)
```

### 4. What must hold

A plain fact: a guard, a bound, a nil check, membership. `MaxInt64` and
`MinInt64` are the int64 bounds; `held(t, k)` and `object(t, k)` ask an objects
tree whether it holds `k` and what. [examples/checkpoint_votes.gno](../examples/checkpoint_votes.gno):103
and [corpus/gno.land/r/demo/defi/atomicswap/atomicswap.gno](../corpus/gno.land/r/demo/defi/atomicswap/atomicswap.gno):120:

```go
// @ requires balance(v.balances, from) <= MaxInt64
// @ ensures held(swaps, strconv.Itoa(id)) && result == object(swaps, strconv.Itoa(id))
```

### 5. Every object in a tree

`for each s in t: P` over a package tree of `*T` objects (`use "avl/objects"
T`); `for each key k in t: P` over the keys it holds.
[corpus/gno.land/r/demo/defi/atomicswap/atomicswap.gno](../corpus/gno.land/r/demo/defi/atomicswap/atomicswap.gno):36:

```go
// @ invariant for each swap in swaps: !(swap.claimed && swap.refunded)
```

A `*bptree.BPTree` under `use "bptree/map"` reads the same way, its element nil
where the tree holds nothing, so `where old(x) != nil` keeps every key held on entry.
[corpus/gno.land/r/sys/users/store.gno](../corpus/gno.land/r/sys/users/store.gno):19 and :117:

```go
// @ invariant for each a, x in addressStore where x != nil: bkeyOf(addressStore, x) == a
// @ ensures for each n, x in nameStore where old(x) != nil: x == old(x)
```

### 6. Every balance in a ledger

`for each b in t: P` over an `avl/ledger` tree, `for each k, b in t where W: P`
to name the key and skip some; `balance(t, k)` is one balance and `total(t)`
their sum (never "supply": a token's `totalSupply` is its own field).
[corpus/gno.land/p/nt/grc20/v0/ledger.gno](../corpus/gno.land/p/nt/grc20/v0/ledger.gno):45 and
[examples/checkpoint_votes.gno](../examples/checkpoint_votes.gno):73:

```go
// @ invariant PrivateLedger: for each b in led.balances: b <= led.totalSupply
// @ ensures  for each k, b in v.balances where k != account: b == old(b)
```

### 7. Every element of a slice or array

`for each k, x in s: P` over a slice's contents (`old(x)` is the element on
entry) or an array's elements. [testdata/sugar.gno](../testdata/sugar.gno):247,
copied from `testdata/ghost.gno`:85:

```go
// @ ensures for each k, x in s where k != i:
// @ x == old(x)
func Put(s []int, i int, v int) {
```

A `for each` whose body is another is one quantifier over both keys: the
roles a container holds are distinct objects.
[corpus/gno.land/p/nt/accesscontrol/v0/accesscontrol.gno](../corpus/gno.land/p/nt/accesscontrol/v0/accesscontrol.gno):79:

```go
// @ requires for each i, x in rs.Roles: for each j, y in rs.Roles where i < j: x != y
```

A map has no `for each`: it is refused by name, and `forall k K :: {...}
has(m, k) ==> ...` is the clause to write.

### 8. A loop invariant

`// @ invariant` above a `for` holds on entry and after every turn.
[testdata/loops.gno](../testdata/loops.gno):11:

```go
	// @ invariant 0 <= i && i <= n + 1
	// @ invariant res == (i - 1) * i / 2
	for i := 1; i <= n; i++ {
```

### 9. A type or realm invariant

At the margin, `invariant T: P` is owed by every exported method on a `*T`;
with no type, `invariant P` is a realm invariant owed by every exported entry,
and by `init` (synthesized if absent) once the initializers have run. A predicate
conjunct nothing folds there, such as `owns(Bank())`, is a genesis premise.
Give the package's directory, not one file: any other file with code in it may
break the invariant, so it is refused while one is missing. Nothing calls
`init`, so a `requires` on it is refused unless it only asks for `owns` or
`reads`, which is then a premise.
[corpus/gno.land/p/nt/grc20/v0/ledger.gno](../corpus/gno.land/p/nt/grc20/v0/ledger.gno):44:

```go
// @ invariant PrivateLedger: led.totalSupply == total(led.balances)
```

### 10. A callback

`cb is C` binds a callback parameter to a contract `C` declared in a `/*@ … @*/`
block; `// @ slot C` does the same for a function-typed field or package variable
(on a parameter or a result it is refused). The block holds declarations only: a
function's own `requires` and `ensures` go in `// @` lines above it.
[corpus/gno.land/p/nt/avl/v0/avl_iterate.gno](../corpus/gno.land/p/nt/avl/v0/avl_iterate.gno):65:

```go
// @ requires cb is IterCb
// @ requires owns(tree.node) && reads(tree.node.key) && reads(tree.node.value)
// @ ensures  owns(tree.node)
func (tree *Tree) Iterate(start, end string, cb IterCbFn) bool {
```

The promise says less than the requirement: a callback may remove the last key,
so afterwards `tree.node` can be `nil`, and `tree.node.key` is not promised.

A callback's footprint is declared once and bound to a parameter:

```go
/*@
contract Visitor(n *Node) bool
  requires reads(Mem(n))
  ensures  reads(Mem(n))
@*/

// @ requires cb is Visitor
// @ requires reads(Mem(node))
// @ ensures  reads(Mem(node))
func visit(node *Node, cb func(*Node) bool) bool {
	return cb(node)
}
```

Hand the caller less than the contract asks for and the call is rejected,
so the footprint really is transferred rather than decorative. A function
literal passed to a bound parameter is checked against the contract, so what
`Visitor_call` assumes of every callback is proved at each supply site; a
literal, a package function, a method value, or a parameter or slot already
bound to the same contract may be supplied.

- A package function `g` supplied where `C` is required (directly or via `h := g`) owes
  `fit_C_g`: C's clauses around a call to `g`, or `g`'s inlined body when it states none.
- A method value `x.M` owes `fit_C_T_M(self, …)`; `self` in C's clauses names the receiver, whose
  clauses (requires = ensures) the value's env carries. A contract naming `self` takes only a method value.
- `// @ slot C` on an unexported function-typed field or package-level variable makes it a slot: each
  store owes its fit, a call goes to `C_call` (nil fails), `acc` on it carries its env, and a call through a
  package-level slot may re-enter. An unmarked one refuses a function stored into it, by name.
- A function or method value that **escapes** -- to an imported or uncontracted callee, a map, a
  result -- needs no annotation: it is proved as an exported entry is, assuming and owing the
  package invariant and the type invariants of its `*T` slots. In exchange every call that may
  re-enter (an interface, a function value, a slot, a defer, an import handed one of these values)
  asserts those invariants before the call and assumes them after, so breaking one across a
  handler fails there, naming the method (`testdata/escape.gno`, `bad.gno`'s `escapeBetweenWrong`).
  Once a value escapes into an imported package, every call into it re-enters (`escapeStaticWrong`).
  One made an interface makes every imported call re-enter, except an assumed library call whose
  arguments carry no function, interface or method of ours (`TestAssumedLibraryCallIsInert`).
  There, a helper touching a global the invariant names keeps the invariant, and an entry that
  reaches none of them and no dynamic call carries none (`TestInvFreeEntries`). An uncontracted
  `func(cur realm)` literal runs only through `cross`: it is an entry, holding the invariant's
  cells whole and owing the invariant on exit (`testdata/crosslit_bad.gno`).
  An unexported function, or an uncontracted literal, with such a call assumes the package invariant
  (a literal at a read share) and its callers establish it (`escapeClosureWrong`).
  Once one escapes, `init` owes the invariant at its exit, and an escape inside `init` or a
  package-level initializer's call is refused by name.

A function that may panic only for some inputs states which with
`// @ nopanic if C`: for `func Div(a, b int) int` with `// @ nopanic if b != 0`
the tool proves Div returns whenever b != 0, while its `ensures` must hold on
every return whatever b. The certificate lists `Div if b != 0`, never `Div`
alone; see language.md for what C may say.

## The specification library

A predicate is written once and used by every package that needs it. The
shipped modules are pulled in by name; `gnoprove -speclist` lists them.

```gno
// @ use "avl/ledger"
```

| Module | What it gives you |
|---|---|
| `avl/ledger` | an `avl.Tree` as a balance sheet: `Tree(t)`, `bal(t, key)` and `sum(t)` (`balance` and `total` in a clause), `keyCount(t)`, `keyRank(t, key)`, contracts for `Get`, `Set` and `Remove`, and the four walks. Assumed and run on the VM by `oracle/avl`: `bal(t, k) <= sum(t)`, and `bal(t, a) + bal(t, b) <= sum(t)` for `a != b`, so a transfer between two accounts cannot overflow. The tree stays opaque, so this proves the CLIENT and takes `p/nt/avl` on trust |
| `avl/objects` | a tree of `*T` objects: `TreeOf_T(t)`, `has`, `obj`, `keyOf`, `size`, `treeRank`, `Set`/`Get`/`Remove`/`Has`/`Size`, and the four walks with an `ObjectsIterCb` callback contract. `T` may be another package's type (`use "avl/objects" grc20.Token`): it is held opaque, so `Mem` carries nothing for it, a method call through it is a fresh unknown, and a claim about its fields is uninterpreted and fails |
| `avl/map` | `use "avl/map" S`: every `avl.Tree` field of the package's struct `S` is a map of any values, `MapTree(t)`, `stored(t, key)` (nil when absent) and `countOf(t, v)`, the keys holding a value `==` to `v`; contracts for `Get`, `Set`, `Remove`, `Has`, `Size`. Other trees keep avl/ledger or avl/objects; `oracle/avl_map` runs every contract on the VM |
| `grc20/ledger` | a `p/nt/grc20` ledger seen from a client: `Ledger(l)`, `gbal(l, a)`, `gsupply(l)`, and contracts for `Token.BalanceOf`, `Token.TotalSupply`, `PrivateLedger.Mint` and `PrivateLedger.Burn`. The ledger stays opaque (its fields are not modelled); `oracle/grc20` runs every contract on the VM |
| `grc20/token` | a `p/nt/grc20` token's `tokName(t)` and `tokSymbol(t)`, and `NewToken`'s contract: they are the name and symbol given, and the token's fields are readable by anyone (`wildcard`: `p/nt/grc20` never writes them after `NewToken`); `oracle/grc20` runs it on the VM |
| `chain/banker` | the bank as a realm sees it: `Bank()`, the ghost ledger `coinbal(addr, denom)` and `coinTotal(denom)`, the banker's `btype`/`bpkgaddr`/`bpkgpath`, and the two denom rules `validIssueDenom`/`validDenom`; `NewBanker` needs the current realm and carries its minting realm, `SendCoins` needs the banker's own realm and moves the ledger by the amount, `IssueCoin`/`RemoveCoin` move a realm-issue denom, `GetCoin`/`GetCoins`/`TotalCoin` are pure reads, and `OriginSend`'s ugnot is the message's; `oracle/banker` runs each on the VM |
| `blog/post` | what a proof of `r/gnoland/blog` takes on trust: `p/gnoland/blog`'s `Blog.NewPost` refuses an empty slug, title or body, and the realm's `checkErr` panics on an error; `oracle/blog` runs both on the VM, `checkErr` from a verbatim `util.gno` |
| `gov/dao` | r/gov/dao's allowlist from a client realm: `dao.InAllowedDAOs` saying yes means that the list was empty then (`allowedDAOsEmpty()`) or held `pkg` (`allowedDAO(pkg)`); the list changes, so a no says nothing; `oracle/govdao` runs it on the VM in both states |
| `bptree/map` | a package-level `*bptree.BPTree` as a map: `BTree(t)`, `bstored(t, key)` (nil when absent), `bkeyOf(t, v)` (the key `v` was last stored under, which says records are distinct), `NewBPTree32` (a fresh tree: its `fanout` is the caller's) and `Get`/`Set`/`Remove`/`Has`/`Size`; `for each k, x in t` ranges over it. `oracle/bptree_map` runs every contract |
| `addrset/set` | an `addrset.Set` (p/moul or p/nt): `ASet(s)`, `amember(s, a)`, `asize(s)`, and `Add`/`Remove`/`Has`/`Size`, each address held once; a zero `Set{}` global is a genesis premise its oracle tests (`oracle/addrset_set`) |
| `commondao/council` | a p/nt/commondao DAO from its realm: `ID()`, and `Council()`, a view of the DAO's own council set whose `Has` is `amember`; `oracle/commondao` runs it against UpdateCouncil |
| `std/calls` | stdlib calls that call nothing back (`strings.Builder`, `Regexp.MatchString`, `chain.Emit`, `runtime.ChainHeight`/`ChainID`, a realm's `String`): with a contract they are library calls, so a value made an interface does not make them doors back in |
| `avl/node` | the recursive `Mem(n)` and its accessors `H`, `S`, `maxH`, `TreeMem`. For proving `p/nt/avl` itself, which is what closes the trust `avl/ledger` extends |
| `std/address` | `IsValid`, and that an address is its own string |
| `std/overflow` | `p/nt/overflow`'s checked helpers as exact arithmetic |

A stub may carry one more line, `nopanic` or `nopanic if C`, that says when
the call cannot panic; `C` may name only the receiver and the parameters. The
tool checks `C` at every call from a nopanic function, and each shipped flag
has an `oracle/` row that runs it on the VM. Only the library may flag a stub:
the line on an `assume func` in your own file is refused, as is a flag on a
stub that takes a callback. Shipped flags cover `avl.NewTree`, `(*avl.Tree).{Get,Has,Size,Set,Remove}` (`if t != nil`), `overflow.{Add64p,Sub64p}` (exact no-overflow bounds), and `address.{IsValid,String}` — see [language.md](language.md#modules) for the full generated module list.

`std/realm`'s `Previous()` (and `callerOf`) is the last realm crossed INTO, not the realm whose
code calls: a proxy realm's code that does not cross runs under its caller's frame, so there it
names the proxy's caller (915 replay hops, e.g. `router/v1` code under `router`'s frame).

A module uses another with the same clause, and a module is declared once
however many files ask for it. `-speclib <dir>` points at a directory of
your own `.spec` files, searched first, so a project can add modules or
replace a shipped one.

A module is text in exactly the ghost language of a `/*@ … @*/` block:
moving a declaration into the library is a cut and a paste, and
[speclib/](../speclib/) is readable without knowing anything else.

**One trap worth naming.** A predicate is keyed on a reference, so the
caller must keep a share of the field that holds it:

```gno
// Balance and setBalance each want reads(v.balances, 1/4). A caller holding
// exactly 1/4 has none left during the call, Viper loses its frame on the
// field, and the Tree it gets back may be keyed on some other reference.
// @ requires reads(v.balances) && owns(Tree(v.balances))
```

## A worked example on real code

[corpus/gno.land/p/nt/grc20/v0/ledger.gno](../corpus/gno.land/p/nt/grc20/v0/ledger.gno) proves the
ledger invariant of `p/nt/grc20`: **total supply equals the sum of every
balance**, and `Transfer`, `Mint` and `Burn` each preserve it. Every code
line is copied unchanged from upstream; only `// @` lines were added.

```
conditional 10 functions (outside the tested range: objects of another package, ...)
```

Each method also says what it does, in the shapes above. `Transfer` moves
exactly `amount` and touches no other balance; `SpendAllowance` never spends
more than the allowance; `Approve` sets it to the value given:

```go
// @ ensures  result == nil ==> amount >= 0 && old(balance(led.balances, from)) >= amount &&
// @ balance(led.balances, from) == old(balance(led.balances, from)) - amount &&
// @ balance(led.balances, to) == old(balance(led.balances, to)) + amount
// @ ensures  for each k, b in led.balances where k != from && k != to: b == old(b)
// @ ensures  total(led.balances) == old(total(led.balances))
func (led *PrivateLedger) Transfer(from, to address, amount int64) error {
```

`testdata/bad.gno` drops the one step each property rests on (`grc20SupplyWrong`,
`grc20NegativeWrong`, `grc20TransferWrong`, `grc20AllowanceWrong`,
`grc20ApproveWrong`), and each fails on its own postcondition.

An NFT ledger is a map, not a balance sheet: [corpus/gno.land/p/nt/grc721/v0/ledger.gno](../corpus/gno.land/p/nt/grc721/v0/ledger.gno)
proves `p/nt/grc721` over `use "avl/map" PrivateLedger`. A token id has one owner,
and an address's balance is the number of ids it owns, absent at zero:

```go
// @ invariant PrivateLedger: for each k, b in led.balances: countOf(led.owners, any(address(k))) > 0 ==> b == any(int64(countOf(led.owners, any(address(k)))))
```

`TransferFrom` succeeds only for the owner, the approved address or an approved
operator. The `ext.OnTransfer` hooks run after the trees are written, may re-enter, and
are RE-ENTERED in the certificate: after one, only the invariants are known, so
"afterwards the new owner holds it" is proved for a ledger with no extension registered
(an extension whose `OnTransfer` burns the token makes it false on the VM):

```go
// @ ensures  result == nil && old(len(led.extensions)) == 0 ==> stored(led.owners, string(tid)) == any(to) && stored(led.tokenApprovals, string(tid)) == nil
```

The proof has teeth. Delete the self-transfer guard from `Transfer` --

```go
if from == to {
    return ErrCannotTransferToSelf
}
```

-- and the total-supply postcondition fails, because `Set(to, …)` followed
by `Set(from, …)` with `from == to` keeps only the second write and destroys
`amount` tokens. No test in the package covers that; the invariant does.

It also turns a comment into a checked claim. `TransferFrom` spends the
allowance before moving the tokens, and says why that is safe:

```go
// The check above guarantees that Transfer will succeed, ensuring
// atomicity for the subsequent operations.
```

If `Transfer` could still fail, the allowance would be gone and the tokens
would not have moved. `Transfer` now states when it cannot fail, and
`TransferFrom` asserts that those conditions hold where it matters:

```go
// @ assert owner.IsValid() && to.IsValid() && owner != to && amount >= 0
// @ assert balance(led.balances, owner) >= amount
if err := led.Transfer(owner, to, amount); err != nil {
```

Delete the `balanceOf(owner) < amount` pre-check and exactly the second
assert fails. That `SpendAllowance` cannot disturb the balances is not
assumed anywhere — it is never given permission to them, so separation
logic supplies it.

What the proof rests on is written down, in Gno, and named in the output:

```go
/*@
assume func (t *avl.Tree) Set(key string, value any) bool
  ensures  balance(t, key) == old(value.(int64))
  ensures  for each k, b in t where k != key: b == old(b)
  ensures  total(t) == old(total(t)) - old(balance(t, key)) + old(value.(int64))

assume func overflow.Add64p(a int64, b int64) int64
  ensures result == a + b
@*/
```

That `assume func` is the shape of the gap, and it has narrowed. `avl`'s
own `Tree.Set` and `Tree.Get` are verified now -- see `avl_read.gno` --
so what the GRC20 proof assumes about them is a *contract about a
verified function* rather than about nothing. The two are not yet joined
up: the GRC20 proof still states the ledger-level postconditions
(`balance`, `total`) as assumptions, because connecting them to the AVL proof
needs the tree's contents related to the ledger's, which is the next
piece of work rather than a line to delete.

`Tree.Remove` is still abstracted outright. The overflow-checked helpers
are modelled as exact arithmetic -- true on every path that returns,
since they panic instead of wrapping, but the panic itself is not
checked. The tool lists every assumption on each run.

[corpus/gno.land/p/onbloc/uint256/v0/uint256_cmp.gno](../corpus/gno.land/p/onbloc/uint256/v0/uint256_cmp.gno) proves the
comparison layer of `p/onbloc/uint256`. Every code line is copied unchanged
from upstream; only `// @` lines were added.

What is proved is that `Gt`, `Lte` and `Neq` agree with `Lt` and `Eq` — that
`Gt(z,x)` really is `Lt(x,z)`, that `Lte` really is `Lt or Eq`. A swapped
argument or a dropped disjunct in any of them fails.

What is **not** proved is `Lt` itself. Its body subtracts with borrow through
`bits.Sub64` and depends on 64-bit wraparound, which this encoding does not
model. So `Lt` keeps its contract and gnoprove says so:

```
ASSUMED (body not translated, contract taken on trust): Uint_Lt
verified 4 of 5 functions (1 not translated, so not covered)
```

That is the point of the output format. A verifier that printed a bare
`verified` here would be claiming four times more than it had earned. The
same applies to the whole file: if its specifications fail to translate,
every function is dropped and there is nothing left to fail — which is why
the count, not the word, is the result.

### What survives a call out

The claim, stated so it can be argued with:

> **An invariant of a package holds across a call that leaves it, when
> the callee is statically known.** Not because the callee was checked,
> and not because anyone promised it behaves — because Gno forbids
> import cycles, so a package this one calls into cannot name anything
> here and has no way back in to change the state the invariant is
> about.

That is a theorem about the language, not a property of the callee, and
it is what `grc20/ledger.gno` rests on: the ledger invariant survives
`avl.Tree.Set` because `p/nt/avl` cannot call `p/nt/grc20`.

The claim fails exactly where the callee stops being statically known.
An interface value holds whatever realm registered it, and that realm
*can* call an exported function here. gnoprove does not assume
otherwise — see [what it does not promise](details.md#what-it-does-not-promise)
for what the model does instead.

### A second package, from the same library

[examples/checkpoint_votes.gno](../examples/checkpoint_votes.gno) is 60
verbatim lines of `p/nt/checkpoint`, proved from `avl/ledger` and nothing
else — the specification of `avl.Tree` is one `use` line. It proves that
**`Transfer` never creates or destroys value**: the total over every
balance is the same afterwards, on every path including the three error
returns.

```
no vacuity found: 11 contracts, none contradicts itself as far as the prover sees
no vacuity found: 6 bodies, each can be run to the end as far as the prover sees
conditional 4 functions (outside the tested range: code whose types are not all known)
```

The delegation side is assumed, and the contracts assuming it name no
permission over `Tree(v.balances)`. Viper concludes from that alone that it
cannot touch the balance sheet; nothing says so.

### A realm invariant over the bank

[corpus/gno.land/r/gnoland/wugnot/wugnot.gno](../corpus/gno.land/r/gnoland/wugnot/wugnot.gno) is the whole of
`r/gnoland/wugnot`, and its invariant says the token is backed: **the supply is
at most the ugnot the realm holds**. Not equal: anyone may send ugnot to it.

```go
// @ invariant Tok(Token, adm) && owns(Bank()) && wsupply(Token, adm) <= ugnot(vault())
```

`Withdraw` keeps it because `chain/banker`'s `SendCoins` takes out exactly the
amount it burns (`ensures callerOf(cur) != vault() ==> ugnot(vault()) ==
old(ugnot(vault())) - amount`). `Deposit` rests on a premise the certificate
names: the ugnot the message sent reached the realm after the invariant last held.

Between two messages others act. Anyone may send the realm coins, and the block,
the caller and the coins sent all change, so an invariant may only say that the
realm holds **at least** some amount, and may not mention the rest. If the
realm hands out its banker or its live `cur`, others may spend its coins too,
and then no lower bound is accepted either.

## Appendix: the old form, proof steps and raw

Each readable form is replaced by the clause on the right before translation,
in `// @` lines and `/*@ … @*/` blocks alike; the right column is still accepted
as written, and it is what the generated Viper and the shipped modules spell.

| readable | the clause it stands for |
|---|---|
| `owns(e)`, `reads(e)`, `reads(e, q)`, `ownsAll(s)`, `readsAll(s, q)` | `acc(e)`, `acc(e, 1/2)`, `acc(e, q)`, `accAll(s)`, `accAll(s, q)` |
| `owns(a, b)`, `reads(a, b, q)` | `acc(a) && acc(b)`, `acc(a, q) && acc(b, q)` (likewise `ownsAll`/`readsAll`) |
| `owns(*p)`, `reads(*p, q)` (`p *Struct`) | `acc(p.f1) && acc(p.f2) && ...` over every declared field of `*p` |
| (nothing, for a lone pointer in a function with a contract) | `acc(p.f)` for a field written, `acc(p.f, 1/2)` for one read |
| `result`, `result2`, … | `res0`, `res1`, … |
| `unchanged(a, b)` | `(a) == old(a) && (b) == old(b)`; for a slice, or what may hold one, it is refused: write `unchanged(view(s))`, since `s == old(s)` only says it is the same slice; a float is compared with `same`, so an unchanged NaN counts as unchanged |
| `MaxInt64`, `MinInt64` | `9223372036854775807`, `-9223372036854775808` |
| `held(t, k)`, `object(t, k)`, `balance(t, k)`, `total(t)` | `has(t, k)`, `obj(t, k)`, `bal(t, k)`, `sum(t)` |
| `for each s in t: P` (objects) | `forall k string :: {obj(t, k)} has(t, k) ==> P[obj(t, k)/s]` |
| `for each key k in t: P` | `forall k string :: {has(t, k)} has(t, k) ==> P` |
| `for each k, b in t where W: P` (ledger; no `where`, no guard) | `forall k string :: {bal(t, k)} W ==> P[bal(t, k)/b]` |
| `for each k, x in s where W: P` (slice) | `forall k int :: {view(s)[k]} 0 <= k && k < len(view(s)) && W ==> P[view(s)[k]/x]` |
| `for each j, x in a: P` (`a [N]T`) | `forall j int :: {a[j]} 0 <= j && j < N ==> P[a[j]/x]` |

The rest of the expression language is unchanged: `a ==> b`, `forall`/`exists`
with a trigger, `view(s)`, `v.(T)`, `any(v)`, `len`, `ite(c, a, b)`, `unfolding
P in e` ([Expressions](language.md#expressions)). `check-sugar.sh` holds the
corpus to the readable forms; the few lines that stay out are cited with their
reason in `oracle/SUGAR_RAW`.

**Proof steps** are written as they are: `fold P`/`unfold P` open and close a
predicate (`// @ unfold owns(Mem(node))`), `assert` is checked and `assume`
taken on trust, `decreases` is a termination measure, and `use "module"` pulls
in a shipped module. A ghost statement goes before the statement it sits above;
`// @ after <stmt>`, above a `return`, goes after, once the operands have been
read. Both are needed
and the position cannot decide which: `return left.Has(key)` has to fold
afterwards, because folding first takes away what the call needs, and `return
node.rotateRight()` has to fold before, because the call needs the predicate
whole. The two look identical, so the author says which.

Predicates and pure functions go in a `/*@ … @*/` block, and are Gno too. A
predicate with no body stands for state the proof does not look inside; a
pure function with no body is definitional, pinned by its postconditions;
and `assume func` gives an imported function the contract the proof needs
from it, checking nothing:

```go
/*@
predicate Mem(n *Node) {
  owns(n.key) && owns(n.height) && owns(n.size) &&
  (n.height > 0 ==> owns(Mem(n.leftNode)) && owns(Mem(n.rightNode)))
}

pure func S(n *Node) int
  requires reads(Mem(n), wildcard)
  ensures result >= 1
{ unfolding reads(Mem(n), wildcard) in n.size }
@*/
```

**Raw.** Anything the ghost language cannot say yet is written in Viper after
`// @raw`, or in a `/*@raw … @*/` block. That escape hatch is deliberate: a
clause that fails to translate is reported, never silently passed through.

### Across a realm boundary

[corpus/gno.land/p/nt/treasury/v0/treasury.gno](../corpus/gno.land/p/nt/treasury/v0/treasury.gno) is
r/gov/dao's treasury. Its `Send` checks only who called it, so that is all
the proof claims, on a premise the certificate names: the allowlist is not
empty, since `InAllowedDAOs` admits everyone while it is.

```go
// @ ensures allowedDAO(cur.Previous().PkgPath())
func Send(cur realm, payment t.Payment) {
```

```go
	// @raw assume !allowedDAOsEmpty() // allowedDAOs is non-empty: the genesis MsgRun sets it, and UpdateImpl never empties it (proxy.gno)
	if !dao.InAllowedDAOs(caller) {
```

Nothing is said about the payment: the code checks no proposal or amount.
`bad.gno`'s `daoTreasuryStrangerWrong`, `Send` without the check, fails on
its own postcondition.

