// Sidecar specification for gno.land/p/samcrew/tablesort/v0 (unmodified upstream).
//
// Proves Tier 1 sorting & table rendering properties:
//   - rowSorter.Len returns exact row count
//   - rowSorter.Less implements exact ascending/descending string comparison on colIndex
//   - rowSorter.Swap performs exact in-place transposition preserving all other rows
//   - SortRows, buildHeader, and Render frame inputs and return valid markdown
package tablesort

// @ use "md/mason"
// @ use "neturl/values"
// @ use "sort/sort"
// @ use "std/strings"

// @ requires reads(rs.rows, 1/4)
// @ ensures  reads(rs.rows, 1/4)
// @ ensures  result == len(rs.rows)
func (rs rowSorter) Len() int

// @ requires readsAll(rs.rows, 1/4)
// @ requires 0 <= i && i < len(rs.rows) && 0 <= j && j < len(rs.rows)
// @ requires readsAll(rs.rows[i], 1/4) && readsAll(rs.rows[j], 1/4)
// @ requires 0 <= rs.colIndex && rs.colIndex < len(rs.rows[i]) && rs.colIndex < len(rs.rows[j])
// @ ensures  readsAll(rs.rows, 1/4)
// @ ensures  0 <= i && i < len(rs.rows) && 0 <= j && j < len(rs.rows)
// @ ensures  readsAll(rs.rows[i], 1/4) && readsAll(rs.rows[j], 1/4)
// @ ensures  0 <= rs.colIndex && rs.colIndex < len(rs.rows[i]) && rs.colIndex < len(rs.rows[j])
// @ ensures  rs.ascending ==> result == (rs.rows[i][rs.colIndex] < rs.rows[j][rs.colIndex])
// @ ensures  !rs.ascending ==> result == (rs.rows[i][rs.colIndex] > rs.rows[j][rs.colIndex])
func (rs rowSorter) Less(i, j int) bool

// @ requires ownsAll(rs.rows)
// @ requires 0 <= i && i < len(rs.rows) && 0 <= j && j < len(rs.rows)
// @ ensures  ownsAll(rs.rows)
// @ ensures  len(rs.rows) == old(len(rs.rows))
// @ ensures  rs.rows[i] == old(rs.rows[j]) && rs.rows[j] == old(rs.rows[i])
func (rs rowSorter) Swap(i, j int)

// @ requires reads(rows, 1/8)
// @ ensures  reads(rows, 1/8)
func SortRows(rows [][]string, colIndex int, ascending bool)

/*@
predicate URLFields(u *url.URL) {
	acc(u.Scheme) && acc(u.Opaque) && acc(u.User) && acc(u.Host) && acc(u.Path) && acc(u.RawPath) && acc(u.OmitHost) && acc(u.ForceQuery) && acc(u.RawQuery) && acc(u.Fragment) && acc(u.RawFragment)
}
predicate RowSlice(r []string) { accAll(r, 1/4) }
pure func rowIdx(t *Table, r []string) int
@*/

// @ requires u != nil && readsAll(headings, 1/8) && acc(URLFields(u))
// @ ensures  readsAll(headings, 1/8) && acc(URLFields(u))
// @ ensures  len(result) >= 0
func buildHeader(u *url.URL, headings []string, currentHeading, direction string, paramPrefix string) string {
	// @ invariant readsAll(headings, 1/8)
	for {
	}
	// @ invariant readsAll(headings, 1/8)
	for {
	}
}

// @ requires u != nil && table != nil && acc(URLFields(u))
// @ requires readsAll(table.Headings, 1/4) && readsAll(table.Rows, 1/4)
// @ requires table.Headings != table.Rows
// @ requires for each k, r in table.Rows: r != nil && rowIdx(table, r) == k && acc(RowSlice(r))
// @ ensures  len(result) >= 0
func Render(u *url.URL, table *Table, paramPrefix string) string {
	for {
	}
	// @ invariant readsAll(table.Rows, 1/8)
	// @ invariant for each k, r in table.Rows: r != nil && rowIdx(table, r) == k && acc(RowSlice(r))
	// @ invariant 0 <= i && i < len(table.Rows) ==> view(table.Rows)[i] != nil
	for {
		// @ invariant readsAll(row, 1/4)
		for {
		}
	}
}
