package int256

// @ use "uint256/ops"

// @ ensures result != nil && acc(result.value) && result.value != nil
func New() *Int

// @ ensures result != nil && acc(result.value) && result.value != nil
func NewInt(x int64) *Int

// @ ensures result != nil && acc(result.value) && result.value != nil
func Zero() *Int

// @ ensures result != nil && acc(result.value) && result.value != nil
func One() *Int

// @ requires z != nil ==> (acc(z.value, 1/4) && z.value != nil)
// @ ensures  z != nil ==> (acc(z.value, 1/4) && z.value != nil)
// @ ensures  z == nil ==> result == 0
// @ ensures  result == -1 || result == 0 || result == 1
func (z *Int) Sign() int

// @ ensures result2 == nil ==> result != nil && acc(result.value) && result.value != nil
func FromDecimal(s string) (*Int, error)

// @ ensures result != nil && acc(result.value) && result.value != nil
func MustFromDecimal(s string) *Int

// @ requires z != nil && acc(z.value) && z.value != nil
// @ ensures  acc(z.value) && z.value != nil && (result2 == nil ==> result == z)
func (z *Int) SetString(s string) (*Int, error)

// @ requires z != nil && acc(z.value) && z.value != nil && v != nil
// @ ensures  acc(z.value) && z.value != nil && result == z
func (z *Int) FromUint256(v *uint256.Uint) *Int

// @ requires z != nil && acc(z.value, 1/4) && z.value != nil && x != nil && acc(x.value, 1/4) && x.value != nil
// @ ensures  acc(z.value, 1/4) && z.value != nil && acc(x.value, 1/4) && x.value != nil
func (z *Int) Eq(x *Int) bool

// @ requires z != nil && acc(z.value, 1/4) && z.value != nil && x != nil && acc(x.value, 1/4) && x.value != nil
// @ ensures  acc(z.value, 1/4) && z.value != nil && acc(x.value, 1/4) && x.value != nil
func (z *Int) Neq(x *Int) bool

// @ requires z != nil && acc(z.value, 1/2) && z.value != nil && x != nil && acc(x.value, 1/2) && x.value != nil
// @ ensures  acc(z.value, 1/2) && z.value != nil && acc(x.value, 1/2) && x.value != nil
// @ ensures  result == -1 || result == 0 || result == 1
func (z *Int) Cmp(x *Int) int

// @ requires z != nil && acc(z.value, 1/4) && z.value != nil
// @ ensures  acc(z.value, 1/4) && z.value != nil
func (z *Int) IsZero() bool

// @ requires z != nil && acc(z.value, 1/4) && z.value != nil
// @ ensures  acc(z.value, 1/4) && z.value != nil
func (z *Int) IsNeg() bool

// @ requires z != nil && acc(z.value, 1/2) && z.value != nil && x != nil && acc(x.value, 1/2) && x.value != nil
// @ ensures  acc(z.value, 1/2) && z.value != nil && acc(x.value, 1/2) && x.value != nil
func (z *Int) Lt(x *Int) bool

// @ requires z != nil && acc(z.value, 1/2) && z.value != nil && x != nil && acc(x.value, 1/2) && x.value != nil
// @ ensures  acc(z.value, 1/2) && z.value != nil && acc(x.value, 1/2) && x.value != nil
func (z *Int) Gt(x *Int) bool

// @ requires z != nil && acc(z.value, 1/2) && z.value != nil && x != nil && acc(x.value, 1/2) && x.value != nil
// @ ensures  acc(z.value, 1/2) && z.value != nil && acc(x.value, 1/2) && x.value != nil
func (z *Int) Le(x *Int) bool

// @ requires z != nil && acc(z.value, 1/2) && z.value != nil && x != nil && acc(x.value, 1/2) && x.value != nil
// @ ensures  acc(z.value, 1/2) && z.value != nil && acc(x.value, 1/2) && x.value != nil
func (z *Int) Ge(x *Int) bool

// @ requires z != nil && acc(z.value, 1/4) && z.value != nil
// @ ensures  acc(z.value, 1/4) && z.value != nil && result != nil && acc(result.value) && result.value != nil
func (z *Int) Clone() *Int

// @ requires z != nil && acc(z.value) && z.value != nil
// @ ensures  acc(z.value) && z.value != nil && result == z
func (z *Int) SetInt64(v int64) *Int

// @ requires z != nil && acc(z.value) && z.value != nil
// @ ensures  acc(z.value) && z.value != nil && result == z
func (z *Int) SetUint64(v uint64) *Int

// @ requires z != nil && acc(z.value, 1/2) && z.value != nil
// @ ensures  acc(z.value, 1/2) && z.value != nil
func (z *Int) Uint64() uint64

// @ requires z != nil && acc(z.value, 1/2) && z.value != nil
// @ ensures  acc(z.value, 1/2) && z.value != nil
func (z *Int) Int64() int64

// @ requires z != nil && acc(z.value) && z.value != nil && x != nil && acc(x.value, 1/2) && x.value != nil
// @ ensures  acc(z.value) && z.value != nil && acc(x.value, 1/2) && x.value != nil && result == z
func (z *Int) Neg(x *Int) *Int

// @ requires z != nil && acc(z.value) && z.value != nil && x != nil && acc(x.value, 1/4) && x.value != nil
// @ ensures  acc(z.value) && z.value != nil && acc(x.value, 1/4) && x.value != nil && result == z
func (z *Int) Set(x *Int) *Int

// @ requires z != nil && acc(z.value) && z.value != nil && x != nil
// @ ensures  acc(z.value) && z.value != nil && result == z
func (z *Int) SetUint256(x *uint256.Uint) *Int

// @ requires z != nil && acc(z.value, 1/2) && z.value != nil
// @ ensures  acc(z.value, 1/2) && z.value != nil && len(result) >= 1
func (z *Int) String() string

// @ ensures result != nil && (z == nil ==> acc(result.value) && result.value != nil) && (z != nil ==> result == z)
func (z *Int) NilToZero() *Int

// @ requires z != nil && acc(z.value) && z.value != nil && x != nil && (x != z ==> acc(x.value, 1/4) && x.value != nil) && y != nil && (y != z ==> acc(y.value, 1/4) && y.value != nil)
// @ ensures  acc(z.value) && z.value != nil && (x != z ==> acc(x.value, 1/4) && x.value != nil) && (y != z ==> acc(y.value, 1/4) && y.value != nil) && result == z
func (z *Int) Add(x, y *Int) *Int

// @ requires z != nil && acc(z.value) && z.value != nil && x != nil && (x != z ==> acc(x.value, 1/4) && x.value != nil) && y != nil
// @ ensures  acc(z.value) && z.value != nil && (x != z ==> acc(x.value, 1/4) && x.value != nil) && result == z
func (z *Int) AddUint256(x *Int, y *uint256.Uint) *Int

// @ requires z != nil && acc(z.value) && z.value != nil && x != nil && (x != z ==> acc(x.value, 1/4) && x.value != nil) && y != nil && (y != z ==> acc(y.value, 1/4) && y.value != nil)
// @ ensures  acc(z.value) && z.value != nil && (x != z ==> acc(x.value, 1/4) && x.value != nil) && (y != z ==> acc(y.value, 1/4) && y.value != nil) && result == z
func (z *Int) Sub(x, y *Int) *Int

// @ requires z != nil && acc(z.value) && z.value != nil && x != nil && (x != z ==> acc(x.value, 1/4) && x.value != nil) && y != nil
// @ ensures  acc(z.value) && z.value != nil && (x != z ==> acc(x.value, 1/4) && x.value != nil) && result == z
func (z *Int) SubUint256(x *Int, y *uint256.Uint) *Int

// @ requires uint0 != nil && z != nil && acc(z.value) && z.value != nil && x != nil && acc(x.value, 1/2) && x.value != nil && y != nil && acc(y.value, 1/2) && y.value != nil
// @ ensures  acc(z.value) && z.value != nil && acc(x.value, 1/2) && x.value != nil && acc(y.value, 1/2) && y.value != nil && result == z
func (z *Int) Mul(x, y *Int) *Int

// @ requires uint0 != nil && z != nil && acc(z.value, 1/2) && z.value != nil
// @ ensures  acc(z.value, 1/2) && z.value != nil && result != nil
func (z *Int) Abs() *uint256.Uint

// @ requires uint0 != nil && z != nil && acc(z.value) && z.value != nil && x != nil && acc(x.value, 1/2) && x.value != nil && y != nil && acc(y.value, 1/2) && y.value != nil
// @ ensures  acc(z.value) && z.value != nil && acc(x.value, 1/2) && x.value != nil && acc(y.value, 1/2) && y.value != nil && result == z
func (z *Int) Div(x, y *Int) *Int

// @ requires uint0 != nil && z != nil && acc(z.value) && z.value != nil && x != nil && acc(x.value, 1/2) && x.value != nil && y != nil && acc(y.value, 1/2) && y.value != nil
// @ ensures  acc(z.value) && z.value != nil && acc(x.value, 1/2) && x.value != nil && acc(y.value, 1/2) && y.value != nil && result == z
func (z *Int) Quo(x, y *Int) *Int

// @ requires uint0 != nil && z != nil && acc(z.value) && z.value != nil && x != nil && acc(x.value, 1/2) && x.value != nil && y != nil && acc(y.value, 1/2) && y.value != nil
// @ ensures  acc(z.value) && z.value != nil && acc(x.value, 1/2) && x.value != nil && acc(y.value, 1/2) && y.value != nil && result == z
func (z *Int) Rem(x, y *Int) *Int

// @ requires uint0 != nil && z != nil && acc(z.value) && z.value != nil && x != nil && acc(x.value, 3/4) && x.value != nil && y != nil && acc(y.value, 3/4) && y.value != nil
// @ ensures  acc(z.value) && z.value != nil && acc(x.value, 3/4) && x.value != nil && acc(y.value, 3/4) && y.value != nil && result == z
func (z *Int) Mod(x, y *Int) *Int

// @ requires uint0 != nil && z != nil && acc(z.value) && z.value != nil && x != nil && acc(x.value, 3/4) && x.value != nil && y != nil && acc(y.value, 3/4) && y.value != nil
// @ ensures  acc(z.value) && z.value != nil && acc(x.value, 3/4) && x.value != nil && acc(y.value, 3/4) && y.value != nil && result == z
func (z *Int) DivE(x, y *Int) *Int

// @ requires uint0 != nil && z != nil && acc(z.value) && z.value != nil && x != nil && acc(x.value, 3/4) && x.value != nil && y != nil && acc(y.value, 3/4) && y.value != nil
// @ ensures  acc(z.value) && z.value != nil && acc(x.value, 3/4) && x.value != nil && acc(y.value, 3/4) && y.value != nil && result == z
func (z *Int) ModE(x, y *Int) *Int

// @ requires uint0 != nil && z != nil && x != nil && y != nil && acc(y.value, 1/2) && y.value != nil
// @ ensures  acc(y.value, 1/2) && y.value != nil
func AddDelta(z, x *uint256.Uint, y *Int)

// @ requires uint0 != nil && z != nil && x != nil && y != nil && acc(y.value, 1/2) && y.value != nil
// @ ensures  acc(y.value, 1/2) && y.value != nil
func AddDeltaOverflow(z, x *uint256.Uint, y *Int) bool

// @ requires z != nil && acc(z.value) && z.value != nil && x != nil && acc(x.value, 1/4) && x.value != nil
// @ ensures  acc(z.value) && z.value != nil && acc(x.value, 1/4) && x.value != nil && result == z
func (z *Int) Not(x *Int) *Int

// @ requires z != nil && acc(z.value) && z.value != nil && x != nil && acc(x.value, 1/4) && x.value != nil && y != nil && acc(y.value, 1/4) && y.value != nil
// @ ensures  acc(z.value) && z.value != nil && acc(x.value, 1/4) && x.value != nil && acc(y.value, 1/4) && y.value != nil && result == z
func (z *Int) And(x, y *Int) *Int

// @ requires z != nil && acc(z.value) && z.value != nil && x != nil && acc(x.value, 1/4) && x.value != nil && y != nil && acc(y.value, 1/4) && y.value != nil
// @ ensures  acc(z.value) && z.value != nil && acc(x.value, 1/4) && x.value != nil && acc(y.value, 1/4) && y.value != nil && result == z
func (z *Int) Or(x, y *Int) *Int

// @ requires z != nil && acc(z.value) && z.value != nil && x != nil && acc(x.value, 1/4) && x.value != nil && y != nil && acc(y.value, 1/4) && y.value != nil
// @ ensures  acc(z.value) && z.value != nil && acc(x.value, 1/4) && x.value != nil && acc(y.value, 1/4) && y.value != nil && result == z
func (z *Int) Xor(x, y *Int) *Int

// @ requires z != nil && acc(z.value) && z.value != nil && x != nil && acc(x.value, 1/4) && x.value != nil
// @ ensures  acc(z.value) && z.value != nil && acc(x.value, 1/4) && x.value != nil && result == z
func (z *Int) Rsh(x *Int, n uint) *Int

// @ requires z != nil && acc(z.value) && z.value != nil && x != nil && acc(x.value, 1/4) && x.value != nil
// @ ensures  acc(z.value) && z.value != nil && acc(x.value, 1/4) && x.value != nil && result == z
func (z *Int) Lsh(x *Int, n uint) *Int
