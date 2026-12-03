## Context

This change builds on `migrate-yaml-v4`: the layer parser and the schema loader use
`go.yaml.in/yaml/v4` through its classic API.

Today some values reach Terraform altered, and confstack's own code causes it:

- **Parser** (`internal/adapter/driven/yaml/parser.go`):
  - It passes the library's `time.Time` values through untouched.
  - `toStringKeyedMap` rejects a top-level `map[any]any`, so a date or number used as a top-level key
    fails with the misleading "top-level document is not a map".
  - A NaN float is passed through as well.
- **Mapper** (`internal/adapter/driving/terraform/mapper.go`):
  - `int`/`int64` → `Float64Value`, which rounds above 2^53.
  - `float64` → `Float64Value`, whose `big.NewFloat` keeps the binary approximation (`1.10` arrives as
    `1.100000000000000088818`).
  - `uint64` and `time.Time` fall into the `fmt.Sprintf("%v")` fallback: `"18446744073709551615"` becomes
    a string, and dates become `"2026-12-02 00:00:00 +0000 UTC"`.
  - `NewFloat(NaN)` **panics** and crashes the provider.

Measured on the real code (2026-12-03, one table run through go-cty-yaml, the current confstack parser
and mapper, and raw yaml.v4):

| Input | `yamldecode` | confstack today | yaml.v4 raw | after this change |
|---|---|---|---|---|
| `2026-12-02` | `"2026-12-02T00:00:00Z"` | `"2026-12-02 00:00:00 +0000 UTC"` | `time.Time` | `"2026-12-02T00:00:00Z"` |
| `…T10:00:00.50+02:00` | `"…T10:00:00+02:00"` | `"… 10:00:00.5 +0200 +0200"` | `time.Time` | `"…T10:00:00.5+02:00"` |
| `2026-12-02: x` (key) | key `"2026-12-02T00:00:00Z"` | error "not a map" | key `time.Time` | key `"2026-12-02T00:00:00Z"` |
| `123456789012345678` | exact | `…680` | `int`, exact | exact |
| `18446744073709551615` | number | string | `uint64` | number, exact |
| `1.10` | `1.1` | `1.100000000000000088818` | `float64(1.1)` | `1.1` |
| `.nan` | error | **panic** | `NaN` | `ParseError` |

The direction was settled in review. Terraform's `yamldecode` uses go-cty-yaml, a HashiCorp fork of
yaml.v2 with its own resolver. That fork is not usable here: it rejects multi-document input and
`<<: [list]`, silently keeps the last duplicate key, and turns the key `y` into `"true"`. Re-implementing
YAML 1.2 Core resolution or `yamldecode` parity inside confstack would create a YAML dialect that
nobody can predict without reading confstack's code. So the rule is: **confstack reads YAML exactly as
go-yaml v4 does, and only fixes its own conversion of the library's output into Terraform values.**

## Goals / Non-Goals

**Goals:**
- Never alter or lose what the library produced when converting it to Terraform: exact integers,
  floats as their shortest decimal, `uint64`, infinities.
- Give timestamps one stable, standard string form (RFC 3339) for values and keys, in layers and in
  schema files. Terraform has no time type, so some string form must be chosen.
- Replace the NaN panic with a `ParseError`.
- Fix the misleading "not a map" error on top-level non-string keys.
- Document the library's typing behavior so users know to quote values.

**Non-Goals:**
- Overriding the library's scalar resolution: `0012` → 10, `1_000` → 1000, `0b1010` → 10, `yes` →
  string, `!Ref X` → `"X"`, `!!binary` decoded, and `99999999999999999999` → float64 `1e20` all stay as
  the library decides. They are the library's rules, so the specs do not restate them and no confstack
  test pins them; the README only points to the library.
- Walking or rewriting the YAML node tree.
- Changing the `YAMLParser` port.
- `flat_config` list rendering (`fix-flat-config-lists`) and typed secrets (`fix-typed-secrets`).

## Decisions

### D1. Convert timestamps in the parser's normalization

`convertValue` (and the top-level path) turns every `time.Time` into
`t.Format(time.RFC3339Nano)`, for values and for keys.

- It happens in the driven adapter that owns the library, so the domain, merge, secrets, flatten,
  schema validation and the mapper only ever see strings.
- `RFC3339Nano` prints fractional seconds only when they are non-zero and keeps the original offset.
  It matches `yamldecode` on every common form and keeps the fractions that `yamldecode` drops.
  Verified on v4: `2026-12-02` → `2026-12-02T00:00:00Z`, `2026-12-02 10:00:00` →
  `2026-12-02T10:00:00Z`, `…T10:00:00.50+02:00` → `…T10:00:00.5+02:00`, and `!!timestamp 2026-12-02` →
  `2026-12-02T00:00:00Z`.

*Rejected:*
- **Keeping the written text** (`"2026-12-02"`). It needs the node tree, which is resolution work this
  change rules out.
- **A bare date for midnight UTC** (the loader's current heuristic). It guesses what was written, and
  it differs from `yamldecode`.

### D2. One normalization path for top-level and nested maps

`toStringKeyedMap` accepts both `map[string]any` and `map[any]any` at the top level and delegates to
the same key logic as nested maps:
- a `time.Time` key becomes its RFC 3339 string;
- a string key is kept;
- any other key fails with `ParseError`. At the top level the detail is "map contains non-string key";
  nested maps keep their existing detail, "nested map contains non-string key".

A non-map root keeps the existing "top-level document is not a map" error.

### D3. NaN is a `ParseError` in the parser

`convertValue` returns `ParseError{FilePath, Detail: "NaN is not supported"}` for a `float64` NaN at any
depth. The check is on the library's output, not a change to resolution. It runs in the parser so the
error names the layer file. The mapper also returns an error for NaN, defensively, so it can never
panic.

### D4. Mapper: every number is a `types.NumberValue`

| Go value from the parser | Terraform value |
|---|---|
| `int`, `int64` | `NumberValue(new(big.Float).SetInt64(v))`, exact |
| `uint64` | `NumberValue(new(big.Float).SetUint64(v))`, exact |
| `float64`, finite | `NumberValue(big.ParseFloat(strconv.FormatFloat(v, 'g', -1, 64), 10, 512, ToNearestEven))` |
| `float64`, ±Inf | `NumberValue(big.NewFloat(v))` |
| `float64`, NaN | error (unreachable after D3) |

`FormatFloat(…, 'g', -1, 64)` is the shortest decimal that round-trips the float64, so `1.1` reaches
Terraform as the number 1.1, the value an HCL literal `1.1` has. The 512-bit mantissa only makes
parsing the decimal text lossless. A single `NumberType` replaces the mix of `Float64Type` values.

Verified on the framework: ±Inf and 1.1 reach `tftypes.Number` as `"+Inf"`, `"-Inf"` and `"1.1"`
without error.

The `%v` fallback stays for types the parser never produces.

### D5. Schema files use the same timestamp form

The JSON Schema loader keeps decoding schema files with yaml.v4 directly; the port is unchanged.
Its `timesToStrings` switches from "bare date when midnight UTC, else RFC 3339" to plain
`time.RFC3339Nano`, the same rule as D1.

This keeps the two sides consistent: an unquoted `const: 2026-12-02` in a schema still equals an
unquoted `2026-12-02` in a layer, because both become `2026-12-02T00:00:00Z`.

The two adapters each hold a three-line formatter instead of sharing one, because adapters do not
import each other. A test in each pins the same output for the same input.

### D6. `typeName` learns `uint64`

`internal/domain/merge.go` `typeName` adds `uint64` to the `number` case. Without it a
`MergeConflictError` would say `uint64` instead of `number`.

### D7. Regression tests first

Task group 1 adds tests that fail on today's code:
- a data source `Read` test through the real resolver for a date, a date key, `123456789012345678`, `1.10`
  and `.nan`, where `.nan` gives a diagnostic and no panic;
- parser table tests mirroring the `yaml-parsing` delta;
- mapper tests for exact numbers.

### D8. Docs: say what the library does

The README replaces the stale `var` sentence ("Outputs a JSON-encoded string", false since PR #17)
with "inserts the raw value; YAML then types it".

A new "How values are typed" section states:
- confstack types YAML values as go-yaml v4 does (linked);
- the surprising cases are `0012` → 10, `1_000` → 1000, `yes` → string, unknown tags dropped, and
  integers beyond 64 bits become approximate;
- quote a value to keep it as text;
- timestamps become RFC 3339 strings;
- numbers otherwise arrive exactly.

## Risks / Trade-offs

**Timestamp output changes.** Users who parsed `"2026-12-02 00:00:00 +0000 UTC"` downstream will see
`"2026-12-02T00:00:00Z"`. The old form was Go's debug format and never documented, so this is treated
as a fix.

**`format: date` on unquoted dates.** Wherever `format` is asserted (`schema_format_assertion = true`,
or a draft-07 or earlier schema, which asserts `format` without the flag), an unquoted date now arrives
as a date-time string and fails `format: date`. Today it passes, through the loader's midnight
heuristic, which only ever applied inside validation and never to outputs. This is observable
schema-validation behavior, so the change carries a `schema-validation` delta that pins it. The README
tells users to quote dates validated with `format: date`.

**Number type in Terraform state.** Numbers move from `Float64Type` to `NumberType` attribute types.
Both are Terraform `number` under the dynamic wrapper, and `mapper_test` checks that the values lower
to `tftypes.Number` identically except for the precision fixes.

**Accepted library behavior.** `0012` → 10, `1_000` → 1000, unknown tags dropped, `!!binary` decoded,
and 20-digit integers rounded stay as they are. They are documented, not fixed, by design.

## Release Decision

**`fix:` (patch)**, confirmed on 2026-12-03. Every visible difference is a correction of undocumented
output (timestamp format, rounded numbers) or of a crash. The one behavior an existing configuration
could notice, an unquoted date failing `format: date`, only arises where `format` is asserted
(`schema_format_assertion`, which shipped in the release just cut, or an explicit draft-07 schema),
and the README tells users to quote such dates.
