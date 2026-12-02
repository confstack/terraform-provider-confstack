package domain_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/confstack/terraform-provider-confstack/internal/domain"
)

func TestSchemaLoadError_Message(t *testing.T) {
	cause := errors.New("boom")

	root := &domain.SchemaLoadError{SchemaFile: "schema.yaml", Cause: cause}
	if msg := root.Error(); !strings.Contains(msg, `"schema.yaml"`) || !strings.Contains(msg, "boom") || strings.Contains(msg, "reference") {
		t.Errorf("unexpected root load error message: %q", msg)
	}
	if !errors.Is(root, cause) {
		t.Error("expected Unwrap to return cause")
	}

	ref := &domain.SchemaLoadError{SchemaFile: "schema.yaml", Ref: "file:///x/missing.yaml", Cause: cause}
	if msg := ref.Error(); !strings.Contains(msg, "file:///x/missing.yaml") {
		t.Errorf("expected ref in message, got %q", msg)
	}
}

func TestSchemaValidationError_SortedAndRendered(t *testing.T) {
	err := domain.NewSchemaValidationError("schema.yaml", []domain.SchemaViolation{
		{InstanceLocation: "/network", KeywordLocation: "/properties/network/required", Message: "missing property 'vpc_cidr'"},
		{InstanceLocation: "", KeywordLocation: "/additionalProperties", Message: "additional property 'regoin' not allowed"},
		{InstanceLocation: "/network", KeywordLocation: "/properties/network/additionalProperties", Message: "additional property 'x' not allowed"},
	})

	wantOrder := []string{"", "/network", "/network"}
	for i, v := range err.Violations {
		if v.InstanceLocation != wantOrder[i] {
			t.Fatalf("violation %d: got location %q, want %q", i, v.InstanceLocation, wantOrder[i])
		}
	}
	if err.Violations[1].KeywordLocation != "/properties/network/additionalProperties" {
		t.Errorf("expected keyword location as tie-breaker, got %q", err.Violations[1].KeywordLocation)
	}

	msg := err.Error()
	for _, want := range []string{`"schema.yaml"`, "3 violations", "(root): additional property 'regoin'", "/network: missing property 'vpc_cidr'", "[schema: /additionalProperties]"} {
		if !strings.Contains(msg, want) {
			t.Errorf("expected %q in message:\n%s", want, msg)
		}
	}
}

func TestSchemaValidationError_Deterministic(t *testing.T) {
	vs := []domain.SchemaViolation{
		{InstanceLocation: "/b", Message: "b"},
		{InstanceLocation: "/a", Message: "a"},
	}
	reversed := []domain.SchemaViolation{vs[1], vs[0]}
	if domain.NewSchemaValidationError("s", vs).Error() != domain.NewSchemaValidationError("s", reversed).Error() {
		t.Error("expected identical messages regardless of input order")
	}
}

func TestSchemaValidationError_SingularNoun(t *testing.T) {
	msg := domain.NewSchemaValidationError("s", []domain.SchemaViolation{{Message: "m"}}).Error()
	if !strings.Contains(msg, "(1 violation)") {
		t.Errorf("expected singular noun, got %q", msg)
	}
}
