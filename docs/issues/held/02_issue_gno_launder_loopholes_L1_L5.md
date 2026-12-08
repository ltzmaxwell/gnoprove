# Issue: Track 5 known-open realm-authority "launder" loopholes (`e`, `h`, `i`, `k`, `l`)

**Target:** `gnolang/gno` (public tracking issue; linked to `#6495`)
**Severity:** High (do not file)
**Check:** Checked 2026-12-04 against gnolang/gno master 4c8ca191a. Real but already known: master pins all five as passing tests (`zrealm_launder_{e,h,i,k,l}_*.gno` print `pwnd-…`) and #6495 flips them to errors. A separate issue adds nothing.

---

### Summary
While cross-checking realm isolation against the GnoVM (commit `7c0d7e340`), five borrow-rule / receiver-anchor loopholes remain open where the VM permits cross-realm writes to victim-owned `/p/` objects without running any victim entry point:

1. **Method-wrapper borrow (`e`)**: A `/p/` helper wraps a victim-stamped `*Object` and calls `o.Set(s)` — borrow rule #2 switches `m.Realm` to the victim for `Set`, allowing mutation through any `/p/` wrapper.
2. **Primitive-underlying interface receiver (`h`)**: A named primitive (`type Evil int`) implementing an interface lives in `tv.N` rather than `tv.V`, so `recv.GetFirstObject(m.Store)` returns `nil` and borrow rule #2 silently does not fire.
3. **Nil-pointer receiver (`i`)**: Calling a pointer-receiver method on a typed `nil` pointer (`PointerValue` with `Base == nil`) also makes `GetFirstObject` return `nil`, bypassing the borrow anchor when the method body does not dereference the receiver.
4. **Slice parameter (`k`)**: Same anchor gap as `h` when the interface method takes `[]*orig.Immutable` instead of a bare pointer.
5. **`any` parameter (`l`)**: Same anchor gap as `h` when the interface method takes `any` and type-asserts back to `*Immutable` (composite reachability checks do not walk into `any`).

### Why track these together
All five are live on the VM today while a sound realm-isolation model refuses them. Tracking them in one issue lets all five be added as VM regression tests alongside `#6495`.

*(Surfaced while validating realm-isolation soundness with [gnoprove](https://github.com/ltzmaxwell/gnoprove).)*
