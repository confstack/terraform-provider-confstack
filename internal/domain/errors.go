package domain

import (
	"fmt"
	"sort"
	"strings"
)

// MergeConflictError is returned when a deep merge encounters incompatible types at the same path.
type MergeConflictError struct {
	Path        string
	BaseType    string
	OverlayType string
	BaseFile    string
	OverlayFile string
}

func (e *MergeConflictError) Error() string {
	return fmt.Sprintf("merge conflict at path %q: cannot merge %s (from %s) with %s (from %s)",
		e.Path, e.BaseType, e.BaseFile, e.OverlayType, e.OverlayFile)
}

// TemplateNotFoundError is returned when an _inherit directive references a non-existent template.
type TemplateNotFoundError struct {
	EntryPath    string
	TemplateName string
}

func (e *TemplateNotFoundError) Error() string {
	return fmt.Sprintf("entry %q references template %q which does not exist in %q",
		e.EntryPath, e.TemplateName, "_templates")
}

// DuplicateTemplateError is returned when the same template name is defined in multiple _templates blocks.
type DuplicateTemplateError struct {
	TemplateName string
}

func (e *DuplicateTemplateError) Error() string {
	return fmt.Sprintf("template name %q is defined multiple times; template names must be globally unique", e.TemplateName)
}

// TemplateWithInheritError is returned when a template definition contains an _inherit key.
type TemplateWithInheritError struct {
	TemplateName string
	InheritKey   string
}

func (e *TemplateWithInheritError) Error() string {
	return fmt.Sprintf("template %q cannot contain %q; templates must not inherit from other templates",
		e.TemplateName, e.InheritKey)
}

// MissingVariableError is returned when a var() or secret() template function references a key not found in inputs or environment.
type MissingVariableError struct {
	Key      string
	FuncName string
}

func (e *MissingVariableError) Error() string {
	return fmt.Sprintf("template function %s(%q): key not found in provided map or environment variables",
		e.FuncName, e.Key)
}

// ParseError is returned when a configuration file cannot be parsed.
type ParseError struct {
	FilePath string
	Detail   string
	Cause    error
}

func (e *ParseError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("parse error in %q: %s: %v", e.FilePath, e.Detail, e.Cause)
	}
	return fmt.Sprintf("parse error in %q: %s", e.FilePath, e.Detail)
}

func (e *ParseError) Unwrap() error { return e.Cause }

// FileReadError is returned when a file cannot be read.
type FileReadError struct {
	FilePath string
	Cause    error
}

func (e *FileReadError) Error() string {
	return fmt.Sprintf("reading %q: %v", e.FilePath, e.Cause)
}

func (e *FileReadError) Unwrap() error { return e.Cause }

// LayerNotFoundError is returned when a layer file does not exist and on_missing_layer = "error".
type LayerNotFoundError struct {
	LayerPath string
}

func (e *LayerNotFoundError) Error() string {
	return fmt.Sprintf("layer file %q does not exist", e.LayerPath)
}

// NoGlobMatchError is returned when a glob pattern matches zero files and on_missing_layer = "error".
type NoGlobMatchError struct {
	Pattern string
}

func (e *NoGlobMatchError) Error() string {
	return fmt.Sprintf("glob pattern %q matched no files", e.Pattern)
}

// TemplateRenderError is returned when template processing fails.
type TemplateRenderError struct {
	FilePath string
	Detail   string
	Cause    error
}

func (e *TemplateRenderError) Error() string {
	return fmt.Sprintf("template %s error in %q: %v", e.Detail, e.FilePath, e.Cause)
}

func (e *TemplateRenderError) Unwrap() error { return e.Cause }

// SchemaLoadError is returned when the JSON Schema in schema_file (or a document it references)
// cannot be read, parsed, or compiled. It is never governed by on_missing_layer.
type SchemaLoadError struct {
	// SchemaFile is the schema path as supplied by the user.
	SchemaFile string
	// Ref is the referenced URL that failed to load; empty when the root schema itself failed.
	Ref   string
	Cause error
}

func (e *SchemaLoadError) Error() string {
	if e.Ref != "" {
		return fmt.Sprintf("invalid JSON schema %q: cannot load reference %q: %v", e.SchemaFile, e.Ref, e.Cause)
	}
	return fmt.Sprintf("invalid JSON schema %q: %v", e.SchemaFile, e.Cause)
}

func (e *SchemaLoadError) Unwrap() error { return e.Cause }

// SchemaViolation is a single failed assertion found while validating against a JSON Schema.
type SchemaViolation struct {
	// InstanceLocation is a JSON Pointer into the resolved configuration ("" is the root).
	InstanceLocation string
	// KeywordLocation is a JSON Pointer into the schema to the failing keyword.
	KeywordLocation string
	// Message is a human-readable description of the failure.
	Message string
}

// SchemaValidationError is returned when the resolved configuration does not satisfy the schema.
// It carries every violation found, sorted by instance location then keyword location.
type SchemaValidationError struct {
	SchemaFile string
	Violations []SchemaViolation
}

// NewSchemaValidationError builds a SchemaValidationError with violations in deterministic order.
func NewSchemaValidationError(schemaFile string, violations []SchemaViolation) *SchemaValidationError {
	sorted := make([]SchemaViolation, len(violations))
	copy(sorted, violations)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].InstanceLocation != sorted[j].InstanceLocation {
			return sorted[i].InstanceLocation < sorted[j].InstanceLocation
		}
		return sorted[i].KeywordLocation < sorted[j].KeywordLocation
	})
	return &SchemaValidationError{SchemaFile: schemaFile, Violations: sorted}
}

func (e *SchemaValidationError) Error() string {
	var sb strings.Builder
	noun := "violations"
	if len(e.Violations) == 1 {
		noun = "violation"
	}
	fmt.Fprintf(&sb, "configuration does not match schema %q (%d %s):", e.SchemaFile, len(e.Violations), noun)
	for _, v := range e.Violations {
		loc := v.InstanceLocation
		if loc == "" {
			loc = "(root)"
		}
		fmt.Fprintf(&sb, "\n  - %s: %s", loc, v.Message)
		if v.KeywordLocation != "" {
			fmt.Fprintf(&sb, " [schema: %s]", v.KeywordLocation)
		}
	}
	return sb.String()
}
