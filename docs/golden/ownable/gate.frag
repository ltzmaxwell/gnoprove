# golden: ownable
prove -verify -vacuity $Z3FLAG docs/golden/ownable/ownable.gno
provemsg -verify $Z3FLAG docs/golden/ownable/broken_ownedby.gno 'res0 == (addr == o.Ownable_owner)'
provemsg -verify $Z3FLAG docs/golden/ownable/broken_constructor.gno 'res0.Ownable_owner == addr'
provemsg -verify $Z3FLAG docs/golden/ownable/broken_nil_owner.gno 'o == null ==> res0 == false'
provemsg -verify $Z3FLAG docs/golden/ownable/broken_always_panics.gno '// nopanic: panic'
provemsg -verify $Z3FLAG docs/golden/ownable/broken_assert_panics.gno '// nopanic: panic'
./gnoprove -recheck docs/golden/ownable/certificate.json -pkgpath gno.land/p/nt/ownable/v0 $Z3FLAG docs/golden/ownable/ownable.gno
