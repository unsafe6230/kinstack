package inertia

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
)

// A nil slice marshals to `null`, and the frontend's `z.array(...).default([])`
// only rescues `undefined`. That mismatch blanks pages and empties tables
// silently, so the render boundary guarantees an array.
func TestNormalizePropsTurnsNilSlicesIntoEmptyArrays(t *testing.T) {
	type row struct{ Code string }

	cases := map[string]struct {
		props    fiber.Map
		wantJSON string
	}{
		"nil slice in the props map": {
			props:    fiber.Map{"records": []row(nil)},
			wantJSON: `{"records":[]}`,
		},
		"absent key stays absent": {
			props:    fiber.Map{"records": []row{{Code: "A"}}},
			wantJSON: `{"records":[{"Code":"A"}]}`,
		},
		"nested map": {
			props:    fiber.Map{"data": fiber.Map{"items": []string(nil)}},
			wantJSON: `{"data":{"items":[]}}`,
		},
		"nested inside an interface slice": {
			props:    fiber.Map{"rows": []any{fiber.Map{"lines": []row(nil)}}},
			wantJSON: `{"rows":[{"lines":[]}]}`,
		},
		"nil map": {
			props:    fiber.Map{"lookups": fiber.Map(nil)},
			wantJSON: `{"lookups":{}}`,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			raw, err := json.Marshal(NormalizeProps(tc.props))
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			if string(raw) != tc.wantJSON {
				t.Fatalf("got %s, want %s", raw, tc.wantJSON)
			}
		})
	}
}

// Normalising must not disturb values that implement their own marshaller; the
// money and quantity types rely on that to keep their decimal wire format.
func TestNormalizePropsKeepsCustomMarshallers(t *testing.T) {
	type withMoney struct {
		Amount customMarshalled `json:"amount"`
	}
	raw, err := json.Marshal(
		NormalizeProps(fiber.Map{"row": withMoney{Amount: customMarshalled{}}}),
	)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if string(raw) != `{"row":{"amount":"1.234,56"}}` {
		t.Fatalf("custom marshaller lost: %s", raw)
	}
}

type customMarshalled struct{}

func (customMarshalled) MarshalJSON() ([]byte, error) { return []byte(`"1.234,56"`), nil }

// Lookups are structs nested in the props map, so the walker has to rebuild
// them too — otherwise a nil slice two levels down still arrives as `null`.
func TestNormalizePropsTurnsNilSlicesInsideStructsIntoEmptyArrays(t *testing.T) {
	type lookups struct {
		Postings []string `json:"postings"`
	}
	type props struct {
		Lookups lookups `json:"lookups"`
	}
	raw, err := json.Marshal(NormalizeProps(fiber.Map{"page": props{}}))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if string(raw) != `{"page":{"lookups":{"postings":[]}}}` {
		t.Fatalf("got %s", raw)
	}
}

// time.Time marshals as an RFC 3339 string; rebuilding it through reflection
// would lose that, so the walker must recognise types that own their encoding.
func TestNormalizePropsLeavesTypesThatOwnTheirEncoding(t *testing.T) {
	raw, err := json.Marshal(
		NormalizeProps(fiber.Map{"at": time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)}),
	)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if string(raw) != `{"at":"2026-01-02T03:04:05Z"}` {
		t.Fatalf("got %s", raw)
	}
}
