package jsonschema

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/confstack/terraform-provider-confstack/internal/domain"
)

// writeFiles writes name -> content under a fresh temp dir and returns the dir.
func writeFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func validate(t *testing.T, schemaPath string, assertFormat bool, instance map[string]any) error {
	t.Helper()
	return NewValidator().Validate(context.Background(), domain.SchemaValidationRequest{
		SchemaFile:   schemaPath,
		AssertFormat: assertFormat,
		Instance:     instance,
	})
}

func asValidationError(t *testing.T, err error) *domain.SchemaValidationError {
	t.Helper()
	var ve *domain.SchemaValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("expected *domain.SchemaValidationError, got %T: %v", err, err)
	}
	return ve
}

func asLoadError(t *testing.T, err error) *domain.SchemaLoadError {
	t.Helper()
	var le *domain.SchemaLoadError
	if !errors.As(err, &le) {
		t.Fatalf("expected *domain.SchemaLoadError, got %T: %v", err, err)
	}
	var ve *domain.SchemaValidationError
	if errors.As(err, &ve) {
		t.Fatalf("load failure must not be a SchemaValidationError: %v", err)
	}
	return le
}

func hasViolation(ve *domain.SchemaValidationError, location, msgPart string) bool {
	for _, v := range ve.Violations {
		if v.InstanceLocation == location && strings.Contains(v.Message, msgPart) {
			return true
		}
	}
	return false
}

const networkSchema = `
type: object
additionalProperties: false
required: [region, network]
properties:
  region: { type: string }
  replicas: { type: integer }
  network:
    type: object
    additionalProperties: false
    required: [vpc_cidr]
    properties:
      vpc_cidr: { type: string }
`

// --- 4.1 loader ---

func TestLoader_JSONAndYAML(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"schema.json": `{"type":"object","required":["a"]}`,
		"schema.yaml": "type: object\nrequired: [a]\n",
		"schema.yml":  "type: object\nrequired: [a]\n",
	})
	for _, name := range []string{"schema.json", "schema.yaml", "schema.yml"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(dir, name)
			if err := validate(t, path, false, map[string]any{"a": 1}); err != nil {
				t.Fatalf("expected conforming instance to pass, got %v", err)
			}
			ve := asValidationError(t, validate(t, path, false, map[string]any{}))
			if !hasViolation(ve, "", "a") {
				t.Errorf("expected missing 'a' at root, got %+v", ve.Violations)
			}
		})
	}
}

func TestLoader_RejectsNonFileSchemes(t *testing.T) {
	for _, u := range []string{"https://example.com/s.json", "http://example.com/s.json"} {
		if _, err := (fileLoader{}).Load(u); err == nil || !strings.Contains(err.Error(), "only local file") {
			t.Errorf("Load(%q): expected scheme rejection, got %v", u, err)
		}
	}
}

// --- 4.2 validation ---

func TestValidate_Conforming(t *testing.T) {
	dir := writeFiles(t, map[string]string{"schema.yaml": networkSchema})
	err := validate(t, filepath.Join(dir, "schema.yaml"), false, map[string]any{
		"region":  "eu-west-1",
		"network": map[string]any{"vpc_cidr": "10.0.0.0/16"},
	})
	if err != nil {
		t.Fatalf("expected success, got %v", err)
	}
}

func TestValidate_MissingRequiredReportedAtParent(t *testing.T) {
	dir := writeFiles(t, map[string]string{"schema.yaml": networkSchema})
	ve := asValidationError(t, validate(t, filepath.Join(dir, "schema.yaml"), false, map[string]any{
		"region":  "eu-west-1",
		"network": map[string]any{},
	}))
	if !hasViolation(ve, "/network", "vpc_cidr") {
		t.Errorf("expected missing vpc_cidr at /network, got %+v", ve.Violations)
	}
}

func TestValidate_AdditionalPropertyNamed(t *testing.T) {
	dir := writeFiles(t, map[string]string{"schema.yaml": networkSchema})
	ve := asValidationError(t, validate(t, filepath.Join(dir, "schema.yaml"), false, map[string]any{
		"region":  "eu-west-1",
		"regoin":  "eu-west-1",
		"network": map[string]any{"vpc_cidr": "10.0.0.0/16"},
	}))
	if !hasViolation(ve, "", "regoin") {
		t.Errorf("expected 'regoin' disallowed at root, got %+v", ve.Violations)
	}
}

func TestValidate_OpenObjectAcceptsUnknownKey(t *testing.T) {
	dir := writeFiles(t, map[string]string{"schema.yaml": "type: object\nproperties:\n  region: {type: string}\n"})
	if err := validate(t, filepath.Join(dir, "schema.yaml"), false, map[string]any{"regoin": "eu-west-1"}); err != nil {
		t.Fatalf("expected open object to accept unknown key, got %v", err)
	}
}

func TestValidate_AllViolationsTogether(t *testing.T) {
	dir := writeFiles(t, map[string]string{"schema.yaml": networkSchema})
	ve := asValidationError(t, validate(t, filepath.Join(dir, "schema.yaml"), false, map[string]any{
		"region":   "eu-west-1",
		"replicas": "three",
		"extra":    true,
	}))
	if !hasViolation(ve, "", "network") {
		t.Errorf("expected missing network, got %+v", ve.Violations)
	}
	if !hasViolation(ve, "/replicas", "integer") {
		t.Errorf("expected type violation at /replicas, got %+v", ve.Violations)
	}
	if !hasViolation(ve, "", "extra") {
		t.Errorf("expected additional property 'extra', got %+v", ve.Violations)
	}
	if len(ve.Violations) < 3 {
		t.Errorf("expected at least 3 violations, got %d", len(ve.Violations))
	}
	for _, v := range ve.Violations {
		if v.KeywordLocation == "" {
			t.Errorf("expected keyword location on every violation, got %+v", v)
		}
	}
}

func TestValidate_OneOfLeavesReported(t *testing.T) {
	dir := writeFiles(t, map[string]string{"schema.yaml": `
type: object
properties:
  size:
    oneOf:
      - { type: integer }
      - { type: string, enum: [small, large] }
`})
	ve := asValidationError(t, validate(t, filepath.Join(dir, "schema.yaml"), false, map[string]any{"size": "medium"}))
	if len(ve.Violations) < 2 {
		t.Fatalf("expected one leaf per oneOf branch, got %+v", ve.Violations)
	}
	for _, v := range ve.Violations {
		if v.InstanceLocation != "/size" {
			t.Errorf("expected all leaves at /size, got %+v", v)
		}
	}
}

// --- 4.3 load failures ---

func TestValidate_LoadFailures(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"unparseable.yaml":   "type: [object\n",
		"badkeyword.yaml":    "type: 42\n",
		"baddialect.yaml":    "$schema: https://example.com/my-dialect\ntype: object\n",
		"brokenref.yaml":     "type: object\nproperties:\n  a: { $ref: ./missing.yaml }\n",
		"remoteref.yaml":     "type: object\nproperties:\n  a: { $ref: 'https://example.com/schemas/tags.json' }\n",
		"nonstringkeys.yaml": "type: object\nproperties:\n  1: { type: string }\n",
	})
	tests := []struct {
		name    string
		file    string
		wantRef string
	}{
		{"missing file", filepath.Join(dir, "nope.yaml"), ""},
		{"unparseable file", filepath.Join(dir, "unparseable.yaml"), ""},
		{"type 42", filepath.Join(dir, "badkeyword.yaml"), ""},
		{"unsupported $schema", filepath.Join(dir, "baddialect.yaml"), "https://example.com/my-dialect"},
		{"broken local ref", filepath.Join(dir, "brokenref.yaml"), "missing.yaml"},
		{"remote ref", filepath.Join(dir, "remoteref.yaml"), "https://example.com/schemas/tags.json"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			le := asLoadError(t, validate(t, tt.file, false, map[string]any{}))
			if le.SchemaFile != tt.file {
				t.Errorf("SchemaFile = %q, want %q", le.SchemaFile, tt.file)
			}
			if tt.wantRef != "" && !strings.Contains(le.Ref, tt.wantRef) {
				t.Errorf("Ref = %q, want it to contain %q (err: %v)", le.Ref, tt.wantRef, le)
			}
			if tt.wantRef == "" && le.Ref != "" {
				t.Errorf("expected root failure without Ref, got Ref %q", le.Ref)
			}
		})
	}
}

// --- 4.4 dialects, formats, types, refs ---

func TestValidate_DefaultDialectIs2020(t *testing.T) {
	dir := writeFiles(t, map[string]string{"schema.yaml": "type: object\nproperties:\n  pair:\n    prefixItems: [ {type: string}, {type: integer} ]\n"})
	err := validate(t, filepath.Join(dir, "schema.yaml"), false, map[string]any{"pair": []any{"a", "b"}})
	ve := asValidationError(t, err)
	if !hasViolation(ve, "/pair/1", "integer") {
		t.Errorf("expected prefixItems applied (2020-12), got %+v", ve.Violations)
	}
}

func TestValidate_Draft07Honored(t *testing.T) {
	// In draft-07, prefixItems is unknown (ignored) and items-as-array is tuple validation.
	dir := writeFiles(t, map[string]string{"schema.yaml": `
$schema: http://json-schema.org/draft-07/schema#
type: object
properties:
  pair:
    prefixItems: [ {type: string}, {type: integer} ]
`})
	if err := validate(t, filepath.Join(dir, "schema.yaml"), false, map[string]any{"pair": []any{"a", "b"}}); err != nil {
		t.Fatalf("expected draft-07 to ignore prefixItems, got %v", err)
	}
}

func TestValidate_FormatAssertion(t *testing.T) {
	dir := writeFiles(t, map[string]string{"schema.yaml": "type: object\nproperties:\n  vpc_cidr: {type: string, format: ipv4}\n"})
	inst := map[string]any{"vpc_cidr": "not-an-ip"}
	if err := validate(t, filepath.Join(dir, "schema.yaml"), false, inst); err != nil {
		t.Fatalf("expected format to be annotation-only by default in 2020-12, got %v", err)
	}
	ve := asValidationError(t, validate(t, filepath.Join(dir, "schema.yaml"), true, inst))
	if !hasViolation(ve, "/vpc_cidr", "ipv4") {
		t.Errorf("expected ipv4 format violation, got %+v", ve.Violations)
	}
}

// Pins the library default documented in design.md: draft-07 asserts format even without the flag.
func TestValidate_Draft07FormatDefaultPinned(t *testing.T) {
	dir := writeFiles(t, map[string]string{"schema.yaml": "$schema: http://json-schema.org/draft-07/schema#\ntype: object\nproperties:\n  vpc_cidr: {type: string, format: ipv4}\n"})
	ve := asValidationError(t, validate(t, filepath.Join(dir, "schema.yaml"), false, map[string]any{"vpc_cidr": "not-an-ip"}))
	if !hasViolation(ve, "/vpc_cidr", "ipv4") {
		t.Errorf("expected draft-07 to assert format by default, got %+v", ve.Violations)
	}
}

func TestValidate_YAMLScalarTypes(t *testing.T) {
	dir := writeFiles(t, map[string]string{"schema.yaml": "type: object\nproperties:\n  replicas: {type: integer}\n  ratio: {type: number}\n  release_date: {type: string}\n"})
	// Values as the YAML library produces them, including a time.Time via a real decode.
	var layer map[string]any
	if err := yamlUnmarshal([]byte("replicas: 3\nratio: 0.5\nrelease_date: 2026-12-02\n"), &layer); err != nil {
		t.Fatal(err)
	}
	if err := validate(t, filepath.Join(dir, "schema.yaml"), false, layer); err != nil {
		t.Fatalf("expected YAML scalars to validate by JSON type, got %v", err)
	}
}

func TestTimesToStrings_RFC3339(t *testing.T) {
	var doc map[string]any
	if err := yamlUnmarshal([]byte("d: 2026-12-02\nts: 2026-12-02T10:00:00.50+02:00\nlist: [2026-12-25]\n"), &doc); err != nil {
		t.Fatal(err)
	}
	got := timesToStrings(doc).(map[string]any)
	if got["d"] != "2026-12-02T00:00:00Z" || got["ts"] != "2026-12-02T10:00:00.5+02:00" {
		t.Errorf("got %#v", got)
	}
	if l := got["list"].([]any); l[0] != "2026-12-25T00:00:00Z" {
		t.Errorf("list = %#v", l)
	}
}

// decodeLayer decodes a layer the way the library does; timestamps reach the validator as time.Time.
func decodeLayer(t *testing.T, src string) map[string]any {
	t.Helper()
	var layer map[string]any
	if err := yamlUnmarshal([]byte(src), &layer); err != nil {
		t.Fatal(err)
	}
	return layer
}

func TestValidate_FormatDateOnUnquotedDates(t *testing.T) {
	const props = "type: object\nproperties:\n  release_date: { type: string, format: date }\n  released_at: { type: string, format: date-time }\n"
	dir := writeFiles(t, map[string]string{
		"schema.yaml":  props,
		"draft07.yaml": "$schema: http://json-schema.org/draft-07/schema#\n" + props,
	})

	t.Run("unquoted date fails format date when asserted", func(t *testing.T) {
		err := validate(t, filepath.Join(dir, "schema.yaml"), true, decodeLayer(t, "release_date: 2026-12-02\n"))
		if ve := asValidationError(t, err); !hasViolation(ve, "/release_date", "") {
			t.Errorf("expected a violation at /release_date, got %+v", ve.Violations)
		}
	})
	t.Run("quoted date passes format date when asserted", func(t *testing.T) {
		if err := validate(t, filepath.Join(dir, "schema.yaml"), true, decodeLayer(t, "release_date: \"2026-12-02\"\n")); err != nil {
			t.Fatalf("expected quoted date to pass, got %v", err)
		}
	})
	t.Run("unquoted timestamp passes format date-time when asserted", func(t *testing.T) {
		if err := validate(t, filepath.Join(dir, "schema.yaml"), true, decodeLayer(t, "released_at: 2026-12-02T10:30:00-05:00\n")); err != nil {
			t.Fatalf("expected unquoted date-time to pass, got %v", err)
		}
	})
	t.Run("unquoted date fails format date under draft-07 without the flag", func(t *testing.T) {
		err := validate(t, filepath.Join(dir, "draft07.yaml"), false, decodeLayer(t, "release_date: 2026-12-02\n"))
		if ve := asValidationError(t, err); !hasViolation(ve, "/release_date", "") {
			t.Errorf("expected a violation at /release_date, got %+v", ve.Violations)
		}
	})
}

func TestValidate_UnquotedDateConstMatchesUnquotedDate(t *testing.T) {
	dir := writeFiles(t, map[string]string{"schema.yaml": "type: object\nproperties:\n  release_date: { const: 2026-12-02 }\n"})
	if err := validate(t, filepath.Join(dir, "schema.yaml"), false, decodeLayer(t, "release_date: 2026-12-02\n")); err != nil {
		t.Fatalf("expected unquoted const date to match unquoted layer date, got %v", err)
	}
}

func TestValidate_LocalRefs(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"blueprint/schema.yaml": `
type: object
properties:
  network: { $ref: ./common/network.yaml }
  tags: { $ref: ../shared/tags.json }
`,
		"blueprint/common/network.yaml": "type: object\nrequired: [vpc_cidr]\n",
		"shared/tags.json":              `{"type":"object","additionalProperties":{"type":"string"}}`,
	})
	schema := filepath.Join(dir, "blueprint", "schema.yaml")
	if err := validate(t, schema, false, map[string]any{"network": map[string]any{"vpc_cidr": "x"}, "tags": map[string]any{"team": "a"}}); err != nil {
		t.Fatalf("expected refs to resolve and pass, got %v", err)
	}
	ve := asValidationError(t, validate(t, schema, false, map[string]any{"network": map[string]any{}, "tags": map[string]any{"team": 1}}))
	if !hasViolation(ve, "/network", "vpc_cidr") || !hasViolation(ve, "/tags/team", "string") {
		t.Errorf("expected violations from both referenced files, got %+v", ve.Violations)
	}
}

func TestValidate_RelativeSchemaPath(t *testing.T) {
	dir := writeFiles(t, map[string]string{"schema.yaml": "type: object\nrequired: [a]\n"})
	t.Chdir(dir)
	if err := validate(t, "schema.yaml", false, map[string]any{"a": 1}); err != nil {
		t.Fatalf("expected relative path to resolve against the working directory, got %v", err)
	}
}
