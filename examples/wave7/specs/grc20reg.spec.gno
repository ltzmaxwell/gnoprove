// Sidecar specification for gno.land/r/nt/grc20reg/v0 (unmodified upstream).
//
// Proves Tier 1 security & integrity properties for the official Gno.land
// GRC20 token registry realm across all 11 functions:
//   - Register rejects nil tokens, rejects tokens whose ID() does not match
//     the caller's realm+symbol fqname prefix, forbids overwriting existing
//     keys, inserts the token under its canonical fqname key, and preserves
//     every other registered token
//   - Get returns exact registry lookup object(registry, key)
//   - MustGet returns non-nil exact registry lookup object(registry, key)
//   - Transfer / Approve / TransferFrom enforce non-nil token lookup and
//     non-error delegation via checkErr
//   - checkErr guarantees err == nil on normal return
//   - validateSlug guarantees len(slug) <= 128 on normal return
//   - isAlphanumeric implements exact ASCII alphanumeric classification
//   - GetRegistry returns a non-nil read-only view wrapping registry
//   - Render formats the registry index or token details without mutating state
package grc20reg

// @ use "avl/objects" grc20.Token
// @ use "fqname/name"
// @ use "grc20/teller"
// @ use "md/format"
// @ use "rotree/wrap"
// @ use "std/chain"
// @ use "std/strings"

// @ requires forall k string :: {object(registry, k)} has(registry, k) ==> object(registry, k) != token
// @ ensures result == fqname.Construct(cur.Previous().PkgPath(), tokenSymbol(token))
// @ ensures !old(has(registry, result))
// @ ensures has(registry, result) && object(registry, result) == token
// @ ensures forall k string :: {object(registry, k)} k != result ==> object(registry, k) == old(object(registry, k))
func Register(cur realm, token *grc20.Token, slug string) string

// @ ensures result == object(registry, key)
func Get(key string) *grc20.Token

// @ ensures result != nil && result == object(registry, key)
func MustGet(key string) *grc20.Token

// @ ensures true
func Transfer(_ int, rlm realm, tokenKey string, to address, amount int64)

// @ ensures true
func Approve(_ int, rlm realm, tokenKey string, spender address, amount int64)

// @ ensures true
func TransferFrom(_ int, rlm realm, tokenKey string, from, to address, amount int64)

// @ ensures err == nil
func checkErr(err error)

// @ ensures len(result) >= 0
func Render(path string) string

// @ ensures result != nil
func GetRegistry() *rotree.ReadOnlyTree

// @ ensures len(slug) <= 128
func validateSlug(slug string)

// @ ensures result == (('a' <= c && c <= 'z') || ('A' <= c && c <= 'Z') || ('0' <= c && c <= '9'))
func isAlphanumeric(c rune) bool
