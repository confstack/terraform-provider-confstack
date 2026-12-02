package output

import (
	"context"

	"github.com/confstack/terraform-provider-confstack/internal/domain"
)

// SchemaValidator validates a resolved configuration against a JSON Schema.
// It returns nil when the instance conforms, *domain.SchemaLoadError when the schema (or a
// document it references) cannot be loaded or compiled, and *domain.SchemaValidationError
// carrying every violation when the instance does not conform.
type SchemaValidator interface {
	Validate(ctx context.Context, req domain.SchemaValidationRequest) error
}
