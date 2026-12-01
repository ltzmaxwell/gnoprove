package expect

import (
	"strconv"

	"gno.land/p/nt/ufmt/v0"
)

// NewFloatChecker creates a new checker of float64 values.
// @ ensures result.value == value
func NewFloatChecker(ctx Context, value float64) FloatChecker {
	return FloatChecker{ctx, value}
}

// FloatChecker asserts float64 values.
type FloatChecker struct {
	ctx   Context
	value float64
}

// Not negates the next called expectation.
// @ ensures result.value == c.value
// @ ensures result.ctx.negated != c.ctx.negated
func (c FloatChecker) Not() FloatChecker {
	c.ctx.negated = !c.ctx.negated
	return c
}

// ToEqual asserts that current value is equal to an expected value.
// @ requires c.ctx.t != nil
func (c FloatChecker) ToEqual(value float64) {
	c.ctx.T().Helper()
	c.ctx.CheckExpectation(c.value == value, func(ctx Context) string {
		got := formatFloat(c.value)
		if !ctx.IsNegated() {
			want := formatFloat(value)
			return ufmt.Sprintf("Expected values to match\nGot: %s\nWant: %s", got, want)
		}
		return ufmt.Sprintf("Expected value to be different\nGot: %s", got)
	})
}

// ToBeGreaterThan asserts that current value is greater than an expected value.
// @ requires c.ctx.t != nil
func (c FloatChecker) ToBeGreaterThan(value float64) {
	c.ctx.T().Helper()
	c.ctx.CheckExpectation(c.value > value, func(ctx Context) string {
		got := formatFloat(c.value)
		want := formatFloat(value)
		if !ctx.IsNegated() {
			return ufmt.Sprintf("Expected values to be gerater than %s\nGot: %s", want, got)
		}
		return ufmt.Sprintf("Expected value to not to be greater than %s\nGot: %s", want, got)
	})
}

// ToBeGreaterOrEqualThan asserts that current value is greater or equal than an expected value.
// @ requires c.ctx.t != nil
func (c FloatChecker) ToBeGreaterOrEqualThan(value float64) {
	c.ctx.T().Helper()
	c.ctx.CheckExpectation(c.value >= value, func(ctx Context) string {
		got := formatFloat(c.value)
		want := formatFloat(value)
		if !ctx.IsNegated() {
			return ufmt.Sprintf("Expected values to be greater or equal than %s\nGot: %s", want, got)
		}
		return ufmt.Sprintf("Expected value to not to be greater or equal than %s\nGot: %s", want, got)
	})
}

// ToBeLowerThan asserts that current value is lower than an expected value.
// @ requires c.ctx.t != nil
func (c FloatChecker) ToBeLowerThan(value float64) {
	c.ctx.T().Helper()
	c.ctx.CheckExpectation(c.value < value, func(ctx Context) string {
		got := formatFloat(c.value)
		want := formatFloat(value)
		if !ctx.IsNegated() {
			return ufmt.Sprintf("Expected values to be lower than %s\nGot: %s", want, got)
		}
		return ufmt.Sprintf("Expected value to not to be lower than %s\nGot: %s", want, got)
	})
}

// ToBeLowerOrEqualThan asserts that current value is lower or equal than an expected value.
// @ requires c.ctx.t != nil
func (c FloatChecker) ToBeLowerOrEqualThan(value float64) {
	c.ctx.T().Helper()
	c.ctx.CheckExpectation(c.value <= value, func(ctx Context) string {
		got := formatFloat(c.value)
		want := formatFloat(value)
		if !ctx.IsNegated() {
			return ufmt.Sprintf("Expected values to be lower or equal than %s\nGot: %s", want, got)
		}
		return ufmt.Sprintf("Expected value to not to be lower or equal than %s\nGot: %s", want, got)
	})
}

func formatFloat(value float64) string {
	return strconv.FormatFloat(value, 'g', -1, 64)
}

func asFloat(value any) (float64, error) {
	switch v := value.(type) {
	case float32:
		return float64(v), nil
	case float64:
		return v, nil
	default:
		return 0, ErrIncompatibleType
	}
}
