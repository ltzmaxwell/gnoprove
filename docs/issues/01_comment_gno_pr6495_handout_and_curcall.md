# Comment for `gnolang/gno#6495`: Minimal VM Repros & Formal-Verification Evidence for Handout Mutation (#1) and `cur`-Call Spoofing (#2)

**Target:** Comment on open PR `gnolang/gno#6495`
**Severity:** High (#1, #2)

---

### Ready-to-Post Comment

While testing formal realm-isolation proofs with [gnoprove](https://github.com/ltzmaxwell/gnoprove), we built two minimal live-VM reproducers that directly exercise what `#6495` fixes:

#### 1. Handed-out `/p/` object mutated across transactions with the victim realm's authority
Victim realm `V` maintains `//@ invariant sum(tree) == total` over a `*avl.Tree`, but returns `tree` from a getter `Ledger()`:
- **Tx 1**: Attacker realm `A` calls `V.Ledger()` and stores the `*avl.Tree` pointer.
- **Tx 2**: `A` calls `tree.Set("a", 100)` with **no entry of `V` running** — borrow rule #2 runs `Set` with `V`'s authority, leaving `V.Total() == 5` while `tree` holds `100` under `"a"` (invariant broken).

Running `gnoprove -audit` on `V` catches the escape automatically before any proof is accepted:
```sh
gnoprove -audit victim.gno
```
```text
verdict: "refused"
unsupported: invariant sum(tree) == total names tree, which left the realm and may change between transactions (borrow rule #2)
EXPOSED (left the realm; forgotten at every re-entry point): tree
```

#### 2. Stored callback called with `V`'s own `cur` spoofs `Previous() == self` (motivates `#6495` rule R2)
Victim realm `V` enforces `//@ invariant limit >= 0` and trusts `cur.Previous() == self` to mean its own code. Attacker `A` registers a closure; when `V.Fire` invokes it with `V`'s `cur`, `A`'s closure crosses back into `V` as `V` and sets `limit = -1`:
```text
before: limit 1
after: limit -1 invariant limit >= 0: false
```

Both reproducers are verified against the live GnoVM. Happy to re-run them against `#6495` once rule R2 and the borrow fixes land.

*(Verified with [gnoprove](https://github.com/ltzmaxwell/gnoprove).)*
