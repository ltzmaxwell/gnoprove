# gnoprove: the specification language

The reference for what can be written in a `// @` comment. [docs/specs.md](specs.md)
is the tour, with worked examples on real code; this file is the grammar, the
expression language, every shipped module, and every refusal the translator can
print. The last two parts are generated from the sources and checked by
`check-specref.sh`; every Gno example here is run by `check-doc-examples.sh`.

A specification is Gno written next to the Gno it constrains. The translator
resolves its names against the real program and encodes it the way the code is
encoded, so a clause names fields as the source does and never the encoding.

## Clauses

An annotation sits on the line above the declaration, loop or statement it is
about. Several `// @` lines stack into one contract; a line that does not open
with a keyword continues the one above it, so a long clause can be wrapped.
Every line of a wrapped clause starts with `// @`, and the lines of a margin
clause stand at the margin. Where a line stands decides what it is about: an
`invariant` at the left margin is the package's or a type's, an indented one is
the loop's below it. So a clause that gofmt would move to or from the margin is
refused, and so is a comment line that reads as the rest of a clause and is not
read as one: a line right under the clause that begins with a sign, and one
further down that begins with a sign no list of notes begins with (`&&`, `==`, `<`).

```text
annotation    = "// @" clause
clause        = contract | ghost-stmt | slot | use | raw
contract      = ("requires" | "ensures" | "invariant" | "preserves"
                | "decreases") [expr]
              | "nopanic" ["if" expr]
              | ("requires" | "ensures") param "is" Contract ["(" ctx {"," ctx} ")"]
ghost-stmt    = ("assert" | "assume" | "invariant" | "fold" | "unfold"
                | "inhale" | "exhale") expr
              | "after" ghost-stmt
slot          = "slot" Contract
use           = "use" '"' module '"' [" " Type]
raw           = "raw" viper
```

A ghost declaration lives in a `/*@ ... @*/` block in the same file, ahead of
the bodies that use it:

```text
ghost-block   = "/*@" {declaration} "@*/"
declaration   = "predicate" Name "(" params ")" ["{" expr "}"]
              | "pure func" Name "(" params ")" Type {clause} ["{" expr "}"]
              | "assume func" ["(" recv ")" ] Name "(" params ")" [results] {clause}
              | "assume pure func" ["(" recv ")" ] Name "(" params ")" [results] {clause}
              | "contract" Name "(" params ")" "bool" {clause}
```

`predicate` with no body is abstract state the proof does not look inside;
`pure func` with no body is definitional, pinned by its postconditions. Both
are called like functions in a clause. A `pure func` **with** a body is the
ghost language's lemma: the body is the proof, its `ensures` the fact it earns.
Viper's own `lemma`/`function` keywords are not Gno, so they are reachable only
through `// @raw`.

Permissions, shares and the pool of expression forms are in
[Expressions](#expressions).

### `requires` and `ensures`

A precondition holds at entry, a postcondition at every return. `result` is the
declared function's result; with several, `result` is the first and `result2`,
`result3`, … the rest (`res0`, `res1`, … also name them). When a parameter or a
package-level name is spelled like one of these, a postcondition that uses it is
refused: rename that, or name the result. A clause that mentions a parameter means the value
passed in; the body may rename it freely.

A call that names the function checks each `requires` where it stands. Where no
call can check it, the function is refused: it is used as a value, run through
an interface, or run by the first value of a package variable. Test the
condition inside the function instead. What outside callers owe an entry,
another realm of the same run included, is printed on the `REQUIRES` line, with
what a ticket says beside itself: `owns(t.n)` says `t != nil`.

<!-- gnoprove: translates -->
```go
package clauses

// @ requires n >= 0
// @ ensures  result == n + 1
func Next(n int) int {
	return n + 1
}
```

### `invariant`

Inside a body, above a `for`, it is the loop invariant: it holds on entry and
is preserved by every iteration; above anything else it is refused. It reads the loop's own variables, as they are
before each round. The value of a `range`, the key of a map, and a key the body sets have no value there, so a rule
that names one is refused, and so is a rule in a body that names a variable of another block. At the margin of the file, with a type name
followed by `:`, it is a **type invariant**:

```text
type-invariant = "// @ invariant" Type ["(" binder ")"] ":" expr
```

Every exported entry that receives or returns a `*Type` owes it on exit; a
margin `invariant` with no type name is a realm invariant, owed by every
exported entry and every function literal, and established by package initialization: the initializers
of the globals it names run at the head of the last `init` (one is
synthesized when there is none), whose exit owes it. A predicate conjunct
`init` does not `fold` is assumed there and listed on PREMISES as `assumed
at genesis`, and it must grant nothing `init` already holds (asserted
first). An objects tree declared zero or `avl.NewTree()` starts empty.
The initializers are modelled only when every one of them, named or not,
is side-effect-free by syntax (literals, globals, pure builtins, imported
calls given no package state and no function value, and a call to a package
function of this file whose body is one `return` of such an expression calling
no package function and that takes no function or interface parameter, which
is inlined; the arguments must have the parameters' own types, no bare `nil`,
and what it returns the result's type). They run in the VM's order: a variable
after the ones it names, one name at a time in `var a, b = ...`. A global
declared without a value starts at its zero value, a slice as the empty header
(`testdata/initinline.gno`). Otherwise, as with variables that name each other,
or two `init`s beside an initializer that calls, the start is unknown: a sound
failure, never a false proof.
Every file of the package with code in it can break an invariant, so all of
them have to be in the run: with one left out, each invariant is refused by
name; the same goes for a `rule` and a `slot`. A pointer converted to another
type (`(*U)(t)`) is refused wherever it stands.
The binder is how the clause reads the type's fields. Outside code can copy a
`Type`, and the copy shares what its pointers, maps and slices lead to, so the
clause may read the object's own fields, whether a pointer or map is `nil`, a
slice's `len`, and an `avl.Tree` held by value, and nothing behind them.

The clause is also refused when a `Type` could change where nobody owes it:

- code takes the address of a field it reads (`return &c.count`);
- a second type, named or not, has the same fields, so outside code can convert
  one to the other;
- the package hands a `Type` on, to an interface method, a function value, an
  `any` or a `panic`, and may still write to it afterwards. A copy, or a fresh
  `&Type{...}` not touched again, is fine.

An entry that can panic after it has begun to write leaves the object half
changed for whoever recovers. That it does not is an assumption, printed on
PREMISES as `panics:`; `// @ nopanic` on the entry proves it.

<!-- gnoprove: translates -->
```go
package clauses

// @ invariant Counter(c): c.count >= 0
type Counter struct {
	count int
}

// @ requires owns(c.count)
// @ ensures  owns(c.count)
func (c *Counter) Bump() {
	c.count = c.count + 1
}
```

<!-- gnoprove: translates -->
```go
package clauses

// @ requires n >= 0
// @ ensures  result == n
func Sum(n int) int {
	s := 0
	// @ invariant 0 <= i && i <= n && s == i
	for i := 0; i < n; i++ {
		s = s + 1
	}
	return s
}
```

### `decreases`

A termination measure over the parameters that falls by at least one on every
recursive call or every turn of the loop. Bare `decreases` says the backend can
see termination with no measure, which bounds nothing; when in doubt, write one.

<!-- gnoprove: translates -->
```go
package clauses

// @ requires n >= 0
// @ decreases n
// @ ensures  result >= 0
func Count(n int) int {
	if n == 0 {
		return 0
	}
	return Count(n - 1)
}
```

### `nopanic`

A bare line on a function's contract. The claim is that the function returns
whenever its `requires` hold -- no reachable panic and it terminates -- or the
transaction runs out of gas or allocation; gas and the allocation limit are
outside what the tool models, and are named here so the claim is read as
written. The tool proves rows 1 (an explicit panic), 5 (division), 6 (a nil
dereference) and 8 (a type assertion); every other panic source is refused
rather than cut, and a loop or recursive call without a real `decreases` is
refused too. An int-to-float or float-to-int conversion is refused until the
prelude's round-trip axiom is guarded past 2^53 (T291). A measure a condition guards (`decreases n if c`) is refused,
because it bounds the work only where the condition holds. A range loop over a
slice, array, string or integer carries its own measure. A generated grant to a
pointer's fields is `x != null ==> acc(...)` so it cannot prove the nil check
for free, `==` on a type holding an interface anywhere (and such a switch tag
or map key) is refused, and a `goto` is refused: a backward jump is a loop with
no measure. A selector -- a field read or a value-method call -- that steps
through an embedded pointer field the source leaves implicit is refused too,
because only the root pointer carries a nil assert and a nil there panics.

`// @ nopanic if C` bounds the claim: when the requires and C hold on entry,
the function returns; every `ensures` still holds on every return, whatever C.
C is read once at entry (`npif_F`) with Gno's meaning, so its sized
arithmetic wraps as the VM's does (`a + 1 < 0` holds at MaxInt64); each row asserts `C ==> !panic`, and a
panic path outside C still ends where the VM panics. Type assertions, banker
`from`, realm write checks and every `-safety` check stay unconditional, and
termination is owed whatever C. C may not use `old`, `result`/`resN`, `acc`,
`reads`, `owns`, `Tree`, `raw`, `unfolding`, a quantifier, a realm value or a
non-pure call, and a pure function may not carry it. The line and the
certificate list `F if C`, C as written; a failure inside `npif_F` or a
function C calls drops F. A nopanic (or `nopanic if`) caller asserts
`npif_F(args)` right before the call, on the evaluated arguments and the state
the call runs in (`// nopanic: callee condition`); if it cannot prove it, it is
not listed. A caller that is not nopanic owes nothing: C is not a requires.
Globals C names join F's frame, and so every caller's.

The VM looks at what a call stored only when the call ends, and stops it if a
stored value holds a realm value, or something a private realm made. So a
nopanic function that keeps what it was given prints a line on PREMISES:
`nopanic: what Keep gets from x may be stored: ...`.

Ghost text in a nopanic body is an allow-list, so nothing the author writes can
cut the path to a panic. A `raw` line is accepted only as `assert E`,
`fold E`, `unfold E`, `label Ident`, or exactly one call `Name(args)`. The
whole line, call arguments included, is checked by a closed token set:
identifiers, numbers, strings, operators and brackets, with no comment marker,
no statement keyword, no `:=` or `;`, balanced brackets, a `[` only as indexing
(right after an identifier, `)` or `]`), and `{` only as a quantifier trigger
after `forall`/`exists`. No identifier in the line may name a Viper define. The
call must be a Viper `method` with a body and a `decreases` that is not `*`,
not `_` and not conditional, and whose whole declaration -- head and body,
transitively -- holds no `assume`, `inhale`, `goto`, `label` or macro, and no
`[e1, e2]` inhale-exhale. A translated Gno function is never a raw lemma,
because Gno calls go through the clause's own allow-list. Every other raw line
-- an `exhale`, `invariant` or `after`, a loop, `goto`, assignment, macro or raw
contract clause -- is refused wherever it sits in a package that carries the
clause: in a nopanic body, in a sibling function's body or contract, or at file
level, and including an untranslated body where no ghost statement would see
it. The ghost statements written without `raw` (`assert`, `fold`, `unfold`,
`exhale`, `label`, `invariant`, `decreases`) stay available, and
`decreases`/`invariant` on a `for` loop are loop specification, not raw text.

A file carrying the clause may not declare Viper of its own: an author-written
`/*@` block that holds a method, predicate, function, define, domain, axiom or
field is refused, and a `/*@` block written inside a nopanic body is refused
rather than dropped. Lemmas, predicates and ghost functions a body names must
come from a shipped specification module or the generated encoding. A /p
package's own package-level variable may not be written from a nopanic body --
the VM panics on it and no realm stamp names it -- while a realm global keeps
its write check.

A ghost line that calls a pure function whose postcondition nothing checks (a
bodiless one with an `ensures`, or a recursive one without a real `decreases`)
is refused; every ghost function, raw lemma and speclib predicate a nopanic
body uses is a callee for the report below.

Float equality is not Viper's `==`: it is an uninterpreted `fEq(a, b): Bool`
with no reflexivity axiom, so `x != x` is not proved false while a NaN makes it
true on the VM. `==`/`!=` on a struct or array holding a float, and a switch
whose tag holds one, compare float parts through `fEq`; a shape `fEq`
cannot encode (an array longer than 64 elements, an array of structs) and a map
with a float key are refused in every mode. A conversion to float32, a float32
literal and a float32 arithmetic result are wrapped in `fRound32(x)`, which has
no axiom `fRound32(x) == x`.

Interface `==` with both sides interfaces compares each dynamic type the file
names through the rules above; any other dynamic type (one from another
package, reached through its API) goes through `ifaceEqU`, which only says
values of different types differ. `Ref ==` stays only where a side is nil, a
non-float basic value or a pointer, so `err == ErrX` for an `errors.New`
sentinel still proves (premise: it holds a pointer). A struct or array with
an interface part of any type (`error`, a named interface) compares that part
the same way, so `p == p` proves for `P{ErrX}` with `ErrX` an `errors.New` of
the file's own package, but not for `P{io.EOF}`, a sentinel from another
package or a parameter; an array of such structs is refused. A map key keeps
Viper equality on its interface parts (a known gap). In a contract, `==` on
interfaces and structs is Viper's own: "the same object" (T296, T303).

A nopanic body also refuses encodings that are consistent but say something
false about the VM: `==`/`!=` on a struct or array holding a blank `_` field;
a conversion between distinct named struct types or
their pointers; and any type assertion or type switch when two types in the
file share one tag (`nopanic: type tag collision between X and Y`). A range
loop reads its subject from a snapshot taken before the loop, as the VM
evaluates it once. A compound assignment is checked as the expanded
`l = l op rhs`: `a <<= n`/`a >>= n` assert `n >= 0`, `a /= b`/`a %= b` assert
`b != 0`, and `m[k]++` is refused as a nil map write. A store through `*p`,
`p.f` or `a[i]` carries the same nil and bounds assert as the load, whatever
the stored value's size.

**Order inside one statement.** Before translation (`plain.go`), a statement
that reads something a later call in it may change is split, in the VM's order:
`r = f(c.N, c.Put(1))` becomes `pg1 := c.N; r = f(pg1, c.Put(1))` on the same
line. Where Go text cannot show that order (a loop condition, an `else if`, a
struct the VM copies only once the whole list is read), the statement is
refused: put its parts on lines of their own.

Calls resolve through the type checker's own objects: a package-level function
is a call, while a function variable or an interface method is refused. Taking
a value-receiver method value on a pointer asserts `p != null`, as calling it
does. The `NOPANIC` report line prints each proved function, the `requires` the
tool generated for it, and `(vacuous)` when its `requires` is `false` or, under
`-vacuity` (and in a certificate), when a `nopanic if C` has a C that cannot
hold together with the `requires` (the probe `assert !npif_F`); without
`-verify` it says the functions translated rather than that they were proved.
The line and the certificate drop a function unless every nopanic callee,
lemma and ghost function it relies on is listed or verified as well. A
certificate records the list only from a run with no timeout, exception or
unattributed failure, and `-recheck` compares the list. Before either prints a
list, the tool adds a method asserting `false` to a copy of the encoding and
runs it: if that verifies, the encoding contradicts itself and the report says
`NOPANIC: none (encoding proves false)` instead.

<!-- gnoprove: translates -->
```go
package clauses

// @ nopanic
// @ requires b != 0
func Half(a, b int) int {
	return a / b
}
```

### `assert` and `assume`

Ghost statements, placed before the statement they sit above. `assert` is
checked; `assume` (and `inhale`) is taken on trust and reported on PREMISES as
`<Func>: <the clause, or its // reason> (assume)`, so a certificate lists it and
`check-untested.sh` wants an oracle or an ALLOW reason for it. `fold`/`unfold`
open and close a predicate, `inhale`/`exhale` are the raw permission moves, and `after <stmt>` places a ghost statement after
the `return` below it, once its operands have been read; above any other
statement it is refused.

A rule is about a line. Two statements that begin on the line below a rule, or
two loops that begin on one line, are refused: put each on its own. Blanks in a
rule are plain spaces and tabs; any other blank is refused by its number.

<!-- gnoprove: translates -->
```go
package clauses

// @ requires x != 0
// @ ensures  result == x
func Copy(x int) int {
	// @ assume x > 0
	return x
}
```

<!-- gnoprove: translates -->
```go
package clauses

// @ requires x > 0
// @ ensures  result == x
func Abs(x int) int {
	// @ assert x > 0
	if x < 0 {
		return -x
	}
	return x
}
```

<!-- gnoprove: translates -->
```go
package clauses

type Node struct {
	next *Node
}

/*@
predicate Mem(n *Node) {
	owns(n.next) && (n.next != nil ==> owns(Mem(n.next)))
}
@*/

// @ requires reads(Mem(n), wildcard)
// @ ensures  reads(Mem(n), wildcard)
func Step(n *Node) bool {
	// @ unfold reads(Mem(n), wildcard)
	return n.next == nil
}
```

### `use`

Pulls a shipped module (or one under `-speclib`) into the file. The clause is
file-scoped and is not part of the contract above which it happens to sit; the
grammar is `// @ use "avl/ledger"`, and a module written over a type parameter
takes the type after the quoted name. `gnoprove -speclist` names every shipped
module; [Modules](#modules) lists what each declares.

A quoted Gno import path imports that package's own API instead:
`// @ use "gno.land/p/nt/grc721/v0"` declares the exported functions and
methods a clause calls, as uninterpreted pure functions, and replaces the
module its import would imply. The premise that they are reads is the
author's; a call in a body still promises nothing, so its effects are
forgotten.

A model such as `avl/ledger` says what every stored value is: there, an int64 of
at least 0. That holds while only the model's own contracts write the tree. So a
library call without a contract that may write one is refused, and so is a call
that may run code of others while they may hold a tree this package reads.

<!-- gnoprove: translates -->
```go
package clauses

import "strings"

// @ use "std/strings"

// @ ensures result == strings.Contains(s, s)
func Has(s string) bool {
	return strings.Contains(s, s)
}
```

### `slot` and `is`

`// @ slot C` marks an unexported function-typed field or package-level
variable: every store into it owes the fit to contract `C`, and a call through
it goes through the contract. An unmarked one refuses a stored function by name.
`is` binds a callback parameter to a contract, and with it the right to call the
callback; the contract's first parameters are the context the call supplies.

<!-- gnoprove: translates -->
```go
package clauses

type box struct {
	// @ slot Check
	fn func(int) bool
}

/*@
contract Check(x int) bool
  ensures result == (x > 0)
@*/

// @ requires b != nil
func (b *box) Run(x int) bool {
	return b.fn(x)
}
```

<!-- gnoprove: translates -->
```go
package clauses

type Node struct {
	key int
}

/*@
predicate Mem(n *Node) {
	owns(n.key)
}

contract Visit(n *Node) bool
  requires reads(Mem(n))
  ensures  reads(Mem(n))
@*/

// @ requires reads(Mem(n))
// @ requires cb is Visit(n)
// @ ensures  reads(Mem(n))
func walk(n *Node, cb func(*Node) bool) bool {
	return cb(n)
}
```

### Code the VM reads another way than Go

The checker finds names as Go does, so code in which the VM finds another thing is refused, in this package and in
the libraries it uses. That is a receiver not written `T` or `*T` with the type's own name (`*(T)`, or a second name
of `T`), and a name inside a loop `for x := ...` that Go and the VM take for two different variables called `x`:
`for x = range l` there sets the `x` outside the loop on the VM. Give the inner variable a name of its own.

### Ghost declarations

Predicates, pure functions, assumed contracts and callback contracts are
declared once and bound or called many times. An `assume func` states what an
imported function promises, and nothing checks it: every run reports it as a
premise. A method's contract is written with a Gno receiver, `assume func (t
*avl.Tree) Set(key string, value any) bool`, and the clauses follow on indented
lines. A call to an `assume func` of a library (a `p/` or stdlib path, never a realm)
whose arguments are basic values or pointers to this package's structs of such
fields does not re-enter even when a function value of ours was made an
interface: the contract is the call's whole effect, and a library keeps no value. Every static call into a `/r/` package outside init re-enters (the three-realm rule):
a third realm that imports this one may have left code in the callee that calls back,
so after it the model forgets what an exported function can reach, as after an interface call.
In init the rule applies once a function value of ours has gone into a realm (or an interface): another realm may run it.
A predicate that says what a field holds (`acc(t.n) && t.n == 0`) is forgotten too. A method value whose contract
says so keeps the ticket for the field, but not what the field held. A claim about a hidden field no checked code
sets after the struct is built (`setonce.go`) stays, since nothing can change it.
A rule that names a hidden field of a library's type is refused, unless a shipped model of that type is about its
fields: the library may change it at any call, and its promises do not say so.

**Exported variables.** Outside code can take the address of a realm's exported variable, and a library value or
closure that holds it writes with the authority of the realm that runs it, so every exported variable of a realm is
forgotten at each re-entry point. A `/p/` package's variables are frozen once it is deployed: a function of its own
that may write one after the start is refused (`afterstart.go`), and with no path given it is outside the tested
range. The VM runs a method on a library's start value, or a function such a value holds, as that library, which may
write only what it makes itself: handing it more to write is refused, and so is a realm that keeps what it made. The
path is the one in gnomod.toml, whatever a `// PKGPATH:` line says. A file with no
`// PKGPATH:` line and no gnomod.toml is read as a library, and the output names the exported variables taken as fixed
(`READ AS A LIBRARY`), unless it can only be a realm: it declares a crossing function, imports a realm, or lies in a
`gno.land/r/` folder.

**The exposed set** (gnoprove-realms.md §3), in realm code, is a flow-insensitive points-to fixpoint per package:
abstract objects (allocation sites, each package variable's own storage, `ext` for what came from outside) flow
between cells (package variables, every function's parameters, receivers and results, objects' fields and contents)
by every assignment, initialiser, tuple assignment, range, call (own functions bound argument to parameter, a `/p/`
call may store any argument, its receiver included, into another's contents and return any of them, unless an
assumed contract bounds its frame (then only into the receiver, and its contents come back); `/p/` code runs
under the realm's context, so it reaches the exported fields of the realm's own objects, never an unexported one),
and return; `&x` points to x's cell, so `*p = v` reaches x; an entry called from
outside is its own copy, so what it allocates for an outside caller is not the realm's own object. An expression or
statement shape the walker does not model sends its operands out: unknown means out. Named results reach the
results on any return, a type switch binds its value, a call through a function value returns what its literal or
function returns, a promoted field is read and written through its embedding, and `&o.f` points to that field; a struct or array held by value (a field, an element, a local) is an object of its own, part of the one holding it, so `g.In.P = p` and a read of `g.In.P` meet (T110, `c110b-*`). Each `append` allocates a fresh backing array holding the old contents and the new elements, and `copy` into an empty destination one (`c110c-*`). A held `/p/` or unnamed object holds `ext` in every field (its holder may write them, borrow rule #2), a held or library-called literal gets `ext` in every parameter, and whatever is stored into an outside object leaves with it (`c110d-*`). A name resolves as go/types resolves it: a parameter or local named like a package variable or function is that local, in the flow and in a call's translation (`c110e-*`). Every sub-expression is evaluated, a number's or a
boolean's included (a call inside one is wired); a multi-value call's results are spread over the parameters, a
variadic parameter is a slice holding its arguments, a map's keys are its objects too, a callback handed to a
library call is shown the receiver's contents and the other arguments, and an interface call is bound to every
own method of that name, and over a `/p/` object to the library rule; a positional struct element fills its declared
field; a called method value runs its method on the receiver it carries; a library constructor may keep its
arguments; a test walks every fixture and `testdata/real` file and fails on
any expression, argument, map key or callback the walker did not wire. Exits: an entry's results, an exported
variable, an argument of a realm or dynamic call, and from a frame a literal's captures, `&x` and a method value's
receiver handed out. A method call hands its receiver out unless the body only reads plain values through it. In a
body with no loop, `goto`, `defer` or literal, a receiver handed out in a later statement is still kept at an earlier
call. Every object an exit reaches is exposed, through any field or content of a `/p/` or unnamed
object and through the exported fields of the realm's own types; an exposed own object is also the receiver of its
type's exported methods (borrow rule #1: they run under the realm for the holder), and a held function value or
literal is called by the holder, so its results (and a literal's captures) are exits, to a fixpoint. One `EXPOSED` line
names each with a witness path and how it left (`tree (returned by Ledger)`, `box (stored into tree by Add
(returned by Ledger))`, `x (captured by the literal at v.gno:16, handed to c1.SetClosure)`). At every re-entry
point, and at a call to a function of this package that reaches one, the frame's handed-out closures are lent
(their captured cells come back unknown) and its handed-out locals' slots are forgotten; what an exposed object
of a `/p/` or unnamed type holds (Ew) is forgotten too, besides what an exported function can reach; everything
else is kept, and the invariant is assumed again. A realm invariant whose terms reach an Ew object is refused
(`unsupported: invariant ... names ..., which left the realm by ...`): a holder may change it between
transactions with no entry running (borrow rule #2). An `ensures` of an entry may name one: at its return it
holds, and the next re-entry forgets it. A `/p/` method with a spec-module contract stores and returns only
what its contract says: a premise, which the module's oracle tests on the VM. An object a caller passed in stays the
caller's to write: a direct `m[0] = 1` on an unnamed slice, map or pointer, a method of a `/p/` type, or, for a type
of ours whose fields are all exported, a write through the caller's own struct it was converted from. An invariant
naming a variable that may hold one is refused (`unsupported: invariant ... names ..., which may hold an object a
caller passed in ...`; `oracle/realms/chalfresh` shows it on the VM): store a copy. A variable that may hold `ext` from
a library result, a realm call's result or a holder's write is refused too (`..., which may hold an object from another
realm ...`). Besides the values it follows, the rule asks the types alone (`typeout.go`): an object of a `/p/` or
unnamed type is out when an outsider can reach that type from an exported signature, an exported variable, another
realm's name or a call that may run another realm's code. A private variable whose every use is a harmless shape is
exempt (`confined.go`). Known limit: the analysis is context-insensitive (one cell per
parameter and allocation site) except that an entry called from outside is its own copy. A permission-only `requires` of an entry over package state is an
assumption no caller can establish: REQUIRES lists it with its `// assumed at entry:` reason, or `(no reason given)`.

**Lifted literals carry entry permissions** (T123). The inference that gives a named function `requires`/`ensures
acc(globals().glob_x[, 1/2])` for each package variable its body reaches (full where it writes, `1/2` where it
only reads, together with the slice-header, struct-field and element terms of T107a/T107d/T119) runs over a function
literal's body too: the terms join the literal's `requires`/`ensures` after its `ClosureEnv(fval) && closureTag(fval)
== N` clause with the same shares. The fnvalue trampolines forward the same terms per tag
(`closureTag(fval) == N ==> acc(globals().glob_x)`), so a caller that holds the globals at the call keeps them after
it, and a literal whose body touches a variable the enclosing exported function never held still fails at the call,
not vacuously.

**Inferred owned clauses** (T110), in realm code translated as a whole package (a file translated without its
siblings infers none: their flows and calls are unseen). An own object is one the realm's code allocated (a literal,
`new`, `make`, a variadic slice) or a package variable's own storage; `ext`, a library call's result and `&x` are not.
A pointer to the realm's own package variable (`&x`, and `&x.f` of one) is stamped at the address-of
(`inhale rlm(&x) == 1`), so a store through it is an own-context write; a pointer loaded back from own package
storage whose targets are all such cells is stamped at the load too (`inhale rlm(p) == 1 // into own package
storage`), and a field whose address is taken carries its cell whole, so the store through it has permission. At a call that auto-addresses a struct-valued own package variable, or passes an own pointer package variable whose cell holds only own sites, the variable's stamp is inhaled before the call in every function (`inhale rlm(globals().glob_g) == 1 // an own package var`, T119), so the callee's inferred `owned` precondition is discharged. A local whose address escapes into package state is stamped the same way: the allocation is the realm's, so the stamp survives the store into an element and the load back (T107d). A pointer local `p := &s` of a struct-valued package variable is an alias for the variable's location, so a field write through `p` carries the variable's field permissions.
An own function whose pointer result cell holds own objects only gets `ensures owned(result)`, assumed after each call
of it (`inhale rlm(r) == 1 // inferred: ensures owned(result) of get`), unless library code may have filled the cell
with an object the flow does not track (its frozen package state): a read of an object a library call was handed, or
of what it reaches (a library method's receiver included), a callback's parameter, an interface call's result, and what
copies them. A call through a function or method value carries its arguments into the parameters of every literal,
function and method the value may hold (`c110-litcap`: a closure storing an outside pointer into a captured local). A function writing through a pointer parameter
owes `requires owned(p)`: of the realm's own type in any function (T102), of any other non-foreign type in an
unexported helper, asserted at every call, a call through a function or method value the points-to result says may
run it included (`assert rlm(r) == 1 // inferred: owned(p) of helper, which this call may run`). Nothing is inferred
for a helper some way into which asserts nothing: its function or method value is exposed (an outside holder passes
`ext`), it is a library callback, an interface call may run it, a method expression, a variadic one, or it reassigns
`p`. A local a loop reassigns and writes through, whose cell holds own objects only, keeps `invariant owned(x)`,
checked. An `INFERRED` line lists each clause, and a failure on one names it (`(inferred: owned(p), which helper
owes)`); the certificate carries them in `inferred`. Pinned by `testdata/realms/chal-getter`, `chal-getter_bad`,
`chal-getter_fv` and `chal-getter_fv_bad`. Ownership is not permission: an unannotated helper, getter or loop still lacks
the field permission its writes need (`chal-getter`, `chal-getter_fv` fail only on `insufficient permission`), and
`chal-getter_ann` states it as the author would (`owns(p.Bps)`, `ensures result == box`) beside the inferred clauses.

**The write check and its order** (T108). Every write check names the reference the write is checked on -- for a slice
its header, never `.slice_arr`, since reading a field would need the very permission the check is there to precede --
and it is the first thing evaluated for that write, before the statement that needs permission to the location. A
function with no contract therefore fails at the stamp check (`FAILED-WRITE`, the VM's panic) rather than at a
permission it never had, which is what lets an imported realm's foreign write be reported (`c108-import-write`,
`c108-writekind`). A write to a field of a value whose type is another realm's is the type axiom's: the assert is
`rlm(o) == ctx` with `rlm(o)` fixed to that realm, so it fails by construction. Only where the assertion sits and
which reference it names changed; the condition it asserts did not.

**Writes through a `/p/` call** (T107c). A contract-less `/p/` or stdlib function or method runs under the caller's ctx, so it may write the object it is handed, and the VM refuses a write to another realm's object. At such a call, every pointer, slice, map or tree argument whose cell may hold a foreign object (`ext`: a realm call's result, a value read from another realm's variable, a `/p/` object a holder may have written, a non-crossing parameter from another realm) asserts `rlm(arg) == 1` (`a /p/ call may write its argument <arg>: the VM rejects a write to another realm's object`), and so does the receiver when its type is not the one that borrows the receiver (a `/p/` method on another realm's object borrows it and owes nothing). The assertion is emitted only when the Viper encoding holds the argument as a Ref (a pointer, slice, map or tree), never for a struct value, a basic value, a string or an interface holding a value, and never for `ext:fresh`, an entry's argument (T115): the realm that stores a new one owns it, and a stored one of another realm makes the write panic, which the reading "if it returns" allows. A library result (a fresh, unreal object), an own allocation (even one handed out: it still carries this realm's stamp) and an empty cell are not foreign and are never asserted. The assertion carries a `// write check:` comment, so a failing one is reported as the VM's panic at that write. The same is asked, field by field and element by element, of each object held inside a receiver or an argument, for the kinds of object the callee may write (`writekinds.go`). A dot call on another realm's object asks it against that realm, `rlm(x.f) == rlm(x)`. Contents the caller has no permission to read fail the check, since they may be anyone's (FP-57). A place that may hold another realm's object and that no check can name is refused (`... which may be another realm's object and has no form a check can take`): a silent pass is never the default. What another realm hands to a function literal of ours counts as foreign, and so does what a library lends to one (`ext:lib`). `scripts/check-foreign-grid.sh` generates every way to hold, reach and write such an object, up to a depth, and requires a refusal or a check for each case the VM panics on. A callee with a spec-module contract, and a standard-library function the hand-written stubs model (`strings.Join`, `strings.Split`, `strconv.*`), is governed by that contract and gets no assertion. A write-through scanner (`writes.go`, shared with T107b) proves that a `/p/` callee whose body, transitively, never writes through the parameter needs none, so a read-only `/p/` function handed a foreign pointer verifies. The same scanner also proves when a `/p/` callee returns a closure (or a local function value holding one, transitively) whose body writes through a captured parameter: the closure carries the authority of the realm whose call created it, not the realm that stores or runs it, so the creating call owes the same assertion, `rlm(arg) == 1` (`the closure returned by <callee> may write its argument <arg> with this realm's authority: the VM rejects a write to another realm's object`). The certificate carries a WRITES-THROUGH line naming the callee and the argument. Pinned by `testdata/realms/c107c-launder-direct`, `c107c-launder-recv`, `c107c-launder_ok`, `c107c-readonly_ok`, `c107c-libresult_ok` and `c121-closureauth*`.

**Frames** (T120). In realm code the translator tracks realm identity as an uninterpreted
`frameOf(r): Int` (gnoprove-realms.md §2). Every crossing function (first parameter `cur realm`)
mints a fresh frame id `top` and inhales `frameOf(cur) == top`; every other function, method and
closure body takes a ghost `top: Int` from its caller. `cross(r)` translates to
`assert frameOf(r) == top // cross: r must be the topmost crossing frame's cur`; `cur.Sub(name)`
returns a realm value with the same `frameOf`; `r.IsCurrent()` is `frameOf(r) == top`. A realm
value held in a struct, a closure environment or a package variable keeps its `frameOf`: the id is
a property of the value, not of the scope that holds it.

**Previous and origin** (T122). The other realm methods are frame relations too, read by the frame
model rather than the opaque `std/realm` stub. `r.Previous()` is `framePrev(frameOf(r))`, a copy of
the realm value the frame that minted `r` was called with (`framePrev` of the tx root is the nil user realm); `r.PkgPath()`
is `frameRealmPath(r)`, `r.Address()` is `frameRealmAddr(r)`, and `r.IsUser()`, `r.IsUserCall()`,
`r.IsUserRun()` and `r.IsCode()` are the predicates `frameIsUser(r)`, `frameIsUserCall(r)`,
`frameIsUserRun(r)` and `frameIsCode(r)`, with the same definitions the shipped `std/realm` stub carries
(`frameIsUserCall`/`frameIsCode` from `frameRealmPath`, `frameIsUser` as their union, and a user realm's previous nil).
`cross(c)` hands the callee a copy of `c`: `cur.Previous()` there has `c`'s path, address, user class and
previous realm, but it is not `c`, and nothing says it is current (the VM: it never is). For a package that loads `chain/banker`, a crossing entry also inhales the
banker origin credit: the keeper credits the message's coins to the target realm before the call
(banker: origin credit), so `coinbal(cur.Address(), d) >= originSend().AmountOf(d)` and `originSpent(d) == 0`
when the previous frame is the user call. The runtime/unsafe frame stubs read the same relations:
`PreviousRealm()` is `framePrev(top)`, `CurrentRealm()` is the realm of the topmost crossing frame,
and `OriginCaller()` is `frameRealmAddr(frameOrigin(top))`, the user realm at the root of the chain. In a
specification a realm method call translates to the same expression as in the body, so a `// @ requires`
and a body read agree. The unsafe builtins themselves are not callable from a clause (they have no pure
contract), so `std/realm` declares `currentRealm()`, `previousRealm()` and `originCaller()` as the pure
words for them: each translates to the three expressions above, and a clause and the body's own read agree.
A declaration with no ghost top -- a pure function -- cannot name one, and such a call is refused.

**The exposure generator** (`exposure-gen`, run by `sh gen-exposure.sh`) checks the exposed set against a
grammar of shapes rather than against hand-written challenges: one victim realm whose invariant names an avl
tree, crossed with a catalogue of literal forms, bindings, containers, call forms and escape routes composed to
depth 2 (fixed seed), each fixture with its VM filetest. A fixture gnoprove accepts that the VM breaks is a
MISS; `oracle/EXPOSURE_GEN` lists the counts, every MISS by finding, and the controls (the tree never leaves),
none of which may be refused. The holes it found (T111), an own-typed object handed out whose method returns
an unexported field (F1) and a function literal returned through an own function (F2), are closed (T112): it reports
`misses: 0`, and is the gate for the exposed set. `ci.sh unit` runs the translation half and fails on a fixture
accepted that the file does not record.

**The dynamic exposure oracle** (`sh check-exposure-dyn.sh`, T113) checks the static exposed set against the VM's
object graph rather than the generator's translation shapes: it runs every `oracle/realms/*` filetest with
`test.RunFiletest`, keeps the transaction store, and walks the stored objects from each object the transaction
leaves reachable from another realm. Every reached object whose owner chain lands on the realm under test is a
dynamic exposed unit, and each must map to an `EXPOSED` entry (by the package variable the witness hangs off and
the field/index path the walker followed). A unit with no entry is a `MISS`; an entry never observed dynamically
is recorded as over-approximation, and a realm whose analysis is refused is unchecked rather than a miss.
`oracle/EXPOSURE_DYN` records the per-scenario and total counts (`misses: 0`); `ci.sh unit` runs it, and it needs
no prover.

**The filetest corpus** (`sh check-filetests.sh`, T104b) scores the realm model against gno's own interrealm
tests: every `gnovm/tests/files/zrealm*.gno` and `*cross*.gno` of the pinned tree (one `-realms` directory each,
its imports resolved as the VM's filetest runner resolves them, `gnovm/tests/stdlibs` and `filetests/extern`
included; the imported `/r/` packages proved once each) and the realms of the 7 `interrealm_*.txtar`. Each verdict
(REFUSED, FAILED-WRITE, FAILED, VERIFIES) meets the file's expected ending: an ownership panic of the VM (`readonly
tainted`, `illegal conversion`, `cannot allocate`, `cannot cur-call`, `cross: rlm`, `cannot persist realm value`,
`immutable post-init`) or a clean run. AGREE: the panic meets a failing write check or a realm-model refusal, or a
clean run meets no failing write. DISAGREE: a panic the tool does not report (a soundness candidate) or a failing
write the VM allows (an over-strict one). OTHER: an expected error of another kind, or a refusal outside the realm
model. A txtar is scored one row per realm file it contains, the expected kind going to the realm the VM's message
names, and where a filetest's `// Error:` names a `file.gno:LINE` the failing write must be blamed at that same line.
A conversion that cuts the path is reported as a `CUT` at its site, which scores AGREE with `own:conversion`; the five
known-open borrow-rule-#2 loopholes listed in `filetests/loopholes.txt` are OTHER (the model follows the spec), never
DISAGREE or AGREE (T107d).
`oracle/FILETESTS` lists every row and every DISAGREE; `-ci` (in `ci.sh unit`) is translation only and fails
when a row's refusal drifts from the file.

<!-- gnoprove: translates -->
```go
package clauses

/*@
predicate NonNeg(c *Counter) {
	owns(c.n) && c.n >= 0
}

pure func Twice(x int) int { x * 2 }
@*/

// @ requires reads(NonNeg(c), wildcard)
// @ ensures  reads(NonNeg(c), wildcard)
// @ ensures  Twice(c.n) >= 0
func Bump(c *Counter) {
	c.n = c.n + 1
}

type Counter struct {
	n int
}
```

<!-- gnoprove: translates -->
```go
package clauses

import "strings"

/*@
assume pure func strings.Count(s string, sub string) int
  ensures result >= 0
@*/

// @ ensures result >= 0
func N(s string) int {
	return strings.Count(s, s)
}
```

### `raw`

The escape hatch: `// @ raw <Viper>` passes the rest of the line through
verbatim, and a `/*@raw ... @*/` block passes a whole block. A raw assume is
still reported as a premise, named by the `// reason` after it. A clause that
fails to translate is reported, never silently passed through. A raw call of a
function of the program runs in the proof only, and is printed as a premise
(`F: five is called here in the proof only (raw call)`). Above a
function a raw line is a whole `requires`, `ensures`, `invariant` or
`decreases`: text that would go on with the line above it is refused.

## Expressions

A clause expression is one Gno expression, translated against the real types.
Below is what the translator accepts; anything else is refused by a message,
listed in [Refusals](#refusals).

```text
expr        = quantifier | foreach | unfolding | implication | gno-expr
quantifier  = ("forall" | "exists") Name Type "::" [{trigger}] expr
foreach     = "for each" (Name | Name "," Name | "key" Name) "in" expr
              ["where" expr] ":" expr
trigger     = "{" term {"," term} "}"
unfolding   = "unfolding" expr "in" expr
implication = expr "==>" expr
gno-expr    = Gno expression: literals, names, fields, indexing, calls,
              unary "!" | "-", binary "||" "&&" "==" "!=" "<" "<=" ">" ">="
              "+" "-" "*" "/" "%"
builtin     = "acc" "(" loc ["," permission] ")" | "accAll" "(" slice ["," permission] ")"
            | "old" "(" expr ")" | "len" "(" x ")" | "cap" "(" slice ")" | "has" "(" map "," key ")"
            | "ite" "(" expr "," expr "," expr ")" | "view" "(" slice ")"
            | "any" "(" expr ")" | expr "." "(" Type ")"
permission  = fraction | "write" | "wildcard" | "none"
sugar       = "owns" "(" loc {"," loc} ")" | "reads" "(" loc {"," loc} ["," permission] ")"
            | "ownsAll" "(" slice {"," slice} ")" | "readsAll" "(" slice {"," slice} ["," permission] ")"
            | "held" "(" t "," k ")" | "object" "(" t "," k ")" | "balance" "(" t "," k ")"
            | "total" "(" t ")" | "unchanged" "(" expr {"," expr} ")"
            | "MaxInt64" | "MinInt64" | "result" | "result2" | ...
```

- **Operators.** Boolean and integer operators mean what Gno means. `==>` is
  implication and may nest. Division and remainder are Gno's
  (truncating, not Euclidean), and `+` on strings is concatenation. A float is
  an uninterpreted value: comparisons and arithmetic on one go to the domain's
  functions, and a float equality only means equality. Shifts, `&`, `|`, `^`
  and `&^` are not in the language (see [Refusals](#refusals)).
- **Quantifiers.** One variable per `forall`/`exists`; nested ones of the same
  kind are one quantifier. A trigger is mandatory unless the body has a term
  the prover can infer (a permission over slice elements is the exception):
  without one the clause is refused, because an untriggered quantifier is a
  gamble on the prover's inference. The variable takes only the values its type
  has, so `forall k uint8` is about 0 to 255; `forall k int` is about every whole
  number, which asks for more. The prover does not tell a string from a list
  of numbers, nor what an address is of. So where a `forall` is taken as given
  (a `requires`, an `assume`, a callback's promise), one over strings needs a
  trigger that has the variable as the argument of a function or the key of a
  map (`{has(m, k)}`, not `{len(k)}`), and one over pointers, slices, maps or
  functions is refused.
- **`old(e)`** is the value at entry, in postconditions. It is about memory, not
  variables: in a body, `old` of a local, or of a parameter the body assigns, is
  refused, and in a function literal, which runs later, wherever the set stands.
- **`for each`** is a quantifier over a collection, by its type:
  `for each s in t: P` over a package `*avl.Tree` under `use "avl/objects" T`
  is `forall k string :: {obj(t, k)} has(t, k) ==> P[obj(t, k)/s]`, and
  `for each key k in t` triggers on `has(t, k)`; over a tree field of the struct
  `use "avl/map" S` names, the element is `stored(t, k)` (nil when absent), with
  no guard; over a `*bptree.BPTree` under `use "bptree/map"` it is
  `bstored(t, k)` (nil when absent), with no guard either, so `where old(x) != nil`
  ranges over the keys held on entry; over any other tree (avl/ledger)
  the element is `bal(t, k)`, with no guard, and the body must name it; over a
  slice it is `view(s)[k]` guarded by `0 <= k && k < len(view(s))` (and `old(x)`
  is `old(view(s))[k]`), which reads the elements and grants nothing, so the
  contract says `readsAll(s)` or `ownsAll(s)` before it; over an array `a[k]` guarded by `0 <= k && k < N`.
  `where W` joins the guard (alone it is `W ==>`). A body that is itself a
  `for each` makes one quantifier over both keys, triggered on both terms:
  `for each i, x in s: for each j, y in s where i < j: x != y` says the
  elements differ. The key is `k` unless named
  (`for each k, x in t`), and a body naming an unnamed `k` is refused. A map
  is refused by name: there is no map form.
- **Readable words.** `owns(e)`, `reads(e)`, `reads(e, q)`, `ownsAll(s)`,
  `readsAll(s)`, `readsAll(s, q)` are `acc(e)`, `acc(e, 1/2)`, `acc(e, q)`,
  `accAll(s)`, `accAll(s, 1/2)`, `accAll(s, q)`. All four accept multiple
  comma-separated locations (`owns(a, b)` is `acc(a) && acc(b)`,
  `reads(a, b, q)` is `acc(a, q) && acc(b, q)` with optional trailing share `q`);
  `held`, `object`, `balance`, `total` are `has`, `obj`, `bal`, `sum`
  (`total`, never "supply": it is the model's sum of balances); `unchanged(a, b)`
  is `(a) == old(a) && (b) == old(b)`, refused for a slice or map, and for a
  struct, `any` or interface that can hold one: `s == old(s)` says it is the same
  slice, `unchanged(view(s))` that it holds the same; `MaxInt64`, `MinInt64` are the int64 bounds.
  A word is sugar only where it is called (the constants and `resultN`: where
  named), and one that is also a parameter, result or package-level name is
  refused by name. Each desugars to the clause it stands for, so the Viper is
  the same (`testdata/sugar.gno` beside `sugar_old.gno`). The proved corpus
  (`testdata/real`, `examples`, `replay`) is written in these words:
  `check-sugar.sh` fails on an `acc(`, `forall`, `resN` or `obj`/`has`/`bal`/`sum`
  call left outside a line `oracle/SUGAR_RAW` cites with its reason.
- **Permissions.** `acc(x.f)` is a field, `acc(*p)` a pointer cell (or, when
  `p` points to a locally declared struct, every direct heap field of `*p`),
  `acc(s)` a slice header, `acc(s[k])` one element, `acc(P(...))` a predicate.
  The second argument is a fraction like `1/2`, or `write`, `wildcard`, `none`;
  a fraction is a read share. `accAll(s)` is the header and every element up to
  the capacity.
- **Inferred permissions.** In a function with a contract, a pointer receiver
  or parameter `p` the author gives no `acc` (nor `owns`/`reads`, nor a
  predicate on `p`) gets `requires`/`ensures acc(p.f)` for each field the body,
  or a callee's contract at that argument, writes, and `acc(p.f, 1/2)` for one
  it only reads; `*p` of a non-struct is `acc(p)`, and a tree field an
  operation reaches is `acc(p.t, 1/2) && acc(Tree(p.t))` (full under
  `Set`/`Remove`; through a value receiver only `Tree`). It adds no separation,
  so it is refused by name when `p` shares its type with another pointer of the
  signature, is stored into package state, is reassigned or copied to a local,
  has a method taken as a value, is a held `*T` outside an entry or a contract
  naming its tree, or the body calls a package function with no contract. A
  function with no `// @` line is left as before. PREMISES prints each inferred
  clause (`inferred ownership: acc(o.owner) for F`); for an exported entry
  holding any permission on a pointer it receives, inferred or written,
  `separation: p assumed disjoint from package state and from the other
  permissions of F`; and where the author writes a full share on one field of
  two pointers of one type, `separation: a != b assumed by F (...)`: a caller
  from another realm may pass the realm's own object, or one pointer twice.
  The first is also printed for a list, map, struct or callback `p` whose type a
  caller can build from a part of a value kept elsewhere (`A[:]` of an exported
  array, `&X.N` of a struct), and, for a package variable with such a type that
  outsiders may have filled, as `separation: what outsiders left in l assumed to
  be no part of the package's other variables by F`.
  Any entry (exported or escaping) whose requires grants one field through two
  parameter-rooted receivers with shares summing past whole prints the same
  premise naming them (`s.p != s.q`, `p != p.next`, `s[i] != s[j]`, three or more
  as `p, q, r not all one object`, or `no 3 of p, q, r, s are one object`; places
  of a slice as `the granted slots of s and t[0] are different places`), including the automatic `*int` grants of a
  function with no contract and such a grant beside a global's (`p != g`).
  Not printed there: two places of which one is reached through a map or a field
  of a struct value (`m["a"].n` beside `ts[0].n`); the entry's REQUIRES line is
  then the only one that says the caller owes both.
  A grant for each element (`forall i int :: ... ==> owns(ps[i].n)`) prints
  `separation: ps[i] is no other object granted n`.
  A recursive predicate's unfoldings print once: `Tree(n) assumed to have no
  cycle and no shared node`. Grants under a guard (`b ==> owns(p.n) && owns(q.n)`)
  print the same premises. A file writing `acc` outside `raw` gets
  a one-line notice naming `owns`/`reads` (`testdata/infer.gno` beside
  `infer_old.gno`).
- **`has(m, k)`** is whether a map holds the key; `m[k]` is the zero value for a
  key it does not, so the two are different claims. `len` is the length of a
  string, a slice or a view; `ite(c, a, b)` is a value-level conditional;
  `view(s)` is a slice's contents as a value, usable in a trigger where `s[k]`
  is a location.
- **String order.** A clause's `a < b` on strings is `strLt(a, b)`; three
  recursive lemmas are words a clause can cite:
  `strLtIrreflF(a)`: `!strLt(a, a)`;
  `strLtTransF(a, b, c)`: `strLt(a, c)` from `strLt(a, b) && strLt(b, c)`;
  `strLtTotalF(a, b)`: `a == b || strLt(a, b) || strLt(b, a)`.
  The same facts as methods need `// @raw`.
- **Indexing** works on a string (bytes), a `view`, a package array, a map, and
  a slice element (as a location, or its value outside a trigger).
- **Interfaces.** `any(v)` boxes a basic value; `v.(T)` unboxes one, and is the
  only type assertion the clause language has. Every distinct type boxes under
  its own tag, as the VM does: `any(int64(1)) != any(1)`, a named type (`address`,
  `time.Duration`, a package's `type ID string`) is apart from its underlying one,
  and `*T` is apart from `T`. An interface holding a nil `*T` is not nil, and
  `x.(*T)` gives the nil back; `x.(I)` for an interface `I` is left open. A conversion `T(e)` is the value itself, and
  only between string, bool, or int and int64 kinds. A pointer dereference `*p` names
  the cell's value.
- **Predicates and pure functions** are called as Gno calls. A call to
  anything else in a clause is refused: the clause language has no function
  values.
- **Refused in a clause.** Unknown names and types; `%T` expression shapes the
  walker does not know; a permission that is not a fraction; a map whose key or
  value type has no encoding; an untriggered quantifier; operators outside the
  list above; and a function value as a callee. Each is reported with the
  clause text and the reason, never guessed.

<!-- gnoprove: translates -->
```go
package clauses

type Account struct {
	balance int
	frozen  bool
}

// @ preserves a != nil && reads(*a, 1/4)
// @ ensures   result == a.balance
func Balance(a *Account) int {
	return a.balance
}

// @ preserves a != nil && owns(a.balance, a.frozen)
// @ ensures   a.frozen && unchanged(a.balance)
func Freeze(a *Account) {
	a.frozen = true
}
```

<!-- gnoprove: translates -->
```go
package clauses

// @ requires owns(s)
// @ requires len(s) == n
// @ ensures  forall k int :: {s[k]} 0 <= k && k < n ==> s[k] == 0
func Fill(s []int, n int) {
	for i := 0; i < n; i++ {
		s[i] = 0
	}
}
```

<!-- gnoprove: translates -->
```go
package clauses

// @ requires owns(s)
// @ ensures  exists k int :: {s[k]} 0 <= k && k < len(s) && s[k] == 0
func Clear(s []int) {
	s[0] = 0
}
```

<!-- gnoprove: translates -->
```go
package clauses

// @ ensures  c.n == old(c.n) + 1
func (c *Counter) Inc() {
	c.n++
}

type Counter struct {
	n int
}
```

<!-- gnoprove: translates -->
```go
package clauses

// @ requires owns(m)
// @ ensures  result == ite(has(m, k), m[k], 0)
func Look(m map[string]int, k string) int {
	return m[k]
}
```

<!-- gnoprove: translates -->
```go
package clauses

// @ ensures  !result || v.(int64) > 0
func Pos(v any) bool {
	n, ok := v.(int64)
	return ok && n > 0
}
```

<!-- gnoprove: translates -->
```go
package clauses

// @ requires len(s) > 0
// @ ensures  result == len(s)
func N(s string) int {
	return len(s)
}
```

<!-- gnoprove: translates -->
```go
package clauses

// @ requires ownsAll(s)
// @ ensures  len(view(s)) == len(s)
func Keep(s []int) int {
	return len(s)
}
```

<!-- gnoprove: translates -->
```go
package clauses

// @ requires len(s) > 0
// @ ensures  result == view(s)[0]
func First(s []int) int {
	return s[0]
}
```

## Modules

A module is ghost text of exactly the shape a `/*@ ... @*/` block holds: a
shipped `.spec` file under `speclib/`, pulled in by `// @ use "<name>"`, or a
file of your own searched first under `-speclib <dir>`. Nothing here is written
by hand: `gen-specref.sh` reads every `speclib/**/*.spec` and prints the block
below, and `check-specref.sh` re-generates it and diffs, so a module cannot be
added, renamed or given a clause without this reference changing.

How a declared name is meant to be used, the trust each assumed method extends,
and the callback contexts are argued in the `.spec` comments themselves. The
block names every `predicate`, `pure func`, `assume pure func`, `assume func`
and `contract`, with its clauses.

<!-- BEGIN REF modules (generated by gen-specref.sh) -->
```text
addrset/set
  predicate ASet(s *addrset.Set)
  pure func amember(s *addrset.Set, addr address) bool
    requires acc(ASet(s), wildcard)
  pure func asize(s *addrset.Set) int
    requires acc(ASet(s), wildcard)
    ensures  result >= 0
  assume func (s *addrset.Set) Add(addr address) bool
    requires acc(ASet(s))
    ensures  acc(ASet(s))
    ensures  amember(s, addr) && result == !old(amember(s, addr))
    ensures  forall b address :: {amember(s, b)} b != addr ==> amember(s, b) == old(amember(s, b))
    ensures  asize(s) == old(asize(s)) + ite(result, 1, 0)
  assume func (s *addrset.Set) Remove(addr address) bool
    requires acc(ASet(s))
    ensures  acc(ASet(s))
    ensures  !amember(s, addr) && result == old(amember(s, addr))
    ensures  forall b address :: {amember(s, b)} b != addr ==> amember(s, b) == old(amember(s, b))
    ensures  asize(s) == old(asize(s)) - ite(result, 1, 0)
  assume pure func (s *addrset.Set) Has(addr address) bool
    requires acc(ASet(s), wildcard)
    ensures  result == amember(s, addr)
  assume pure func (s *addrset.Set) Size() int
    requires acc(ASet(s), wildcard)
    ensures  result == asize(s)

avl/ledger
  predicate Tree(t *avl.Tree)
  pure func bal(t *avl.Tree, key string) int
    requires acc(Tree(t), wildcard)
    ensures  result >= 0
    ensures  result <= sum(t)
  pure func sum(t *avl.Tree) int
    requires acc(Tree(t), wildcard)
    ensures  result >= 0
    ensures  forall a string :: forall b string :: {bal(t, a), bal(t, b)} a != b ==> bal(t, a) + bal(t, b) <= result
  pure func keyCount(t *avl.Tree) int
    requires acc(Tree(t), wildcard)
    ensures  result >= 0
  pure func keyRank(t *avl.Tree, key string) int
    requires acc(Tree(t), wildcard)
    ensures  result >= 0
  contract LedgerIterCb(t *avl.Tree, start string, end string, key string, value any) bool
    requires acc(Tree(t), wildcard)
    requires bal(t, key) == value.(int64)
    requires (start == "" || start <= key) && (end == "" || key < end)
    ensures  acc(Tree(t), wildcard)
    ensures  bal(t, key) == value.(int64)
  contract LedgerIterCbOffset(t *avl.Tree, offset int, count int, key string, value any) bool
    requires acc(Tree(t), wildcard)
    requires bal(t, key) == value.(int64)
    requires ite(offset < 0, 0, offset) <= keyRank(t, key) && keyRank(t, key) < ite(offset < 0, 0, offset) + count
    ensures  acc(Tree(t), wildcard)
    ensures  bal(t, key) == value.(int64)
  contract LedgerReverseIterCb(t *avl.Tree, start string, end string, key string, value any) bool
    requires acc(Tree(t), wildcard)
    requires bal(t, key) == value.(int64)
    requires (start == "" || start <= key) && (end == "" || key <= end)
    ensures  acc(Tree(t), wildcard)
    ensures  bal(t, key) == value.(int64)
  contract LedgerReverseIterCbOffset(t *avl.Tree, offset int, count int, key string, value any) bool
    requires acc(Tree(t), wildcard)
    requires bal(t, key) == value.(int64)
    requires ite(offset < 0, 0, offset) <= keyCount(t) - 1 - keyRank(t, key) && keyCount(t) - 1 - keyRank(t, key) < ite(offset < 0, 0, offset) + count
    ensures  acc(Tree(t), wildcard)
    ensures  bal(t, key) == value.(int64)
  assume func avl.NewTree() *avl.Tree
    ensures  result != nil
    ensures  acc(Tree(result))
    ensures  sum(result) == 0 && keyCount(result) == 0
    ensures  forall k string :: {bal(result, k)} bal(result, k) == 0
  assume func (t *avl.Tree) Get(key string) any
    requires acc(Tree(t), 1/4)
    ensures  acc(Tree(t), 1/4)
    ensures  result == nil ==> bal(t, key) == 0
    ensures  result != nil ==> result == any(int64(bal(t, key)))
  assume func (t *avl.Tree) Set(key string, value any) bool
    requires acc(Tree(t))
    requires value.(int64) >= 0
    ensures  acc(Tree(t))
    ensures  bal(t, key) == old(value.(int64))
    ensures  forall k string :: {bal(t, k)} k != key ==> bal(t, k) == old(bal(t, k))
    ensures  sum(t) == old(sum(t)) - old(bal(t, key)) + old(value.(int64))
  assume func (t *avl.Tree) Remove(key string) (any, bool)
    requires acc(Tree(t))
    ensures  acc(Tree(t))
    ensures  bal(t, key) == 0
    ensures  forall k string :: {bal(t, k)} k != key ==> bal(t, k) == old(bal(t, k))
    ensures  sum(t) == old(sum(t)) - old(bal(t, key))
  assume func (t *avl.Tree) Has(key string) bool
    requires acc(Tree(t), 1/4)
    ensures  acc(Tree(t), 1/4)
  assume func (t *avl.Tree) Size() int
    requires acc(Tree(t), 1/4)
    ensures  acc(Tree(t), 1/4)
  assume func (t *avl.Tree) GetByIndex(index int) (string, any)
    requires acc(Tree(t), 1/4)
    ensures  acc(Tree(t), 1/4)
  assume func (t *avl.Tree) Iterate(start string, end string, cb avl.IterCbFn) bool
    requires acc(Tree(t), 1/2)
    requires cb is LedgerIterCb(t, start, end)
    ensures  acc(Tree(t), 1/2)
    ensures  keyCount(t) == old(keyCount(t))
    ensures  forall k string :: {bal(t, k)} bal(t, k) == old(bal(t, k))
  assume func (t *avl.Tree) ReverseIterate(start string, end string, cb avl.IterCbFn) bool
    requires acc(Tree(t), 1/2)
    requires cb is LedgerReverseIterCb(t, start, end)
    ensures  acc(Tree(t), 1/2)
    ensures  keyCount(t) == old(keyCount(t))
    ensures  forall k string :: {bal(t, k)} bal(t, k) == old(bal(t, k))
  assume func (t *avl.Tree) IterateByOffset(offset int, count int, cb avl.IterCbFn) bool
    requires acc(Tree(t), 1/2)
    requires cb is LedgerIterCbOffset(t, offset, count)
    ensures  acc(Tree(t), 1/2)
    ensures  keyCount(t) == old(keyCount(t))
    ensures  forall k string :: {bal(t, k)} bal(t, k) == old(bal(t, k))
  assume func (t *avl.Tree) ReverseIterateByOffset(offset int, count int, cb avl.IterCbFn) bool
    requires acc(Tree(t), 1/2)
    requires cb is LedgerReverseIterCbOffset(t, offset, count)
    ensures  acc(Tree(t), 1/2)
    ensures  keyCount(t) == old(keyCount(t))
    ensures  forall k string :: {bal(t, k)} bal(t, k) == old(bal(t, k))

avl/map
  predicate MapTree(t *avl.Tree)
  pure func stored(t *avl.Tree, key string) any
    requires acc(MapTree(t), wildcard)
  pure func countOf(t *avl.Tree, v any) int
    requires acc(MapTree(t), wildcard)
    ensures  result >= 0
  assume func (t *avl.Tree) Get(key string) any
    requires acc(MapTree(t), 1/4)
    ensures  acc(MapTree(t), 1/4)
    ensures  same(result, stored(t, key))
  assume func (t *avl.Tree) Set(key string, value any) bool
    requires acc(MapTree(t))
    requires value != nil
    ensures  acc(MapTree(t))
    ensures  same(stored(t, key), old(value))
    ensures  forall k string :: {stored(t, k)} k != key ==> same(stored(t, k), old(stored(t, k)))
    ensures  forall v any :: {countOf(t, v)} v != nil ==> countOf(t, v) == old(countOf(t, v)) - ite(same(old(stored(t, key)), v), 1, 0) + ite(same(old(value), v), 1, 0)
    ensures  result == (old(stored(t, key)) != nil)
  assume func (t *avl.Tree) Remove(key string) (any, bool)
    requires acc(MapTree(t))
    ensures  acc(MapTree(t))
    ensures  stored(t, key) == nil
    ensures  forall k string :: {stored(t, k)} k != key ==> same(stored(t, k), old(stored(t, k)))
    ensures  forall v any :: {countOf(t, v)} v != nil ==> countOf(t, v) == old(countOf(t, v)) - ite(same(old(stored(t, key)), v), 1, 0)
    ensures  same(result0, old(stored(t, key))) && result1 == (old(stored(t, key)) != nil)
  assume func (t *avl.Tree) Has(key string) bool
    requires acc(MapTree(t), 1/4)
    ensures  acc(MapTree(t), 1/4)
    ensures  result == (stored(t, key) != nil)
  assume func (t *avl.Tree) Size() int
    requires acc(MapTree(t), 1/4)
    ensures  acc(MapTree(t), 1/4)

avl/node
  predicate Mem(n *Node) {
  predicate MemS(n *Node) {
  pure func MaxSize() int
    ensures result == 4611686018427387903
  pure func HCap() int
    ensures result == 124
  pure func S(n *Node) int
    requires acc(Mem(n), wildcard)
    ensures result >= 1
    ensures result <= MaxSize()
    ensures result == (unfolding acc(Mem(n), wildcard) in n.size)
  pure func maxH(a *Node, b *Node) int
    requires acc(Mem(a), wildcard) && acc(Mem(b), wildcard)
    ensures result >= 0
    ensures result >= H(a) && result >= H(b)
    ensures result == H(a) || result == H(b)
  pure func minH(a *Node, b *Node) int
    requires acc(Mem(a), wildcard) && acc(Mem(b), wildcard)
    ensures result >= 0
    ensures result <= H(a) && result <= H(b)
    ensures result == H(a) || result == H(b)
  pure func H(n *Node) int
    requires acc(Mem(n), wildcard)
    ensures result >= 0
    ensures result == (unfolding acc(Mem(n), wildcard) in n.height)
  pure func HS(n *Node) int
    requires acc(MemS(n), wildcard)
    ensures result >= 0
  pure func SS(n *Node) int
    requires acc(MemS(n), wildcard)
    ensures result >= 1
    ensures result <= MaxSize()
  pure func BalS(n *Node) int
    requires acc(MemS(n), wildcard) && HS(n) > 0
    ensures result == (unfolding acc(MemS(n), wildcard) in H(n.leftNode)) - (unfolding acc(MemS(n), wildcard) in H(n.rightNode))
    ensures -2 <= result && result <= 2
    decreases HS(n)
  pure func Bal(n *Node) int
    requires acc(Mem(n), wildcard) && H(n) > 0
    ensures result == (unfolding acc(Mem(n), wildcard) in H(n.leftNode)) - (unfolding acc(Mem(n), wildcard) in H(n.rightNode))
    ensures -1 <= result && result <= 1
    decreases H(n)
  predicate TreeMem(t *Tree) {
  pure func NodeKey(n *Node) string
    requires acc(Mem(n), wildcard)
  pure func NodeLeft(n *Node) *Node
    requires acc(Mem(n), wildcard)
  pure func NodeRight(n *Node) *Node
    requires acc(Mem(n), wildcard)
  pure func NodeKeyS(n *Node) string
    requires acc(MemS(n), wildcard)
  pure func NodeLeftS(n *Node) *Node
    requires acc(MemS(n), wildcard)
  pure func NodeRightS(n *Node) *Node
    requires acc(MemS(n), wildcard)
  pure func inTree(n *Node, k string) bool
    requires n != nil ==> acc(Mem(n), wildcard)
    decreases ite(n == nil, 0, H(n))
  pure func inTreeStep(n *Node, k string) bool
    requires acc(Mem(n), wildcard)
    decreases H(n)
  pure func valueAt(n *Node, k string) any
    requires n != nil ==> acc(Mem(n), wildcard)
    ensures !inTree(n, k) ==> result == nil
    decreases ite(n == nil, 0, H(n))
  pure func valueAtStep(n *Node, k string) any
    requires acc(Mem(n), wildcard)
    ensures !inTreeStep(n, k) ==> result == nil
    decreases H(n)
  pure func inTreeS(n *Node, k string) bool
    requires n != nil ==> acc(MemS(n), wildcard)
    decreases ite(n == nil, 0, HS(n))
  pure func inTreeSStep(n *Node, k string) bool
    requires acc(MemS(n), wildcard)
    decreases HS(n)
  pure func valueAtS(n *Node, k string) any
    requires n != nil ==> acc(MemS(n), wildcard)
    ensures !inTreeS(n, k) ==> result == nil
    decreases ite(n == nil, 0, HS(n))
  pure func valueAtSStep(n *Node, k string) any
    requires acc(MemS(n), wildcard)
    ensures !inTreeSStep(n, k) ==> result == nil
    decreases HS(n)
  pure func treeValueAt(t *Tree, k string) any
    requires acc(TreeMem(t), wildcard)
  pure func treeSize(t *Tree) int
    requires acc(TreeMem(t), wildcard)
  pure func treeHeight(t *Tree) int
    requires acc(TreeMem(t), wildcard)
  pure func ordered(n *Node, lo string, hasLo bool, hi string, hasHi bool) bool
    requires n != nil ==> acc(Mem(n), wildcard)
    decreases ite(n == nil, 0, H(n))
  pure func orderedStep(n *Node, lo string, hasLo bool, hi string, hasHi bool) bool
    requires acc(Mem(n), wildcard)
    decreases H(n)
  pure func inTreeBounds(n *Node, k string, lo string, hasLo bool, hi string, hasHi bool) bool
    requires n != nil ==> acc(Mem(n), wildcard)
    ensures result
    ensures inTree(n, k) && ordered(n, lo, hasLo, hi, hasHi) ==> ((!hasLo || !(k < lo)) && (!hasHi || k < hi))
    decreases ite(n == nil, 0, H(n))
  pure func inTreeBoundsStep(n *Node, k string, lo string, hasLo bool, hi string, hasHi bool) bool
    requires acc(Mem(n), wildcard)
    ensures result
    ensures inTree(n, k) && ordered(n, lo, hasLo, hi, hasHi) ==> ((!hasLo || !(k < lo)) && (!hasHi || k < hi))
    decreases H(n)
  pure func orderedDropLo(n *Node, lo string, hasLo bool, hi string, hasHi bool) bool
    requires n != nil ==> acc(Mem(n), wildcard)
    ensures result
    ensures ordered(n, lo, hasLo, hi, hasHi) ==> ordered(n, "", false, hi, hasHi)
    decreases ite(n == nil, 0, H(n))
  pure func orderedDropLoStep(n *Node, lo string, hasLo bool, hi string, hasHi bool) bool
    requires acc(Mem(n), wildcard)
    ensures result
    ensures ordered(n, lo, hasLo, hi, hasHi) ==> ordered(n, "", false, hi, hasHi)
    decreases H(n)
  pure func orderedDropHi(n *Node, lo string, hasLo bool, hi string, hasHi bool) bool
    requires n != nil ==> acc(Mem(n), wildcard)
    ensures result
    ensures ordered(n, lo, hasLo, hi, hasHi) ==> ordered(n, lo, hasLo, "", false)
    decreases ite(n == nil, 0, H(n))
  pure func orderedDropHiStep(n *Node, lo string, hasLo bool, hi string, hasHi bool) bool
    requires acc(Mem(n), wildcard)
    ensures result
    ensures ordered(n, lo, hasLo, hi, hasHi) ==> ordered(n, lo, hasLo, "", false)
    decreases H(n)
  pure func orderedDrop(n *Node, lo string, hasLo bool, hi string, hasHi bool) bool
    requires n != nil ==> acc(Mem(n), wildcard)
    ensures result
    ensures ordered(n, lo, hasLo, hi, hasHi) ==> ordered(n, "", false, "", false)
    decreases ite(n == nil, 0, H(n))
  pure func orderedDropStep(n *Node, lo string, hasLo bool, hi string, hasHi bool) bool
    requires acc(Mem(n), wildcard)
    ensures result
    ensures ordered(n, lo, hasLo, hi, hasHi) ==> ordered(n, "", false, "", false)
    decreases H(n)
  pure func minKey(n *Node) string
    requires n != nil ==> acc(Mem(n), wildcard)
    decreases ite(n == nil, 0, H(n))
  pure func minKeyStep(n *Node) string
    requires acc(Mem(n), wildcard)
    decreases H(n)
  pure func minKeyS(n *Node) string
    requires n != nil ==> acc(MemS(n), wildcard)
    decreases ite(n == nil, 0, HS(n))
  pure func minKeySStep(n *Node) string
    requires acc(MemS(n), wildcard)
    decreases HS(n)
  pure func maxKey(n *Node) string
    requires n != nil ==> acc(Mem(n), wildcard)
    decreases ite(n == nil, 0, H(n))
  pure func maxKeyStep(n *Node) string
    requires acc(Mem(n), wildcard)
    decreases H(n)
  pure func maxKeyS(n *Node) string
    requires n != nil ==> acc(MemS(n), wildcard)
    decreases ite(n == nil, 0, HS(n))
  pure func maxKeySStep(n *Node) string
    requires acc(MemS(n), wildcard)
    decreases HS(n)
  pure func minKeyInner(n *Node) bool
    requires acc(Mem(n), wildcard)
    ensures result
    ensures H(n) > 0 ==> minKey(n) == (unfolding acc(Mem(n), wildcard) in minKey(n.leftNode))
    decreases H(n)
  pure func maxKeyInner(n *Node) bool
    requires acc(Mem(n), wildcard)
    ensures result
    ensures H(n) > 0 ==> maxKey(n) == (unfolding acc(Mem(n), wildcard) in maxKey(n.rightNode))
    decreases H(n)
  pure func sorted(n *Node) bool
    requires n != nil ==> acc(Mem(n), wildcard)
    decreases ite(n == nil, 0, H(n))
  pure func sortedStep(n *Node) bool
    requires acc(Mem(n), wildcard)
    decreases H(n)
  pure func sortedS(n *Node) bool
    requires n != nil ==> acc(MemS(n), wildcard)
    decreases ite(n == nil, 0, HS(n))
  pure func sortedSStep(n *Node) bool
    requires acc(MemS(n), wildcard)
    decreases HS(n)
  pure func noNil(n *Node) bool
    requires n != nil ==> acc(Mem(n), wildcard)
    decreases ite(n == nil, 0, H(n))
  pure func noNilStep(n *Node) bool
    requires acc(Mem(n), wildcard)
    decreases H(n)
  pure func noNilS(n *Node) bool
    requires n != nil ==> acc(MemS(n), wildcard)
    decreases ite(n == nil, 0, HS(n))
  pure func noNilSStep(n *Node) bool
    requires acc(MemS(n), wildcard)
    decreases HS(n)
  pure func balanced(n *Node) bool
    requires n != nil ==> acc(Mem(n), wildcard)
    decreases ite(n == nil, 0, H(n))
  pure func treeBalanced(t *Tree) bool
    requires acc(TreeMem(t), wildcard)
  pure func strLtTransIf(a string, b string, c string) bool
    ensures result
    ensures strLt(a, b) && strLt(b, c) ==> strLt(a, c)
  pure func strLtAsymIf(a string, b string) bool
    ensures result
    ensures strLt(a, b) ==> !strLt(b, a)
  pure func strLtLeLtIf(a string, b string, c string) bool
    ensures result
    ensures !strLt(b, a) && strLt(b, c) ==> strLt(a, c)
  pure func strLtLtLeIf(a string, b string, c string) bool
    ensures result
    ensures strLt(a, b) && !strLt(c, b) ==> strLt(a, c)
  pure func strLtLtNotLtIf(a string, b string, c string) bool
    ensures result
    ensures strLt(a, b) && !strLt(a, c) ==> !strLt(b, c)
  pure func minLeMax(n *Node) bool
    requires n != nil ==> acc(Mem(n), wildcard)
    ensures result
    ensures n != nil && sorted(n) && H(n) == 0 ==> !strLt(maxKey(n), minKey(n))
    ensures n != nil && sorted(n) && H(n) > 0 ==> !strLt(maxKey(n), minKey(n))
    ensures n != nil && sorted(n) ==> !strLt(maxKey(n), minKey(n))
    decreases ite(n == nil, 0, H(n))
  pure func minLeMaxStep(n *Node) bool
    requires acc(Mem(n), wildcard)
    ensures result
    ensures n != nil && sorted(n) && H(n) == 0 ==> !strLt(maxKey(n), minKey(n))
    ensures n != nil && sorted(n) && H(n) > 0 ==> !strLt(maxKey(n), minKey(n))
    ensures n != nil && sorted(n) ==> !strLt(maxKey(n), minKey(n))
    decreases H(n)
  pure func inTreeMin(n *Node) bool
    requires n != nil ==> acc(Mem(n), wildcard)
    ensures result
    ensures n != nil && sorted(n) ==> inTree(n, minKey(n))
    decreases ite(n == nil, 0, H(n))
  pure func inTreeMinStep(n *Node) bool
    requires acc(Mem(n), wildcard)
    ensures result
    ensures sorted(n) ==> inTree(n, minKey(n))
    decreases H(n)
  pure func sortedOrd(n *Node, lo string, hasLo bool, hi string, hasHi bool) bool
    requires n != nil ==> acc(Mem(n), wildcard)
    ensures result
    ensures n != nil && sorted(n) && (!hasLo || !strLt(minKey(n), lo)) && (!hasHi || strLt(maxKey(n), hi)) ==> ordered(n, lo, hasLo, hi, hasHi)
    decreases ite(n == nil, 0, H(n))
  pure func sortedOrdStep(n *Node, lo string, hasLo bool, hi string, hasHi bool) bool
    requires acc(Mem(n), wildcard)
    ensures result
    ensures n != nil && sorted(n) && (!hasLo || !strLt(minKey(n), lo)) && (!hasHi || strLt(maxKey(n), hi)) ==> ordered(n, lo, hasLo, hi, hasHi)
    decreases H(n)
  pure func treeSorted(t *Tree) bool
    requires acc(TreeMem(t), wildcard)
  pure func treeInTree(t *Tree, k string) bool
    requires acc(TreeMem(t), wildcard)
  pure func treeNoNil(t *Tree) bool
    requires acc(TreeMem(t), wildcard)
  pure func inTreeMax(n *Node) bool
    requires n != nil ==> acc(Mem(n), wildcard)
    ensures result
    ensures n != nil && sorted(n) ==> inTree(n, maxKey(n))
    decreases ite(n == nil, 0, H(n))
  pure func inTreeMaxStep(n *Node) bool
    requires acc(Mem(n), wildcard)
    ensures result
    ensures sorted(n) ==> inTree(n, maxKey(n))
    decreases H(n)
  pure func sortedMinLeast(n *Node, k string) bool
    requires n != nil ==> acc(Mem(n), wildcard)
    ensures result
    ensures n != nil && sorted(n) && inTree(n, k) ==> !strLt(k, minKey(n))
    decreases ite(n == nil, 0, H(n))
  pure func sortedMinLeastStep(n *Node, k string) bool
    requires acc(Mem(n), wildcard)
    ensures result
    ensures sorted(n) && inTree(n, k) ==> !strLt(k, minKey(n))
    decreases H(n)
  pure func orderedSorted(n *Node) bool
    requires n != nil ==> acc(Mem(n), wildcard)
    ensures result
    ensures n != nil && ordered(n, "", false, "", false) ==> sorted(n)
    decreases ite(n == nil, 0, H(n))
  pure func orderedSortedStep(n *Node) bool
    requires acc(Mem(n), wildcard)
    ensures result
    ensures ordered(n, "", false, "", false) ==> sorted(n)
    decreases H(n)
  pure func pow2(h int) int
    ensures result >= 1
    ensures h <= 1 ==> result == 1
    ensures h >= 2 ==> result == 2 * pow2(h - 2)
    decreases h
  pure func powStep(h int) bool
    ensures result
    ensures h >= 2 ==> pow2(h) <= pow2(h - 1) + pow2(h - 2)
    decreases h + 2
  pure func pow2Big(k int) bool
    ensures result
    ensures k >= 124 ==> pow2(k) > MaxSize()
    decreases k + 2
  pure func leftH(n *Node) int
    requires acc(Mem(n), wildcard) && H(n) > 0
    ensures result == (unfolding acc(Mem(n), wildcard) in H(n.leftNode))
    decreases H(n)
  pure func rightH(n *Node) int
    requires acc(Mem(n), wildcard) && H(n) > 0
    ensures result == (unfolding acc(Mem(n), wildcard) in H(n.rightNode))
    decreases H(n)
  pure func pow2Up(h int) bool
    ensures result
    ensures pow2(h) <= pow2(h + 1)
    decreases h

avl/objects
  predicate TreeOf_T(t *avl.Tree)
  pure func has(t *avl.Tree, key string) bool
    requires acc(TreeOf_T(t), wildcard)
  pure func obj(t *avl.Tree, key string) *T
    requires acc(TreeOf_T(t), wildcard)
    ensures  !has(t, key) ==> result == nil
    ensures  result != nil ==> isT_T(result)
  pure func keyOf(t *avl.Tree, o *T) string
    requires acc(TreeOf_T(t), wildcard)
  pure func size(t *avl.Tree) int
    requires acc(TreeOf_T(t), wildcard)
    ensures  result >= 0
  pure func treeRank(t *avl.Tree, key string) int
    requires acc(TreeOf_T(t), wildcard)
    ensures  result >= 0
    ensures  has(t, key) ==> result < size(t)
  contract ObjectsIterCb(t *avl.Tree, start string, end string, key string, value any) bool
    requires acc(TreeOf_T(t), 1/2)
    requires has(t, key) && obj(t, key) == value && isT_T(value)
    requires (start == "" || start <= key) && (end == "" || key < end)
    ensures  acc(TreeOf_T(t), 1/2)
    ensures  has(t, key) && obj(t, key) == value
  contract ObjectsIterCbOffset(t *avl.Tree, offset int, count int, key string, value any) bool
    requires acc(TreeOf_T(t), 1/2)
    requires has(t, key) && obj(t, key) == value && isT_T(value)
    requires ite(offset < 0, 0, offset) <= treeRank(t, key) && treeRank(t, key) < ite(offset < 0, 0, offset) + count
    ensures  acc(TreeOf_T(t), 1/2)
    ensures  has(t, key) && obj(t, key) == value
  contract ObjectsReverseIterCb(t *avl.Tree, start string, end string, key string, value any) bool
    requires acc(TreeOf_T(t), 1/2)
    requires has(t, key) && obj(t, key) == value && isT_T(value)
    requires (start == "" || start <= key) && (end == "" || key <= end)
    ensures  acc(TreeOf_T(t), 1/2)
    ensures  has(t, key) && obj(t, key) == value
  contract ObjectsReverseIterCbOffset(t *avl.Tree, offset int, count int, key string, value any) bool
    requires acc(TreeOf_T(t), 1/2)
    requires has(t, key) && obj(t, key) == value && isT_T(value)
    requires ite(offset < 0, 0, offset) <= size(t) - 1 - treeRank(t, key) && size(t) - 1 - treeRank(t, key) < ite(offset < 0, 0, offset) + count
    ensures  acc(TreeOf_T(t), 1/2)
    ensures  has(t, key) && obj(t, key) == value
  assume func (t *avl.Tree) Set(key string, value any) bool
    requires acc(TreeOf_T(t))
    requires value != nil
    ensures  acc(TreeOf_T(t))
    ensures  has(t, key) && obj(t, key) == value && keyOf(t, value) == key
    ensures  forall k string :: {obj(t, k)} k != key ==> has(t, k) == old(has(t, k)) && obj(t, k) == old(obj(t, k))
    ensures  forall k string :: {obj(t, k)} k != key && has(t, k) && obj(t, k) != value ==> keyOf(t, obj(t, k)) == old(keyOf(t, obj(t, k)))
    ensures  result == old(has(t, key))
    ensures  size(t) == old(size(t)) + ite(old(has(t, key)), 0, 1)
  assume func (t *avl.Tree) Get(key string) any
    requires acc(TreeOf_T(t), 1/4)
    ensures  acc(TreeOf_T(t), 1/4)
    ensures  result == obj(t, key)
  assume func (t *avl.Tree) Remove(key string) (any, bool)
    requires acc(TreeOf_T(t))
    ensures  acc(TreeOf_T(t))
    ensures  !has(t, key)
    ensures  forall k string :: {obj(t, k)} k != key ==> has(t, k) == old(has(t, k)) && obj(t, k) == old(obj(t, k))
    ensures  forall k string :: {obj(t, k)} k != key && has(t, k) ==> keyOf(t, obj(t, k)) == old(keyOf(t, obj(t, k)))
    ensures  result1 == old(has(t, key)) && result0 == old(obj(t, key))
    ensures  size(t) == old(size(t)) - ite(old(has(t, key)), 1, 0)
  assume func (t *avl.Tree) Has(key string) bool
    requires acc(TreeOf_T(t), 1/4)
    ensures  acc(TreeOf_T(t), 1/4)
    ensures  result == has(t, key)
  assume func (t *avl.Tree) Size() int
    requires acc(TreeOf_T(t), 1/4)
    ensures  acc(TreeOf_T(t), 1/4)
    ensures  result == size(t)
  assume func (t *avl.Tree) Iterate(start string, end string, cb avl.IterCbFn) bool
    requires acc(TreeOf_T(t), 1/2)
    requires cb is ObjectsIterCb(t, start, end)
    ensures  acc(TreeOf_T(t), 1/2)
    ensures  size(t) == old(size(t))
    ensures  forall k string :: {obj(t, k)} has(t, k) == old(has(t, k)) && obj(t, k) == old(obj(t, k))
    ensures  forall k string :: {obj(t, k)} has(t, k) ==> keyOf(t, obj(t, k)) == old(keyOf(t, obj(t, k)))
  assume func (t *avl.Tree) ReverseIterate(start string, end string, cb avl.IterCbFn) bool
    requires acc(TreeOf_T(t), 1/2)
    requires cb is ObjectsReverseIterCb(t, start, end)
    ensures  acc(TreeOf_T(t), 1/2)
    ensures  size(t) == old(size(t))
    ensures  forall k string :: {obj(t, k)} has(t, k) == old(has(t, k)) && obj(t, k) == old(obj(t, k))
    ensures  forall k string :: {obj(t, k)} has(t, k) ==> keyOf(t, obj(t, k)) == old(keyOf(t, obj(t, k)))
  assume func (t *avl.Tree) IterateByOffset(offset int, count int, cb avl.IterCbFn) bool
    requires acc(TreeOf_T(t), 1/2)
    requires cb is ObjectsIterCbOffset(t, offset, count)
    ensures  acc(TreeOf_T(t), 1/2)
    ensures  size(t) == old(size(t))
    ensures  forall k string :: {obj(t, k)} has(t, k) == old(has(t, k)) && obj(t, k) == old(obj(t, k))
    ensures  forall k string :: {obj(t, k)} has(t, k) ==> keyOf(t, obj(t, k)) == old(keyOf(t, obj(t, k)))
  assume func (t *avl.Tree) ReverseIterateByOffset(offset int, count int, cb avl.IterCbFn) bool
    requires acc(TreeOf_T(t), 1/2)
    requires cb is ObjectsReverseIterCbOffset(t, offset, count)
    ensures  acc(TreeOf_T(t), 1/2)
    ensures  size(t) == old(size(t))
    ensures  forall k string :: {obj(t, k)} has(t, k) == old(has(t, k)) && obj(t, k) == old(obj(t, k))
    ensures  forall k string :: {obj(t, k)} has(t, k) ==> keyOf(t, obj(t, k)) == old(keyOf(t, obj(t, k)))

avl/pkgmap
  predicate Tree(t *avl.Tree)
  pure func treeStored(t *avl.Tree, key string) any
    requires acc(Tree(t), wildcard)
  assume func avl.NewTree() *avl.Tree
    ensures  acc(Tree(result))
    ensures  forall k string :: {treeStored(result, k)} treeStored(result, k) == nil
  assume func (t *avl.Tree) Get(key string) any
    requires acc(Tree(t), 1/4)
    ensures  acc(Tree(t), 1/4)
    ensures  same(result, treeStored(t, key))
  assume func (t *avl.Tree) Set(key string, value any) bool
    requires acc(Tree(t))
    requires value != nil
    ensures  acc(Tree(t))
    ensures  same(treeStored(t, key), old(value))
    ensures  forall k string :: {treeStored(t, k)} k != key ==> same(treeStored(t, k), old(treeStored(t, k)))
    ensures  result == (old(treeStored(t, key)) != nil)
  assume func (t *avl.Tree) Remove(key string) (any, bool)
    requires acc(Tree(t))
    ensures  acc(Tree(t))
    ensures  treeStored(t, key) == nil
    ensures  forall k string :: {treeStored(t, k)} k != key ==> same(treeStored(t, k), old(treeStored(t, k)))
    ensures  same(result0, old(treeStored(t, key))) && result1 == (old(treeStored(t, key)) != nil)
  assume func (t *avl.Tree) Has(key string) bool
    requires acc(Tree(t), 1/4)
    ensures  acc(Tree(t), 1/4)
    ensures  result == (treeStored(t, key) != nil)
  assume func (t *avl.Tree) Size() int
    requires acc(Tree(t), 1/4)
    ensures  acc(Tree(t), 1/4)

avl/set
  predicate SetTree(t *avl.Tree)
  pure func inSet(t *avl.Tree, key string) bool
    requires acc(SetTree(t), wildcard)
  pure func setSize(t *avl.Tree) int
    requires acc(SetTree(t), wildcard)
    ensures  result >= 0
  assume func avl.NewTree() *avl.Tree
    ensures result != nil && acc(SetTree(result)) && setSize(result) == 0
    ensures forall k string :: {inSet(result, k)} !inSet(result, k)
  assume func (t *avl.Tree) Set(key string, value any) bool
    requires t != nil && acc(SetTree(t))
    ensures  acc(SetTree(t))
    ensures  inSet(t, key) && result == old(inSet(t, key))
    ensures  forall k string :: {inSet(t, k)} k != key ==> inSet(t, k) == old(inSet(t, k))
    ensures  setSize(t) == old(setSize(t)) + ite(result, 0, 1)
  assume func (t *avl.Tree) Remove(key string) (any, bool)
    requires t != nil && acc(SetTree(t))
    ensures  acc(SetTree(t))
    ensures  !inSet(t, key) && result1 == old(inSet(t, key))
    ensures  forall k string :: {inSet(t, k)} k != key ==> inSet(t, k) == old(inSet(t, k))
    ensures  setSize(t) == old(setSize(t)) - ite(result1, 1, 0)
  assume func (t *avl.Tree) Has(key string) bool
    requires t != nil && acc(SetTree(t), 1/4)
    ensures  acc(SetTree(t), 1/4)
    ensures  result == inSet(t, key)
  assume func (t *avl.Tree) Size() int
    requires t != nil && acc(SetTree(t), 1/4)
    ensures  acc(SetTree(t), 1/4)
    ensures  result == setSize(t)
  contract SetIterCbOffset(t *avl.Tree, offset int, count int, key string, value any) bool
    requires true
    ensures  true
  contract SetReverseIterCbOffset(t *avl.Tree, offset int, count int, key string, value any) bool
    requires true
    ensures  true
  assume func (t *avl.Tree) IterateByOffset(offset int, count int, cb avl.IterCbFn) bool
    requires t != nil && acc(SetTree(t), 1/2)
    requires cb is SetIterCbOffset(t, offset, count)
    ensures  acc(SetTree(t), 1/2)
    ensures  setSize(t) == old(setSize(t))
    ensures  forall k string :: {inSet(t, k)} inSet(t, k) == old(inSet(t, k))
  assume func (t *avl.Tree) ReverseIterateByOffset(offset int, count int, cb avl.IterCbFn) bool
    requires t != nil && acc(SetTree(t), 1/2)
    requires cb is SetReverseIterCbOffset(t, offset, count)
    ensures  acc(SetTree(t), 1/2)
    ensures  setSize(t) == old(setSize(t))
    ensures  forall k string :: {inSet(t, k)} inSet(t, k) == old(inSet(t, k))

bech32/bech32
  assume func bech32.ConvertBits(data []byte, frombits byte, tobits byte, pad bool) ([]byte, error)
    requires readsAll(data, 1/2)
    ensures  readsAll(data, 1/2)
    ensures  result1 == nil ==> ownsAll(result0) && len(result0) >= 0 && len(result0) <= cap(result0)
  assume func bech32.Encode(hrp string, data []byte) (string, error)
    requires readsAll(data, 1/2)
    ensures  readsAll(data, 1/2)
    ensures  result1 == nil ==> len(result0) >= 7

blog/post
  assume func (b *blog.Blog) NewPost(publisher address, slug string, title string, body string, pubDate string, authors any, tags any) error
    ensures result == nil ==> slug != "" && title != "" && body != ""

bptree/map
  predicate BTree(t *bptree.BPTree)
  pure func bstored(t *bptree.BPTree, key string) any
    requires acc(BTree(t), wildcard)
  pure func bkeyOf(t *bptree.BPTree, v any) string
    requires acc(BTree(t), wildcard)
  assume func bptree.NewBPTree32() *bptree.BPTree
    ensures  acc(BTree(result)) && acc(result.fanout) && result.fanout == 32
    ensures  forall k string :: {bstored(result, k)} bstored(result, k) == nil
  assume pure func (t *bptree.BPTree) Get(key string) any
    requires acc(BTree(t), wildcard)
    ensures  same(result, bstored(t, key))
  assume func (t *bptree.BPTree) Set(key string, value any) bool
    requires acc(BTree(t))
    requires value != nil
    ensures  acc(BTree(t))
    ensures  same(bstored(t, key), value) && bkeyOf(t, value) == key
    ensures  forall k string :: {bstored(t, k)} k != key ==> same(bstored(t, k), old(bstored(t, k)))
    ensures  forall v any :: {bkeyOf(t, v)} !same(v, value) ==> bkeyOf(t, v) == old(bkeyOf(t, v))
    ensures  result == (old(bstored(t, key)) != nil)
  assume func (t *bptree.BPTree) Remove(key string) (any, bool)
    requires acc(BTree(t))
    ensures  acc(BTree(t))
    ensures  bstored(t, key) == nil
    ensures  forall k string :: {bstored(t, k)} k != key ==> same(bstored(t, k), old(bstored(t, k)))
    ensures  forall v any :: {bkeyOf(t, v)} bkeyOf(t, v) == old(bkeyOf(t, v))
    ensures  same(result0, old(bstored(t, key))) && result1 == (old(bstored(t, key)) != nil)
  assume pure func (t *bptree.BPTree) Has(key string) bool
    requires acc(BTree(t), wildcard)
    ensures  result == (bstored(t, key) != nil)
  assume pure func (t *bptree.BPTree) Size() int
    requires acc(BTree(t), wildcard)

bptree/set
  predicate BSetTree(t *bptree.BPTree)
  pure func inBSet(t *bptree.BPTree, key string) bool
    requires acc(BSetTree(t), wildcard)
  pure func bsetSize(t *bptree.BPTree) int
    requires acc(BSetTree(t), wildcard)
    ensures  result >= 0
  assume func bptree.NewBPTree32() *bptree.BPTree
    ensures result != nil && acc(BSetTree(result)) && bsetSize(result) == 0
    ensures forall k string :: {inBSet(result, k)} !inBSet(result, k)
  assume func (t *bptree.BPTree) Set(key string, value any) bool
    requires t != nil && acc(BSetTree(t))
    ensures  acc(BSetTree(t))
    ensures  inBSet(t, key) && result == old(inBSet(t, key))
    ensures  forall k string :: {inBSet(t, k)} k != key ==> inBSet(t, k) == old(inBSet(t, k))
    ensures  bsetSize(t) == old(bsetSize(t)) + ite(result, 0, 1)
  assume func (t *bptree.BPTree) Remove(key string) (any, bool)
    requires t != nil && acc(BSetTree(t))
    ensures  acc(BSetTree(t))
    ensures  !inBSet(t, key) && result1 == old(inBSet(t, key))
    ensures  forall k string :: {inBSet(t, k)} k != key ==> inBSet(t, k) == old(inBSet(t, k))
    ensures  bsetSize(t) == old(bsetSize(t)) - ite(result1, 1, 0)
  assume func (t *bptree.BPTree) Has(key string) bool
    requires t != nil && acc(BSetTree(t), 1/4)
    ensures  acc(BSetTree(t), 1/4)
    ensures  result == inBSet(t, key)
  assume func (t *bptree.BPTree) Size() int
    requires t != nil && acc(BSetTree(t), 1/4)
    ensures  acc(BSetTree(t), 1/4)
    ensures  result == bsetSize(t)
  contract BSetIterCbOffset(t *bptree.BPTree, offset int, count int, key string, value any) bool
    requires true
    ensures  true
  contract BSetReverseIterCbOffset(t *bptree.BPTree, offset int, count int, key string, value any) bool
    requires true
    ensures  true
  assume func (t *bptree.BPTree) IterateByOffset(offset int, count int, cb bptree.IterCbFn) bool
    requires t != nil && acc(BSetTree(t), 1/2)
    requires cb is BSetIterCbOffset(t, offset, count)
    ensures  acc(BSetTree(t), 1/2)
    ensures  bsetSize(t) == old(bsetSize(t))
    ensures  forall k string :: {inBSet(t, k)} inBSet(t, k) == old(inBSet(t, k))
  assume func (t *bptree.BPTree) ReverseIterateByOffset(offset int, count int, cb bptree.IterCbFn) bool
    requires t != nil && acc(BSetTree(t), 1/2)
    requires cb is BSetReverseIterCbOffset(t, offset, count)
    ensures  acc(BSetTree(t), 1/2)
    ensures  bsetSize(t) == old(bsetSize(t))
    ensures  forall k string :: {inBSet(t, k)} inBSet(t, k) == old(inBSet(t, k))

cford32/compact
  assume func cford32.PutCompact(n uint64) []byte
    ensures ownsAll(result) && len(result) >= 7 && len(result) <= cap(result)

chain/banker
  predicate Bank()
  pure func coinbal(a address, d string) int
    requires acc(Bank(), wildcard)
    ensures  result >= 0
  pure func coinTotal(d string) int
    requires acc(Bank(), wildcard)
    ensures  result >= 0
  pure func ugnot(a address) int
    requires acc(Bank(), wildcard)
    ensures  result >= 0
  pure func sentUgnot() int
  assume pure func (c chain.Coins) AmountOf(denom string) int64
  pure func validCoins(c chain.Coins) bool
  pure func originSend() chain.Coins
    ensures forall d string :: {result.AmountOf(d)} d == "ugnot" ==> result.AmountOf(d) == sentUgnot()
    ensures forall d string :: {result.AmountOf(d)} result.AmountOf(d) >= 0
    ensures validCoins(result)
  pure func originSpent(d string) int
    requires acc(Bank(), wildcard)
    ensures  result >= 0
  assume pure func unsafe.OriginSend() chain.Coins
    ensures forall d string :: {result.AmountOf(d)} result.AmountOf(d) == originSend().AmountOf(d)
    ensures validCoins(result)
  pure func canonicalBanker(b banker.Banker) bool
  assume pure func btype(b banker.Banker) int
  assume pure func bpkgaddr(b banker.Banker) address
  assume pure func bpkgpath(b banker.Banker) string
  assume func banker.NewBanker(bt banker.BankerType, rlm realm) banker.Banker
    requires bt != 0
    requires bt < 4
    requires bt == 1 ==> rlm.Previous().IsUserCall()
    ensures  canonicalBanker(result)
    ensures  btype(result) == bt
    ensures  bpkgaddr(result) == rlm.Address()
    ensures  bpkgpath(result) == rlm.PkgPath()
  assume func banker.NewReadonlyBanker() banker.Banker
    ensures  canonicalBanker(result)
    ensures  btype(result) == 0
  assume func (b banker.Banker) SendCoins(from address, to address, amt chain.Coins)
    requires acc(Bank()) && acc(amt, 1/2)
    requires canonicalBanker(b)
    requires validCoins(amt)
    requires btype(b) != 0
    requires from == bpkgaddr(b)
    requires forall d string :: {coinbal(from, d)} coinbal(from, d) >= amt.AmountOf(d)
    requires forall d string :: {amt.AmountOf(d)} btype(b) == 1 ==> originSpent(d) + amt.AmountOf(d) <= originSend().AmountOf(d)
    ensures  acc(Bank()) && acc(amt, 1/2)
    ensures  forall a address :: forall d string :: {coinbal(a, d)} coinbal(a, d) == old(coinbal(a, d)) + ite(a == to, amt.AmountOf(d), 0) - ite(a == from, amt.AmountOf(d), 0)
    ensures  forall d string :: {coinTotal(d)} coinTotal(d) == old(coinTotal(d))
    ensures  forall d string :: {originSpent(d)} btype(b) == 1 ==> originSpent(d) == old(originSpent(d)) + amt.AmountOf(d)
  assume func (b banker.Banker) IssueCoin(addr address, denom string, amount int64)
    requires acc(Bank())
    requires canonicalBanker(b)
    requires btype(b) == 3
    requires amount > 0
    ensures  acc(Bank())
    ensures  coinbal(addr, denom) == old(coinbal(addr, denom)) + amount
    ensures  coinTotal(denom) == old(coinTotal(denom)) + amount
    ensures  forall a address :: {coinbal(a, denom)} a != addr ==> coinbal(a, denom) == old(coinbal(a, denom))
    ensures  forall d string :: {coinTotal(d)} d != denom ==> coinTotal(d) == old(coinTotal(d))
  assume func (b banker.Banker) RemoveCoin(addr address, denom string, amount int64)
    requires acc(Bank())
    requires canonicalBanker(b)
    requires btype(b) == 3
    requires amount > 0
    requires coinbal(addr, denom) >= amount
    requires coinTotal(denom) >= amount
    ensures  acc(Bank())
    ensures  coinbal(addr, denom) == old(coinbal(addr, denom)) - amount
    ensures  coinTotal(denom) == old(coinTotal(denom)) - amount
    ensures  forall a address :: {coinbal(a, denom)} a != addr ==> coinbal(a, denom) == old(coinbal(a, denom))
    ensures  forall d string :: {coinTotal(d)} d != denom ==> coinTotal(d) == old(coinTotal(d))
  assume pure func (b banker.Banker) GetCoin(addr address, denom string) int64
    requires acc(Bank(), wildcard)
    requires canonicalBanker(b)
    ensures  result == coinbal(addr, denom)
  assume pure func (b banker.Banker) GetCoins(addr address) chain.Coins
    requires acc(Bank(), wildcard)
    requires canonicalBanker(b)
    ensures  (forall d string :: {result.AmountOf(d)} result.AmountOf(d) == coinbal(addr, d))
  assume pure func (b banker.Banker) TotalCoin(denom string) int64
    requires acc(Bank(), wildcard)
    requires canonicalBanker(b)
    ensures  result == coinTotal(denom)

chain/banker_slice
  pure func canonicalBanker(b banker.Banker) bool
  assume func banker.NewReadonlyBanker() banker.Banker
    ensures result != nil && canonicalBanker(result)
  assume func (b banker.Banker) GetCoins(addr address) chain.Coins
    requires canonicalBanker(b)
    ensures  ownsAll(result) && len(result) >= 0 && len(result) <= cap(result)
    raw ensures res0.slice_off >= 0

chain/origsend
  assume pure func (c chain.Coins) AmountOf(denom string) int64
  assume pure func unsafe.OriginSend() chain.Coins
    ensures forall d string :: {result.AmountOf(d)} result.AmountOf(d) >= 0

chain/runtime
  assume func runtime.AssertOriginCall()
  assume pure func runtime.ChainHeight() int64
    ensures result >= 0
  assume func unsafe.CurrentRealm() realm

chain/subpath
  assume func chain.SplitPkgSubPath(p string) (string, string, bool)
    ensures result2 ==> p == result0 + "#" + result1
    ensures !result2 ==> result0 == p && result1 == ""
    ensures forall k int :: 0 <= k && k < len(result1) ==> 0 <= result1[k] && result1[k] <= 255

coinsort/sort
  assume func coinsort.SortByBalance(coins chain.Coins)
    requires ownsAll(coins)
    ensures  ownsAll(coins) && len(coins) == old(len(coins)) && cap(coins) == old(cap(coins))

commondao/council
  assume pure func (dao commondao.CommonDAO) ID() uint64
    ensures result == dao.id
  assume func (dao commondao.CommonDAO) Council() *addrset.ReadonlySet
    ensures acc(result.set, wildcard) && result.set == dao.council
  assume pure func (r addrset.ReadonlySet) Has(addr address) bool
    requires acc(ASet(r.set), wildcard)
    ensures  result == amember(r.set, addr)

ctg/convert
  assume func ctg.ConvertAnyToGno(addr string) (address, error)
    ensures result1 == nil ==> len(result0.String()) > 0

fifo/strlist
  predicate StrList(l *fifo.List)
  pure func listSize(l *fifo.List) int
    requires acc(StrList(l), wildcard)
    ensures  0 <= result && result <= 9223372036854775807
  assume func fifo.New(maxSize int) *fifo.List
    requires maxSize >= 0
    ensures  result != nil && acc(StrList(result)) && listSize(result) == 0
  assume func (l *fifo.List) Append(entry any)
    requires acc(StrList(l)) && len(entry.(string)) >= 0
    ensures  acc(StrList(l)) && listSize(l) >= old(listSize(l))
  assume func (l *fifo.List) Size() int
    requires acc(StrList(l), 1/4)
    ensures  acc(StrList(l), 1/4) && result == listSize(l)
  assume func (l *fifo.List) Entries() []any
    requires acc(StrList(l), 1/4)
    ensures  acc(StrList(l), 1/4)
    ensures  ownsAll(result) && len(result) == listSize(l) && len(result) <= cap(result)
    ensures  for each k, x in result: len(x.(string)) >= 0

fqname/name
  assume pure func fqname.Construct(pkgpath string, name string) string
    ensures name == "" ==> result == pkgpath
    ensures name != "" ==> result == pkgpath + "." + name
  assume func fqname.Parse(s string) (string, string)
    ensures len(result0) >= 0 && len(result1) >= 0
  assume pure func fqname.RenderLink(pkgPath string, slug string) string
    ensures len(result) >= 0

gov/dao
  pure func allowedDAOsEmpty() bool
  pure func allowedDAO(pkg string) bool
  assume func dao.InAllowedDAOs(pkg string) bool
    ensures result ==> (allowedDAOsEmpty() || allowedDAO(pkg))

gov/proposal
  assume func dao.NewSimpleExecutor(a0 int, rlm realm, callback func(realm) error, description string) *dao.SimpleExecutor
    ensures result != nil
  assume func dao.NewProposalRequest(title string, description string, executor dao.Executor) dao.ProposalRequest
  assume func dao.NewProposalRequestWithFilter(title string, description string, executor dao.Executor, filter dao.Filter) dao.ProposalRequest
  assume func dao.NewUpdateRequest(d dao.DAO, allowedDAOs []string) dao.UpdateRequest
  assume func dao.UpdateImpl(cur realm, r dao.UpdateRequest)

grc20/ledger
  predicate Ledger(l *grc20.PrivateLedger)
  pure func gbal(l *grc20.PrivateLedger, a address) int
    requires acc(Ledger(l), wildcard)
  pure func gsupply(l *grc20.PrivateLedger) int
    requires acc(Ledger(l), wildcard)
  assume pure func (t grc20.Token) BalanceOf(a address) int64
    requires acc(Ledger(t.ledger), wildcard)
    ensures  result == gbal(t.ledger, a)
  assume pure func (t grc20.Token) TotalSupply() int64
    requires acc(Ledger(t.ledger), wildcard)
    ensures  result == gsupply(t.ledger)
  assume func grc20.NewToken(name string, symbol string, decimals int, id seqid.ID, rlm realm) (*grc20.Token, *grc20.PrivateLedger)
    ensures acc(Ledger(result1)) && gsupply(result1) == 0
    ensures acc(result0.id) && acc(result0.name) && acc(result0.symbol) && acc(result0.decimals)
    ensures acc(result0.ledger) && acc(result0.origRealm) && result0.ledger == result1
  assume func (l *grc20.PrivateLedger) Mint(a address, amount int64) error
    requires acc(Ledger(l))
    ensures  acc(Ledger(l))
    ensures  result == nil ==> gbal(l, a) == old(gbal(l, a)) + amount && gsupply(l) == old(gsupply(l)) + amount
  assume func (l *grc20.PrivateLedger) Burn(a address, amount int64) error
    requires acc(Ledger(l))
    ensures  acc(Ledger(l))
    ensures  result == nil ==> gbal(l, a) == old(gbal(l, a)) - amount && gsupply(l) == old(gsupply(l)) - amount

grc20/reg
  assume func grc20reg.Register(cur realm, token *grc20.Token, slug string) string
    requires token != nil
    requires acc(token.id, wildcard) && acc(token.name, wildcard) && acc(token.symbol, wildcard)
    requires acc(token.decimals, wildcard) && acc(token.ledger, wildcard) && acc(token.origRealm, wildcard)
  assume pure func (t grc20.Token) Allowance(owner address, spender address) int64
    requires acc(Ledger(t.ledger), wildcard)
    ensures  result >= 0
  assume pure func (t grc20.Token) RenderHome() string
    requires acc(Ledger(t.ledger), wildcard)
    ensures  len(result) >= 0
  pure func knownTeller(t grc20.Teller) bool
  assume func (l *grc20.PrivateLedger) CallerTeller() grc20.Teller
    ensures result != nil && knownTeller(result)
  assume func (t grc20.Teller) TotalSupply() int64
    requires t != nil
    ensures  knownTeller(t) ==> result >= 0
  assume func (t grc20.Teller) BalanceOf(owner address) int64
    requires t != nil
    ensures  knownTeller(t) ==> result >= 0
  assume func (t grc20.Teller) Allowance(owner address, spender address) int64
    requires t != nil
    ensures  knownTeller(t) ==> result >= 0

grc20/teller
  assume func (t *grc20.Token) ID() string
    requires t != nil
    ensures  len(result) >= 0
  assume func (t *grc20.Token) GetName() string
    ensures len(result) >= 0
  assume func (t *grc20.Token) GetSymbol() string
    ensures len(result) >= 0
  assume func (t *grc20.Token) GetDecimals() int
    ensures result >= 0
  assume func (t *grc20.Token) TotalSupply() int64
    ensures result >= 0
  assume func (t *grc20.Token) RealmTeller(a0 int, rlm realm) grc20.Teller
    requires t != nil
    ensures  result != nil
  assume func (t grc20.Teller) Transfer(a0 int, rlm realm, to address, amount int64) error
    requires t != nil
  assume func (t grc20.Teller) Approve(a0 int, rlm realm, spender address, amount int64) error
    requires t != nil
  assume func (t grc20.Teller) TransferFrom(a0 int, rlm realm, from address, to address, amount int64) error
    requires t != nil

grc20/token
  pure func tokName(t *grc20.Token) string
  pure func tokSymbol(t *grc20.Token) string
  assume func grc20.NewToken(name string, symbol string, decimals int, id seqid.ID, rlm realm) (*grc20.Token, *grc20.PrivateLedger)
    ensures result0 != nil && tokName(result0) == name && tokSymbol(result0) == symbol
    ensures acc(result0.id, wildcard) && acc(result0.name, wildcard) && acc(result0.symbol, wildcard)
    ensures acc(result0.decimals, wildcard) && acc(result0.ledger, wildcard) && acc(result0.origRealm, wildcard)

grc721/core
  assume func (led *grc721.PrivateLedger) ReadToken() *grc721.Token
    requires led != nil
    ensures  true
  assume func (led *grc721.PrivateLedger) RegisterExtension(ext grc721.Extension)
    requires led != nil && ext != nil
    ensures  true
  assume func (tok *grc721.Token) ID() string
    requires tok != nil
    ensures  len(result) >= 0
  assume func (tok *grc721.Token) OwnerOf(tid grc721.TokenID) (address, error)
    requires tok != nil
    ensures  true
  assume pure func (t grc721.TokenID) String() string
    ensures len(result) >= 0

math/defi
  pure func ammSwapOut(x int64, y int64, dx int64) int64
    requires x > 0 && y > 0 && dx >= 0
    ensures  result >= 0 && result < y
    ensures  x * y <= (x + dx) * (y - result)
    ensures  dx == 0 ==> result == 0
  pure func bpsFee(amount int64, feeBps int64) int64
    requires amount >= 0 && feeBps >= 0 && feeBps <= 10000
    ensures  result >= 0 && result <= amount
    ensures  feeBps == 0 ==> result == 0
    ensures  feeBps == 10000 ==> result == amount
  pure func lpShareValue(shares int64, reserve int64, totalShares int64) int64
    requires totalShares > 0 && shares >= 0 && shares <= totalShares && reserve >= 0
    ensures  result >= 0 && result <= reserve
    ensures  shares == 0 ==> result == 0
  pure func linearVesting(totalGrant int64, elapsed int64, duration int64) int64
    requires totalGrant >= 0 && duration > 0 && elapsed >= 0 && elapsed <= duration
    ensures  result >= 0 && result <= totalGrant
    ensures  elapsed == 0 ==> result == 0
    ensures  elapsed == duration ==> result == totalGrant

md/format
  assume pure func md.Bold(text string) string
  assume pure func md.Italic(text string) string
  assume pure func md.Strikethrough(text string) string
  assume pure func md.H1(text string) string
  assume pure func md.H2(text string) string
  assume pure func md.H3(text string) string
  assume pure func md.H4(text string) string
  assume pure func md.H5(text string) string
  assume pure func md.H6(text string) string
  assume pure func md.BulletItem(item string) string
  assume pure func md.Blockquote(text string) string
  assume pure func md.InlineCode(code string) string
  assume pure func md.CodeBlock(content string) string
  assume pure func md.LanguageCodeBlock(language string, content string) string
  assume pure func md.HorizontalRule() string
    ensures len(result) > 0
  assume pure func md.Link(text string, url string) string
  assume pure func md.UserLink(user string) string
  assume pure func md.Image(altText string, url string) string
  assume pure func md.Paragraph(content string) string
  assume pure func md.CollapsibleSection(title string, content string) string
  assume pure func md.EscapeURL(url string) string
  assume pure func md.EscapeText(text string) string

md/mason
  assume func md.Link(text string, url string, title ...string) string

mdtable/table
  assume func (t *mdtable.Table) Append(row []string)
    requires acc(t.Rows)
    ensures  acc(t.Rows)
  assume func (t mdtable.Table) String() string
    ensures  len(result) >= 0

mux/router
  predicate QuerySlice(s []string) { accAll(s, 1/2) }
  pure func muxQueryKey(r *mux.Request, s []string) string
  contract MuxHandler(res *mux.ResponseWriter, req *mux.Request)
    requires res != nil && req != nil && reads(req.Query, 1/2)
    requires forall qk string :: {has(req.Query, qk)} has(req.Query, qk) ==> req.Query[qk] != nil && muxQueryKey(req, req.Query[qk]) == qk && acc(QuerySlice(req.Query[qk]))
    ensures  true
  assume func mux.NewRouter() *mux.Router
    ensures result != nil && acc(result.NotFoundHandler)
  assume func (r *mux.Router) HandleFunc(pattern string, fn mux.HandlerFunc)
    requires fn is MuxHandler
    ensures  true
  assume func (r *mux.Router) Render(reqPath string) string
    ensures len(result) >= 0
  assume func (rw *mux.ResponseWriter) Write(data string)
    ensures true
  assume func (rw *mux.ResponseWriter) Output() string
    ensures len(result) >= 0
  assume func (r *mux.Request) GetVar(key string) string
    ensures len(result) >= 0

neturl/values
  assume func url.Parse(rawURL string) (*url.URL, error)
  assume func url.ParseQuery(query string) (url.Values, error)
  assume func (u *url.URL) Query() url.Values
    requires u != nil
    ensures  result != nil && acc(result)
  assume func (u *url.URL) String() string
    requires u != nil
    ensures  len(result) >= 0
  assume func (v url.Values) Get(key string) string
    ensures len(result) >= 0
  assume func (v url.Values) Set(key string, value string)
    requires v != nil && acc(v)
    ensures  acc(v)
  assume func (v url.Values) Del(key string)
    requires v != nil && acc(v)
    ensures  acc(v)
  assume func (v url.Values) Add(key string, value string)
    requires v != nil && acc(v)
    ensures  acc(v)
  assume func (v url.Values) Encode() string
    ensures len(result) >= 0
  assume pure func url.QueryEscape(s string) string
    ensures len(result) >= len(s)

ownable/assert
  assume func (o *ownable.Ownable) AssertOwnedBy(addr address)
    requires o != nil ==> acc(Owned(o), 1/4)
    ensures  o != nil ==> acc(Owned(o), 1/4)
    ensures  o != nil && addr == ownerOf(o)

ownable/owner
  predicate Owned(o *ownable.Ownable)
  pure func ownerOf(o *ownable.Ownable) address
    requires acc(Owned(o), wildcard)
  assume func ownable.NewWithAddress(addr address) *ownable.Ownable
    ensures result != nil && acc(Owned(result)) && ownerOf(result) == addr
  assume func (o *ownable.Ownable) OwnedBy(addr address) bool
    requires o != nil ==> acc(Owned(o), 1/4)
    ensures  o != nil ==> acc(Owned(o), 1/4)
    ensures  result == (o != nil && addr == ownerOf(o))
  assume pure func (o *ownable.Ownable) Owner() address
    requires o != nil ==> acc(Owned(o), wildcard)
    ensures  o == nil ==> result == ""
    ensures  o != nil ==> result == ownerOf(o)
  assume func (o *ownable.Ownable) TransferOwnership(_ int, rlm realm, newOwner address) error
    requires o != nil ==> acc(Owned(o))
    ensures  o != nil ==> acc(Owned(o))
    ensures  result == nil ==> o != nil && callerOf(rlm) == old(ownerOf(o)) && ownerOf(o) == newOwner && newOwner.IsValid()
    ensures  result != nil && o != nil ==> ownerOf(o) == old(ownerOf(o))
  assume func (o *ownable.Ownable) DropOwnership(_ int, rlm realm) error
    requires o != nil ==> acc(Owned(o))
    ensures  o != nil ==> acc(Owned(o))
    ensures  result == nil ==> o != nil && callerOf(rlm) == old(ownerOf(o)) && ownerOf(o) == ""
    ensures  result != nil && o != nil ==> ownerOf(o) == old(ownerOf(o))

realmpath/parse
  assume func realmpath.Parse(rawPath string) *realmpath.Request
    ensures result != nil && acc(result.Path, wildcard) && acc(result.Realm, wildcard)

regexp/match
  assume func regexp.Compile(expr string) (*regexp.Regexp, error)
    ensures result1 == nil ==> result0 != nil
  assume func regexp.MustCompile(str string) *regexp.Regexp
    ensures result != nil
  assume func (re *regexp.Regexp) MatchString(s string) bool
    requires re != nil
    ensures  true
  assume func (re *regexp.Regexp) String() string
    requires re != nil
    ensures  len(result) >= 0

rotree/wrap
  assume func rotree.Wrap(tree *avl.Tree, makeEntrySafeFn func(any) any) *rotree.ReadOnlyTree
    ensures result != nil

sanitize/md
  assume pure func sanitize.InlineCode(content string) string
    ensures len(result) >= 0
  assume pure func sanitize.InlineText(s string) string
    ensures len(result) >= 0
  assume pure func sanitize.Block(s string) string
    ensures len(result) >= 0
  assume pure func sanitize.Blockquote(text string) string
    ensures len(result) >= 0
  assume pure func sanitize.CodeBlock(content string) string
    ensures len(result) >= 0
  assume pure func sanitize.LanguageCodeBlock(language string, content string) string
    ensures len(result) >= 0
  assume pure func sanitize.URL(s string) string
    ensures len(result) >= 0
  assume pure func sanitize.ImageURL(s string) string
    ensures len(result) >= 0
  assume pure func sanitize.UserName(s string) string
    ensures len(result) >= 0
  assume pure func sanitize.FootnoteDefinition(name string, text string) string
    ensures len(result) >= 0
  assume pure func sanitize.LinkReferenceDefinition(label string, url string, title string) string
    ensures len(result) >= 0
  assume pure func sanitize.HTMLEscape(s string) string
    ensures len(result) >= 0
  assume pure func sanitize.TableCell(s string) string
    ensures len(result) >= 0
  assume pure func sanitize.BechString(s string, prefix string) string
    ensures len(result) >= 0

seqid/seqid
  assume pure func (i seqid.ID) String() string
    ensures len(result) == 7 || len(result) == 13
  assume pure func (i seqid.ID) Binary() string
    ensures len(result) == 8

sort/sort
  assume func sort.Sort(data sort.Interface)
    requires data != nil
    ensures  true

std/address
  assume pure func (a address) IsValid() bool
  assume pure func (a address) String() string
    ensures result == a

std/bits
  assume pure func bits.Len64(x uint64) int
    ensures 0 <= result && result <= 64 && (result == 0) == (x == 0)
  assume pure func bits.LeadingZeros64(x uint64) int
    ensures 0 <= result && result <= 64 && (result == 64) == (x == 0)
  assume func bits.Add64(x uint64, y uint64, carry uint64) (uint64, uint64)
    ensures result0 >= 0 && (result1 == 0 || result1 == 1)
    ensures (carry == 0 || carry == 1) && result1 == 0 ==> result0 == x + y + carry
  assume func bits.Sub64(x uint64, y uint64, borrow uint64) (uint64, uint64)
    ensures result0 >= 0 && (result1 == 0 || result1 == 1)
    ensures (borrow == 0 || borrow == 1) ==> (result1 == 0) == (x >= y + borrow)
    ensures (borrow == 0 || borrow == 1) && result1 == 0 ==> result0 == x - y - borrow
  assume func bits.Mul64(x uint64, y uint64) (uint64, uint64)
    ensures result0 >= 0 && result1 >= 0
    ensures (x == 0 || y == 0) ==> result0 == 0 && result1 == 0
    ensures result0 == 0 ==> result1 == x * y
  assume func bits.Div64(hi uint64, lo uint64, y uint64) (uint64, uint64)
    requires y > 0 && hi < y
    ensures  result0 >= 0 && result1 >= 0 && result1 < y
    ensures  hi == 0 ==> result0 == lo / y && result1 == lo % y

std/bytes
  assume func (b *bytes.Buffer) WriteString(s string) (int, error)
    ensures result0 == len(s) && result1 == nil
  assume func (b *bytes.Buffer) WriteByte(c byte) error
    ensures result == nil
  assume func (b *bytes.Buffer) WriteRune(r rune) (int, error)
    ensures result0 >= 1 && result1 == nil
  assume func (b *bytes.Buffer) Len() int
    ensures result >= 0
  assume func (b *bytes.Buffer) String() string
    ensures len(result) >= 0
  assume func (b *bytes.Buffer) Reset()
    ensures true
  assume func (b *bytes.Buffer) Grow(n int)
    ensures true
  assume func bytes.NewBufferString(s string) *bytes.Buffer
    ensures result != nil
  assume func bytes.Equal(a []byte, b []byte) bool
    ensures true
  assume func bytes.Compare(a []byte, b []byte) int
    ensures result == -1 || result == 0 || result == 1
  assume func bytes.Contains(b []byte, subslice []byte) bool
    ensures true
  assume func bytes.HasPrefix(s []byte, prefix []byte) bool
    ensures true
  assume func bytes.HasSuffix(s []byte, suffix []byte) bool
    ensures true

std/calls
  assume func (b *strings.Builder) Grow(n int)
  assume func (b *strings.Builder) WriteByte(c byte) error
    ensures result == nil
  assume func (b *strings.Builder) String() string
  assume func (re *regexp.Regexp) MatchString(s string) bool
  assume func chain.Emit(typ string, attrs ...string)
  assume pure func runtime.ChainHeight() int64
    ensures result >= 0
  assume pure func runtime.ChainID() string
  assume func (r realm) String() string

std/chain
  assume pure func chain.NewCoin(denom string, amount int64) chain.Coin
    ensures result.Denom == denom && result.Amount == amount
  assume pure func (c chain.Coin) IsPositive() bool
    ensures result == (c.Amount > 0)
  assume pure func (c chain.Coin) IsNegative() bool
    ensures result == (c.Amount < 0)
  assume pure func (c chain.Coin) IsZero() bool
    ensures result == (c.Amount == 0)
  assume pure func (c chain.Coin) String() string
    ensures len(result) >= 0
  assume func (cz chain.Coins) String() string
    ensures len(result) >= 0
  assume func (cz chain.Coins) IsZero() bool
    ensures true
  assume func (cz chain.Coins) Add(b chain.Coins) chain.Coins
    ensures true
  assume pure func chain.CoinDenom(pkgPath string, coinName string) string
    ensures len(result) >= 0
  assume pure func chain.PackageAddress(pkgPath string) address
    ensures len(result) >= 0

std/errors
  assume func errors.New(text string) error
    ensures result != nil

std/html
  assume pure func html.EscapeString(s string) string
    ensures len(result) >= len(s)
    ensures s == "" ==> result == ""
  assume pure func html.UnescapeString(s string) string
    ensures len(result) <= len(s)
    ensures s == "" ==> result == ""

std/markdown
  assume pure func markdown.StripBidiAndZeroWidth(s string) string
    ensures len(result) <= len(s)
  assume pure func markdown.NormalizeBreaks(s string) string
    ensures len(result) <= len(s)
  assume pure func markdown.EscapeInline(s string) string
    ensures len(result) >= 0
  assume pure func markdown.EscapeTitle(s string) string
    ensures len(result) >= 0
  assume pure func markdown.PercentEncodeURL(s string) string
    ensures len(result) >= 0
  assume pure func markdown.MatchCharsetN(s string, firstLo uint64, firstHi uint64, restLo uint64, restHi uint64, minLen int, maxLen int) bool
    ensures result ==> minLen <= len(s) && len(s) <= maxLen
  assume pure func markdown.CodeFence(content string, minCount int) string
    ensures len(result) >= 1 && (1 <= minCount && minCount <= 1024 ==> len(result) >= minCount) && (minCount > 1024 ==> len(result) >= 1024)
  assume pure func markdown.EscapeBlockHazards(s string) string
    ensures len(result) >= 0
  assume pure func markdown.EscapeBlockHazardsRich(s string) string
    ensures len(result) >= 0

std/overflow
  assume func overflow.Add64p(a int64, b int64) int64
    ensures result == a + b
    ensures -9223372036854775808 <= result && result <= 9223372036854775807
  assume func overflow.Sub64p(a int64, b int64) int64
    ensures result == a - b
    ensures -9223372036854775808 <= result && result <= 9223372036854775807

std/realm
  assume pure func (r realm) Address() address
  assume pure func (r realm) PkgPath() string
  assume pure func (r realm) Previous() realm
  assume pure func (r realm) IsCode() bool
    ensures result == (r.PkgPath() != "")
  assume pure func (r realm) IsUserCall() bool
    ensures result == (r.PkgPath() == "")
  assume pure func (r realm) IsUserRun() bool
  assume pure func (r realm) IsUser() bool
    ensures result == (r.IsUserCall() || r.IsUserRun())
  assume pure func (r realm) IsEphemeral() bool
  assume pure func (r realm) Subpath() string
  assume func (r realm) IsCurrent() bool
  pure func callerOf(r realm) address { r.Previous().Address() }
  pure func currentRealm() realm
  pure func previousRealm() realm
  pure func originCaller() address

std/slicesplit
  assume func strings.Split(s string, sep string) []string
    ensures ownsAll(result) && len(result) >= 0 && len(result) <= cap(result)
    ensures sep != "" ==> len(result) >= 1
    raw ensures res0.slice_off >= 0
  assume func strings.SplitN(s string, sep string, n int) []string
    ensures ownsAll(result) && len(result) >= 0 && len(result) <= cap(result)
    ensures sep != "" && n > 0 ==> len(result) >= 1
    raw ensures res0.slice_off >= 0
  assume func strings.Fields(s string) []string
    ensures ownsAll(result) && len(result) >= 0 && len(result) <= cap(result)
    raw ensures res0.slice_off >= 0

std/strconv
  assume pure func strconv.Itoa(i int) string
    ensures len(result) >= 1 && (result[0] == 45) == (i < 0)
    ensures forall k int :: 0 <= k && k < len(result) && (k > 0 || i >= 0) ==> 48 <= result[k] && result[k] <= 57
  assume func strconv.Atoi(s string) (int, error)
    ensures forall n int :: {strconv.Itoa(n)} -9223372036854775808 <= n && n <= 9223372036854775807 && s == strconv.Itoa(n) ==> result0 == n && result1 == nil
  assume pure func strconv.FormatUint(i uint64, base int) string
    requires i >= 0
    ensures base == 10 ==> len(result) >= 1 && len(result) <= 20 && (len(result) == 1) == (i < 10)
    ensures forall k int :: base == 10 && 0 <= k && k < len(result) ==> 48 <= result[k] && result[k] <= 57
    ensures base == 10 && i > 0 ==> len(result) >= 1 && result[0] != 48
    ensures base == 10 && i <= 9223372036854775807 ==> result == strconv.Itoa(i)
  assume pure func strconv.FormatInt(i int64, base int) string
    ensures base == 10 ==> len(result) >= 1 && (result[0] == 45) == (i < 0)
    ensures base == 10 ==> result == strconv.Itoa(i)
  assume pure func strconv.FormatBool(b bool) string
    ensures b ==> result == "true"
    ensures !b ==> result == "false"
  assume func strconv.ParseBool(str string) (bool, error)
    ensures str == "true" ==> result0 && result1 == nil
    ensures str == "false" ==> !result0 && result1 == nil
  assume func strconv.ParseInt(s string, base int, bitSize int) (int64, error)
    ensures base == 10 && bitSize == 64 && s == "0" ==> result0 == 0 && result1 == nil
  assume func strconv.ParseUint(s string, base int, bitSize int) (uint64, error)
    ensures base == 10 && bitSize == 64 && s == "0" ==> result0 == 0 && result1 == nil

std/strings
  assume pure func strings.Contains(s string, substr string) bool
    ensures exists a string :: exists b string :: result ==> s == a + (substr + b)
    ensures forall a string :: forall b string :: s == a + (substr + b) ==> result
  assume pure func strings.HasPrefix(s string, prefix string) bool
    ensures exists b string :: result ==> s == prefix + b
    ensures forall b string :: s == prefix + b ==> result
  assume pure func strings.HasSuffix(s string, suffix string) bool
    ensures exists a string :: result ==> s == a + suffix
    ensures forall a string :: s == a + suffix ==> result
  assume pure func strings.Index(s string, substr string) int
    ensures -1 <= result
    ensures result >= 0 ==> result + len(substr) <= len(s)
    ensures forall k int :: result >= 0 && 0 <= k && k < len(substr) ==> result + k < len(s) && s[result + k] == substr[k]
    ensures (result == -1) == !strings.Contains(s, substr)
  assume pure func strings.Repeat(s string, count int) string
    ensures count >= 0 ==> len(result) == len(s) * count
    ensures forall k int :: count > 0 && 0 <= k && k < len(s) ==> k < len(result) && result[k] == s[k]
    ensures forall k int :: count >= 0 && 0 <= k && k + len(s) < len(result) ==> result[k + len(s)] == result[k]
  assume pure func strings.TrimSpace(s string) string
    ensures exists a string :: exists b string :: s == a + (result + b)
    ensures len(result) > 0 ==> result[0] != 32 && (result[0] < 9 || result[0] > 13)
    ensures len(result) > 0 ==> result[len(result) - 1] != 32 && (result[len(result) - 1] < 9 || result[len(result) - 1] > 13)
    ensures len(s) > 0 && s[0] < 128 && s[0] != 32 && (s[0] < 9 || s[0] > 13) && s[len(s) - 1] < 128 && s[len(s) - 1] != 32 && (s[len(s) - 1] < 9 || s[len(s) - 1] > 13) ==> result == s
  assume pure func strings.TrimPrefix(s string, prefix string) string
    ensures strings.HasPrefix(s, prefix) ==> s == prefix + result
    ensures !strings.HasPrefix(s, prefix) ==> result == s
  assume pure func strings.TrimSuffix(s string, suffix string) string
    ensures strings.HasSuffix(s, suffix) ==> s == result + suffix
    ensures !strings.HasSuffix(s, suffix) ==> result == s
  assume pure func strings.ToLower(s string) string
    ensures len(s) == 0 ==> len(result) == 0
  assume pure func strings.ToUpper(s string) string
    ensures len(s) == 0 ==> len(result) == 0
  assume pure func strings.EqualFold(s string, t string) bool
    ensures s == t ==> result
  assume func (b *strings.Builder) WriteString(s string) (int, error)
    ensures result0 == len(s) && result1 == nil
  assume func (b *strings.Builder) WriteRune(r rune) (int, error)
    ensures result0 >= 1 && result1 == nil
  assume func (b *strings.Builder) Len() int
    ensures result >= 0
  assume pure func strings.Count(s string, substr string) int
    ensures result >= 0
    ensures s == "" && substr == "" ==> result == 1
  assume pure func strings.LastIndex(s string, substr string) int
    ensures -1 <= result
    ensures result >= 0 ==> result + len(substr) <= len(s)
  assume pure func strings.Compare(a string, b string) int
    ensures (result == 0) == (a == b)
    ensures result == -1 || result == 0 || result == 1
  assume pure func strings.Replace(s string, old string, newStr string, n int) string
    ensures n == 0 ==> result == s
  assume pure func strings.ReplaceAll(s string, old string, newStr string) string
    ensures old == newStr ==> result == s
  assume pure func strings.Trim(s string, cutset string) string
    ensures len(result) <= len(s)
  assume pure func strings.TrimLeft(s string, cutset string) string
    ensures len(result) <= len(s)
  assume pure func strings.TrimRight(s string, cutset string) string
    ensures len(result) <= len(s)
  assume func strings.Cut(s string, sep string) (string, string, bool)
    ensures result2 ==> s == result0 + sep + result1
    ensures !result2 ==> result0 == s && result1 == ""
  assume func strings.CutPrefix(s string, prefix string) (string, bool)
    ensures result1 ==> s == prefix + result0
    ensures !result1 ==> result0 == s
  assume func strings.CutSuffix(s string, suffix string) (string, bool)
    ensures result1 ==> s == result0 + suffix
    ensures !result1 ==> result0 == s
  assume func strings.Join(elems []string, sep string) string
    ensures len(result) >= 0
  assume func strings.Split(s string, sep string) []string
    ensures ownsAll(result) && len(result) >= 0
  assume func strings.SplitN(s string, sep string, n int) []string
    ensures ownsAll(result) && len(result) >= 0
  assume func strings.Fields(s string) []string
    ensures ownsAll(result) && len(result) >= 0
  assume func (b *strings.Builder) String() string
    ensures len(result) >= 0
  assume func (b *strings.Builder) WriteByte(c byte) error
    ensures result == nil
  assume func (b *strings.Builder) Grow(n int)
    ensures true
  assume func (b *strings.Builder) Reset()
    ensures true

std/time
  assume func time.Now() time.Time
  assume pure func (t time.Time) Before(u time.Time) bool
    ensures t == u ==> !result
  assume pure func (t time.Time) After(u time.Time) bool
    ensures t == u ==> !result
  assume pure func (t time.Time) Equal(u time.Time) bool
    ensures t == u ==> result
  assume pure func (t time.Time) IsZero() bool
  assume pure func (t time.Time) Unix() int64

strings/scan
  assume pure func strings.IndexByte(s string, c byte) int
    ensures -1 <= result && result < len(s)
    ensures result >= 0 ==> s[result] == c
  assume pure func strings.ContainsAny(s string, chars string) bool
    ensures chars == "" ==> !result
  assume pure func strings.ContainsRune(s string, r rune) bool
    ensures s == "" ==> !result
  assume pure func strings.ReplaceAll(s string, oldStr string, newStr string) string
    ensures len(result) >= 0
    ensures len(oldStr) >= 1 && len(newStr) >= 1 ==> len(result) <= len(s) * len(newStr)

txlink/call
  assume func (r txlink.Realm) Call(fn string, args []string) string
    requires readsAll(args, 1/4)
    ensures  readsAll(args, 1/4)
    ensures  len(result) >= 11 + len(fn)

uint256/ops
  assume func uint256.Zero() *uint256.Uint
    ensures result != nil && acc(result.arr)
  assume func uint256.NewUint(val uint64) *uint256.Uint
    ensures result != nil && acc(result.arr)
  assume func uint256.FromDecimal(decimal string) (*uint256.Uint, error)
    ensures result1 == nil ==> result0 != nil && acc(result0.arr)
  assume func (z *uint256.Uint) Set(x *uint256.Uint) *uint256.Uint
    requires z != nil && acc(z.arr) && x != nil
    ensures  acc(z.arr) && result == z
  assume func (z *uint256.Uint) SetUint64(x uint64) *uint256.Uint
    requires z != nil && acc(z.arr)
    ensures  acc(z.arr) && result == z
  assume func (z *uint256.Uint) Clear() *uint256.Uint
    requires z != nil && acc(z.arr)
    ensures  acc(z.arr) && result == z
  assume func (z *uint256.Uint) Add(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
    requires z != nil && acc(z.arr) && x != nil && y != nil
    ensures  acc(z.arr) && result == z
  assume func (z *uint256.Uint) Sub(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
    requires z != nil && acc(z.arr) && x != nil && y != nil
    ensures  acc(z.arr) && result == z
  assume func (z *uint256.Uint) Mul(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
    requires z != nil && acc(z.arr) && x != nil && y != nil
    ensures  acc(z.arr) && result == z
  assume func (z *uint256.Uint) Div(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
    requires z != nil && acc(z.arr) && x != nil && y != nil
    ensures  acc(z.arr) && result == z
  assume func (z *uint256.Uint) DivMod(x *uint256.Uint, y *uint256.Uint, m *uint256.Uint) (*uint256.Uint, *uint256.Uint)
    requires z != nil && acc(z.arr) && x != nil && y != nil && m != nil && (m != z ==> acc(m.arr))
    ensures  acc(z.arr) && (m != z ==> acc(m.arr)) && result0 == z && result1 == m
  assume func (z *uint256.Uint) AddOverflow(x *uint256.Uint, y *uint256.Uint) (*uint256.Uint, bool)
    requires z != nil && acc(z.arr) && x != nil && y != nil
    ensures  acc(z.arr) && result0 == z
  assume func (z *uint256.Uint) SubOverflow(x *uint256.Uint, y *uint256.Uint) (*uint256.Uint, bool)
    requires z != nil && acc(z.arr) && x != nil && y != nil
    ensures  acc(z.arr) && result0 == z
  assume func (z *uint256.Uint) Neg(x *uint256.Uint) *uint256.Uint
    requires z != nil && acc(z.arr) && x != nil
    ensures  acc(z.arr) && result == z
  assume func (z *uint256.Uint) Not(x *uint256.Uint) *uint256.Uint
    requires z != nil && acc(z.arr) && x != nil
    ensures  acc(z.arr) && result == z
  assume func (z *uint256.Uint) And(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
    requires z != nil && acc(z.arr) && x != nil && y != nil
    ensures  acc(z.arr) && result == z
  assume func (z *uint256.Uint) Or(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
    requires z != nil && acc(z.arr) && x != nil && y != nil
    ensures  acc(z.arr) && result == z
  assume func (z *uint256.Uint) Xor(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
    requires z != nil && acc(z.arr) && x != nil && y != nil
    ensures  acc(z.arr) && result == z
  assume func (z *uint256.Uint) Rsh(x *uint256.Uint, n uint) *uint256.Uint
    requires z != nil && acc(z.arr) && x != nil
    ensures  acc(z.arr) && result == z
  assume func (z *uint256.Uint) Lsh(x *uint256.Uint, n uint) *uint256.Uint
    requires z != nil && acc(z.arr) && x != nil
    ensures  acc(z.arr) && result == z
  assume func (z *uint256.Uint) IsZero() bool
    requires z != nil
    ensures  true
  assume func (z *uint256.Uint) Eq(x *uint256.Uint) bool
    requires z != nil && x != nil
    ensures  true
  assume func (z *uint256.Uint) Gt(x *uint256.Uint) bool
    requires z != nil && x != nil
    ensures  true
  assume func (z *uint256.Uint) Cmp(x *uint256.Uint) int
    requires z != nil && x != nil
    ensures  result == -1 || result == 0 || result == 1
  assume func (z *uint256.Uint) Uint64() uint64
    requires z != nil
    ensures  0 <= result
  assume func (z *uint256.Uint) BitLen() int
    requires z != nil
    ensures  0 <= result && result <= 256
  assume func (z *uint256.Uint) Dec() string
    requires z != nil
    ensures  len(result) >= 1

uint256/uint256
  predicate U256(u *uint256.Uint)
  pure func u256(u *uint256.Uint) int
    requires acc(U256(u), wildcard)
    ensures  0 <= result && result <= 115792089237316195423570985008687907853269984665640564039457584007913129639935
  assume func uint256.Zero() *uint256.Uint
    ensures result != nil && acc(U256(result)) && u256(result) == 0
  assume func uint256.One() *uint256.Uint
    ensures result != nil && acc(U256(result)) && u256(result) == 1
  assume func uint256.NewUint(val uint64) *uint256.Uint
    ensures result != nil && acc(U256(result)) && u256(result) == val
  assume func (z *uint256.Uint) Clone() *uint256.Uint
    requires acc(U256(z), wildcard)
    ensures  acc(U256(z), wildcard) && result != nil && acc(U256(result)) && u256(result) == u256(z) && u256(z) == old(u256(z))
  assume pure func (z *uint256.Uint) IsZero() bool
    requires acc(U256(z), wildcard)
    ensures  result == (u256(z) == 0)
  assume pure func (z *uint256.Uint) Eq(x *uint256.Uint) bool
    requires acc(U256(z), wildcard) && acc(U256(x), wildcard)
    ensures  result == (u256(z) == u256(x))
  assume pure func (z *uint256.Uint) Neq(x *uint256.Uint) bool
    requires acc(U256(z), wildcard) && acc(U256(x), wildcard)
    ensures  result == (u256(z) != u256(x))
  assume pure func (z *uint256.Uint) Lt(x *uint256.Uint) bool
    requires acc(U256(z), wildcard) && acc(U256(x), wildcard)
    ensures  result == (u256(z) < u256(x))
  assume pure func (z *uint256.Uint) Lte(x *uint256.Uint) bool
    requires acc(U256(z), wildcard) && acc(U256(x), wildcard)
    ensures  result == (u256(z) <= u256(x))
  assume pure func (z *uint256.Uint) Gt(x *uint256.Uint) bool
    requires acc(U256(z), wildcard) && acc(U256(x), wildcard)
    ensures  result == (u256(z) > u256(x))
  assume pure func (z *uint256.Uint) Gte(x *uint256.Uint) bool
    requires acc(U256(z), wildcard) && acc(U256(x), wildcard)
    ensures  result == (u256(z) >= u256(x))
  assume pure func (z *uint256.Uint) Cmp(x *uint256.Uint) int
    requires acc(U256(z), wildcard) && acc(U256(x), wildcard)
    ensures  (u256(z) < u256(x) ==> result == -1) && (u256(z) == u256(x) ==> result == 0) && (u256(z) > u256(x) ==> result == 1)
  assume pure func (z *uint256.Uint) Uint64() uint64
    requires acc(U256(z), wildcard)
    ensures  0 <= result && (u256(z) <= 18446744073709551615 ==> result == u256(z))
  assume func (z *uint256.Uint) Set(x *uint256.Uint) *uint256.Uint
    requires acc(U256(z)) && acc(U256(x), wildcard)
    ensures  result == z && acc(U256(z)) && acc(U256(x), wildcard) && u256(z) == old(u256(x)) && (z != x ==> u256(x) == old(u256(x)))
  assume func (z *uint256.Uint) AddOverflow(x *uint256.Uint, y *uint256.Uint) (*uint256.Uint, bool)
    requires acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
    ensures  result0 == z && acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
    ensures  (z != x ==> u256(x) == old(u256(x))) && (z != y ==> u256(y) == old(u256(y)))
    ensures  result1 == (old(u256(x)) + old(u256(y)) > 115792089237316195423570985008687907853269984665640564039457584007913129639935)
    ensures  !result1 ==> u256(z) == old(u256(x)) + old(u256(y))
  assume func (z *uint256.Uint) SubOverflow(x *uint256.Uint, y *uint256.Uint) (*uint256.Uint, bool)
    requires acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
    ensures  result0 == z && acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
    ensures  (z != x ==> u256(x) == old(u256(x))) && (z != y ==> u256(y) == old(u256(y)))
    ensures  result1 == (old(u256(x)) < old(u256(y)))
    ensures  !result1 ==> u256(z) == old(u256(x)) - old(u256(y))
  assume func (z *uint256.Uint) MulOverflow(x *uint256.Uint, y *uint256.Uint) (*uint256.Uint, bool)
    requires acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
    ensures  result0 == z && acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
    ensures  (z != x ==> u256(x) == old(u256(x))) && (z != y ==> u256(y) == old(u256(y)))
    ensures  result1 == (old(u256(x)) * old(u256(y)) > 115792089237316195423570985008687907853269984665640564039457584007913129639935)
    ensures  !result1 ==> u256(z) == old(u256(x)) * old(u256(y))
  assume func (z *uint256.Uint) Add(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
    requires acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
    ensures  result == z && acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
    ensures  (z != x ==> u256(x) == old(u256(x))) && (z != y ==> u256(y) == old(u256(y)))
    ensures  old(u256(x)) + old(u256(y)) <= 115792089237316195423570985008687907853269984665640564039457584007913129639935 ==> u256(z) == old(u256(x)) + old(u256(y))
  assume func (z *uint256.Uint) Sub(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
    requires acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
    ensures  result == z && acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
    ensures  (z != x ==> u256(x) == old(u256(x))) && (z != y ==> u256(y) == old(u256(y)))
    ensures  old(u256(x)) >= old(u256(y)) ==> u256(z) == old(u256(x)) - old(u256(y))
  assume func (z *uint256.Uint) Mul(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
    requires acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
    ensures  result == z && acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
    ensures  (z != x ==> u256(x) == old(u256(x))) && (z != y ==> u256(y) == old(u256(y)))
    ensures  old(u256(x)) * old(u256(y)) <= 115792089237316195423570985008687907853269984665640564039457584007913129639935 ==> u256(z) == old(u256(x)) * old(u256(y))
  assume func (z *uint256.Uint) Div(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
    requires acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
    ensures  result == z && acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
    ensures  (z != x ==> u256(x) == old(u256(x))) && (z != y ==> u256(y) == old(u256(y)))
    ensures  (old(u256(y)) == 0 ==> u256(z) == 0) && (old(u256(y)) > 0 ==> u256(z) == old(u256(x)) / old(u256(y)))
  assume func (z *uint256.Uint) Mod(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
    requires acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
    ensures  result == z && acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
    ensures  (z != x ==> u256(x) == old(u256(x))) && (z != y ==> u256(y) == old(u256(y)))
    ensures  (old(u256(y)) == 0 ==> u256(z) == 0) && (old(u256(y)) > 0 ==> u256(z) == old(u256(x)) % old(u256(y)))

users/resolve
  assume func users.ResolveName(name string) (*users.UserData, bool)
    ensures result0 != nil ==> acc(result0.addr, wildcard) && acc(result0.username, wildcard) && acc(result0.deleted, wildcard)
  assume func users.ResolveAddress(addr address) *users.UserData
    ensures result != nil ==> acc(result.addr, wildcard) && acc(result.username, wildcard) && acc(result.deleted, wildcard)
  assume func users.ResolveAny(input string) (*users.UserData, bool)
    ensures result0 != nil ==> acc(result0.addr, wildcard) && acc(result0.username, wildcard) && acc(result0.deleted, wildcard)
  assume pure func (u users.UserData) RenderLink(text string) string
    ensures len(result) >= 0
  assume pure func users.Canonicalize(s string) string
    ensures len(result) >= 0
  assume pure func (u users.UserData) Addr() address
    ensures result == u.addr
  assume pure func (u users.UserData) Name() string
    ensures result == u.username
  assume func users.RegisterUser(cur realm, name string, addr address) error
    ensures true
  assume func users.RegisterUserIgnoreCanonical(cur realm, name string, addr address) error
    ensures true
```
<!-- END REF modules -->

## Refusals

When the translator cannot model a construct honestly it refuses it and names
the construct; it never guesses. `gen-specref.sh` finds every `errorf(` call
whose message says `unsupported` or `refus`, and the table below is that
catalogue: the message template and one line of what to do about it. Templates
built at run time (a `fmt.Sprintf` argument, or a format chosen by a variable)
are not here, because there is no fixed text to list. `check-specref.sh`
re-generates the table and diffs it.

Five of them, in the constructs people meet first:

<!-- gnoprove: refuses "no term that can trigger it" -->
```go
package clauses

// @ ensures forall k int :: k > 0
func Any() bool {
	return true
}
```

The quantifier has no term the prover can pick out, so the clause is refused
rather than guessed. Name one in a trigger: `forall k int :: {f(k)} ...`.

<!-- gnoprove: translates -->
```go
package clauses

// @ requires owns(m)
// @ ensures  owns(m) && !has(m, "k")
func Clear(m map[string]int) {
	delete(m, "k")
}
```

`delete(m, k)` is modelled through a per-type helper method: a `nil` map is a
no-op, and a non-nil map removes `k` from its domain while keeping every other
key's presence and value and updating `len(m)`.

<!-- gnoprove: refuses "recover() is unsupported" -->
```go
package clauses

func Recover() any {
	return recover()
}
```

A recovered panic returns through a path the model cuts, so there is no honest
translation of `recover()`. Leave the panic path out of the proved function.

Code of others may recover too. Three places are refused, because what was
written before the panic would stay: `defer f()` where nobody knows `f`, a
function handed to a library that recovers, and, in a package with a rule, a
call into code of others while a function they can reach panics halfway through
a change of what the rule reads. An exported function that panics halfway
itself is not refused: someone who calls it may recover and go on, so that
nobody does is printed on PREMISES as `panics:`, and `// @ nopanic` proves it.

<!-- gnoprove: refuses "it is a function value, which may call recover" -->
```go
package clauses

func Deferred(f func()) int {
	defer f()
	return 1
}
```

The VM gives some expressions another type than Go does. Where that shows, the
line is refused and the message says what to write instead.

<!-- gnoprove: refuses "the VM leaves it a bool" -->
```go
package clauses

type Flag bool

func Big(x int) Flag { return x > 2 }
```

<!-- gnoprove: refuses "the VM gives it no type" -->
```go
package clauses

func Small(a, b int) int {
	x := !(a > b) // write: var x bool = !(a > b)
	switch x {
	case true: // on the VM this case is never taken
		return 1
	}
	return 2
}
```

<!-- gnoprove: refuses "the VM shifts the constant as a number of any size" -->
```go
package clauses

func Fits(n int) bool { return 1<<n > 0 }
```

<!-- gnoprove: refuses "the VM takes two shifted constants together as an int" -->
```go
package clauses

// int8 in Go; an int in the VM, which keeps the bits above
func Two(j int) int8 { return 1<<j + 1<<j }
```

<!-- gnoprove: refuses "operator << is not in the ghost language" -->
```go
package clauses

// @ requires x << 1 > 0
func Shift(x int) int {
	return x * 2
}
```

Shifts are not modelled: the width of the integer that shifts is not known
here, so which bits leave the top is not either. State the arithmetic without
the shift, or use `// @raw`.

<!-- gnoprove: refuses "unary ^ is not in the ghost language" -->
```go
package clauses

// @ requires ^x > 0
func Flip(x int) int {
	return -x
}
```

The same holds for bitwise not, `&`, `|` and `&^`: integer width is
uninterpreted, so the result of a bit operation is not a number the model can
reason about.

<!-- BEGIN REF refusals (generated by gen-specref.sh) -->
| Message template | What to do |
| --- | --- |
| `` %T is not in the ghost language yet; use `// @raw` `` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `%s %s; the call is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `%s holds %s by value as a heap object, so it cannot be used by value: a copy would share the object Go copies, which is unsupported` | hold the value where the model gives it a location; a copy shares what Go copies |
| `%s holds %s by value, and %s has pointer methods, so it cannot be used by value: a copy would share the object Go copies, through a value receiver, which is unsupported` | keep the value behind an address; a copy would share what Go copies |
| `%s holds %s by value, and %s has pointer methods, so it cannot be used by value: a copy would share the object Go copies, which is unsupported` | keep the value behind an address; a copy would share what Go copies |
| `%s holds an array this package slices, so it cannot be used by value: a copy would share the buffer that Go copies, which is unsupported` | hold the value where the model gives it a location; a copy shares what Go copies |
| `%s in %s is unsupported: the translation leaves it out, and the VM runs it` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `%s is a variable of this function here and the package's elsewhere, which is unsupported: rename the variable` | give it a name nothing else in the package has |
| `%s is also a variable of this function, so which one the call means is not known, which is unsupported: rename the variable` | give it a name nothing else in the package has |
| `%s is not a basic type: nothing to unbox` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `%s is the package's here and a variable of this function elsewhere, which is unsupported: rename the variable` | give it a name nothing else in the package has |
| `%s is the unnamed result here and also %s, so which one it means is not known, which is unsupported: rename that or name the result` | give it a name nothing else in the package has |
| `%s is unsupported here: this function literal's contract calls its parameter %s so, and the code may mean another %s (name the literal's parameter as the contract does)` | supply a function literal, package function or method value that fits the contract |
| `%s is unsupported inside a verified loop` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `%s is unsupported: %s is an imported type whose fields its own methods own` | import the package that declares the name |
| `%s is unsupported: field %s is a struct held by reference` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `%s is unsupported: field %s is an array this package slices, so copying the header would share the buffer Go copies` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `%s is unsupported: no element type for field %s` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `%s is unsupported: the result does not wrap to the target width` | make the integer width explicit at the call site |
| `%s over %s has no term that can trigger it; write one as {term}` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `%s over %s is unsupported here: the values of that type cannot be told from others` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `%s's clauses on self are unsupported unless its requires and ensures say the same: the value carries them across every call` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `%s( is unsupported: this package declares %s, and it is also a word of the contract language; rename the function` | supply a function literal, package function or method value that fits the contract |
| `%s, which is unsupported: name what the rule can read` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `&%s{...} is unsupported: its fields are not known` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `IsCurrent in a crossing function's contract is not modelled (the callee's frame is not the caller's)` | supply a function literal, package function or method value that fits the contract |
| `IsCurrent reads the caller's frame, and this declaration takes no ghost top` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `` `%s()` names a binding that shadows the realm-context builtin: a specification cannot call a function value `` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `` `%s()` needs the frame model: a `// PKGPATH:` line or a gnomod.toml `` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `` `%s()` reads the caller's frame, and this declaration takes no ghost top `` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `` `%s` %s, so a specification cannot call it `` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `` `%s` %s, so it is not a pure function a specification may call `` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `` `%s` cannot be compared here: it is held as an object; name its fields `` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `` `%s` cannot be compared under %s: it is held as an object; name its fields `` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `` `%s` cannot be compared: == on a tree compares its root, not its entries; compare the entries (bal, has) or the size `` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `` `%s` does not fit a %s `` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `` `%s` has no field %s `` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `` `%s` has no pure contract (and requires the realm frame model `// PKGPATH:` or `gnomod.toml`), so a specification cannot call it `` | supply a function literal, package function or method value that fits the contract |
| `` `%s` has no pure contract, so a specification cannot call it `` | supply a function literal, package function or method value that fits the contract |
| `` `%s` has no value as a %s `` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `` `%s` is a ghost declaration that could not be translated `` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `` `%s` is a variable of %s, which may change it at any call `` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `` `%s` is declared by the specification module %q, which this file does not use `` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `` `%s` is not a pointer `` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `` `%s` is not a pure function, so a specification cannot call it `` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `` `%s` is not a struct `` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `` `%s` is not supported as a value: %s has no value encoding here; name its fields `` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `` `%s` is not supported as a value: %s is opaque here; name its fields `` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `` `%s` is not supported as a value: it holds a slice, map or function, whose content == does not see; name its fields `` | use a map key and value type the ghost language carries |
| `` `%s` is not supported as a value: its elements are held as objects `` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `` `%s` is not supported as a value: its field %s is held as an object; name its fields `` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `` `%s` is promoted through an embedded field this cannot read out `` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `` `%s` names a contract, not a function: a specification cannot call it `` | supply a function literal, package function or method value that fits the contract |
| `` `// @ after` above a statement that is not a return is unsupported: write it below the statement, without `after` `` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `` `// @ after` is unsupported above this return `` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `` `// @ slot %s` on %s is unsupported: %s has the shape %s `` | bind the slot to a contract with `// @ slot C`, and store a value that fits it |
| `` `// @ slot %s` on %s is unsupported: it is not of function type `` | bind the slot to a contract with `// @ slot C`, and store a value that fits it |
| `` `// @ slot %s` on %s is unsupported: its type has pointer methods, and one can store into the slot with no fit `` | keep the value behind an address; a copy would share what Go copies |
| `` `// @ slot %s` on %s is unsupported: no contract named %s `` | bind the slot to a contract with `// @ slot C`, and store a value that fits it |
| `` `// @ slot %s` on the exported %s is unsupported: an exported slot can be stored into from another package, which owes no fit `` | bind the slot to a contract with `// @ slot C`, and store a value that fits it |
| `` `:=` on %s is unsupported here: it is already declared and held by a pointer or function literal (line %d), and the Gno VM makes a new variable that they do not see (declare the new names with var and assign with =) `` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `a call that may re-enter could write through %s, whose Go type is unknown, which is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `a call that may re-enter is unsupported in %s, which holds the tree %s of objects at half share: its caller would keep what the re-entry changed` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| ``a composite literal of `%s` in a specification: a key must name a field`` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `` a composite literal of `%s` in a specification: it has no field `%s` `` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| ``a composite literal of `%s` in a specification: its fields are not known here`` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| ``a composite literal of `%s` in a specification: its value has no encoding here`` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| ``a composite literal of `%s` in a specification: more values than fields`` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| ``a composite literal of `%s` in a specification: only a struct value is a term here`` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| ``a composite literal of `%s` in a specification: the zero of field `%s` has no literal`` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| ``a composite literal of `%s`: field `%s` has type %s, expected %s`` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `a compound assignment to a field, element or entry whose target makes a call is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `a defer inside a deferred function literal is unsupported: lift it into a named function` | move the deferred work into the body, or state it only in `// @raw` |
| `a defer inside a loop is unsupported: it may run a number of times the model does not count` | move the deferred work into the body, or state it only in `// @raw` |
| `a deferred call's argument %s is unsupported: its type is not known here, so it cannot be evaluated at the defer` | move the deferred work into the body, or state it only in `// @raw` |
| `a deferred closure that returns a value is unsupported: Go discards it` | move the deferred work into the body, or state it only in `// @raw` |
| `a function literal in a package-level variable initializer is unsupported under a package invariant or rule: lift it into a named function or assign it in init()` | state the invariant in a form that translates, or drop what owes it |
| `a function literal that assigns the captured %s is unsupported: it has no cell` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `a function value boxed into an interface is unsupported` | keep the dynamic type known where the clause reads it |
| `a labelled %s is unsupported%s` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `a map key holding a blank field is not in the ghost language here` | use a map key and value type the ghost language carries |
| `a map key holding a blank field is unsupported here: the key cannot be rebuilt without it` | use a map key and value type the ghost language carries |
| `a map with a float key is unsupported: a lookup compares with Viper equality, where NaN is reflexive` | use a map key and value type the ghost language carries |
| `a map with a key type holding an interface part is unsupported: a lookup compares the boxed key with Viper equality` | use a map key and value type the ghost language carries |
| `a map with an interface key that may hold a float or a blank field is unsupported: a lookup compares the boxed key with Viper equality` | use a map key and value type the ghost language carries |
| `a map with this key or value type is not in the ghost language` | use a map key and value type the ghost language carries |
| `a map with this key or value type is unsupported` | use a map key and value type the ghost language carries |
| `a method promoted through an embedded field is unsupported here: the field .%s cannot be read out of the value it sits in` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `a permission is a fraction like 1/2, or write or wildcard` | hold the share the contract asks for, and give it back unchanged |
| `a return inside a loop that contains an opaque call is unsupported here: break out of the loop first` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| ``a second contract, `// @ slot %s`, beside `// @ slot %s` is unsupported`` | bind the slot to a contract with `// @ slot C`, and store a value that fits it |
| `a simultaneous assignment to a map entry is unsupported` | use a map key and value type the ghost language carries |
| `a simultaneous assignment to this kind of target is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `a slice of this element type is not supported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `a switch tag holding a float or a blank field is unsupported: fEq cannot encode this shape` | keep floats out of the proved code, or state the fact only in `// @raw` |
| `a type switch is not an expression` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `acc needs a location: a field, a *pointer, s[i], a slice or a predicate` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `acc on %s is not a location: it reads a field out of a struct value, and the parts of a value have no addresses` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `acc on this index is not supported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `acc takes a location and an optional fraction` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `acc(%s) requires a declared predicate, not %s` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `acc(%s) requires a predicate or heap location` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `acc(%s) requires a predicate, not pure function %s` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `acc(*%s) is not supported: %s is opaque here` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `acc(*%s) is not supported: struct %s has no declared heap fields here` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `accAll is for a slice` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `accAll takes a slice and an optional fraction` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `aliasing between chain.Coins and another slice type is unsupported while chain/banker or chain/origsend models AmountOf/validCoins as pure over the slice` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `an elided &%s{...} element is unsupported: %s has a function field` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `an escaping function literal under a package objects invariant is unsupported` | state the invariant in a form that translates, or drop what owes it |
| `an implication needs both sides` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `an initial value for the slot %s is unsupported: store it in a function, where the store owes its fit` | bind the slot to a contract with `// @ slot C`, and store a value that fits it |
| `an opaque call inside a loop with a quantified invariant: this is unsupported` | state the invariant in a form that translates, or drop what owes it |
| `an opaque call may change what predicate %s holds, which the file never declares: this is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `an opaque call over a quantified permission with a relative index and an explicit amount: this is unsupported` | hold the share the contract asks for, and give it back unchanged |
| `an operand read before a later call cannot be copied: this expression is unsupported here` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `an untyped rune with an untyped int is unsupported: the VM makes it an int and go/types a rune, so write int(...) or rune(...) around one of them (%s:%d)` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `append with nothing to append is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `appending these two values is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `appending to an aliased or existing chain.Coins slice is unsupported while chain/banker or chain/origsend models AmountOf/validCoins as pure over the slice` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `appending to this value is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `argument %d of %s has type %s, expected %s` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `argument %d of %s on the opaque %s has no Viper type` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `arithmetic on an operand of unknown type: %s` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `array literal of length %d is unsupported (max %d)` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `array of length %d is unsupported (max %d)` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `assigning %s (%s) in %s is unsupported: the slot contract cannot be fit-checked here` | bind the slot to a contract with `// @ slot C`, and store a value that fits it |
| `assigning %s and then its part %s in one assignment is unsupported: the Gno VM finds both places first, so the second write goes into the replaced value and is lost (use two assignments)` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `assigning %s to %s is unsupported: %s has no field %s` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `assigning a call's results to the addressed struct %s with = is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `assigning a field through an explicit dereference (*p).%s is unsupported: write p.%s` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `assigning a heap-held struct field in %s is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `assigning a package-level struct value in %s is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `assigning a sliced array field from another one is unsupported: it would share their buffers` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `assigning a sliced array field in %s is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `assigning a struct value to the package-level %s is unsupported: it is stored as a reference, and this would write a value` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `assigning an addressed struct local %s in %s is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `assigning an addressed struct local %s in a comma-ok assignment is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `assigning to %s is unsupported: it holds the slot %s, which a value of %s would fill with no fit` | bind the slot to a contract with `// @ slot C`, and store a value that fits it |
| `assigning to a package-level variable is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `assigning to a part of the promoted field .%s is unsupported: name the embedded field it is in (.%s.%s)` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `assigning to a struct-value field, array element, or map entry in %s is unsupported` | use a map key and value type the ghost language carries |
| `assigning to the promoted field .%s is unsupported: it sits in an embedded value, which has no location of its own here` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `assignment operator %s is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `boxing %s into an interface is unsupported` | keep the dynamic type known where the clause reads it |
| `calling %s is unsupported: go/types did not resolve the name, so it may be the built-in or anything else` | move the code out of a `_test.gno` or `_filetest.gno` file: those are not type-checked with the package |
| `calling %s on %s, a tree of *%s objects, is unsupported: avl/objects models Set, Get, Remove, Has, Size and the four Iterate methods` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `calling %s on %s, a tree of the avl/map struct %s, is unsupported: avl/map models Get, Set, Remove, Has and Size` | use a map key and value type the ghost language carries |
| `calling %s on the opaque %s: only a one-result method may appear in a specification` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `calling .%s on an unnamed type is unsupported: there is no declaration to call` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `calling Set in a specification is unsupported: a contract cannot write the value-map tree` | supply a function literal, package function or method value that fits the contract |
| ``calling a function value is unsupported without a contract bound to it; see `is` in the README`` | supply a function literal, package function or method value that fits the contract |
| `calling the variadic %s is unsupported here: its arguments cannot be packed into a slice` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `cannot assert to %s in a specification` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| ``cannot dereference `%s` in a specification`` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `` cannot parse `%s` `` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `cannot parse: %v` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `cannot quantify over %s` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| ``cannot tell what `%s` is`` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `cannot tell what type %s compares, so whether it is plain sameness is not known, which is unsupported` | compare values whose type the clause can see |
| ``cannot tell what type `%s` names`` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `cap takes one slice` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `capturing the sliced array %s in more than one function literal is unsupported: its elements would be shared between the closures` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `changing a map while ranging over it is unsupported: the keys are listed once, at entry` | use a map key and value type the ghost language carries |
| `comma-ok type assertion to %s is unsupported: no zero value for the failed case` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `composite literal of %s is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `converting %s to %s is unsupported: %s has no field %s` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `converting %s to a string is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `converting a %s to %s is unsupported: a write through it also changes the type of the value there, which this model keeps` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `converting a function value to an interface is unsupported: a closure carries no type tag, so asserting it back has nothing to test` | keep the dynamic type known where the clause reads it |
| `converting between chain.Coins and another slice type is unsupported while chain/banker or chain/origsend models AmountOf/validCoins as pure over the slice` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `converting the struct %s to another type here is unsupported: something points into it (copy it to a variable first)` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `converting to %s is unsupported: it holds the slot %s, which a converted value would fill with no fit` | bind the slot to a contract with `// @ slot C`, and store a value that fits it |
| `copy from %v into %s is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `copying into this value is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `defer in a nopanic function is unsupported` | move the deferred work into the body, or state it only in `// @raw` |
| `defer of a function literal with result parameters is unsupported: lift it into a named function` | move the deferred work into the body, or state it only in `// @raw` |
| `equality on a type holding a float or a blank field is unsupported: fEq cannot encode this shape` | keep floats out of the proved code, or state the fact only in `// @raw` |
| `fallthrough is unsupported here: its clause declares %s, a variable of the switch header, and the VM lets the next clause read the new one (rename one)` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `for loop variable %s of array type whose address is taken or captured is unsupported: GnoVM shallow-copies the array across iterations, aliasing pointers captured in earlier turns` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `for loop variable %s of struct type whose address is taken or captured is unsupported: GnoVM shallow-copies the struct across iterations, aliasing pointers captured in earlier turns` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `for loop variable %s of struct/array type whose address is taken or captured is unsupported: GnoVM shallow-copies it across iterations, aliasing pointers captured in earlier turns` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `goto %s inside a function with decreases is unsupported: Viper does not check backward goto cycles for termination` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `has needs a map` | use a map key and value type the ghost language carries |
| `has takes a map and a key` | use a map key and value type the ghost language carries |
| `has: map key has type %s, expected %s` | use a map key and value type the ghost language carries |
| `imaginary literal %s is unsupported in specifications` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `in-place sorting of chain.Coins via coinsort is unsupported while chain/banker models validCoins as pure over the slice` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `index expression must be an integer, got %s` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `indexing %s is unsupported` | index a string, a sequence, a package array or a map the ghost language carries |
| `` indexing this is not in the ghost language yet; use `// @raw` `` | index a string, a sequence, a package array or a map the ghost language carries |
| `invalid nested quantifier` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `invalid nested quantifier: %v` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `ite takes a condition and two results` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `len takes a string, slice, array, or map, not %s` | use a map key and value type the ghost language carries |
| `len takes one argument` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `make of a non-slice is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `make without a length is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `map index key has type %s, expected %s` | use a map key and value type the ghost language carries |
| `min and max of floats are unsupported: floats are uninterpreted here, and on a NaN or a signed zero the result is not a comparison's pick` | keep floats out of the proved code, or state the fact only in `// @raw` |
| `mutating an element of chain.Coins is unsupported while chain/banker or chain/origsend models AmountOf/validCoins as pure over the slice` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `mutating an element of chain.Coins via copy is unsupported while chain/banker or chain/origsend models AmountOf/validCoins as pure over the slice` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `new of this type is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `new of this type is unsupported: no zero value` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `nopanic %s calls %s with an argument that may invoke String()/Error(), which is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `nopanic if: %s in %s is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `nopanic if: a call to %s in %s is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `nopanic: %s in %s is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `nopanic: %s is unsupported: the result does not wrap to the target width` | make the integer width explicit at the call site |
| `nopanic: Viper declarations in a file with nopanic functions are unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `nopanic: a conditional decreases in %s is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `nopanic: a decreases given through raw in %s is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `nopanic: call to %s in %s is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `nopanic: decreases %s in %s is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `nopanic: division in pure function %s is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `nopanic: inhale-exhale expression in %s is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `nopanic: raw call to %s in %s is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `nopanic: raw text in %s is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `nopanic: type assertion in pure function %s is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `old takes one argument` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `old(%s) reads no state, so it is the same as %s: a clause saying it changed cannot hold` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `old(%s) reads the variable %s, and old goes back in memory only, so this is unsupported: %s %s` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `old(...) cannot wrap permission or predicate assertions` | hold the share the contract asks for, and give it back unchanged |
| `old(...) is not allowed in preconditions` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `old(...) is not allowed in predicate bodies` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `old(...) is not allowed in pure functions` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `old[L](e) is only allowed inside a function body, not in a contract clause` | supply a function literal, package function or method value that fits the contract |
| `old[L](e) needs a label name` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `old[L](e) needs a valid identifier label name` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `only a function or a method may be called in a specification` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `operator %s is not in the ghost language` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `operator %s is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `operator %s on a float is not in the ghost language` | keep floats out of the proved code, or state the fact only in `// @raw` |
| `operator %s on a float is unsupported` | keep floats out of the proved code, or state the fact only in `// @raw` |
| ``owned(p) needs the package path: a `// PKGPATH:` line or a gnomod.toml`` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `passing %s to %s is unsupported: it is a function value with no static target, so the callee may run what the forget cannot name` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `passing %s to a call in a package-level initializer is unsupported: the package invariant is not yet established, and the callee may call it` | state the invariant in a form that translates, or drop what owes it |
| `passing a function literal out during init is unsupported: the package invariant is owed only at init's exit` | state the invariant in a form that translates, or drop what owes it |
| ``passing heap-held struct `%s` by value to `%s` in a specification is unsupported`` | hold the value where the model gives it a location; a copy shares what Go copies |
| `passing the %d results of a call straight to %s is unsupported here` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `passing the method value .%s is unsupported: it is a function value with no contract bound to it` | supply a function literal, package function or method value that fits the contract |
| `passing the method value .%s where %s is required is unsupported: %s` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `passing the results of %s straight to %s is unsupported: its results are not known here` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `permission or predicate assertion is not allowed as the condition of ite` | hold the share the contract asks for, and give it back unchanged |
| `permission or predicate assertion is not allowed inside %s` | hold the share the contract asks for, and give it back unchanged |
| `permission or predicate assertion is not allowed inside unary !` | hold the share the contract asks for, and give it back unchanged |
| `permission or predicate assertion is not allowed inside || (use ==> or ite instead)` | hold the share the contract asks for, and give it back unchanged |
| `permission or predicate assertion is not allowed on the left side of ==>` | hold the share the contract asks for, and give it back unchanged |
| `ranging over a map with = is unsupported: the key and value would be loop-local copies` | use a map key and value type the ghost language carries |
| `ranging over a string with its index is unsupported: the index counts bytes and the value is a code point` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `ranging over an array pointer is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `ranging over slice %s whose elements are read while the loop body appends to it and mutates memory is unsupported: Go snapshots the slice header at loop entry` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `ranging with = into a target that is not a variable is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `ranging with = into the addressed struct %s is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `re-entry across a local array of %d reference-carrying elements is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `re-entry across deeply nested local heap value (>32 levels) is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `reading %s before the later %s is unsupported: the Gno VM copies a struct or array only once the whole list is read, so it sees what that call changes (copy it on its own line first)` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `reading %s.%s here is unsupported: %s may change it at any call` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `reassigning or addressing callback parameter %s (bound to %s) is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `recover() is unsupported in %s: a recovered panic returns through a path the model cuts` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `requires over %s and %s is unsupported: a caller may pass the object %s holds, and the contract would then hold no state (grant the global's state or the parameter's, not both)` | supply a function literal, package function or method value that fits the contract |
| `requires over %s and %s is unsupported: the package may make them the same object, and the contract would then hold no state (store only &T{...} or new(T) in pointer globals it grants together)` | supply a function literal, package function or method value that fits the contract |
| ``return value `%s` cannot be used in a precondition`` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `returning %s from a function with a defer is unsupported: the Gno VM copies a struct or array only after the deferred calls, so it sees what they change (copy it into a new variable first and return that)` | move the deferred work into the body, or state it only in `// @raw` |
| `revive() is unsupported in %s: it runs a callback and catches panics along paths the model cuts` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `same takes two arguments` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `slice literal index %d is unsupported (max %d)` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `slicing a local array is unsupported: it is a value here, so the slice could not write back to it (an array FIELD the package slices does live on the heap)` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `slicing an array element, xs[i][lo:hi], is unsupported: the element is a value here, and no box holds it` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `slicing the array field .%s of a struct used by value is unsupported: every copy of the struct would need its own buffer` | hold the value where the model gives it a location; a copy shares what Go copies |
| `slicing the package-level array %s is unsupported: it is a value here, and no box holds it` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `` storing %s in %s is unsupported: it has no contract; mark it `// @ slot C` `` | bind the slot to a contract with `// @ slot C`, and store a value that fits it |
| `storing %s in %s is unsupported: it is read through the package-level %s, whose permission and env the store does not carry` | hold the share the contract asks for, and give it back unchanged |
| `storing %s in %s, a slot bound to %s, is unsupported: %s` | bind the slot to a contract with `// @ slot C`, and store a value that fits it |
| `storing %s, bound to %s, in %s is unsupported: it is a slot bound to %s` | bind the slot to a contract with `// @ slot C`, and store a value that fits it |
| `storing a %s into an interface here is unsupported: take it into a variable of its type first` | keep the dynamic type known where the clause reads it |
| `storing a value that is not statically a *%s in %s is unsupported: avl/objects holds *%s objects only` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `storing into a part of %s is unsupported here: %s may assign a whole new value over it, and the Gno VM then stores into the old one (compute the right side on its own line first)` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `storing into the slot %s in a multiple assignment is unsupported: write it on its own` | bind the slot to a contract with `// @ slot C`, and store a value that fits it |
| `strLtIrreflF takes a string argument` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `strLtIrreflF takes one string argument` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `strLtTotalF takes string arguments` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `strLtTotalF takes two string arguments` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `strLtTransF takes string arguments` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `strLtTransF takes three string arguments` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `supplying %s where %s is required is unsupported: %s` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `supplying %s where %s is required is unsupported: %s names self, and self has a binding only for a method value` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `supplying %s where %s is required is unsupported: it is read through the package-level %s, whose permission and env the call does not carry` | hold the share the contract asks for, and give it back unchanged |
| `switch fallthrough into a labeled clause is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `taking the address of %s is unsupported: it has no location of its own in this encoding` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `taking the address of %s is unsupported: it is a slot, and a store through the pointer would owe no fit` | bind the slot to a contract with `// @ slot C`, and store a value that fits it |
| `taking the address of a field of a foreign struct is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `taking the address of a field of a struct value is unsupported here: it is not on the heap` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `taking the address of the array local %s is unsupported: there is no encoding for a pointer to an array` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `the builtin %s is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `the conversion %s is unsupported: only between string, bool, int and int64 kinds of the same encoding` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `the field %s of %s has no Viper type` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `the package and this function both declare %s, so which one it means is not known, which is unsupported: rename the local` | give it a name nothing else in the package has |
| `the package-level %s holds %s by value, and %s has pointer methods, so it cannot be used by value: a copy would share the object Go copies, which is unsupported` | keep the value behind an address; a copy would share what Go copies |
| `the program declares its own %s, so a contract cannot use that name` | rename the declaration, or write the contract without that name |
| `the program gives %s a meaning of its own here, and a rule could not tell it from Gno's, which is unsupported` | rename the declaration of `true`, `false` or `nil` |
| `the result of %s on the opaque %s has no Viper type` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `this function declares %s with more than one type, so which one it means is not known, which is unsupported: rename one` | give it a name nothing else in the package has |
| `this statement is unsupported: its translation would make %d calls and the source makes %d (give the parts names on their own lines)` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `this statement is unsupported: its translation would run %s %d times and the source runs it %d times (give the parts names on their own lines)` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `three-index slicing is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `two different array literals hash to %s; refusing rather than give one the other's elements` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `two different string constants hash to %s; refusing rather than give one the other's bytes` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `two functions share the Viper name %s: %s; the call is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `type mismatch in specification: cannot compare %s (%s) with %s (%s)` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `type mismatch in specification: cannot compare %s with nil` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `type mismatch in specification: cannot compare nil with %s` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `type mismatch in specification: clause expects Bool, got %s` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `type mismatch in specification: float operator %s expects numeric operands, got %s and %s` | keep floats out of the proved code, or state the fact only in `// @raw` |
| `type mismatch in specification: implication LHS expects Bool, got %s` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `type mismatch in specification: implication RHS expects Bool, got %s` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `type mismatch in specification: ite branches have incompatible types %s and %s` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `type mismatch in specification: ite condition expects Bool, got %s` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `type mismatch in specification: operator %s expects Bool, got %s` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `type mismatch in specification: operator %s expects Int, got %s` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `type mismatch in specification: same cannot compare %s (%s) with %s (%s)` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `type mismatch in specification: same cannot compare %s with %s` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `type mismatch in specification: string operator %s expects string operands, got %s and %s` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `type mismatch in specification: unary ! expects Bool, got %s` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `type mismatch in specification: unary - expects numeric operand, got %s` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unary %s is not in the ghost language` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unary operator %s is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `` unfolding target must be a predicate application, got `%s` `` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unknown type %s` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unknown type %s in %s` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported assignment shape` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported call target %T` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported declaration %T` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported expression %T` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported in %s: a permission to %s's fields beside the tree's, because it would let the prover assume %s is held under no key; a held *%s's permission comes from the tree` | hold the share the contract asks for, and give it back unchanged |
| `unsupported in %s: no permission is inferred for %s, because %s is reassigned or copied to a local at line %d, which the footprint does not follow; write owns/reads for it` | write owns/reads for the pointer named, which states the share the author means |
| `unsupported in %s: no permission is inferred for %s, because %s is stored into package state at line %d; write owns/reads for it` | write owns/reads for the pointer named, which states the share the author means |
| `unsupported in %s: no permission is inferred for %s, because *%s is held in %s, which grants its fields to an exported entry or to a contract naming the tree` | name the tree in the contract, has(t, keyOf(t, p)), or reach it from an exported entry |
| `unsupported in %s: no permission is inferred for %s, because a method of %s is taken as a value at line %d, which may run with any of its fields; write owns/reads for it` | write owns/reads for the pointer named, which states the share the author means |
| `unsupported in %s: no permission is inferred for %s, because it calls %s, which has no contract; write owns/reads for %s, or a contract on %s` | write owns/reads for the pointer named, which states the share the author means |
| `unsupported in %s: no permission is inferred for %s, because there are two *%s pointers (%s, %s) and inferring both would assume they differ; write owns/reads on each` | write owns/reads for the pointer named, which states the share the author means |
| ``unsupported in %s: rule %s (`%s`), because it does not translate there`` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| ``unsupported in %s: the invariant `%s(%s): %s`, because %s`` | state the invariant in a form that translates, or drop what owes it |
| ``unsupported in %s: the invariant `%s(%s): %s`, because it reads %s, which %s declares as its own`` | give the parameter or receiver a name the invariant does not use |
| ``unsupported in %s: the invariant `%s: %s`, because it does not translate there`` | state the invariant in a form that translates, or drop what owes it |
| ``unsupported in %s: the invariant `%s` at a call that may re-enter, because it does not translate there`` | state the invariant in a form that translates, or drop what owes it |
| ``unsupported in %s: the invariant `%s`, because it does not translate there`` | state the invariant in a form that translates, or drop what owes it |
| `unsupported in %s: the invariant on %s, because %s` | state the invariant in a form that translates, or drop what owes it |
| ``unsupported in escaping closure: rule %s (`%s`), because it does not translate there`` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| ``unsupported in init: `%s %s`, because nothing calls init and owes it: state an invariant, or assume it in the body`` | state the invariant in a form that translates, or drop what owes it |
| ``unsupported in init: a second ticket for the same starting value, in the invariant conjunct `%s`: the two together may be more than there is`` | state the invariant in a form that translates, or drop what owes it |
| ``unsupported in init: assuming the invariant conjunct `%s` at genesis, because its predicate's body quantifies, so what it grants cannot be checked against what init holds`` | state the invariant in a form that translates, or drop what owes it |
| `unsupported in init: could not compose multi-init body for %s` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| ``unsupported in init: the invariant `%s`, owed when package initialization ends, because it does not translate there`` | state the invariant in a form that translates, or drop what owes it |
| `unsupported literal %s` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported literal %s in specification` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported literal key` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported rune literal %s` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported rune literal %s in specification` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported statement %T` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported struct value type` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported type %s` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported type expression %T` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported%s: %s is a name of this contract; write %s` | write the ghost function the message names, or rename the parameter |
| `unsupported%s: %s is declared by this package%s; write %s` | write the ghost function the message names, or rename the declaration |
| `unsupported%s: for each over %s, a map: there is no map form; write forall k K :: {...} has(%s, k) ==> ...` | write the forall over has(m, k) the message gives |
| `unsupported%s: for each over %s, which is not an avl tree, a bptree, a slice or an array` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: %s` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: %s and a method it calls on %s may run as two realms, and one may write what the other made: the VM rejects that write` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: %s gets a new value inside the loop that ranges over it, and the VM keeps walking the old map: range over a copy of the variable (old := %[1]s)` | range over a copy of the variable, as the message says |
| ``unsupported: %s has the fields of %s, whose %s is bound to %s, and a value of the one can become the other, where nobody checks a call of %s against %s: write `// @ slot %s` above that field too, or let the types differ`` | bind the slot to a contract with `// @ slot C`, and store a value that fits it |
| `unsupported: %s is a hidden field of %s, which its own package may change at any call` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: %s is a type of this package, and also a word of the contract language or a ghost: rename the type` | give it a name nothing else in the package has |
| `unsupported: %s is a variable of this package, and a specification cannot call what it holds: rename the variable if a word of the contract language or a ghost is meant` | give it a name nothing else in the package has |
| `unsupported: %s is a word of the contract language and also a local of this function, so which one it means is not known: rename the local` | give it a name nothing else in the package has |
| `unsupported: %s is bound to %s, and here it becomes a plain value, whose calls nobody checks against %s: call it, or hand it on where %s is asked for` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: %s is the receiver, and no call checks what a receiver is: pass the function as a parameter` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: %s may hand something of its own to a start value's method, or a function one holds, that writes it%s: the VM runs such code as its package, which may write only what is the package's` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: %s may keep what a start value's method, or a function one holds, of a /p/ package made: it belongs to that package, and the VM stops the run that leaves it in a realm` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: %s may name package state, and this function writes a realm value through a reference: realm values are ephemeral ("cannot persist realm value")` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: %s may run a method of %s on a part of a %s, which is not that realm's: the VM rejects its write` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: %s may run a method of %s that writes through %s as the owner of its receiver, which may be another realm: the VM rejects that write` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: %s may run a method of %s that writes through its receiver, which may hold another realm's object: the VM rejects that write` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: %s may run a method on a start value of %s, or a function one holds, that writes what it is handed or a package variable: the VM runs such code as that package, which may write only what it makes itself` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: %s may write %s, which may be another realm's object and has no form a check can take: the VM rejects that write` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: %s may write a variable of this package, or what one refers to%s: a /p/ package cannot change after it has started, and the VM stops such a run` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: %s may write what %s returns to it, which may be another realm's object: the VM rejects that write` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: %s may write what %s stores in an object it is lent, which may be another realm's object: the VM rejects that write` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: %s may write what it is handed in a method it calls on %s, which may be another realm's object: the VM rejects that write` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: %s requires %s, and %s, where no call checks that: test it inside the function instead, and ask for its tickets where it holds` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: %s takes any number of arguments (...), which a specification cannot gather into a slice: pass it one, as %s(xs...)` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `` unsupported: %s with a count that is not 64 bits wide: the VM reads memory beside the count; write it out, as in `x = x << n (or >>)` `` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: %s writes the frozen state of %s (a /p/ package variable after init; §3.3, §6 row 3)` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: /p/ method %s on a potentially foreign value receiver writes through argument %s` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| ``unsupported: `%s` goes into an interface, and the VM may hold it as an int or an int32: write int(...) or int32(...) around it`` | keep the dynamic type known where the clause reads it |
| ``unsupported: `%s` in a float32: the VM rounds a whole number this big twice, so write float32(float64(...)) around it`` | keep floats out of the proved code, or state the fact only in `// @raw` |
| ``unsupported: `%s` is a %s and a %s is wanted here`` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| ``unsupported: `%s` is a choice between constants, and a %s rounds each: compare inside each branch`` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| ``unsupported: `%s` is a list of %s and a %s is wanted here`` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| ``unsupported: `%s` may hold another realm's object, and the VM looks when it is written: give the new value a name on a line before, and assign it alone`` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| ``unsupported: `%s` names `%s`, which is %s in one file and %s in another, and every file reads this rule: rename an import`` | give it a name nothing else in the package has |
| ``unsupported: `%s` reads what an embedded pointer points to: name the embedded field`` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| ``unsupported: `%s` takes the address of `%s`, and a specification reads its value: call it on a pointer`` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| ``unsupported: `use "avl/map" %s`, because %s is not a struct: name the struct whose avl.Tree fields are maps`` | use a map key and value type the ghost language carries |
| ``unsupported: `use "avl/map" %s`, because %s is not a type this package declares`` | use a map key and value type the ghost language carries |
| ``unsupported: `use "avl/objects" %s`, because %s`` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| ``unsupported: `use "avl/pkgmap"` needs a package-level *avl.Tree variable, and this package declares none`` | use a map key and value type the ghost language carries |
| `unsupported: a %s held in the %s operand reaches an invariant that cannot be checked at a call that may re-enter` | state the invariant in a form that translates, or drop what owes it |
| `unsupported: a call that may run code of others beside the coins in %s, which that code may hold and change: AmountOf and validCoins are read off the slice, not its elements` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: a callback bound to %s changes %s, which the call that runs it is not told` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: a callback supplied where %s is required must be a function literal, a package function, or a parameter bound to %s` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: a contract-less call may write through its %s argument, whose reach the model cannot bound` | supply a function literal, package function or method value that fits the contract |
| `unsupported: a contract-less call may write through its %s argument, whose reach the model cannot bound: %s` | supply a function literal, package function or method value that fits the contract |
| `unsupported: a forall over strings is taken as given and triggered by the key of a map, and a %s here has lists of numbers for keys, which the model writes as strings are` | use a map key and value type the ghost language carries |
| `unsupported: a list of numbers may stand for %s in {%s}, and this forall is taken as given: trigger it by %s as the argument of a function or the key of a map` | give the forall a trigger that has the string as an argument or as a map key |
| `unsupported: a list of numbers may stand for %s, and this forall is taken as given: write a trigger with %s as the argument of a function or the key of a map` | give the forall a trigger that has the string as an argument or as a map key |
| `unsupported: a package variable's first value calls %s, which requires %s, and no call checks that there: give the variable its value in init()` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: a package variable's first value calls %s, which takes a rule of this package as given or may run code that does, and no rule holds there yet: give the variable its value in init()` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: a package variable's start value shares %s, by its address or a slice of it, because %s is a value here that has no address` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: a quantifier put in an interface` | keep the dynamic type known where the clause reads it |
| `` unsupported: a result is `result` or `result2` onwards, not `%s` `` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: a rule reads a hidden field of %s, which a call here may change` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| ``unsupported: a second `use "avl/map" %s`, because a package holds one map model (it already uses %s)`` | use a map key and value type the ghost language carries |
| ``unsupported: a second `use "avl/objects" %s`, because a package holds one type of object per model (it already uses %s)`` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: a typed var declaration of a call's several results` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: appending the realm value %s into %s: realm values are ephemeral ("cannot persist realm value")` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: assigning a field inside an iteration callback (mutation during iteration)` | do not write the walked structure from inside the callback |
| `unsupported: assigning a field of the imported package-level variable %s.%s: it is readonly here and has no location in this encoding` | import the package that declares the name |
| `unsupported: assigning the package-level %s inside an iteration callback (mutation during iteration)` | do not write the walked structure from inside the callback |
| `unsupported: calling %s inside an iteration callback in %s writes %s (mutation during iteration)` | do not write the walked structure from inside the callback |
| `unsupported: calling %s on a tree inside an iteration callback (mutation during iteration)` | do not write the walked structure from inside the callback |
| `unsupported: cannot cur-call %s: a crossing function of %s called with the caller's cur from %s; use cross(cur)` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| ``unsupported: cannot tell what type `%s` has, and it goes into an interface`` | keep the dynamic type known where the clause reads it |
| ``unsupported: cannot tell what type `%s` has, and it is compared with nil`` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: changing a map while ranging over it: %s may delete a key and put it back, and the VM then visits it again; delete after the loop` | use a map key and value type the ghost language carries |
| `unsupported: constructing a value of %s, a type of another realm (%s): the VM rejects foreign realm construction (§6 row 6)` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: copying the realm value %s into %s: realm values are ephemeral ("cannot persist realm value")` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: handing the coins in %s to a call that may change them: AmountOf and validCoins are read off the slice, not its elements` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: invariant %s names %s, %s` | state the invariant in a form that translates, or drop what owes it |
| `unsupported: invariant %s names %s, which left the realm by %s and may change between transactions (borrow rule #2); state it as a type invariant of %s (T105+) or drop it` | state the invariant in a form that translates, or drop what owes it |
| `unsupported: invariant %s names %s, which may hold an object from another realm (a library result, a realm call's result or a holder's write) that changes between transactions; drop it or restate it over what this realm allocates` | state the invariant in a form that translates, or drop what owes it |
| ``unsupported: nothing reads `%s` inside a pure function: put what it promises above the function`` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: passing the realm value %s to %s alongside package storage: realm values are ephemeral ("cannot persist realm value")` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: passing the realm value %s to %s, which may store it in package state: realm values are ephemeral ("cannot persist realm value")` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: rule %s names cur, but escaping closure in %s writes %s` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: rule %s names cur, but non-crossing entry %s may write %s through %s` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: rule %s names cur, but non-crossing entry %s writes %s` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: storing the realm value %s as a map key in %s: realm values are ephemeral ("cannot persist realm value")` | use a map key and value type the ghost language carries |
| `unsupported: storing the realm value %s in %s: realm values are ephemeral ("cannot persist realm value")` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: storing the realm value %s in the closure capture: realm values are ephemeral ("cannot persist realm value")` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: the %s operand may hold a %s that reaches a %s, whose reach cannot be bounded at a call that may re-enter` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: the argument of type %s reaches a %s, whose reach through a container or a field cannot be bounded at a call that may re-enter` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: the check %s has no answer for code of this kind (%s), so nothing is claimed` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| ``unsupported: the contract `%s` on the same line is read as a note: put it on a line of its own`` | supply a function literal, package function or method value that fits the contract |
| `` unsupported: the contract line `%s` is not read: no contract line begins with `%s` `` | begin the line with a clause word, or drop the `@` from a plain comment |
| ``unsupported: the contract line `%s` is not read: write `// @ ` before it, on the same line`` | supply a function literal, package function or method value that fits the contract |
| `` unsupported: the contract line `%s` is not read: write a space after `%s` `` | supply a function literal, package function or method value that fits the contract |
| `unsupported: the exported %s receiving a *%s, because it reaches more than one tree of *%s` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| ``unsupported: the invariant `%s %s`, because %s`` | state the invariant in a form that translates, or drop what owes it |
| ``unsupported: the invariant `%s(%s): %s`, because %s`` | state the invariant in a form that translates, or drop what owes it |
| ``unsupported: the invariant `%s(%s): %s`, because no exported entry receives or returns a %s, so nothing owes it`` | state the invariant in a form that translates, or drop what owes it |
| `unsupported: the invariant of %s cannot be stated on %s%s at a call that may re-enter` | state the invariant in a form that translates, or drop what owes it |
| `unsupported: the method value .%s keeps the address of %s, a value here that has none` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| ``unsupported: the nil in `%s` goes into an interface, as nil or as a typed nil: write any(...) around the other branch`` | keep the dynamic type known where the clause reads it |
| `unsupported: the spread argument of type %s carries a %s, whose invariant cannot be checked at a call that may re-enter` | state the invariant in a form that translates, or drop what owes it |
| `unsupported: the spread argument of type %s hands a slice of %s whose contents cannot be bounded at a call that may re-enter` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: the spread argument of type %s reaches a %s, whose reach cannot be bounded at a call that may re-enter` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: the tickets %s asks for hold together only where %s, and %s, where no call checks that: call it by name there, or ask for less` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: the two results of ite are a %s and a %s: convert one to the type of the other` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| ``unsupported: this function reads as `pure` in one place and not in another: write `pure` on the line above func`` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: this statement reads something before a call that may change it, and cannot be split here to show that order (%s): put its parts on lines of their own` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `unsupported: type invariant on exported struct %s: cannot construct zero value because its fields are not known` | state the invariant in a form that translates, or drop what owes it |
| `unsupported: type invariant on exported struct %s: cannot construct zero value for field %s` | state the invariant in a form that translates, or drop what owes it |
| ``unsupported: zero-value check for exported struct invariant `%s(%s): %s` did not translate`` | state the invariant in a form that translates, or drop what owes it |
| `using %s as a value in init is unsupported: the package invariant is owed only at init's exit, and a function that escapes before it may be called with it broken` | state the invariant in a form that translates, or drop what owes it |
| `using %s as a value is unsupported: it is a function, and a function is not a value here` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `using %s.%s as a value is unsupported: it is a function, and a function is not a value here` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `using %s.%s as a value is unsupported: it is not a variable` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `using the field .%s by value is unsupported: %s holds an array this package slices, so the copy would share the buffer Go copies` | hold the value where the model gives it a location; a copy shares what Go copies |
| `view needs a slice` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `view takes one slice` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `writing %s before %s is copied in one assignment is unsupported: the Gno VM copies a struct or array only when it is stored, so the copy holds the new value (copy it on its own line first)` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `writing an element of the package-level slice %s is unsupported: no clause grants its backing array` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `writing through a struct pointer in %s is unsupported` | rewrite the Gno so the construct is expressible; the message names the model's limit |
| `zero-initializing addressed struct %s is unsupported: no zero value for field %s` | rewrite the Gno so the construct is expressible; the message names the model's limit |
<!-- END REF refusals -->
