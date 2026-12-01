# Every way a Gno function can panic: the VM and the tool today

An inventory of panic sources in Gno realm code, each run on the real VM
(`/tmp/gnoprove-gno`, built from the pinned checkout with
`go build -C <gno> -o /tmp/gnoprove-gno ./gnovm/cmd/gno`, as check-premises.sh
lines 16-20 do) and translated by this tool in normal mode and under
`-safety`. The programs are `testdata/panics/<row>.gno`; the VM output of each
run is kept in `.pe-panics-<row>.out` at the repository root.

The question behind the table is what a planned `// @ nopanic` clause could
rely on. `CHECKED` means the tool would fail a function that can reach the
panic; `ASSUMED` means the tool assumes the path away or takes a premise;
`REFUSED` means the file/function is not translated; `IGNORED` means nothing
is emitted and the tool does not model the failure.

Each row was translated with `./gnoprove testdata/panics/<row>.gno` and with
`./gnoprove -safety -o /tmp/t287a-safety/<row>.vpr testdata/panics/<row>.gno`;
the quoted Viper is from those two outputs. Generated `.vpr` files were
deleted after the inventory.

| # | Program | VM result (from the run) | Normal mode | `-safety` | Verdict | nopanic (T287c) |
|---|---|---|---|---|---|---|
| 1 | `row1-explicit.gno` | `panic: explicit panic in F` | `assume false // panic` (calls.go:40) | same | **ASSUMED** | assert false // nopanic: panic (fails where reachable) |
| 2a | `row2-index-read.gno` | `runtime error: slice index out of bounds: 3 (len=2)` | `aloc(s.slice_arr, s.slice_off + 3).elem_Int`, no bounds line (slices.go:67) | same: the `assert 0 <= i && i < n // safety: index` at slices.go:24 and :34 fires only for a package-array box or a `Seq[Int]`, not a slice parameter | **IGNORED** | REFUSED: `nopanic: index` (T287d asserts) |
| 2b | `row2-index-write.gno` | `runtime error: slice index out of bounds: 3 (len=2)` | `aloc(s_l.slice_arr, s_l.slice_off + 3).elem_Int := 1`, no bounds line (assign.go:826 `setArrayElement`) | same | **IGNORED** | REFUSED: `nopanic: index` (T287d asserts) |
| 3 | `row3-slice.gno` | `runtime error: slice bounds out of range [1:5] with capacity 3` | fresh header: `tmp0.slice_off := s.slice_off + 1`, `tmp0.slice_len := 5 - 1`, no `low <= high <= cap` (slices.go:124-130 `reslice`) | same | **IGNORED** | REFUSED: `nopanic: slice` (T287d asserts) |
| 4 | `row4-append.gno` | `1` — no panic: append grows and copy clamps | `tmp2 := appendInt(s, n)`, `copyInt(d, s)`; the builtin stubs carry no failure (slices.go append/copy path) | same | **IGNORED** (nothing to model: the VM does not panic) | nothing: the VM does not panic |
| 5 | `row5-div.gno`, `row5-mod.gno` | `runtime error: division by zero` | `res0 := (b == -1 ? wrapI64(-(a)) : gnoQuo(a, b))`, no divisor test (translate.go:1222-1232) | `assert b != 0 // safety: division` (translate.go:1227) | **IGNORED** normally, **CHECKED** under `-safety` | assert b != 0 // nopanic: division |
| 6a | `row6-nil-direct.gno` | `runtime error: nil pointer dereference` | `res0 := p.T_X`, no null guard; `ownNilGuard` (translate.go:1430) covers only the receiver/held parameter of an exported entry, not a plain `*T` parameter | same | **IGNORED** | assert p != null // nopanic: nil |
| 6b | `row6-nil-chain.gno` | `runtime error: nil pointer dereference` | `res0 := p.N_Next.N_X` (translate.go:1416-1432) | same | **IGNORED** | assert p != null // nopanic: nil |
| 7 | `row7-map.gno` | `runtime error: uninitialized map index` | `m_l.map_Str_Int := m_l.map_Str_Int[Seq(97) := 1]`, no `m != null` (assign.go:630-640 map write) | same | **IGNORED** | REFUSED: `nopanic: nil map write` (T287d asserts) |
| 8 | `row8-assert.gno` | `int is not of type string` | `assert typeOf(a) == -3` (translate.go:1282, from `typeAssert`) | same | **CHECKED** | CHECKED, unchanged |
| 9 | `row9-convert.gno` | `-56` — no panic, `int8(200)` cuts | `res0 := wrapI8(n)` (calls.go conversion path, `wrapI8` in the prelude) | same | **IGNORED** (the VM wraps; the model matches it) | nothing: the VM wraps |
| 10 | `row10-overflow.gno` (int, int64, uint64, int8) | `-9223372036854775808 -9223372036854775808 0 -128` — the VM wraps at every width, it does not panic | `wrapI64(i + 1)`, `wrapI64(l + 1)`, `wrapU64(u + 1)`, `wrapI8(b + 1)` (prelude `wrapI*`/`wrapU*`) | same | **IGNORED** (no VM panic; the wrap is modelled exactly) | nothing: the VM wraps |
| 11 | `row11-crossrealm.gno` | `cannot directly modify readonly tainted object (use a method or crossing function): (const (ref(gno.land/p/demo/tests/v0) package{})).SomeValue2.Field` | refusal: `unsupported: assigning a field of the imported package-level variable tests.SomeValue2: it is readonly here and has no location in this encoding` (body.go:753) | same | **REFUSED** | assert in "p" mode (`// nopanic: realm write`); REFUSED where no check exists; a /p package-level global write is REFUSED (`nopanic: write to package-level variable ...`), a realm global keeps its assert |
| 12 | `row12-typepun.gno` | `illegal conversion of readonly or externally stored value` | translated as a reinterpretation; no line in the `.vpr`. `conversionCut` records a CUT for `-report` only (calls.go:1278-1292 and :1310-1325; printed at realms.go:366) | same | **ASSUMED** (the rejected path is dropped; only a CUT note, no `.vpr` line) | REFUSED: `nopanic: conversion` |
| 13 | `row13-banker.gno` | `source address g1n92… has ; cannot send -1ugnot` (panic from `bankerSendCoins` via `Banker.SendCoins`) | `assert from == bpkgaddr(b) // banker: from must be the banker's realm` (calls.go:355) then `banker_Banker_SendCoins(...)`, whose stub carries `requires validCoins(amt)`; the invalid-amt rule is the printed premise `the keeper refuses an invalid amt before moving anything…` (calls.go:356-357) | same | **CHECKED** for `from`; the amt condition is a **PREMISE** (calls.go:337) | REFUSED: a call to a non-nopanic function |
| 14a | `row14-overflow.gno` (`math/overflow.Add64p`) | `panic: addition overflow` at `overflow_generated.gno:568` | `overflow_Add64p` is an assumed stub from speclib/std/overflow.spec, listed under PREMISES (docs/specs.md:386) | same | **ASSUMED** | CHECKED: the stub's flag `nopanic if` no overflow is asserted at the call; the flag is a premise named on the NOPANIC line |
| 14b | `row14-avl.gno` (`p/nt/avl/v0` Set/Remove) | no panic: `t.Set("a", nil)` returned normally on this checkout | `avl_Tree_Set_g` / `avl_Tree_Remove` are assumed stubs from speclib/avl/map.spec, listed under PREMISES; the module's own note says Set takes no nil | same | **ASSUMED** (spec-level, not VM-observed here) | CHECKED: the flag `nopanic if t != nil` is asserted at the call; Set/Remove on a tree this realm may not own are refused cautiously (the VM allows them) |
| 15 | `row15-defer.gno` | `panic: panic in deferred literal` (the defer runs after the normal return) | the deferred literal is emitted at `ret_end` behind `if (opq_d1) { assume false // panic }` (stmt.go:1516-1520 `deferStmt`; stmt.go:1519 states a panicking path's defers need not run) | same | **ASSUMED** | REFUSED: `defer in a nopanic function` |
| 16 | `row16-recover.gno` | `caught by recover` (no failure) | refusal: `recover() is unsupported in F: a recovered panic returns through a path the model cuts` (calls.go:43-45) | same | **REFUSED** | REFUSED, unchanged |
| 17 | `row17-gas.gno` | no VM panic from `gno run`: it charges no gas, so `for { }` ran until killed after 8s. On chain the CPU meter (`machine.go:1455` `chargeCPUGas`) raises `store.OutOfGasError`, reported as `out of gas` | `while (true) { i := wrapI64(i + 1) }`; no gas or fuel model | same | **IGNORED** | outside the claim: gas |
| 18a | `row18-make.gno` | `runtime error: makeslice: len out of range` | `inhale 0 <= tmp0.slice_len && …` — the negative length is assumed away (slices.go:205 `allocSlice`) | same | **ASSUMED** | REFUSED: `nopanic: make` (T287d asserts) |
| 18b | `row18-shift.gno` | `runtime error: negative shift amount: (-1 int)` | `res0 := wrapI64(bShl(1, n))`; `bShl` is uninterpreted, no `n >= 0` | same | **IGNORED** | REFUSED: `nopanic: shift` (T287d asserts) |
| 19 | `row19-iface.gno` (`==` on an interface holding a slice; an interface switch tag; `map[any]V`) | `runtime error: cannot compare ...` / `unhashable type` (`op_binary.go:478`, `op_exec.go:1040`) | equality as Viper `==`, the tag compared as a value, map entries hashed | same | **IGNORED** | comparing an interface with plain `nil` is allowed (it never panics); otherwise REFUSED: `nopanic: interface comparison` (also a struct or array holding one), `interface switch tag`, `interface-keyed map` |

Under `nopanic if C` (T293a) the nopanic column's asserts become
`(C at entry && guards) ==> check`; rows 1, 5 and the held-parameter nil cut
also keep the path ending where the VM panics outside C, and row 8 (type
assertion) and every `-safety` assert stay unconditional. A nopanic caller
of such a function asserts its C at the call (T293b), so C is never assumed.

## Panics found in gnovm reachable from ordinary realm code, and not in a row

- `cannot cross-call a non-crossing function` / `cannot cur-call to external realm function` (machine.go:2639, :2666).
- `cannot allocate … in realm …` (alloc.go:551): `new`/`make` past a realm's allocation limit.
- `len out of range`, `len or cap out of range`, `makeslice: len out of range` (alloc.go:592, :604, :393).
- out of gas (machine.go:1455; `store.OutOfGasError`), which `gno run` never raises.
- banker panics other than the amt rule: `can only send coins from realm that created banker` (chain/banker/banker.gno:239), `BankerTypeReadonly cannot send coins` (:235), `invalid denom` (:280-285).
- avl: `GetByIndex: negative index not allowed` / `GetByIndex asked for invalid index` (p/nt/avl/v0/node.gno:112, :117); `Why are you copying a value node?` (:51).
- `illegal conversion of readonly or externally stored value` and `cannot directly modify readonly tainted object` are the realm-authority panics of rows 11 and 12.

## What a nopanic clause would have to add

The right-hand column above records what T287c does today: the asserts for
rows 1, 5, 6 and 8, the refusals for the rest, and the two rows the claim
excludes (gas and the allocation limit). Ghost text in a nopanic body is an
allow-list: one raw call `Name(args)` to a bodied, terminating Viper method
whose transitive body assumes nothing, or a ghost statement written without
`raw`; every other raw line, including a raw contract clause, is refused. A
conditional `decreases` is refused, as is `decreases _` on a range loop. A
file carrying the clause may not state its own `domain` or `axiom`, and may
not hold a user function whose postcondition nothing proves. Calls resolve
through go/types objects, so a function variable, an interface method, or a
package-level variable named like a mangled method is refused; taking a
value-receiver method value on a pointer asserts `p != null`. The `NOPANIC`
line and the certificate list a function only once every nopanic callee, raw
lemma and ghost function it relies on is listed or verified, and mark
`requires false` as vacuous, and under `-vacuity` a `nopanic if C` whose C
cannot hold with the `requires`. In a package carrying the clause, raw text is
refused everywhere except the grammar lines inside a nopanic body, an
int-to-float or float-to-int conversion is refused (the prelude's round-trip
axiom is false past 2^53), and before a list is printed the encoding is
smoke-tested with a method asserting `false`: if that verifies, nothing is
listed. Float equality is modelled by an uninterpreted `fEq(a, b): Bool` with
no reflexivity axiom (a NaN is not equal to itself on the VM), and a float32
conversion, literal or arithmetic result by `fRound32(x)` with no axiom
`fRound32(x) == x`; `==`/`!=` on a struct or array holding a float and a
switch whose tag holds one go through `fEq` field by field. A shape `fEq`
cannot encode (an array longer than 64 elements, an array of structs) is
refused in every mode, as is a map with a float key, because a lookup there is
by Viper equality. A struct or array field of interface type compares its
boxed value the same way, blank `_` fields skipped; a map whose key is or holds
an interface that may carry a float or blank field is refused, and so is an
interface `==` whose dynamic type would need that compare recursively. Inside a nopanic body the tool still refuses the encodings
whose models are consistent but false: `==` on a struct or array holding a
blank `_` field, conversions between distinct named struct types or their
pointers, and type assertions/switches where two types in the file share one
tag. A range loop snapshots its subject
before the loop, because the VM evaluates it once. A compound assignment is
checked as the expanded `l = l op rhs`: `a <<= n`/`a >>= n` assert `n >= 0`,
`a /= b`/`a %= b` assert `b != 0`, and `m[k]++` is refused as a nil map write.
A store through `*p`, `p.f` or `a[i]` carries the same nil and bounds assert as
the load, whatever the stored value's size.

- 1 explicit panic: CHECKED already (the `assume false` path is cut, but a nopanic clause must turn it into an assert/refusal).
- 2 index read/write: needs an assert — bounds are `0 <= i < |slice|`; `-safety` already has the shape for arrays and strings, not for a slice parameter (slices.go:24, :34 vs :67).
- 3 slice expression: needs an assert `0 <= low <= high <= cap`.
- 4 append/copy: CHECKED already in the sense that the VM does not panic; no clause work.
- 5 division/modulo: CHECKED already under `-safety` (translate.go:1227); a nopanic clause must enable that assert in normal mode too.
- 6 nil dereference: needs an assert (`p != null` before every field/base read), today only `ownNilGuard` (translate.go:1430) emits one, for an exported entry's own parameter.
- 7 nil map write: needs an assert `m != null` on map assignment.
- 8 type assertion: CHECKED already (translate.go:1282).
- 9 conversions: no VM panic, so CHECKED already once width truncation is exact.
- 10 overflow: no VM panic (wraps); CHECKED already.
- 11 realm write: REFUSED already where the location is unrepresentable; needs a refusal for the shapes that currently translate.
- 12 conversion cut: needs a refusal or an assert — today only a CUT note in `-report`.
- 13 banker amt: needs an assert `validCoins(amt)` at the SendCoins call, not a premise (calls.go:356); `from` is already CHECKED.
- 14a overflow helpers: needs a spec flag in speclib/std/overflow.spec (the helper's panic is deliberately not checked).
- 14b avl Set/Remove: needs a spec flag or a refusal; the module assumes the panic away.
- 15 deferred panic: needs `deferStmt` to model the deferred body's failure on the return path instead of `assume false` (stmt.go:1516-1520).
- 16 recover: REFUSED already; a nopanic clause must keep it refused.
- 17 out of gas: needs a model (no gas/fuel today), otherwise IGNORED forever.
- 18a `make` with a negative length: needs an assert `n >= 0`, replacing the `inhale` at slices.go:205.
- 18b negative shift: needs an assert `n >= 0` before `bShl`.

## Library calls a nopanic function may make

A nopanic function may call a library function that the tool only knows by
its description (a stub: an `assume func` in a shipped `.spec` file) when that
stub carries a flag line saying when the call cannot panic:

```gno
assume func (t *avl.Tree) Get(key string) any
  nopanic if t != nil
```

At each call the tool checks the flag's condition, here `t != nil`, for the
actual receiver and arguments; a call it cannot show safe fails as
`// nopanic: callee condition`. A plain `nopanic` line has no condition.
The flags shipped today are `avl.NewTree`; `Get`, `Has`, `Size`, `Set` and
`Remove` on `*avl.Tree` in `avl/ledger` and `avl/map`, each `if t != nil`;
`overflow.Add64p` and `Sub64p`, each with the exact no-overflow bound, so
`Add64p(MaxInt64, 1)` fails; and an address's `IsValid` and `String`.

A flag is a promise about code the tool does not read, so each one has a row
in `oracle/` that runs the real call on the VM and checks that it panics
exactly when the condition is false. `[VM oracle]` on the NOPANIC line says
that row is the only evidence: no flag rests on a proof of `p/nt/avl` itself,
whose `Set` needs a well-formed tree the stub's `Tree(t)` does not describe; `check-premises.sh` runs those rows and
also checks that a wrong flag (plain `nopanic` on `Add64p`) fails there. A
flag on a stub that takes a callback (the walks) is refused, and so is a
`nopanic` line on an `assume func` in your own file: only shipped stubs carry
flags. A flagged `Set` or `Remove` on a tree this realm may not own fails as
`// nopanic: library write`, also when the tree is reached through an
embedded field. This is a cautious refusal, not a VM panic: the VM runs a
method on a stored tree in the tree's own realm and allows the write, which
gnoprove does not yet model.

The `NOPANIC` line names the flags a function rests on, e.g.
`rests on stub flags: (*avl.Tree).Get if t != nil [VM oracle]`, and the certificate
records them in `nopanicPremises`; a function that rests on none prints and
records exactly what it did before.

**Comparing with nil.** `x == nil` or `x != nil` where `x` is an interface and
`nil` is Go's own `nil` never panics, so it is allowed. A typed nil inside an
interface (a nil pointer, slice, map or function held in an `any`) is not equal
to `nil`, as on the VM (`oracle/nilcompare` runs each case). A local variable
named `nil` that hides Go's own is not Go's `nil`, so that comparison stays
refused, as does any comparison of two interfaces.

**Library helpers in a nopanic file.** The helper functions `avl/ledger` and
`avl/map` declare (`bal`, `stored`, and so on) are descriptions with no body;
a nopanic function may still use them in its specification, because a helper
only describes a value and runs nothing. The same kind of helper written in
your own file, or coming from any other module, is still refused. The values
the tool itself generates for a contract (a package error made by
`errors.New`, which is never nil; a value put into an interface) are allowed
too, after a check that each one's defining rule mentions only itself, so no
two of them can contradict each other.

