## MODIFIED Requirements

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
