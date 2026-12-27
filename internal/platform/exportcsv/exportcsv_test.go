package exportcsv_test

import (
	"bytes"
	"strings"
	"testing"

	"kinstack/internal/platform/exportcsv"
)

func TestCell(t *testing.T) {
	prefixed := []string{
		"=1+1",
		"+SUM(A1)",
		"-1+1",
		"@cmd",
		"\tfoo",
		"\rfoo",
		`"=quoted"`,
		"=",
		"-",
		"-Inf",
		"-NaN",
	}
	for _, input := range prefixed {
		want := "'" + input
		if got := exportcsv.Cell(input); got != want {
			t.Errorf("Cell(%q) = %q, want %q", input, got, want)
		}
	}

	unchanged := []string{"abc", "123", "", "a=b", "-1500", "+62.5", "-1e5", "-0.25", "3.14"}
	for _, input := range unchanged {
		if got := exportcsv.Cell(input); got != input {
			t.Errorf("Cell(%q) = %q, want unchanged", input, got)
		}
	}
}

func roundTrip(t *testing.T, cells []string) []string {
	t.Helper()
	var buffer bytes.Buffer
	writer := exportcsv.Writer(&buffer)
	if err := exportcsv.WriteRow(writer, cells); err != nil {
		t.Fatalf("WriteRow: %v", err)
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		t.Fatalf("flush: %v", err)
	}
	records, err := exportcsv.Reader(strings.NewReader(buffer.String())).ReadAll()
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("got %d records, want 1", len(records))
	}
	if strings.Contains(buffer.String(), "\r\n") {
		t.Fatalf("writer emitted CRLF line ending: %q", buffer.String())
	}
	return records[0]
}

func TestWriteRowNeutralisesFormula(t *testing.T) {
	got := roundTrip(t, []string{`=HYPERLINK("http://evil","click")`, "safe"})
	want := []string{`'=HYPERLINK("http://evil","click")`, "safe"}
	if len(got) != len(want) {
		t.Fatalf("got %d cells, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("cell %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestWriteRowKeepsNormalRow(t *testing.T) {
	got := roundTrip(t, []string{"abc", "123", "a=b", "-1500"})
	want := []string{"abc", "123", "a=b", "-1500"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("cell %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestWriteRowQuotesDelimiters(t *testing.T) {
	got := roundTrip(t, []string{"a,b", `he said "hi"`})
	if got[0] != "a,b" || got[1] != `he said "hi"` {
		t.Fatalf("round trip changed quoted values: %q", got)
	}
}

func TestReaderParsesRecords(t *testing.T) {
	records, err := exportcsv.Reader(strings.NewReader("a,b\n1,2\n")).ReadAll()
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if len(records) != 2 || records[0][0] != "a" || records[1][1] != "2" {
		t.Fatalf("unexpected records: %#v", records)
	}
}
