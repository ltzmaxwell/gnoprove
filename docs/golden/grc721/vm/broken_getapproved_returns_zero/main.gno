package main

// The driver is concatenated with the code under test (package line removed),
// so the same main() runs against grc721.gno and against the twin.
func main() {
	owner := address("g1owner")
	approved := address("g1approved")
	tok := &Token{ledger: &PrivateLedger{}}
	tok.ledger.owners.Set("t1", owner)
	tok.ledger.tokenApprovals.Set("t1", approved)

	got, err := tok.GetApproved("t1")
	if err != nil {
		println("GetApproved error:", err.Error())
		return
	}
	println("owner:", owner.String(), "stored approval:", approved.String(), "GetApproved:", got.String(), "is zero:", got == zeroAddress)
}
