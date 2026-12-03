# yaml-parsing Specification

## Purpose
Parses each rendered layer into one or more YAML documents normalized to string-keyed maps that the
merge stage can consume.

## Requirements

### Requirement: Multi-Document Parsing
The system SHALL parse a layer as one or more YAML documents separated by `---`, returning one map
per document in file order.

#### Scenario: Two documents in one layer
- GIVEN a layer holding two documents separated by `---`
- WHEN the layer is parsed
- THEN both are returned in order and both feed the merge, the later one winning

### Requirement: Empty Content Tolerance
The system SHALL treat empty layer content and empty documents as empty maps rather than errors.

#### Scenario: Blank layer file
- GIVEN a layer file that is empty or holds only whitespace
- WHEN the layer is parsed
- THEN it yields a single empty map and resolution continues

#### Scenario: Empty document within a multi-document layer
- GIVEN a layer where one document between `---` separators is empty
- WHEN the layer is parsed
- THEN that document yields an empty map and contributes nothing to the merge

### Requirement: Mapping-Rooted Documents
The system SHALL require every document to have a mapping at its top level.

#### Scenario: Sequence at the document root
- GIVEN a layer whose top-level document is a list or a scalar
- WHEN the layer is parsed
- THEN it fails with a `ParseError` stating the top-level document is not a map

#### Scenario: Malformed YAML
- GIVEN a layer holding syntactically invalid YAML
- WHEN the layer is parsed
- THEN it fails with a `ParseError` naming the file and the underlying detail

### Requirement: String-Keyed Normalization
The system SHALL recursively normalize parsed values so every map is string-keyed, and SHALL reject
documents containing a non-string key at any depth, including the top level. Timestamp keys are
converted to strings first, as "Timestamps Become RFC 3339 Strings" requires, and are therefore
accepted.

#### Scenario: Nested map with a non-string key
- GIVEN a nested mapping keyed by an integer
- WHEN the layer is parsed
- THEN it fails with a `ParseError` stating a nested map contains a non-string key

#### Scenario: Top-level map with a non-string key
- GIVEN a layer file `base.yaml` whose top-level mapping has the unquoted key `8080` with value `http`
- WHEN the layer is parsed
- THEN it fails with a `ParseError` naming `base.yaml` and stating that a map contains a non-string key, not that the document is not a map

#### Scenario: Nested lists and maps are normalized
- GIVEN a document with maps nested inside lists nested inside maps
- WHEN the layer is parsed
- THEN every level is string-keyed and scalar types are preserved

### Requirement: Library Scalar Typing
The system SHALL delegate scalar typing to the YAML library (`go.yaml.in/yaml/v4`) and SHALL NOT
override, extend or re-implement its tag resolution. Which type a scalar resolves to is defined by
the library, not by this specification. The only adjustments the system SHALL make to library output
are the ones stated in "Timestamps Become RFC 3339 Strings", "NaN Is Rejected" and
"String-Keyed Normalization".

#### Scenario: Library output passes through unchanged
- GIVEN a layer whose scalars the library resolves to strings, booleans, integers or finite floats
- WHEN the layer is parsed
- THEN each value has exactly the type and value the library produced for it

### Requirement: Timestamps Become RFC 3339 Strings
The system SHALL convert every scalar the YAML library reads as a timestamp, whether a mapping value,
a list item or a mapping key, into a string formatted as RFC 3339 with fractional seconds only when
they are present (Go `time.RFC3339Nano`). The resulting string SHALL keep the instant, the UTC offset
and every fractional digit that are significant in the parsed timestamp.

#### Scenario: Unquoted date
- GIVEN a layer containing `release_date: 2026-12-02` without quotes
- WHEN the layer is parsed
- THEN `release_date` is the string `2026-12-02T00:00:00Z`

#### Scenario: Fractional seconds and offset are kept
- GIVEN a layer containing `cutover: 2026-12-02T10:00:00.50+02:00` without quotes
- WHEN the layer is parsed
- THEN `cutover` is the string `2026-12-02T10:00:00.5+02:00`

#### Scenario: Dates inside a list
- GIVEN a layer containing `holidays: [2026-12-25, 2027-01-01]` without quotes
- WHEN the layer is parsed
- THEN `holidays` is a list of the strings `2026-12-25T00:00:00Z` and `2027-01-01T00:00:00Z`

#### Scenario: Date as a nested mapping key
- GIVEN a layer containing a map `releases` whose key is the unquoted date `2026-12-02` with value `v1.4.0`
- WHEN the layer is parsed
- THEN `releases` has the string key `2026-12-02T00:00:00Z` with value `v1.4.0`, and no `ParseError` is raised

#### Scenario: Date as a top-level key
- GIVEN a layer whose top-level mapping has the unquoted date `2026-12-02` as a key with value `frozen`
- WHEN the layer is parsed
- THEN the document is a map with the string key `2026-12-02T00:00:00Z`, and no `ParseError` is raised

### Requirement: NaN Is Rejected
The system SHALL fail with a `ParseError` naming the layer file when a scalar resolves to a
floating-point NaN, because Terraform numbers cannot represent NaN. It SHALL NOT terminate abnormally
on such input.

#### Scenario: NaN value
- GIVEN a layer file `base.yaml` containing `value: .nan` without quotes
- WHEN the layer is parsed
- THEN it fails with a `ParseError` naming `base.yaml` and stating that NaN is not supported

#### Scenario: NaN inside a list
- GIVEN a layer file `base.yaml` containing `values: [1, .NaN]` without quotes
- WHEN the layer is parsed
- THEN it fails with a `ParseError` naming `base.yaml` and stating that NaN is not supported
