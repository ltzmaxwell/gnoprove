package vault

const maxInt64 = 9223372036854775807

// @ invariant Vault(v): v.balance >= 0 && v.totalDeposited >= v.balance
type Vault struct {
	balance        int64
	totalDeposited int64
}

// @ ensures result != nil && result.balance == 0 && result.totalDeposited == 0
func NewVault() *Vault {
	return &Vault{balance: 0, totalDeposited: 0}
}

// @ requires amount > 0
// @ ensures  result ==> v.balance == old(v.balance) + amount && v.totalDeposited == old(v.totalDeposited) + amount
// @ ensures  !result ==> v.balance == old(v.balance) && v.totalDeposited == old(v.totalDeposited)
func (v *Vault) Deposit(amount int64) bool {
	if v.balance > maxInt64-amount || v.totalDeposited > maxInt64-amount {
		return false
	}
	v.balance += amount
	v.totalDeposited += amount
	return true
}

// @ requires amount > 0
// @ ensures  result ==> old(v.balance) >= amount && v.balance == old(v.balance) - amount
// @ ensures  !result ==> v.balance == old(v.balance)
func (v *Vault) Withdraw(amount int64) bool {
	if amount > v.balance {
		return false
	}
	v.balance -= amount
	return true
}

// @ ensures result == v.balance && result >= 0
func (v *Vault) Balance() int64 {
	return v.balance
}
