package main

// The driver is concatenated with the code under test (package line removed),
// so the same main() runs against grc721.gno and against the twin.
func main() {
	owner := address("g1owner")
	operator := address("g1operator")
	tok := &Token{ledger: &PrivateLedger{}}
	tok.ledger.operatorApprovals.Set(operatorKey(owner, operator), true)

	println("stored key:", operatorKey(owner, operator),
		"IsApprovedForAll(owner, operator):", tok.IsApprovedForAll(owner, operator))
}
