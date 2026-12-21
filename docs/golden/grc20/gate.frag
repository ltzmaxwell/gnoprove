# golden: grc20
prove -verify -vacuity $Z3FLAG docs/golden/grc20/grc20.gno
provemsg -verify $Z3FLAG docs/golden/grc20/broken_transfer.gno 'res0 == null ==> amount >= 0 && old(bal(led.PrivateLedger_balances, from)) >= amount && bal(led.PrivateLedger_balances, from)'
provemsg -verify $Z3FLAG docs/golden/grc20/broken_mint.gno 'res0 == null ==> amount >= 0 && bal(led.PrivateLedger_balances, addr) == old(bal(led.PrivateLedger_balances, addr)) + amount'
provemsg -verify $Z3FLAG docs/golden/grc20/broken_transfer_reports_error.gno 'old(bal(led.PrivateLedger_balances, from)) >= amount ==> res0 == null'
provemsg -verify $Z3FLAG docs/golden/grc20/broken_transfer_from_moves.gno 'bal(led.PrivateLedger_balances, owner) == old(bal(led.PrivateLedger_balances, owner)) - amount'
provemsg -verify $Z3FLAG docs/golden/grc20/broken_transfer_from_spends.gno 'bal(led.PrivateLedger_allowances, allowanceKey(owner, spender)) == old(bal(led.PrivateLedger_allowances, allowanceKey(owner, spender))) - amount'
provemsg -verify $Z3FLAG docs/golden/grc20/broken_transfer_from_other_allowance.gno 'k != allowanceKey(owner, spender) ==> bal(led.PrivateLedger_allowances, k) == old(bal(led.PrivateLedger_allowances, k))'
provemsg -verify $Z3FLAG docs/golden/grc20/broken_transfer_from_other_balance.gno 'bal(led.PrivateLedger_balances, owner) == old(bal(led.PrivateLedger_balances, owner)) - amount'
provemsg -verify $Z3FLAG docs/golden/grc20/broken_transfer_from_frame.gno 'k != owner && k != to ==> bal(led.PrivateLedger_balances, k) == old('
provemsg -verify $Z3FLAG docs/golden/grc20/broken_panicking_transfer.gno '// nopanic: panic'
./gnoprove -recheck docs/golden/grc20/certificate.json -pkgpath gno.land/p/nt/grc20/v0 $Z3FLAG docs/golden/grc20/grc20.gno
# notproved_mint_always_error.gno verifies by design (see README: Not proved here)
# notproved_burn_always_error.gno verifies by design (see README: Not proved here)
