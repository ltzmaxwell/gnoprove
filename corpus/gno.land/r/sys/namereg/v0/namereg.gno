package namereg

// @ use "std/realm"

import (
	"chain"
	"chain/runtime"
	"chain/runtime/unsafe"
	"errors"
	"regexp"
	"strings"

	"gno.land/p/moul/fifo/v0"
	"gno.land/p/nt/ufmt/v0"
	susers "gno.land/r/sys/users"
)

// Verbatim from gno.land/r/sys/namereg/v0 (users.gno, admin.gno, api.gno,
// errors.gno, canonical.gno, blacklist.gno, init.gno) but for `// @` lines.
// Proved: a name is registered only by a direct user call while unpaused.
// Left out: render.gno, preregister.gno (its own excerpt beside this one),
// and admin.gno's four GovDAO proposal builders: each hands dao an executor
// literal, and with one escaped every imported call may re-enter, after
// which the model forgets reservedPrefixes mid-loop (ValidateNymFormat).

// MinRegisterPrice is the lowest price (in ugnot) that
// ProposeNewRegisterPrice will accept. Set to 0 — registration is free
// by default; governance can raise the price via ProposeNewRegisterPrice
// without a floor.
const MinRegisterPrice = int64(0)

var (
	registerPrice = int64(0)      // free by default; governance can raise via ProposeNewRegisterPrice
	latestUsers   = fifo.New(100) // Save the latest 100 users for rendering purposes
)

// Register registers a new username for the caller.
//
// Valid usernames match `nym-[a-z]{5,13}\d{3}`:
//   - literal `nym-` prefix (4 chars)
//   - 5-13 lowercase letters (the alpha stem)
//   - exactly 3 trailing decimal digits
//
// Total length 12-20 chars. The alpha stem additionally must NOT start
// with `gno`/`gi`/`gl` and must not match a reserved role name (with
// implicit `s`-suffix expansion). See ValidateNymFormat for the
// format/blacklist check.
//
// Canonical-collision detection is enforced atomically by
// susers.RegisterUser via the unified canonical store in r/sys/users
// (decision: per Option B, every controller participates in the same
// canonical-form lookup keyed by full canonical name).
//
// Only direct EOA (maketx call) invocations are supported.
// @ requires ownsAll(reservedPrefixes) && len(reservedPrefixes) <= cap(reservedPrefixes)
// @ ensures  ownsAll(reservedPrefixes) && len(reservedPrefixes) <= cap(reservedPrefixes)
// @ ensures  cur.Previous().IsUserCall() && !old(paused)
func Register(cur realm, username string) {
	// Anti-squatting payment check, two paired guards:
	//
	//   (a) PreviousRealm must be a pure EOA (IsUserCall: pkgPath == "").
	//       This excludes intermediate code realms AND user-run ephemeral
	//       realms ("maketx run" scripts). Both can attach -send to the
	//       tx but spend the coins on something other than forwarding to
	//       this realm, leaving OriginSend() describing a phantom payment.
	//       IsUserCall is the only PreviousRealm shape where the tx-send
	//       envelope is guaranteed to have landed at this realm's address.
	//
	//   (b) OriginSend amount must exactly equal registerPrice. Verifies
	//       the tx actually attached the expected amount.
	//
	// Both checks MUST run together. Removing (a) alone makes (b) meaningless
	// because OriginSend() describes tx intent, not realm receipt.
	if !cur.Previous().IsUserCall() {
		panic(ErrNonUserCall)
	}

	if paused {
		panic(ErrPaused)
	}

	if unsafe.OriginSend().AmountOf("ugnot") != registerPrice {
		panic(errInvalidPayment())
	}

	// Format + prefix + reserved-name check. ValidateNymFormat returns
	// one of ErrInvalidFormat, ErrReservedPrefix, ErrBlacklisted.
	if err := ValidateNymFormat(username); err != nil {
		panic(err)
	}

	// Delegate the canonical-collision check + nameStore write atomically
	// to r/sys/users. Returns susers.ErrCanonicalCollision if the
	// canonical form clashes with an existing registration in any
	// controller.
	registrant := cur.Previous().Address()
	if err := susers.RegisterUser(cross(cur), username, registrant); err != nil {
		panic(err)
	}

	latestUsers.Append(username)
	chain.Emit("Registration", "address", registrant.String(), "name", username)
}

var paused = false // XXX: replace with p/moul/authz

//----------------------------------------
// Privileged mutators.

// @ ensures paused == newPausedValue
func setPaused(cur realm, newPausedValue bool) {
	paused = newPausedValue
}

func updateUsername(cur realm, userData *susers.UserData, newName string) error {
	// UpdateName must be called from this realm.
	return userData.UpdateName(0, cur, newName)
}

func deleteUserdata(cur realm, userData *susers.UserData) error {
	// Delete must be called from this realm.
	return userData.Delete(0, cur)
}

// @ ensures registerPrice == newPrice
func setRegisterPrice(cur realm, newPrice int64) {
	registerPrice = newPrice
}

// Open Nym Tier username format. Anchored.
//   - literal `nym-` prefix (4 chars)
//   - 5-13 lowercase ASCII letters (the alpha stem)
//   - exactly 3 trailing decimal digits
//
// Total length 12-20 chars. Distinct by length from `g1...` addresses
// which are always 40 chars.
const reNymFormat = `^nym-[a-z]{5,13}\d{3}$`

var reNym = regexp.MustCompile(reNymFormat)

// Reserved alpha-stem prefixes. Names whose stem starts with one of
// these are rejected at format-validation time with ErrReservedPrefix
// (clearer than ErrCanonicalCollision after the fact).
//
// `gi` is intentionally NOT listed: in most rendering targets `i` is
// visually distinct enough from `1`/`l` that legitimate `gi*` names
// (giggles, gimbal, gift, etc.) should remain registerable. Phishing
// protection for the visual class is still enforced by canonical-
// collision detection in r/sys/users — once any `gi*` or `gl*` name
// is registered, all variants under the {l,i,1}→i canonicalization
// collide.
//
// `gl` and `g1` remain listed because they're more visually
// confusable with the bech32 address prefix `g1`. `g1` itself is
// unreachable through the alpha-only stem regex; defense-in-depth
// for any future regex relaxation.
var reservedPrefixes = []string{"gl", "g1", "gno", "atom", "atone", "photon", "cosmos"}

// Exported error sentinels returned by ValidateNymFormat. Use
// errors.Is or direct equality; do not string-match.
//
// ErrReservedPrefix's message is built from reservedPrefixes at package
// init time so the surfaced list never drifts from the actual policy.
//
// Canonical-collision detection moved to r/sys/users in Option B.
// Consumers that previously caught namereg.ErrCanonicalCollision
// should switch to susers.ErrCanonicalCollision.
var (
	ErrInvalidFormat  = errors.New("namereg: name must match nym-[a-z]{5,13}\\d{3}")
	ErrReservedPrefix = errors.New("namereg: stem starts with a reserved prefix (" + strings.Join(reservedPrefixes, "/") + ")")
	ErrBlacklisted    = errors.New("namereg: stem matches a reserved role name")
)

// IsReserved reports whether the given alpha stem matches a reserved
// role name (with implicit `s`-suffix expansion). The check is
// canonicalized — so `vital1k`-style l-substituted variants of a
// reserved name are also caught. O(1) backed by `reservedSet` built
// in init().
func IsReserved(stem string) bool {
	_, found := reservedSet[Canonicalize(stem)]
	return found
}

// ValidateNymFormat checks the regex, prefix-exclusion, and reserved-
// name rules in that order. Returns one of the exported sentinel
// errors per failure mode, or nil on success.
//
// Does NOT run the canonical-collision check — that lives in r/sys/users
// (susers.IsCanonicalTaken or, atomically with the write, inside
// susers.RegisterUser).
// @ requires ownsAll(reservedPrefixes) && len(reservedPrefixes) <= cap(reservedPrefixes)
// @ ensures  ownsAll(reservedPrefixes) && len(reservedPrefixes) <= cap(reservedPrefixes)
func ValidateNymFormat(username string) error {
	if !reNym.MatchString(username) {
		return ErrInvalidFormat
	}

	// Stem is everything between `nym-` (4 chars) and the trailing
	// 3 digits. Regex guarantees 5..13 alpha chars in this slice.
	stem := username[4 : len(username)-3]

	// @ invariant ownsAll(reservedPrefixes) && len(reservedPrefixes) <= cap(reservedPrefixes)
	for _, p := range reservedPrefixes {
		if strings.HasPrefix(stem, p) {
			return ErrReservedPrefix
		}
	}

	if IsReserved(stem) {
		return ErrBlacklisted
	}

	return nil
}

// IsPaused exposes the realm's pause flag for cross-controller
// coordination.
// @ ensures result == paused
func IsPaused() bool {
	return paused
}

var (
	ErrNonUserCall     = errors.New("r/gnoland/users: non-user call")
	ErrPaused          = errors.New("r/gnoland/users: paused")
	ErrInvalidUsername = errors.New("r/gnoland/users: invalid username")

	// ErrInvalidPayment is the sentinel for "OriginSend amount didn't
	// match registerPrice." It deliberately omits the price from its
	// message — the price is read at panic time via errInvalidPayment()
	// below, so users see the CURRENT price even after governance has
	// changed it. Tests that match against this error use it as a
	// substring check via uassert.AbortsWithMessage. (audit finding #13)
	ErrInvalidPayment = errors.New("r/gnoland/users: invalid payment amount")
)

// errInvalidPayment returns the panic value for an OriginSend mismatch.
// Constructed lazily so the formatted price reflects the current value
// of registerPrice rather than the value frozen at package init time.
// Replaces the old `ErrInvalidPayment = ufmt.Errorf(...)` package var
// (audit finding #13) which captured registerPrice once and silently
// drifted out of date after every ProposeNewRegisterPrice execution.
func errInvalidPayment() error {
	return ufmt.Errorf("%s: must send exactly %d ugnot",
		ErrInvalidPayment.Error(), registerPrice)
}

// reservedSet is the runtime O(1) lookup for the role-name blacklist.
// Built in init() from reservedNames in blacklist.gno: each source
// entry contributes BOTH `Canonicalize(n)` and `Canonicalize(n+"s")`
// as keys, implementing the "implicit `s` suffix" rule documented on
// reservedNames.
//
// Why canonicalize the blacklist itself: validation canonicalizes the
// candidate stem before checking, so the comparison set must also be
// in canonical form. Otherwise a candidate like "vital1k" would
// canonicalize to "vitaiik" but the blacklist would contain only
// "vitalik" — the comparison would miss the match. Keeping both sides
// in canonical form makes the lookup exact.
//
// The blacklist remains namereg/v0-local because it is policy specific
// to the Open Nym Tier. Other controllers may have entirely different
// reserved-name policies, or none at all.
var reservedSet map[string]struct{}

// @ requires ownsAll(reservedNames) && len(reservedNames) <= cap(reservedNames)
// @ ensures  ownsAll(reservedNames) && len(reservedNames) <= cap(reservedNames)
func init() {
	reservedSet = make(map[string]struct{}, len(reservedNames)*2)
	// @ invariant ownsAll(reservedNames) && len(reservedNames) <= cap(reservedNames)
	for _, n := range reservedNames {
		reservedSet[Canonicalize(n)] = struct{}{}
		reservedSet[Canonicalize(n+"s")] = struct{}{}
	}
}

// Canonicalize is a delegating shim to r/sys/users.Canonicalize.
//
// HISTORY: namereg/v0 used to host its own per-stem canonical store and
// its own Canonicalize (l→i only). Option B unified the canonical lookup
// into r/sys/users keyed by full canonical name with broader
// substitutions ({l,i,1}→i, {0,o}→o, {-,.,_} stripped). This shim
// preserves the call-site name for local consumers (blacklist init,
// IsReserved) and any external consumer that imported the function
// from namereg/v0 before Option B.
//
// New code should call susers.Canonicalize directly.
func Canonicalize(s string) string {
	return susers.Canonicalize(s)
}

// reservedNames lists role/system identifiers that must never be allocated
// as a registered name. The intent is to prevent Open Nym Tier
// auto-registrations like "nym-admin000" from impersonating system roles.
//
// Sources merged here:
//   - Common role names already covered by Handshake's valid.json (the 90k
//     curated trademark/gTLD-application list) — admin, help, support, etc.
//   - Common role names NOT covered by Handshake — administrator, root,
//     sysadmin, owner, staff, api, etc.
//   - RFC 2606 / RFC 6761 reserved labels — example, invalid, localhost,
//     local, test.
//
// Plural rule: every entry below is ALSO reserved with the literal "s"
// suffix appended. So "doc" reserves both "doc" and "docs"; "setting"
// reserves both "setting" and "settings"; "new" covers "news", and so on.
// Entries are stored in the singular here and the validator appends "s"
// at check time. This halves list maintenance and avoids the temptation
// to add `name+"s"` after every singular entry.
//
// Note on length: the Open Nym Tier regex restricts the [a-z]{5,13}
// middle to 5–13 chars, so entries shorter than 5 (mod, api, bot, god,
// gno, ...) and longer than 13 (administrator, jesuschrist,
// newtendermint, ...) cannot appear in Register() even without this list.
// They are kept anyway because:
//
//	(a) cross-reference value — a single canonical list is easier to audit
//	    than two scope-specific lists with overlapping intent; and
//	(b) future controllers (e.g. a hypothetical DAO-allocated path) can
//	    opt in to the same blacklist by querying IsReserved, providing
//	    defense-in-depth across the registration ecosystem.
//
// IMPORTANT: this list is NOT consulted by `ProposeNewName` — governance
// renames are gated by GovDAO vote alone, not by this blacklist. Voters
// reviewing a rename proposal are responsible for catching collisions
// with reserved names.
//
// Sortedness: entries must be sorted lexicographically (Go's < on strings,
// which is byte-wise ASCII). TestReservedNamesSorted enforces this.
var reservedNames = []string{
	"about",
	"abuse",
	"account",
	"admin",
	"administrator",
	"aib",
	"aibinc",
	"allinbits",
	"allinbitsinc",
	"anonymous",
	"api",
	"atom",
	"atomone",
	"atomonehub",
	"atone",
	"atonehub",
	"bitcoin",
	"blockchain",
	"blog",
	"bot",
	"chain",
	"coin",
	"community",
	"contact",
	"cosmos",
	"cosmoshub",
	"crypto",
	"daemon",
	"dashboard",
	"default",
	"demo",
	"doc",
	"domain",
	"email",
	"ether",
	"ethereum",
	"everyone",
	"example",
	"gno",
	"gnoland",
	"gnolang",
	"gnome",
	"gnot",
	"gnoworld",
	"god",
	"gov",
	"govdao",
	"governance",
	"guest",
	"help",
	"home",
	"host",
	"info",
	"invalid",
	"jaekwon",
	"jesus",
	"jesuschrist",
	"local",
	"localhost",
	"login",
	"mail",
	"mod",
	"moderator",
	"new",
	"newtendermint",
	"newtendermintllc",
	"nt",
	"ntllc",
	"null",
	"owner",
	"photon",
	"profile",
	"register",
	"registry",
	"resolution",
	"resolve",
	"resolver",
	"root",
	"security",
	"service",
	"setting",
	"shop",
	"signup",
	"staff",
	"store",
	"support",
	"sys",
	"sysadmin",
	"system",
	"team",
	"tendermint",
	"test",
	"user",
}

func init(cur realm) {
	if runtime.ChainHeight() == 0 {
		susers.AddControllerAtGenesis(cross(cur), chain.PackageAddress("gno.land/r/sys/namereg/v0"))
	}
}
