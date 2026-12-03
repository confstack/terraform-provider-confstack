# schema-validation Specification

## Purpose
Validates the fully resolved configuration against a user-supplied JSON Schema, so a blueprint's
configuration shape is an explicit, enforced contract rather than something inferred from its code.

## Requirements

### Requirement: Optional Schema Validation
The system SHALL validate the resolved configuration against a JSON Schema only when a schema file is
supplied, and SHALL resolve exactly as it does today when none is supplied.

#### Scenario: No schema supplied
- GIVEN a data source with no `schema_file`
- WHEN the data source is read
- THEN no validation runs and the outputs are identical to resolution without this feature

#### Scenario: Conforming configuration
- GIVEN a `schema_file` whose schema the resolved configuration satisfies
- WHEN the data source is read
- THEN the read succeeds and the outputs are unchanged by validation

### Requirement: Validated Configuration Is The Final Resolved Tree
The system SHALL validate the configuration after merging, inheritance, reserved-key stripping, and
secret resolution, using real secret values, so the schema describes exactly what `sensitive_config`
exposes; individual layers SHALL NOT be validated on their own.

#### Scenario: Required key supplied by a later layer
- GIVEN a schema requiring `region`, a base layer without `region`, and an environment layer that sets it
- WHEN the data source is read
- THEN validation passes because the merged configuration contains `region`

#### Scenario: Reserved keys are not visible to the schema
- GIVEN a schema with `additionalProperties: false` at the root and a layer that uses `_templates` and `_inherit`
- WHEN the data source is read
- THEN validation passes because the reserved keys were stripped before validation

#### Scenario: Secrets are validated with their real values
- GIVEN a schema declaring `db.password` as `type: string` with `minLength: 12`, and a layer setting `password: {{ secret "DB_PASS" }}` where the secret is `correcthorsebattery`
- WHEN the data source is read
- THEN validation passes because the real value is checked, not the 11-character `(sensitive)` placeholder, which would fail `minLength: 12`

#### Scenario: A whole-value secret is validated as a string
- GIVEN a schema declaring `db.port` as `integer` and a layer setting `port: {{ secret "DB_PORT" }}` where the secret is `5432`
- WHEN the data source is read
- THEN the read fails with a `SchemaValidationError` at `/db/port` reporting a string where an integer is required, because secret values currently resolve as strings

### Requirement: Schema Document Formats
The system SHALL accept a schema written in JSON or YAML, in files with the `.json`, `.yaml`, or
`.yml` extension.

#### Scenario: YAML schema
- GIVEN a `schema_file` pointing at a `schema.yaml` written in YAML
- WHEN the data source is read
- THEN the schema is loaded and applied as if it were the equivalent JSON document

#### Scenario: JSON schema
- GIVEN a `schema_file` pointing at a `schema.json`
- WHEN the data source is read
- THEN the schema is loaded and applied

### Requirement: Schema Dialect Selection
The system SHALL validate under JSON Schema draft 2020-12 when the schema declares no `$schema`, and
SHALL honor a `$schema` that declares draft-04, draft-06, draft-07, 2019-09, or 2020-12.

#### Scenario: No $schema declared
- GIVEN a schema without `$schema` that uses `prefixItems`
- WHEN the data source is read
- THEN `prefixItems` is applied with its 2020-12 meaning

#### Scenario: Draft-07 declared
- GIVEN a schema declaring `$schema: http://json-schema.org/draft-07/schema#`
- WHEN the data source is read
- THEN the schema is validated with draft-07 semantics

#### Scenario: Unsupported dialect
- GIVEN a schema declaring a `$schema` URI that is not a supported dialect
- WHEN the data source is read
- THEN the read fails with a `SchemaLoadError`

### Requirement: Format Keyword Handling
The system SHALL treat `format` according to the JSON Schema default for the active dialect unless
`schema_format_assertion` is `true`, in which case every known `format` SHALL be enforced. An
unquoted YAML date reaches validation as an RFC 3339 date-time string (see "Timestamps Become RFC
3339 Strings"), so it does not satisfy `format: date` wherever `format` is enforced; a quoted date does.

#### Scenario: Format is an annotation by default
- GIVEN a 2020-12 schema declaring `vpc_cidr` with `format: ipv4`, a resolved value of `not-an-ip`, and `schema_format_assertion` unset
- WHEN the data source is read
- THEN validation passes

#### Scenario: Format assertion enabled
- GIVEN a 2020-12 schema declaring `vpc_cidr` with `format: ipv4`, a resolved value of `not-an-ip`, and `schema_format_assertion = true`
- WHEN the data source is read
- THEN the read fails with a `SchemaValidationError` reporting the `format` violation at `/vpc_cidr`

#### Scenario: Unquoted date fails format date when format is asserted
- GIVEN a 2020-12 schema declaring `release_date` with `type: string` and `format: date`, a layer setting `release_date: 2026-12-02` without quotes, and `schema_format_assertion = true`
- WHEN the data source is read
- THEN the read fails with a `SchemaValidationError` reporting the `format` violation at `/release_date`

#### Scenario: Quoted date passes format date when format is asserted
- GIVEN a 2020-12 schema declaring `release_date` with `type: string` and `format: date`, a layer setting `release_date: "2026-12-02"` with quotes, and `schema_format_assertion = true`
- WHEN the data source is read
- THEN validation passes

#### Scenario: Unquoted date fails format date under draft-07 without the flag
- GIVEN a schema declaring `$schema: http://json-schema.org/draft-07/schema#` and `release_date` with `type: string` and `format: date`, a layer setting `release_date: 2026-12-02` without quotes, and `schema_format_assertion` unset
- WHEN the data source is read
- THEN the read fails with a `SchemaValidationError` reporting the `format` violation at `/release_date`

### Requirement: Unknown Keys Follow The Schema
The system SHALL reject keys not described by the schema only when the schema itself forbids them,
and SHALL NOT impose any strictness the schema does not declare.

#### Scenario: Open object accepts an unknown key
- GIVEN a schema whose root object does not set `additionalProperties` and a layer setting `regoin: eu-west-1`
- WHEN the data source is read
- THEN validation passes

#### Scenario: Closed object rejects a typo
- GIVEN a schema whose root object sets `additionalProperties: false` and lists `region`, and a layer setting `regoin: eu-west-1`
- WHEN the data source is read
- THEN the read fails with a `SchemaValidationError` naming `regoin` as a disallowed property

### Requirement: All Violations Reported Together
The system SHALL report every violation found in one validation pass as a single error, each entry
identifying the instance location as a JSON Pointer, the failing keyword, and a human-readable
message.

#### Scenario: Several violations at once
- GIVEN a resolved configuration that is missing a required key, has a string where an integer is required, and contains a disallowed property
- WHEN the data source is read
- THEN the read fails with one `SchemaValidationError` listing all three violations, each with its JSON Pointer location

#### Scenario: Nested location
- GIVEN a schema requiring `network.vpc_cidr` and a configuration whose `network` map lacks it
- WHEN the data source is read
- THEN the violation is reported at `/network`

### Requirement: Secret Values Never Appear In Validation Errors
The system SHALL redact secret values from validation error messages, so that a violation at, or
containing, a secret-bearing value never discloses that value.

#### Scenario: Secret fails a pattern
- GIVEN a schema with a `pattern` on `db.password` and a secret value for it that does not match
- WHEN the data source is read
- THEN the read fails with a `SchemaValidationError` at `/db/password` whose message does not contain the secret value

#### Scenario: Secret embedded in a failing value
- GIVEN a `db.url` of `postgres://app:{{ secret "DB_PASS" }}@host/db` that violates an `enum`
- WHEN the data source is read
- THEN the reported message shows `(sensitive)` in place of the secret value

### Requirement: Local-Only Schema References
The system SHALL resolve `$ref` to local files relative to the directory of the schema file that
contains the reference, and SHALL refuse to load references over the network.

#### Scenario: Sibling file reference
- GIVEN a schema containing `$ref: ./common/network.yaml` and that file existing next to it
- WHEN the data source is read
- THEN the referenced schema is loaded and applied

#### Scenario: Reference outside the schema directory
- GIVEN a schema containing `$ref: ../shared/tags.json` and that file existing
- WHEN the data source is read
- THEN the referenced schema is loaded and applied

#### Scenario: Remote reference
- GIVEN a schema containing `$ref: https://example.com/schemas/tags.json`
- WHEN the data source is read
- THEN the read fails with a `SchemaLoadError` and no network request is made

#### Scenario: Broken local reference
- GIVEN a schema containing `$ref: ./missing.yaml` where that file does not exist
- WHEN the data source is read
- THEN the read fails with a `SchemaLoadError` naming the unresolved reference

### Requirement: Unusable Schema Always Fails
The system SHALL fail the read with a `SchemaLoadError` when the schema file is missing, unreadable,
not valid JSON or YAML, not a JSON Schema object or boolean, or does not compile, regardless of
`on_missing_layer`.

#### Scenario: Missing schema file
- GIVEN `schema_file` pointing at a path that does not exist and `on_missing_layer = "skip"`
- WHEN the data source is read
- THEN the read fails with a `SchemaLoadError`

#### Scenario: Malformed schema
- GIVEN a schema file containing `type: 42`
- WHEN the data source is read
- THEN the read fails with a `SchemaLoadError`, distinct from a `SchemaValidationError`

#### Scenario: Unparseable schema file
- GIVEN a schema file that is not valid YAML or JSON
- WHEN the data source is read
- THEN the read fails with a `SchemaLoadError` identifying the schema file

### Requirement: Scalar Types Survive Validation
The system SHALL validate YAML scalars by their JSON type (string, integer, number, boolean, null),
including values YAML could read as dates or timestamps, without failing on a type the schema
validator does not recognize. A timestamp is validated as the RFC 3339 string the system converts it
to, in the layer and in the schema file alike.

#### Scenario: Integer from YAML
- GIVEN a schema declaring `replicas` as `integer` and a layer setting `replicas: 3`
- WHEN the data source is read
- THEN validation passes

#### Scenario: Timestamp-like scalar
- GIVEN a schema declaring `release_date` as `string` and a layer setting `release_date: 2026-12-02` without quotes
- WHEN the data source is read
- THEN validation passes and the value is treated as a string

#### Scenario: Unquoted date in the schema file matches an unquoted date in a layer
- GIVEN a schema declaring `release_date` with `const: 2026-12-02` without quotes, and a layer setting `release_date: 2026-12-02` without quotes
- WHEN the data source is read
- THEN validation passes
