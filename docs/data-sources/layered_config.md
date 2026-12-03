---
page_title: "confstack_layered_config Data Source - confstack"
description: |-
  Merges an ordered list of YAML layer files into a single configuration map.
  Supports recursive deep merge, Go template injection for variables and secrets,
  and template inheritance for DRY configuration patterns.
---

# confstack_layered_config (Data Source)

Merges an ordered list of YAML layer files into a single configuration map. The last layer wins on conflicts. Supports Go template injection (`var`/`secret`) and template inheritance (`_templates`/`_inherit`).

## Basic Example

Two YAML files merged in order — `base.yaml` provides defaults, `prod.yaml` overrides specific values.

```terraform
terraform {
  required_providers {
    confstack = {
      source = "confstack/confstack"
    }
  }
}

provider "confstack" {}

# Minimal example: two YAML layers merged in order.
# Layer 0 (base) is loaded first; layer 1 overrides any conflicting keys.
data "confstack_layered_config" "example" {
  layers = [
    "${path.module}/config/base.yaml",
    "${path.module}/config/prod.yaml",
  ]
}

output "config" {
  value = data.confstack_layered_config.example.config
}
```

`config/base.yaml`:

```yaml
tags:
  managed_by: opentofu
  team: platform

eks:
  node_size: t3.medium
  min_nodes: 2
  max_nodes: 10
```

`config/prod.yaml`:

```yaml
tags:
  environment: prod

eks:
  node_size: m5.xlarge
  min_nodes: 3
  max_nodes: 50
```

Result: `config.eks.node_size = "m5.xlarge"`, `config.tags.managed_by = "opentofu"` (kept from base), `config.tags.environment = "prod"` (added by prod layer).

## Variables and Secrets

Inject runtime values into YAML layers using Go template functions. Variables appear as-is in `config`; secrets are redacted as `"(sensitive)"` and only available in plaintext via `sensitive_config`.

```terraform
terraform {
  required_providers {
    confstack = {
      source = "confstack/confstack"
    }
  }
}

provider "confstack" {}

# Demonstrates var() and secret() template functions.
# Variables are injected as plain values; secrets become "(sensitive)" in config
# and are available in plaintext only via sensitive_config.
data "confstack_layered_config" "example" {
  layers = [
    "${path.module}/config/base.yaml",
  ]

  variables = {
    VPC_ID       = "vpc-0abc1234"
    CLUSTER_NAME = "my-cluster"
  }

  secrets = {
    DB_PASSWORD = var.db_password
    API_KEY     = var.api_key
  }
}

variable "db_password" {
  type      = string
  sensitive = true
}

variable "api_key" {
  type      = string
  sensitive = true
}

output "config" {
  value = data.confstack_layered_config.example.config
}

output "sensitive_config" {
  value     = data.confstack_layered_config.example.sensitive_config
  sensitive = true
}
```

`config/base.yaml`:

```yaml
network:
  vpc_id: {{ var "VPC_ID" }}
  cluster: {{ var "CLUSTER_NAME" }}

database:
  password: {{ secret "DB_PASSWORD" }}

integrations:
  api_key: {{ secret "API_KEY" }}
```

Both functions can be used inline (concatenated with other text), not just as standalone values:

```yaml
database:
  dsn: postgres://user:{{ secret "DB_PASSWORD" }}@{{ var "DB_HOST" }}/mydb
```

When a value contains an inline secret, its path appears in `secret_paths` and `config` renders the secret portion as `(sensitive)` (e.g. `postgres://user:(sensitive)@myhost/mydb`). That string is **not** Terraform-sensitive — use `sensitive_config` whenever the real value is needed so Terraform redacts it in plan output.

-> Sprig's `env "KEY"` also reads OS environment variables but returns an empty string on missing keys (no error) and does not check `variables`. Prefer `var "KEY"` for consistent error handling.

## Inheritance (`_templates` / `_inherit`)

Define reusable config blocks and apply them by name. Useful for sharing base attributes across similar resources without repeating yourself.

```terraform
terraform {
  required_providers {
    confstack = {
      source = "confstack/confstack"
    }
  }
}

provider "confstack" {}

# Demonstrates _templates/_inherit for DRY configuration.
data "confstack_layered_config" "example" {
  layers = [
    "${path.module}/config/base.yaml",
  ]
}

output "config" {
  value = data.confstack_layered_config.example.config
}
```

`config/base.yaml`:

```yaml
sqs_queues:
  _templates:
    standard:
      retention: 86400
      dlq: true
      visibility_timeout: 30
    critical:
      retention: 604800
      dlq: true
      visibility_timeout: 30
      dlq_max_retries: 5

  # Single inheritance: notifications gets all fields from standard,
  # then overrides retention to 3600.
  notifications:
    _inherit: standard
    retention: 3600

  # Multi-inheritance with exception: orders gets standard (minus dlq),
  # then all of critical on top.
  orders:
    _inherit:
      - template: standard
        except:
          - dlq
      - template: critical
```

Rules:
- `_inherit` accepts a string (single name), a list of strings, or a list of `{template, except}` objects to selectively exclude keys.
- Templates are collected globally from all loaded layers and must have unique names.
- Templates cannot themselves contain `_inherit`.
- Both `_templates` and `_inherit` are stripped from all outputs.

## Dynamic Multi-Layer Stack

Use `compact()` and `on_missing_layer = "skip"` to build optional layer stacks. Adding a new environment or tenant only requires a YAML file — no HCL changes.

```terraform
terraform {
  required_providers {
    confstack = {
      source = "confstack/confstack"
    }
  }
}

provider "confstack" {}

variable "environment" {
  type        = string
  description = "Deployment environment (dev, staging, prod)"
}

variable "tenant" {
  type        = string
  description = "Tenant identifier. Leave empty to skip the tenant layer."
  default     = ""
}

variable "db_password" {
  type      = string
  sensitive = true
}

# Build a dynamic layer stack:
#   1. Shared base defaults (lowest priority)
#   2. Environment-specific overrides
#   3. Tenant-specific layer (skipped silently if file does not exist)
#
# on_missing_layer = "skip" means any absent file is silently ignored, so
# adding a tenant layer only requires dropping a YAML file — no HCL changes.
data "confstack_layered_config" "example" {
  layers = compact([
    "${path.module}/config/base.yaml",
    "${path.module}/config/${var.environment}.yaml",
    var.tenant != "" ? "${path.module}/config/tenants/${var.tenant}.yaml" : "",
  ])
  on_missing_layer = "skip"

  variables = {
    VPC_ID      = "vpc-0abc1234"
    ENVIRONMENT = var.environment
  }

  secrets = {
    DB_PASSWORD = var.db_password
  }
}

# Nested config object for structured access
output "config" {
  value = data.confstack_layered_config.example.config
}

# Flat view for simple lookups in resource arguments
output "database_host" {
  value = data.confstack_layered_config.example.flat_config["database.host"]
}

output "loaded_layers" {
  description = "Which layer files were actually loaded"
  value       = data.confstack_layered_config.example.loaded_layers
}

output "secret_paths" {
  description = "Paths in config that hold redacted secrets"
  value       = data.confstack_layered_config.example.secret_paths
}
```

`config/base.yaml`:

```yaml
tags:
  managed_by: opentofu
  team: platform

database:
  host: db.example.internal
  port: 5432
  password: {{ secret "DB_PASSWORD" }}

network:
  vpc_id: {{ var "VPC_ID" }}

eks:
  node_size: t3.medium
  min_nodes: 2
  max_nodes: 10
```

`config/prod.yaml`:

```yaml
tags:
  environment: prod

eks:
  node_size: m5.xlarge
  min_nodes: 3
  max_nodes: 50

database:
  multi_az: true
  instance_class: db.r5.large
```

`config/tenants/acme.yaml`:

```yaml
tags:
  tenant: acme

eks:
  min_nodes: 5

database:
  name: acme_production
```

## Glob Patterns in `layers`

Each entry in `layers` can be a literal file path **or** a glob pattern. Glob patterns (containing `*`, `?`, or `[`) are expanded to matching file paths sorted alphabetically at their position in the list. `**` matches across directory boundaries. If a filename contains glob metacharacters such as `[` or `]`, prefix it with `literal:` to force exact path matching.

```terraform
terraform {
  required_providers {
    confstack = {
      source = "confstack/confstack"
    }
  }
}

provider "confstack" {}

# Demonstrates glob pattern support in layers.
# Each layers entry may be a literal path or a glob (including ** for recursion).
# Glob patterns expand to alphabetically sorted concrete paths at their position.
# Later paths still win over earlier ones (last-wins merge).
data "confstack_layered_config" "example" {
  layers = [
    # Explicit base layer — lowest priority
    "${path.module}/config/base.yaml",
    # Glob: all YAML files in overrides/, expanded alphabetically
    "${path.module}/config/overrides/*.yaml",
  ]
}

# The resolved config after merging base + all override files.
output "config" {
  value = data.confstack_layered_config.example.config
}

# Inspect which concrete files were loaded (globs replaced by their matches).
output "loaded_layers" {
  description = "Concrete file paths that were loaded (globs expanded)"
  value       = data.confstack_layered_config.example.loaded_layers
}
```

`config/overrides/01-network.yaml`:

```yaml
network:
  cidr: "10.1.0.0/16"
  nat_gateway: true
```

`config/overrides/02-compute.yaml`:

```yaml
eks:
  node_size: m5.xlarge
  min_nodes: 3
  max_nodes: 50

tags:
  environment: prod
```

`loaded_layers` after expansion: `["config/base.yaml", "config/overrides/01-network.yaml", "config/overrides/02-compute.yaml"]`

Glob expansion rules:
- Entries are processed left-to-right; literal paths keep their exact position.
- Each glob expands to alphabetically sorted matches **at that position**, preserving overall merge order.
- A glob that matches zero files respects `on_missing_layer` (error/warn/skip).
- Directories are never matched, only files.
- Plain bracket syntax like `config[pro].yaml` is treated as a glob character class. Use `literal:...` for exact filenames like `config[prod].yaml`.

## Schema Validation

Set `schema_file` to a JSON Schema (JSON or YAML) and the fully resolved configuration — after merge, inheritance, and secret resolution, with real secret values — is validated on every read. All violations are reported in one diagnostic with JSON Pointer locations; secret values are replaced with `(sensitive)` in messages.

```terraform
terraform {
  required_providers {
    confstack = {
      source = "confstack/confstack"
    }
  }
}

provider "confstack" {}

# Validates the merged configuration against a JSON Schema written in YAML.
# The schema is the blueprint's contract: it documents every key the layers may set,
# and closed objects (additionalProperties: false) turn typos into plan-time errors.
#
# Each layer starts with a yaml-language-server modeline pointing at the same schema,
# so editors offer completion and inline validation while you edit.
data "confstack_layered_config" "example" {
  layers = [
    "${path.module}/config/base.yaml",
    "${path.module}/config/${var.environment}.yaml",
  ]

  schema_file = "${path.module}/schemas/blueprint.yaml"

  # Enforce `format` (here: ipv4) as an assertion, not just an annotation.
  schema_format_assertion = true

  secrets = {
    DB_PASSWORD = var.db_password
  }
}

variable "environment" {
  type    = string
  default = "prod"
}

variable "db_password" {
  type      = string
  sensitive = true
}

output "config" {
  value = data.confstack_layered_config.example.config
}
```

`schemas/blueprint.yaml`:

```yaml
# Contract for this blueprint's resolved configuration.
$schema: https://json-schema.org/draft/2020-12/schema
title: Example blueprint configuration
type: object
additionalProperties: false
required: [region, network, db]
properties:
  region:
    type: string
    description: AWS region the blueprint deploys to.
  replicas:
    type: integer
    minimum: 1
  network:
    $ref: ./common/network.yaml
  db:
    type: object
    additionalProperties: false
    required: [host, password]
    properties:
      host: { type: string }
      port: { type: integer }
      password:
        # Secrets resolve as strings: constrain them with type: string (and pattern/minLength).
        type: string
        minLength: 12
  tags:
    $ref: ./common/tags.yaml
```

`schemas/common/network.yaml` (referenced with `$ref`):

```yaml
# Shared fragment: referenced by relative path from blueprint.yaml.
type: object
additionalProperties: false
required: [vpc_cidr]
properties:
  vpc_cidr:
    type: string
    pattern: "^[0-9]{1,3}(\\.[0-9]{1,3}){3}/[0-9]{1,2}$"
  nat_gateway_ip:
    type: string
    format: ipv4
  private_subnets:
    type: array
    items: { type: string }
```

`config/base.yaml`:

```yaml
# yaml-language-server: $schema=../schemas/blueprint.yaml
region: eu-west-1
replicas: 2
network:
  vpc_cidr: 10.0.0.0/16
  nat_gateway_ip: 10.0.0.1
db:
  host: db.internal
  port: 5432
  password: {{ secret "DB_PASSWORD" }}
tags:
  managed_by: terraform
```

Schema rules:
- Draft 2020-12 is used unless the schema declares `$schema` (draft-04, -06, -07, 2019-09 are supported).
- Unknown keys are rejected only where the schema sets `additionalProperties: false` (or `unevaluatedProperties: false`); the provider adds no strictness of its own.
- `format` is an annotation in 2019-09/2020-12 unless `schema_format_assertion = true`.
- An unquoted date such as `2026-12-02` is validated as the date-time `"2026-12-02T00:00:00Z"`, so it fails `format: date` wherever `format` is asserted (including draft-07 and earlier); quote dates you validate with `format: date`.
- `$ref` resolves to local files relative to the referencing schema; remote `http(s)` references are rejected.
- A value set with `{{ secret "KEY" }}` currently resolves as a string; constrain secret-fed fields with `type: string`.
- A missing or invalid schema always fails the read ("Invalid JSON Schema"), regardless of `on_missing_layer`.
- The `# yaml-language-server: $schema=...` modeline in each layer gives editor completion and validation against the same schema (the editor validates each layer on its own).

## Merge Behavior

Layers are processed in index order — **index 0 is the base (lowest priority), the last entry wins**.

| Value type | Merge strategy |
|---|---|
| Map | Recursively merged; new keys added, existing keys overridden |
| Scalar (string, number, bool) | Replaced entirely by the higher-priority layer |
| List | Replaced entirely (not concatenated) |
| `null` | Deletes the key from the result |

Type mismatches between layers (e.g., a map in one layer and a scalar in another at the same path) produce an error.

## Flat Output

`flat_config` collapses all nested keys into a `map(string)` using `flat_separator` (default `.`). All values are converted to strings. Useful for passing individual config values directly to resource arguments without attribute traversal.

```hcl
resource "aws_db_instance" "main" {
  address = data.confstack_layered_config.app.flat_config["database.host"]
  port    = data.confstack_layered_config.app.flat_config["database.port"]
}
```

## Missing Layer Handling

| `on_missing_layer` | Behavior when a layer file is absent |
|---|---|
| `"error"` (default) | Plan/apply fails immediately. |
| `"warn"` | Warning logged; layer skipped; resolution continues. |
| `"skip"` | Layer silently skipped; resolution continues. |

<!-- schema generated by tfplugindocs -->
## Schema

### Required

- `layers` (List of String) Ordered list of YAML file paths (or glob patterns, including ** for recursive matching) to load and merge. Prefix an entry with literal: to force exact path matching for filenames containing glob metacharacters. Index 0 is lowest priority; last entry is highest. Glob patterns are expanded alphabetically at their position.

### Optional

- `flat_separator` (String) Separator used when flattening nested keys into flat_config. Default: ".".
- `on_missing_layer` (String) How to handle a layer file that does not exist. One of: "error" (default), "warn", "skip".
- `schema_file` (String) Path to a JSON Schema (JSON or YAML: .json, .yaml, .yml) the fully resolved configuration must satisfy. Validation runs after secrets are resolved, against real secret values; secret values are redacted from error messages. Draft 2020-12 is used unless the schema declares $schema. $ref may only point to local files, relative to the referencing schema. A missing or invalid schema always fails the read.
- `schema_format_assertion` (Boolean) When true, the JSON Schema `format` keyword is enforced as an assertion. When false (default), `format` follows the default of the schema's dialect (annotation-only in 2019-09 and 2020-12).
- `secrets` (Map of String, Sensitive) Sensitive variables for Go template {{ secret "KEY" }} injection.
- `variables` (Map of String) Variables for Go template {{ var "KEY" }} injection.

### Read-Only

- `config` (Dynamic) The fully resolved configuration map (secrets are redacted).
- `flat_config` (Map of String) Flattened view of config with separator-delimited keys. All values are converted to strings.
- `loaded_layers` (List of String) Ordered list of layer paths that were successfully loaded.
- `secret_paths` (List of String) List of flat paths (dot-delimited) that contain secret values.
- `sensitive_config` (Dynamic, Sensitive) The fully resolved configuration map with secrets in plaintext.
