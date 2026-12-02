## Context

See proposal.md — Why. The behavior contract is in `specs/schema-validation/spec.md` and the
`terraform-data-source` delta; this document covers how it fits the existing architecture.

Current state that shapes the approach:

- `usecase/resolver.go` runs Expand → Load/Template/Parse (per layer) → Merge → Inherit → Strip →
  ResolveSecrets → Flatten. `domain.ResolveSecrets` returns both the redacted tree and the `full`
  tree (real secret values), plus `secretPaths`. The sentinel map (sentinel → real value) is
  accumulated in the use case as `allSentinels`.
- The domain has zero external dependencies; all I/O sits behind `port/output/` interfaces wired in
  `adapter/driving/terraform/provider.go`.
- The YAML parser (`adapter/driven/yaml`) decodes with `gopkg.in/yaml.v3` into `map[string]any`,
  normalizing `map[any]any` and rejecting non-string keys. Layer integers arrive as Go `int`.
- Layer paths are resolved relative to Terraform's working directory; users write
  `${path.module}/...`. `schema_file` follows the same rule.

## Goals / Non-Goals

**Goals:**
- One new pipeline step, behind one new output port, with the third-party validator confined to a
  single driven adapter.
- Validation errors that are complete (every violation), navigable (JSON Pointer), and safe (no
  secret values).
- No change in behavior, outputs, or performance when `schema_file` is unset.

**Non-Goals:**
- Templating schema files. Schemas are static documents; `{{ var }}` / `{{ secret }}` are not
  processed in them.
- Caching compiled schemas across reads. A data source is read a handful of times per plan;
  compiling per `Resolve()` keeps the adapter stateless.
- Anything deferred in the grilling session (see "Future work" below).

## Decisions

### D1 — Validate the `full` tree right after `ResolveSecrets`, before `Flatten`

The new step sits between today's step 5 (secrets) and step 6 (flatten) in `resolver.go`, and runs
only when `req.SchemaFile != ""`. It validates `full`, not `redacted`: in `redacted` every secret is
the string `(sensitive)`, so any non-string or `pattern` constraint on a secret path would always
fail. Reserved keys are already gone (Strip ran earlier), so `additionalProperties: false` at any
depth does not trip over `_templates` / `_inherit`.

*Alternative rejected:* validating `redacted` and skipping secret paths — leaves secrets outside the
contract (a port delivered as a secret could be a string and nobody would notice).

### D2 — New output port `SchemaValidator`; domain owns the request and error types

```go
// port/output/schema.go
type SchemaValidator interface {
    Validate(ctx context.Context, req domain.SchemaValidationRequest) error
}

// domain/config.go
type SchemaValidationRequest struct {
    SchemaFile    string         // as given by the user; adapter resolves to absolute
    AssertFormat  bool
    Instance      map[string]any // the full (unredacted) tree
}
```

`ResolveRequest` gains `SchemaFile string` and `SchemaFormatAssertion bool`. The adapter returns
`*domain.SchemaLoadError` or `*domain.SchemaValidationError`; any other error is a bug.

New types in `domain/errors.go`:

```go
type SchemaLoadError struct {
    SchemaFile string // the user-supplied path
    Ref        string // the $ref / URL that failed, empty when the root itself failed
    Cause      error
}

type SchemaViolation struct {
    InstanceLocation string // JSON Pointer, "" for the root
    KeywordLocation  string // JSON Pointer into the schema, e.g. "/properties/db/properties/port/type"
    Message          string
}

type SchemaValidationError struct {
    SchemaFile string
    Violations []SchemaViolation // sorted by InstanceLocation, then KeywordLocation
}
```

`SchemaValidationError.Error()` renders one header line plus one line per violation
(`  - /network: missing property 'vpc_cidr' (required)`), which is what the driving adapter puts in
the diagnostic detail. Sorting makes the message deterministic across plans.

### D3 — Library: `github.com/santhosh-tekuri/jsonschema/v6`

Researched against the module proxy and library source on 2026-12-02:

| Library | Why not / why |
|---|---|
| **santhosh-tekuri/jsonschema v6.0.3** | ✅ Drafts 4/6/7/2019-09/2020-12 chosen by `$schema`; `DefaultDraft`; opt-in `AssertFormat()`; pluggable `URLLoader` (no HTTP loader in the library); structured error tree with JSON Pointer instance + keyword locations; Go 1.21 floor; adds only `golang.org/x/text`; Apache-2.0. |
| google/jsonschema-go v0.4.3 | ❌ `Resolved.Validate` returns on the first failing keyword (violates "all violations"); errors are plain strings with no structured location; no `format` validation at all; only draft-07 and 2020-12; pre-1.0. |
| kaptinlin/jsonschema v0.9.10 | ❌ Requires Go 1.27 (project is on 1.25); large dependency tree; registers HTTP(S) loaders by default. |
| xeipuuv/gojsonschema, qri-io/jsonschema | ❌ Unmaintained / partial dialect support (no 2020-12). |

Because the library sits behind `SchemaValidator`, replacing it later touches one adapter package.

### D4 — Adapter `adapter/driven/jsonschema`: one custom loader for root and `$ref`s

- `schema_file` is made absolute with `filepath.Abs` and converted to a `file://` URL; the compiler
  compiles that URL, so relative `$ref`s resolve against the referencing file's directory by the
  library's normal URL resolution.
- The compiler is configured with `UseLoader` set to a loader that handles **only** the `file`
  scheme: read the file, decode it with `yaml.v3` (YAML is a superset of JSON, so `.json` takes the
  same path), normalize (D5), return the document. Any other scheme returns an error that surfaces
  as `SchemaLoadError{Ref: url}`. This is what guarantees "no network request is made", independent
  of library defaults. The `$schema` metaschemas for the supported drafts are embedded in the
  library and never hit the loader.
- `DefaultDraft(jsonschema.Draft2020)`; `AssertFormat()` only when `AssertFormat` is true.
- Unknown `$schema` URIs reach the loader as non-file URLs (or missing files) and therefore fail as
  `SchemaLoadError`.
- The adapter does its own file I/O rather than going through `FileReader`, because the library
  drives `$ref` loading; routing that callback through a port would leak library types into
  `port/output/`.

*Alternative rejected:* reusing `YAMLParser.ParseMultiDoc` — it splits on `---` and requires a map
at the top, neither of which is right for a schema document.

### D5 — Normalize schema and instance through a JSON round-trip

Both the decoded schema and the `full` tree are passed through `json.Marshal` →
`jsonschema.UnmarshalJSON` before use. This yields exactly the JSON data model the validator expects
(`json.Number`, `string`, `bool`, `nil`, `[]any`, `map[string]any`) regardless of what yaml.v3
produced: Go `int` / `uint64`, a `time.Time` from an unquoted timestamp (rendered back to its
source-like text first — see Risks), or anything else with a JSON encoding. It costs one extra encode/decode of the config,
which is negligible at configuration sizes, and removes the `InvalidJsonValue` failure class
entirely.

### D6 — Leaf violations from the error tree

The library returns a `*ValidationError` tree whose inner nodes are combinators (`allOf`, `$ref`,
`properties`…). The adapter walks `Causes` and emits one `SchemaViolation` per **leaf**, using its
`InstanceLocation` (joined as a JSON Pointer) and keyword location, with the message from the
library's `ErrorKind`. For `anyOf` / `oneOf` failures the leaves of each branch are reported, which
is verbose but complete; the summary line names the combinator so the user can tell branches apart.

### D7 — Redaction happens in the use case, by value

After the adapter returns a `SchemaValidationError`, `resolver.go` passes each `Message` through a
new pure domain function `domain.RedactValues(msg string, secrets []string) string`, built from the
values of `allSentinels`. It replaces every occurrence of each non-empty secret value with
`(sensitive)`, longest value first so a secret that contains another is redacted whole.

Redacting by value rather than by path covers the cases where the library prints a value at a
location that is *not* a secret path itself — e.g. an `enum` / `const` failure on an object that
contains a secret, or an inline secret inside a URL. Over-redaction (a short secret like `1`
matching unrelated text) is accepted: it can only hide information, never leak it.

`InstanceLocation` and `KeywordLocation` are not redacted: they are made of keys from the config and
schema, and keys never contain secret values (secrets are only injected as values).

The validator and the use case never log the instance tree or violation messages before redaction.

### D8 — Diagnostics in the driving adapter

`data_config.go` adds the two attributes (`schema_file`: optional string; `schema_format_assertion`:
optional bool, default false applied in the request builder like `flat_separator`). Errors from
`Resolve` are already surfaced as diagnostics; the summary is chosen by type:
`"Invalid JSON Schema"` for `SchemaLoadError`, `"Configuration does not match schema"` for
`SchemaValidationError`, with `Error()` as the detail. No output attribute is set on failure.

## Risks / Trade-offs

- **[Library default for `format` on draft-07 and earlier]** Older drafts left `format` assertion
  implementation-defined; the library's choice becomes our behavior when `$schema` is draft-07 or
  older and `schema_format_assertion` is false. → Cover with a unit test that pins the observed
  behavior and document it in the README; users who care set the flag explicitly.
- **[Unverified library details]** The research could not run code to confirm that v6 ships no HTTP
  loader or that it honors `$vocabulary` format-assertion end to end. → D4 installs our own
  file-only loader, so the HTTP question is moot; `$vocabulary` is not part of the contract.
- **[Verbose output for combinators]** Reporting every leaf of a failed `oneOf` can be long. →
  Accepted for completeness; revisit with a "best branch" heuristic only if users complain.
- **[Over-redaction]** Short or common secret values can blank out unrelated parts of messages. →
  Safe by construction; documented.
- **[Unquoted timestamps]** Verified during implementation: yaml.v3 decodes an unquoted
  `2026-12-02` into `time.Time` even when the target is `any`. A plain JSON round-trip would turn it
  into `2026-12-02T00:00:00Z`, breaking `format: date`. → Before the round-trip, the adapter renders
  each `time.Time` as the text it was most likely written as: a bare date when it is midnight UTC,
  RFC 3339 otherwise. Unit tests cover `type: string`, `format: date`, and `format: date-time` on
  unquoted scalars.
- **[Schema drift vs. IDE]** The IDE (yaml-language-server) validates individual layers, while the
  provider validates the merged result; a `required` key that lives only in a base layer will be
  flagged in an overlay file by the IDE. → Document it; this is why validation of individual layers
  is not part of this change.

- **[Secrets are always strings]** Verified during implementation: a value that is exactly
  `{{ secret "KEY" }}` resolves to a Go `string` in the full tree (the sentinel map is
  `map[string]string`), whereas `{{ var "KEY" }}` is typed by the YAML parser. A schema declaring
  `type: integer` on a secret-fed field therefore fails. PR #17 claimed whole-value secrets keep a
  non-string type, but no code or test delivers that and no spec requires it. → This change does
  not alter secret typing (it stays purely additive); the README tells schema authors to use
  `type: string` (with `pattern` where useful) on secret-fed fields, and a spec scenario pins the
  current behavior so the follow-up fix flips it deliberately.

## Migration Plan

Purely additive: both attributes are optional and default to current behavior, so existing
configurations are unaffected. Ships as a `feat:` minor release. Rollback is removing `schema_file`
from the data source block, or pinning the previous provider version.

## Future work (out of scope, recorded from the grilling session)

- Declaring sensitive fields in the schema (`writeOnly` / `x-confstack-sensitive`) and requiring
  that they come from `{{ secret }}`.
- Validating each layer individually before merge.
- Generating a schema from existing layers.
- Applying schema `default` values as an implicit base layer.
- A provider-level default `schema_file`.

Follow-up fixes found while implementing (separate changes, agreed with the user):

- **`fix-typed-secrets`** — make a whole-value secret parse as a YAML scalar, as `var` already
  does, delivering what PR #17 described. Needs a `secret-redaction` delta and an Impact note: it
  changes `sensitive_config` types for existing users (e.g. a numeric password becomes a number).
  When it lands, flip the "whole-value secret is validated as a string" scenario.
- **`fix-timestamp-output`** — unquoted YAML timestamps reach `config` as
  `"2026-12-02 00:00:00 +0000 UTC"` (the mapper formats `time.Time` with `%v`); also correct the
  README sentence claiming `var` outputs a JSON-encoded string (stale since PR #17). First task: a
  failing regression test reproducing the output.
