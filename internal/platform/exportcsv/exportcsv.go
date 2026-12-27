// Package exportcsv is the single gateway for CSV export in KinStack.
//
// It neutralises CSV/formula injection: cells that start with =, +, -, @, tab,
// or CR (optionally behind an opening quote) get an apostrophe text marker, and
// no other package may import encoding/csv for export; use Writer and WriteRow.
package exportcsv

import (
	"encoding/csv"
	"io"
	"strconv"
)

// CSVWriter is the underlying stdlib writer type, re-exported so callers can
// pass it to helpers without importing encoding/csv themselves.
type CSVWriter = csv.Writer

// Cell neutralises formula-like values without altering any other character.
// It returns an empty string unchanged, and it leaves a plain number alone:
// a negative amount such as -1500 is data, not a formula, and prefixing it
// would break every export that round-trips through a spreadsheet.
func Cell(s string) string {
	if s == "" {
		return s
	}
	if formulaByte(s[0]) && !plainNumber(s) {
		return "'" + s
	}
	// A quoted CSV field can carry the same payload behind an opening quote.
	if s[0] == '"' && len(s) > 1 && formulaByte(s[1]) {
		return "'" + s
	}
	return s
}

// plainNumber reports whether s is a bare decimal number with an optional sign,
// which spreadsheets read as a value rather than as a formula. Hex and Inf/NaN
// are rejected on purpose: a spreadsheet does not read those as plain values.
func plainNumber(s string) bool {
	if len(s) < 2 {
		return false
	}
	if _, err := strconv.ParseFloat(s, 64); err != nil {
		return false
	}
	seenDigit := false
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c >= '0' && c <= '9':
			seenDigit = true
		case c == '.':
		case c == 'e' || c == 'E':
			if !seenDigit {
				return false
			}
		case c == '+' || c == '-':
			if i != 0 && s[i-1] != 'e' && s[i-1] != 'E' {
				return false
			}
		default:
			return false
		}
	}
	return seenDigit
}

func formulaByte(b byte) bool {
	switch b {
	case '=', '+', '-', '@', '\t', '\r':
		return true
	default:
		return false
	}
}

// Writer returns a CSV writer that never emits CRLF line endings.
func Writer(w io.Writer) *csv.Writer {
	writer := csv.NewWriter(w)
	writer.UseCRLF = false
	return writer
}

// WriteRow writes one row with Cell applied to every cell. It returns the
// underlying write error so callers cannot silently drop a failed row.
func WriteRow(w *csv.Writer, cells []string) error {
	safe := make([]string, len(cells))
	for i, cell := range cells {
		safe[i] = Cell(cell)
	}
	return w.Write(safe)
}

// Reader returns a stdlib CSV reader for imports. Parsing is not an export, but
// keeping it here means feature packages never import encoding/csv directly.
func Reader(r io.Reader) *csv.Reader {
	return csv.NewReader(r)
}
