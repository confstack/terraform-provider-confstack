// Package jsonschema implements port/output.SchemaValidator using
// github.com/santhosh-tekuri/jsonschema/v6.
package jsonschema

import (
	"context"
	"errors"
	"fmt"

	"github.com/confstack/terraform-provider-confstack/internal/domain"
	sjs "github.com/santhosh-tekuri/jsonschema/v6"
)

// Validator implements port/output.SchemaValidator.
type Validator struct{}

// NewValidator returns a new JSON Schema Validator.
func NewValidator() *Validator {
	return &Validator{}
}

// Validate compiles the schema in req.SchemaFile and validates req.Instance against it.
// The schema is compiled on every call; data source reads are infrequent and this keeps the
// adapter stateless.
func (v *Validator) Validate(_ context.Context, req domain.SchemaValidationRequest) error {
	rootURL, err := pathToFileURL(req.SchemaFile)
	if err != nil {
		return &domain.SchemaLoadError{SchemaFile: req.SchemaFile, Cause: err}
	}

	c := sjs.NewCompiler()
	c.UseLoader(fileLoader{})
	c.DefaultDraft(sjs.Draft2020)
	if req.AssertFormat {
		c.AssertFormat()
	}

	schema, err := c.Compile(rootURL)
	if err != nil {
		return loadError(req.SchemaFile, rootURL, err)
	}

	instance, err := toJSONValue(req.Instance)
	if err != nil {
		return fmt.Errorf("configuration cannot be represented as JSON for schema validation: %w", err)
	}

	err = schema.Validate(instance)
	if err == nil {
		return nil
	}
	var ve *sjs.ValidationError
	if !errors.As(err, &ve) {
		return fmt.Errorf("validating against schema %q: %w", req.SchemaFile, err)
	}
	var violations []domain.SchemaViolation
	collectLeaves(*ve.DetailedOutput(), &violations)
	return domain.NewSchemaValidationError(req.SchemaFile, violations)
}

// loadError maps a compile failure to a SchemaLoadError, naming the reference that failed when
// it is not the root schema itself.
func loadError(schemaFile, rootURL string, err error) error {
	var le *sjs.LoadURLError
	if errors.As(err, &le) {
		ref := le.URL
		if ref == rootURL {
			ref = ""
		}
		return &domain.SchemaLoadError{SchemaFile: schemaFile, Ref: ref, Cause: le.Err}
	}
	return &domain.SchemaLoadError{SchemaFile: schemaFile, Cause: err}
}

// collectLeaves appends one violation per leaf of the detailed output tree. Inner nodes are
// combinators ($ref, allOf, properties, ...) whose leaves carry the actual failed assertions.
func collectLeaves(unit sjs.OutputUnit, out *[]domain.SchemaViolation) {
	if len(unit.Errors) == 0 {
		if unit.Error == nil {
			return
		}
		*out = append(*out, domain.SchemaViolation{
			InstanceLocation: unit.InstanceLocation,
			KeywordLocation:  unit.KeywordLocation,
			Message:          unit.Error.String(),
		})
		return
	}
	for _, child := range unit.Errors {
		collectLeaves(child, out)
	}
}
