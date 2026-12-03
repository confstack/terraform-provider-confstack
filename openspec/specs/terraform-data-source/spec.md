# terraform-data-source Specification

## Purpose
Exposes the resolution pipeline to Terraform as the read-only `confstack_layered_config` data source,
defining its attribute contract and how resolved values become Terraform values.

## Requirements

### Requirement: Read-Only Provider Surface
The provider SHALL expose exactly one data source, `confstack_layered_config`, and SHALL expose no
managed resources.

#### Scenario: Provider registration
- GIVEN a Terraform configuration that loads the provider
- WHEN the provider is initialized
- THEN `confstack_layered_config` is available and no resource types are registered

### Requirement: Input Attributes
The data source SHALL accept a required `layers` list of strings and the optional attributes
`on_missing_layer`, `variables`, `secrets`, `flat_separator`, `schema_file`, and
`schema_format_assertion`, applying the pipeline defaults when an optional attribute is null or
unknown.

#### Scenario: Only layers supplied
- GIVEN a data source block that sets `layers` and nothing else
- WHEN the data source is read
- THEN resolution uses `on_missing_layer = "error"` and `flat_separator = "."`, and no schema validation runs

#### Scenario: Secrets are marked sensitive
- GIVEN a data source block that sets the `secrets` map
- WHEN Terraform renders the plan
- THEN the map is treated as sensitive and its values are not displayed

#### Scenario: Invalid input is surfaced as a diagnostic
- GIVEN an `on_missing_layer` value that is not supported
- WHEN the data source is read
- THEN the read fails with an error diagnostic rather than a panic

#### Scenario: Schema file supplied
- GIVEN a data source block that sets `schema_file = "${path.module}/schema.yaml"`
- WHEN the data source is read
- THEN the resolved configuration is validated against that schema before any output is computed

#### Scenario: Format assertion defaults to off
- GIVEN a data source block that sets `schema_file` but not `schema_format_assertion`
- WHEN the data source is read
- THEN validation runs with `schema_format_assertion = false`

#### Scenario: Validation failure is surfaced as a diagnostic
- GIVEN a resolved configuration that violates the schema in `schema_file`
- WHEN the data source is read
- THEN the read fails with a single error diagnostic listing every violation, and no output attributes are set

### Requirement: Output Attributes
The data source SHALL compute `config`, `sensitive_config`, `flat_config`, `loaded_layers`, and
`secret_paths`, marking `sensitive_config` sensitive.

#### Scenario: Redacted versus plaintext outputs
- GIVEN a layer that renders `{{ secret "DB_PASS" }}`
- WHEN the data source is read
- THEN `config` shows `(sensitive)` at that path and `sensitive_config` carries the real value

#### Scenario: Loaded layers reflect what was read
- GIVEN a `layers` list where globs expanded and one entry was skipped
- WHEN the data source is read
- THEN `loaded_layers` lists the files actually read, in merge order

### Requirement: Dynamic Value Mapping
The data source SHALL convert the resolved map into a Terraform dynamic value. Maps SHALL be
represented as objects, and lists as tuples so that mixed element types are allowed. Every number
SHALL be a Terraform number. An integer SHALL arrive with exactly the value the parser produced, for
any signed or unsigned 64-bit value. A floating-point value SHALL arrive as the shortest decimal that
identifies it (the decimal text Go's `strconv.FormatFloat(f, 'g', -1, 64)` produces), so that a
written `1.1` is the Terraform number 1.1 rather than its binary approximation. Positive and negative
infinity SHALL arrive as infinite Terraform numbers.

#### Scenario: Mixed-type list
- GIVEN a resolved list holding a string and a number
- WHEN it is converted to a Terraform value
- THEN it becomes a tuple and the read succeeds

#### Scenario: Empty list
- GIVEN a resolved value that is an empty list
- WHEN it is converted to a Terraform value
- THEN it becomes an empty tuple

#### Scenario: Null value
- GIVEN a resolved value that is null
- WHEN it is converted to a Terraform value
- THEN it becomes a Terraform null dynamic value

#### Scenario: Large integer is exact
- GIVEN a layer containing `big_id: 123456789012345678` without quotes
- WHEN the data source is read
- THEN `config.big_id` is exactly the Terraform number 123456789012345678 and `flat_config["big_id"]` is `"123456789012345678"`

#### Scenario: Largest unsigned 64-bit integer is a number
- GIVEN a layer containing `max: 18446744073709551615` without quotes
- WHEN the data source is read
- THEN `config.max` is exactly the Terraform number 18446744073709551615, not a string

#### Scenario: Decimal arrives as written
- GIVEN a layer containing `version: 1.10` without quotes
- WHEN the data source is read
- THEN `config.version` is exactly the Terraform number 1.1, equal to the HCL literal `1.1`

#### Scenario: Infinity
- GIVEN a layer containing `limit: .inf` without quotes
- WHEN the data source is read
- THEN `config.limit` is positive infinity and the read succeeds

#### Scenario: Unquoted date in outputs
- GIVEN a layer containing `release_date: 2026-12-02` without quotes
- WHEN the data source is read
- THEN `config.release_date`, `sensitive_config.release_date` and `flat_config["release_date"]` each hold the string `2026-12-02T00:00:00Z`

#### Scenario: Date produced by a template variable
- GIVEN a `variables` map containing `RELEASE=2026-12-02` and a layer containing `release_date: {{ var "RELEASE" }}`
- WHEN the data source is read
- THEN `config.release_date` holds the string `2026-12-02T00:00:00Z`

#### Scenario: NaN fails the read without crashing
- GIVEN a layer file `base.yaml` containing `value: .nan` without quotes
- WHEN the data source is read
- THEN the read fails with an error diagnostic naming `base.yaml`, and the provider does not crash

### Requirement: Flattened String View
The data source SHALL expose `flat_config` as a map of strings keyed by `flat_separator`-delimited
paths, recursing only into maps and stringifying every leaf value.

#### Scenario: Nested map is flattened
- GIVEN a resolved config holding `db: {host: localhost, port: 5432}`
- WHEN the data source is read
- THEN `flat_config` holds `db.host = "localhost"` and `db.port = "5432"`

#### Scenario: Custom separator
- GIVEN a `flat_separator` of `/`
- WHEN the data source is read
- THEN the flattened key is `db/host`

#### Scenario: List leaves are not expanded
- GIVEN a resolved value that is a list
- WHEN the config is flattened
- THEN it appears as one flattened key whose value is the list's string representation

### Requirement: Deterministic Secret Path Ordering
The data source SHALL emit `secret_paths` sorted so repeated plans do not show spurious diffs.

#### Scenario: Multiple secrets
- GIVEN a configuration where three paths hold secrets
- WHEN the data source is read repeatedly
- THEN `secret_paths` lists them in sorted order every time
