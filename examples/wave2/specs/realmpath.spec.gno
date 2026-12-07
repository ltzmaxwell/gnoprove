package realmpath

// @ use "std/slicesplit"
// @ use "std/strings"
// @ use "neturl/values"

// @ requires len(rawPath) < 1000000000
// @ ensures  result != nil && acc(result.Path) && acc(result.Realm)
func Parse(rawPath string) *Request

// @ requires r != nil && acc(r.Path, 1/2)
// @ ensures  acc(r.Path, 1/2) && ownsAll(result) && len(result) <= cap(result)
func (r *Request) PathParts() []string

// @ requires r != nil && acc(r.Path, 1/2)
// @ ensures  acc(r.Path, 1/2) && len(result) >= 0
func (r *Request) PathPart(index int) string

// @ requires r != nil && acc(r.Path, 1/2) && acc(r.Query, 1/2) && acc(r.Realm)
// @ ensures  acc(r.Path, 1/2) && acc(r.Query, 1/2) && acc(r.Realm) && len(result) >= 1
func (r *Request) String() string

// @ requires len(rawPath) < 1000000000
// @ ensures  len(result) >= 0 && len(result2) >= 0
func splitPathAndQuery(rawPath string) (string, string)
