package mdtableoracle

import (
	"testing"

	"gno.land/p/moul/mdtable/v0"
)

// What `mutates` is for: Append writes where Rows has room.
func TestAppendWritesInPlace(t *testing.T) {
	rows := [][]string{{"a"}, {"b"}}
	tbl := &mdtable.Table{Rows: rows[:1]}
	tbl.Append([]string{"z"})
	if rows[1][0] != "z" {
		t.Fatal("Append copied the rows")
	}
}

func TestMDTableContracts(t *testing.T) {
	tbl := mdtable.Table{
		Headers: []string{"Denom", "Amount"},
	}
	// assume func (t *mdtable.Table) Append(row []string)
	//   mutates
	//   requires acc(t.Rows)
	//   ensures  acc(t.Rows)
	if func() bool { tbl.Append([]string{"ugnot", "100"}); return len(tbl.Rows) != 1 }() {
		t.Fatal("Append did not append row")
	}
	// assume func (t mdtable.Table) String() string
	//   ensures  len(result) >= 0
	if s := tbl.String(); len(s) < 0 {
		t.Fatalf("unexpected negative len: %d", len(s))
	}
}
