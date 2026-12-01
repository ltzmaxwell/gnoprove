package testutils
// Verbatim from gno.land/p/nt/testutils/v0/access.gno but for `// @` lines (and this note).

// for testing access. see tests/files/access*.go

// NOTE: non-package variables cannot be overridden, except during init().
var (
	TestVar1 int
	testVar2 int
)

func init() {
	TestVar1 = 123
	testVar2 = 456
}

type TestAccessStruct struct {
	PublicField  string
	privateField string
}

// @ ensures  result == tas.PublicField + "/" + tas.privateField
func (tas TestAccessStruct) PublicMethod() string {
	return tas.PublicField + "/" + tas.privateField
}

func (tas TestAccessStruct) privateMethod() string {
	return tas.PublicField + "/" + tas.privateField
}

// @ ensures  result.PublicField == pub && result.privateField == priv
func NewTestAccessStruct(pub, priv string) TestAccessStruct {
	return TestAccessStruct{
		PublicField:  pub,
		privateField: priv,
	}
}

// see access6.g0 etc.
type PrivateInterface interface {
	privateMethod() string
}

// @ requires pi != nil
// The private method is a dynamic call, so no state claim survives it.
// @ ensures  true
func PrintPrivateInterface(pi PrivateInterface) {
	println("testutils.PrintPrivateInterface", pi.privateMethod())
}
