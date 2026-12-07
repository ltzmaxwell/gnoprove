package testutils

// @ use "bech32/bech32"

// @ ensures TestVar1 == 123 && testVar2 == 456
func init()

// @ ensures result == tas.PublicField + "/" + tas.privateField
func (tas TestAccessStruct) PublicMethod() string

// @ ensures result == tas.PublicField + "/" + tas.privateField
func (tas TestAccessStruct) privateMethod() string

// @ ensures result.PublicField == pub && result.privateField == priv
func NewTestAccessStruct(pub, priv string) TestAccessStruct

// @ requires pi != nil
// @ ensures  true
func PrintPrivateInterface(pi PrivateInterface)

// @ ensures len(name) <= 20
func TestAddress(name string) address

// @ ensures true
func WrapCall(fn func())
