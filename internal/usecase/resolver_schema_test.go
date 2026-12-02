package usecase_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/confstack/terraform-provider-confstack/internal/adapter/driven/filesystem"
	"github.com/confstack/terraform-provider-confstack/internal/adapter/driven/logging"
	tmplAdapter "github.com/confstack/terraform-provider-confstack/internal/adapter/driven/template"
	yamlAdapter "github.com/confstack/terraform-provider-confstack/internal/adapter/driven/yaml"
	"github.com/confstack/terraform-provider-confstack/internal/domain"
	"github.com/confstack/terraform-provider-confstack/internal/usecase"
)

// fakeValidator records the request it receives and returns a preconfigured result.
type fakeValidator struct {
	calls  int
	got    domain.SchemaValidationRequest
	result func(req domain.SchemaValidationRequest) error
}

func (f *fakeValidator) Validate(_ context.Context, req domain.SchemaValidationRequest) error {
	f.calls++
	f.got = req
	if f.result == nil {
		return nil
	}
	return f.result(req)
}

func newResolverWithValidator(v *fakeValidator) *usecase.Resolver {
	return usecase.NewResolver(
		filesystem.NewReader(),
		yamlAdapter.NewParser(),
		tmplAdapter.NewEngine(),
		logging.NewNopLogger(),
		filesystem.NewExpander(),
		v,
	)
}

const secretLayer = `
db:
  host: localhost
  password: {{ secret "DB_PASS" }}
  url: postgres://app:{{ secret "DB_PASS" }}@localhost/db
`

func secretRequest(t *testing.T, path string, opts ...func(*domain.ResolveRequest)) domain.ResolveRequest {
	t.Helper()
	opts = append([]func(*domain.ResolveRequest){domain.WithSecrets(map[string]string{"DB_PASS": "hunter2"})}, opts...)
	req, err := domain.NewResolveRequest([]string{path}, opts...)
	if err != nil {
		t.Fatal(err)
	}
	return req
}

func TestResolver_Schema_NotCalledWithoutSchemaFile(t *testing.T) {
	path := writeTestFile(t, t.TempDir(), "base.yaml", secretLayer)
	v := &fakeValidator{}
	if _, err := newResolverWithValidator(v).Resolve(context.Background(), secretRequest(t, path)); err != nil {
		t.Fatal(err)
	}
	if v.calls != 0 {
		t.Errorf("expected validator not to be called, got %d calls", v.calls)
	}
}

func TestResolver_Schema_ValidatesUnredactedTree(t *testing.T) {
	path := writeTestFile(t, t.TempDir(), "base.yaml", secretLayer)
	v := &fakeValidator{}
	req := secretRequest(t, path, domain.WithSchemaFile("schema.yaml"), domain.WithSchemaFormatAssertion(true))

	result, err := newResolverWithValidator(v).Resolve(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if v.calls != 1 {
		t.Fatalf("expected exactly one validation, got %d", v.calls)
	}
	if v.got.SchemaFile != "schema.yaml" || !v.got.AssertFormat {
		t.Errorf("unexpected request: %+v", v.got)
	}
	db := v.got.Instance["db"].(map[string]any)
	if db["password"] != "hunter2" {
		t.Errorf("expected validator to see the real secret, got %v", db["password"])
	}
	if result.Output["db"].(map[string]any)["password"] != "(sensitive)" {
		t.Errorf("expected redacted Output unchanged by validation")
	}
	if _, ok := result.FlatOutput["db.host"]; !ok {
		t.Errorf("expected FlatOutput to be computed after successful validation")
	}
}

func TestResolver_Schema_FailureReturnsNoResult(t *testing.T) {
	path := writeTestFile(t, t.TempDir(), "base.yaml", secretLayer)
	v := &fakeValidator{result: func(domain.SchemaValidationRequest) error {
		return domain.NewSchemaValidationError("schema.yaml", []domain.SchemaViolation{{InstanceLocation: "/db", Message: "missing property 'port'"}})
	}}
	result, err := newResolverWithValidator(v).Resolve(context.Background(), secretRequest(t, path, domain.WithSchemaFile("schema.yaml")))
	if result != nil {
		t.Errorf("expected no result on validation failure")
	}
	var ve *domain.SchemaValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("expected SchemaValidationError, got %T: %v", err, err)
	}
}

func TestResolver_Schema_LoadErrorPassesThrough(t *testing.T) {
	path := writeTestFile(t, t.TempDir(), "base.yaml", secretLayer)
	v := &fakeValidator{result: func(domain.SchemaValidationRequest) error {
		return &domain.SchemaLoadError{SchemaFile: "schema.yaml", Cause: errors.New("no such file")}
	}}
	_, err := newResolverWithValidator(v).Resolve(context.Background(), secretRequest(t, path, domain.WithSchemaFile("schema.yaml")))
	var le *domain.SchemaLoadError
	if !errors.As(err, &le) {
		t.Fatalf("expected SchemaLoadError, got %T: %v", err, err)
	}
}

func TestResolver_Schema_RedactsSecretsInViolations(t *testing.T) {
	path := writeTestFile(t, t.TempDir(), "base.yaml", secretLayer)
	// The fake echoes values from the instance, as a real validator does for pattern/enum failures.
	v := &fakeValidator{result: func(req domain.SchemaValidationRequest) error {
		db := req.Instance["db"].(map[string]any)
		return domain.NewSchemaValidationError("schema.yaml", []domain.SchemaViolation{
			{InstanceLocation: "/db/password", Message: "'" + db["password"].(string) + "' does not match pattern"},
			{InstanceLocation: "/db/url", Message: "'" + db["url"].(string) + "' is not one of [...]"},
		})
	}}
	_, err := newResolverWithValidator(v).Resolve(context.Background(), secretRequest(t, path, domain.WithSchemaFile("schema.yaml")))
	if err == nil {
		t.Fatal("expected error")
	}
	msg := err.Error()
	if strings.Contains(msg, "hunter2") {
		t.Fatalf("secret value leaked in error: %s", msg)
	}
	if !strings.Contains(msg, "'(sensitive)' does not match pattern") || !strings.Contains(msg, "postgres://app:(sensitive)@localhost/db") {
		t.Errorf("expected redacted messages, got:\n%s", msg)
	}
}
