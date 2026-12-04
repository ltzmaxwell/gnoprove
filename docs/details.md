# gnoprove in detail

The short intro is in the [README](../README.md).

## Status

gnoprove today translates the `gno.land/p` and `gno.land/r` corpora and the
premise stubs in `gnovm/stdlibs`, and runs two engines over the same generated
Viper: Silicon (the pinned image) and Carbon (the pinned image). Every proof
records a certificate, and the tool is honest about the residue it leaves for
you.

**Cross-package mutation soundness fix landed (2026-11-12 issue resolved).**
Contract-less calls into another package now havoc all reachable heap state
(pointers, slices, maps, structs, and interfaces) or refuse by name when reach
cannot be bounded (`TestOpaque*`, `TestForget*`). Six older certificates still
fail `-recheck` under the stricter sound model and remain unproved until their
foreign calls carry VM-tested contracts and they are re-issued. See
[What it does not promise](#what-it-does-not-promise).

What it covers is measured in [docs/coverage.md](coverage.md), the
Silicon/Carbon agreement table is written by `check-backends.sh` into
[docs/backends.md](backends.md), and the annotated sources are described
in [docs/corpus.md](corpus.md). The numbers in those documents come only
through their checked blocks, never typed by hand.

Proves things about Gno code. You write the specification in Gno, next to the
function it constrains; gnoprove translates both the code and the
specification into [Viper](https://viper.ethz.ch) intermediate verification
language and runs the Silicon verifier over the result, or Carbon with
`-backend carbon`.

Research code: it translates most of the `gno.land/p` corpus and proves
real properties of a handful of packages, and it is honest about the rest
-- see **What it does not promise**, which is the part to read first.

```go
// @ requires acc(a.balance)
// @ ensures  acc(a.balance) && a.balance == old(a.balance) + amount
func (a *Account) Deposit(amount int) {
	a.balance = a.balance + amount
}
```

```
$ gnoprove -verify ./examples/gno.land/p/nt/avl/v0
verified
```

A test checks the inputs you thought of. A proof covers every input the
specification admits — including the frame, the part that says *nothing else
changed*, which no finite set of tests can establish:

```go
// @ ensures  len(view(s)) == len(old(view(s)))
// @ ensures  forall k int :: {view(s)[k]} 0 <= k && k < len(view(s)) && k != i ==>
// @ view(s)[k] == old(view(s))[k]
func Put(s []int, i int, v int) {
	s[i] = v
}
```

`-verify` runs Silicon by default; `-verify -backend carbon` runs Carbon over
the same generated `.vpr` (one translation, two engines). Carbon's image is
pinned by `-image-carbon` (see `docker/carbon/`), and a certificate records a
`backends` entry for every engine that produced its verdict. `-recheck
-backend carbon` cross-checks a certificate against its Silicon record and
fails with both outputs when the claims disagree; `sh check-backends.sh` runs
the whole agreement suite and writes `docs/backends.md`.

Working on the tool itself: [AGENTS.md](../AGENTS.md) has the rules and the
build commands; [docs/design.md](design.md) argues out every design
decision behind them.

## Contents

- [docs/guide.md](guide.md): [Try it on your package](guide.md#try-it-on-your-package),
  [Running it](guide.md#running-it), [Certificates](guide.md#certificates),
  [What needs no annotation at all](guide.md#what-needs-no-annotation-at-all)
- [docs/specs.md](specs.md): [Writing specifications](specs.md#writing-specifications)
  in [ten shapes](specs.md#the-ten-shapes) (`owns`, `result`, `for each`, …; `check-sugar.sh` holds the corpus to them),
  [The specification library](specs.md#the-specification-library),
  [A worked example on real code](specs.md#a-worked-example-on-real-code)
- [docs/language.md](language.md): the reference — [Clauses](language.md#clauses),
  [Expressions](language.md#expressions), [Modules](language.md#modules),
  [Refusals](language.md#refusals)
- [docs/coverage.md](coverage.md): what it covers, the residue, and how the
  translation is tested against the VM
- [docs/backends.md](backends.md): `check-backends.sh`'s table of Silicon
  vs Carbon agreement over the realm fixtures and the certificates
- Here: [What it does not promise](#what-it-does-not-promise),
  [Where it stands](#where-it-stands)

## What it does not promise

Read this part before trusting an answer.

- **A call into another package with no contract havocs reachable state** (the
  2026-11-12 soundness gap is fixed). Previously, the model treated a
  contract-less cross-package call as if it could not mutate data reachable
  from its arguments:

  ```go
  p := &a.T{}
  a.Set(p)     // package a, no contract; it sets p.X = 7
  return p.X   // previously reported verified; now rejected because p.X is havocked
  ```

  Calls to contract-less foreign functions now havoc every reachable heap cell
  (or refuse by name when reach cannot be bounded, pinned by `TestOpaque*` and
  `TestForget*`). Six older certificates issued before the fix no longer
  `-recheck`:
  `testdata/certs/dao-govdao.json`, `testdata/certs/dao-proxy.json`,
  `testdata/certs/grc20factory.json`, `testdata/certs/names-namereg.json`,
  `corpus/gno.land/r/gnoland/wugnot/wugnot.cert.json` and
  `corpus/gno.land/r/gov/dao/dao.cert.json`. Their claims have not been shown
  false, but they fail `-recheck` under the sound model (uncontracted foreign
  calls, dynamic function arguments, or opaque calls in quantified loops).
  Treat these six as unproved until those calls have contracts tested on the
  VM and the certificates are re-issued.

- **The generated Viper is a *model* of Gno.** If the model is wrong, the
  prover will cheerfully prove the wrong thing. The excerpts under
  `testdata/real/` are byte-identical to the packages they came from
  (`check-verbatim.sh` diffs every code line, there and under `examples/`)
  and still run under
  `gno test`, which is the only reason to believe the model on them:

  ```
  avl_iterate.gno   25 lines from p/nt/avl/v0          4, traversal assumed
  seqid.gno         16 lines from p/nt/seqid/v0        2
  ownable.gno       39 lines from p/nt/ownable/v0      3
  combinederr.gno   12 lines from p/nt/combinederr     2
  uint256_cmp.gno   27 lines from p/onbloc/uint256     4 of 5
  grc20/ledger.gno 155 lines from p/nt/grc20/v0       10, 6 premises assumed
  grc20/token.gno   81 lines from p/nt/grc20/v0       16
  grc721/ledger.gno 220 lines from p/nt/grc721/v0     15
  grc721/token.gno  104 lines from p/nt/grc721/v0     18
  grc721/tellers.gno
                   344 lines from p/nt/grc721/v0     35
  once.gno          14 lines from p/moul/once/v0       2
  addrset.gno       21 lines from p/nt/addrset/v0      5
  avl_read.gno     194 lines from p/nt/avl/v0          17 of 18
  checkpoint_votes.gno
                    60 lines from p/nt/checkpoint/v0    4, delegation assumed
  ownable/ownable.gno       67 lines from p/nt/ownable/v0       6
  ownable/ownable2step.gno  75 lines from p/nt/ownable2step/v0  8
  access/accesscontrol.gno 111 lines from p/nt/accesscontrol/v0 7
  access/poa.gno            23 lines from p/nt/poa/v0           2
  names/verifier.gno        59 lines from r/sys/names           8
  names/namereg.gno        189 lines from r/sys/namereg/v0      12
  names/preregister.gno     24 lines from r/sys/namereg/v0      2
  ```

  `avl_read.gno` is the one the others rest on. `grc20/ledger.gno` proves
  the ledger invariant, and until now that proof rested on an assumed
  contract for `avl.Tree.Set` which rested on nothing:

  ```
  grc20 proof  --rests on-->  assume func avl.Set  --rests on-->  nobody
  ```

  `Tree.Set` and `Tree.Get` are verified now, but for the one named below, through `Node.Set`,
  `balance`, both rotations, `calcBalance`, `calcHeightAndSize`, `_copy`,
  `Has`, `Get` and `NewNode` -- 182 lines, byte-identical to upstream.
  `Tree.Remove` is still assumed, so the chain is closed for the read and
  write paths and not yet for removal. What is proved is memory safety,
  termination, and that the AVL shape is re-established -- in 17 of the
  18 functions. Since integers wrap, `calcHeightAndSize` (height one more
  than the taller child, size the sum of the children's) fails: it waits
  on a capacity bound saying an `int` size cannot overflow, which nothing
  in the model states yet; `calcBalance` verifies since sized reads carry
  their range.

  Three of them carry the property their package exists for. `ownable`:
  a transfer that fails leaves the owner alone, and one that succeeds
  installs exactly the owner asked for. `once`: after `Do` the guard is
  set, and the callback cannot reach the flag that guards it, because a
  `func()` has no footprint to be given one.

  `ownable` now also says **who the caller was**: a transfer by someone
  who is not the owner leaves the owner alone. The caller is a frame
  read, and a frame read is a function of the frame -- see
  [the specification library](specs.md#the-specification-library).

  `addrset`'s read-only view is the third, and its property is not a
  postcondition at all but a permission: every method on `ReadonlySet`
  asks for half of the set and gives half back, and half cannot be
  written through. Nothing in the contract says "does not mutate" --
  the contract makes mutating unprovable, which is the stronger claim
  and the one a fractional permission is for.
- **Gas is not computed, and will not be.** An exact gas model is a
  second copy of the VM's cost table, kept here and drifting from the
  VM at every release — the same "two definitions to reconcile"
  mistake this project refuses for K and Coq, with the authority one
  `go test` away. What a gas question is really asking is whether a
  function terminates and what bounds its work, and a `decreases`
  measure answers both: a quantity over the inputs that falls by one
  each time round is also the number of times round. A run says so:

  ```
  TERMINATES, and what bounds the work:
    Node_Get: (node == null ? 0 : H(node))
  ```

  The cost of a lookup is the tree's height, in the function's own
  terms, with no prices in it. Certificates carry the list.
- **Storage is modelled only as far as package-level state.** A
  transaction boundary is an exported function returning, so
  `// @ invariant` holds between transactions — but what it can reach
  is the package's own variables. An object held in a tree, an object
  two realms share, and an object orphaned out of scope are all
  outside it.
- **`// @ invariant T(r): c` is a type invariant**, assumed on each `T` an exported entry receives,
  owed at exit and on each `T` it returns; a `T` held anywhere else (a field, an element, a package
  variable), or a package variable `c` reads that an exported entry writes, is refused by name.
- **`// @ use "avl/objects" T` models a tree of `*T` objects**: a function reaching a tree named
  in `obj`/`has`/`keyOf` carries `TreeOf_T(t)`, `keyOf(t, obj(t, k)) == k` and each held object's
  `Mem_T` (its fields; a func-valued or foreign-pointer field's reference is owned, its closure
  environment or target is not) under `forall k :: {obj(t, k)}`, so an
  invariant may quantify over held objects (`corpus/gno.land/r/demo/defi/atomicswap/atomicswap.gno`); `Mem_T` is
  field-level because a predicate has no permission bound, so a fresh object could not be told
  apart from the held ones. `Set`/`Get`/`Remove` move no object permission (the exit does the
  accounting); an exported entry receiving a `*T` is proved both ways, under a ghost `held_r` the
  call site supplies: held (`keyOf`) or the caller's own (a fresh or removed object, its fields,
  or nil, which owns nothing: a field access through it panics and ends the path, so
  `return r == nil` is proved neither true nor false, `testdata/nilrecv.gno`; only these
  `*T` slots get the panic branch, elsewhere a field's permission already excludes nil);
  a re-entering call, deferred or not, keeps only the tree's invariants and is refused at a half
  share; a sliced array or nested tree in `T` is refused by name. A helper on a held `*T` states
  `has(t, keyOf(t, g)) && obj(t, keyOf(t, g)) == g`, not `acc(g.f)`: the carried term already
  grants the fields, and a second grant fails at the call (`corpus/gno.land/r/demo/games/shifumi/shifumi.gno`).
  A type from another package, `use "avl/objects" grc20.Token`, is held **opaque**: its package
  owns its fields, so the carried term adds no `Mem` for it and identity (`has`, `obj`, `keyOf`)
  is all the model says. A method call through one is a fresh unknown every time (nothing about
  the owner's state survives an entry), and a claim about one of its fields reads an
  uninterpreted function, so it fails naming the field (`testdata/opaque.gno`,
  `corpus/gno.land/r/nt/grc20reg/v0/grc20reg.gno`).
- **The four walks are modelled.** `Iterate`, `ReverseIterate` and their `*ByOffset` forms are
  assumed contracts in `avl/objects` and `avl/ledger`: the tree comes back unchanged, and the
  callback is a lifted literal proved against `ObjectsIterCb`/`LedgerIterCb` (and their offset
  and reverse forms), which states for each handed key that the tree held it at the walk's
  start, its value fact (`obj(t, k) == v`, `bal(t, k) == v.(int64)`) and the range or rank
  bound. The callback may not write the tree or package state, directly or through a helper
  (`testdata/fault-iterwrite.gno`); that is what makes the start state the state throughout,
  so a key cannot be removed under the walk. `iterOrderWrong` and its siblings pin the missing pieces:
  the model states per-call facts, not how often or in what order the callback runs. A realm's
  `Render` is therefore in the excerpts (`corpus/gno.land/r/demo/defi/atomicswap/atomicswap.gno`, `registry.gno`,
  `shifumi.gno`).
- **A tree invariant covers the objects the tree holds now, and nothing else.** Deletion is
  modelled (`Remove`), but a removed object leaves the invariant:
  nothing is proved about it afterwards, nor about one also held by a second tree, since only
  one tree per type is modelled. Sharing across realms is outside it: a `*T` of another
  package (`*grc20.Token` in `r/nt/grc20reg`) is refused by name, and an object another
  realm also holds is, as for package state, not in the model.
- **An element write into a package-level slice is refused by name**: no clause
  grants its backing array. An array or map global's elements are granted, and
  a contract may index them (`latest[i]`, `scores[k]`, `has(scores, k)`).
- **An imported struct global no spec module names is held by its ADT value** (`time.Time`):
  stored and compared whole, never by field; one this package addresses or a spec module
  names (`avl.Tree` under `avl/ledger`) is still refused by name.
- **A string constant over 256 bytes is known only by its length** unless a
  contract names it, and one over 4 bytes is a function stating each byte: a
  proof reading the bytes of page-sized markdown (`s[0]`, a prefix) fails.
- **An array literal over 16 elements is a function stating each element**
  (non-constant ones passed in): isaac's 256-element `Seq(...)` held across a
  loop stalled Silicon past 10 minutes (`testdata/bigarray.gno`).
- **A call through an interface is modelled as if it comes back.** Viper's
  permissions are linear: a callee given none cannot touch what the
  caller holds, so an invariant across the call would come out *proved*.
  The VM has no permissions, so that needs a reason from outside.

  For a **static** call there is one, and it is a theorem rather than a
  promise: Gno forbids import cycles, so a package this one calls into
  cannot name anything here and has no way back in. That is why a proof
  across `avl.Tree.Set` needs no apology.

  Through an **interface** there is none — the value holds whatever realm
  registered it, and that realm can call an exported function straight
  back in. So at a dynamic call site the model gives up and retakes every
  permission an exported function could reach:

  ```
  tmp0 := grc20_Teller_Transfer(token, 0, rlm, to, amount)
  held1 := perm(v.Vault_total)
  exhale acc(v.Vault_total, held1)   // a call through an interface can
  inhale acc(v.Vault_total, held1)   // re-enter and change this
  ```

  A claim that the state survived the call now fails, which is what
  `testdata/bad.gno` pins. What is left provable is what the body
  establishes *after* the call — `testdata/reentrancy.gno` shows both
  sides. A run names each place it had to forget:

  ```
  RE-ENTERED (a call through an interface may come back in, so the model
  forgets): (*Vault).Drain: acc(v.Vault_total)
  ```

  A *share* is forgotten the same way, and all of it: whatever fraction
  the caller holds is retaken whole, a location is matched by its field
  rather than by the variable that names it (the callee can pass this
  very object back in), and a predicate is matched by every field in its
  body. `testdata/bad.gno`'s `partialShare*` methods pin the three shapes.
- **A proof is only as good as its specification.** A weak spec proves
  little, and one nothing can satisfy proves nothing at all while reporting
  success. `testdata/bad.gno` checks the prover still rejects what it
  should; `-vacuity` asks two questions of every method and `// @ pure`
  function -- can the contract be met at all, and can the body be run to
  its end. The second
  is what catches a contradictory invariant or an `inhale` that closes a
  path off. A probe the backend could not run through is reported as
  INCONCLUSIVE rather than counted as clean: reading silence as a result
  is the exact mistake the check exists to catch, and it made it three
  times before it was taught not to. With `-report` it sweeps every
  corpus file the backend passes, which is the only reason to believe
  that "verifies" over unannotated code means anything at all.
- A function literal becomes a method and its body is verified. Its value
  is an object: a tag saying which literal it is, and a field per captured
  variable, held by one predicate `ClosureEnv` whose body is keyed by the
  tag. A variable the literal *assigns* is shared with the enclosing scope,
  so it lives in a cell for its whole life -- the rule `&x` already follows
  -- and the closure captures the cell rather than a copy. A struct whose
  address is taken lives in its box, as `&x` already makes it: the closure
  holds the box and reads and writes its fields through it, so a pointer
  taken elsewhere aliases the capture.
- A loop carries each closure env at the share held before it; a cell read
  while its closure is folded opens it first, and a deferred call through a
  function value is lent the envs. A slot-to-slot copy moves the env.
- `res0`, `res1`, ... in a contract name the unnamed results; a parameter
  or local of that name is renamed apart from them.
- An **embedded** field is walked through, not past. A promoted method's
  receiver is the embedded field that declares it, and a promoted field is
  read out of the value it sits in: `o.n` on a struct embedding `In` reads
  `o.Out_In.In_v_n`. Assigning to a promoted field is refused -- the
  embedded value is an ADT, a destructor read is not a location, and
  rebuilding every value on the way out is not done here.
- A **method value** -- `x.M` passed rather than called -- is a closure
  whose env holds the receiver; it fits a contract (`self` names the
  receiver in the contract's clauses). Where no contract is required, a
  function or method value of this package **escapes** and is proved as an
  exported entry (it assumes and owes the invariants), and every call that may
  re-enter owes them; see docs/specs.md. Once a value escapes into an imported
  package, every call into that package may re-enter; which packages is decided by type,
  not syntax: one handed or stored a value whose static type holds a function, and every
  import once a function value becomes an interface (that conversion itself is refused
  by name), and one handed or stored a value of a type of ours whose exported method an
  interface it (or its imports) declares can call. A call through a contract some fitted
  value re-enters through, directly or through another such contract, re-enters too; the
  contract then carries its fitted bodies' obligations, so its call sites hold the
  invariant and every global those bodies hold, and a call to a function that assumes
  the invariant owes it as well. In a
  file translated alone, a call to a function a sibling file declares re-enters: the
  invariant is owed before it and every global held is forgotten after, with nothing
  assumed back, since the sibling owes nothing here.
  An unexported function,
  or a literal, reaching such a call or calling an entry assumes the package
  invariant and its callers establish it. Type invariants are owed at such a call only for the
  entry's own `*T` slots, not for every `*T` a helper holds. A function used
  as a value in a sibling file counts as escaping even where that use is a
  contracted slot, which only adds obligations. A deferred re-entering call that breaks
  the invariant is reported at the postcondition rather than at the deferred assert, and
  a file translated alone does not see an invariant a sibling file declares. A method of another package's type,
  or of an interface, is still refused, as is a method on an anonymous
  interface type such as `case interface{ String() string }:`.
- A **pointer-receiver method called on a value** needs the value's
  location, because that is what Go passes. A local has one; a field whose
  type is not a struct does not, and the call is refused rather than handed
  a copy.
- `acc(s)` on a slice gives its header and the bounds its type carries;
  `accAll(s)` adds every element up to the capacity, which is what
  `append` consumes. They are two words rather than one that sometimes
  means more: an author who writes `acc(s)` and then names elements would
  otherwise ask for those twice, and a contract that asks twice for one
  location cannot be met by anyone.
- A function with no body is reported as ASSUMED and does not count as
  verified: its contract is a premise, not a result.
- Every local declaration is hoisted to the top of its method. Viper's
  locals are block-scoped and the flattened blocks here are not: a name
  declared in one arm of an if/else chain is used in the next, because
  one Viper name stands for what Gno scoped separately. A name declared
  twice keeps the type the first one got.
- A call through a function value needs a **callback contract** bound to it
  with `is`; without one it is refused rather than guessed at. Callbacks
  supplied inside the package are checked against the contract; a caller
  from outside is assumed to pass one that meets it, which is what the
  CALLBACKS line reports.
- `append` consumes the slice it is given: it may have moved the elements to
  fresh storage, and the model demands the whole backing array up to the
  capacity so that no other slice can tell. Reading the old header afterwards
  is refused. A nil slice is a header with length and capacity zero, so
  `var out []T; out = append(out, x)` needs no annotation.
- `break` and `continue` become `goto`: a break jumps past the construct it
  leaves, a continue jumps to the step that closes the loop body, and a
  break inside a switch leaves only the switch. Labelled ones are refused.
- `defer` runs at the function's one exit, innermost first. Every return
  is already a jump there, so that is where the deferred bodies go. A
  panic is `assume false`, which means a path that panics proves nothing
  and the defers on it need not run. A `return` inside a deferred body
  ends that body, not the function.
- `recover()` is refused by name, in the function calling it or any
  closure it defers or lifts, until the recover branch is modelled: on a
  panic the function returns from the panic point with the deferred
  effects, and that is the path a panic's `assume false` cuts
  (`testdata/fault-recover.gno`).
- `v, ok := m[k]`. The read already gives Go's zero value for a key that
  is not there; the second result says which of the two it was.  A
  contract says the same with `has(m, k)`, which it needs, because "the
  value is zero" and "the key is missing" are not one claim.
- `var ErrX = errors.New(...)` is modelled as a value that cannot be nil,
  which is reported as a premise. Without it, "returned an error" and
  "returned nil" are the same path, and the contracts of a package that
  returns errors say nothing.
- `struct{}{}` is one value, distinct from nil: it is how a tree is used
  as a set, and a set that might hold nil is a different structure.
- Builtins are modelled, not stubbed: `cap`, `copy`, `new`, `min`/`max`,
  `append` and `append(s, x...)`. `copy` holds the destination for writing
  and the source for reading, so an overlapping copy is refused rather than
  modelled as a disjoint one; `append(s, s...)` likewise.
- Slicing a string is a subsequence, not a header over memory: a string is
  a value here, so `s[a:b]` is `s[a..b]` and nothing aliases.
- A declared variable is zeroed, as Go zeroes it, and `v.f.g = e` rebuilds
  every value on the way out -- each one is read with a destructor, so none
  of them can be assigned to.
- Slice and array literals. An array literal is a value (a sequence); a
  slice literal allocates, so two of them are two slices. A slice of struct
  values gets an element field of its own ADT type -- storing a value in
  `elem_Ref` is what used to make those slices ill-typed.
- `range` works over a slice or an array, including a slice of struct
  values. Over a string it is refused: Go hands the body a rune and skips
  the indices between, and a string is modelled here as its bytes.
  A loop with no key of its own still has an index, and an invariant can
  name it: `i_range`, or `i_range2` and on for further loops in the same
  function.
- A zeroed array field (`&T{}`, `new(T)`, `var t T`) is N zero elements, as
  in Go, not an empty sequence (`testdata/arrayzero.gno`).
- `[]byte(s)` copies into fresh memory and `string(b)` is the slice's view.
- Runes are carried, not decoded. `[]rune(s)` gives the code points and
  `string(r)` one code point's bytes, through uninterpreted functions whose
  only claims are what no encoding can violate: a string never has more
  code points than bytes, and a code point is at least one byte. `range`
  over a string walks the code points, and is refused when the loop names
  its index -- that index counts bytes, which `runesOf` does not give.
- A call in a loop condition runs on every turn, through the same `goto` a
  break uses.
- A local array that is sliced anywhere in its function lives from its
  declaration in a slice header over a fresh buffer, so `a[:]` writes back
  to `a`; `a[i]` goes through it, a whole-array read copies the buffer, and
  a literal captures the header. An address-taken scalar global has a cell.
  Still refused, each by name: slicing an array parameter or loop variable,
  `&a` of an array, `&a[i]`, package-level arrays, a by-value struct's array
  field, an array element `xs[i][:]`. Not yet: an unsliced array local has
  no zeroing fact, and a returned `a[:]` carries no permission to the caller.
- `&x.f` works on a field of any type. A field whose address is taken holds
  a one-cell object rather than the value, so the pointer and the field name
  the same location; the struct's *value* form keeps the value, because
  copying a struct copies the field rather than sharing it.
- Maps, on Viper's own `Map` held in an object -- a Gno map is a reference,
  so two variables naming it see each other's writes. A key that is not
  there reads as the zero value, which is Gno's answer and not Viper's, so
  the test is part of the translation. `delete(m, k)` is modelled via a
  per-type helper method (nil-safe, realm write-checked, removing `k` from
  the domain while preserving all other entries and updating `len(m)`).
  Ranging over one walks an uninterpreted enumeration of its keys, so what
  is proved has to hold for any order -- which is the promise Go makes;
  changing the map (by assignment or `delete`) during the walk is refused,
  because the keys are listed once, at entry.
- Floats are carried, not described: an uninterpreted sort, with the
  operators as functions of their arguments and literals as constants named
  after their text. A float can be stored, passed, returned and compared;
  nothing about its value is provable, and `a + b == b + a` fails. That is
  the point -- it lets a package with a float field prove the rest of
  itself instead of losing every function that touches it.
- `fallthrough` runs the next clause as well, and a switch here is an
  if/else chain with no next clause to fall into -- so a body that ends
  with it carries a copy of the one after. The copy is translated and
  checked like any other statement, which is what makes it sound.
- A Go label becomes a Viper one and `goto L` is Viper's own jump, as
  long as both ends sit outside every loop: Viper rejects a jump into a
  loop, and one out of a loop would leave its invariant unaccounted for.
  A label that fails that test keeps the refusal and says which end was
  in the loop.
- A type with no name of its own -- a map, a slice, an anonymous
  interface -- gets a tag minted from the type as go/types prints it, so
  two spellings of one type agree. Nothing is ever boxed under such a
  tag, so the test is unknown rather than false: both branches are real
  and both get proved. What cannot be proved is which one runs, and that
  is what a dynamic type the model cannot see honestly is.
- A type alias is the type it names, so `type B = p.Board` is an ADT by
  value like `p.Board`; an elided element of a `[]*T`, `[N]*T` or
  `map[K]*T` literal is `&T{...}`, one fresh object each. An anonymous
  struct by value is an ADT keyed by its field names (package-qualified
  when unexported) and types, Gno's identity for it (tags and embedding do
  not count), so two spellings of one type share it and its type tag
  (namereg's genesis seed; `testdata/anonidentity.gno`, `oracle/anon`).
- `string([]rune)` is the bytes of those code points, carried and not
  decoded -- the same choice `runesOf` makes. What survives is only what
  no encoding can violate: the result is at least as long as the slice.
- `case nil:` in a type switch is not a type but the absence of one, so
  it tests the reference itself -- the prelude already says `typeOf(null)
  == 0` and that no type is tagged 0.
- `[]T(nil)` is a fresh empty slice, the same header a declared slice
  gets, because that is what Gno uses it for.
- Every backend run has a 10-minute limit (`GNOPROVE_TIMEOUT` to change
  it). A prover that will not finish is reported as a gap: the image's
  Z3 4.16 spent 52 minutes on one probe before this existed, and what it
  would have said at the end was "could not be read" either way.
- A name declared twice with two different types drops the function.
  Gno scopes the two apart and Viper has one scope per method, so one of
  them would otherwise be assigned values it cannot hold -- and a wrong
  type is worse than a function the tool admits it cannot translate.
- An array is a value in Go and a sequence here, so a copy is a copy.
  `a[:]` is the exception: it ALIASES the array, and a sequence cannot
  be aliased. An array FIELD the package slices therefore lives on the
  heap, as a slice header over a buffer the struct owns -- and from
  there every path is the slice machinery, where aliasing is already
  what the model says. The price is the struct's value semantics:
  copying it would share the buffer Go copies, so using such a struct by
  value is refused rather than aliased -- so the field only moves when
  the package never copies the struct. Where it does, as `p/onbloc/
  uint256` does with `Uint`, the sequence is the better model and
  slicing stays refused: trading one honest refusal for another helps
  nobody. A LOCAL array keeps the sequence too.
- Unsupported: slicing a local array, assigning to a package-level
  variable, and a labelled `break` or `continue`.
- `/` and `%` are corrected, not Viper's own: Gno truncates toward zero and
  Viper is Euclidean, so they disagree below zero.
- The image's Z3 4.16 crashes on some quantified-permission proofs: three
  slices' element permissions at once took 57 minutes and then died inside
  the prover. `run.sh` takes `Z3=<dir>` to point at a newer one.
- Bit operations are uninterpreted: `a | b` is a function of `a` and `b` and
  nothing more, so nothing is provable about it.
- Sized integers wrap, as the VM does: `a + b` on an `int64` is
  `wrapI64(a + b)`, and likewise `-`, `*`, unary `-`, `MinInt / -1` and
  every narrowing or sign-changing conversion (`int` and `uint` are 64
  bits); `<<` stays uninterpreted but fits its type. A proof about
  wrapping code is exact; a contract about the mathematical sum needs a
  `requires` bound (`a < 9223372036854775807` before claiming `a + 1 > a`).
  Overflow is not an error, so `-safety` does not report it. Parameters
  are known to fit their type; a value read from the heap is not, so a
  contract that needs it says so. Contracts are over the integers, and
  untyped constants keep their exact value.

## Where it stands

Three corpora: both halves of `examples/gno.land` — `p/`, the libraries,
and `r/`, the realms a chain reader actually cares about — and
`gnovm/stdlibs`, where the premises live: every proof that calls
`strings`, `std` or `chain` rests on a stub written by hand here.
The annotated, checked-in copies live in [`corpus/<pkgpath>/`](../corpus/)
and are described in [docs/corpus.md](corpus.md).

Front-end rows (marked `checked`) are at gno corpus `7c0d7e340`; `sh check-readme.sh` re-derives them with `-report` and fails on any difference.
Backend rows are stamped `94172c7`, not re-derived: only a `-check` measure reproduces them, and that takes hours on the one prover. With the Viper image and Z3 unchanged, those measures are re-derivable through the verdict cache in minutes. They are the full measure at `d50cc55` (m15, all four corpora), with the four directories `94172c7` changes re-checked at the stamp: `r/nt/grc20reg/v0` and quarantined `r/leon/hor`, `r/matijamarjanovic/tokenhub` (an internal fault each, now wanting specs) and quarantined `p/samcrew/basedao` (ill-typed, now wanting specs). Anonymous structs (T93) translate three more `r/` files, `-check`ed since: `r/gnoland/boards2/v0` `boards.gno` and `public_lock.gno`, and `r/sys/namereg/v0` `preregister.gno`, each well-formed and wanting specs.

The tree-invariants row under the table is stamped too, at `fa4d3cb`: the prover over the
excerpts of realms holding a tree of `*T` objects or balances (`r/` and `examples/quarantined`),
one invariant each, through `avl/objects` or `avl/ledger`; three verify, and one more fails on an
int64 wrap the model cannot exclude. `check-readme.sh` does not re-derive it.
```
                          p/ (libraries)  r/ (realms)     stdlibs
packages                      94              58              50             checked
  no refusals at all          72              44              26             checked
  once callbacks bound        72              44              26             checked
files                        230             159             160             checked
  parsed                     230             159             160             checked
  translated                 202  (87.8%)    143  (89.9%)    111  (69.4%)    checked
functions                   1941            1227            1608             checked
  translated                1886  (97.2%)   1193  (97.2%)   1377  (85.6%)    checked
the backend, at the stamp (percentages are of that measure's own counts)
  functions well-formed     1880  (99.7%)   1195 (100.0%)   1300  (94.4%)    `94172c7`
files the backend accepts
  verifies                    82              54              66             `94172c7`
  fails for want of specs    120              89              45             `94172c7`
  ill-typed (our fault)        0               0               0              `94172c7`
  parse error (our fault)      0               0               0              `94172c7`
  backend fault (our fault)    0               0               0              `94172c7`
  internal fault (our fault)   0               0               0              `94172c7`
```

```
tree invariants      4 files annotated, 3 verify   of 31 files declaring a tree of *T or balances   `fa4d3cb`
  verify             atomicswap 13 fn, registry 5 fn, shifumi 4 fn (each file 13-23 s, every method under 1.5 s)
  fails              soliditypatterns/banker (not checked in): Deposit's currentBalance+amount may wrap int64
  refused by name    boards (nested tree), grc20reg (foreign *grc20.Token); profile holds no objects
```

The realm model against gno's own interrealm tests (`sh check-filetests.sh`, T104b; `oracle/FILETESTS`):
every `gnovm/tests/files/zrealm*.gno` and `*cross*.gno` and the 7 `interrealm_*.txtar`, each run with
`-realms -verify` and scored against its expected ending. Stamped at the full run `7c0d7e340` (prover 2617 s), rescored
from its kept outputs; `ci.sh unit` holds the translation half (`-ci`).
`filetests/loopholes.txt` lists the inter-realm loophole tests the oracle scores.
```
filetests   agree 166 of 166 scored, disagree 0, other 207   of 373 rows (297 distinct files)   `7c0d7e340`
```

Since T107b the model also makes §6's two open refusals and reports the conversion cut: a composite literal, `new` or a
conversion producing an object of a type another `/r/` realm declares -- underlying struct, array, slice or map -- is refused
(`unsupported: constructing a value of %s, a type of another realm (%s): ...`), own and `/p/` types stay allowed, and a
conversion to another realm's named basic or interface type stays translatable; a call into a `/p/` package whose body, followed through
its own package's callees, writes a package variable after init is refused (`unsupported: %s writes the frozen state of %s
...`), a read-only helper stays callable, and a spec-module contract for the callee wins; and a conversion from a value that may
be another realm's readonly object prints `CUT conversion at <file:line> ...`, which the scorer takes as AGREE with
`own:conversion`. Fixtures: `testdata/realms/c107b-{construct,construct_ok,frozen,frozen_ok,cut}` (the last two pairs carry
their `/p/` helper in the fixture's own `p/` directory). The counts above are the re-score at gno `7c0d7e340`; `check-filetests.sh -ci`
holds the translation half meanwhile.

The cur-call refusal of §2 row 3 is checked since T118, at V's own call sites: a crossing function of another realm
called with the caller's `cur`, or through an interface or function value whose target may cross, is refused
`unsupported: cannot cur-call ...`. Handing a value with a crossing method out to another realm is not refused:
whether that realm later calls it with its own `cur` is that realm's code, which the VM rejects there.`testdata/realms/c118-curcall-{direct,iface,stored_bad}` are REFUSED; `c118-curcall_ok` (own crossing function with
`cur`; another realm's with `cross(cur)`) and `c118-curcall-stored_ok` (a crossing-method value handed out) VERIFY.
The five `zrealm_crossrealm{15b,16b,17c,18b,18c}.gno` rows are OTHER: V calls with `cross(cur)` and the VM's error is
raised in the imported realm's code, not in the realm under proof. `zrealm_crossrealm17b.gno`, where V itself calls
`crossrealm.CallFooerFooCur(cur)` without `cross`, is refused at V's own call site and AGREE; the `15/16/17/18`
controls AGREE.

At this stamp no file is unparseable and no file makes the prover crash
or time out; every translated file lands in one of the rows above. What
is left on the tool's side at the stamp: nothing. Every translated file
in the three corpora lands in a verdict row, with no ill-typed, parse,
backend or internal fault; `eip712/domain.gno` reaches a verdict with the
fetched Z3 now that quantifiers carry triggers. Floats
stay uninterpreted on purpose; `min`/`max` of floats is refused. A fourth
corpus, `examples/quarantined` (309 files; at this stamp 271 translate),
is measured since `e6beeba` and is not in the table: 120 verify, 151
want specs, and none is the tool's fault (0 ill-typed, 0 parse, 0 prover
timeouts, 0 internal): page-sized markdown and 256-element array
literals reach a verdict, and the two files that no longer translate
refuse by name (a `time.Time` value stored into a package-level
variable).

`translated` only means Viper came out. **`well-formed` is the honest
number**: the backend accepted the program. Neither means *verified* —
code with no specification has almost nothing to prove.

At the stamp, `r/` is level with `p/` on well-formed (it was eighteen
points behind at `12c8e5f` and ten at `519466e`); what separates them is
what translates at all. None of it needs new verification technology.

`r/nt/tests/vm/crossrealm` (a test realm that deliberately cur-calls a foreign fooer) is refused since T118, which is the VM's own verdict on that call: 45 → 44 packages with no refusal.

`r/` on the morning of 2026-10-30, before any of this, was 50 files and
780 functions with no backend measure in existence. Package-level
variables alone took it to 70 files; the faults that first measure
exposed took the verifying files from 29 to 38.

Counted by **package**, the unit someone actually works in, the
no-refusals rows are the ones to read. Binding a contract with `is` is
work the author does once per callback; at `12c8e5f` it separated 44
from 71 in `p/` and 21 from 39 in `r/`.

### Flagship realms

The flagship packages, their properties proved on verbatim excerpts with a certificate under `testdata/certs/`, and a must-fail
twin in `testdata/bad.gno` for each that fails on its own postcondition. A realm invariant in a certificate is established by `init` as well as kept by every entry; what `init` cannot establish is on its PREMISES as `assumed at genesis`. Each certificate also lists, in `result.requires`, the preconditions beyond permission a caller owes each entry (obligations, not premises), and an excerpt's says `coverage: N of M exported functions of <pkgpath>`: below M, its invariant holds between transactions only for the covered entries.

| package | property | clause | certificate | coverage | must fail |
|---|---|---|---|---|---|
| p/nt/grc20/v0 | total supply is the sum of all balances | `corpus/gno.land/p/nt/grc20/v0/ledger.gno:44` (invariant) | `grc20-ledger.json`, 10 of 10 | 6 of 26 exported functions of gno.land/p/nt/grc20/v0 | `grc20SupplyWrong` |
| p/nt/grc20/v0 | no balance below zero | `ledger.gno:46` (invariant; `bal >= 0` is avl/ledger's, kept by `Set`'s `value >= 0`); `token.gno:126` | `grc20-ledger.json`, `grc20-token.json` 16 of 16 | 6 of 26 exported functions of gno.land/p/nt/grc20/v0; 9 of 26 exported functions of gno.land/p/nt/grc20/v0 | `grc20NegativeWrong` |
| p/nt/grc20/v0 | `Transfer` moves exactly `amount` and keeps the sum | `ledger.gno:73`-`78` | `grc20-ledger.json` | 6 of 26 exported functions of gno.land/p/nt/grc20/v0 | `grc20TransferWrong` |
| p/nt/grc20/v0 | `SpendAllowance` spends at most the allowance, by exactly `amount` | `ledger.gno:202`-`206` | `grc20-ledger.json` | 6 of 26 exported functions of gno.land/p/nt/grc20/v0 | `grc20AllowanceWrong` |
| p/nt/grc20/v0 | `Approve` sets the allowance to the value given | `ledger.gno:280`-`282` | `grc20-ledger.json` | 6 of 26 exported functions of gno.land/p/nt/grc20/v0 | `grc20ApproveWrong` |
| r/nt/grc20reg/v0 | one token per key: `Register` adds only a key not held, under it the token given | `corpus/gno.land/r/nt/grc20reg/v0/grc20reg.gno:34` | `grc20reg.json`, 7 of 7 | 4 of 8 exported functions of gno.land/r/nt/grc20reg/v0 | `regTwoKeysWrong` |
| r/nt/grc20reg/v0 | a registered key stays registered, with its token (there is no `Remove`) | `grc20reg.gno:35`-`36`; `Get`/`MustGet`/`Render` hold the tree at half share | `grc20reg.json` | 4 of 8 exported functions of gno.land/r/nt/grc20reg/v0 | `regRemoveWrong` |
| r/nt/grc20reg/v0 | `Get` returns what `Register` stored | `grc20reg.gno:65`, `:74` | `grc20reg.json` | 4 of 8 exported functions of gno.land/r/nt/grc20reg/v0 | `regLookupWrong` |
| r/gnoland/wugnot | backing: dropped since T104. The invariant `wsupply(Token, adm) <= ugnot(vault())` names `Token`, an exported variable, so a holder may change it between transactions (borrow rule #2) and it is refused; each entry now requires `Tok(Token, adm)`, listed under REQUIRES as assumed at entry: Token left the realm (exported variable, handed to grc20reg.Register); only grc20's own methods can write it (borrow rule #2) and each keeps Tok; a type invariant checks this from T105 (`oracle/T104_CLAIMS_DIFF`) | `corpus/gno.land/r/gnoland/wugnot/wugnot.gno:1` (invariant, now `owns(Bank())` only) | `wugnot.cert.json` (whole package), 12 of 12 | 9 of 9 exported functions of gno.land/r/gnoland/wugnot | -- |
| r/gnoland/wugnot | `Deposit` mints exactly the ugnot sent; `Withdraw` sends exactly the ugnot it burns | `wugnot.gno:39`, `:62`-`63` | `wugnot.cert.json` | 9 of 9 exported functions of gno.land/r/gnoland/wugnot | `wugnotDepositWrong` |
| r/demo/defi/grc20factory | a listed symbol is never created again (since T103 not that the new token stays listed: `NewWithAdmin`'s call into r/nt/grc20reg re-enters; since T104 not that every listed token is listed under its own symbol: that invariant names the token `Bank` hands out and is refused; `oracle/T103_CLAIMS_DIFF`, `oracle/T104_CLAIMS_DIFF`) | `corpus/gno.land/r/demo/defi/grc20factory/grc20factory.gno:42` | `grc20factory.json`, 10 of 10 | 8 of 17 exported functions of gno.land/r/demo/defi/grc20factory | `factoryTwiceWrong` |
| r/demo/defi/grc20factory | the token `Bank` returns is the one listed under the symbol asked for (since T104 not that it carries that symbol, which rested on the refused invariant) | `grc20factory.gno:67` | `grc20factory.json` | 8 of 17 exported functions of gno.land/r/demo/defi/grc20factory | -- |
| p/nt/grc721/v0 | one owner per token id, a valid address; a token approval only on a live token | `corpus/gno.land/p/nt/grc721/v0/ledger.gno:80`, `:83` (invariants) | `grc721-ledger.json`, 15 of 15 | 7 of 28 exported functions of gno.land/p/nt/grc721/v0 | `nftTwoOwnersWrong` |
| p/nt/grc721/v0 | `BalanceOf(a)` is the number of ids `a` owns (avl/map's `countOf`) | `ledger.gno:81`-`82` (invariants), `:363`; `token.gno:122` | `grc721-ledger.json`, `grc721-token.json` 18 of 18 | 7 of 28 exported functions of gno.land/p/nt/grc721/v0; 10 of 28 exported functions of gno.land/p/nt/grc721/v0 | `nftBalanceWrong` |
| p/nt/grc721/v0 | `TransferFrom` succeeds only for the owner, the approved address or an approved operator | `ledger.gno:263`-`265`; `tellers.gno` behind every teller | `grc721-ledger.json`, `grc721-tellers.json` 35 of 35 | 7 of 28 exported functions of gno.land/p/nt/grc721/v0; 21 of 28 exported functions of gno.land/p/nt/grc721/v0 | `nftTransferByStrangerWrong` |
| p/nt/grc721/v0 | after `TransferFrom` the new owner holds it and its token approval is gone; operator approvals survive. Hooks (`ext.OnTransfer`/`OnMint`/`OnBurn`) are RE-ENTERED, so this holds with no extension registered | `ledger.gno:266`-`267` | `grc721-ledger.json` | 7 of 28 exported functions of gno.land/p/nt/grc721/v0 | `nftApprovalStaysWrong` |
| p/nt/grc721/v0 | `Mint` creates an id that did not exist, `Burn` removes one that did | `ledger.gno:94`-`95`, `:143`-`145` | `grc721-ledger.json` | 7 of 28 exported functions of gno.land/p/nt/grc721/v0 | `nftMintExistsWrong` |
| p/nt/ownable/v0 | only the owner transfers or drops ownership: anyone else gets an error and the owner stays | `corpus/gno.land/p/nt/ownable/v0/ownable.gno:56`-`58`, `:83`-`85` | `ownable-ownable.json`, 6 of 6 | 6 of 6 exported functions of gno.land/p/nt/ownable/v0 | `ownableStrangerWrong` |
| p/nt/ownable2step/v0 | only the owner names a pending owner or drops ownership; the pending slot holds a valid address or "" | `corpus/gno.land/p/nt/ownable2step/v0/ownable2step.gno:25` (type invariant), `:43`-`45`, `:85`-`87` | `ownable-ownable2step.json`, 8 of 8 | 8 of 8 exported functions of gno.land/p/nt/ownable2step/v0 | `ownableStrangerWrong` |
| p/nt/ownable2step/v0 | a transfer completes only by the pending owner, and completing it clears the pending slot | `ownable2step.gno:63`-`66` | `ownable-ownable2step.json` | 8 of 8 exported functions of gno.land/p/nt/ownable2step/v0 | `ownable2stepWrong`, `ownable2stepPendingStaysWrong` |
| p/nt/accesscontrol/v0 | a role's admin moves only by that admin; only the container's owner creates a role, and that owner is its admin; `FindRole` returns a role of the name (over distinct roles, a precondition) | `corpus/gno.land/p/nt/accesscontrol/v0/accesscontrol.gno:82`-`83`, `:126`-`128`, `:156` (over ownable/owner's `ownerOf`) | `access-accesscontrol.json`, 7 of 7 | 6 of 8 exported functions of gno.land/p/nt/accesscontrol/v0 | `roleNonAdminWrong` |
| p/nt/accesscontrol/v0 | not yet proved: `GrantRole`/`RevokeRole` act only for the role's admin, because `Holders` is a pointer-typed tree field `NewRole` allocates per Role, and a set model for one (with `UserToRoles`' `[]*Role` values) is a follow-up | -- | -- | -- | -- |
| p/nt/poa/v0 | no owner: `AddValidator` checks no caller (r/sys/validators/v2 gates it on GovDAO); a validator it returns with power is the one asked for, and zero power yields none | `corpus/gno.land/p/nt/poa/v0/poa.gno:29`-`30` | `access-poa.json`, 2 of 2 | 2 of 7 exported functions of gno.land/p/nt/poa/v0 | -- |
| r/sys/names | the admin is fixed; only it enables enforcement; an address (PA) namespace is open to the address it names, and with no name lookup to it alone | `corpus/gno.land/r/sys/names/verifier.gno:19` (invariant), `:54`, `:96`-`97` | `names-verifier.json`, 8 of 8 | 4 of 6 exported functions of gno.land/r/sys/names | `namesStrangerTransferWrong` |
| r/sys/namereg/v0 | the genesis seed names each namespace once (one owner each); `init` keeps it | `corpus/gno.land/r/sys/namereg/v0/preregister.gno:16` (invariant) | `names-preregister.json`, 2 of 2 | 1 of 11 exported functions of gno.land/r/sys/namereg/v0 | `namesTwiceWrong` |
| r/sys/namereg/v0 | a name registers only by a direct user call while unpaused; at most once and transfers are r/sys/users' (T95) | `corpus/gno.land/r/sys/namereg/v0/namereg.gno:57` | `names-namereg.json`, 12 of 12 | 5 of 11 exported functions of gno.land/r/sys/namereg/v0 | -- |
| r/gov/dao | `InAllowedDAOs` admits every caller while `allowedDAOs` is empty, else exactly its entries; a user realm's `""` passes only while it is empty | `corpus/gno.land/r/gov/dao/excerpt/proxy.gno:262`-`263` | `dao-proxy.json`, 40 of 40 | 38 of 39 exported functions of gno.land/r/gov/dao | -- |
| r/gov/dao | `UpdateImpl`, the list's one writer, runs only for a caller `InAllowedDAOs` admits, stores only non-blank, unpadded entries (invariant, established by `init`) and never empties a set list | `proxy.gno:8`-`9` (invariants), `:182`-`183` | `dao-proxy.json`; `corpus/gno.land/r/gov/dao/dao.cert.json` (package) | 38 of 39 exported functions of gno.land/r/gov/dao | -- |
| r/gov/dao/impl/v0 | a proposal executes at most once: `PreExecuteProposal`, the gate the proxy runs before `ExecuteProposal`, checks Denied/Accepted first and sets Accepted before answering true; a failed execution leaves it Denied, not Accepted; no other code here writes Accepted (by reading: that `VoteOnProposal` keeps it is not provable, since after its memberstore calls, which hold an escaped closure, the model forgets). That the GovDAO is the proxy's `dao` is a premise (`UpdateImpl` swaps it). NOT stated: that the vote passed, because the gate `status.YesPercent(0, rlm) >= law.Supermajority` is float arithmetic the ghost language cannot name | `corpus/gno.land/r/gov/dao/impl/v0/govdao.gno:135`-`136`, `:175` (over the ghost `statusOf`, bound by a premise at each `GetStatus`) | `dao-govdao.json`, 24 of 24 | 15 of 31 exported functions of gno.land/r/gov/dao/impl/v0 | `daoExecuteTwiceWrong` |
| r/gov/dao/memberstore/v0 | `Get` hands the member set out only to a caller realm in `allowedDAOs` (on the premise the list is non-empty). Since T104 no claim on who changes the set: `Get` returns `members`, whose `BPTree` is a `/p/` object (in the exposed set) that whoever holds it edits in place, so "the member set changes only from an allowed realm" cannot be stated (`oracle/T104_CLAIMS_DIFF`) | `corpus/gno.land/r/gov/dao/memberstore/v0/memberstore.gno:39`, premise `:45` (gov/dao's `allowedDAO`) | `dao-memberstore.json`, 18 of 18 | 14 of 20 exported functions of gno.land/r/gov/dao/memberstore/v0 | `daoMemberStrangerWrong` |
| r/gov/dao/treasury/v0 | `Send` and `SetTokenKeys` run only for a caller realm in `allowedDAOs` (on the premise the list is non-empty); no proposal or amount is checked in the code, so nothing stronger is claimed | `corpus/gno.land/r/gov/dao/treasury/v0/treasury.gno:95`, `:71`, premises `:82`, `:105` | `dao-treasury.json`, 10 of 10 | 8 of 8 exported functions of gno.land/r/gov/dao/treasury/v0 | `daoTreasuryStrangerWrong` |
| r/sys/users | every name nameStore holds is the record addressStore holds under exactly one address, and that address maps back to the record's current name; a canonical claim names a registered name | `corpus/gno.land/r/sys/users/store.gno:19`-`24` (invariants, over bptree/map's `bstored`/`bkeyOf`) | `users-store.json`, 39 of 39 | 25 of 29 exported functions of gno.land/r/sys/users | `usersTwoAddressesWrong` |
| r/sys/users | a rename keeps every alias: no write removes a name, or a record from its address (so a user's address never changes) | `store.gno:117`-`118` and at every writer (`updateName`, `delete`, `registerUser` and their exported doors) | `users-store.json` | 25 of 29 exported functions of gno.land/r/sys/users | `usersAliasDroppedWrong` |
| r/sys/users | after genesis only a controller writes: `RegisterUser` succeeds only at `ChainHeight() == 0` or for a caller in `controllers`; `UpdateName`/`Delete` only for a controller realm. Caveat: their receiver must be a record users handed out (a precondition); the GovDAO executors in admin.gno are proved as entries and listed as RE-ENTERED | `store.gno:175`, `:199`, `:284`, `:309`, `:347` (over addrset/set's `amember`); the genesis controller r/sys/users/init writes only at height 0: `corpus/gno.land/r/sys/users/init/init.gno:24` | `users-store.json`; `users-init.json` | 25 of 29 exported functions of gno.land/r/sys/users; 2 of 2 exported functions of gno.land/r/sys/users/init | `usersStrangerWritesWrong` |
| r/nt/commondao/v0 | the realm holds only package DAOs, each with a member set of its own, and no entry loses one; an invite records its inviter | `corpus/gno.land/r/nt/commondao/v0/realm.gno:20`-`24` (invariants) | `commondao-realm.json`, 16 of 16 | 2 of 117 exported functions of gno.land/r/nt/commondao/v0 | -- |
| r/nt/commondao/v0 | across the boundary: a caller the realm lets act as a council member is on the DAO's council as p/nt/commondao answers it, and `Invite`'s inviter is on the council of a DAO the realm holds | `realm.gno:242`, `:145` (over commondao/council's view and `amember`) | `commondao-realm.json` | 2 of 117 exported functions of gno.land/r/nt/commondao/v0 | `commondaoMemberWrong` |
| p/nt/groups/v0 | a member is in a group at most once: `Add` counts an address only when it was absent, `Remove` takes it out, and the read-only views only read | `corpus/gno.land/p/nt/groups/v0/groups.gno:72`-`73`, `:82`, `:281` | -- (a package, no realm) | -- | `groupsTwiceWrong` |

Three realm gaps stand behind these certificates until T102-T105 replace the re-entry model (`oracle/REALMS_GAP` lists each clause; `oracle/realms/` runs each break on the VM). Gap 1, a handed-out object: a `/p/` object we return by pointer (a tree, a token) runs its methods under our authority for any holder, with no entry of ours running; retired by T104's exposed set (below), which hit three files: `corpus/gno.land/r/gov/dao/memberstore/v0/memberstore.gno` (`Get` hands out `members`), `corpus/gno.land/r/demo/defi/grc20factory/grc20factory.gno` (`Bank` hands out the token) and `corpus/gno.land/r/gnoland/wugnot/wugnot.gno` (the exported `Token`); since T109 the gap-1 premise (`handed-out object <name> is changed only through this realm's entries`) is gone from every certificate; gap 2, a third realm: a static call into another realm can run code a third realm left there and re-enter us, retired by T103's three-realm rule: every static call into a `/r/` package is a re-entry point, after which the model forgets what an exported function can reach (as at an interface call); init is exempt, since no realm can import us before it ends. The eight certificates that printed its premise were re-issued, and one claim set rested on the gap: grc20factory's `New`/`NewWithAdmin` ensures that the new token stays listed with its name (`oracle/T103_CLAIMS_DIFF`); on examples/gno.land/r no verified file moved (`oracle/REALM_GO_NOGO`); gap 3: a stored function value we call with our own `cur` can enter our crossing entries as us.

Ownership (T102): in realm code, a file whose package path is known from a `// PKGPATH:` line or a gnomod.toml, every heap object carries a stamp `rlm(o)` fixed at allocation, and every field, element and map write, `append` and `copy` asserts the stamp is the realm's own, the check behind the VM's `cannot directly modify readonly tainted object`. What the realm allocates, its own package variables and fresh results of receiver-less library functions are its own (a method result is not: the method runs under its receiver's realm); a value of another realm's struct or array type is that realm's. A pointer of the realm's own type may point into another realm's object, so a function writing through one it receives owes `owned(p)`, inferred and printed under REQUIRES; a `/p/`-typed one owes `requires owned(p)` from the author. At a call into contract-less `/p/` or stdlib code, a writable argument (and a receiver its type does not borrow) that may be foreign asserts `rlm(arg) == 1`, unless a spec-module contract or a write-through scan shows the callee does not write it (T107c; a `WRITES-THROUGH` line names the callee and argument). The two places the model was stricter than the VM are closed by inference (T110), over a package translated whole: an own function whose pointer result holds only the realm's own objects by the points-to result gets `ensures owned(result)`, assumed after each call to it; an unexported helper writing through a pointer parameter gets `requires owned(p)`, asserted at every call, a call through a function or method value included, unless some way in asserts nothing (its value held outside, a library callback, an interface call); a local a loop reassigns and writes through keeps `owned(x)` as a checked loop invariant. Each is printed on an `INFERRED` line and in the certificate's `inferred` field (testdata/realms/chal-getter*; chal-* and oracle/realms/chal pin the holes T102 closed). In `/p/` code a failing write cuts the path. Since T108 each check names the reference the write is checked on -- a slice's header, never its `.slice_arr` field, so the check needs no permission -- and it is the first statement for that write, so a contract-less callee fails at the stamp (the VM's panic) rather than at a permission before it. A realm value is ephemeral, so since T117 a store of one into package state (a variable, a field, an element) or into a closure that escapes is refused by name, as the VM panics `cannot persist realm value`, while a local or an argument of that type still translates. `-realms <dir>` proves each file of a directory as one realm, named by its `// PKGPATH:` line, with the others abstracted. The goldens and certificates carry no package path, so they are unchanged; `oracle/REALM_GO_NOGO` is the measure on `examples/gno.land/r`.

The exposed set (T104): in realm code the tool tracks what left the realm, by flow and cumulatively (a result of an entry, an exported variable, an argument of a realm call or a call through a function or interface value, a store into an object already out, a subslice's whole backing array, a literal, `&x` or a method value handed out of a frame, including to a library call), over objects rather than names (an alias through another variable or an interface field exposes the object), and prints it as one `EXPOSED` line. At every re-entry point the frame's handed-out closures and slots are forgotten, and so is every object of the set whose type is `/p/` or unnamed (a tree, a slice, a `/p/` struct), which any holder can write under the realm's authority (borrow rule #2); everything else is kept. A realm invariant naming such an object is refused by name, since a holder may break it between transactions; grc20factory's invariants over the token `Bank` returns and wugnot's over `Token` were dropped or restated (`oracle/T104_CLAIMS_DIFF`). The `// @ assume true // gap 1` lines are gone (T109); the rely that would keep an entry's two-state guarantee across a re-entry is T106.

r/gov/dao is the first flagship whose properties cross a realm boundary. Across it, the certificate promises only what the callee realm checks about its caller (`cur.Previous()` or `rlm.PkgPath()` admitted by `InAllowedDAOs`, on the PREMISES-named assumption that `allowedDAOs` is non-empty) and what holds of its own state, and nothing about the code on the other side: every call into an executor or a DAO implementation is RE-ENTERED, after which only the invariants are known.

- Replay spike: `sh replay/spike.sh` backs up mainnet blocks 1..87999 with tx-archive and replays them as genesis txs into a local gnoland; all 111 `r/gnoland/wugnot` txs in 85000..87999 match mainnet's DeliverTx result.
- Claims against the replay: `sh replay/check.sh <realm-path> [-mutate]` reads `-replay`'s plan of the clauses `replay/<name>/<name>.cert.json` proves (the on-chain file plus `// @` lines, and its siblings likewise; a certificate over the directory covers the package; `ONCHAIN` names that file when it is not `<name>.gno`, `RANGE` the checked blocks) and evaluates them on each successful call in the range, with state read through the realm's getters; `-mutate` must disagree. Its last two lines are `disagreements: N` and `gas drift: N of M txs`: local gas differing from mainnet's is counted, never a failure, while gas is recalibrated. `sh replay/qualify.sh` lists the examples realms with a verified source and MsgCalls in the archive (blocks 1..87999); these have a replay:

  | realm | blocks | txs in range | clauses checked | disagreements | gas drift | seconds |
  |---|---|---|---|---|---|---|
  | r/gnoland/wugnot | 85000..87999 | 440 | 7 over 107 txs | 0 | 440 of 440 | 98 |
  | r/gnoland/blog (`admin.gno`, an excerpt-scoped certificate) | 26000..37999 | 221 | 3 over 2 txs (64 `ModAddPost` calls) | 0 | 221 of 221 | 91 |
  | r/gov/dao (`proxy.gno` and `types.gno`, a package-scope certificate) | 37000..37999 | 12 | 2 over 6 txs (3 `MustVoteOnProposalSimple`, 3 `ExecuteProposal`) | 0 | 12 of 12 | 23 |

  blog's `ModAddPost` ensures a non-empty slug, title and body on two premises the shipped `blog/post` module states and `oracle/blog` runs on the VM (`NewPost` refuses them empty, `checkErr` panics on an error). gov/dao's clause, checked after each of the 6 mainnet calls, is that a user realm passes `InAllowedDAOs` only when every path does (`InAllowedDAOs("")` read through the getter); `-mutate` finds no comparison in it to flip. Of the other realms mainnet calls, valopers and sys/namereg/v0 do not verify (permissions to struct fields and slices behind package variables, unannotated); gnoland/blog as a package fails only in `gnoblog.gno`'s `Render`s.
- Frames on the replay: `sh replay/frames.sh` traces each realm frame the VM mints (a `go build -overlay` hook in `installCrossingCur`) over the slice and checks `std/realm`'s `Previous`/`IsCode`/`IsUserCall`/`IsUser` claims per hop; 1969 hops in 161 chains, no disagreement; `-mutate` must disagree.
  No realm crosses into wugnot (gnoswap moves wugnot through its grc20 teller), so the realm-to-realm hops are gnoswap's; `Previous` is the last realm crossed into, not the realm whose code calls (915 hops differ, e.g. `router/v1` code under `router`'s frame).
