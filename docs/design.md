# P0.5: a Go front-end skeleton

`gnoprove` reads a `.gno` file through **GnoVM's own AST**, emits Viper IVL,
runs Silicon on it, and maps the errors back to `.gno` lines. It is the go/no-go
milestone from the plan: enough of a translator
to measure what the Go route actually costs.

```sh
go build -o gnoprove .
./gnoprove -verify testdata/avl.gno     # -> verified
./gnoprove -verify testdata/bad.gno     # -> the failing postcondition, at its .gno line
```

## The pipeline

`go/parser` → `gnolang.Go2Gno` → translator → `.vpr` → Silicon (via Docker) →
errors rewritten to `.gno` positions. The second step is the point: the AST
being verified is the one GnoVM executes, so no second parser decides what a
`.gno` file means. Silicon stays a black box.

`testdata/avl.gno` is 82 lines of Gno and becomes 92 lines of IVL, verified in
about 10 s.

## What the skeleton translates

- **Structs → fields.** Viper fields are global, Gno's are not, so they are
  emitted prefixed: `field Node_height: Int`.
- **Funcs and methods → methods.** The receiver becomes the first parameter;
  named results become Viper's out-parameters.
- **Types**: `int`/`int8`/… → `Int`, `bool` → `Bool`, `string` → `Str` (a
  domain emitted in the prelude), pointers and `any` → `Ref`.
- **Statements**: assignment, `:=`, `if`/`else`, `return`, expression
  statements.
- **Expressions**: names, literals, selectors, unary and binary operators, and
  calls — which have to be **hoisted into temporaries**, because a Viper method
  cannot appear inside an expression.
- **Early return**: Viper has no `return`, so a non-final `return e` becomes
  "assign the results, `goto ret_end`", with the label emitted when used.
- **Specifications**: `// @` lines attach to the declaration or statement
  below them, and the trailing block above a closing brace attaches to the end
  of that block. `/*@ … @*/` blocks are emitted verbatim.
- **Gno's own vocabulary.** `error` and `realm` are interface values (`Ref`),
  and `address` is a named string (`Str`) — which it is because GnoVM says so:
  the translator injects the same `.gnobuiltins.gno` shim gnovm injects before
  type-checking, copied from `gotypecheck.go`, so `realm`, `address` and
  `cross` resolve exactly as they do for the VM. A struct used *by value* is
  now rejected rather than modelled as a reference, since Go copies it.
- **Real types.** The file's whole package is type-checked the way GnoVM does
  it — assembled as a mem package, parsed by `gnolang.GoParseMemPackage`, then
  `go/types` — with an importer that resolves dependencies out of the gno tree
  (`examples/`, `gnovm/stdlibs/`) and type-checks them the same way. Results
  are indexed by source span, so the translator can ask for the type of a
  gnolang node without the two ASTs sharing node identity. `-typestats` reports
  the hit rate; on real files it is 100% of lookups. The gno tree is found by
  walking up from the file (a sibling `gno/` checkout counts), or from
  `$GNOROOT` — with the wrong root, imports silently resolve to nothing and
  the file looks untypable, so `-typestats` is the first thing to check.
- **Loops**, onto Viper's single `while`: `for init; cond; post` puts the init
  before the loop and the post at the end of the body, and `for range` over a
  slice or an array is desugared into an index loop whose loop variable is a
  copy, as it is in Go. `// @ invariant` lines attach to the loop below them
  and land in the `while` header, with continuation lines kept attached.
  `break`, `continue` and `goto` are rejected: Viper has none of them, and
  faking them with flags would change what the invariant has to say.
  [testdata/loops.gno](../testdata/loops.gno) verifies a counting loop against a
  closed form, an in-place update over a slice, and a range loop over an array.
- **Struct values**, which Go copies on assignment and on every call. A struct
  behind a pointer keeps the heap encoding (prefixed fields); a struct *value*
  becomes a Viper ADT, so copying is copying:

  ```
  field Coin_denom: Str            // for *Coin
  adt Coin_v { Coin_v_mk(Coin_v_denom: Str, Coin_v_amount: Int) }   // for Coin
  ```

  A field read is a destructor (`c.Coin_v_amount`), a field write rebuilds the
  value (`c := Coin_v_mk(c.Coin_v_denom, e)`), and a struct literal — keyed or
  positional, with Go's zero value for whatever is omitted — is a constructor
  call. [testdata/structvalues.gno](../testdata/structvalues.gno) proves the
  property that matters: a callee's mutation of its parameter is invisible to
  the caller.

  This works for structs declared in *other* packages too, where there is no
  local source to read: the ADT is generated from go/types' view of the type,
  and named for its package (`chain_Coin_v`) so two packages' `Tree` cannot
  collide. [testdata/imported.gno](../testdata/imported.gno) does it with
  `chain.Coin`. Generated declarations are collected while function bodies are
  translated and spliced in ahead of the methods that use them.
- **Fixed-size arrays**, which are *values* in Go: assigning or passing one
  copies it. They become Viper sequences, so `a[i]` is a sequence lookup,
  `a[i] = v` is the update `a := a[i := v]`, and `len(a)` is `|a|`. The length
  is part of the type, so the front-end emits `requires |a| == 4` and the
  matching `ensures` for array parameters and results rather than making the
  user write them. Slicing an array (`a[:]`) is rejected rather than
  mistranslated: it would alias a value, which this model cannot express.
  [testdata/arrays.gno](../testdata/arrays.gno) proves a read, an element update
  that leaves the other elements alone, and — the point of value semantics —
  that a callee's update is invisible to the caller.
- **`&T{...}`**, the common address-of: a fresh heap object with the literal's
  fields. `&x` and `&x.f` work too, by giving the variable or field a cell of
  its own from the start. [testdata/pointers.gno](../testdata/pointers.gno) proves
  two allocations are distinct.
- **Strings are their bytes** (`Seq[Int]`), so they can be indexed, measured
  with `|s|` and concatenated — and the order is *defined* (lexicographic
  `strLt`) rather than axiomatised. "" being the least string is now a theorem;
  transitivity and totality are prelude lemmas to cite, not axioms to trust.
  [testdata/strings.gno](../testdata/strings.gno).
- **A ghost view for slices.** Alongside the permissions, the prelude declares
  `viewInt(s)`, `viewStr(s)` and so on: the slice's contents as a sequence,
  defined by postconditions rather than a body. Specifications quantify over
  `viewInt(s)[k]`, which is a sequence index and therefore a legal trigger —
  `aloc(s.slice_arr, …)` is not, because Viper forbids heap reads in triggers,
  and without the view element-wise specifications cannot be written at all.
  [testdata/slices.gno](../testdata/slices.gno) ends with one.
  Header facts (`slice_len >= 0`, `slice_off >= 0`) are emitted automatically
  for slice parameters, so contracts need not restate them.
- **Slices and indexing.** A Gno slice becomes a *header* — backing array,
  offset, length — because two Go slices can share an array and a sequence
  model would miss that aliasing:

  ```
  field slice_arr: Ref   field slice_off: Int   field slice_len: Int
  domain Arr { function aloc(a: Ref, i: Int): Ref  /* injective */ }
  ```

  `s[i]` becomes `aloc(s.slice_arr, s.slice_off + i).elem_Int` (one `elem_`
  field per element type, since Viper's fields are typed), `len(s)` reads the
  header, `s[lo:hi]` allocates a new header over the same array, and
  `make([]T, n)` allocates and inhales permission to the fresh elements.
  [testdata/slices.gno](../testdata/slices.gno) verifies a swap through two
  aliasable element locations, a re-slice, and a `make`.

### Slice literals, and what the error messages were hiding

`[]T{...}` allocates and writes; `[N]T{...}` is a sequence. The split
matters for the same reason `make` and `[N]T` already differ: two slice
literals are two slices, two array literals are one value. `bad.gno` holds
the negative for it.

Doing them turned up the thing worth reporting. A slice of *struct values*
stored its elements in `elem_Ref`, so `s[0] = P{...}` wrote an ADT into a
reference field -- ill-typed output, in the largest backend-rejection
bucket there is. It was there before literals and had nothing to do with
them; the literal was just the first thing to make me write one. Elements
now get a field of their own ADT type, declared where used.

Two of the three counts in that batch were also lies the messages were
telling, which is now a pattern worth naming. "make without a length" (9)
was `make(map[K]V)` every time -- not a missing argument, a missing
representation. "ranging over this value" (14) was three different jobs in
one bucket: a map needs that representation, a string needs a decision
about runes, and the rest did not resolve a type at all. Each now says
which. A count is only a plan if the message under it is true.

### Closures that capture

A tag names a literal; it cannot carry what the literal closed over. So the
value becomes an object instead: the tag, and a field per capture. One
predicate holds the environment, and its body is keyed by the tag --

```
predicate ClosureEnv(f: Ref) {
  (closureTag(f) == 1 ==> acc(f.lit1_env_limit, 1/2)) &&
  (closureTag(f) == 2 ==> acc(f.lit2_env_cb, 1/2) && ClosureEnv(f.lit2_env_cb))
}
```

-- so `unfold ClosureEnv(f)` inside `lit1`, which knows its own tag from its
precondition, yields that literal's captures and no other's. That is the
part worth insisting on: one abstract predicate per closure would have
needed the exchange to be assumed, and this way it is proved.

Three things fell out of writing it. A capture gets **half** the permission,
not all: nothing ever assigns one, and the creator keeping the other half is
what leaves the value still known to be the one it closed over once the
callee hands the closure back. Capturing a *callback* captures `ClosureEnv`
of that callback too, or the body would hold a function value it could not
call. And the closure is **opened again** when the call it was made for
returns, which is what lets a function that lent out a callback still
promise to give it back.

What this does not model is dispatch: calling a function value still goes to
the contract's method rather than to the literal, exactly as before. The
captures ride along in the footprint; they do not make the call concrete.

Four gaps showed up only once a real package was pointed at it, which is
the argument for doing that early rather than chasing corpus percentages.
A ghost declaration could not parse a function-typed parameter -- its
signature parser ended the list at the first `)`, which `func(*Node) bool`
contains. An `assume func` that took a callback did not register the
binding, so a literal handed to it was lifted *unchecked*: the contract
constrained the caller and not the callback. A function with no body was
reported as verified, when it is exactly the one a reader would most want
checked. And `-vacuity` called a file vacuous when its probe had merely
failed to parse -- the check making the mistake it exists to catch.

Assigning a capture stays refused. It needs the variable to live in a cell
for its whole life, decided before the enclosing body is translated -- the
same rule `&x` follows, and reads are enough for a callback.

### Reading the backend's complaints as a work list

The measure has two tables, and for a long time only one of them got read.
"What stops translation" ranks the blockers; "why the backend rejects what
translated" is where `well-formed` -- the honest number -- is actually
lost. Grouping the second by the type pair in each message turned 425
`incompatible type` lines into three bugs, none of them a missing feature:

- **Slicing a string went down the slice-header path.** A string is a
  sequence, so `s[a:b]` is `s[a..b]`; the header path read it as though it
  had a backing array and an offset.
- **An imported struct got its ADT and never its heap fields.** The moment
  such a value's address was taken, the output named `strings_Builder_buf`
  and nothing had declared it. One file went from 96 undeclared-field
  errors to eleven of thirteen functions verified.
- **A stub's declared type disagreed with its call site.** `std.Address` is
  a named string; the stub fell back to `Ref` where the call site asked
  go/types and got `Seq[Int]`. Two sources of truth for one type, so the
  declaration now wins.

The lesson is about where to look, not about those three. A blocker costs
one function; a representation bug costs every file that trips it, and it
hides in a bucket of identical messages that reads like noise.

### Maps, and a number I got wrong

Viper has a `Map` of its own, so a Gno map is a reference to an object
holding one rather than a new representation: `make` allocates, `m[k] = v`
is `m.f := m.f[k := v]`, `len(m)` is `|m.f|`. Two variables naming the
object see each other's writes, which is what a Gno map does and what a
value would not.

One real disagreement. Reading a key that is not there gives Gno the zero
value and gives Viper an *error*, so an index compiles to the test --
`k in domain(m.f) ? m.f[k] : zero` -- in the code translator and in the
ghost one alike. `delete` is refused rather than modelled: Viper's map can
be extended and read, not narrowed, and inventing a removal would be
inventing semantics.

Worth recording why this was done late and small. The blocker table made
maps look like ~156 functions, which came from adding up `indexing a map`,
`make without a length` and `ranging over a map` as though they were
disjoint. They are not: a function lands in whichever bucket it hits
first, and the same handful of files appear in all three. Counting files
that declare a map gives **nine, three of them tests**. The headline had
been read without decomposing it -- the exact failure this project's own
notes warn about.

### Floats, carried rather than described

Gno's floats are IEEE-754 and Viper has no sort for them. Treating one as a
real would be the worst option: arithmetic that looks checked and is not.
So `Flt` is a domain with uninterpreted `fAdd`, `fMul`, `fLt` and the rest,
and a literal becomes a constant named after its text -- `1.5` is one value
wherever it is written, and nothing says it differs from `2.0`.

What this buys is not proofs about floats; there are none. It is that a
package with one float field can prove the rest of itself, instead of
losing every function that touches that struct. 86 functions were stopped
by a type that most of them only carried. `bad.gno` holds the negative:
`a + b == b + a` must fail, because the model promises nothing.

Equality is Viper's own, which is right for a domain and wrong for IEEE --
NaN is equal to nothing, including itself. Gno code that compares floats
for equality is therefore modelled more coarsely than it runs. That is
recorded here rather than fixed, because fixing it means saying what NaN is
and this model deliberately says nothing.

### Counting by package

The function-level figures answer "how much of this corpus turns into
Viper", which is a question about the translator. The question a user has
is different: can I take *my package* through. `-report` counts both, and
the current figures live in one place -- README, "Where it stands" --
because three copies of a number drift into three different numbers,
which is what happened here before `-report` counted packages itself.

The gap between those two numbers is the whole reason the function-level
ranking was misleading. 245 functions stop at "calling a function value
without a contract bound to it", which looks like the largest remaining
wall and is in fact the author's half of the work: `p/nt/avl/v0` went from
nine refusals to zero with four annotation lines. A measurement over
unannotated code cannot tell a missing feature from a missing
specification, and for a long time this one was read as though it could.

### The type index answered the wrong question

Types come from go/types, keyed by span. An exact (start, end) match is
tried first; when that misses -- gnolang's spans and go/types' positions do
not always agree -- the fallback took the *narrowest* expression starting
at that position.

Nested expressions share a start. In `c.ctx.T().Helper()`, the names
`c`, `c.ctx`, `c.ctx.T` and `c.ctx.T()` all begin at the same column, and
the narrowest of them is the innermost. So asking "what is the type of
`c.ctx.T()`" returned the type of something inside it, and `Helper` was
attributed to that receiver: a stub called `Context_Helper` taking a
`Context_v`, where the call passed what `T()` actually returned.

The fallback now takes the widest expression that still fits inside the
span asked about, with the narrowest kept as a last resort. `Helper` is
attributed to `TestingT` after it.

This one is worth remembering not for the bug but for where it sat. Every
decision in the translator rests on these answers -- whether a field is a
heap location or an ADT destructor, which method a call goes to, what a
temporary's type is -- and the index was quietly answering about a
different expression whenever the exact match missed. It cost a long time
to find because its symptom was always somewhere else.

### Two indexes keyed by where an expression starts

The type lookup was fixed to answer with the widest expression that fits.
The constant lookup beside it was keyed by start position alone and was
not, which `l.size++` turned into `1 := 1 + 1`: `x++` desugars with a
synthetic literal that inherits the statement's position, so the field
read was replaced by the increment's own 1. Constants are now keyed by
their whole span, because inlining one for a neighbouring expression is
silent in a way a wrong type usually is not.

Two things about it are worth more than the fix. It was older than the
work that exposed it -- bisecting said so, against the assumption that the
newest change is the culprit -- and it only surfaced when the file around
it began translating far enough to reach the backend.

Repairing it turned the site into a loud refusal, which then said what had
really been wrong. Dumping what go/types records on that line:

```
*ast.Ident     75:3-75:4 -> *fifo.List
*ast.BasicLit  75:3-75:4 -> int
```

Two expressions at the *same exact span*. Desugaring `x++` gives its
synthetic 1 the operand's own position, so a literal sits on top of the
identifier, and which one the index kept came down to map iteration order.
Exactness could not break the tie because the spans are equal. What breaks
it is that one of them is the program's text and the other is an artefact:
a literal never displaces an entry that is already there.

The sequence is the lesson. A wrong constant hid a wrong type, which hid a
span collision; each fix made the next one visible, and the first symptom
-- `1 := 1 + 1` in a file nobody was looking at -- was three layers away
from the cause. It was also the largest single move in the measure:
well-formed went 957 to 1050.

A fourth index had the same shape. `isPackage` was keyed by start
position, so `binary.BigEndian` -- which begins where `binary` does --
answered yes, and `binary.BigEndian.PutUint64` was translated as a
package-qualified call with its receiver dropped, producing a bare
`PutUint64` that nothing declared. Exact spans there too, and the stub
becomes `binary_bigEndian_PutUint64`.

Four indexes, one mistake: a position is not an expression. Nested
expressions share a start, and every lookup keyed by start alone will
sooner or later answer about the wrong one. The ones that hurt were the
ones whose wrong answer still type-checked.

Six more were keyed the same way, and generalising the rule to all of them
was wrong in an instructive way. Two kinds of question were sharing one
mechanism. "Is THIS expression a type", "is THIS a global" are about one
expression, and a wider query is a mistake -- that is how `binary.BigEndian`
came to look like a package, and `string` in `string(b)` has to answer for
`string` alone. But "what function is called here" is asked *deliberately*
with the whole call's span, against an entry recorded at the name's: by
start is the point, not an accident.

Guarding all six turned `string(b)` into a call to an undeclared `string`
and stopped every stub being generated. The guard now covers the
per-expression questions only: the index records which starts carry more
than one expression and which span each entry was written for, and a
shared start answers only on an exact match. A withheld answer costs a
refusal; a wrong one costs a proof about a different program -- but a
withheld answer to a question that was never ambiguous costs both.

### What `realm` was, twice

`ownable`'s transfer reads its caller from a crossing frame:
`rlm.Previous().Address()`. That produced two stubs which disagreed about
the type between them -- `Previous()` returning a string, `Address()`
taking a reference, for the same `realm` -- and which one a given run
produced depended on Go's map iteration order.

The cause was not the shim. A chain starts once and selects twice: both
`rlm.Previous` and `rlm.Previous().Address` begin at `rlm`, and the three
indexes that answer "what is called here" were keyed by that start alone,
deliberately, because the caller asks with the whole call's span. One
start, one entry, two methods competing for it. They are now keyed by the
start *and the selected name*, which the caller always knows.

This is the sixth time a position was taken for an expression, and the
first where the wrong answer was not even stable between runs.

With it fixed, `TransferOwnership` is in the excerpt and the property an
access-control type exists for is proved: a transfer that fails leaves the
owner alone, and one that succeeds installs exactly the owner asked for.
What it still does not say is that the caller was the owner -- that needs
the caller named in the contract, and it arrives through two stubs the
model takes on trust.

### `defer`, and what a panic already costs

Every `return` here is a `goto ret_end`, so a function has exactly one
exit. That is the whole encoding of `defer`: the deferred bodies go after
the label, innermost first. A deferred closure is inlined rather than made
into a closure object, because it is called exactly once, right there, and
its captures are the same Viper locals.

Go also runs defers on a panic. Here a panic is `assume false`, so a path
that panics proves nothing and the defers on it need not run -- the model
was already paying for panics by refusing to reason past them, and `defer`
costs nothing extra on top.

`recover()` is refused by name. Returning `nil` would make `PanicToError`
prove `err` is always nil; returning an unknown value proves both branches
of `if r := recover(); r != nil`, but neither models the path that matters:
on a panic the function returns from the panic point with the deferred
effects, and that is exactly the path `assume false` cuts. A contract
proved without it holds of a program that never recovers.

A `return` inside a deferred body ends that body, not the function, so it
jumps to a label of its own placed after that body -- an outer defer still
has to run.

A contract over `func()` was misparsed until this landed. `ghostContract`
trimmed the whole tail after the parameter list before reading the result
type, which pulled the next line's `requires` up as the result type's
name. No contract without a result could be declared, and a `func()` is
the commonest callback there is.

### An array that is sliced cannot be a value

`a[:]` aliases the array. A Viper sequence is a value, so a slice of one
could not carry a write back, and for four measures running the honest
answer was to refuse it -- `copy(z.arr[:], p[:4])` writes through, and a
copy-to-slice would have been a silent miscompilation.

The way out is not a cleverer slice but a different home for the array.
An array **field** the package slices now holds a slice header over a
buffer the struct owns, allocated with the struct and zeroed as Go zeroes
it. From there nothing is new: the index, the length, the reslice and the
permissions are the slice machinery, where aliasing is already what the
model says. The change is mostly deletions -- `isArrayExpr` and
`viperTypeAt` answer differently for such a field, and every array path
steps aside on its own.

What it costs is the containing struct's value semantics, and that is the
part worth stating. The field is a reference now, so copying the struct
would share the buffer where Go copies it. That is refused in both places
it can happen: the struct gets no ADT at all, and the pointer-copy path
names the field. A silent alias is the one error that verifies, so this
is the direction to fail in.

So the field only moves when the package never copies the struct. The
first version did not check, and the measure showed why it had to:
`p/onbloc/uint256` passes `Uint` by value everywhere, so it traded
fifteen slicing refusals for fifteen by-value ones and gained nothing,
while losing a value encoding that worked. Gated, uint256 is exactly
where it was and `p/nt/cford32` goes from nine refusals to two.

A local array keeps the sequence for the same reason. There a copy IS
the semantics and the length comes with the type, so slicing one stays
refused -- with a message that says which of the two cases the reader
has hit.

### Tests that run in seconds

Until now the only feedback loop was `run.sh`: the Viper backend on every
file in testdata, forty-five minutes, Docker. That is why every bug in
this list was expensive to find, and why two committed `.vpr` files had
been stale for days -- `run.sh` does not run `loops-raw` or `loops-view`,
so nothing regenerated them.

`go test` now runs first and takes two seconds. Three kinds:

- **Golden files** over the emitted Viper. The `.vpr` beside each `.gno`
  is the expected output, so a change to what is proved shows up in a
  diff rather than as a verification result an hour later. `-update`
  rewrites them once the change is the intended one.
- **Refusal tests**, which pin the promise the whole tool rests on: where
  it cannot model something it says so rather than guessing. Both
  directions -- what must refuse, and what used to and must not any more.
- **Unit tests** for the pure helpers, which is where the hoist and the
  acc guard live.

`TestEmits` exists because the first version of this was too weak. I
tested it by breaking `case nil:` on purpose, and every test still
passed: "it did not refuse" says nothing about what the output MEANS, and
`case nil` compiled to a tag comparison refuses nothing and matches
nothing. A proof about a branch no execution can enter is exactly the
failure this project is built to notice.

The order in `run.sh` is the lesson: vet, then the tests, then the
backend. A translator change that breaks the translation should be caught
before Docker starts.

### Viper's locals are block-scoped, and ours are not

`p/moul/typeutil` reached the backend for the first time once type
switches on unnamed types landed, and the backend answered with 263
undeclared identifiers in one file -- 154 of them `i`.

The cause is one line of Viper semantics. A `var i: Int` emitted inside
one arm of an if/else chain is not in scope in the next arm. Gno scopes
those separately too, but the translator gives both the same Viper name,
declares it where the first one appears, and then `t.declare` suppresses
the second as a duplicate. The second arm refers to a name that is not
there.

Every declaration is hoisted to the top of the method now, deduplicated,
keeping the type the first one got. 263 became 0.

This is the same shape as the index bugs, one level down: a fact about
the target language that only shows up once enough code reaches it. The
feature work was worth doing mostly because it let a file translate far
enough for the backend to say so.

### `*T` and `T` share a tag

`tagFor` strips the pointer before asking for a tag, so `case *string`
and `case string` are one guard. Both branches are then explored for the
same value, which costs precision and not soundness -- the extra paths
are checked, not assumed. It does become a hazard the moment a
specification is written in terms of `typeOf`, because the two types
cannot be told apart there. Left as it is because the stripping is what
makes `x.(*Node)` find the struct it points at; named here so nobody
reads the tag as a dynamic type.

`float32` and `float64` share one too, and that one is consistent rather
than a compromise: there is a single `Flt` sort here, so the model has no
way to tell the two apart in the first place, and giving them two tags
would claim a distinction nothing else in it can see.

### The check that was wrong three times

`-vacuity` reads silence about a probe as "no fault here". That reading
holds only if the backend evaluated the probe, and three separate things
broke it, each found by the check reporting something absurd:

- a **parse error**, so nothing ran -- caught by matching the string
  "Parse error", which was the wrong shape of fix;
- a **prover crash**, which that string did not match, so every probe went
  silent and it announced "6 of 6 bodies unreachable", prelude lemmas
  included;
- an **ill-typed declaration**, where some probes did report and others did
  not, defeating both earlier guards.

The rule now is positive rather than exclusionary: a reported line that
belongs to no probe means the backend was answering a different question,
and the file is inconclusive. Warnings are not reports -- counting one made
every file unreadable, which is the same mistake pointing the other way.

Three corrections to one check, all of the same kind: taking what it was
not told as something it was. A verifier that reads absence as evidence is
the thing it exists to prevent.

## What it does not do

- **Quantifiers, slice views and fold/unfold in specifications.** The ghost
  language (below) covers a contract's bread and butter; what it cannot say
  yet is written in Viper after `// @raw`.
- **Dispatch through a function value.** Calling one goes to its contract's
  method, not to the literal, so what a callback *does* is never checked at
  the call -- only that it keeps the contract. Literals and their captures
  are supported (above); the indirection is not resolved.
- Maps; `break`/`continue` inside a verified loop; `defer`/`recover`; floats;
  slicing an array.
- Integer widths: `int8` is modelled as `Int`, so overflow is not checked here
  (the pilot shows how to do it, under a bound).
- Realms, gas, persistence: none of it. That is P1–P3.

## The ghost language

A specification and the code it constrains have to agree about the encoding.
While specs were raw Viper, the author had to know that a field is `T_f`, that
a struct value is an ADT, that a string is a sequence of bytes — and every
change to the encoding silently invalidated what they had written.

So a `// @` clause is now parsed as a *Gno* expression and translated through
the same name resolution and the same encoding decisions as the code:

```go
// @ requires a != nil ==> acc(a.balance, 1/2)
// @ ensures  a == nil ==> res == 0
// @ ensures  a != nil ==> acc(a.balance, 1/2) && res == a.balance
func SafeBalance(a *Account) (res int) {
```

becomes

```
requires (a != null ==> acc(a.Account_balance, 1/2))
ensures (a == null ==> res == 0)
ensures (a != null ==> acc(a.Account_balance, 1/2) && res == a.Account_balance)
```

Names resolve against the real program through go/types: the receiver,
parameters, named results and the package scope. A field that does not exist
is an error naming the type, not a puzzle from the backend. `*p` reads a
pointer cell, `len(s)` knows a slice from a string, `<` on strings becomes
`strLt`, and the fraction in `acc(x.f, 1/2)` is a permission rather than an
integer division.

Quantifiers are Gno too, with Viper's triggers kept because the prover needs
them. This is the frame property — the one a test cannot establish, since it
speaks about every index you did not think to check:

```go
// @ requires 0 <= i && i < 4
// @ ensures  res[i] == v
// @ ensures  forall j int :: {res[j]} 0 <= j && j < 4 && j != i ==> res[j] == a[j]
func Store(a [4]int, i int, v int) (res [4]int) {
```

Drop the `j != i` and it stops verifying, which is the only reason to believe
the rest of it.

Slices too. `acc(s)` is permission to the header, `acc(s[k])` to one
element, and `s[k]` reads it — none of `aloc`, `slice_arr` or `elem_Int`
appears in a specification any more:

```go
// @ requires acc(s, 1/2) && len(s) >= 2
// @ requires forall k int :: 0 <= k && k < len(s) ==> acc(s[k], 1/2)
// @ ensures  acc(s, 1/2) && len(s) >= 2
// @ ensures  forall k int :: 0 <= k && k < len(s) ==> acc(s[k], 1/2)
// @ ensures  res == s[0] + s[1]
func FirstTwo(s []int) (res int) {
```

Loop invariants go through the same translation, which they did not at
first: they are collected among the statements, not with the contract, and
the migration found that by emitting `invariant acc(a, 1/2)` into a file the
backend could not parse.

`fold` and `unfold` go through it too, so `unfold acc(Mem(n.leftNode))`
names the Gno field.

And `view(s)` is a slice's contents as a *value*, which is what makes a
frame over a slice expressible at all — a Viper trigger may not read the
heap, and every `s[k]` does, while a sequence read does not:

```go
// @ ensures  len(view(s)) == len(old(view(s)))
// @ ensures  forall k int :: {view(s)[k]} 0 <= k && k < len(view(s)) && k != i ==>
// @ view(s)[k] == old(view(s))[k]
func Put(s []int, i int, v int) {
```

Drop the `k != i` and it fails. This is the same frame property as the array
one above, and the previous iteration of this document said it could not be
written; the view is what changed.

What stays verbatim after `// @raw`: 34 clauses against 171 in the ghost
language, nearly all of them inside `loops-raw.gno`, which exists precisely
to be the un-migrated contrast to `loops-view.gno`.

It is a second front end onto the same pipeline, not a new layer: Viper IVL
was already the intermediate language, and specs simply stopped bypassing it.

## Taking the address of a variable

Go hands out pointers to variables; Viper has no pointer to a local. So a
variable whose address is taken lives on the heap **for its whole life**,
decided before the body is translated — nothing may observe it changing
identity halfway through:

- a basic value gets a one-cell object (`field ptr_Int: Int`, and one per
  Viper type), so `&x` is the cell and `*p` is `p.ptr_Int`;
- a struct gets its own `T_f` fields, which is the shape `&T{...}` already
  produced, so `&x` is the object and `x.f` is a heap location.

This covers the implicit `&` too: calling a pointer-receiver method on an
addressable value takes its address in Go, so the translator asks go/types
whether the receiver is a pointer and boxes the variable if it is.
`c.inc()` on a `Counter` value gets the same encoding as `(&c).inc()`.

### Taking the address of a field

`&x.f` is the same rule one level down: the field holds a location rather
than a value. A scalar field gets a one-cell object, so `&c.n` is the cell
and `c.n` is `c.Counter_n.ptr_Int`; a struct-typed field gets its own `T_f`
object, which is the shape `&T{...}` already produced.

What made this look like a fork is the copy. If the *value* form of the
struct held the reference too, copying the struct would share the inner
object instead of copying it — a silent aliasing bug, and proofs about a
different program. So the two encodings differ: the heap field holds the
reference, the ADT holds the value, and the conversions between them open or
allocate a cell. `*c` reads the fields out, `&T{...}` and `new(T)` allocate
one cell per object, and `*c = v` writes *into* the object the caller can
see rather than rebinding a local.

Reaching through a cell needs permission to the reference as well as to the
value, so `acc(c.n)` generates both. A cell has no Gno name, so there is no
way for the author to have asked for it twice. A struct-typed field does
have one, and generating `acc(o.in)` alongside the author's own produced
`acc(o.in) && acc(o.in)` -- two full permissions to one location, which
cannot be held, so the precondition became unsatisfiable and every proof
under it vacuous. `refcopy.gno` kept reporting "verified" throughout. That
is the failure mode this project should fear most: not a proof that breaks,
a proof that stops meaning anything while still passing.

`-vacuity` is the guard, written straight after. Each method keeps its
preconditions, loses its postconditions, and gets `assert false` for a
body; a probe that *fails* is the healthy one, because something reached
that line. Running it over all of testdata said every contract there is
satisfiable, which is the first evidence that the existing proofs are about
something. It also found two `@raw` contracts left stale by this session's
`slice_cap`: the generated bound reads a field the hand-written clauses no
longer granted. That is not vacuity, and saying so matters -- a contract
the backend rejects before reaching the body leaves the question open, so
it is reported apart rather than counted as a contradiction.

A second probe covers what that one cannot: keep the body, add `assert
false` last, and ask whether the end is reachable. A loop invariant that
contradicts its own exit condition passes the first probe and fails this
one -- `verified 2 functions` and `UNREACHABLE: deadLoop` out of the same
file. The cost is the one foreseen: a function that panics has an
unreachable end on purpose, so those are left out, which is conservative
and misses the vacuity that hides behind a panic.

Writing that second probe produced the best illustration of its own point.
It reported "6 of 6 bodies cannot be run to the end" on `append.gno`, the
prelude's own lemmas among them -- a shape that should have been obviously
absurd. Z3 had crashed on the probe, every probe went silent, and the
check reads silence as "no fault found here". The guard that existed
matched the string "Parse error", which patched one cause of a general
problem. The general rule is the one that was needed: any whole-file
failure is inconclusive, and no probe reporting at all is a failed run
rather than universal vacuity.

That run also showed zero negatives from `bad.gno`. Not because they
stopped firing -- `check-vacuity.sh` exited non-zero and `set -e` killed
the suite before `bad.gno` ran. A green-looking count was an artefact of
the failure beside it.

Still uncovered: a branch inside a body that nothing reaches. A type switch
on a type with no tag makes its cases vacuous exactly that way, and that is
why it stays refused rather than translated.

[testdata/fieldaddr.gno](../testdata/fieldaddr.gno) proves a write through
`&c.n` is visible in the field, that handing the address to a callee works,
that a copy of the struct is a copy, and that a pointer taken before `*c = v`
still names the cell afterwards. `bad.gno` holds the negative: claiming the
field is unchanged after a write through the pointer fails.

A pointer parameter is useless without access to what it points at, so an
*unannotated* function is given `requires acc(p.ptr_Int)` and hands it back.
An annotated one owns its contract and gets nothing generated — the same rule
the slice facts follow.

[testdata/address.gno](../testdata/address.gno) verifies the part that matters:
two `bump(&y)` calls compose to `y == 2`, and two separate out-parameters stay
separate. Changing the expected value makes it fail, which is the only reason
to believe the first claim.

## Names declared outside the file

A `.gno` file is not a compilation unit: its package spans several files and
imports more. The translator emits one file, so everything declared elsewhere
would be undeclared in the output. go/types already type-checks the whole
package, so the translator asks it what the file *uses* and declares it:

- a function from a sibling file or an import becomes a bodyless `method`
  — no contract, so it promises nothing, which is the honest reading of an
  external we have no specification for;
- a struct reached through a pointer gets its `T_f` heap fields; by value it
  gets its ADT;
- an interface declaration emits one abstract method per method;
- a constant is inlined as its value, Viper having no package-level
  constants; an imported variable becomes an abstract nullary function.

Method names are qualified by the type that *declares* them, not by the
receiver's static type. Two types in one package may each declare `Get`, and a
method promoted through an embedded interface keeps its owner's name.

## On the real codebase

Two things, both run against the current tree.

**A coverage report over every `p/` package** (`./gnoprove -report <dir>`),
which exists to rank the remaining work by what Gno code actually uses rather
than by guesswork:

```
files:       206
parsed:      206
translated:  95  (46.1% of parsed)

functions:   1632
  translated 1261  (77.3%)
  well-formed  523  (32.0% of all functions, 41.5% of translated)
  not counted    0, in 0 files whose declarations are ill-typed

of those files, what the Viper backend says:
      54  well-formed (and verifies)
       6  well-formed (verification failures, as expected without specs)
      29  ill-typed
       6  parse error
```

Read the function block, not the file block. A function that cannot be
translated costs itself and not its file: it is dropped, declared abstractly
so its callers still type-check, and the rest of the file still goes to the
backend. Backend errors are then attributed to the function whose lines
contain them.

The two views disagree sharply, and the function one is right. By file, 46%
translates; by function, 77%. A package has dozens of functions and one
unsupported construct used to hide all of them.

`translated` still only means "emitted something". The honest number is
`well-formed`: **523 of 1632 functions**, which is 41.5% of the ones that
translate. That gap — 763 functions that translate and are then rejected — is
the real state of the tool, and it was invisible while the unit was the file.

`not counted` is the measurement admitting what it cannot see: an error that
lands outside every function belongs to the declarations, so that file's
functions are dropped from the well-formed count rather than assumed fine.
It currently reads zero, which is what makes the 523 trustworthy; if it ever
grows, the headline is measuring the attribution and not the translator.

Three bugs in this harness have now been found by distrusting it: it fed the
backend a program with no declarations, it filed "Contract might not be
well-formed" as a type error, and it skipped ill-formed messages whose
position it could not parse. A measurement deserves the same suspicion as the
thing it measures.

### What the function view found

Measuring per function is not only a nicer number; it pointed at a soundness
bug. One file would not parse, and the cause was this, in `nt/urequire`:

```go
func NoError(t uassert.TestingT, err error, msgs ...string) {
	if uassert.NoError(t, err, msgs...) { return }
```

`uassert.NoError` was being translated as bare `NoError`, which collided with
the *local* `NoError` declared in the same file. The local one returns
nothing, so the call was treated as void, evaluated to nothing, and left
`if () { goto ret_end }`. The parse error was luck. Two functions with
compatible shapes would have verified quietly against the wrong one.

Package-qualified calls now carry their package, and a condition that
translates to nothing is a translator error rather than something handed to
the backend.

Coverage is the right metric for the translator and the wrong one for the
framework's value. Value needs specified packages: there are eight now,
verbatim from upstream under `testdata/real/`, and two of them carry the
property their package exists for rather than only memory safety --
`ownable` (a failed transfer leaves the owner alone, a successful one
installs the owner asked for) and `once` (after `Do` the guard is set, and
the callback cannot reach the flag that guards it). Breadth, not depth, is
what raises coverage; depth is what makes coverage worth having.

What the type checker *did* change is that every line above is now a true
statement about a missing feature. Before it, the top two entries were
"indexing a value of unknown type" and "selector needs type information" —
the tool complaining about itself. Worse, the fallback heuristics could have
mistranslated a map index as a slice index; with types, that is reported
instead.

**Eight functions of `p/nt/avl/v0/node.gno`, verified**
([testdata/real/avl_node.gno](../testdata/real/avl_node.gno)): `Size`, `IsLeaf`,
`Key`, `getLeftNode`, `getRightNode`, `calcBalance`, `calcHeightAndSize` and
`maxInt8`. Every code line is copied unchanged from the current tree — only
`// @` comment lines were added — and `sh check-verbatim.sh` proves it by
diffing each line against upstream (39 code lines checked). What is proved is
memory safety plus each function's contract: `calcHeightAndSize` really does
set height to `1 + max(children)` and size to the sum of the children's sizes,
`calcBalance` returns the height difference, `maxInt8` returns one of its
arguments and is at least both.

`Has` did not make it at first, and the reason was worth recording: it ends
with `return node.getLeftNode().Has(key)`, so the predicate must be folded
back *after* the recursive call but *before* the return, and a comment
attached to a line could not say that.

It is specified now, and the answer took three tries, each wrong in a way
worth keeping.

**First: move every ghost above a return to after the call.** That broke
`strings.gno`, where a lemma call is there precisely to establish what the
returned expression needs.

**Second: move only the folds.** That survived the suite and then `balance`
disproved it. Two returns of identical shape need opposite placement:

    return left.Has(key)        // fold AFTER -- folding first takes away
                                // the Mem(left) the call needs
    return node.rotateRight()   // fold BEFORE -- the call needs
                                // Mem(node.leftNode) whole

Nothing in the position distinguishes them, so no rule over positions can
be right.

**Third, and the one that stands: the author says which.** A ghost
statement goes before, and `// @ after <stmt>` goes after, once the
operands have been read. One word, no guessing, and the two cases above are
written differently because they *are* different.

The lesson is older than this feature. A heuristic that is right half the
time reads as a bug the other half, and the half it is wrong about is
whichever one you did not have a test for yet. Folding before the call would take away the footprint the call
needs, so after is the only placement that can be meant, and the hoisted
temporary is already the place to put it. Gobra solves the same problem by
hoisting the call, which changes the code; this does not.

Three more things had to be settled with it, and they are the ones Get,
Remove and the rotations will lean on:

- **`Mem` is recursive.** The flat version in `avl_node.gno` covers one
  node's fields, which is enough for local arithmetic and not enough to walk
  a subtree.
- **The predicate carries the height bound.** `H(left) < height` and
  `H(right) < height` are in it, because the termination measure needs them
  and nothing else can supply them.
- **A read has to promise it is a read.** Without `ensures H(node) ==
  old(H(node))` the recursive call could have changed the subtree as far as
  the caller knew, so the fold could not re-establish the bound. The
  postcondition that looks redundant is what makes the fold possible.

## What it already demonstrates

1. The Go route works mechanically: ~400 lines of Go produce IVL that Silicon
   accepts, with no Scala anywhere.
2. The awkward parts are Viper's, not Gobra's — no return statement, methods
   are not expressions, global fields, a `decreases` on every function — so
   they are the same cost whichever front-end emits the IVL.
3. The error loop is useful immediately. The first `-verify` run failed with
   "insufficient permission to access Mem(n.Node_leftNode)", which was not a
   proof problem but a translator bug: trailing `// @ fold` statements before a
   closing brace were being dropped. The generated line printed next to the
   error is what made that obvious.

## Three Viper rules the translator has to respect

Learned by hitting them, and all three are front-end obligations rather than
anything to do with Gno:

- **Preconditions come before postconditions.** Gno source can interleave
  them, so the generated contract is sorted.
- **Parameters are immutable.** A parameter the body assigns to gets a local
  copy, and the contract keeps naming the parameter — so in a postcondition,
  the parameter means the value that was passed in.
- **Methods are not expressions**, which is why calls are hoisted into
  temporaries, and the temporary's type now comes from go/types.

## Two things that only showed up on real code

Both were found by running over the corpus, and both would have quietly
produced wrong types rather than errors:

- **A type is usually declared in a sibling file.** Type-checking the file on
  its own left `uint256`'s `Uint` undefined and every selector on it untyped.
  The unit of type-checking has to be the package, as it is for GnoVM.
- **Nested expressions share a start position.** In `z.arr[0]` the identifier,
  the selector and the index expression all begin at the same line and column,
  so an index keyed by start position returns whichever of them was inserted
  last — a different answer per run, because Go map iteration is randomised.
  The index is now keyed by the whole span, with a narrowest-match fallback.

## Next, if this continues

The corpus report changed my view of what comes first. After slices landed, the
top two blockers are both the *same* problem: `752  indexing a non-slice` and
`550  selector … needs type information`. The translator is guessing types from
declarations it happens to have seen; it cannot tell a map index from a slice
index, or resolve a selector on a value whose type was never written in that
file.

The list now reads: `&x` (288), closures (149), string indexing (88), type
assertions and switches (157 together), `break` (28).

All of those have landed since, and the list has to be read by package
now rather than by function. Of the packages that still refuse something,
the great majority refuse only one thing: a call through a function value
with no contract bound to it. That is the author's half of the work, not
a missing feature, and a default contract would be unsound -- the binding
is checked at the literal, which is exactly what makes `once` provable.

What is left that is the tool's own, counted in packages: slicing an
array (which needs arrays on the heap, because `copy(z.arr[:], p[:4])`
writes through and a copy-to-slice would be a silent miscompilation),
`fallthrough`, a labelled `goto`, a type switch on an anonymous
interface, and `new` of a type from an unmodelled package. Four packages,
one or two constructs each.

### The wall was the prover version

The first version of this section said the limit was the prover and left it
there. That was wrong, and the correction is the most useful result of the
round: the image ships **Z3 4.16.0**, and on **Z3 5.3.2** (released
2026-10-25) the same loop proof that ran for 1 h 54 m and crashed finishes in
**17 seconds** — with a real error message about an invariant that is not
preserved, rather than `ProverInteractionFailed`. Iteration on it went from
impossible to roughly 20 s – 4 min per attempt.

A control rules out the obvious alternative explanation: the same proof on the
bundled 4.16 with Silicon's more-complete exhale (`--exhaleMode 1`) still
crashed, after 12 m 39 s. It is the prover version, not the exhale strategy.

Use it with `-z3 <dir>`:

```sh
gh release download z3-5.3.2 --repo Z3Prover/z3 --pattern 'z3-5.3.2-x64-glibc-2.39.zip'
unzip -q z3-5.3.2-x64-glibc-2.39.zip
./gnoprove -verify -z3 z3-5.3.2-x64-glibc-2.39/bin testdata/avl.gno
```

(The glibc in that asset name matches the image's, 2.39.)

Two things follow. First, the AVL pilot's own unfinished business — value
preservation for untouched keys, which crashed Z3 the same way — is worth
retrying on 5.3.2. Second, the remaining loop proof is now ordinary proof
engineering rather than a wall: `testdata/loops-view.gno` gets the point fact
after the write and the untouched suffix, and still needs the prefix framed
across the write.

### What the view is for, confirmed the hard way

`testdata/loops-raw.gno` specifies the same loop over raw heap locations
instead of the view, and Viper rejects it: a quantifier that reads
quantified-permission locations needs a trigger to instantiate the permission,
and a trigger may not contain a heap read. So the view is not a convenience —
without it, element values over a slice cannot be specified at all.

### The older wall, for the record

The ghost view fixed the *expressiveness* problem: with it, "every element was
incremented" can be written, and it verifies outside a loop. Inside one it does
not — not for want of a formulation, but because the prover gives out. The
combination of quantified permissions, a heap-dependent view function and
`old()` across a loop ran Z3 for **1 h 54 m** and then crashed
(`ProverInteractionFailed`), and a trimmed version crashed in under two
minutes. `testdata/loops.gno` therefore proves permissions and bounds over a
slice loop, and says in a comment why it stops there.

This is the second time this project has hit the same wall — the AVL proof's
functional layer crashed Z3 the same way — and it is the most important thing
to carry forward. It is not a Gno problem or a translation problem; it is what
automated separation-logic verification costs on a heap-heavy encoding. The
realistic responses are a leaner slice encoding (values rather than
permissions where aliasing can be ruled out), a newer Z3, splitting proofs
into smaller methods, or accepting weaker loop specifications. Choosing among
those is a bigger decision than any remaining feature on the list.

After them: the ghost language, so specifications are written in Gno rather
than passed through as Viper. Then the realm model, which is where the design
risk actually lives.

## A client proof, and what it cost

The GRC20 ledger invariant — total supply equals the sum of balances — is the
first proof here about a *client* of another package, and it needed three
things the tool did not have.

**A struct-typed field whose address is taken is a heap object.** `balances
avl.Tree` is a value field, and `led.balances.Set(k, v)` implicitly takes its
address. Encoded as an ADT it is a value, and a pointer receiver cannot name
it. A package-wide pre-pass now marks every field whose address is taken,
explicitly or by a pointer-receiver call, and gives it type `Ref`. The
narrow rule matters: fields nobody addresses keep the ADT, so nothing that
verified before changed. The copy case (`a.f = b.f` between addressed struct
fields) is still not handled — it would have to allocate and copy.

**A value receiver reached through a pointer copies.** `led.balanceOf(addr)`
on a `*PrivateLedger` passes `*led`, so the call builds the ADT from the
object's current fields. `signatureAt` does not index unexported methods;
`methodOf` does, which is where the fix went.

**Assumed contracts for imports.** Without them every call into a dependency
is a black hole and no client proof is possible. `assume func` declares one,
named exactly as the call sites name it — resolved through the method's own
receiver, since an aliased or promoted method belongs to the type that
declares it, not the one the author wrote. These are reported as PREMISES,
separately from a body we failed to translate: an author's premise and our
own failure are different admissions.

### The bug the proof found

`led.totalSupply += amount` translated to `led.totalSupply = amount`.
`AssignStmt` only ever distinguished `DEFINE` from everything else, so every
compound operator was dropped — 168 of them across the corpus. Silent, and
in the worst direction: a proof about that output is a proof about a
different program. An unknown assignment operator is now an error rather
than a guess.

This is the argument for proofs over tests in one line. No test of gnoprove
would have caught it, because the output still parsed, still type-checked,
and still verified — it just described the wrong program. It took writing a
specification that *depended* on the operator to expose it.

### Turning a comment into a checked claim

`TransferFrom` spends the allowance and then transfers, and a comment asserts
the transfer cannot fail. Proving it needed `assume pure func` — an imported
function declared as a Viper *function* rather than a method, so a
specification may name it. `address.IsValid` is left uninterpreted on
purpose: the proof does not need to know what validity means, only that the
check in `TransferFrom` and the check inside `Transfer` are the same term.

That `SpendAllowance` cannot disturb the balances is nowhere assumed. It is
never handed permission to them, so separation logic gives the frame for
free. This is the first place in this project where the permission discipline
paid for itself rather than costing.

The second silent-ish bug: `if x := f(); cond` dropped its init statement
entirely, in 183 places across the corpus. Unlike the compound-assignment
bug this one was loud — the backend reported an undeclared identifier, and
47 such lines were sitting in the error dump the whole time, read as a
front-end gap rather than the one-line omission it was.

### The hole the ref-field change opened

Making an addressed struct field a `Ref` quietly broke Gno's copy semantics:
`o.a = o.b` became `o.Outer_a := o.Outer_b`, which aliases. A later
`o.a.Bump()` would then move `o.b` too. Nothing in the output looks wrong,
and when both fields are heap objects it type-checks, so only a proof
notices. `testdata/refcopy.gno` is that proof, and with the copy disabled
the prover rejects it on the permissions: after the alias, `acc(o.a.n)` and
`acc(o.b.n)` are the same location and cannot both be held.

Three more shapes were wrong in the same way, all of them loud: reading a
heap-held field into a value local, passing one by value, and `o.a.n` using
an ADT destructor rather than a heap field. Each needed its own boundary
fix, and the spec translator needed the last one too -- the third time this
session that a rule was fixed in the code path and missed in the
specification path. A specification and the code it constrains disagreeing
about what a field *is* is the worst version of that mistake.

The audit that followed found no other silently-dropped AST field. `for`
handles Init/Cond/Post, `switch` handles Init and the type-switch binding,
`BranchStmt` always errors so its unread `Label` is harmless, and
`select`/`send`/`go` fall through to the unsupported-statement error.
`ReturnStmt.CopyResults` is unread and is a VM hint, not semantics.

Extending the same change to scalar fields found two more holes on the
pointer-to-struct boundary, which the audit above had not reached because
nothing in the suite dereferenced one. `*c = *d` was emitted as `c := d`:
in Gno that copies into the object the caller holds, in the output it
rebinds a local and the write is gone. It is silent, and the only reason it
surfaced is that the new encoding made the same line a parse error instead.
The other: `*p` on a `**T` was the identity, because the test for "points at
a struct" called `structNameOfGo`, which strips one pointer and so answers
"Counter" for both `*Counter` and `Counter`. `isStructValue` is the question
that was meant.

### Keeping the two translators honest

Three times in one session a rule was fixed in the code translator and
missed in the ghost one. That is the worst class of bug this project can
have: the specification and the code then disagree about what a field *is*,
and the proof is about neither.

`testdata/agree.gno` makes it checkable. Every function returns an
expression and promises, in a contract, that its result IS that expression.
The two sides go through different translators, so if they encode the same
Gno differently the generated `ensures` and the generated body differ
textually, and `check-agree.sh` diffs them. Nine constructs are covered:
heap field, value field, a value field inside a struct, a heap-held field
inside a struct, slice element, slice length, array element, string length,
and pointer dereference. All nine agree today.

It needs no backend, so it is cheap enough to run on every change -- which
matters, because the failure it catches is silent.

### Bit operations, and one more silent operator

`^x` in Go is a bitwise complement. `unaryOp` returned `"-"` for anything
that was not `!`, so it was translated as arithmetic negation -- silently,
and wrongly. Binary `|`, `&`, `^`, `<<`, `>>` and `&^` were emitted as
`a /* op? */ b`, which at least failed, but as an unattributed Viper parse
error rather than a message pointing at the line.

All of them now go through an uninterpreted `Bits` domain. There is no
honest definition for them over unbounded integers, so the functions say
nothing about their results -- which is sound, and strictly more useful
than refusing, because the rest of the function still translates. Both
operator tables now return "" for anything they do not know, and the caller
reports it against the source span.

## Closures: what the survey says, and the fork

Two different problems hide behind 522 errors.

**Calling a callback parameter** (366). `cb(node)` inside `avl.Node.Iterate`:
the function receives a callback and calls it. The value is a parameter,
opaque to the callee.

**Passing a literal** (156). `dao.children.ForEach(func(_ int, v any) bool {
stopped = fn(v.(*CommonDAO)); return stopped })`. Captures are common, and
they are often *assigned*, not just read.

The syntax is the easy half. The hard half is what a call through an unknown
function value may do to the heap. In separation logic a call touches only
what it is given permission to, so:

- give the callback no permissions and the model says it modifies nothing,
  while the real callback modifies whatever the caller could reach. Silently
  unsound -- the exact failure mode this project keeps finding in itself.
- give it everything and nothing is provable.

The sound middle is a **closure contract**: the author declares what the
callback requires and ensures, and the call site transfers exactly that.
That is what Gobra does, and no cheaper option survives scrutiny.

Monomorphising -- specialising a callee per literal passed to it -- is sound
and needs no annotations, but it does not help here. These are libraries:
avl's callbacks come from its users, not from inside avl, and the
higher-order plumbing crosses into extern code whose contract we do not
have. Specialisation has nothing to specialise against.

So the order is: lift literals to methods (sound in isolation, and the
prerequisite for everything else), then closure contracts, then calls
through a function value. Anything that skips to the end is guessing.

### Callback contracts

Callback types in this corpus are mostly *unnamed* -- `cb func(*Node) bool`
-- so a contract attached to a named type would cover only the public API.
It binds to the parameter instead:

    contract Visitor(n *Node) bool      <- declared once, in a ghost block
      requires acc(Mem(n), 1/2)
      ensures  acc(Mem(n), 1/2)

    // @ requires cb is Visitor         <- bound to this function's parameter

`cb(node)` then becomes `Visitor_call(cb, node)`, a method carrying that
contract, so the call site must hand over the footprint and gets it back.
Weakening the caller to `1/4` when the contract wants `1/2` makes the call
fail, which is how we know the footprint is transferred and not decorative.

The other half is the supply site. A pre-pass records, package-wide, which
parameter of which function is bound -- the literal that has to meet a
contract is written at the call site, possibly in another file -- and the
literal is then lifted carrying the contract's own clauses:

    read(n, func(m *Node) bool { return m.left == nil })

    method lit1(n: Ref) returns (res0: Bool)      <- the contract's names
      requires acc(n.Node_key, 1/2) && ...        <- the contract's clauses
      ensures  acc(n.Node_key, 1/2) && ...
    { res0 := n.Node_left == null }

The clauses are written against the contract's parameter names, so the
method carries those names and the body is renamed onto them rather than the
clauses onto it. A literal that wants more than the contract grants fails:
assigning `m.key` under `acc(n.Node_key, 1/2)` is rejected at the assignment.

Only two things may be supplied: a literal, which is checked, and a
parameter already bound to the same contract, which is passed through.
Anything else -- a named function, a variable -- is refused, because
entailment between two written contracts is not something this front end can
decide. So `cb is C` is an assumption about callers *outside* the package
only, and is reported under CALLBACKS rather than PREMISES, named by the
function whose parameter it is: two functions' `cb` are different callbacks.


### append, and why the slice is consumed

Gno's `append` does one of two things: write into the slice's spare capacity
and hand back a header over the same array, or move the elements to fresh
storage. Which one it did is not decidable from the header alone, and the
difference is observable -- `b := a[:1]; c := append(b, 9)` overwrites `a[1]`
in the first case and not in the second. That is a famous Go bug, so a model
that silently picks one would be exactly the kind of thing this front end is
built to refuse.

The way out is separation logic rather than a case split. `appendT` requires
the header **and the whole backing range up to the capacity**:

    requires forall k: Int :: 0 <= k && k < s.slice_cap ==>
               acc(aloc(s.slice_arr, s.slice_off + k).elem_Int)

Holding all of it means no other slice holds any of it, so nobody can see
which case ran, and the two become the same. The contract then consumes `s`
and returns a fresh `r` whose contents are stated with the existing view:

    ensures viewInt(r) == old(viewInt(s)) ++ Seq(x)

This costs a legal program: reading the old header after appending is
refused, which `bad.gno` pins down. It buys the dominant Gno shape for free
-- `var out []T` is a header with length and capacity zero, so appending to a
nil slice needs no annotation at all.

Capacity had to become part of the header (`slice_cap`) for any of this:
`make([]T, n, c)` now reserves `c` and the fresh memory runs to it, and
`s[lo:hi]` keeps `cap - lo`. `acc(s)` in the ghost language covers it.

One wrinkle worth recording. Stating contents with `viewInt(res)` in an
author's postcondition fails: Silicon consumes the postcondition left to
right, so by the time the view is evaluated the permission its own
precondition needs has already been exhaled. Element reads -- `res[0] == 1`
-- work, because a read after an exhale still has the snapshot. The view
belongs inside the model's contract, not in the author's.


### break and continue

These were refused on the grounds that "faking them with flags would change
what the invariant has to say". That was the wrong objection to the wrong
encoding: Viper has `goto`, and the translator was already using it for
`return` inside a loop. So a break is `goto brk_n` with the label after the
loop, and a continue is `goto cont_n` with the label *before* the post
statement -- put it after and the loop stops making progress.

Two checks before building it, because an encoding that quietly drops a
path verifies everything. A loop that breaks at `i == 3` must fail
`ensures r == n`, and `assert false` after the loop must fail. Both did, so
Silicon really follows the jump out rather than treating the tail as
unreachable.

Go's `break` inside a `switch` leaves the switch, not the loop. Since a
switch becomes an if/else chain, each clause gets its own frame and its own
label at the end of that clause; `continue` carries no switch label, so it
walks past the switch to the loop. A labelled break or continue is refused:
Go's labels are not in the encoding, and guessing which loop was meant is
the kind of thing that makes a proof about a different program.


### The builtins were the biggest blocker, and nobody could see it

The corpus report at `bad4d20` put "calling a function value is
unsupported" at the top with 372 functions. That read as higher-order code
being the wall. It was not. `append` 254, `new` 67, `recover` 37, `copy` 34:
the builtins had no case in the dispatch, fell through to the function-value
path, and collected a message about contracts. The number went 372 -> 202
the moment `append` landed, and the rest split off under their own names.

The lesson is about the error message, not the feature. A wrong diagnosis
in a report is worse than a missing one, because it gets counted and ranked
and then steers the work. An unsupported construct should always name
itself.

`copy` and `append(s, x...)` both take the destination for writing and the
source for reading. That is not a convenience: it makes the two ranges
disjoint, so `copy(s, s[1:])` and `append(s, s...)` are refused instead of
being modelled as though the overlap were not there.

### a, b = b, a

Found while reading the assignment path for something else: the translator
emitted `a := b` then `b := a`, so after a swap both held `b`. Silent, and
the output verified -- about a different program. 124 of the corpus's
parallel assignments; 18 of them read one of their own targets on the
right, which is where the difference shows.

The fix is what Go's semantics say: read every right-hand side into a
temporary, then assign. `bad.gno` carries a contract that only the broken
sequential encoding could satisfy.

## Three roads not taken

The limit on what this tool can promise is not the prover. Silicon never
sees Gno -- it sees the generated `.vpr`. So "this function is correct"
rests on a second claim nothing checks: that the Viper means the same as
the Gno. Every refusal here is a place where that claim looked shaky and
the translator stopped.

Three plausible answers to that gap all turn out to be wrong, and each
will be proposed again, so the reasoning is written down.

### Not a Gobra fork

Gobra is the same architecture: `// @` clauses in comments, Go translated
to Viper, Silicon underneath. The obvious move is to fork it and teach it
Gno.

The argument against is not Scala, and not that Gno diverges from Go --
those are costs, not reasons. It is that Gobra carries its own Go front
end. This translator parses with `gnolang.Go2Gno`, the same AST GnoVM
runs. A fork would put a second parser between the proof and the program,
and the distance between what is proved and what executes is the exact
distance this tool exists to shorten. A fork lengthens it.

What Gobra is good for instead: over the subset of Gno that is also valid
Go, it is a second, independently written model of the same constructs.
Running one annotated file through both and comparing verdicts is a cheap
disagreement check, and the image is already pulled. The limit is that two
models can be wrong in the same way -- especially where an encoding here
came from Gobra's papers.

### Not a second semantics in K

KEVM is the EVM's semantics written as rewrite rules; Kontrol proves
against it. It is the strongest soundness story in the field, and it works
because the semantics is an artifact separate from the prover: it can be
run as an interpreter, which is why it can be tested against
`ethereum/tests` at all.

It does not transfer. Ethereum needed KEVM because it had no single
executable authority -- a paper and five clients that occasionally
disagree. Gno has one authority, and it is GnoVM. Writing Gnolang's
semantics in K, Coq or Ott would produce a second definition that then has
to be reconciled with GnoVM: the same gap again, in a new place, after a
multi-year detour.

The part of K worth copying is not the formalism. It is that the semantics
sits apart from the prover and can therefore be interrogated. Here the
model exists only as Go code that emits Viper text, reachable only by
translating a whole file, so no harness can ask one question about one
rule. That is the real gap, and it is a packaging problem, not a
formalism problem.

### Not a translation derived from the evaluator

If the rules came out of GnoVM rather than being written by hand, the
model could not disagree with it. Two reasons that fails.

GnoVM is a tree-walking interpreter in Go, with caching, allocation, gas
and error handling interleaved with evaluation. Getting a declarative rule
out of that is not mechanical, so someone writes the extractor by hand and
the trusted step has moved rather than gone. Fewer places to be wrong,
which is a real gain, but not zero.

Worse, a faithful model would be useless. This translator finishes because
its model is abstract: `typeOf` is uninterpreted, traversal is assumed, a
slice is a header over a buffer. Those abstractions are why Z3 answers in
seconds instead of never. A faithful encoding of Gno's evaluator would be
enormous and the prover would drown in it. Abstraction is not a defect of
a hand-written model; it is what makes one usable, and it is a budget to
spend deliberately rather than a debt to pay off.

### What is left

What the three were trying to avoid is still true: the model is
hand-written and nothing outside it checks it. The answer is not a better
way of writing it but a way of confronting it, and the property wanted is
one-sided:

    for every program P and input I:
        behaviours(GnoVM, P, I)  is a subset of  behaviours(model, P)

Allowing more than the VM costs precision; allowing less costs soundness.
So the search runs in one direction only -- behaviours GnoVM produces that
the model excludes -- and it runs per construct, since `check-verbatim.sh`
stops at whole files. `docs/plan-evm-lessons.md` has the shape of that harness.
