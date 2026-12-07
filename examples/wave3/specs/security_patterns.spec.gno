package security_patterns

// @ use "sanitize/md"
// @ use "std/address"
// @ use "std/realm"

// @ ensures old(callerOf(cur) == admin) && message == next && admin == old(admin)
func SetMessage(cur realm, next string)

// @ ensures old(callerOf(cur) == admin) && next.IsValid() && admin == next && message == old(message)
func TransferAdmin(cur realm, next address)

// @ ensures result == admin
func Admin() address

// @ ensures result == message
func Message() string

// @ ensures len(result) > 0
func Render(path string) string

// @ ensures callerOf(cur) == admin && admin == old(admin) && message == old(message)
func assertAdmin(cur realm)
