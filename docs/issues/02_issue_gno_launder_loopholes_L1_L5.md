# Issue: Track 5 known-open realm-authority "launder" loopholes (`e`, `h`, `i`, `k`, `l`)

**Target:** `gnolang/gno` (public tracking issue; linked to `#6495`)
**Severity:** High

---

### Summary
While validating [`gnoprove`](https://github.com/ltzmaxwell/gnoprove)'s realm-isolation model against the GnoVM (pinned `7c0d7e340`), five borrow-rule / receiver-anchor loopholes remain open on the VM where `gnoprove`'s soundness model refuses writes that the GnoVM currently permits:

1. **L1 (`e` — `zrealm_launder_e_pattack_via_method.gno`)**: A `/p/` helper wraps a victim-stamped `*Object` and calls `o.Set(s)` — borrow rule #2 switches `m.Realm` to the victim for `Set`, letting an attacker mutate victim state through any `/p/` method wrapper.
2. **L2 (`h` — `zrealm_launder_h_pcallback.gno`)**: Primitive-underlying interface receivers (`int`, `bool`, `string`) live in `tv.N` rather than `tv.V`, so `recv.GetFirstObject(m.Store)` returns `nil` and borrow rule #2 silently does not fire.
3. **L3 (`i` — `zrealm_launder_i_nilrecv.gno`)**: Nil-pointer receiver methods (`PointerValue` with `Base == nil`) also cause `GetFirstObject` to return `nil`, bypassing the borrow anchor when the method body does not dereference the receiver.
4. **L4 (`k` — `zrealm_launder_k_sliceparam.gno`)**: Same anchor gap as `h` when the interface method accepts a `[]*orig.Immutable` slice parameter rather than a bare pointer.
5. **L5 (`l` — `zrealm_launder_l_anyparam.gno`)**: Same anchor gap as `h` when the interface method takes `any` and type-asserts back to `*Immutable` (static reachability checks on composite parameters do not walk into `any`).

### Evidence (`gnoprove`)
All 5 reproducers live in [`corpus/tests/`](https://github.com/ltzmaxwell/gnoprove/tree/main/corpus/tests) (`zrealm_launder_{e,h,i,k,l}_*.gno`) and are tracked alongside `#6495`. Filing as one tracking issue so all 5 cases can be regression-tested together once `#6495` lands.
