---
page_title: "confstack Provider"
description: |-
  The confstack provider resolves layered, hierarchical YAML configuration into a single merged output — a GitOps approach to Terraform configuration.
---

# confstack Provider

The confstack provider brings a **GitOps approach to Terraform/OpenTofu configuration**. Inspired by [Helmfile](https://helmfile.readthedocs.io/en/latest/)'s layered values, it lets you describe infrastructure parameters as an ordered stack of YAML files — a base layer, an environment layer, a tenant layer, whatever fits your setup — then merges them into a single object that your HCL can reference.

Your YAML files live alongside your Terraform code, get reviewed through pull requests, and drive infrastructure changes through CI/CD. Environment promotions become a YAML file addition. Configuration differences between tenants no longer require HCL conditionals.

The provider handles the merging mechanics: **recursive deep merge**, **Go template injection** for variables and secrets, and **template inheritance** for DRY patterns.

## Quick Start

Write your YAML layers:

```yaml
# config/base.yaml
tags:
  managed_by: opentofu
  team: platform

eks:
  node_size: t3.medium
  min_nodes: 2
```

```yaml
# config/prod.yaml
tags:
  environment: prod

eks:
  node_size: m5.xlarge   # overrides base
  min_nodes: 3
```

Declare the data source:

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

Access the merged output with `data.confstack_layered_config.example.config.eks.node_size` (returns `"m5.xlarge"` in prod).

## Layer Merge Behavior

Layers are merged in index order — **index 0 is the base (lowest priority), the last entry wins**.

| Value type | Merge strategy |
|---|---|
| Map | Recursively merged; new keys added, existing keys overridden |
| Scalar (string, number, bool) | Replaced entirely by higher-priority value |
| List | Replaced entirely (not concatenated) |
| `null` | Deletes the key from the result |

Type mismatches between layers (e.g., a map in one layer and a scalar in another at the same path) produce an error.

## Templating

YAML files are processed as [Go templates](https://pkg.go.dev/text/template) before YAML parsing. The full [Sprig](http://masterminds.github.io/sprig/) function library is available.

### `var "KEY"` — inject a variable

Looks up `KEY` in `variables`, then falls back to the OS environment. Errors if the key is missing in both. Inserts the raw value as text; YAML then types it like any other scalar, so `PORT=8080` becomes the number 8080. Quote the expression (`"{{ var "KEY" }}"`) to keep the value a string.

```yaml
network:
  vpc_id: {{ var "VPC_ID" }}
```

### `secret "KEY"` — inject a secret

Same lookup order as `var`, but the value becomes `"(sensitive)"` in `config` and the real value in `sensitive_config`. The path is recorded in `secret_paths`.

```yaml
database:
  password: {{ secret "DB_PASSWORD" }}
```

-> Sprig's `env "KEY"` function also reads OS environment variables, but returns an empty string if missing (no error) and does not consult the `variables` map. Prefer `var "KEY"` for consistent error handling.

## How values are typed

confstack reads YAML exactly as [go-yaml v4](https://github.com/yaml/go-yaml) does and adds no typing rules of its own. Unquoted scalars are typed by the library, which can surprise: `0012` is the number 10, `1_000` is 1000, `yes` and `on` stay strings, an unknown tag such as `!Ref X` is dropped (leaving `"X"`), and integers wider than 64 bits become approximate. **Quote a value to keep it as text.**

On top of the library, confstack only converts what Terraform cannot hold as is:

- **Timestamps** (an unquoted `2026-12-02`, as a value or a key) become RFC 3339 strings: `"2026-12-02T00:00:00Z"`. Fractional seconds and offsets are kept.
- **Numbers** arrive exactly: 64-bit integers without rounding, decimals as written (`1.10` is `1.1`), and `.inf` as infinity.
- **`.nan`** fails the read with a parse error, because Terraform numbers cannot represent NaN.

## Inheritance (`_templates` / `_inherit`)

Define reusable config blocks with `_templates` and apply them with `_inherit`. Templates are collected globally from all loaded layers.

```yaml
sqs_queues:
  _templates:
    standard:
      retention: 86400
      dlq: true
      visibility_timeout: 30

  notifications:
    _inherit: standard
    retention: 3600        # override after inheriting

  orders:
    _inherit:
      - template: standard
        except: [dlq]      # skip dlq from standard
      - template: critical  # then merge critical on top
```

Rules:

- `_inherit` accepts a string, a list of strings, or a list of `{template, except}` objects.
- Templates are merged left-to-right; the entry's own keys always win last.
- Template names must be globally unique across all loaded layers.
- Templates cannot themselves contain `_inherit`.
- `_templates` and `_inherit` are stripped from all outputs.

