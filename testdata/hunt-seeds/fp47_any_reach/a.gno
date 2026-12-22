// any and []interface{} in one type graph: Next may write what b reaches, so
// every claim below is false on the VM.
package a

type Args []interface{}

type Seq interface{ Next() int }

type Board struct {
	ID   int
	Meta any
	Args Args
	Sub  *Board
	Seq  Seq
}

// @ requires b != nil && owns(*b) && b.Seq != nil
// @ ensures acc(b.ID) && b.ID == old(b.ID)
func FieldKept(b *Board) { b.Seq.Next() }

// @ requires b != nil && owns(*b) && b.Seq != nil && p != nil && acc(*p) && *p == 1
// @ ensures acc(*p) && *p == 1
func MetaKept(b *Board, p *int) {
	b.Meta = p
	b.Seq.Next()
}

// @ requires b != nil && owns(*b) && b.Seq != nil && p != nil && acc(*p) && *p == 1
// @ ensures acc(*p) && *p == 1
func ArgsKept(b *Board, p *int) {
	b.Args = Args{p}
	b.Seq.Next()
}

// @ requires b != nil && owns(*b) && b.Seq != nil && p != nil && acc(*p) && *p == 1
// @ ensures acc(*p) && *p == 1
func NestKept(b *Board, p *int) {
	b.Meta = []any{[]interface{}{p}}
	b.Seq.Next()
}
