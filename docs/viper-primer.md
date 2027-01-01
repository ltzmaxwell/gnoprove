# Verification for Go and Gno developers, by example

What a verifier does to your code, told on Gno files you can run. Every
example below is real: the `// @` lines are gnoprove's specification language,
each file was run with `gnoprove -verify -vacuity`, and the verdict quoted under it is
what the tool printed. Nothing here needs Viper; the Viper words
(`inhale`, `exhale`, `havoc`, `acc`, `fold`) appear only where the tool's own
messages use them, and the table at the end maps each one to the plain word
used in the text.

Read it in order. Each section uses only words the sections before it defined.

To run an example yourself: copy the block into `x.gno`, then

```
./gnoprove -verify -vacuity -z3 ~/.gnoprove/z3/bin x.gno
```

[guide.md](guide.md) says how to install the tool and Z3.

## 1. Start with nothing: does it panic?

The first thing to ask of any function is "can this panic?". That needs no
annotation. `-safety` proves only that: division by zero, index out of range,
and termination, with every `// @` line ignored.

<!-- gnoprove: translates -->
```go
package div

func Half(a, b int) int {
	return a / b
}

func Pick(a [4]int, i int) int {
	return a[i]
}
```

```
$ ./gnoprove -safety -verify -vacuity x.gno
in Half: Assert might fail. Assertion b != 0 might not hold.
in Pick: Assert might fail. Assertion 0 <= i might not hold.
```

How it found them: the verifier does not run the function. It treats `b` as a
name standing for every int at once, walks the body, and at each `/` asks a
logic engine (Z3) "is there any value of b that makes the divisor zero?". There
is, so it reports the line. The same question at `a[i]` finds `i = -1`.

To fix a report you have two choices, and they are the two halves of this whole
document: change the code (`if b == 0 { return 0 }`), or state a condition the
caller must meet (`// @ requires b != 0`). The second is the subject of the next
section.

## 2. The contract: requires and ensures

A contract is a promise in two halves, written on the line above the function.
`requires` is what must be true when the function is called; `ensures` is what
the function guarantees when it returns. The verifier proves that **for every
input that satisfies `requires`, the body ends in a state satisfying `ensures`**.

<!-- gnoprove: translates -->
```go
package bank

type Acct struct {
	bal int
}

// @ requires n >= 0
// @ ensures  a.bal == old(a.bal) + n
func Deposit(a *Acct, n int) {
	a.bal += n
}
```

Two new words:

- `old(e)` is the value `e` had when the function was entered. Inside
  `ensures`, a plain `a.bal` is the value at return. You need both to say "it
  went up by n".
- `a *Acct` with no permission line: the tool works out from the body that
  `Deposit` writes `a.bal` and adds the permission for you. Section 4 explains
  permissions; until then, ignore them.

This example **fails**:

```
in Deposit: Postcondition of Deposit might not hold.
  Assertion a.Acct_bal == old(a.Acct_bal) + n might not hold.
```

Why: Gno's `int` is 64-bit, and the model says so. With `a.bal` already at the
maximum, `a.bal += n` wraps, and the promise `old + n` is false. The verifier
found an input you did not think of, which is the point of the exercise. The fix
is to say what the caller must guarantee:

<!-- gnoprove: translates -->
```go
package bank

type Acct struct {
	bal int
}

// @ requires n >= 0
// @ requires a.bal + n <= MaxInt64
// @ ensures  a.bal == old(a.bal) + n
func Deposit(a *Acct, n int) {
	a.bal += n
}
```

```
verified 1 functions
```

`MaxInt64` and `MinInt64` are the two bounds, usable in any clause. Every
arithmetic example below carries such a bound; that is not ceremony, it is the
model refusing to pretend ints are unbounded.

### What to verify, decided by need

A `requires` is a debt: every caller will have to prove it. So write one only
for a real need, and there are exactly two:

| need | what you write | what callers must then prove |
|---|---|---|
| no panic | `requires b != 0` | `b != 0` at each call |
| correct result | `ensures result == ...`, plus whatever `requires` makes it true | those `requires` at each call |
| neither | nothing | nothing; the body is still checked for panics |

For `Deposit`, `requires n >= 0` is not a panic need (the body cannot panic); it
exists so that `ensures` is true. Drop the `ensures` and that `requires` can go.

## 3. Who proves the requires: the caller, one hop at a time

A `requires` is proved at the **call site**, from what the caller knows there.
The verifier never looks into the callee's body, and never looks past the
caller to the caller's caller. The debt travels one hop per function and stops
where someone pays it.

<!-- gnoprove: translates -->
```go
package chain

// @ requires 0 <= n && n <= 3037000499
// @ ensures  result == n * (n + 1) / 2
func Sum(n int) int {
	res := 0
	// @ invariant 0 <= i && i <= n + 1
	// @ invariant res == (i - 1) * i / 2
	for i := 1; i <= n; i++ {
		res += i
	}
	return res
}

// @ requires 0 <= k && k <= 3037000499
func Mid(k int) int {
	return Sum(k)
}

func Top(x int) int {
	if x < 0 || x > 3037000499 {
		return 0
	}
	return Mid(x)
}

func Bad(x int) int {
	return Mid(x)
}
```

```
in Bad: The precondition of method Mid might not hold. Assertion 0 <= x might not hold.
```

What happened at each call:

```
check Sum : assume 0 <= n ... ; walk the body ; prove ensures at return          (never looks at Mid or Top)
check Mid : at Sum(k), prove Sum's requires from Mid's facts {0 <= k <= ...}  ok  (never looks at Sum's body)
check Top : at Mid(x), prove Mid's requires from {!(x < 0 || x > ...)}        ok
check Bad : at Mid(x), prove Mid's requires from {}                            FAILS, reported in Bad
```

`Mid` pays the debt by passing it up with its own `requires`. `Top` pays it with
an `if`. `Bad` does neither, so the error is in `Bad`, on the line of the call,
and `Sum` and `Mid` still verify. Three ways to fix `Bad`: add the `if`, add a
`requires` so its callers pay, or drop the `ensures` on `Sum` so the `requires`
is no longer needed.

The bound `3037000499` is the largest `n` for which `n * (n + 1)` fits in an
int64; without it the loop's `i++` can wrap and the invariant fails. Section 8
is about the `invariant` lines.

## 4. Permissions: who may touch a field

A verifier that reasons about pointers needs to know, at every moment, who is
allowed to read or write each field. gnoprove expresses that as a **ticket per
field**:

- `owns(a.bal)` is the whole ticket: read and write.
- `reads(a.bal)` is half of it: read only. Two readers can each hold a half.
- Without any share of the ticket, the function may not even *mention* `a.bal`.

`requires owns(a.bal)` means "the caller hands me the ticket";
`ensures owns(a.bal)` means "I hand it back". Tickets exist only in the
`// @` lines; the Gno code is the same with or without them.

One reading rule, which every verifier shares and which is easy to get
backwards: **a contract is written from the caller's side.** `requires P` is
what you give at the call; `ensures P` is what you get back at return. So
`ensures owns(a.bal)` does not say "the function still owns it", it says "you
own it again". The same goes for facts: `ensures a.bal == old(a.bal) + 1`
is "you will find it one larger". A `requires owns(x)` with no matching
`ensures owns(x)` therefore reads "you give it and do not get it back", which
section 6 is about.

<!-- gnoprove: translates -->
```go
package bank

type Acct struct {
	bal int
}

// @ requires owns(a.bal)
// @ ensures  owns(a.bal) && a.bal == old(a.bal)
func Peek(a *Acct) int {
	return a.bal
}

// @ requires owns(a.bal)
// @ requires a.bal < MaxInt64
// @ ensures  owns(a.bal) && a.bal == old(a.bal) + 1
func Bump(a *Acct) {
	a.bal++
}

// @ requires n >= 0
// @ requires a.bal + n <= MaxInt64
// @ ensures  result == a.bal + n
func DepositV(a Acct, n int) int {
	a.bal += n
	return a.bal
}
```

```
verified 3 functions
```

Two different questions, answered by two different lines:

| line | question | plain word |
|---|---|---|
| `ensures owns(a.bal)` present or absent | is the caller again the sole owner of `a.bal` after the call? | ownership |
| `ensures a.bal == old(a.bal) [+ 1]` | did the callee change the value, and how? | mutation |

`Peek` returns the ticket and changed nothing; `Bump` returns the ticket and
changed it by one. The ticket says nothing about the value; the value line says
nothing about who owns the field next.

Ownership, not mutability, is the right word for the first row. Holding the
whole ticket means nobody else holds any of it, so the caller may read the
field, write it, and rely on its value across later calls; being allowed to
write is a consequence, not the meaning. The nearest everyday analogy is
Rust's `&mut`: exclusive access, which implies writability but is really
about nobody else having a hand on it. Section 6 shows the ticket not coming
back, which is how a contract says "shared from now on".

`DepositV` takes `Acct` by value. A copy lives in the callee's own variable, so
no ticket is involved: the caller's `Acct` cannot be touched by construction.
Tickets are for heap fields, which are the fields reached through a pointer.
Go passes pointers by value too, and that is exactly how one object becomes
reachable from two places; section 6 is about that.

### The ticket is always there at entry

`requires owns(a.bal)` is checked at every call site, so no caller can reach
the body without having handed the ticket over. Inside the body, then, the
ticket is there from the first line by construction; the only way to be
without it later is to have given it to a callee that kept it (section 6).

### When you may leave the lines off, and when you must write them

Since a function that touches `a.bal` always needs the ticket, the tool does
not make you say so in the common case. In a function that has a contract, a
pointer parameter with no ticket line gets `requires` and `ensures` inferred
from the body: full for a field it writes, a read share for one it only reads,
returned either way. `Deposit` in section 2 is written that way. Each inferred
line is printed under `PREMISES`:

```
inferred ownership: acc(a.bal) for Deposit
```

`acc` is Viper's word for a ticket; `owns(e)` is `acc(e)` and `reads(e)` is
`acc(e, 1/2)`.

Inference stops exactly where the body does not tell the whole story, and
then it refuses by name instead of guessing. These are the tool's own messages:

```
unsupported in Clear: no permission is inferred for a, because there are two *Acct pointers (a, b)
  and inferring both would assume they differ; write owns/reads on each
unsupported in Keep: no permission is inferred for a, because a is stored into package state at line 12;
  write owns/reads for it
unsupported in Alias: no permission is inferred for a, because a is reassigned or copied to a local at line 9,
  which the footprint does not follow; write owns/reads for it
unsupported in Via: no permission is inferred for a, because it calls helper, which has no contract;
  write owns/reads for a, or a contract on helper
```

| case | why the default cannot know | what you write |
|---|---|---|
| two pointers of one type | if `a == b`, two whole tickets for one field, which no caller could supply | `owns` on each; that states `a != b` |
| the pointer is stored into package state | whether the ticket comes back is a decision, not a fact of the body (section 6) | `requires owns`, and `ensures owns` only if it does come back |
| the pointer is copied to another name | the body writes through `p`, the contract talks about `a` | `requires owns` and `ensures owns` on `a` |
| the body calls a function with no contract | nothing says what that callee touches | a contract on the callee, after which inference works again |
| the field lives inside a predicate | inference knows fields, not bundles (section 10) | `owns(Mem(n))` in and out |

The first case written out, and verified:

<!-- gnoprove: translates -->
```go
package inf

type Acct struct {
	bal int
}

// @ requires owns(a.bal) && owns(b.bal)
// @ ensures  owns(a.bal) && owns(b.bal)
// @ ensures  a.bal == 0 && b.bal == 0
func Clear(a, b *Acct) {
	a.bal = 0
	b.bal = 0
}
```

```
verified 1 functions
PREMISES ...: separation: a != b assumed by Clear (acc(a.bal) && acc(b.bal))
```

Whenever the ticket should come back, write the `ensures owns` exactly as the
`requires owns`; leave it off only on purpose, which is the next sections'
subject. Certified excerpts in this repository write every ticket out even
where inference would do, so that a certificate's premises are exactly what
is on the page.

## 5. What happens at a call

Three steps, in this order, and the verifier does them itself; you never write
them. Viper names them `exhale`, `havoc`, `inhale`; in plain words:

| step | plain word | what it does |
|---|---|---|
| exhale | hand over | prove the callee's `requires`, then give it the tickets it asks for |
| havoc | forget | the value of every field whose ticket left is now unknown, because the callee's body is never read |
| inhale | take back | the callee's `ensures` becomes known, and the tickets it lists come back |

<!-- gnoprove: translates -->
```go
package bank

type Acct struct {
	bal int
}

// @ requires n >= 0
// @ requires a.bal + n <= MaxInt64
// @ ensures  a.bal == old(a.bal) + n
func Deposit(a *Acct, n int) {
	a.bal += n
}

// @ requires owns(a.bal) && owns(b.bal)
// @ requires b.bal + 5 <= MaxInt64
// @ ensures  owns(a.bal) && owns(b.bal)
// @ ensures  a.bal == 10 && b.bal == old(b.bal) + 5
func Pay(a, b *Acct) {
	a.bal = 10
	Deposit(b, 5)
	// @ assert a.bal == 10
}
```

```
conditional 2 functions (outside the tested range: steps written for the prover)
```

The state the verifier tracks through `Pay`:

```
entry            tickets = {a.bal, b.bal}   facts = {b.bal + 5 <= MaxInt64}
a.bal = 10       tickets = {a.bal, b.bal}   facts = {..., a.bal == 10}
Deposit(b, 5)
  hand over      prove 5 >= 0 and b.bal + 5 <= MaxInt64 ; b.bal's ticket leaves    tickets = {a.bal}
  forget         b.bal is now unknown
  take back      b.bal == old + 5 ; b.bal's ticket returns                          tickets = {a.bal, b.bal}
assert a.bal == 10   provable: a.bal's ticket never left, so nothing could have changed it
```

The last line is the **frame**, in plain words "what the call could not
touch": the fields whose ticket stayed with the caller. The callee could not
have touched them, so facts about them survive the call with no proof needed.
That is what tickets are for. Without them, the verifier would have to forget
everything at every call.

The `assert` there is not special to tickets; it checks any fact at that line.
Three claims one could write after `Deposit(b, 5)`, and what happens to each:

```
// @ assert a.bal == 10              holds: a.bal was untouched, its ticket never left
// @ assert b.bal == old(b.bal) + 5  holds: Deposit's ensures brought this fact back
// @ assert b.bal > a.bal            fails: nothing known says so
```

## 6. When the ticket does not come back

A callee keeps the ticket when its `ensures` does not return it. That is how
the spec says "after this call, the object is no longer yours alone": it was
stored somewhere else, and from now on another path can reach it.

<!-- gnoprove: translates -->
```go
package keep

type Acct struct {
	bal int
}

var last *Acct

// @ requires owns(a.bal)
func Keep(a *Acct) {
	last = a
}

// @ requires owns(a.bal)
func Use(a *Acct) {
	Keep(a)
	a.bal = 1
}
```

```
in Use: Assignment might fail. There might be insufficient permission to access a.Acct_bal
```

`Use` still holds its pointer `a` after the call, exactly as Go says it does.
What it no longer holds is the ticket: `Keep` stored the same pointer into
package state, so two places can now reach the object, and `Use` can no longer
assume nobody else changes `a.bal` between its own lines. The missing
`ensures owns(a.bal)` is how `Keep` declares that, and the verifier holds every
caller to it. At run time nothing is different; the Gno runs the same either
way.

This is the strict choice, and it is a choice: keeping the ticket is how a
contract says "shared from now on, hands off". It is not the only way to let
two names reach one object.

### Sharing with the ticket passed along

Two names may write the same object, as long as the one ticket travels with
the writes. What the verifier forbids is two holders of the whole ticket at
the same moment. `Keep` below returns the ticket **and** states the alias;
`Touch` asks for the same ticket under its other name.

<!-- gnoprove: translates -->
```go
package keep

type Acct struct {
	bal int
}

var last *Acct

// @ requires owns(a.bal)
// @ ensures  owns(a.bal) && last == a
func Keep(a *Acct) {
	last = a
}

// @ requires owns(last.bal)
// @ ensures  owns(last.bal) && last.bal == 2 && unchanged(last)
func Touch() {
	last.bal = 2
}

// @ requires owns(a.bal)
// @ ensures  owns(a.bal) && a.bal == 2
func Use(a *Acct) {
	Keep(a)
	a.bal = 1
	Touch()
}
```

```
conditional 3 functions (outside the tested range: an object with two holders)
```

What `Use` knows at each line:

```
Keep(a)     ticket out, ticket back, and now a fact: last == a
a.bal = 1   write through the first name
Touch()     ticket out under the name last.bal (same object, because last == a), back with last.bal == 2
return      a.bal == 2 provable, through the alias
```

`unchanged(last)` in `Touch` is about the package variable `last`, the
pointer: it still points at the same object. It says nothing about the field,
which `last.bal == 2` changes. Without that line the caller forgets what
`last` points to across the call, the returned ticket is for an unknown
object, and `last == a` is lost; the postcondition of `Use` then fails with
"insufficient permission to access a.bal".

Three ways to share, then, each a different contract:

| contract on the callee | meaning for the caller |
|---|---|
| `requires owns(x)`, no `ensures owns(x)` | kept: shared from now on, you may not touch `x` |
| `requires owns(x)`, `ensures owns(x) && alias == a` | you own it again, and so does anyone who gets the ticket through the alias, one at a time |
| `requires reads(x)`, `ensures reads(x)` | a read share: any number of readers at once, and no writer while they hold it |

Two full writers at the same moment with no protocol between them is the one
thing no contract can express, because it is the one thing the verifier
cannot reason about.

## 7. assert and assume

Both are ghost statements: they sit in a `// @` line inside the body and change
nothing at run time.

- `// @ assert P` asks the verifier to prove `P` from what it knows at that
  line; `P` can be any clause expression. A passing `assert` changes nothing:
  you learned the verifier agrees with you. A failing one is a verification
  error on that line, which tells you exactly where your picture of the state
  and the verifier's diverge. Typical uses: a checkpoint while writing a proof,
  a guard before a tricky step, a test of what survived a call or a loop.
- `// @ assume P` adds `P` to what it knows, with no proof. It is "trust me":
  every proof after that line is only as good as `P`, and nothing checks `P`.

<!-- gnoprove: translates -->
```go
package counter

// @ requires x > 0
// @ ensures  result == x
func Abs(x int) int {
	// @ assert x > 0
	if x < 0 {
		return -x
	}
	return x
}

// @ requires x != 0
// @ ensures  result == x
func Trust(x int) int {
	// @ assume x > 0
	return x
}
```

```
conditional 2 functions (outside the tested range: steps written for the prover)
```

How the verifier knows a condition at a given line: every `requires`, every
`if` on the path and every assignment so far is a fact. At `assert x > 0` in
`Abs` the facts are `{x > 0}` from the `requires`, so it holds. Inside the
`if x < 0` branch the facts would be `{x > 0, x < 0}`, which is impossible, so
the verifier knows that branch is unreachable and does not check its `return`.

## 8. Loops: the invariant

A loop is the one place the verifier cannot work out the facts itself, because
it does not run the loop. You give it an `invariant`: a sentence that is true
before the first iteration and stays true after every iteration. The verifier
checks exactly those two things, and after the loop it knows the invariant plus
the negated loop condition, nothing else.

`Sum` in section 3 is the integer case. Here is the slice case:

<!-- gnoprove: translates -->
```go
package slice

// @ requires ownsAll(s)
// @ ensures  ownsAll(s)
func Zero(s []int) {
	// @ invariant ownsAll(s)
	// @ raw invariant s.slice_len <= s.slice_cap
	// @ invariant 0 <= i && i <= len(s)
	for i := 0; i < len(s); i++ {
		s[i] = 0
	}
}
```

```
conditional 1 functions (outside the tested range: raw text in a rule)
```

What each line does:

- `ownsAll(s)` is the ticket for a slice: its header (length, capacity,
  backing array) and every element. A slice parameter with no such line cannot
  be indexed, and the verifier says "insufficient permission" at the first
  `s[i]`.
- Tickets are forgotten across a loop like across a call, so the invariant
  must carry them: `invariant ownsAll(s)`.
- `0 <= i && i <= len(s)` is what makes `s[i]` in bounds inside the body.
- The `raw` line is the one piece of Viper in this document: the fact that a
  slice's length does not exceed its capacity, which the loop needs to index
  under `ownsAll` and which has no readable word yet. `raw` passes the text to
  Viper unchanged.

A loop that reads the slice needs the same lines. This is `Avg` from the
beginning of every verification course, with the missing precondition found by
the tool:

<!-- gnoprove: translates -->
```go
package avg

// @ requires ownsAll(a)
// @ ensures  ownsAll(a)
func Avg(a []int) int {
	s := 0
	// @ invariant ownsAll(a)
	// @ raw invariant a.slice_len <= a.slice_cap
	for _, v := range a {
		s += v
	}
	return s / len(a)
}
```

```
in Avg: Precondition of function gnoQuo might not hold. Assertion a.slice_len != 0 might not hold.
```

`gnoQuo` is the model's integer division, and its precondition is "divisor not
zero": the empty slice. Add `&& len(a) > 0` to the `requires`, and
`&& len(a) > 0` to the first `invariant` so the fact survives the loop, and it
reports `conditional 1 functions`.

## 9. Every element at once: forall and for each

One clause about every element, instead of one per index. The readable form is
`for each k, x in s: P`, read "for every index k with element x of s, P holds";
`where W` skips the elements that fail `W`. `old(x)` is the element on entry.

<!-- gnoprove: translates -->
```go
package slice

// @ requires ownsAll(s) && 0 <= i && i < len(s)
// @ ensures  ownsAll(s) && 0 <= i && i < len(s)
// @ raw ensures s.slice_len <= s.slice_cap
// @ ensures  s[i] == v
// @ ensures  len(view(s)) == len(old(view(s)))
// @ ensures  for each k, x in s where k != i: x == old(x)
func Put(s []int, i int, v int) {
	s[i] = v
}
```

```
conditional 1 functions (outside the tested range: raw text in a rule, a rule of a form that is not tested)
```

The last `ensures` is the one a reviewer actually wants: "every element other
than `i` is untouched". `view(s)` is the slice's contents as a value, which is
how `len` of it can be compared before and after.

Underneath, `for each` is a `forall`, and a `forall` carries a **trigger**: a
pattern, written `{s[k]}`, that tells the logic engine "use this clause when you
see an expression of this shape". Without a trigger the engine would try the
clause on every expression and never finish, so gnoprove refuses an untriggered
`forall`; `for each` picks the trigger for you. You meet triggers only when you
write `forall k int :: {s[k]} ...` by hand.

## 10. Predicates: one name for a whole structure

A linked list has as many fields as nodes. A **predicate** bundles all their
tickets under one name, recursively, so a contract can say "I take the whole
list" in one word.

<!-- gnoprove: translates -->
```go
package list

type Node struct {
	bal  int
	next *Node
}

/*@
predicate Mem(n *Node) {
	owns(n.bal) && owns(n.next) && (n.next != nil ==> owns(Mem(n.next)))
}
@*/

// @ requires owns(Mem(n))
// @ ensures  owns(Mem(n))
func Head(n *Node) int {
	// @ unfold owns(Mem(n))
	v := n.bal
	// @ fold owns(Mem(n))
	return v
}

// @ requires owns(Mem(n))
// @ ensures  owns(Mem(n))
func Second(n *Node) int {
	// @ unfold owns(Mem(n))
	if n.next == nil {
		// @ fold owns(Mem(n))
		return 0
	}
	// @ unfold owns(Mem(n.next))
	v := n.next.bal
	// @ fold owns(Mem(n.next))
	// @ fold owns(Mem(n))
	return v
}
```

```
conditional 2 functions (outside the tested range: helpers of the rules, steps written for the prover)
```

The rules:

- `Mem(n)` reads "the tickets for `n.bal`, `n.next`, and, if there is a next
  node, `Mem` of it". `==>` is "if ... then".
- The verifier does not look inside a bundle on its own. `unfold` opens one
  layer: the tickets inside become usable, the bundle is gone. `fold` closes
  it: the tickets go back in, and it fails if one is missing (say, because the
  function gave it away).
- `Second` opens two layers and closes them in reverse order, because
  `Mem(n)` cannot be folded while `Mem(n.next)` is still open.
- The set of fields a bundle covers is its **footprint**. `Mem(n)` has the
  whole list as its footprint; a function holding `Mem(n)` is the only one who
  may touch any node in it, which is why `Head` needs no `requires` about other
  goroutines or callers: there is no other holder.

A predicate with no body is an opaque bundle: callers may pass it around but
nobody may open it. That is how an imported type's state is held without
knowing its layout.

## 11. Type invariants: a fact every method keeps

A **type invariant** is a fact about a struct that holds whenever no method of
it is running. Every exported method that receives or returns a `*Counter`
owes it on exit, and may assume it on entry.

<!-- gnoprove: translates -->
```go
package counter

// @ invariant Counter(c): c.count >= 0
type Counter struct {
	count int
}

// @ requires owns(c.count) && c.count < MaxInt64
// @ ensures  owns(c.count) && c.count == old(c.count) + 1
func (c *Counter) Bump() {
	c.count = c.count + 1
}

// @ requires owns(c.count)
// @ ensures  owns(c.count)
// @ ensures  result == (old(c.count) > 0)
// @ ensures  result ==> c.count == old(c.count) - 1
// @ ensures  !result ==> c.count == old(c.count)
func (c *Counter) Dec() bool {
	if c.count == 0 {
		return false
	}
	c.count--
	return true
}
```

```
verified 2 functions
```

`Dec` is the shape to remember for a function with an early return: one
`ensures` says when it succeeds, one says what happens then, one says what
happens otherwise. `==>` makes each line conditional. `Dec` keeps the invariant
only because it refuses to go below zero; delete the `if` and the run reports
`Postcondition of Counter_Dec might not hold. Assertion c.Counter_count >= 0`,
because the invariant is owed at every exit like an `ensures`.

The run also prints what the invariant covers:

```
INVARIANT (every exported entry point ... owes it): Counter(c): c.count >= 0
```

## 12. Termination: decreases

A recursive function or a loop can run forever, and the verifier proves nothing
about a call that never returns. `decreases e` names a measure that must get
strictly smaller on every recursive call and cannot go below zero.

<!-- gnoprove: translates -->
```go
package counter

// @ requires n >= 0
// @ decreases n
// @ ensures  result == 0
func Down(n int) int {
	if n == 0 {
		return 0
	}
	return Down(n - 1)
}
```

```
verified 1 functions
```

Without the clause the function still verifies, and the run says so:

```
TERMINATES ...: Down: NO TERMINATION PROOF (no decreases clause; proved only if it returns)
```

"Proved only if it returns" is the honest reading of every contract in this
document that has no `decreases`: `ensures` is checked at `return`
statements, so a function that never reaches one has nothing to check. The
extreme case verifies:

<!-- gnoprove: translates -->
```go
package term

// @ ensures result == 42
func Forever() int {
	// @ invariant true
	for {
	}
}
```

```
verified 1 functions
TERMINATES ...: Forever: NO TERMINATION PROOF (no decreases clause; proved only if it returns)
```

### Is a termination proof a must?

Not for correctness on chain. A run that never returns runs out of gas, the
transaction fails, and no state is written, so "if it returns, `ensures`
holds" is exactly the claim about every state that is ever committed. What
`decreases` adds is liveness, "this call can succeed at all", which matters
where you promise usability. It is a must in one place: a `pure func` with a
body that calls itself (section 13), because there a function that does not
terminate lets the prover derive `false`. A function with no loop and no
recursion needs nothing; the run reports it as `terminates (not recursive, no
measure needed)`.

### Loops take a measure too

`decreases` above a `for`, beside its invariants, is checked the same way.
The usual loop measure is the distance to the exit:

<!-- gnoprove: translates -->
```go
package term

// @ requires n >= 0 && n <= 3037000499
// @ ensures  result == n * (n + 1) / 2
func Sum(n int) int {
	res := 0
	// @ invariant 0 <= i && i <= n + 1
	// @ invariant res == (i - 1) * i / 2
	// @ decreases n - i
	for i := 1; i <= n; i++ {
		res += i
	}
	return res
}
```

```
verified 1 functions
```

With `decreases n + i` instead, the run says
`Loop might not terminate. Termination measure might not decrease or might not be bounded.`
The `TERMINATES` summary line looks only at function-level clauses, so a loop
measure is checked by the prover but still reported there as "no decreases
clause".

### A measure for recursion over a structure

A pointer has no order, so `decreases n` for a list walk is rejected with the
same "might not decrease or might not be bounded". The measure is the
predicate: `Mem(n.next)` sits strictly inside `Mem(n)`, and that nesting is
the "smaller than".

<!-- gnoprove: translates -->
```go
package list

type Node struct {
	bal  int
	next *Node
}

/*@
predicate Mem(n *Node) {
	owns(n.bal) && owns(n.next) && (n.next != nil ==> owns(Mem(n.next)))
}
@*/

// @ requires owns(Mem(n))
// @ ensures  owns(Mem(n))
// @ decreases Mem(n)
func Len(n *Node) int {
	// @ unfold owns(Mem(n))
	if n.next == nil {
		// @ fold owns(Mem(n))
		return 1
	}
	k := Len(n.next)
	// @ fold owns(Mem(n))
	return 1 + k
}
```

```
conditional 1 functions (outside the tested range: helpers of the rules, steps written for the prover)
```

What can be a measure: an int that shrinks (`n`, `n - i`, `len(s) - i`) or a
predicate instance; anything with a "smaller than" and a floor.

## 13. Pure math: a function with no body

Sometimes the cleanest spec names a function that exists only in the proof,
defined by its properties rather than by code. In a `/*@ ... @*/` block, a
`pure func` with no body and only `ensures` lines is exactly that: Viper calls
it a domain function, and the `ensures` lines are its axioms.

<!-- gnoprove: translates -->
```go
package math

/*@
pure func abs(x int) int
  ensures result >= 0
  ensures x >= 0 ==> result == x
  ensures x < 0 ==> result == -x
@*/

// @ requires x > MinInt64
// @ ensures  result == abs(x)
func Abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
```

```
conditional 1 functions (outside the tested range: helpers of the rules)
```

The `requires x > MinInt64` is not decoration: `-MinInt64` does not fit in an
int64, so without it the verifier reports `result == abs(x)` as unprovable, and
it is right. That is the third time in this document the 64-bit model found
an input a reader would not have.

A bodiless `pure func` has nothing that could loop, so it takes no
`decreases`; its risk is the opposite one, `ensures` lines that contradict
each other, which would also let the prover derive `false`. `-vacuity` probes
for that. A `pure func` **with** a body may be recursive, and then
`decreases` is mandatory, with the same measures as section 12; its body is
one expression, so it opens a predicate with `unfolding ... in` and branches
with `ite(c, a, b)`:

<!-- gnoprove: translates -->
```go
package list

type Node struct {
	bal  int
	next *Node
}

/*@
predicate Mem(n *Node) {
	owns(n.bal) && owns(n.next) && (n.next != nil ==> owns(Mem(n.next)))
}

pure func length(n *Node) int
  requires owns(Mem(n))
  decreases Mem(n)
  ensures result >= 1
{
	unfolding owns(Mem(n)) in ite(n.next == nil, 1, 1 + length(n.next))
}
@*/
```

```
emitted Viper:
function length(n: Ref): Int
  requires acc(Mem(n))
  decreases Mem(n)
  ensures result >= 1
{ (unfolding acc(Mem(n)) in (n.Node_next == null ? 1 : 1 + length(n.Node_next))) }
```

## 14. Reading the run

Every run ends with lines that say what the proof rests on. Read them before
believing a `verified`:

| line | meaning |
|---|---|
| `verified N functions` | every contract in the file is proved, for every input |
| `conditional N functions (outside the tested range: ...)` | the same, and the file uses a part of Gno or of the rules on which this tool is less tested; `OUTSIDE THE TESTED RANGE` says where ([vm-core.md](vm-core.md#2-the-tested-range)) |
| `in F: ... might not hold` | one obligation failed; the line and the generated Viper follow |
| `PREMISES (contracts the proof assumes)` | inferred tickets, `assume` lines, separation of pointers: facts the proof uses and nothing checks |
| `INVARIANT ...` | which type or realm invariant was proved, and over which objects |
| `TERMINATES ...` | which functions have a termination proof and which are "proved only if it returns" |

## 15. The words

The Viper tutorial's vocabulary, each mapped to the plain word this document
used and the section where it first appeared.

| Viper word | gnoprove word | plain meaning | section |
|---|---|---|---|
| method, `requires`, `ensures` | function with `// @ requires`, `// @ ensures` | the contract: what the caller must make true, what the function promises | 2 |
| `old(e)` | `old(e)` | the value of `e` at entry, used inside `ensures` | 2 |
| permission, `acc(x.f)` | ticket, `owns(x.f)` | the right to read and write one field; `reads` is a read share | 4 |
| `acc(x.f, 1/2)` | `reads(x.f)` | half a ticket: read only, shareable | 4 |
| exhale | hand over | prove the callee's `requires`, give it the tickets | 5 |
| havoc | forget | the value behind a departed ticket is unknown | 5 |
| inhale | take back | believe the callee's `ensures`, tickets return | 5 |
| frame | what the call could not touch | fields whose ticket never left, so their facts survive the call | 5 |
| `assert`, `assume` | `// @ assert`, `// @ assume` | prove this here; take this on trust here | 7 |
| `invariant` | `// @ invariant` | true before the loop and after every turn | 8 |
| `forall`, trigger | `for each`, `forall k int :: {s[k]}` | one clause for every element; the trigger says when to use it | 9 |
| predicate, `fold`, `unfold` | `predicate`, `// @ fold`, `// @ unfold` | a named bundle of tickets; close it, open one layer | 10 |
| footprint | the fields a bundle covers | what a holder of the predicate may touch | 10 |
| `decreases` | `// @ decreases` | a measure that shrinks on every recursive call | 12 |
| domain function, axiom | bodiless `pure func` with `ensures` | pure math, defined by its properties | 13 |
| magic wand `A --* B` | not in the readable language | "give me A and I return B", for partial structures; reachable through `raw` | - |

Two Viper words that never appear in a Gno file: `exhale` and `inhale` are
what the verifier does at a call, and `havoc` is what it does to a forgotten
value. gnoprove does offer them as ghost statements for hand-written proof
steps, but none of the examples above needed one.
