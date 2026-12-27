// Package quantity stores non-monetary measurements — work volumes, material
// coefficients, equipment hours, percentage weights — as an exact integer
// value with a decimal scale.
//
// The reason matches money: binary fractions cannot represent 0.1 exactly,
// and the error compounds when a coefficient is multiplied by a volume and
// then by a price. Storing (value, scale) as integers lets coefficient times
// price be computed exactly and rounded once.
//
// Quantity is deliberately not money. Adding the two is meaningless, and
// separate types make that mistake a compile error.
package quantity

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"

	"kinstack/internal/platform/money"
)

// MaxScale is the largest number of fractional digits supported. Six digits
// is enough for common engineering coefficients and similar measurements.
const MaxScale uint8 = 6

var (
	ErrOverflow     = errors.New("quantity: value out of range")
	ErrScaleTooBig  = errors.New("quantity: scale exceeds maximum")
	ErrMalformed    = errors.New("quantity: malformed input")
	ErrDivideByZero = errors.New("quantity: division by zero")
)

// Quantity is an exact decimal value: Value * 10^(-Scale).
type Quantity struct {
	Value int64
	Scale uint8
}

// Zero is the additive identity.
var Zero = Quantity{}

// New constructs a Quantity and rejects scales above MaxScale.
func New(value int64, scale uint8) (Quantity, error) {
	if scale > MaxScale {
		return Zero, fmt.Errorf("%w: %d > %d", ErrScaleTooBig, scale, MaxScale)
	}
	return Quantity{Value: value, Scale: scale}, nil
}

// MustNew is like New but panics on an invalid scale. Use it only for
// constants and tests.
func MustNew(value int64, scale uint8) Quantity {
	q, err := New(value, scale)
	if err != nil {
		panic(err)
	}
	return q
}

// FromInt constructs an integer-valued Quantity with scale zero.
func FromInt(v int64) Quantity { return Quantity{Value: v} }

// IsZero reports whether q is zero.
func (q Quantity) IsZero() bool { return q.Value == 0 }

// IsNegative reports whether q is negative.
func (q Quantity) IsNegative() bool { return q.Value < 0 }

// pow10 returns 10^n as an int64; n <= MaxScale so it cannot overflow.
func pow10(n uint8) int64 {
	p := int64(1)
	for i := uint8(0); i < n; i++ {
		p *= 10
	}
	return p
}

// Rescale changes the scale. When reducing scale and digits are discarded,
// the result is rounded with the given mode rather than silently truncated.
func (q Quantity) Rescale(scale uint8, m money.Rounding) (Quantity, error) {
	if scale > MaxScale {
		return Zero, fmt.Errorf("%w: %d > %d", ErrScaleTooBig, scale, MaxScale)
	}
	if scale == q.Scale {
		return q, nil
	}
	if scale > q.Scale {
		factor := pow10(scale - q.Scale)
		if q.Value > math.MaxInt64/factor || q.Value < math.MinInt64/factor {
			return Zero, ErrOverflow
		}
		return Quantity{Value: q.Value * factor, Scale: scale}, nil
	}
	return q.divScaled(pow10(q.Scale-scale), scale, m)
}

func (q Quantity) divScaled(den int64, scale uint8, m money.Rounding) (Quantity, error) {
	res, err := money.FromMinor(q.Value).MulRatio(1, den, m)
	if err != nil {
		return Zero, err
	}
	return Quantity{Value: res.Minor(), Scale: scale}, nil
}

// Align returns both values rescaled to the larger of their two scales,
// preserving every digit.
func Align(a, b Quantity) (Quantity, Quantity, error) {
	scale := a.Scale
	if b.Scale > scale {
		scale = b.Scale
	}
	aa, err := a.Rescale(scale, money.HalfUp)
	if err != nil {
		return Zero, Zero, err
	}
	bb, err := b.Rescale(scale, money.HalfUp)
	if err != nil {
		return Zero, Zero, err
	}
	return aa, bb, nil
}

// Add returns the overflow-checked sum of q and o after aligning scales.
func (q Quantity) Add(o Quantity) (Quantity, error) {
	a, b, err := Align(q, o)
	if err != nil {
		return Zero, err
	}
	sum := a.Value + b.Value
	if (b.Value > 0 && sum < a.Value) || (b.Value < 0 && sum > a.Value) {
		return Zero, ErrOverflow
	}
	return Quantity{Value: sum, Scale: a.Scale}, nil
}

// Sub returns the overflow-checked difference of q and o after aligning
// scales.
func (q Quantity) Sub(o Quantity) (Quantity, error) {
	a, b, err := Align(q, o)
	if err != nil {
		return Zero, err
	}
	diff := a.Value - b.Value
	if (b.Value < 0 && diff < a.Value) || (b.Value > 0 && diff > a.Value) {
		return Zero, ErrOverflow
	}
	return Quantity{Value: diff, Scale: a.Scale}, nil
}

// MulInt multiplies q by an integer with overflow checking.
func (q Quantity) MulInt(n int64) (Quantity, error) {
	if q.Value == 0 || n == 0 {
		return Quantity{Scale: q.Scale}, nil
	}
	p := new(big.Int).Mul(big.NewInt(q.Value), big.NewInt(n))
	if !p.IsInt64() {
		return Zero, ErrOverflow
	}
	return Quantity{Value: p.Int64(), Scale: q.Scale}, nil
}

// MulRatio computes q * num / den exactly and rounds to q's scale.
func (q Quantity) MulRatio(num, den int64, m money.Rounding) (Quantity, error) {
	if den == 0 {
		return Zero, ErrDivideByZero
	}
	res, err := money.FromMinor(q.Value).MulRatio(num, den, m)
	if err != nil {
		return Zero, err
	}
	return Quantity{Value: res.Minor(), Scale: q.Scale}, nil
}

// MulQuantity multiplies two quantities. The result scale is the sum of both
// scales, capped at MaxScale; when capping discards digits, mode m controls
// the single rounding step.
func (q Quantity) MulQuantity(o Quantity, m money.Rounding) (Quantity, error) {
	p := new(big.Int).Mul(big.NewInt(q.Value), big.NewInt(o.Value))
	scale := q.Scale + o.Scale
	if scale > MaxScale {
		den := pow10(scale - MaxScale)
		res, err := money.FromMinor(1).MulRatioBig(p, den, m)
		if err != nil {
			if errors.Is(err, money.ErrOverflow) {
				return Zero, ErrOverflow
			}
			return Zero, err
		}
		return Quantity{Value: res.Minor(), Scale: MaxScale}, nil
	}
	if !p.IsInt64() {
		return Zero, ErrOverflow
	}
	return Quantity{Value: p.Int64(), Scale: scale}, nil
}

// TimesMoney multiplies this quantity by a monetary amount, producing money:
//
//	q * m = (Value / 10^Scale) * m
//
// The result is rounded once to minor units with the given mode.
func (q Quantity) TimesMoney(m money.Amount, r money.Rounding) (money.Amount, error) {
	res, err := m.MulRatio(q.Value, pow10(q.Scale), r)
	if err != nil {
		if errors.Is(err, money.ErrDivideByZero) {
			return 0, ErrDivideByZero
		}
		return 0, err
	}
	return res, nil
}

// Compare returns -1, 0, or 1 depending on whether q is less than, equal to,
// or greater than o.
func (q Quantity) Compare(o Quantity) (int, error) {
	a, b, err := Align(q, o)
	if err != nil {
		return 0, err
	}
	switch {
	case a.Value < b.Value:
		return -1, nil
	case a.Value > b.Value:
		return 1, nil
	}
	return 0, nil
}

// String returns the plain decimal form without thousands separators and
// without unnecessary trailing fractional zeros. For example, scale-4 value
// 12.5 formats as "12.5".
func (q Quantity) String() string {
	scale := pow10(q.Scale)
	mag := magnitude(q.Value)
	units := mag / uint64(scale)
	frac := mag % uint64(scale)

	sign := ""
	if q.Value < 0 {
		sign = "-"
	}
	if frac == 0 {
		return sign + strconv.FormatUint(units, 10)
	}
	fracStr := fmt.Sprintf("%0*d", int(q.Scale), frac)
	fracStr = strings.TrimRight(fracStr, "0")
	return sign + strconv.FormatUint(units, 10) + "." + fracStr
}

func magnitude(v int64) uint64 {
	if v < 0 {
		return uint64(-(v + 1)) + 1
	}
	return uint64(v)
}

// Parse reads a plain decimal string ("12.5", "0.027", "250") into a
// Quantity. The scale is taken from the number of fractional digits, so no
// unrequested rounding occurs.
func Parse(s string) (Quantity, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return Zero, fmt.Errorf("%w: empty input", ErrMalformed)
	}
	negative, s := parseSign(s)
	if s == "" {
		return Zero, fmt.Errorf("%w: sign without digits", ErrMalformed)
	}
	if strings.Count(s, ".") > 1 {
		return Zero, fmt.Errorf(
			"%w: %q (more than one decimal separator)",
			ErrMalformed,
			s,
		)
	}
	units, frac, _ := strings.Cut(s, ".")
	if units == "" && frac == "" {
		return Zero, fmt.Errorf("%w: %q (no digits)", ErrMalformed, s)
	}
	if units == "" {
		units = "0"
	}
	if !allDigits(units) || !allDigits(frac) {
		return Zero, fmt.Errorf("%w: %q", ErrMalformed, s)
	}
	if uint8(len(frac)) > MaxScale {
		return Zero, fmt.Errorf(
			"%w: %q (more than %d decimal places)",
			ErrMalformed,
			s,
			MaxScale,
		)
	}
	total, ok := new(big.Int).SetString(units+frac, 10)
	if !ok {
		return Zero, fmt.Errorf("%w: %q", ErrMalformed, s)
	}
	value, err := signedValue(total, negative)
	if err != nil {
		return Zero, fmt.Errorf("%w: %q", err, s)
	}
	return Quantity{Value: value, Scale: uint8(len(frac))}, nil
}

// signedValue converts an unsigned decimal magnitude to int64, allowing the
// full two's-complement range including MinInt64.
func signedValue(total *big.Int, negative bool) (int64, error) {
	limit := big.NewInt(math.MaxInt64)
	if negative {
		limit = new(big.Int).Lsh(big.NewInt(1), 63)
	}
	if total.Cmp(limit) > 0 {
		return 0, ErrOverflow
	}
	if !negative {
		return total.Int64(), nil
	}
	if total.Cmp(limit) == 0 {
		return math.MinInt64, nil
	}
	return -total.Int64(), nil
}

func parseSign(s string) (bool, string) {
	if strings.HasPrefix(s, "-") {
		return true, s[1:]
	}
	if strings.HasPrefix(s, "+") {
		return false, s[1:]
	}
	return false, s
}

func allDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
