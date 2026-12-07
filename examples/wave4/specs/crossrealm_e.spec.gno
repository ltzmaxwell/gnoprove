package crossrealm_e

// @ ensures balance == 1000 && owner == address("g1dao_address_here")
func init()

// @ ensures owner == o
func SetOwner(o address)

// @ ensures result == owner
func GetOwner() address

// @ ensures owner == o
func TransferOwnership(cur realm, o address)

// @ requires balance >= -9223372036854775308 && balance <= 9223372036854775807
// @ ensures  balance == old(balance) - 500
func TransferToken(cur realm)
