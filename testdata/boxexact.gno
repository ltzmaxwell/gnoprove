package boxexact

import "time"

type T struct{ n int }

// @ ensures result
func IntsApart() bool {
	return any(int64(1)) != any(1)
}

// @ ensures result == 1
func Int64Back() int64 {
	return any(int64(1)).(int64)
}

// @ ensures result
func TypedNilNotNil() bool {
	var p *T = nil
	return any(p) != nil
}

// @ ensures result == 5
func DurBack() time.Duration {
	return any(time.Duration(5)).(time.Duration)
}

// @ ensures result
func TypedNilBack() bool {
	var p *T = nil
	var x any = p
	return x.(*T) == nil
}

// @ ensures result
func TypedNilEq() bool {
	var p *T = nil
	var x any = p
	return x == p
}

// @ ensures result
func SameKindEq() bool {
	var x any = uint64(7)
	return x == any(uint64(7))
}

// @ ensures !result
func PtrNotValue() bool {
	var x any = T{n: 1}
	_, ok := x.(*T)
	return ok
}

// @ ensures result
func LivePtrBack() bool {
	p := &T{n: 1}
	var x any = p
	q, ok := x.(*T)
	return ok && q == p
}

// @ ensures result != any(1) && result.(int64) == 1
func BoxedInt64() any {
	return int64(1)
}

// @ ensures result.(int) == 1
func IntAsInt() any {
	return 1
}

// @ ensures result.(int32) == 0
func Int32AsInt32() any {
	return int32(0)
}
