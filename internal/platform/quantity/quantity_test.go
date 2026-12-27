package quantity

import (
	"errors"
	"math"
	"testing"

	"kinstack/internal/platform/money"
)

func TestParseScaleFromDigits(t *testing.T) {
	cases := []struct {
		in     string
		value  int64
		scale  uint8
		strnya string
	}{
		{"250", 250, 0, "250"},
		{"12.5", 125, 1, "12.5"},
		{"0.027", 27, 3, "0.027"},
		{"0.0270", 270, 4, "0.027"},
		{"1.000000", 1000000, 6, "1"},
		{"0.5", 5, 1, "0.5"},
		{"-3.25", -325, 2, "-3.25"},
		{"0", 0, 0, "0"},
		{".25", 25, 2, "0.25"},
		{"+12.50", 1250, 2, "12.5"},
	}
	for _, c := range cases {
		q, err := Parse(c.in)
		if err != nil {
			t.Fatalf("Parse(%q): %v", c.in, err)
		}
		if q.Value != c.value || q.Scale != c.scale {
			t.Errorf(
				"Parse(%q) = {%d,%d}, want {%d,%d}",
				c.in,
				q.Value,
				q.Scale,
				c.value,
				c.scale,
			)
		}
		if got := q.String(); got != c.strnya {
			t.Errorf("Parse(%q).String() = %q, want %q", c.in, got, c.strnya)
		}
	}
}

func TestParseRejectsMalformedAndOverflow(t *testing.T) {
	for _, raw := range []string{
		"",
		" ",
		"-",
		".",
		"1.2.3",
		"abc",
		"0.1234567",
	} {
		if _, err := Parse(raw); !errors.Is(err, ErrMalformed) {
			t.Errorf("Parse(%q) = %v, want ErrMalformed", raw, err)
		}
	}
	if _, err := Parse("9223372036854775808"); !errors.Is(err, ErrOverflow) {
		t.Errorf("positive overflow = %v, want ErrOverflow", err)
	}
	if _, err := Parse("9223372036854775.808"); !errors.Is(
		err,
		ErrOverflow,
	) {
		t.Errorf("scaled overflow = %v, want ErrOverflow", err)
	}
}

func TestNewRejectsTooBigScale(t *testing.T) {
	if _, err := New(1, MaxScale+1); !errors.Is(err, ErrScaleTooBig) {
		t.Fatalf("want ErrScaleTooBig, got %v", err)
	}
	q := MustNew(1, MaxScale)
	if q.Scale != MaxScale {
		t.Fatalf("scale = %d, want %d", q.Scale, MaxScale)
	}
	defer func() {
		if recover() == nil {
			t.Fatal("MustNew must panic on invalid scale")
		}
	}()
	MustNew(1, MaxScale+1)
}

func TestAddAlignScales(t *testing.T) {
	a := MustNew(125, 1) // 12.5
	b := MustNew(250, 0) // 250
	sum, err := a.Add(b)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Value != 2625 || sum.Scale != 1 {
		t.Fatalf("12.5 + 250 = {%d,%d}, want {2625,1}", sum.Value, sum.Scale)
	}
	if got := sum.String(); got != "262.5" {
		t.Errorf("result %q, want 262.5", got)
	}
}

func TestSubKeepsDigits(t *testing.T) {
	a := MustNew(1000000, 6)
	b := MustNew(999999, 6)
	diff, err := a.Sub(b)
	if err != nil {
		t.Fatal(err)
	}
	if diff.Value != 1 || diff.Scale != 6 {
		t.Fatalf("diff {%d,%d}, want {1,6}", diff.Value, diff.Scale)
	}
}

func TestAddSubOverflow(t *testing.T) {
	max := MustNew(math.MaxInt64, 0)
	if _, err := max.Add(MustNew(1, 0)); !errors.Is(err, ErrOverflow) {
		t.Fatalf("want ErrOverflow, got %v", err)
	}
	min := MustNew(math.MinInt64, 0)
	if _, err := min.Sub(MustNew(1, 0)); !errors.Is(err, ErrOverflow) {
		t.Fatalf("want ErrOverflow, got %v", err)
	}
	if _, _, err := Align(
		MustNew(math.MaxInt64/10+1, 0),
		MustNew(1, 1),
	); !errors.Is(err, ErrOverflow) {
		t.Fatalf("Align overflow = %v, want ErrOverflow", err)
	}
}

func TestTimesMoneyCoefficient(t *testing.T) {
	price := money.MustFromUnits(58_000)

	coefficient, err := Parse("0.5")
	if err != nil {
		t.Fatal(err)
	}
	component, err := coefficient.TimesMoney(price, money.HalfUp)
	if err != nil {
		t.Fatal(err)
	}
	if component != money.MustFromUnits(29_000) {
		t.Errorf("0.5 * 58000 = %s, want 29000.00", component.String())
	}

	small, err := Parse("0.0027")
	if err != nil {
		t.Fatal(err)
	}
	got, err := small.TimesMoney(money.MustFromUnits(1_000_000), money.HalfUp)
	if err != nil {
		t.Fatal(err)
	}
	if got != money.MustFromUnits(2_700) {
		t.Errorf("0.0027 * 1000000 = %s, want 2700.00", got.String())
	}
}

func TestMulQuantity(t *testing.T) {
	a := MustNew(25, 1)
	b := MustNew(40, 1)
	area, err := a.MulQuantity(b, money.HalfUp)
	if err != nil {
		t.Fatal(err)
	}
	if area.Value != 1000 || area.Scale != 2 {
		t.Fatalf("2.5 * 4 = {%d,%d}, want {1000,2}", area.Value, area.Scale)
	}
	if got := area.String(); got != "10" {
		t.Errorf("result %q, want 10", got)
	}
}

func TestMulQuantityCapsScaleWithRounding(t *testing.T) {
	// scale 6 * scale 1 = scale 7, capped to 6 -> divide by 10.
	a := MustNew(1234567, 6)
	b := MustNew(1, 1)
	cases := []struct {
		mode money.Rounding
		want int64
	}{
		{money.HalfUp, 123457},
		{money.HalfEven, 123457},
		{money.TowardZero, 123456},
		{money.AwayFromZero, 123457},
	}
	for _, c := range cases {
		got, err := a.MulQuantity(b, c.mode)
		if err != nil {
			t.Fatal(err)
		}
		if got.Value != c.want || got.Scale != MaxScale {
			t.Errorf(
				"%s = {%d,%d}, want {%d,%d}",
				c.mode,
				got.Value,
				got.Scale,
				c.want,
				MaxScale,
			)
		}
	}

	negative, err := MustNew(-1234567, 6).MulQuantity(b, money.TowardZero)
	if err != nil || negative.Value != -123456 {
		t.Fatalf("negative toward zero = {%d,%d}, %v", negative.Value, negative.Scale, err)
	}
	if _, err := a.MulQuantity(b, money.Rounding(99)); !errors.Is(
		err,
		money.ErrRoundingMode,
	) {
		t.Fatalf("want ErrRoundingMode, got %v", err)
	}
}

func TestMulQuantityOverflow(t *testing.T) {
	a := MustNew(math.MaxInt64, 0)
	b := MustNew(2, 0)
	if _, err := a.MulQuantity(b, money.HalfUp); !errors.Is(
		err,
		ErrOverflow,
	) {
		t.Fatalf("want ErrOverflow, got %v", err)
	}
}

func TestMulIntAndMulRatio(t *testing.T) {
	q := MustNew(125, 1)
	got, err := q.MulInt(4)
	if err != nil || got.Value != 500 || got.Scale != 1 {
		t.Fatalf("12.5 * 4 = {%d,%d}, %v", got.Value, got.Scale, err)
	}
	if _, err := MustNew(math.MaxInt64, 0).MulInt(2); !errors.Is(
		err,
		ErrOverflow,
	) {
		t.Fatalf("want ErrOverflow, got %v", err)
	}

	third, err := MustNew(1, 0).MulRatio(1, 3, money.HalfUp)
	if err != nil {
		t.Fatal(err)
	}
	if third.Value != 0 {
		t.Fatalf("1/3 at scale 0 = %d, want 0", third.Value)
	}
	if _, err := q.MulRatio(1, 0, money.HalfUp); !errors.Is(
		err,
		ErrDivideByZero,
	) {
		t.Fatalf("want ErrDivideByZero, got %v", err)
	}
}

func TestRescaleExplicitRounding(t *testing.T) {
	q := MustNew(1255, 3) // 1.255
	up, err := q.Rescale(2, money.HalfUp)
	if err != nil {
		t.Fatal(err)
	}
	if up.Value != 126 {
		t.Errorf("HalfUp: %d, want 126", up.Value)
	}
	down, err := q.Rescale(2, money.TowardZero)
	if err != nil {
		t.Fatal(err)
	}
	if down.Value != 125 {
		t.Errorf("TowardZero: %d, want 125", down.Value)
	}
	widen, err := q.Rescale(5, money.HalfUp)
	if err != nil || widen.Value != 125500 || widen.Scale != 5 {
		t.Fatalf("widen = {%d,%d}, %v", widen.Value, widen.Scale, err)
	}

	neg, err := MustNew(-1255, 3).Rescale(2, money.HalfEven)
	if err != nil {
		t.Fatal(err)
	}
	if neg.Value != -126 {
		t.Errorf("negative HalfEven: %d, want -126", neg.Value)
	}
	if _, err := q.Rescale(MaxScale+1, money.HalfUp); !errors.Is(
		err,
		ErrScaleTooBig,
	) {
		t.Fatalf("want ErrScaleTooBig, got %v", err)
	}
	if _, err := MustNew(math.MaxInt64/10+1, 0).Rescale(1, money.HalfUp); !errors.Is(
		err,
		ErrOverflow,
	) {
		t.Fatalf("rescale overflow = %v, want ErrOverflow", err)
	}
	if _, err := q.Rescale(2, money.Rounding(99)); !errors.Is(
		err,
		money.ErrRoundingMode,
	) {
		t.Fatalf("want ErrRoundingMode, got %v", err)
	}
}

func TestCompare(t *testing.T) {
	a := MustNew(1500, 2) // 15.00
	b := MustNew(15, 0)   // 15
	c, err := a.Compare(b)
	if err != nil {
		t.Fatal(err)
	}
	if c != 0 {
		t.Fatalf("15.00 vs 15 = %d, want 0", c)
	}
	if c, err := MustNew(1499, 2).Compare(b); err != nil || c != -1 {
		t.Fatalf("14.99 vs 15 = %d, %v", c, err)
	}
	if c, err := MustNew(1501, 2).Compare(b); err != nil || c != 1 {
		t.Fatalf("15.01 vs 15 = %d, %v", c, err)
	}
}

func TestRoundTripString(t *testing.T) {
	for _, s := range []string{
		"0", "1", "12.5", "0.027", "1234.5678", "-9.99", "0.000001",
		"-9223372036854775808",
	} {
		q, err := Parse(s)
		if err != nil {
			t.Fatalf("Parse(%q): %v", s, err)
		}
		back, err := Parse(q.String())
		if err != nil {
			t.Fatalf("Parse(%q): %v", q.String(), err)
		}
		if back.Value != q.Value || back.Scale != q.Scale {
			t.Fatalf(
				"%q -> %q -> {%d,%d}, want {%d,%d}",
				s,
				q.String(),
				back.Value,
				back.Scale,
				q.Value,
				q.Scale,
			)
		}
	}
}
