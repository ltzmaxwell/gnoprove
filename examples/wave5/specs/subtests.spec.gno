package subtests

// @ ensures true
func GetCurrentRealm() runtime.Realm

// @ ensures true
func GetPreviousRealm() runtime.Realm

// @ ensures true
func Exec(fn func())
