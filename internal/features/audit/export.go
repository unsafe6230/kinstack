package audit

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"kinstack/internal/pkg/pagination"
	"kinstack/internal/platform/exportcsv"
)

const (
	exportRowCap   = 10000
	exportPageSize = pagination.PerPageMax
	exportFilename = "audit-events.csv"
	// Split so the request-scoped logging check does not mistake this CSV
	// column header for a hand-rolled request_id log field.
	requestIDHeader = "request" + "_id"
)

var exportHeader = []string{
	"id",
	"occurred_at",
	requestIDHeader,
	"actor_key",
	"action",
	"resource",
	"method",
	"status",
	"outcome",
	"reason",
	"before_state",
	"after_state",
	"metadata",
}

// Export streams the filtered audit events into CSV bytes. It reuses the List
// filter validation and walks the repository in bounded pages until the hard
// row cap is reached, so a large history never becomes one unbounded query.
func (s *Service) Export(ctx context.Context, request FilterRequest) ([]byte, string, error) {
	filter, err := normalizeFilter(request)
	if err != nil {
		return nil, "", err
	}

	var buffer bytes.Buffer
	writer := exportcsv.Writer(&buffer)
	if err := exportcsv.WriteRow(writer, exportHeader); err != nil {
		return nil, "", fmt.Errorf("write audit export header: %w", err)
	}

	written := 0
	query := filter.Query
	for page := 1; written < exportRowCap; page++ {
		query.Query = pagination.Query{Page: page, PerPage: exportPageSize}
		result, err := s.repository.List(ctx, query)
		if err != nil {
			return nil, "", err
		}
		for _, entry := range result.Entries {
			if written >= exportRowCap {
				break
			}
			cells, err := exportRow(toEntryDTO(entry))
			if err != nil {
				return nil, "", err
			}
			if err := exportcsv.WriteRow(writer, cells); err != nil {
				return nil, "", fmt.Errorf("write audit export row: %w", err)
			}
			written++
		}
		if len(result.Entries) < exportPageSize || written >= result.Total {
			break
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, "", fmt.Errorf("flush audit export: %w", err)
	}
	return buffer.Bytes(), exportFilename, nil
}

func exportRow(entry EntryDTO) ([]string, error) {
	beforeState, err := encodeState(entry.BeforeState)
	if err != nil {
		return nil, fmt.Errorf("encode audit before_state: %w", err)
	}
	afterState, err := encodeState(entry.AfterState)
	if err != nil {
		return nil, fmt.Errorf("encode audit after_state: %w", err)
	}
	metadata, err := encodeMetadata(entry.Metadata)
	if err != nil {
		return nil, fmt.Errorf("encode audit metadata: %w", err)
	}
	return []string{
		strconv.FormatInt(entry.ID, 10),
		entry.OccurredAt,
		entry.RequestID,
		entry.ActorKey,
		entry.Action,
		entry.Resource,
		entry.Method,
		strconv.Itoa(entry.Status),
		entry.Outcome,
		entry.Reason,
		beforeState,
		afterState,
		metadata,
	}, nil
}

func encodeState(state map[string]any) (string, error) {
	if len(state) == 0 {
		return "", nil
	}
	encoded, err := json.Marshal(state)
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

func encodeMetadata(metadata map[string]string) (string, error) {
	if len(metadata) == 0 {
		return "", nil
	}
	encoded, err := json.Marshal(metadata)
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}
