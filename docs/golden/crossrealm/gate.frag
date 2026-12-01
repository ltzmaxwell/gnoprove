# golden: crossrealm
prove -verify -vacuity $Z3FLAG docs/golden/crossrealm/crossrealm.gno
provemsg -verify $Z3FLAG docs/golden/crossrealm/broken_count_panic/crossrealm.gno '// nopanic: panic'
provemsg -verify $Z3FLAG docs/golden/crossrealm/broken_deposit_panic/crossrealm.gno '// nopanic: panic'
acquire
./gnoprove -recheck docs/golden/crossrealm/certificate.json $Z3FLAG docs/golden/crossrealm/crossrealm.gno
release
realms docs/golden/crossrealm
realms docs/golden/crossrealm/a_alone
realms docs/golden/crossrealm/broken_write Pay 'Assertion rlm(tmp3) == 1 might not hold.'
realms docs/golden/crossrealm/broken_invariant Deposit 'Assertion globals().glob_total >= 0 might not hold.'
realms docs/golden/crossrealm/broken_no_check Deposit 'Assertion globals().glob_total >= 0 might not hold.'
realms docs/golden/crossrealm/broken_other_caller Deposit 'Assertion globals().glob_total >= 0 might not hold.'
realms docs/golden/crossrealm/notproved_other_caller_in_pair_run Deposit 'Postcondition of Deposit might not hold. Assertion globals().glob_total >= 0 might not hold.'
