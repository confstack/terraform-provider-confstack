## Why

Terraform blueprints built on confstack each define their own YAML configuration shape, and today
that shape lives only implicitly in the HCL that consumes it: to learn what keys a blueprint expects
you have to read its code, and a misspelled or invented key (`regoin: eu-west-1`) merges silently and
is ignored downstream. Letting a blueprint ship a JSON Schema for its resolved configuration turns
that implicit shape into an explicit, versioned contract that documents the blueprint, is enforced at
`terraform plan`, and is the same file an IDE can use for completion while editing layers.

## What Changes

- New optional `schema_file` attribute on `confstack_layered_config`: a path to a JSON Schema
  document, written in JSON or YAML (`.json`, `.yaml`, `.yml`). When unset, behavior is unchanged.
- New optional `schema_format_assertion` attribute (bool, default `false`): when `true`, the `format`
  keyword is enforced as an assertion; when `false`, it follows the JSON Schema default for the
  dialect (annotation-only in 2019-09 / 2020-12).
- After secrets are resolved and before flattening, the fully resolved configuration (with real
  secret values) is validated against the schema. Draft 2020-12 is the default dialect; a schema
  declaring `$schema` for draft-04, -06, -07 or 2019-09 is validated under that dialect.
- Every violation is reported at once, in a single error diagnostic, each with its JSON Pointer
  location and the keyword that failed. Secret values never appear in validation messages.
- `$ref` resolves only to local files, relative to the schema file; remote (`http`/`https`)
  references are rejected.
- A missing, unreadable, or invalid schema always fails the read, independent of `on_missing_layer`.
- Unknown keys are rejected only when the schema says so (`additionalProperties: false` /
  `unevaluatedProperties: false`); the provider adds no strictness of its own. Documentation and a new
  example recommend closing objects, and show the `# yaml-language-server: $schema=...` convention
  so the same schema drives IDE validation.
- New domain errors: `SchemaLoadError` (the schema itself is unusable) and `SchemaValidationError`
  (the resolved config does not conform).

No breaking changes: both attributes are optional and default to current behavior.

## Capabilities

### New Capabilities
- `schema-validation`: validating the resolved configuration against a user-supplied JSON Schema —
  schema loading (formats, dialects, local `$ref`), when validation runs, `format` handling, error
  reporting, and secret redaction in validation errors.

### Modified Capabilities
- `terraform-data-source`: the `Input Attributes` requirement gains the optional `schema_file` and
  `schema_format_assertion` attributes.

## Impact

- **Layers touched**: `domain/` (new error types, validation request/violation types — still zero
  external dependencies), `port/output/` (new `SchemaValidator` port), `usecase/resolver.go` (new
  pipeline step between secret resolution and flattening), `adapter/driven/jsonschema/` (new driven
  adapter wrapping the validation library), `adapter/driving/terraform/` (schema attributes and
  dependency injection). Dependencies still point inward: only the new driven adapter imports the
  third-party validator; the domain and use case see only the port.
- **Dependencies**: `go.mod` gains `github.com/santhosh-tekuri/jsonschema/v6` and, transitively,
  `golang.org/x/text`. Go version floor is unchanged.
- **Docs**: `docs/` regenerated for the new attributes; README gains a schema-validation section;
  new example under `examples/data-sources/confstack_layered_config/schema-validation/`.
- **Release**: a `feat:` change — release-please will cut a minor release.
