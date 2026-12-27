package money

import (
	"fmt"
	"math"
	"math/big"
	"strings"
)

// ParseOptions configures generic decimal parsing. Zero values use machine
// defaults: "." as the decimal separator and no thousands separator.
type ParseOptions struct {
	DecimalSeparator   string
	ThousandsSeparator string
	Grouping           int
}

// ParsePlain parses machine-formatted text with "." as the decimal separator
// and no thousands separators. A leading minus sign and accounting
// parentheses are accepted.
func ParsePlain(s string) (Amount, error) {
	return ParseWithOptions(s, ParseOptions{DecimalSeparator: "."})
}

// Parse parses plain decimal text using the default machine format.
func Parse(s string) (Amount, error) {
	return ParsePlain(s)
}

// ParseWithOptions parses decimal text with caller-selected separators. More
// than Scale fractional digits are rejected instead of silently rounded.
func ParseWithOptions(s string, opts ParseOptions) (Amount, error) {
	negative, body, err := stripDecorations(s)
	if err != nil {
		return 0, err
	}
	dec := opts.DecimalSeparator
	if dec == "" {
		dec = "."
	}
	if opts.ThousandsSeparator == dec {
		return 0, fmt.Errorf(
			"%w: decimal and thousands separators must differ",
			ErrMalformed,
		)
	}

	integerPart, fractionPart, err := splitDecimal(body, dec)
	if err != nil {
		return 0, err
	}
	if opts.ThousandsSeparator != "" &&
		strings.Contains(fractionPart, opts.ThousandsSeparator) {
		return 0, fmt.Errorf(
			"%w: %q (thousands separator in fractional part)",
			ErrMalformed,
			body,
		)
	}
	integerPart, err = stripThousands(
		integerPart,
		opts.ThousandsSeparator,
		opts.Grouping,
		body,
	)
	if err != nil {
		return 0, err
	}
	return assemble(integerPart, fractionPart, negative, body)
}

// stripDecorations removes surrounding whitespace, accounting parentheses,
// invisible spaces, and a leading sign. It deliberately knows nothing about
// any particular currency or locale.
func stripDecorations(s string) (negative bool, body string, err error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return false, "", fmt.Errorf("%w: empty input", ErrMalformed)
	}
	if strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")") {
		negative = true
		s = s[1 : len(s)-1]
	}
	s = strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\t', '\u00a0', '\u2009', '\u202f':
			return -1
		}
		return r
	}, s)
	if strings.HasPrefix(s, "-") {
		negative = !negative
		s = s[1:]
	} else if strings.HasPrefix(s, "+") {
		s = s[1:]
	}
	if s == "" {
		return false, "", fmt.Errorf("%w: sign without digits", ErrMalformed)
	}
	return negative, s, nil
}

func splitDecimal(body, dec string) (string, string, error) {
	if strings.Count(body, dec) > 1 {
		return "", "", fmt.Errorf(
			"%w: %q (more than one decimal separator)",
			ErrMalformed,
			body,
		)
	}
	if !strings.Contains(body, dec) {
		return body, "", nil
	}
	integerPart, fractionPart, _ := strings.Cut(body, dec)
	return integerPart, fractionPart, nil
}

func stripThousands(
	integerPart string,
	separator string,
	grouping int,
	body string,
) (string, error) {
	if separator == "" || !strings.Contains(integerPart, separator) {
		return integerPart, nil
	}
	if grouping <= 0 {
		grouping = 3
	}
	parts := strings.Split(integerPart, separator)
	if len(parts[0]) == 0 || len(parts[0]) > grouping ||
		!allDigits(parts[0]) {
		return "", fmt.Errorf(
			"%w: %q (invalid thousands grouping)",
			ErrMalformed,
			body,
		)
	}
	for _, part := range parts[1:] {
		if len(part) != grouping || !allDigits(part) {
			return "", fmt.Errorf(
				"%w: %q (invalid thousands grouping)",
				ErrMalformed,
				body,
			)
		}
	}
	return strings.Join(parts, ""), nil
}

func assemble(
	integerPart string,
	fractionPart string,
	negative bool,
	body string,
) (Amount, error) {
	if integerPart == "" && fractionPart == "" {
		return 0, fmt.Errorf("%w: %q (no digits)", ErrMalformed, body)
	}
	if integerPart == "" {
		integerPart = "0"
	}
	if !allDigits(integerPart) || !allDigits(fractionPart) {
		return 0, fmt.Errorf(
			"%w: %q (contains non-digit characters)",
			ErrMalformed,
			body,
		)
	}

	fractionPart = strings.TrimRight(fractionPart, "0")
	if len(fractionPart) > Scale {
		return 0, fmt.Errorf(
			"%w: %q (more than %d decimal places)",
			ErrMalformed,
			body,
			Scale,
		)
	}
	for len(fractionPart) < Scale {
		fractionPart += "0"
	}

	total, ok := new(big.Int).SetString(integerPart+fractionPart, 10)
	if !ok {
		return 0, fmt.Errorf("%w: %q", ErrMalformed, body)
	}
	limit := big.NewInt(math.MaxInt64)
	if negative {
		limit = new(big.Int).Lsh(big.NewInt(1), 63)
	}
	if total.Cmp(limit) > 0 {
		return 0, fmt.Errorf("%w: %q", ErrOverflow, body)
	}
	if !negative {
		return Amount(total.Int64()), nil
	}
	if total.Cmp(limit) == 0 {
		return Amount(math.MinInt64), nil
	}
	return Amount(-total.Int64()), nil
}

func allDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
