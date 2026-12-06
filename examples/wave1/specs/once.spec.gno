package once

// @ ensures result != nil && acc(result.done) && acc(result.err) && acc(result.paniced) && acc(result.value)
// @ ensures !result.done && result.err == nil && !result.paniced
func New() *Once

// @ requires o != nil && acc(o.done)
// @ ensures  acc(o.done) && o.done
func (o *Once) Do(fn func())

// @ requires o != nil && acc(o.done) && acc(o.err)
// @ ensures  acc(o.done) && acc(o.err) && o.done && result == o.err
func (o *Once) DoErr(fn func() error) error

// @ requires o != nil && acc(o.done)
// @ ensures  acc(o.done) && !old(o.done) && o.done
func (o *Once) DoOrPanic(fn func())

// @ requires o != nil && acc(o.done) && acc(o.value)
// @ ensures  acc(o.done) && acc(o.value) && o.done && result == o.value
func (o *Once) DoValue(fn func() any) any

// @ requires o != nil && acc(o.done) && acc(o.value) && acc(o.err)
// @ ensures  acc(o.done) && acc(o.value) && acc(o.err) && o.done && res0 == o.value && res1 == o.err
func (o *Once) DoValueErr(fn func() (any, error)) (any, error)

// @ requires o != nil && acc(o.done) && acc(o.err) && acc(o.paniced) && acc(o.value)
// @ ensures  acc(o.done) && acc(o.err) && acc(o.paniced) && acc(o.value)
// @ ensures  !o.done && o.err == nil && !o.paniced
func (o *Once) Reset()

// @ requires o != nil && acc(o.done, 1/4)
// @ ensures  acc(o.done, 1/4) && result == o.done
func (o *Once) IsDone() bool

// @ requires o != nil && acc(o.err, 1/4)
// @ ensures  acc(o.err, 1/4) && result == o.err
func (o *Once) Error() error

// @ requires o != nil && acc(o.done, 1/4) && acc(o.value, 1/4)
// @ ensures  acc(o.done, 1/4) && acc(o.value, 1/4)
// @ ensures  !o.done ==> res1 != nil
// @ ensures  o.done ==> res0 == o.value && res1 == nil
func (o *Once) Value() (any, error)
