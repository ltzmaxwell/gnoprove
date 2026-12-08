package namereg

// @ use "chain/origsend"
// @ use "fifo/strlist"
// @ use "gov/proposal"
// @ use "realmpath/parse"
// @ use "regexp/match"
// @ use "std/chain"
// @ use "std/realm"
// @ use "std/strings"
// @ use "txlink/call"
// @ use "users/resolve"

// @ requires readsAll(reservedNames, 1/2)
// @ ensures  readsAll(reservedNames, 1/2)
func init()

// @ requires readsAll(preRegisteredUsers, 1/2)
// @ ensures  true
func init_3(cur realm)

// @ ensures paused == newPausedValue && registerPrice == old(registerPrice)
func setPaused(cur realm, newPausedValue bool)

// @ ensures true
func updateUsername(cur realm, userData *susers.UserData, newName string) error

// @ ensures true
func deleteUserdata(cur realm, userData *susers.UserData) error

// @ ensures registerPrice == newPrice && paused == old(paused)
func setRegisterPrice(cur realm, newPrice int64)

// @ ensures true
func NewSetPausedExecutor(cur realm, newPausedValue bool) dao.ProposalRequest

// @ ensures true
func ProposeNewName(cur realm, addr address, newName string) dao.ProposalRequest

// @ ensures true
func ProposeDeleteUser(cur realm, addr address, reason string) dao.ProposalRequest

// @ ensures newPrice >= MinRegisterPrice
func ProposeNewRegisterPrice(cur realm, newPrice int64) dao.ProposalRequest

// @ ensures paused == old(paused) && registerPrice == old(registerPrice)
func IsReserved(stem string) bool

// @ requires reNym != nil && readsAll(reservedPrefixes, 1/2)
// @ ensures  readsAll(reservedPrefixes, 1/2)
func ValidateNymFormat(username string) error

// @ ensures result == paused
func IsPaused() bool

// @ ensures len(result) >= 0
func Canonicalize(s string) string

// @ ensures true
func errInvalidPayment() error

// @ requires latestUsers != nil && reads(StrList(latestUsers), 1/2)
// @ ensures  reads(StrList(latestUsers), 1/2) && len(result) >= 0
func Render(path string) string

// @ requires latestUsers != nil && reads(StrList(latestUsers), 1/2)
// @ ensures  reads(StrList(latestUsers), 1/2) && len(result) >= 0
func renderHomePage() string

// @ ensures len(result) >= 0
func renderIntroParagraph() string

// @ ensures result != nil ==> acc(result.addr, wildcard) && acc(result.username, wildcard) && acc(result.deleted, wildcard)
func resolveUser(path string) (*susers.UserData, bool, bool)

// @ ensures len(result) >= 0
func renderUserPage(path string) string

// @ requires latestUsers != nil && reads(StrList(latestUsers), 1/2)
// @ ensures  reads(StrList(latestUsers), 1/2) && len(result) >= 0
func RenderLatestUsersWidget(num int) string {
	// @ invariant ownsAll(entries) && len(entries) >= 1 && len(entries) <= cap(entries)
	// @ invariant for each k, x in entries: len(x.(string)) >= 0
	// @ invariant 0 <= num && num <= len(entries) && len(entries) - num - 1 <= i && i < len(entries)
	for {
	}
}

// @ requires reNym != nil && readsAll(reservedPrefixes, 1/2) && latestUsers != nil && owns(StrList(latestUsers))
// @ ensures  readsAll(reservedPrefixes, 1/2) && owns(StrList(latestUsers))
func Register(cur realm, username string)
