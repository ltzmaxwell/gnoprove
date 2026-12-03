package vault

// @ invariant Vault(v): v.balance >= 0 && v.totalDeposited >= v.balance
type Vault struct {
	balance        int64
	totalDeposited int64
}

// @ requires amount > 0
// @ ensures  result ==> v.balance == old(v.balance) + amount && v.totalDeposited == old(v.totalDeposited) + amount
func (v *Vault) Deposit(amount int64) bool {
	// BUG: missing 64-bit signed overflow check before addition.
	v.balance += amount
	v.totalDeposited += amount
	return true
}
