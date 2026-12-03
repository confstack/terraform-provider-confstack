## 0. Prerequisite

- [x] 0.1 Verify `migrate-yaml-v4` is merged into `main`. Delete the stale local branch `fix/scalar-fidelity` and branch it again from the updated `main`. Confirm with `git grep -n 'go.yaml.in/yaml/v4' -- internal/adapter/driven/yaml/parser.go`.

## 1. Regression tests (must fail first)

- [x] 1.1 Add `TestLayeredConfigDataSourceRead_ScalarFidelity` to `internal/adapter/driving/terraform/data_config_test.go`, using the real resolver through `Configure` + `Read`.
  - Use a layer with `release_date: 2026-12-02`, a map `releases` keyed by the unquoted date `2026-12-02`, `big_id: 123456789012345678`, `version: 1.10` and `limit: .inf`.
  - Assert that `config`, `sensitive_config` and `flat_config` hold `"2026-12-02T00:00:00Z"`, the key `2026-12-02T00:00:00Z`, exactly 123456789012345678 and exactly 1.1 (compare via `big.Float.Text('g', -1)`); assert that `config.limit` is positive infinity.
  - Add a second read with `value: .nan` that must return an error diagnostic and must not panic.

  Verify `go test ./internal/adapter/driving/terraform/ -run ScalarFidelity` **fails** on the current code.
- [x] 1.2 Add `TestParser_Timestamps`, `TestParser_NaN` and `TestParser_TopLevelNonStringKey` to `internal/adapter/driven/yaml/parser_test.go`, with one row per scenario of the timestamp, NaN and top-level-key requirements of the `yaml-parsing` delta (the existing nested non-string key test stays as is). Verify that they **fail** on the current parser. No test pins the library's own scalar rules (`0012`, `yes`, tags): those belong to go-yaml, not to confstack.
- [x] 1.3 Add mapper tests: `int(123456789012345678)`, `uint64(18446744073709551615)`, `float64(1.1)`, `math.Inf(1)` and `math.Inf(-1)` must reach `tftypes.Number` as exactly `123456789012345678`, `18446744073709551615`, `1.1`, `+Inf` and `-Inf`, and `math.NaN()` must return an error. Verify they **fail** on the current mapper.

## 2. Parser

- [x] 2.1 In `internal/adapter/driven/yaml/parser.go`, implement design D1–D3:
  - `time.Time` values and keys → `Format(time.RFC3339Nano)`;
  - a top-level `map[any]any` normalized through the same key logic as nested maps, failing with "map contains non-string key" (nested maps keep "nested map contains non-string key");
  - a NaN `float64` at any depth → `ParseError` "NaN is not supported".

  No node-tree walking and no change to the decode call. Verify that task 1.2 passes and that the existing `TestParser_*` tests still pass.

## 3. Mapper and domain

- [x] 3.1 In `internal/adapter/driving/terraform/mapper.go`, implement design D4: `int`/`int64`/`uint64`/`float64` → `types.NumberValue`, with finite floats via `strconv.FormatFloat(v, 'g', -1, 64)` and `big.ParseFloat(…, 10, 512, big.ToNearestEven)`, ±Inf via `big.NewFloat`, and NaN → error. Verify that tasks 1.1 and 1.3 pass.
- [x] 3.2 In `internal/domain/merge.go`, add `uint64` to the `number` case of `typeName` and extend its unit test. Verify with `go test ./internal/domain/...`.
- [x] 3.3 Update the existing assertions that expect `Float64Type` / `Float64Value` or Go `time.Time`-derived strings from the mapper or the pipeline. Verify that `make test` and `make bdd` pass.

## 4. Schema loader

- [x] 4.1 In `internal/adapter/driven/jsonschema/loader.go`, change `timesToStrings` to always use `time.RFC3339Nano` (design D5) and update its comment. Add tests:
  - an unquoted `const: 2026-12-02` in a schema matches an unquoted `2026-12-02` in a layer (a loader unit test of `timesToStrings` plus the full path through `Validate`);
  - with `schema_format_assertion` on, an unquoted date fails `format: date` while a quoted one passes;
  - under `$schema` draft-07 with the flag unset, an unquoted date fails `format: date`.

  Together these cover every scenario of the `schema-validation` delta; also add the date scenarios to `tests/bdd/schema_validation_test.go`.

  Verify that `go test ./internal/adapter/driven/jsonschema/...` passes.

## 5. Behavior coverage

- [x] 5.1 Add a BDD context `Scalar Fidelity` in `tests/bdd/`, with fixtures under `testdata/`, covering:
  - an unquoted date value and key → RFC 3339;
  - `{{ var "RELEASE" }}` with `RELEASE=2026-12-02` → `2026-12-02T00:00:00Z`;
  - `.nan` → `ParseError`.

  Verify with `make bdd`.
- [x] 5.2 Add the e2e test `TestAccLayeredConfigDataSource_scalarFidelity` in `tests/e2e/`. It checks `config.release_date = "2026-12-02T00:00:00Z"`, `config.big_id = "123456789012345678"`, `config.version = "1.1"`, `config.max = "18446744073709551615"` and the matching `flat_config` entries, plus an `ExpectError` step for `.nan`. Verify that it passes with `TF_ACC=1`. With OpenTofu, also set `TF_ACC_TERRAFORM_PATH=$(which tofu) TF_ACC_PROVIDER_NAMESPACE=hashicorp`.

## 6. Docs

- [x] 6.1 In `README.md` and in its source `templates/index.md.tmpl`, replace the `var` sentence "Outputs a JSON-encoded string (safe for YAML contexts)" with the raw-value description. Add the "How values are typed" section per design D8, including the `format: date` quoting note in the schema section. Verify that `grep -rn "JSON-encoded" README.md templates docs` returns nothing after `make generate`.
- [x] 6.2 Update `CLAUDE.md`:
  - the Parse pipeline step: timestamps become RFC 3339 strings and NaN is a `ParseError`;
  - the `FlatOutput` note, if wording changes.

  Check the data-source template under `templates/` for a typing note, run `make generate`, and verify that `docs/` is current and checked in (`git status` shows the regenerated files staged for the PR).

## 7. Final verification

- [x] 7.1 Run `make test`, `make bdd`, `make lint` and `openspec validate fix-scalar-fidelity --strict`, and verify that all pass. Record the release-type decision (design Open Questions) before opening the PR.
