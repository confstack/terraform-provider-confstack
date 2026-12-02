## 1. Dependencies

- [x] 1.1 Add `github.com/santhosh-tekuri/jsonschema/v6` with `go get` and `go mod tidy`; verify `go.mod` lists it, `golang.org/x/text` appears (indirect is fine), the `go` directive is unchanged, and `make build` succeeds

## 2. Domain

- [x] 2.1 Add `SchemaFile` and `SchemaFormatAssertion` to `domain.ResolveRequest` and a new `domain.SchemaValidationRequest` (design D2); verify `go build ./internal/domain/...` and that `internal/domain` still imports only the standard library (`go list -deps ./internal/domain | grep -v '^[a-z]*$'` shows only the module's own packages)
- [x] 2.2 Add `SchemaLoadError`, `SchemaViolation`, and `SchemaValidationError` to `internal/domain/errors.go`, with `Error()` rendering a header plus one line per violation, sorted by instance then keyword location (design D2); verify with table tests in `errors_test.go` covering root-level `""` location, multiple violations, and deterministic ordering
- [x] 2.3 Add `domain.RedactValues(msg string, secrets []string) string` (design D7): longest-first replacement, empty values ignored; verify with unit tests for an exact match, a secret embedded in a URL, overlapping secrets (one a substring of another), and an empty secret

## 3. Output port

- [x] 3.1 Add `internal/port/output/schema.go` with the `SchemaValidator` interface (design D2); verify `go build ./internal/port/...`

## 4. Driven adapter: `adapter/driven/jsonschema`

- [x] 4.1 Implement the file-only URL loader: `file://` → read → yaml.v3 decode → JSON round-trip normalization (design D4, D5); any other scheme returns an error; verify with unit tests loading a `.json` and a `.yaml` document and rejecting an `https://` URL without network access
- [x] 4.2 Implement `Validator.Validate`: resolve `SchemaFile` to an absolute `file://` URL, configure `DefaultDraft(2020-12)`, `UseLoader`, and `AssertFormat()` only when requested, compile, normalize the instance (D5), validate, and map failures to `SchemaLoadError` / `SchemaValidationError` with leaf violations (D6); verify with unit tests for: conforming instance, missing required key reported at the parent pointer, `additionalProperties: false` naming the extra key, several violations reported together, `oneOf` leaves reported
- [x] 4.3 Cover loading failures in unit tests: missing file, unparseable file, `type: 42`, unsupported `$schema` URI, broken local `$ref`, remote `$ref`; verify each returns `*domain.SchemaLoadError` (via `errors.As`) and never a `SchemaValidationError`
- [x] 4.4 Cover dialect and type handling in unit tests: no `$schema` applies 2020-12 `prefixItems`; draft-07 `$schema` honored; `format: ipv4` passes by default and fails with assertion on; draft-07 `format` behavior without the flag pinned by a test (design risk); `replicas: 3` validates as `integer`; unquoted `release_date: 2026-12-02` validates as `string`; `$ref` to `./common/x.yaml` and `../shared/y.json` resolve

## 5. Use case

- [x] 5.1 Inject `SchemaValidator` into `usecase.NewResolver` and add the validation step between `ResolveSecrets` and `Flatten`, validating the `full` tree only when `SchemaFile` is set (design D1); verify with `resolver_test.go` cases using a fake validator: not called when `SchemaFile` is empty, called with the unredacted tree when set, outputs unchanged on success, error returned and no result on failure
- [x] 5.2 Redact violation messages with `domain.RedactValues` using the real values from the sentinel map before returning the error (design D7); verify with a `resolver_test.go` case where the fake validator echoes a secret value and the returned error contains `(sensitive)` and not the value

## 6. Driving adapter: Terraform

- [x] 6.1 Add `schema_file` (optional string) and `schema_format_assertion` (optional bool, default false) to the data source schema in `data_config.go` with descriptions, and map them into `ResolveRequest`; verify with `data_config_test.go` schema assertions
- [x] 6.2 Choose the diagnostic summary by error type (`Invalid JSON Schema` / `Configuration does not match schema`) with `Error()` as detail (design D8); verify with a `data_config_test.go` case per error type
- [x] 6.3 Wire the `jsonschema` adapter into the resolver built in `LayeredConfigDataSource.Configure` (`data_config.go`, where the existing adapters are injected); verify with `TestLayeredConfigDataSourceConfigure` and `make build`

## 7. Behavioral and acceptance tests

- [x] 7.1 Add BDD specs in `tests/bdd/schema_validation_test.go` with fixtures in `tests/bdd/testdata/schema_validation/` covering the spec scenarios: required key satisfied by a later layer, reserved keys stripped before validation, secret validated by real value (`minLength: 12` passes where `(sensitive)` would fail) and redacted in errors, a whole-value secret rejected by `type: integer` (secrets currently resolve as strings), typo rejected by a closed object and accepted by an open one, all violations reported together; verify with `go test ./tests/bdd/... -v -ginkgo.focus "Schema Validation"`
- [x] 7.2 Add e2e acceptance tests in `tests/e2e/schema_validation_test.go` with HCL in `tests/e2e/testdata/schema_validation/`: a passing config using `schema_file = "${path.module}/schema.yaml"`, an `ExpectError` for a violation, an `ExpectError` for a missing schema with `on_missing_layer = "skip"`, and `schema_format_assertion = true` rejecting a bad `ipv4`; verify with `TF_ACC=1 go test ./tests/e2e/... -v -run TestAccSchemaValidation`

## 8. Documentation and examples

- [x] 8.1 Add `examples/data-sources/confstack_layered_config/schema-validation/` with `main.tf`, layers, a `schema.yaml` that closes every object with `additionalProperties: false`, a shared fragment referenced by `$ref`, and the `# yaml-language-server: $schema=../schema.yaml` modeline in each layer; verify `tofu plan` in that directory (provider via `dev_overrides` to `bin/`) succeeds with a 12+ character `db_password` and fails with "Configuration does not match schema" for a shorter one
- [x] 8.2 Add a "Schema validation" section to `README.md`: the two attributes in the input table, what is validated (merged tree, real secrets), that secret-fed fields resolve as strings and need `type: string`, dialect default and `$schema`, `format` and the flag, closing objects, local-only `$ref`, error types, the IDE modeline convention and its caveat that the IDE validates single layers; add the new example to the examples table; verify by reading the rendered section against the spec scenarios
- [x] 8.3 Add `SchemaLoadError` and `SchemaValidationError` to the Domain Errors table and the new step to the Resolution Pipeline list in `CLAUDE.md`; verify both mention the new step's position (after secrets, before flatten)
- [x] 8.4 Run `make generate` and check in the regenerated `docs/`; verify `git diff --stat docs/` shows the data source page updated with `schema_file` and `schema_format_assertion`

## 9. Final verification

- [x] 9.1 Run `make lint test bdd` and `make e2e` (with OpenTofu: `TF_ACC_TERRAFORM_PATH=$(which tofu) TF_ACC_PROVIDER_NAMESPACE=hashicorp`); verify all pass with no lint findings
- [x] 9.2 Run `openspec validate add-schema-validation --strict`; verify it reports the change as valid
