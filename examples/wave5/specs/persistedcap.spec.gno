package persistedcap

// @ ensures true
func init()

// @ ensures result == counter
func GetCounter() func() int
