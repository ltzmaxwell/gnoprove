// Package registry is a service registry.
// Callers register, update, and remove named entries stored in an avl tree.
// Each entry is owned by the address that created it.
//
// Verified through gnoprove. Every code line below is copied VERBATIM from
// examples/quarantined/gno.land/r/docs/registry; the only additions are
// `// @` comment lines. Render and its helpers are included: the tree
// model now has the four walks. GetAllServices is left out (its callback
// appends to a captured slice, which the closure model does not carry).
//
// What is proved: every service the tree holds has a non-empty name and a
// name, description and endpoint within their length limits, between any
// two calls -- Update re-checks the limits Register set. The tree is
// abstracted by avl/objects, whose assumed contracts are this proof's premises.
package registry

import (
	"strings"

	"gno.land/p/nt/avl/v0"
	"gno.land/p/nt/markdown/sanitize/v0"
)

// @ use "avl/objects" Service

// @ invariant for each svc in services: svc.Name != "" && len(svc.Name) <= maxNameLength && len(svc.Description) <= maxDescriptionLength && len(svc.Endpoint) <= maxEndpointLength

/*@
// ASSUMED: SplitN(s, sep, 2) hands back a fresh slice of one or two pieces
// the caller owns. Its result is `any` because the ghost language has no
// slice result type; the clauses are Viper, so they name res0.
assume func strings.SplitN(s string, sep string, n int) any
  raw ensures acc(res0.slice_arr) && acc(res0.slice_off) && acc(res0.slice_len) && acc(res0.slice_cap)
  raw ensures res0.slice_off == 0 && 1 <= res0.slice_len && res0.slice_len <= 2 && res0.slice_cap == res0.slice_len
  raw ensures forall i: Int :: {aloc(res0.slice_arr, i)} 0 <= i && i < res0.slice_len ==> acc(aloc(res0.slice_arr, i).elem_Str)
@*/

// Service represents a registered service
type Service struct {
	Name        string
	Description string
	Endpoint    string
	Owner       address
	Active      bool
}

var services avl.Tree // key (owner:name) -> *Service

const (
	maxNameLength        = 50
	maxDescriptionLength = 200
	maxEndpointLength    = 500
)

// Register adds a new service to the registry
func Register(cur realm, name, description, endpoint string) {
	if !cur.IsCurrent() {
		panic("invalid realm")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		panic("name cannot be empty")
	}
	if len(name) > maxNameLength {
		panic("name too long")
	}
	if len(description) > maxDescriptionLength {
		panic("description too long")
	}
	if len(endpoint) > maxEndpointLength {
		panic("endpoint too long")
	}

	caller := cur.Previous().Address()
	key := caller.String() + ":" + name

	if services.Has(key) {
		panic("service with this name from this address already exists")
	}

	service := &Service{
		Name:        name,
		Description: description,
		Endpoint:    endpoint,
		Owner:       caller,
		Active:      true,
	}

	services.Set(key, service)
}

// Update updates an existing service (owner only)
func Update(cur realm, name, description, endpoint string) {
	if !cur.IsCurrent() {
		panic("invalid realm")
	}
	if len(description) > maxDescriptionLength {
		panic("description too long")
	}
	if len(endpoint) > maxEndpointLength {
		panic("endpoint too long")
	}

	caller := cur.Previous().Address()
	key := caller.String() + ":" + name

	val := services.Get(key)
	if val == nil {
		panic("service not found")
	}

	service := val.(*Service)
	service.Description = description
	service.Endpoint = endpoint
	services.Set(key, service)
}

// Deactivate marks a service as inactive (owner only)
func Deactivate(cur realm, name string) {
	if !cur.IsCurrent() {
		panic("invalid realm")
	}
	caller := cur.Previous().Address()
	key := caller.String() + ":" + name

	val := services.Get(key)
	if val == nil {
		panic("service not found")
	}

	service := val.(*Service)
	service.Active = false
	services.Set(key, service)
}

// Delete removes a service permanently (owner only)
func Delete(cur realm, name string) {
	if !cur.IsCurrent() {
		panic("invalid realm")
	}
	caller := cur.Previous().Address()
	key := caller.String() + ":" + name

	if !services.Has(key) {
		panic("service not found")
	}

	services.Remove(key)
}

// Lookup returns a copy of a service by owner address and name. Returning a
// value (not the stored *Service) keeps callers from mutating registry state
// through the returned pointer. See /r/docs/mistakes.
func Lookup(owner address, name string) (Service, bool) {
	key := owner.String() + ":" + name
	val := services.Get(key)
	if val == nil {
		return Service{}, false
	}
	return *val.(*Service), true
}

func Render(path string) string {
	if path != "" {
		// Path format: "address:name". Split on the first colon only, since a
		// bech32 address never contains one but a name might.
		parts := strings.SplitN(path, ":", 2)
		if len(parts) != 2 {
			return "# Invalid Path\n\nPath should be in format `address:name`."
		}

		owner := address(parts[0])
		name := parts[1]
		service, ok := Lookup(owner, name)
		if !ok {
			return "# Service Not Found\n\nNo service with address `" + sanitize.InlineText(parts[0]) + "` and name `" + sanitize.InlineText(name) + "` is registered."
		}
		return renderService(service)
	}

	return renderHome()
}

// @ requires for each svc in services: svc.Name != "" && len(svc.Name) <= maxNameLength && len(svc.Description) <= maxDescriptionLength && len(svc.Endpoint) <= maxEndpointLength
// @ ensures  for each svc in services: svc.Name != "" && len(svc.Name) <= maxNameLength && len(svc.Description) <= maxDescriptionLength && len(svc.Endpoint) <= maxEndpointLength
func renderHome() string {
	out := `# Registry Pattern

Allows entities to register themselves in a shared
index. Other contracts can then look up registered entities.
Common use cases include mapping data, token discovery and realm showcasing.

## Code Pattern

` + "```go" + `
package registry

import (
    "gno.land/p/nt/avl/v0"
)

type Entry struct {
    Name  string
    Owner address
    Data  string // Your custom payload
}

var (
    entries        avl.Tree // key (owner:name) -> *Entry
)

func Register(cur realm, name, data string) {
    if !cur.IsCurrent() {
        panic("invalid realm")
    }
    caller := cur.Previous().Address()
    key := caller.String() + ":" + name

    if entries.Has(key) {
        panic("you already have an entry with this name")
    }

    entries.Set(key, &Entry{
        Name:  name,
        Owner: caller,
        Data:  data,
    })
}

// Return a copy, not the stored *Entry.
func Lookup(owner address, name string) (Entry, bool) {
    key := owner.String() + ":" + name
    val := entries.Get(key)
    if val == nil {
        return Entry{}, false
    }
    return *val.(*Entry), true
}
` + "```" + `


## This Example

This service registry allows anyone to register a service with a unique name.
Only the owner can update or deactivate their service, but anyone can look up
services by name.

## Live Demo

[Register Service](/r/docs/registry$help&func=Register)

### Registered Services

`
	count := services.Size()

	if count == 0 {
		out += "_No services registered yet._\n"
	} else {
		services.Iterate("", "", func(key string, value any) bool {
			service := value.(*Service)
			status := "✅"
			if !service.Active {
				status = "❌"
			}
			out += "- " + status + " [" + sanitize.InlineText(service.Name) + "](" + sanitize.URL("/r/docs/registry:"+key) + ")\n"
			return false
		})
	}

	out += `
---


## Examples

- [r/sys/users](/r/sys/users) - Official username registry. Users register
their username and address, and anyone can look them up.

- [r/nt/grc20reg/v0](/r/nt/grc20reg/v0) - GRC20 token registry.
Token realms register themselves so other contracts can discover available tokens.

- [r/leon/hor](/r/leon/hor) - Hall of Realms. Realms register themselves by
calling ` + "`hor.Register()`" + ` from their init function to be showcased in the exhibition.

[View source code](/r/docs/registry$source)
`
	return out
}

func renderService(service Service) string {
	status := "Active ✅"
	if !service.Active {
		status = "Inactive ❌"
	}

	return `# Service: ` + sanitize.InlineText(service.Name) + `

## Details

| Property | Value |
|----------|-------|
| Status | ` + status + ` |
| Description | ` + sanitize.TableCell(service.Description) + ` |
| Endpoint | ` + sanitize.TableCell(service.Endpoint) + ` |
| Owner | ` + service.Owner.String() + ` |

---

[Back to Registry](/r/docs/registry)
`
}

