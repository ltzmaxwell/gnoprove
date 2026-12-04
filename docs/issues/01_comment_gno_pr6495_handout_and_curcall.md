# Comment for `gnolang/gno#6495`: Live VM Repros & `gnoprove` Evidence for Handout Mutation (#1) and `cur`-Call Spoofing (#2)

**Target:** Comment on open PR `gnolang/gno#6495`
**Severity:** High (#1, #2)

---

### Ready-to-Post Comment

While building [`gnoprove`](https://github.com/ltzmaxwell/gnoprove) (a formal verifier for Gno realms backed by Viper/Silicon + Z3), we built two minimal live-VM reproducers that directly motivate the rules in `#6495`:

#### 1. Handed-out `/p/` library object mutated across transactions using the realm's authority (`handout_twotx.txtar`)
- A victim realm `V` maintains `//@ invariant sum(tree) == total` over a `*avl.Tree` and proves every exported entry point preserves it, but returns `tree` from a getter `Ledger()`.
- In tx 1, attacker realm `A` calls `Grab()` and stores the `*avl.Tree` pointer.
- In tx 2, `A` calls `tree.Set("a", 100)` with **no entry of `V` running** — borrow rule #2 executes `Set` with `V`'s authority, leaving `V.Total() == 5` while `tree` holds `100` under `"a"`.
- Full two-tx `txtar` repro: [`oracle/realms/handout/handout_twotx.txtar`](https://github.com/ltzmaxwell/gnoprove/blob/main/oracle/realms/handout/handout_twotx.txtar) (runs via `TestTestdata` in `gno.land/pkg/integration/testdata`).
- In `gnoprove`, any realm invariant naming an escaped `/p/` object is now refused by the `EXPOSED` analysis (e.g., it flags exported `Ownable`/`Token` globals automatically).

#### 2. Stored callback invoked with the realm's own `cur` spoofs `Previous() == self` (`curcall` — motivates `#6495` rule R2)
- Victim realm `V` enforces `//@ invariant limit >= 0` and trusts any call with `cur.Previous() == self` to come from its own code.
- Attacker realm `A` registers a closure; when `V.Fire` invokes it passing `V`'s own `cur`, `A`'s closure crosses back into `V` as `V` and sets `limit = -1`, breaking the proved invariant:
  ```text
  before: limit 1
  after: limit -1 invariant limit >= 0: false
  ```
- Minimal live-VM filetest: [`oracle/realms/curcall/z_curcall_filetest.gno`](https://github.com/ltzmaxwell/gnoprove/blob/main/oracle/realms/curcall/z_curcall_filetest.gno) (public pattern since `#4387` / `zrealm_crossrealm31a`).

Happy to run `gnoprove`'s full 20-case `oracle/realms/` challenge suite against `#6495`'s branch once rule R2 and the borrow fixes land.
