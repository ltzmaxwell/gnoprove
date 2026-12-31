package selfany

// Get is handed a pointer to an any. When that any holds the pointer itself,
// the VM follows it without end and its process dies, so that it does not is
// printed as a premise.
//
// @ nopanic
// @ requires p != nil && reads(*p)
func Get(p *any) any { return *p }
