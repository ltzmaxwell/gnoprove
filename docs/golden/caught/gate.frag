# golden: caught
prove -verify -vacuity $Z3FLAG docs/golden/caught/caught.gno
provemsg -verify -counterexample $Z3FLAG docs/golden/caught/broken_double_release.gno 'ensures globals().glob_deposits != null && globals().glob_held == sum(globals().glob_deposits)'
provemsg -verify -counterexample $Z3FLAG docs/golden/caught/broken_refund_amount.gno 'ensures globals().glob_deposits != null && globals().glob_held == sum(globals().glob_deposits)'
provemsg -verify -counterexample $Z3FLAG docs/golden/caught/broken_no_amount_check.gno 'tmp1 := avl_Tree_Set_g(globals().glob_deposits, id, boxN_int64(wrapI64((prev + amount))))'
provemsg -verify -counterexample $Z3FLAG docs/golden/caught/broken_panic_deposit.gno '// nopanic: panic'
./gnoprove -recheck docs/golden/caught/certificate.json -pkgpath gno.land/r/gnoprove/golden/caught $Z3FLAG docs/golden/caught/caught.gno
