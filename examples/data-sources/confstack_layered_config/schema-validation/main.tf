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
