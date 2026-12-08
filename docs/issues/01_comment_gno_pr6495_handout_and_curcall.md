# Comment for `gnolang/gno#6495`: two live-VM repros of what this PR closes

**Target:** comment on your own open PR `gnolang/gno#6495`
**Severity:** High
**Checked:** 2026-12-04, both filetests produce the output below on master `4c8ca191a`.

---

### Ready-to-post comment

Two more repros of the gaps this PR closes. Both run on master (`4c8ca191a`) with the output shown; they can go in as filetests expecting the new rules' error.

**1. A handed-out `/p/` object is written later with the owner realm's authority (borrow rule #2).**
`V` keeps `sum(tree) == total` and returns `tree` from `Ledger()`. `A` stores the pointer in one call and writes it in a later one; no function of `V` runs during the write.

```go
// realm A
var held *avl.Tree

func Grab(cur realm) { held = v.Ledger() }
func Mint(cur realm) { held.Set("a", int64(100)) } // runs Set with V's authority
```
```text
before: total 5 sum 5
after: total 5 sum 105 invariant false
```
The same happens across two transactions on a node (`gnokey maketx call` Grab, then Mint).

**2. A stored closure called with `V`'s own `cur` passes `Previous() == V` (rule R2).**
`V.SetLimit` trusts `cur.Previous().PkgPath() == self` to mean its own code. `V.Fire` calls a stored hook with its own `cur`; `A`'s hook crosses back into `SetLimit` as `V`:

```go
// realm A
v.SetHook(cross(cur), func(_ int, rlm realm) {
	v.SetLimit(cross(rlm), -1)
})
```
```text
before: limit 1
after: limit -1 invariant limit >= 0: false
```
