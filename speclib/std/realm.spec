// What a realm frame is, taken from the VM rather than guessed:
// gnovm/pkg/gnolang/uverse.go declares `.grealm` as three fields --
// addr, pkgPath, prev -- and every method below reads them and nothing
// else. So each is a deterministic function of the frame, and a
// contract may name the caller.
//
// `IsCurrent` is a dynamic check, not a function of (addr, pkgPath): the
// VM decides it by pointer identity against the topmost crossing frame's
// Cur ("two distinct cross-calls into the same realm mint distinct
// .grealm HIVs"). In realm files the translator models it from the frame
// model (T120, gnoprove-realms.md §2): `r.IsCurrent()` is
// `frameOf(r) == top`, where `top` is the current crossing frame's id.
// This stub remains for non-realm files, where the frame model is not in
// scope: there `IsCurrent` stays a havoc, so a reentrancy guard built on
// it is not proved safe when it is not.
//
// `Previous()` panics at the chain root rather than returning nil. The
// contract below is silent about that, which allows more behaviour than
// the VM has, not less. In realm files the frame model reads the methods
// itself (T122, gnoprove-realms.md §2): `r.Previous()` is `framePrev(frameOf(r))`,
// `r.PkgPath()` is `frameRealmPath(r)`, `r.Address()` is `frameRealmAddr(r)` and
// `r.IsUser*()`/`r.IsCode()` are the `frameIsUser*`/`frameIsCode` predicates, so the
// assumptions here remain for non-realm files only.
//
// The fields are written once at minting -- `installCrossingCur` builds
// a fresh realm per crossing call rather than editing one -- with a
// single exception: entering `main(cur realm)` or `init(cur realm)`
// swaps the preprocess-time placeholder origin for the per-tx one in
// place (`hiv.Value = fresh`, op_call.go). That happens as the frame is
// pushed, before the body runs, so no body can see both sides of it.
// It is the only write found in gnovm/pkg/gnolang, and if a second one
// appears these three stop being functions of the frame.
//
// `Previous()`, and so `callerOf`, is the last realm crossed INTO, not the
// realm whose code makes the call: a proxy realm's code that does not cross
// runs under its caller's frame, and `Previous()` there names that caller.

assume pure func (r realm) Address() address

assume pure func (r realm) PkgPath() string

assume pure func (r realm) Previous() realm

// The classification methods. Three of them the VM computes exactly
// from pkgPath, so they are defined here rather than merely assumed;
// the other two parse the path for "/e/", which this model does not
// carry, so they are deterministic and nothing more.

assume pure func (r realm) IsCode() bool
  ensures result == (r.PkgPath() != "")

assume pure func (r realm) IsUserCall() bool
  ensures result == (r.PkgPath() == "")

assume pure func (r realm) IsUserRun() bool

assume pure func (r realm) IsUser() bool
  ensures result == (r.IsUserCall() || r.IsUserRun())

assume pure func (r realm) IsEphemeral() bool

assume pure func (r realm) Subpath() string

// The one that is not a function of the frame, declared here anyway
// so that a file using this module gets all of them from one place.
// In a realm file the translator never calls this stub: it models
// IsCurrent as frameOf(r) == top (gnoprove-realms.md §2, T120).
// Elsewhere there is no contract, so it stays a havoc: the model
// learns only that it returns a bool.
assume func (r realm) IsCurrent() bool

// The caller, under the name an authorization contract will want.
// `rlm.Previous().Address()` says the same thing and is what the code
// writes; this is so a contract can read like the property it states.
//
// Not `caller`: ownable's own body has a local of that name, Viper has
// one namespace per file, and the duplicate costs the whole file.
pure func callerOf(r realm) address { r.Previous().Address() }

// The realm-context builtins as pure functions: a spec cannot call
// unsafe.CurrentRealm(). Each is the frame expression the body's read gets
// (T199): frameCurrent(top), framePrev(top), frameRealmAddr(frameOrigin(top)).
pure func currentRealm() realm

pure func previousRealm() realm

pure func originCaller() address
