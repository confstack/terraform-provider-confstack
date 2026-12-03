package jsonschema

import "go.yaml.in/yaml/v4"

func yamlUnmarshal(data []byte, out any) error { return yaml.Unmarshal(data, out) }
