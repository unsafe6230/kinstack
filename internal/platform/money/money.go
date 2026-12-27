// Package money stores monetary values as exact integers in minor units.
// No binary floating-point type is used anywhere.
//
// Two ideas preserve exactness:
//
//  1. Values are stored as int64 minor units, not decimals. Nothing is
//     rounded implicitly when storing or reading a value.
//  2. Ratio operations (markup, percentages, installments, tax) compute the
//     intermediate result with math/big, then round exactly once at the end
//     with the caller's chosen mode.
//
// Rounding is never implicit. Every operation that discards digits takes an
// explicit Rounding parameter.
package money

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"sort"
	"strconv"
	"strings"
)

// Scale is the number of decimal digits stored. Values use two decimal
// places, so one major unit equals 100 minor units.
const Scale = 2

// MinorPerUnit is the number of minor units in one major unit.
const MinorPerUnit int64 = 100

// PPMScale is the denominator for parts-per-million percentages: 100% is
// 1_000_000 ppm.
const PPMScale int64 = 1_000_000

// Amount is an exact monetary value in minor units. The currency itself is
// not part of the type: it is system configuration, not a property of every
// row.
type Amount int64

var (
	ErrOverflow      = errors.New("money: value out of range")
	ErrDivideByZero  = errors.New("money: division by zero")
	ErrMalformed     = errors.New("money: malformed input")
	ErrAmbiguous     = errors.New("money: ambiguous decimal separator")
	ErrNegativeScale = errors.New("money: scale out of range")
	ErrRoundingMode  = errors.New("money: unknown rounding mode")
)

// Rounding selects how discarded digits are handled.
type Rounding int

const (
	// HalfUp rounds ties away from zero. This is the common commercial
	// default: half a minor unit becomes one minor unit.
	HalfUp Rounding = iota
	// HalfEven rounds ties to the nearest even digit (banker's rounding).
	HalfEven
	// TowardZero truncates discarded digits.
	TowardZero
	// AwayFromZero rounds away from zero whenever any remainder exists.
	AwayFromZero
)

func (r Rounding) valid() bool {
	switch r {
	case HalfUp, HalfEven, TowardZero, AwayFromZero:
		return true
	}
	return false
}

func (r Rounding) String() string {
	switch r {
	case HalfUp:
		return "half_up"
	case HalfEven:
		return "half_even"
	case TowardZero:
		return "toward_zero"
	case AwayFromZero:
		return "away_from_zero"
	}
	return "unknown"
}

// Zero is the additive identity.
const Zero Amount = 0

// FromMinor constructs an Amount directly from minor units.
func FromMinor(minor int64) Amount { return Amount(minor) }

// FromUnits converts whole major units to an Amount, reporting overflow.
func FromUnits(units int64) (Amount, error) {
	if units > math.MaxInt64/MinorPerUnit || units < math.MinInt64/MinorPerUnit {
		return 0, ErrOverflow
	}
	return Amount(units * MinorPerUnit), nil
}

// MustFromUnits is like FromUnits but panics on overflow. Use it only for
// wiring, constants, and tests.
func MustFromUnits(units int64) Amount {
	a, err := FromUnits(units)
	if err != nil {
		panic(err)
	}
	return a
}

// Minor returns the value in minor units.
func (a Amount) Minor() int64 { return int64(a) }

// IsZero reports whether a is zero.
func (a Amount) IsZero() bool { return a == 0 }

// IsNegative reports whether a is negative.
func (a Amount) IsNegative() bool { return a < 0 }

// Neg returns the negated amount. Negating the minimum int64 wraps.
func (a Amount) Neg() Amount { return -a }

// Abs returns the absolute value. The minimum int64 cannot be negated, so it
// is returned unchanged in that case.
func (a Amount) Abs() Amount {
	if a < 0 && a != math.MinInt64 {
		return -a
	}
	return a
}

// Add returns the overflow-checked sum of a and b.
func (a Amount) Add(b Amount) (Amount, error) {
	sum := a + b
	// Addition overflows when both operands have the same sign but the
	// result has the opposite sign.
	if (b > 0 && sum < a) || (b < 0 && sum > a) {
		return 0, ErrOverflow
	}
	return sum, nil
}

// Sub returns the overflow-checked difference of a and b.
func (a Amount) Sub(b Amount) (Amount, error) {
	diff := a - b
	if (b < 0 && diff < a) || (b > 0 && diff > a) {
		return 0, ErrOverflow
	}
	return diff, nil
}

// MulInt multiplies a by an integer with overflow checking.
func (a Amount) MulInt(n int64) (Amount, error) {
	if a == 0 || n == 0 {
		return 0, nil
	}
	p := new(big.Int).Mul(big.NewInt(int64(a)), big.NewInt(n))
	return fromBig(p)
}

// MulRatio computes a * num / den exactly and rounds once with mode m.
// den must be positive or negative; zero is rejected. num may be negative
// for corrections.
func (a Amount) MulRatio(num, den int64, m Rounding) (Amount, error) {
	if den == 0 {
		return 0, ErrDivideByZero
	}
	if !m.valid() {
		return 0, ErrRoundingMode
	}
	if a == 0 || num == 0 {
		return 0, nil
	}
	numerator := new(big.Int).Mul(big.NewInt(int64(a)), big.NewInt(num))
	divisor := big.NewInt(den)
	if divisor.Sign() < 0 {
		numerator.Neg(numerator)
		divisor.Neg(divisor)
	}
	return divRounded(numerator, divisor, m)
}

// MulRatioBig is like MulRatio but accepts an already-built big.Int numerator
// for chained calculations whose numerator is itself a product.
func (a Amount) MulRatioBig(num *big.Int, den int64, m Rounding) (Amount, error) {
	if den == 0 {
		return 0, ErrDivideByZero
	}
	if !m.valid() {
		return 0, ErrRoundingMode
	}
	if num == nil {
		return 0, ErrMalformed
	}
	if a == 0 || num.Sign() == 0 {
		return 0, nil
	}
	numerator := new(big.Int).Mul(big.NewInt(int64(a)), num)
	divisor := big.NewInt(den)
	if divisor.Sign() < 0 {
		numerator.Neg(numerator)
		divisor.Neg(divisor)
	}
	return divRounded(numerator, divisor, m)
}

// Percent computes pct percent of a, where pct is a whole percentage.
// For fractional percentages use PercentPPM.
func (a Amount) Percent(pct int64, m Rounding) (Amount, error) {
	return a.MulRatio(pct, 100, m)
}

// PercentPPM computes a percentage with parts-per-million precision.
// For example 1.1% is 11_000 ppm.
func (a Amount) PercentPPM(ppm int64, m Rounding) (Amount, error) {
	return a.MulRatio(ppm, PPMScale, m)
}

// Markup applies a percentage markup over cost:
//
//	sale_price = cost * (1 + markup/100)
//
// This differs from MarginFactor, which defines margin against the sale
// price rather than cost.
func (a Amount) Markup(pctPPM int64, m Rounding) (Amount, error) {
	return a.MulRatio(PPMScale+pctPPM, PPMScale, m)
}

// MarginFactor converts a margin percentage into a sale price:
//
//	sale_price = cost / (1 - margin/100)
func (a Amount) MarginFactor(pctPPM int64, m Rounding) (Amount, error) {
	den := PPMScale - pctPPM
	if den <= 0 {
		return 0, ErrDivideByZero
	}
	return a.MulRatio(PPMScale, den, m)
}

// Allocate splits a into n parts whose sum is exactly a, distributing the
// remainder one minor unit at a time from the first part.
func (a Amount) Allocate(n int) ([]Amount, error) {
	if n <= 0 {
		return nil, fmt.Errorf("money: number of parts must be positive, got %d", n)
	}
	base := int64(a) / int64(n)
	rem := int64(a) % int64(n)
	out := make([]Amount, n)
	for i := 0; i < n; i++ {
		part := base
		// Distribute the remainder following the sign of a so the sum
		// stays exact.
		if rem > 0 && int64(i) < rem {
			part++
		} else if rem < 0 && int64(i) < -rem {
			part--
		}
		out[i] = Amount(part)
	}
	return out, nil
}

// Sum adds values with overflow checking.
func Sum(values ...Amount) (Amount, error) {
	var total Amount
	for _, v := range values {
		next, err := total.Add(v)
		if err != nil {
			return 0, err
		}
		total = next
	}
	return total, nil
}

// AllocatePPM splits 1_000_000 ppm across values in proportion to their share
// of the total, using the largest-remainder method. The returned slice sums to
// exactly PPMScale. Ties are broken by input position, keeping the result
// deterministic.
func AllocatePPM(values []Amount) ([]int64, error) {
	if len(values) == 0 {
		return nil, ErrDivideByZero
	}
	total, err := sumNonNegative(values)
	if err != nil {
		return nil, err
	}
	if total.IsZero() {
		return make([]int64, len(values)), nil
	}

	type share struct {
		index     int
		remainder *big.Int
	}
	shares := make([]share, len(values))
	out := make([]int64, len(values))
	denominator := big.NewInt(total.Minor())
	allocated := int64(0)
	for index, value := range values {
		numerator := new(big.Int).Mul(
			big.NewInt(value.Minor()),
			big.NewInt(PPMScale),
		)
		quotient := new(big.Int)
		remainder := new(big.Int)
		quotient.QuoRem(numerator, denominator, remainder)
		out[index] = quotient.Int64()
		allocated += out[index]
		shares[index] = share{index: index, remainder: remainder}
	}

	left := PPMScale - allocated
	if left <= 0 {
		return out, nil
	}
	sort.SliceStable(shares, func(i, j int) bool {
		return shares[i].remainder.Cmp(shares[j].remainder) > 0
	})
	for position := int64(0); position < left; position++ {
		out[shares[position%int64(len(shares))].index]++
	}
	return out, nil
}

func sumNonNegative(values []Amount) (Amount, error) {
	var total Amount
	for _, value := range values {
		if value.IsNegative() {
			return 0, ErrOverflow
		}
		next, err := total.Add(value)
		if err != nil {
			return 0, err
		}
		total = next
	}
	return total, nil
}

// divRounded divides p/d exactly and rounds according to mode m. d must be
// positive.
func divRounded(p *big.Int, d *big.Int, m Rounding) (Amount, error) {
	q := new(big.Int)
	r := new(big.Int)
	q.QuoRem(p, d, r) // truncates toward zero; r has the sign of p

	if r.Sign() == 0 {
		return fromBig(q)
	}

	negative := p.Sign() < 0
	absR := new(big.Int).Abs(r)
	twiceAbsR := new(big.Int).Lsh(absR, 1)
	cmp := twiceAbsR.Cmp(d)

	bump := roundingBump(m, q, cmp)
	if bump {
		if negative {
			q.Sub(q, big.NewInt(1))
		} else {
			q.Add(q, big.NewInt(1))
		}
	}
	return fromBig(q)
}

func roundingBump(m Rounding, q *big.Int, cmp int) bool {
	switch m {
	case TowardZero:
		return false
	case AwayFromZero:
		return true
	case HalfUp:
		return cmp >= 0
	case HalfEven:
		if cmp > 0 {
			return true
		}
		if cmp == 0 {
			return q.Bit(0) == 1
		}
	}
	return false
}

func fromBig(v *big.Int) (Amount, error) {
	if !v.IsInt64() {
		return 0, ErrOverflow
	}
	return Amount(v.Int64()), nil
}

// FormatOptions controls human-readable decimal formatting. Zero values use
// machine defaults: "." as the decimal separator, no thousands grouping, and
// no prefix or suffix.
type FormatOptions struct {
	DecimalSeparator   string
	ThousandsSeparator string
	Grouping           int
	Prefix             string
	Suffix             string
}

// Format renders a with the requested separators and affixes. The sign is
// emitted before the prefix, for example "-$1,234.50".
func (a Amount) Format(opts FormatOptions) string {
	dec := opts.DecimalSeparator
	if dec == "" {
		dec = "."
	}
	mag := magnitude(a)
	units := mag / uint64(MinorPerUnit)
	frac := mag % uint64(MinorPerUnit)
	digits := strconv.FormatUint(units, 10)
	if opts.ThousandsSeparator != "" {
		digits = groupDigits(digits, opts.Grouping, opts.ThousandsSeparator)
	}
	sign := ""
	if a < 0 {
		sign = "-"
	}
	return sign + opts.Prefix + digits + dec +
		fmt.Sprintf("%02d", frac) + opts.Suffix
}

// String returns the wire form: decimal point, always two fractional digits,
// no thousands separators. For example "1043912.50". Monetary values sent as
// JSON should use strings so they never pass through floating point.
func (a Amount) String() string {
	return a.Format(FormatOptions{})
}

func magnitude(a Amount) uint64 {
	if a < 0 {
		return uint64(-(int64(a) + 1)) + 1
	}
	return uint64(a)
}

func groupDigits(digits string, grouping int, sep string) string {
	if grouping <= 0 {
		grouping = 3
	}
	if len(digits) <= grouping {
		return digits
	}
	n := len(digits)
	lead := n % grouping
	if lead == 0 {
		lead = grouping
	}
	var b strings.Builder
	b.WriteString(digits[:lead])
	for i := lead; i < n; i += grouping {
		b.WriteString(sep)
		b.WriteString(digits[i : i+grouping])
	}
	return b.String()
}
