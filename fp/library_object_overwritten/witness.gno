// PKGPATH: gno.land/r/x/loo170
package loo170

import "regexp"

// @ use "regexp/match"

// @ invariant held == nil || held.String() == "a"
var held *regexp.Regexp

func Reg(cur realm, t *regexp.Regexp) {
	if t == nil || t.String() != "a" {
		panic("no")
	}
	held = t
}

// @ ensures result == "" || result == "a"
func Pattern() string {
	if held == nil {
		return ""
	}
	return held.String()
}
