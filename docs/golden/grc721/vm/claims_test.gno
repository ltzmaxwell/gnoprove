package grc721

import "testing"

var (
	alice = address("g1alice")
	bob   = address("g1bob")
	carol = address("g1carol")
)

func ledgerWith() *Token {
	return &Token{ledger: &PrivateLedger{}}
}

func TestOwnerOfReturnsStoredOwner(t *testing.T) {
	tok := ledgerWith()
	tok.ledger.owners.Set("t1", alice)
	got, err := tok.OwnerOf("t1")
	if err != nil {
		t.Fatalf("OwnerOf error: %s", err.Error())
	}
	if got != alice {
		t.Fatalf("OwnerOf returned %s, want %s", got.String(), alice.String())
	}
}

func TestOwnerOfMissingTokenErrors(t *testing.T) {
	tok := ledgerWith()
	got, err := tok.OwnerOf("nope")
	if err != ErrInvalidTokenId {
		t.Fatalf("OwnerOf(missing) error = %v, want ErrInvalidTokenId", err)
	}
	if got != zeroAddress {
		t.Fatalf("OwnerOf(missing) returned %s, want the zero address", got.String())
	}
}

func TestGetApprovedReturnsStoredApproval(t *testing.T) {
	tok := ledgerWith()
	tok.ledger.owners.Set("t1", alice)
	tok.ledger.tokenApprovals.Set("t1", bob)
	got, err := tok.GetApproved("t1")
	if err != nil {
		t.Fatalf("GetApproved error: %s", err.Error())
	}
	if got != bob {
		t.Fatalf("GetApproved returned %s, want %s", got.String(), bob.String())
	}
}

func TestGetApprovedUnapprovedTokenErrors(t *testing.T) {
	tok := ledgerWith()
	tok.ledger.owners.Set("t1", alice)
	got, err := tok.GetApproved("t1")
	if err != ErrTokenIdNotApproved {
		t.Fatalf("GetApproved(unapproved) = %s, %v; want ErrTokenIdNotApproved", got.String(), err)
	}
}

func TestGetApprovedMissingTokenErrors(t *testing.T) {
	tok := ledgerWith()
	got, err := tok.GetApproved("nope")
	if err != ErrInvalidTokenId {
		t.Fatalf("GetApproved(missing) = %s, %v; want ErrInvalidTokenId", got.String(), err)
	}
}

func TestIsApprovedForAllReadsStoredKey(t *testing.T) {
	tok := ledgerWith()
	tok.ledger.operatorApprovals.Set(operatorKey(alice, bob), true)
	if !tok.IsApprovedForAll(alice, bob) {
		t.Fatalf("IsApprovedForAll(alice, bob) false, stored key is alice:bob")
	}
	if tok.IsApprovedForAll(bob, alice) {
		t.Fatalf("IsApprovedForAll(bob, alice) true, but only alice:bob is stored")
	}
}

func TestReadsChangeNothing(t *testing.T) {
	tok := ledgerWith()
	tok.ledger.owners.Set("t1", alice)
	tok.ledger.tokenApprovals.Set("t1", bob)
	tok.ledger.operatorApprovals.Set(operatorKey(alice, carol), true)
	before := tok.ledger.owners.Size() + tok.ledger.tokenApprovals.Size() + tok.ledger.operatorApprovals.Size()
	_, _ = tok.OwnerOf("t1")
	_, _ = tok.GetApproved("t1")
	_ = tok.IsApprovedForAll(alice, carol)
	after := tok.ledger.owners.Size() + tok.ledger.tokenApprovals.Size() + tok.ledger.operatorApprovals.Size()
	if before != after {
		t.Fatalf("a read changed the ledger: %d entries before, %d after", before, after)
	}
	got, err := tok.OwnerOf("t1")
	if err != nil || got != alice {
		t.Fatalf("OwnerOf after reads changed: %s, %v", got.String(), err)
	}
}

func TestSwappedOperatorsDiffer(t *testing.T) {
	tok := ledgerWith()
	tok.ledger.operatorApprovals.Set(operatorKey(alice, bob), true)
	if !tok.IsApprovedForAll(alice, bob) {
		t.Fatalf("good direction is false")
	}
	if tok.IsApprovedForAll(bob, alice) {
		t.Fatalf("swapped direction is true; a getter must not swap its arguments")
	}
}

// A stored owner that fails IsValid is returned without a validity check.
func TestOwnerOfInvalidAddressIsReturned(t *testing.T) {
	tok := ledgerWith()
	bad := address("g1notvalid")
	if bad.IsValid() {
		t.Fatalf("test address %q is valid", bad.String())
	}
	tok.ledger.owners.Set("t1", bad)
	got, err := tok.OwnerOf("t1")
	if err != nil {
		t.Fatalf("OwnerOf error: %s", err.Error())
	}
	if got.String() != bad.String() {
		t.Fatalf("OwnerOf returned %s, want the stored %s", got.String(), bad.String())
	}
}
