## Why

confstack parses every layer, and every JSON Schema file, with `gopkg.in/yaml.v3`. That repository
(github.com/go-yaml/yaml) is archived, and its README opens with "THIS PROJECT IS UNMAINTAINED", so
it will receive no further bug or security fixes. The YAML organization maintains the continuation
at `go.yaml.in/yaml`. Its v4.0.0 has been the stable line since 2026-11-04, while v3 there is frozen
and receives security fixes only. The upcoming `fix-scalar-fidelity` change defines confstack's
typing as "exactly what go-yaml v4 does", so the library it names has to be the one in use.

## What Changes

- Replace `gopkg.in/yaml.v3` with `go.yaml.in/yaml/v4` in the YAML layer parser and in the JSON Schema
  loader, including the test helper.
- Values, multi-document, anchor, alias and merge-key results, and accepted or rejected inputs stay
  the same, with one exception. The existing unit, BDD and e2e suites are the proof.
- **The one value difference:** a scalar with the non-specific tag `!` (for example `a: ! 12`) is
  now the string `"12"`, as YAML 1.2 §6.9.1 requires, where v3 typed it as the number 12. This comes
  from the library and is accepted as is. It is listed in the PR, and no test or fixture uses `!`.
- The other observable difference is the wording of some underlying YAML error messages, which are
  embedded in `ParseError` details. For example, v4 reports `yaml: line 2: did not find expected ','
  or ']'` where v3 said `line 1`, and `yaml: construct errors: line 2: mapping key "a" already
  defined at line 1` where v3 said `yaml: unmarshal errors: …`. The error types and the conditions
  that raise them are unchanged.

## Capabilities

### New Capabilities
<!-- none -->

### Modified Capabilities
<!-- none: no requirement changes; this change sets skip_specs: true -->

## Impact

- **Layers:** two driven adapters only, `internal/adapter/driven/yaml/` and
  `internal/adapter/driven/jsonschema/`. The domain, ports, use case and driving adapter are untouched,
  so dependencies still point inward.
- **Dependencies:** `go.mod` adds `go.yaml.in/yaml/v4 v4.0.0` (it requires `go 1.18`, which is below
  our pin). The direct `gopkg.in/yaml.v3` requirement goes away, or remains only as an indirect
  dependency if another module still needs it; `go mod tidy` decides.
- **Users:** the YAML error wording noted above, and `! value` scalars now read as strings.
- **Release:** `chore(deps):` or `refactor:`, so no release on its own. It ships with the next release.
