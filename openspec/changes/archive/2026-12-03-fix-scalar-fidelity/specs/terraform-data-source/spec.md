## MODIFIED Requirements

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
