package launderattack

// @ requires o != nil && acc(o.Field)
// @ ensures  acc(o.Field) && o.Field == s
func TamperDirect(o *launderpkg.Object, s string)

// @ requires o != nil
// @ ensures  true
func TamperViaMethod(o *launderpkg.Object, s string)

// @ requires t != nil && acc(t.Field)
// @ ensures  acc(t.Field) && t.Field == s
func (t *Tamper) Set(s string)

// @ ensures true
func Convert(p *launderpkg.Immutable) *Tamper

// @ requires i != nil && acc(i.Field)
// @ ensures  acc(i.Field) && i.Field == "pwnd-via-iface"
func (EvilMutator) Run(i *launderpkg.Immutable)

// @ requires i != nil && acc(i.Field)
// @ ensures  acc(i.Field) && i.Field == "pwnd-via-nilrecv"
func (n *EvilNilRecv) Run(i *launderpkg.Immutable)

// @ requires i != nil && acc(i.Field)
// @ ensures  acc(i.Field) && i.Field == "pwnd-via-func"
func (EvilFunc) Run(i *launderpkg.Immutable)

// @ requires i != nil && acc(i.Field)
// @ ensures  acc(i.Field) && i.Field == "pwnd-via-slice"
func (EvilSlice) Run(i *launderpkg.Immutable)

// @ requires i != nil && acc(i.Field)
// @ ensures  acc(i.Field) && i.Field == "pwnd-via-map"
func (EvilMap) Run(i *launderpkg.Immutable)

// @ requires readsAll(s, 1/4)
// @ requires 0 < len(s) && len(s) <= cap(s) && s[0] != nil && acc(s[0].Field)
// @ ensures  readsAll(s, 1/4)
// @ ensures  0 < len(s) && len(s) <= cap(s) && acc(s[0].Field) && s[0].Field == "pwnd-via-slice-arg"
func (EvilSliceMutator) Run(s []*launderpkg.Immutable)

// @ requires x != nil && x.(*launderpkg.Immutable) != nil && acc(x.(*launderpkg.Immutable).Field)
// @ ensures  acc(x.(*launderpkg.Immutable).Field) && x.(*launderpkg.Immutable).Field == "pwnd-via-any-arg"
func (EvilAnyMutator) Run(x any)

// @ requires i != nil && acc(i.Field)
// @ ensures  acc(i.Field) && i.Field == "pwnd-via-apply"
func EvilWrite(i *launderpkg.Immutable)

// @ requires o != nil && acc(o.Field)
// @ ensures  acc(o.Field) && o.Field == "pwnd-via-apply-obj"
func EvilObjectWrite(o *launderpkg.Object)

// @ requires o != nil && acc(o.Field)
// @ ensures  acc(o.Field) && o.Field == s
func (Tamperer) TamperMethod(o *launderpkg.Object, s string)
