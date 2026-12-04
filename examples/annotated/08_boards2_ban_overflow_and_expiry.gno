// Excerpt from gno.land/r/gnoland/boards2/v0/public_ban.gno (Ban & IsBanned).
//
// Bugs:
//  1. Ban (line 36): `time.Minute * 60 * time.Duration(hours)` overflows signed
//     int64 (time.Duration) when hours >= 2_562_048, wrapping negative and
//     setting `until` in the past so the banned user is immediately unblocked.
//  2. IsBanned (lines 89-92): returns `found && banned.Has(user.String())`
//     without checking `time.Now().Before(until)`, so expired bans report
//     IsBanned == true forever until manually unbanned.
//
// Run:
//   gnoprove -check-overflow -verify -vacuity examples/annotated/08_boards2_ban_overflow_and_expiry.gno
package boards2_showcase

const (
	hourNs      = int64(3600000000000) // time.Minute * 60
	maxBanHours = uint(2562047)        // floor(MaxInt64 / 3.6e12)
)

// BanDurationBuggy models `time.Minute * 60 * time.Duration(hours)` with
// unbounded `hours > 0`. Under -check-overflow, Silicon flags the int64 multiply.
// @ requires hours > 0
func BanDurationBuggy(hours uint) int64 {
	return hourNs * int64(hours)
}

// BanDurationFixed bounds `hours <= maxBanHours` so the duration never overflows.
// @ requires hours > 0 && hours <= maxBanHours
// @ ensures  result > 0
func BanDurationFixed(hours uint) int64 {
	return hourNs * int64(hours)
}

// IsBannedBuggy models `found && banned.Has(user)` ignoring expiry `until`.
// Fails `now >= until ==> !result` when a stored ban has expired.
// @ ensures now >= until ==> !result
func IsBannedBuggy(hasEntry bool, now, until int64) bool {
	return hasEntry
}

// IsBannedFixed checks `now < until` (matching assertUserIsNotBanned).
// @ ensures now >= until ==> !result
func IsBannedFixed(hasEntry bool, now, until int64) bool {
	return hasEntry && now < until
}
