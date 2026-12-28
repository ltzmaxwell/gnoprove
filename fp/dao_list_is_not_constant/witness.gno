package dlnc

import "gno.land/r/gov/dao"

// @ use "gov/dao"

// @ ensures result
func Same(f func()) bool {
	a := dao.InAllowedDAOs("gno.land/r/x/user")
	f()
	return dao.InAllowedDAOs("gno.land/r/x/user") == a
}
