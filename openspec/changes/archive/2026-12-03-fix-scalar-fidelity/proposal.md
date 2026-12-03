## Why

Some values written in a layer reach Terraform altered, or crash the provider. The YAML library
reads them correctly by its own rules; confstack's conversion of the library's output is what
breaks them:

- `release_date: 2026-12-02` arrives as `"2026-12-02 00:00:00 +0000 UTC"`, Go's debug format, and a
  date used as a top-level key fails with the misleading "top-level document is not a map".
- `123456789012345678` arrives as `123456789012345680`, because every integer is stored as float64.
- `1.10` arrives as `1.100000000000000088818`, so it is not equal to the HCL literal `1.1`.
- `18446744073709551615` arrives as a string.
- `value: .nan` **crashes the provider** with a panic.

Separately, the README still claims `var` "outputs a JSON-encoded string", which has been false since
PR #17.

The scope is deliberately narrow. confstack reads YAML exactly as go-yaml v4 does and does not
re-implement or override its scalar resolution, so its behavior is predictable from the library
alone. Only confstack's own conversion code is fixed.

## What Changes

- **Timestamps become RFC 3339 strings** (`time.RFC3339Nano`) wherever the library reads one, as
  values or keys, in layers and in schema files. `2026-12-02` → `"2026-12-02T00:00:00Z"`, the same as
  Terraform's `yamldecode`. Fractional seconds and offsets are kept.
- **Numbers arrive exactly.**
  - Every number is a Terraform number.
  - Signed and unsigned 64-bit integers are exact.
  - Floats arrive as their shortest decimal, so `1.10` is 1.1.
  - Infinity stays infinity.
- **NaN is a `ParseError`** naming the layer, instead of a panic.
- **A non-string top-level key** reports "non-string key" instead of "not a map".
- **Library typing is delegated, not specified.** Which type a scalar gets (`0012` → 10, `1_000` →
  1000, `yes` → string, `!Ref X` → `"X"`, and so on) is go-yaml v4's rule, not confstack's. The spec
  only pins that confstack passes the library's output through unchanged; the README links to the
  library and recommends quoting.
- **README:** corrected `var` description (also in `templates/index.md.tmpl`) and a "How values are typed" section.
- **Tests:** the first implementation tasks are regression tests that fail on the current code.

Out of scope:
- any change to YAML scalar resolution;
- `flat_config` list rendering (`fix-flat-config-lists`);
- typed secrets (`fix-typed-secrets`).

## Capabilities

### New Capabilities
<!-- none -->

### Modified Capabilities
- `yaml-parsing`: adds "Library Scalar Typing" (a delegation contract, with no library rules restated), "Timestamps Become RFC 3339 Strings" and "NaN Is
  Rejected". "String-Keyed Normalization" now covers top-level keys.
- `terraform-data-source`: "Dynamic Value Mapping" changes from "numbers as float64" to exact
  Terraform numbers, with end-to-end output scenarios.
- `schema-validation`: "Format Keyword Handling" gains scenarios pinning that an unquoted date fails
  `format: date` where `format` is asserted and a quoted one passes; "Scalar Types Survive Validation"
  gains a scenario for an unquoted date compared with a schema `const`.

## Impact

- **Layers:**
  - Driven adapter `internal/adapter/driven/yaml/parser.go`: timestamp, NaN and top-level key handling
    in the existing normalization.
  - Driven adapter `internal/adapter/driven/jsonschema/loader.go`: `timesToStrings` uses the same
    RFC 3339 form.
  - Driving adapter `mapper.go`: exact numbers.
  - Domain: `typeName` in `merge.go` learns `uint64`.

  Ports are unchanged and no adapter imports another.
- **Depends on** `migrate-yaml-v4`, which must merge first.
- **Users:**
  - Date outputs change from Go's debug format to RFC 3339.
  - Numbers become exact.
  - `.nan` errors instead of crashing.
  - Where `format` is asserted (`schema_format_assertion = true`, or a draft-07 or earlier schema),
    an unquoted date no longer passes `format: date`; quote it.
- **Tests:**
  - regression tests come first;
  - new parser, mapper, loader, BDD and e2e coverage;
  - existing assertions on `Float64Type` are updated.
- **Docs:** `README.md`, its source template `templates/index.md.tmpl` (which carries the same stale
  `var` sentence) and `CLAUDE.md`; `docs/` is regenerated with `make generate` and checked in.
- **Dependencies:** none beyond `migrate-yaml-v4`. `go.mod` is untouched by this change.
- **Release:** `fix:` (patch), confirmed; see "Release Decision" in design.md.
