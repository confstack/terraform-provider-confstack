package yaml

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"time"

	"github.com/confstack/terraform-provider-confstack/internal/domain"
	"go.yaml.in/yaml/v4"
)

// Parser implements port/output.YAMLParser using go.yaml.in/yaml/v4.
type Parser struct{}

// NewParser returns a new YAML multi-document Parser.
func NewParser() *Parser {
	return &Parser{}
}

// ParseMultiDoc parses YAML bytes as one or more documents separated by ---.
// Each document must decode to a map or be nil (empty doc). Returns one map per document.
func (p *Parser) ParseMultiDoc(ctx context.Context, data []byte, filePath string) ([]map[string]any, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return []map[string]any{{}}, nil
	}

	decoder := yaml.NewDecoder(bytes.NewReader(data))
	var docs []map[string]any

	for {
		var raw any
		err := decoder.Decode(&raw)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, &domain.ParseError{FilePath: filePath, Detail: err.Error(), Cause: err}
		}

		if raw == nil {
			docs = append(docs, map[string]any{})
			continue
		}

		m, err := toStringKeyedMap(raw, filePath)
		if err != nil {
			return nil, err
		}
		docs = append(docs, m)
	}

	if len(docs) == 0 {
		return []map[string]any{{}}, nil
	}
	return docs, nil
}

// toStringKeyedMap converts a decoded top-level document to map[string]any. The library yields
// map[string]any for string-keyed mappings and map[any]any when a key is not a string (for example a
// timestamp); both go through the same key handling as nested maps.
func toStringKeyedMap(v any, filePath string) (map[string]any, error) {
	switch v.(type) {
	case map[string]any, map[any]any:
		converted, err := convertMap(v, filePath, "map contains non-string key")
		if err != nil {
			return nil, err
		}
		return converted, nil
	default:
		return nil, &domain.ParseError{FilePath: filePath, Detail: "top-level document is not a map"}
	}
}

// convertMap normalizes a decoded mapping into map[string]any. Timestamp keys become their RFC 3339
// text; any other non-string key fails with a ParseError carrying nonStringDetail.
func convertMap(v any, filePath, nonStringDetail string) (map[string]any, error) {
	switch val := v.(type) {
	case map[string]any:
		result := make(map[string]any, len(val))
		for k, mv := range val {
			converted, err := convertValue(mv, filePath)
			if err != nil {
				return nil, err
			}
			result[k] = converted
		}
		return result, nil
	case map[any]any:
		result := make(map[string]any, len(val))
		for k, mv := range val {
			var key string
			switch kv := k.(type) {
			case string:
				key = kv
			case time.Time:
				key = formatTimestamp(kv)
			default:
				return nil, &domain.ParseError{FilePath: filePath, Detail: nonStringDetail}
			}
			converted, err := convertValue(mv, filePath)
			if err != nil {
				return nil, err
			}
			result[key] = converted
		}
		return result, nil
	default:
		return nil, &domain.ParseError{FilePath: filePath, Detail: "top-level document is not a map"}
	}
}

// convertValue recursively normalizes a YAML-decoded value: maps become string-keyed, timestamps
// become RFC 3339 strings, and NaN is rejected because Terraform numbers cannot represent it. Every
// other scalar is returned exactly as the library decoded it.
func convertValue(v any, filePath string) (any, error) {
	switch val := v.(type) {
	case map[string]any, map[any]any:
		return convertMap(val, filePath, "nested map contains non-string key")
	case []any:
		result := make([]any, len(val))
		for i, item := range val {
			converted, err := convertValue(item, filePath)
			if err != nil {
				return nil, err
			}
			result[i] = converted
		}
		return result, nil
	case time.Time:
		return formatTimestamp(val), nil
	case float64:
		if math.IsNaN(val) {
			return nil, &domain.ParseError{FilePath: filePath, Detail: "NaN is not supported"}
		}
		return val, nil
	default:
		return val, nil
	}
}

// formatTimestamp renders a library-decoded timestamp as RFC 3339, with fractional seconds only when
// present and the original UTC offset kept.
func formatTimestamp(t time.Time) string {
	return t.Format(time.RFC3339Nano)
}
