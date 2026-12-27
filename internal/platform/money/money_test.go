package money

import (
	"errors"
	"math"
	"math/big"
	"testing"
)

func TestFromUnits(t *testing.T) {
	cases := []struct {
		units int64
		want  int64
	}{
		{0, 0},
		{1, 100},
		{510, 51000},
		{58000, 5800000},
		{-2500, -250000},
		{math.MaxInt64 / 100, math.MaxInt64 / 100 * 100},
		{math.MinInt64 / 100, math.MinInt64 / 100 * 100},
	}
	for _, c := range cases {
		got, err := FromUnits(c.units)
		if err != nil {
			t.Fatalf("FromUnits(%d): %v", c.units, err)
		}
		if got.Minor() != c.want {
			t.Errorf("FromUnits(%d) = %d, want %d", c.units, got.Minor(), c.want)
		}
	}
}

func TestFromUnitsOverflow(t *testing.T) {
	if _, err := FromUnits(math.MaxInt64/100 + 1); !errors.Is(err, ErrOverflow) {
		t.Fatalf("want ErrOverflow, got %v", err)
	}
	if _, err := FromUnits(math.MinInt64/100 - 1); !errors.Is(err, ErrOverflow) {
		t.Fatalf("want ErrOverflow, got %v", err)
	}
}

func TestAddSubOverflow(t *testing.T) {
	max := Amount(math.MaxInt64)
	min := Amount(math.MinInt64)

	if _, err := max.Add(1); !errors.Is(err, ErrOverflow) {
		t.Errorf("max+1 must overflow, got %v", err)
	}
	if _, err := min.Add(-1); !errors.Is(err, ErrOverflow) {
		t.Errorf("min-1 must overflow, got %v", err)
	}
	if _, err := min.Sub(1); !errors.Is(err, ErrOverflow) {
		t.Errorf("min-1 via Sub must overflow, got %v", err)
	}
	if _, err := max.Sub(-1); !errors.Is(err, ErrOverflow) {
		t.Errorf("max+1 via Sub must overflow, got %v", err)
	}
	if got, err := max.Add(-1); err != nil || got != max-1 {
		t.Errorf("max + (-1) = %d, %v", got, err)
	}
	if got, err := FromMinor(-5).Add(FromMinor(3)); err != nil || got.Minor() != -2 {
		t.Errorf("-5+3 = %d, %v", got.Minor(), err)
	}
	if got, err := FromMinor(3).Sub(FromMinor(5)); err != nil || got.Minor() != -2 {
		t.Errorf("3-5 = %d, %v", got.Minor(), err)
	}
}

func TestMulInt(t *testing.T) {
	price := MustFromUnits(184575)
	got, err := price.MulInt(250)
	if err != nil {
		t.Fatal(err)
	}
	if got != MustFromUnits(46143750) {
		t.Errorf("got %s, want 46143750.00", got.String())
	}
	if zero, err := Amount(0).MulInt(math.MaxInt64); err != nil || zero != 0 {
		t.Errorf("0 * max = %d, %v", zero, err)
	}
}

func TestMulIntOverflow(t *testing.T) {
	if _, err := Amount(math.MaxInt64).MulInt(2); !errors.Is(err, ErrOverflow) {
		t.Fatalf("want ErrOverflow, got %v", err)
	}
	if _, err := Amount(math.MinInt64).MulInt(-1); !errors.Is(err, ErrOverflow) {
		t.Fatalf("want ErrOverflow, got %v", err)
	}
}

func TestMarkupAndMargin(t *testing.T) {
	cost := MustFromUnits(100)

	markup, err := cost.Markup(150_000, HalfUp)
	if err != nil {
		t.Fatal(err)
	}
	if markup != MustFromUnits(115) {
		t.Errorf("markup 15%% = %s, want 115.00", markup.String())
	}

	margin, err := cost.MarginFactor(150_000, HalfUp)
	if err != nil {
		t.Fatal(err)
	}
	if margin != FromMinor(11765) {
		t.Errorf("margin 15%% = %s, want 117.65", margin.String())
	}
	if markup == margin {
		t.Fatal("15% markup and 15% margin must differ")
	}
	if _, err := cost.MarginFactor(1_000_000, HalfUp); !errors.Is(
		err,
		ErrDivideByZero,
	) {
		t.Fatalf("100%% margin must divide by zero, got %v", err)
	}
}

func TestPercentAndPPM(t *testing.T) {
	base := MustFromUnits(1_000_000)

	ppn, err := base.Percent(11, HalfUp)
	if err != nil {
		t.Fatal(err)
	}
	if ppn != MustFromUnits(110_000) {
		t.Errorf("11%% = %s", ppn.String())
	}

	fractional, err := base.PercentPPM(11_000, HalfUp)
	if err != nil {
		t.Fatal(err)
	}
	if fractional != MustFromUnits(11_000) {
		t.Errorf("1.1%% = %s", fractional.String())
	}
}

func TestRoundingModes(t *testing.T) {
	half := FromMinor(1)
	halfNeg := FromMinor(-1)

	cases := []struct {
		mode Rounding
		in   Amount
		want int64
	}{
		{HalfUp, half, 1},
		{HalfUp, halfNeg, -1},
		{TowardZero, half, 0},
		{TowardZero, halfNeg, 0},
		{AwayFromZero, half, 1},
		{AwayFromZero, halfNeg, -1},
		{HalfEven, half, 0},
		{HalfEven, halfNeg, 0},
		{HalfEven, FromMinor(3), 2},
		{HalfEven, FromMinor(-3), -2},
		{HalfUp, FromMinor(3), 2},
		{HalfUp, FromMinor(-3), -2},
	}
	for _, c := range cases {
		got, err := c.in.MulRatio(1, 2, c.mode)
		if err != nil {
			t.Fatalf("%s: %v", c.mode, err)
		}
		if got.Minor() != c.want {
			t.Errorf(
				"%s from %d/2 = %d, want %d",
				c.mode,
				c.in.Minor(),
				got.Minor(),
				c.want,
			)
		}
	}
}

func TestRoundingRemainders(t *testing.T) {
	cases := []struct {
		mode Rounding
		in   Amount
		want int64
	}{
		{HalfUp, FromMinor(5), 2},
		{HalfEven, FromMinor(5), 2},
		{TowardZero, FromMinor(5), 1},
		{AwayFromZero, FromMinor(5), 2},
		{AwayFromZero, FromMinor(-5), -2},
		{TowardZero, FromMinor(-5), -1},
	}
	for _, c := range cases {
		got, err := c.in.MulRatio(1, 3, c.mode)
		if err != nil {
			t.Fatal(err)
		}
		if got.Minor() != c.want {
			t.Errorf(
				"%s %d/3 = %d, want %d",
				c.mode,
				c.in.Minor(),
				got.Minor(),
				c.want,
			)
		}
	}
}

func TestNegativeDenominator(t *testing.T) {
	got, err := FromMinor(100).MulRatio(1, -2, HalfUp)
	if err != nil {
		t.Fatal(err)
	}
	if got.Minor() != -50 {
		t.Fatalf("100 * 1/-2 = %d, want -50", got.Minor())
	}
	// Minimum int64 denominator must not overflow while normalizing.
	got, err = FromMinor(1).MulRatio(1, math.MinInt64, TowardZero)
	if err != nil {
		t.Fatal(err)
	}
	if got.Minor() != 0 {
		t.Fatalf("1/minInt64 = %d, want 0", got.Minor())
	}
}

func TestDivByZeroAndInvalidMode(t *testing.T) {
	if _, err := MustFromUnits(1).MulRatio(1, 0, HalfUp); !errors.Is(
		err,
		ErrDivideByZero,
	) {
		t.Fatalf("want ErrDivideByZero, got %v", err)
	}
	if _, err := MustFromUnits(1).MulRatio(1, 2, Rounding(99)); !errors.Is(
		err,
		ErrRoundingMode,
	) {
		t.Fatalf("want ErrRoundingMode, got %v", err)
	}
	if _, err := FromMinor(0).MulRatio(1, 2, Rounding(99)); !errors.Is(
		err,
		ErrRoundingMode,
	) {
		t.Fatalf("zero with invalid mode must still error, got %v", err)
	}
	if _, err := FromMinor(1).MulRatioBig(
		big.NewInt(1),
		0,
		HalfUp,
	); !errors.Is(err, ErrDivideByZero) {
		t.Fatalf("want ErrDivideByZero, got %v", err)
	}
	if _, err := FromMinor(1).MulRatioBig(
		big.NewInt(1),
		2,
		Rounding(99),
	); !errors.Is(err, ErrRoundingMode) {
		t.Fatalf("want ErrRoundingMode, got %v", err)
	}
	if _, err := FromMinor(1).MulRatioBig(nil, 2, HalfUp); !errors.Is(
		err,
		ErrMalformed,
	) {
		t.Fatalf("want ErrMalformed, got %v", err)
	}
}

func TestMulRatioOverflow(t *testing.T) {
	if _, err := Amount(math.MaxInt64).MulRatio(2, 1, HalfUp); !errors.Is(
		err,
		ErrOverflow,
	) {
		t.Fatalf("want ErrOverflow, got %v", err)
	}
}

func TestMulRatioBig(t *testing.T) {
	numerator := new(big.Int).Lsh(big.NewInt(1), 70)
	got, err := FromMinor(1).MulRatioBig(numerator, 1<<62, TowardZero)
	if err != nil {
		t.Fatal(err)
	}
	if got.Minor() != 256 {
		t.Fatalf("2^70 / 2^62 = %d, want 256", got.Minor())
	}

	cases := []struct {
		mode Rounding
		want int64
	}{
		{HalfUp, 3},
		{HalfEven, 2},
		{TowardZero, 2},
		{AwayFromZero, 3},
	}
	for _, c := range cases {
		got, err := FromMinor(1).MulRatioBig(big.NewInt(5), 2, c.mode)
		if err != nil {
			t.Fatal(err)
		}
		if got.Minor() != c.want {
			t.Errorf("%s: got %d, want %d", c.mode, got.Minor(), c.want)
		}
	}
}

func TestBeyondFloatPrecision(t *testing.T) {
	const exact int64 = (1 << 53) + 1 // 2^53+1, not representable as float64

	a := FromMinor(exact)
	if a.Minor() != exact {
		t.Fatalf("minor = %d, want %d", a.Minor(), exact)
	}
	roundTrip, err := ParsePlain(a.String())
	if err != nil {
		t.Fatal(err)
	}
	if roundTrip.Minor() != exact {
		t.Fatalf("round trip = %d, want %d", roundTrip.Minor(), exact)
	}
	scaled, err := a.MulRatio(1, 1, HalfUp)
	if err != nil || scaled.Minor() != exact {
		t.Fatalf("MulRatio identity = %d, %v, want %d", scaled.Minor(), err, exact)
	}
	bigScaled, err := a.MulRatioBig(big.NewInt(1), 1, HalfUp)
	if err != nil || bigScaled.Minor() != exact {
		t.Fatalf("MulRatioBig identity = %d, %v, want %d", bigScaled.Minor(), err, exact)
	}
	sum, err := a.Add(FromMinor(1))
	if err != nil || sum.Minor() != exact+1 {
		t.Fatalf("exact + 1 = %d, %v, want %d", sum.Minor(), err, exact+1)
	}
}

func TestAllocatePreservesTotal(t *testing.T) {
	for _, total := range []int64{0, 1, 7, 100, 12345, -12345, -7} {
		for n := 1; n <= 7; n++ {
			parts, err := FromMinor(total).Allocate(n)
			if err != nil {
				t.Fatalf("Allocate(%d,%d): %v", total, n, err)
			}
			var sum int64
			for _, p := range parts {
				sum += p.Minor()
			}
			if sum != total {
				t.Fatalf("Allocate(%d,%d) sum %d, want %d", total, n, sum, total)
			}
			minPart, maxPart := parts[0], parts[0]
			for _, p := range parts {
				if p < minPart {
					minPart = p
				}
				if p > maxPart {
					maxPart = p
				}
			}
			if maxPart.Minor()-minPart.Minor() > 1 {
				t.Fatalf(
					"Allocate(%d,%d) too uneven: %d..%d",
					total,
					n,
					minPart.Minor(),
					maxPart.Minor(),
				)
			}
		}
	}
	if _, err := FromMinor(1).Allocate(0); err == nil {
		t.Fatal("Allocate(0) must fail")
	}
}

func TestSumAndAllocateConsistency(t *testing.T) {
	total := MustFromUnits(1_000_000)
	parts, err := total.Allocate(3)
	if err != nil {
		t.Fatal(err)
	}
	sum, err := Sum(parts...)
	if err != nil {
		t.Fatal(err)
	}
	if sum != total {
		t.Fatalf("parts sum %s != total %s", sum.String(), total.String())
	}
	if parts[0] != FromMinor(33333334) {
		t.Errorf("first part %s, want 333333.34", parts[0].String())
	}
	if _, err := Sum(Amount(math.MaxInt64), 1); !errors.Is(err, ErrOverflow) {
		t.Fatalf("want ErrOverflow, got %v", err)
	}
}

func TestFormatAndString(t *testing.T) {
	cases := []struct {
		minor int64
		wire  string
		us    string
		eu    string
	}{
		{0, "0.00", "$0.00", "0,00"},
		{100, "1.00", "$1.00", "1,00"},
		{104391250, "1043912.50", "$1,043,912.50", "1.043.912,50"},
		{-2500, "-25.00", "-$25.00", "-25,00"},
		{1, "0.01", "$0.01", "0,01"},
	}
	for _, c := range cases {
		a := FromMinor(c.minor)
		if got := a.String(); got != c.wire {
			t.Errorf("String(%d) = %q, want %q", c.minor, got, c.wire)
		}
		gotUS := a.Format(FormatOptions{
			ThousandsSeparator: ",",
			Prefix:             "$",
		})
		if gotUS != c.us {
			t.Errorf("Format US(%d) = %q, want %q", c.minor, gotUS, c.us)
		}
		gotEU := a.Format(FormatOptions{
			DecimalSeparator:   ",",
			ThousandsSeparator: ".",
		})
		if gotEU != c.eu {
			t.Errorf("Format EU(%d) = %q, want %q", c.minor, gotEU, c.eu)
		}
	}
}

func TestRoundTripString(t *testing.T) {
	values := []int64{
		0, 1, -1, 99, 100, 101, 5800000, -5800000,
		104391250, math.MaxInt64, math.MinInt64,
	}
	for _, v := range values {
		a := FromMinor(v)
		back, err := ParsePlain(a.String())
		if err != nil {
			t.Fatalf("ParsePlain(%q): %v", a.String(), err)
		}
		if back != a {
			t.Fatalf("%d -> %q -> %d", v, a.String(), back.Minor())
		}
	}
}

func TestParseWithOptionsAndFormatRoundTrip(t *testing.T) {
	opts := ParseOptions{
		DecimalSeparator:   ",",
		ThousandsSeparator: ".",
	}
	amount, err := ParseWithOptions("1.043.912,50", opts)
	if err != nil {
		t.Fatalf("ParseWithOptions: %v", err)
	}
	if amount.Minor() != 104391250 {
		t.Fatalf("got %d, want 104391250", amount.Minor())
	}
	formatted := amount.Format(FormatOptions{
		DecimalSeparator:   ",",
		ThousandsSeparator: ".",
	})
	if formatted != "1.043.912,50" {
		t.Fatalf("formatted %q, want 1.043.912,50", formatted)
	}
	back, err := ParseWithOptions(formatted, opts)
	if err != nil || back != amount {
		t.Fatalf("round trip = %d, %v, want %d", back.Minor(), err, amount.Minor())
	}

	if got, err := ParseWithOptions(
		"1,234,567.89",
		ParseOptions{ThousandsSeparator: ","},
	); err != nil || got.Minor() != 123456789 {
		t.Fatalf("US grouped = %d, %v", got.Minor(), err)
	}
	if got, err := ParseWithOptions(
		"1,234.5",
		ParseOptions{ThousandsSeparator: ","},
	); err != nil || got.Minor() != 123450 {
		t.Fatalf("grouped decimal = %d, %v", got.Minor(), err)
	}
}

func TestParseDecorationsAndErrors(t *testing.T) {
	cases := map[string]int64{
		"160.50":     16050,
		"  +160.50 ": 16050,
		"(160.50)":   -16050,
		".5":         50,
		"1.230":      123,
	}
	for raw, want := range cases {
		amount, err := ParsePlain(raw)
		if err != nil {
			t.Fatalf("ParsePlain(%q): %v", raw, err)
		}
		if amount.Minor() != want {
			t.Fatalf("ParsePlain(%q)=%d, want %d", raw, amount.Minor(), want)
		}
	}

	invalid := []string{"", " ", "-", "1.234", "1.2.3", "1,23", "abc", "1.2x"}
	for _, raw := range invalid {
		if _, err := ParsePlain(raw); !errors.Is(err, ErrMalformed) {
			t.Errorf("ParsePlain(%q) = %v, want ErrMalformed", raw, err)
		}
	}
	if _, err := ParsePlain("92233720368547758.08"); !errors.Is(
		err,
		ErrOverflow,
	) {
		t.Errorf("positive overflow = %v, want ErrOverflow", err)
	}
	if got, err := ParsePlain("-92233720368547758.08"); err != nil ||
		got != Amount(math.MinInt64) {
		t.Errorf("min int64 parse = %d, %v", got.Minor(), err)
	}
}

func TestAllocatePPMSumsToExactlyOneMillion(t *testing.T) {
	cases := [][]Amount{
		{MustFromUnits(1), MustFromUnits(1), MustFromUnits(1)},
		{MustFromUnits(7), MustFromUnits(11), MustFromUnits(13), MustFromUnits(17)},
		{MustFromUnits(1), MustFromUnits(999_999)},
		{MustFromUnits(33), MustFromUnits(33), MustFromUnits(34)},
		{
			MustFromUnits(1),
			MustFromUnits(2),
			MustFromUnits(3),
			MustFromUnits(5),
			MustFromUnits(7),
			MustFromUnits(11),
		},
	}
	for _, values := range cases {
		weights, err := AllocatePPM(values)
		if err != nil {
			t.Fatalf("AllocatePPM(%v): %v", values, err)
		}
		var sum int64
		for _, weight := range weights {
			sum += weight
		}
		if sum != PPMScale {
			t.Fatalf(
				"AllocatePPM(%v) = %v, sum %d, want %d",
				values,
				weights,
				sum,
				PPMScale,
			)
		}
	}
}

func TestAllocatePPMEdgeCases(t *testing.T) {
	weights, err := AllocatePPM([]Amount{MustFromUnits(1), MustFromUnits(3)})
	if err != nil {
		t.Fatal(err)
	}
	if weights[1] < 749_999 || weights[1] > 750_001 {
		t.Fatalf("weights = %v, want larger share near 750000", weights)
	}
	if _, err := AllocatePPM([]Amount{-1, 1}); !errors.Is(err, ErrOverflow) {
		t.Fatal("negative weights must be rejected")
	}
	if _, err := AllocatePPM(nil); !errors.Is(err, ErrDivideByZero) {
		t.Fatal("empty weights must be rejected")
	}
	zeros, err := AllocatePPM([]Amount{0, 0})
	if err != nil || len(zeros) != 2 || zeros[0] != 0 || zeros[1] != 0 {
		t.Fatalf("zero weights = %v, %v", zeros, err)
	}
}
