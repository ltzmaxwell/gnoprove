// PKGPATH: gno.land/r/demo/oth
package oth

import "gno.land/p/demo/num"

var D *num.D

func Reg(cur realm, d *num.D) { D = d }

func Get() *num.D { return D }
