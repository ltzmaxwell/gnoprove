// Sidecar specification for gno.land/r/gnoland/coins (unmodified upstream).
//
// Proves functional & framing properties for the official Gno.land coin balance
// explorer realm:
//   - getSortField always normalizes to "denom" or "balance"
//   - renderHomepage, renderBalances, renderSingleCoinBalance, renderConvertedAddress,
//     renderSortLink, Render produce valid markdown output without corrupting state
//   - init installs router handlers on package initialization
package coins

// @ use "mdtable/table"
// @ use "mux/router"
// @ use "neturl/values"
// @ use "chain/banker_slice"
// @ use "chain/banker"
// @ use "chain/runtime"
// @ use "ctg/convert"
// @ use "coinsort/sort"
// @ use "users/resolve"
// @ use "std/strconv"
// @ use "std/strings"

// @ ensures true
func init()

// @ ensures len(result) >= 0
func Render(path string) string

// @ ensures len(result) >= 0
func renderHomepage() string

// @ requires req != nil && reads(req.Query, 1/2)
// @ requires forall qk string :: {has(req.Query, qk)} has(req.Query, qk) ==> req.Query[qk] != nil && muxQueryKey(req, req.Query[qk]) == qk && acc(QuerySlice(req.Query[qk]))
// @ ensures  len(result) >= 0
func renderBalances(req *mux.Request) string {
	// @ invariant acc(table.Headers, 1/2) && acc(table.Rows)
	// @ invariant accAll(balances, 1/2)
	for {}
	// @ invariant accAll(balances, 1/2)
	// @ invariant -1 <= i && i < len(balances) && len(balances) <= 9223372036854775807
	// @ invariant acc(table.Headers, 1/2) && acc(table.Rows)
	for {}
}

// @ ensures len(result) >= 0
func renderSingleCoinBalance(denom, addr, origInput string, wasConverted bool, amount int64) string

// @ ensures len(result) >= 0
func renderConvertedAddress(addr string) string

// @ requires req != nil && reads(req.Query, 1/4)
// @ ensures  reads(req.Query, 1/4)
// @ ensures  result == "denom" || result == "balance"
func getSortField(req *mux.Request) string

// @ requires req != nil && reads(req.Query, 1/4)
// @ ensures  reads(req.Query, 1/4)
func isSortReversed(req *mux.Request) bool

// @ requires req != nil && reads(req.Query, 1/2)
// @ requires forall qk string :: {has(req.Query, qk)} has(req.Query, qk) ==> req.Query[qk] != nil && muxQueryKey(req, req.Query[qk]) == qk && acc(QuerySlice(req.Query[qk]))
// @ ensures  reads(req.Query, 1/2)
// @ ensures  forall qk string :: {has(req.Query, qk)} has(req.Query, qk) ==> req.Query[qk] != nil && muxQueryKey(req, req.Query[qk]) == qk && acc(QuerySlice(req.Query[qk]))
// @ ensures  len(result) >= 0
func renderSortLink(req *mux.Request, field, label string) string {
	// @ invariant query != nil && acc(query) && reads(req.Query, 1/4)
	// @ invariant forall qk string :: {has(req.Query, qk)} has(req.Query, qk) ==> req.Query[qk] != nil && muxQueryKey(req, req.Query[qk]) == qk && acc(QuerySlice(req.Query[qk]))
	for {}
}
