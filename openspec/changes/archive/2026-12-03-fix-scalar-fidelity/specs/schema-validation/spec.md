## MODIFIED Requirements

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
