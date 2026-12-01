// Verbatim from gno.land/r/nt/grc20reg/v0. The registry is a tree of
// *grc20.Token values, and grc20 has no specification module here: the
// token is held OPAQUE. The tree carries identity only (has, obj, keyOf),
// a method call through a token is a fresh unknown, and the invariant may
// speak of keys, never of a token's state. Render keeps its walk over the
// tree, through avl/objects' iteration contracts; its per-token branch is
// left out (it renders one token, not the walk). So are Transfer, Approve and
// TransferFrom: their teller call may re-enter while the tree is held.
package grc20reg

import (
	"chain"
	"strings"

	"gno.land/p/moul/md/v0"
	"gno.land/p/nt/avl/v0"
	"gno.land/p/nt/fqname/v0"
	"gno.land/p/nt/grc20/v0"
	"gno.land/p/nt/ufmt/v0"
)

// @ use "avl/objects" grc20.Token

// @ invariant for each tok in registry: tok != nil

var registry = avl.NewTree() // rlmPath.symbol -> *Token

// Register records token under its rlmPath.symbol key and returns that key.
// Token.ID() carries a trailing sequence id (rlmPath.symbol.<id>) that keeps
// token identities/events unique, but the registry deliberately keys by
// rlmPath.symbol so lookups don't need to know the id, and so a realm cannot
// register two tokens under the same symbol (overwrite/alias guard).
// @ requires !(held(registry, keyOf(registry, token)) && object(registry, keyOf(registry, token)) == token)
// @ ensures  !old(held(registry, result)) && held(registry, result) && object(registry, result) == token
// @ ensures  for each k, tok in registry where k != result: tok == old(tok)
// @ ensures  forall k string :: {object(registry, k)} old(held(registry, k)) ==> object(registry, k) == old(object(registry, k)) && held(registry, k)
func Register(cur realm, token *grc20.Token, slug string) string {
	if token == nil {
		panic("grc20reg: nil token")
	}
	if slug != "" {
		validateSlug(slug)
	}
	rlmPath := cur.Previous().PkgPath()
	key := fqname.Construct(rlmPath, token.GetSymbol())
	// Token.ID() == key + "." + <id>; verify the token originates from the
	// registering realm and symbol.
	if !strings.HasPrefix(token.ID(), key+".") {
		panic("grc20reg: token must be registered from its own realm")
	}
	if registry.Has(key) {
		panic("grc20reg: token already registered")
	}
	registry.Set(key, token)
	chain.Emit(
		registerEvent,
		"token_path", key,
		"pkgpath", rlmPath,
		"slug", slug,
		"symbol", token.GetSymbol(),
	)
	return key
}

// @ ensures result == object(registry, key)
func Get(key string) *grc20.Token {
	token := registry.Get(key)
	if token == nil {
		return nil
	}
	return token.(*grc20.Token)
}

// @ ensures held(registry, key) && result == object(registry, key)
func MustGet(key string) *grc20.Token {
	token := Get(key)
	if token == nil {
		panic("unknown token: " + key)
	}
	return token
}

func Render(path string) string {
	switch {
	case path == "": // home
		// TODO: add pagination
		s := ""
		count := 0
		registry.Iterate("", "", func(key string, tokenI any) bool {
			count++
			token := tokenI.(*grc20.Token)
			rlmPath, tokenID := fqname.Parse(key)
			rlmLink := fqname.RenderLink(rlmPath, tokenID)
			infoLink := "/r/nt/grc20reg/v0:" + key
			s += "- " + md.Bold(md.EscapeText(token.GetName())) + " - " + rlmLink + " - " + md.Link("info", infoLink) + "\n"
			return false
		})
		if count == 0 {
			return "No registered token."
		}
		return s
	default: // specific token
			return "No registered token."

	}
}

const (
	registerEvent = "register"
	maxSlugLen    = 128
)

// validateSlug panics if the slug is too long or contains non-alphanumeric characters.
// Only letters, digits, dashes, and underscores are allowed.
func validateSlug(slug string) {
	if len(slug) > maxSlugLen {
		panic("grc20reg: slug too long")
	}
	for _, c := range slug {
		if !isAlphanumeric(c) && c != '_' && c != '-' {
			panic("grc20reg: invalid slug character: " + string(c))
		}
	}
}

func isAlphanumeric(c rune) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}
