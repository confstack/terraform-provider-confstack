## 1. Baseline

- [x] 1.1 Before any change, run `make test` and `make bdd` and record that they pass, as the reference for "no behavior change". Verify that `git grep -n UnmarshalYAML -- '*.go'` finds no custom node hooks.

## 2. Migration

- [x] 2.1 Replace the import `gopkg.in/yaml.v3` with `go.yaml.in/yaml/v4` in `internal/adapter/driven/yaml/parser.go`, `internal/adapter/driven/jsonschema/loader.go` and `internal/adapter/driven/jsonschema/helpers_test.go`, keeping the classic `NewDecoder`/`Decode` and `Unmarshal` calls. Update the comments that name yaml.v3. Verify with `git grep -n 'gopkg.in/yaml.v3' -- '*.go'` returning nothing.
- [x] 2.2 Run `go get go.yaml.in/yaml/v4@v4.0.0 && go mod tidy`. Verify that `go.mod` lists `go.yaml.in/yaml/v4 v4.0.0` as a direct requirement, that the `go` directive is unchanged, and that `go build ./...` succeeds.

## 3. Verification

- [x] 3.1 Run `make test` and `make bdd` and verify they pass with the same counts as the baseline (BDD 38/38).
- [x] 3.2 Run the e2e suite and verify it passes. Use `TF_ACC=1`; with OpenTofu, also set `TF_ACC_TERRAFORM_PATH=$(which tofu) TF_ACC_PROVIDER_NAMESPACE=hashicorp`.
- [x] 3.3 Run `make lint` and `openspec validate migrate-yaml-v4 --strict`, and verify both pass.

## 4. Docs

- [x] 4.1 Update the references to yaml.v3 / `gopkg.in/yaml.v3` in `CLAUDE.md`, `README.md` and `openspec/config.yaml`, if any. Verify with `git grep -nF 'gopkg.in/yaml.v3'` showing only `go.mod`/`go.sum` (if it stays an indirect requirement) or archived change history.
