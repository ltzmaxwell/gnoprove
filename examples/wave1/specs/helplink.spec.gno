package helplink

// @ use "std/strings"

/*@
assume func (r txlink.Realm) Call(fn string, args []string) string
	requires readsAll(args, 1/4)
	ensures  readsAll(args, 1/4)
	ensures  len(result) >= 11 + len(fn)
@*/

// @ requires readsAll(args, 1/2)
// @ ensures  readsAll(args, 1/2)
// @ ensures  len(result) >= 15 + len(title) + len(fn)
func Func(title string, fn string, args ...string) string

// @ requires readsAll(args, 1/2)
// @ ensures  readsAll(args, 1/2)
// @ ensures  len(result) >= 11 + len(fn)
func FuncURL(fn string, args ...string) string

// @ ensures len(result) >= 5
func Home() string

// @ ensures len(result) >= 5
func (r Realm) Home() string

// @ ensures len(result) >= 0
func (r Realm) prefix() string

// @ requires readsAll(args, 1/2)
// @ ensures  readsAll(args, 1/2)
// @ ensures  len(result) >= 15 + len(title) + len(fn)
func (r Realm) Func(title string, fn string, args ...string) string

// @ requires readsAll(args, 1/4)
// @ ensures  readsAll(args, 1/4)
// @ ensures  len(result) >= 11 + len(fn)
func (r Realm) FuncURL(fn string, args ...string) string
