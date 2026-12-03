## Context

`gopkg.in/yaml.v3` is imported in three places:

- `internal/adapter/driven/yaml/parser.go`: `yaml.NewDecoder(...).Decode(&raw)` in a loop for
  multi-document layers.
- `internal/adapter/driven/jsonschema/loader.go`: `yaml.Unmarshal` of schema files (JSON or YAML).
- `internal/adapter/driven/jsonschema/helpers_test.go`: a `yaml.Unmarshal` wrapper used by tests.

`go.mod` already lists `go.yaml.in/yaml/v3 v3.0.4` as an indirect dependency, pulled in by
`github.com/onsi/gomega` (test-only, verified with `go mod why -m go.yaml.in/yaml/v3`).

Library survey (GitHub API and code run on 2026-12-02):
- `github.com/go-yaml/yaml` is archived (`archived: true`), with its last push on 2025-04-01. Its
  README says "THIS PROJECT IS UNMAINTAINED".
- `github.com/yaml/go-yaml` (`go.yaml.in/yaml/v3`, `/v4`) is "The YAML org maintained fork", with
  v4.0.0 stable since 2026-11-04. Its README says v2 and v3 have frozen APIs and receive security
  fixes only, and that new work goes to v4.
- `goccy/go-yaml` is active but has a different API (its own AST) and is not Core-compliant either.
  `sigs.k8s.io/yaml` only wraps go.yaml.in v2/v3. `go-cty-yaml` is typed for cty.
- v3 and v4 resolve plain scalars identically. A 49-case table on 2026-12-03 covered dates, leading
  zeros, hex/octal/binary, `_`, booleans, special floats, tags and structure. Its one difference is
  the non-specific tag `!`: `! 12` is the number 12 in v3 and the string `"12"` in v4, which is what
  YAML 1.2 §6.9.1 / Example 6.28 requires.

v3 versus v4, run side by side on the classic `NewDecoder` / `Decode` API:

| Input | v3 | v4 |
|---|---|---|
| duplicate key `a: 1\na: 2` | error, "mapping key "a" already defined" | same error (different prefix) |
| unclosed flow `a: [1, 2` | error, `line 1` | error, `line 2` |
| top-level sequence | `[just list]` | `[just list]` |
| `a: 1\n---\n---\nb: 2` | `map[a:1]`, `nil`, `map[b:2]` | identical |
| empty input | no documents | identical |
| anchor + merge key | `y: {j:2, k:1}` | identical |
| unknown alias `*nope` | error | error (now with a line number) |
| non-specific tag `a: ! 12` | `12` (number) | `"12"` (string) |

## Goals / Non-Goals

**Goals:**
- Move both YAML call sites to the maintained `go.yaml.in/yaml/v4`.
- Prove with the existing suites that behavior is unchanged apart from the `!` tag difference above.

**Non-Goals:**
- Any change of our own to scalar resolution. confstack follows the library (see `fix-scalar-fidelity`).
- Restoring v3's typing of `! value`.
- Adopting v4-only features (plugins, `Loader` options, stream nodes).
- Restoring v3's exact error wording.

## Decisions

### D1. Target `go.yaml.in/yaml/v4`, not `go.yaml.in/yaml/v3`

go.yaml.in v3 is a drop-in import swap, but it is frozen. v4 is where fixes land, and
`fix-scalar-fidelity` documents confstack's typing as go-yaml v4's. Choosing v4 now avoids a second
migration.

### D2. Keep the classic entry points (`NewDecoder`/`Decode`, `Unmarshal`)

The v4 migration guide calls this "Strategy 1: Minimal Change". The classic APIs "remain supported in
v4", keep legacy trailing-content handling, and minimize the diff. Moving to `NewLoader` / `Load`
would change how multiple documents are handled (package-level `Load` "rejects additional documents
by default") for no benefit here.

### D3. Accept v4's error wording

`ParseError` keeps its file path, type and wrapping. Only the embedded library text changes, and no
test or spec asserts that text. Using `WithV3Defaults()` to recover the old presentation would mean
moving off the classic API (D2), and the new messages are slightly better (they carry line numbers
for unknown aliases).

## Risks / Trade-offs

- **Hidden behavioral drift.** The probes covered the inputs the suites exercise. Any other
  difference would come from v4 bug fixes. Mitigation: the full unit, BDD and e2e suites run before
  and after, and the `TestParser_*` tests cover multi-document, empty, anchors and non-string keys.
- **A transitive module still using yaml.v3.** That is harmless: it stays as an indirect
  requirement, and our code no longer imports it.
- **Node-based custom unmarshalers.** v4 rejects v3 `Node` hooks. confstack defines none. Verify
  with `git grep UnmarshalYAML`.
