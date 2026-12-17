# golden: grc721
prove -verify -vacuity $Z3FLAG docs/golden/grc721/grc721.gno
provemsg -verify $Z3FLAG docs/golden/grc721/broken_getapproved_returns_zero.gno 'ensures (res1 == null ==> stored(tok.Token_ledger.PrivateLedger_owners, tid) != null && stored(tok.Token_ledger.PrivateLedger_tokenApprovals, tid) == boxN_address(res0))'
provemsg -verify $Z3FLAG docs/golden/grc721/broken_isapproved_swapped.gno 'ensures res0 == (stored(tok.Token_ledger.PrivateLedger_operatorApprovals, operatorKey(owner, operator)) == boxBool(true))'
provemsg -verify $Z3FLAG docs/golden/grc721/broken_getapproved_always_error.gno 'ensures (stored(tok.Token_ledger.PrivateLedger_owners, tid) != null && stored(tok.Token_ledger.PrivateLedger_tokenApprovals, tid) != null ==> res1 == null'
provemsg -verify $Z3FLAG docs/golden/grc721/broken_ownerof_panics.gno '// nopanic: panic'
./gnoprove -recheck docs/golden/grc721/certificate.json -pkgpath gno.land/p/nt/grc721/v0 $Z3FLAG docs/golden/grc721/grc721.gno
