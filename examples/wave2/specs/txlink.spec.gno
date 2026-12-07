package txlink

// @ use "std/strings"
// @ use "std/realm"
// @ use "neturl/values"

// @ ensures fn == "" ==> result == nil
// @ ensures fn != "" ==> result != nil
func NewLink(fn string) *TxBuilder

// @ ensures fn == "" ==> result == nil
// @ ensures fn != "" ==> result != nil
func (r Realm) NewLink(fn string) *TxBuilder

// @ requires b != nil ==> ownsAll(b.args)
// @ ensures  b == nil ==> result == nil
// @ ensures  b != nil ==> result == b && ownsAll(b.args)
func (b *TxBuilder) addArg(key, value string) *TxBuilder

// @ requires readsAll(args, 1/2)
// @ requires b != nil ==> ownsAll(b.args)
// @ ensures  readsAll(args, 1/2)
// @ ensures  b == nil ==> result == nil
// @ ensures  b != nil ==> result == b && ownsAll(b.args)
func (b *TxBuilder) AddArgs(args ...string) *TxBuilder {
	// @ invariant readsAll(args, 1/2) && len(args) <= cap(args)
	// @ invariant ownsAll(b.args)
	// @ invariant 0 <= i && i <= len(args) && i%2 == 0 && len(args)%2 == 0
	for {}
}

// @ requires b != nil ==> acc(b.send)
// @ ensures  b == nil ==> result == nil
// @ ensures  b != nil ==> result == b && acc(b.send)
func (b *TxBuilder) SetSend(amount string) *TxBuilder

// @ requires b != nil ==> (acc(b.fn, 1/2) && ownsAll(b.args) && acc(b.send, 1/2) && acc(b.realm_XXX, 1/2))
// @ ensures  len(result) >= 0
func (b *TxBuilder) URL() string

// @ requires readsAll(args, 1/2)
// @ ensures  readsAll(args, 1/2)
// @ ensures  len(result) >= 11 + len(fn)
func Call(fn string, args ...string) string

// @ ensures len(result) >= 0
func (r Realm) prefix() string

// @ requires readsAll(args, 1/4)
// @ ensures  readsAll(args, 1/4)
// @ ensures  len(result) >= 11 + len(fn)
func (r Realm) Call(fn string, args ...string) string {
	// @ invariant 0 <= i && i <= len(args) && i%2 == 0 && len(args)%2 == 0
	for {}
}
