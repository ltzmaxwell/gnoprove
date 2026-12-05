package grant_vesting

import "testing"

func TestGrantVestingLifecycle(cur realm, t *testing.T) {
	totalGrant, claimed, startHeight, endHeight, ratePerBlock, revoked = 0, 0, 0, 0, 0, false

	InitGrant(cross(cur), 1000, 100, 200, 10)
	if got := Remaining(); got != 1000 {
		t.Fatalf("Remaining() = %d, want 1000", got)
	}
	if got := VestedAt(99); got != 0 {
		t.Fatalf("VestedAt(99) = %d, want 0", got)
	}
	if got := VestedAt(150); got != 500 {
		t.Fatalf("VestedAt(150) = %d, want 500", got)
	}

	// Claim at height 150 -> 500 unlocked
	if got := Claim(cross(cur), 150); got != 500 {
		t.Fatalf("Claim(150) = %d, want 500", got)
	}
	// Repeat claim at same height -> 0
	if got := Claim(cross(cur), 150); got != 0 {
		t.Fatalf("second Claim(150) = %d, want 0", got)
	}
	if got := Remaining(); got != 500 {
		t.Fatalf("Remaining() = %d, want 500", got)
	}

	// Revoke at height 170 -> 700 vested, 300 refunded to DAO, 200 still claimable
	if refund := Revoke(cross(cur), 170); refund != 300 {
		t.Fatalf("Revoke(170) = %d, want 300", refund)
	}
	if got := Remaining(); got != 200 {
		t.Fatalf("Remaining() after revoke = %d, want 200", got)
	}
	if got := Claim(cross(cur), 200); got != 200 {
		t.Fatalf("final Claim(200) = %d, want 200", got)
	}
	if got := Remaining(); got != 0 {
		t.Fatalf("final Remaining() = %d, want 0", got)
	}
}
