package main

// The driver is concatenated with the code under test (package line removed),
// so the same main() runs against grc721.gno and against the twin.
func main() {
	owner := address("g1owner")
	tok := &Token{ledger: &PrivateLedger{}}
	tok.ledger.owners.Set("t1", owner)

	got, err := tok.OwnerOf("t1")
	println("OwnerOf returned:", got.String(), "error is nil:", err == nil)
}
