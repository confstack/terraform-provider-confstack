package jsonschema

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	sjs "github.com/santhosh-tekuri/jsonschema/v6"
	"gopkg.in/yaml.v3"
)

// fileLoader loads schema documents from local files only. Both the root schema and every
// $ref target go through it, so no other URL scheme (in particular http/https) is ever fetched.
// The supported drafts' metaschemas are embedded in the library and never reach this loader.
type fileLoader struct{}

func (fileLoader) Load(rawURL string) (any, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	if u.Scheme != "file" {
		return nil, fmt.Errorf("only local file references are allowed, got scheme %q", u.Scheme)
	}
	data, err := os.ReadFile(fileURLToPath(u))
	if err != nil {
		return nil, err
	}
	var doc any
	// YAML is a superset of JSON, so .json, .yaml, and .yml documents all decode here.
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("parsing schema document: %w", err)
	}
	return toJSONValue(doc)
}

// toJSONValue converts a decoded YAML (or any Go) value into the JSON data model the validator
// expects (json.Number, string, bool, nil, []any, map[string]any) by round-tripping through
// encoding/json. This normalizes Go ints and similar types; time.Time values (which yaml.v3
// produces for unquoted timestamps) are first rendered as strings by timesToStrings.
func toJSONValue(v any) (any, error) {
	data, err := json.Marshal(timesToStrings(v))
	if err != nil {
		return nil, err
	}
	return sjs.UnmarshalJSON(bytes.NewReader(data))
}

// pathToFileURL converts a filesystem path into an absolute file:// URL.
func pathToFileURL(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	p := filepath.ToSlash(abs)
	if !strings.HasPrefix(p, "/") { // Windows drive paths: C:/x -> /C:/x
		p = "/" + p
	}
	return (&url.URL{Scheme: "file", Path: p}).String(), nil
}

func fileURLToPath(u *url.URL) string {
	p := u.Path
	if runtime.GOOS == "windows" {
		p = filepath.FromSlash(strings.TrimPrefix(p, "/"))
	}
	return p
}

// timesToStrings returns a copy of v in which every time.Time is replaced by the text it was most
// likely written as: a bare date ("2026-12-02") when it is midnight UTC, RFC 3339 otherwise. This
// keeps `type: string`, `format: date`, and `format: date-time` working on unquoted YAML scalars.
func timesToStrings(v any) any {
	switch val := v.(type) {
	case time.Time:
		if val.Location() == time.UTC && val.Equal(val.Truncate(24*time.Hour)) {
			return val.Format(time.DateOnly)
		}
		return val.Format(time.RFC3339Nano)
	case map[string]any:
		out := make(map[string]any, len(val))
		for k, e := range val {
			out[k] = timesToStrings(e)
		}
		return out
	case []any:
		out := make([]any, len(val))
		for i, e := range val {
			out[i] = timesToStrings(e)
		}
		return out
	default:
		return v
	}
}
