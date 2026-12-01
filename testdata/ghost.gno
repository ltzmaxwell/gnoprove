package ghost

// A specification written in Gno: field names are the Gno ones, nil is nil,
// and `==>` means implication. Nothing here names the Viper encoding.

type Account struct {
	owner   string
	balance int
}

// @ requires acc(a.balance)
// @ requires -9223372036854775808 <= a.balance + amount && a.balance + amount <= 9223372036854775807
// @ ensures  acc(a.balance) && a.balance == old(a.balance) + amount
func (a *Account) Deposit(amount int) {
	a.balance = a.balance + amount
}

// @ requires acc(a.balance, 1/2)
// @ ensures  acc(a.balance, 1/2) && res == a.balance
func (a *Account) Balance() (res int) {
	res = a.balance
	return
}

// Two deposits compose, which is the whole point of writing the contract.
// @ requires acc(a.balance) && a.balance <= 9223372036854775807 - 30
// @ ensures  acc(a.balance) && a.balance == old(a.balance) + 30
func Twice(a *Account) {
	a.Deposit(10)
	a.Deposit(20)
}

// Implication, and a field read guarded by nil.
// @ requires a != nil ==> acc(a.balance, 1/2)
// @ ensures  a == nil ==> res == 0
// @ ensures  a != nil ==> acc(a.balance, 1/2) && res == a.balance
func SafeBalance(a *Account) (res int) {
	if a == nil {
		return 0
	}
	return a.balance
}

// The frame property, written in Gno: setting one slot leaves every other
// slot exactly as it was. This is the shape no test can establish, because
// it quantifies over all the indices you did not think to check.
// @ requires 0 <= i && i < 4
// @ ensures  res[i] == v
// @ ensures  forall j int :: {res[j]} 0 <= j && j < 4 && j != i ==> res[j] == a[j]
func Store(a [4]int, i int, v int) (res [4]int) {
	res = a
	res[i] = v
	return
}

// A bound: every slot of the result is at least its old value.
// @ requires forall j int :: {a[j]} 0 <= j && j < 4 ==> a[j] >= 0
// @ ensures  forall j int :: {res[j]} 0 <= j && j < 4 ==> res[j] >= 0
func Bump(a [4]int) (res [4]int) {
	res = a
	return
}

// Slices in the ghost language: acc(s) is the header, acc(s[k]) is one
// element, and s[k] reads it. No aloc, no slice_arr.
// @ requires acc(s, 1/2) && len(s) >= 2
// @ requires forall k int :: 0 <= k && k < len(s) ==> acc(s[k], 1/2)
// @ requires -9223372036854775808 <= s[0] + s[1] && s[0] + s[1] <= 9223372036854775807
// @ ensures  acc(s, 1/2) && len(s) >= 2
// @ ensures  forall k int :: 0 <= k && k < len(s) ==> acc(s[k], 1/2)
// @ ensures  res == s[0] + s[1]
func FirstTwo(s []int) (res int) {
	res = s[0] + s[1]
	return
}

// The frame over a slice, through the view: the contents are a value, so
// view(s)[k] may appear in a trigger where s[k] may not.
// @ requires acc(s) && 0 <= i && i < len(s)
// @ requires forall k int :: 0 <= k && k < len(s) ==> acc(s[k])
// @ ensures  acc(s) && 0 <= i && i < len(s)
// @ ensures  forall k int :: 0 <= k && k < len(s) ==> acc(s[k])
// @ ensures  s[i] == v
// @ ensures  len(view(s)) == len(old(view(s)))
// @ ensures  forall k int :: {view(s)[k]} 0 <= k && k < len(view(s)) && k != i ==>
// @ view(s)[k] == old(view(s))[k]
func Put(s []int, i int, v int) {
	s[i] = v
}
