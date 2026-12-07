package subtests

// @ use "std/chain"

// @ ensures true
func GetCurrentRealm(cur realm) runtime.Realm

// @ ensures true
func GetPreviousRealm(cur realm) runtime.Realm

// @ ensures true
func Exec(fn func())

// @ ensures true
func CallAssertOriginCall(cur realm)

// @ ensures true
func CallIsOriginCall(cur realm) bool

// @ ensures len(result) >= 0
func BankerOriginSend(cur realm) string
