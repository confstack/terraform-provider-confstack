package terraform

import (
	"context"
	"math/big"
	"os"
	"path/filepath"
	"testing"

	"github.com/confstack/terraform-provider-confstack/internal/domain"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	datasourceschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

func TestNewLayeredConfigDataSource(t *testing.T) {
	if _, ok := NewLayeredConfigDataSource().(*LayeredConfigDataSource); !ok {
		t.Fatalf("expected *LayeredConfigDataSource, got %T", NewLayeredConfigDataSource())
	}
}

func TestLayeredConfigDataSourceMetadata(t *testing.T) {
	ds := &LayeredConfigDataSource{}
	var resp datasource.MetadataResponse

	ds.Metadata(context.Background(), datasource.MetadataRequest{ProviderTypeName: "confstack"}, &resp)

	if resp.TypeName != "confstack_layered_config" {
		t.Fatalf("expected type name confstack_layered_config, got %q", resp.TypeName)
	}
}

func TestLayeredConfigDataSourceSchema(t *testing.T) {
	ds := &LayeredConfigDataSource{}
	var resp datasource.SchemaResponse

	ds.Schema(context.Background(), datasource.SchemaRequest{}, &resp)

	if resp.Schema.Description == "" {
		t.Fatal("expected non-empty schema description")
	}
	for _, attrName := range []string{"layers", "config", "sensitive_config", "flat_config", "loaded_layers", "secret_paths"} {
		if _, ok := resp.Schema.Attributes[attrName]; !ok {
			t.Fatalf("expected attribute %q in schema", attrName)
		}
	}

	schemaFile, ok := resp.Schema.Attributes["schema_file"].(datasourceschema.StringAttribute)
	if !ok || !schemaFile.Optional || schemaFile.Computed {
		t.Fatalf("expected optional string attribute schema_file, got %#v", resp.Schema.Attributes["schema_file"])
	}
	formatAssertion, ok := resp.Schema.Attributes["schema_format_assertion"].(datasourceschema.BoolAttribute)
	if !ok || !formatAssertion.Optional || formatAssertion.Computed {
		t.Fatalf("expected optional bool attribute schema_format_assertion, got %#v", resp.Schema.Attributes["schema_format_assertion"])
	}
}

func TestResolveErrorSummary(t *testing.T) {
	tests := []struct {
		err  error
		want string
	}{
		{&domain.SchemaLoadError{SchemaFile: "s.yaml", Cause: os.ErrNotExist}, "Invalid JSON Schema"},
		{domain.NewSchemaValidationError("s.yaml", nil), "Configuration does not match schema"},
		{&domain.LayerNotFoundError{LayerPath: "x.yaml"}, "Config resolution failed"},
	}
	for _, tt := range tests {
		if got := resolveErrorSummary(tt.err); got != tt.want {
			t.Errorf("resolveErrorSummary(%T) = %q, want %q", tt.err, got, tt.want)
		}
	}
}

// readWithSchema runs Read on a single layer with the given schema attributes and returns the response.
func readWithSchema(t *testing.T, layer, schemaDoc string, formatAssertion types.Bool) datasource.ReadResponse {
	t.Helper()
	ctx := context.Background()
	ds := &LayeredConfigDataSource{}
	ds.Configure(ctx, datasource.ConfigureRequest{}, &datasource.ConfigureResponse{})

	dir := t.TempDir()
	layerPath := filepath.Join(dir, "base.yaml")
	schemaPath := filepath.Join(dir, "schema.yaml")
	if err := os.WriteFile(layerPath, []byte(layer), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(schemaPath, []byte(schemaDoc), 0o644); err != nil {
		t.Fatal(err)
	}

	schemaResp := schemaResponse(t, ds)
	req := datasource.ReadRequest{
		Config: buildConfig(t, schemaResp.Schema, layeredConfigDataSourceModel{
			Layers:                stringListValue(t, []string{layerPath}),
			OnMissingLayer:        types.StringNull(),
			Variables:             types.MapNull(types.StringType),
			Secrets:               types.MapNull(types.StringType),
			FlatSeparator:         types.StringNull(),
			SchemaFile:            types.StringValue(schemaPath),
			SchemaFormatAssertion: formatAssertion,
			Config:                types.DynamicNull(),
			SensitiveConfig:       types.DynamicNull(),
			FlatConfig:            types.MapNull(types.StringType),
			LoadedLayers:          types.ListNull(types.StringType),
			SecretPaths:           types.ListNull(types.StringType),
		}),
	}
	resp := datasource.ReadResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
	ds.Read(ctx, req, &resp)
	return resp
}

func TestLayeredConfigDataSourceRead_SchemaConforms(t *testing.T) {
	resp := readWithSchema(t, "region: eu-west-1\n", "type: object\nrequired: [region]\n", types.BoolNull())
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
}

func TestLayeredConfigDataSourceRead_SchemaViolation(t *testing.T) {
	resp := readWithSchema(t, "regoin: eu-west-1\n", "type: object\nadditionalProperties: false\nproperties:\n  region: {type: string}\n", types.BoolNull())
	if resp.Diagnostics.ErrorsCount() != 1 {
		t.Fatalf("expected exactly one error diagnostic, got %v", resp.Diagnostics)
	}
	if got := resp.Diagnostics.Errors()[0].Summary(); got != "Configuration does not match schema" {
		t.Errorf("unexpected summary %q", got)
	}
}

func TestLayeredConfigDataSourceRead_SchemaFormatAssertion(t *testing.T) {
	schemaDoc := "type: object\nproperties:\n  vpc_cidr: {type: string, format: ipv4}\n"
	if resp := readWithSchema(t, "vpc_cidr: not-an-ip\n", schemaDoc, types.BoolNull()); resp.Diagnostics.HasError() {
		t.Fatalf("expected format to be annotation-only by default, got %v", resp.Diagnostics)
	}
	if resp := readWithSchema(t, "vpc_cidr: not-an-ip\n", schemaDoc, types.BoolValue(true)); !resp.Diagnostics.HasError() {
		t.Fatal("expected format violation with schema_format_assertion = true")
	}
}

func TestLayeredConfigDataSourceRead_InvalidSchema(t *testing.T) {
	resp := readWithSchema(t, "a: 1\n", "type: 42\n", types.BoolNull())
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected diagnostics for invalid schema")
	}
	if got := resp.Diagnostics.Errors()[0].Summary(); got != "Invalid JSON Schema" {
		t.Errorf("unexpected summary %q", got)
	}
}

func TestLayeredConfigDataSourceConfigure(t *testing.T) {
	ds := &LayeredConfigDataSource{}
	ds.Configure(context.Background(), datasource.ConfigureRequest{}, &datasource.ConfigureResponse{})
	if ds.resolver == nil {
		t.Fatal("expected resolver to be initialized")
	}
}

func TestOptionalString(t *testing.T) {
	if got := optionalString(types.StringNull()); got != "" {
		t.Fatalf("expected empty string for null, got %q", got)
	}
	if got := optionalString(types.StringUnknown()); got != "" {
		t.Fatalf("expected empty string for unknown, got %q", got)
	}
	if got := optionalString(types.StringValue("value")); got != "value" {
		t.Fatalf("expected value, got %q", got)
	}
}

func TestLayeredConfigDataSourceRead_Success(t *testing.T) {
	ctx := context.Background()
	ds := &LayeredConfigDataSource{}
	ds.Configure(ctx, datasource.ConfigureRequest{}, &datasource.ConfigureResponse{})

	dir := t.TempDir()
	layerPath := filepath.Join(dir, "config[prod].yaml")
	if err := os.WriteFile(layerPath, []byte("env: prod\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	schemaResp := schemaResponse(t, ds)
	req := datasource.ReadRequest{
		Config: buildConfig(t, schemaResp.Schema, layeredConfigDataSourceModel{
			Layers:          stringListValue(t, []string{domain.LiteralLayerPrefix + layerPath}),
			OnMissingLayer:  types.StringNull(),
			Variables:       types.MapNull(types.StringType),
			Secrets:         types.MapNull(types.StringType),
			FlatSeparator:   types.StringNull(),
			Config:          types.DynamicNull(),
			SensitiveConfig: types.DynamicNull(),
			FlatConfig:      types.MapNull(types.StringType),
			LoadedLayers:    types.ListNull(types.StringType),
			SecretPaths:     types.ListNull(types.StringType),
		}),
	}
	resp := datasource.ReadResponse{State: tfsdk.State{Schema: schemaResp.Schema}}

	ds.Read(ctx, req, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	var state layeredConfigDataSourceModel
	resp.Diagnostics.Append(resp.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected state diagnostics: %v", resp.Diagnostics)
	}
	if state.LoadedLayers.IsNull() {
		t.Fatal("expected loaded layers to be set")
	}
	var loaded []string
	resp.Diagnostics.Append(state.LoadedLayers.ElementsAs(ctx, &loaded, false)...)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected loaded layers diagnostics: %v", resp.Diagnostics)
	}
	if len(loaded) != 1 || loaded[0] != layerPath {
		t.Fatalf("expected loaded layer %q, got %v", layerPath, loaded)
	}
}

func TestLayeredConfigDataSourceRead_InvalidRequest(t *testing.T) {
	ctx := context.Background()
	ds := &LayeredConfigDataSource{}
	ds.Configure(ctx, datasource.ConfigureRequest{}, &datasource.ConfigureResponse{})

	schemaResp := schemaResponse(t, ds)
	req := datasource.ReadRequest{
		Config: buildConfig(t, schemaResp.Schema, layeredConfigDataSourceModel{
			Layers:          stringListValue(t, []string{}),
			OnMissingLayer:  types.StringNull(),
			Variables:       types.MapNull(types.StringType),
			Secrets:         types.MapNull(types.StringType),
			FlatSeparator:   types.StringNull(),
			Config:          types.DynamicNull(),
			SensitiveConfig: types.DynamicNull(),
			FlatConfig:      types.MapNull(types.StringType),
			LoadedLayers:    types.ListNull(types.StringType),
			SecretPaths:     types.ListNull(types.StringType),
		}),
	}
	resp := datasource.ReadResponse{State: tfsdk.State{Schema: schemaResp.Schema}}

	ds.Read(ctx, req, &resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected diagnostics for invalid request")
	}
}

func TestLayeredConfigDataSourceRead_ResolutionError(t *testing.T) {
	ctx := context.Background()
	ds := &LayeredConfigDataSource{}
	ds.Configure(ctx, datasource.ConfigureRequest{}, &datasource.ConfigureResponse{})

	schemaResp := schemaResponse(t, ds)
	req := datasource.ReadRequest{
		Config: buildConfig(t, schemaResp.Schema, layeredConfigDataSourceModel{
			Layers:          stringListValue(t, []string{filepath.Join(t.TempDir(), "missing.yaml")}),
			OnMissingLayer:  types.StringValue("error"),
			Variables:       types.MapNull(types.StringType),
			Secrets:         types.MapNull(types.StringType),
			FlatSeparator:   types.StringNull(),
			Config:          types.DynamicNull(),
			SensitiveConfig: types.DynamicNull(),
			FlatConfig:      types.MapNull(types.StringType),
			LoadedLayers:    types.ListNull(types.StringType),
			SecretPaths:     types.ListNull(types.StringType),
		}),
	}
	resp := datasource.ReadResponse{State: tfsdk.State{Schema: schemaResp.Schema}}

	ds.Read(ctx, req, &resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected diagnostics for missing layer")
	}
}

func schemaResponse(t *testing.T, ds *LayeredConfigDataSource) datasource.SchemaResponse {
	t.Helper()
	var resp datasource.SchemaResponse
	ds.Schema(context.Background(), datasource.SchemaRequest{}, &resp)
	return resp
}

func stringListValue(t *testing.T, values []string) types.List {
	t.Helper()
	elems := make([]attr.Value, len(values))
	for i, v := range values {
		elems[i] = types.StringValue(v)
	}
	list, diags := types.ListValue(types.StringType, elems)
	if diags.HasError() {
		t.Fatalf("unexpected list diagnostics: %v", diags)
	}
	return list
}

func buildConfig(t *testing.T, schema datasourceschema.Schema, model layeredConfigDataSourceModel) tfsdk.Config {
	t.Helper()
	objectType, ok := schema.Type().(basetypes.ObjectType)
	if !ok {
		t.Fatalf("expected object type, got %T", schema.Type())
	}
	values := map[string]attr.Value{
		"layers":           model.Layers,
		"on_missing_layer": model.OnMissingLayer,
		"variables":        model.Variables,
		"secrets":          model.Secrets,
		"flat_separator":   model.FlatSeparator,
		// Zero-value framework types are null, so tests that predate these attributes need no change.
		"schema_file":             model.SchemaFile,
		"schema_format_assertion": model.SchemaFormatAssertion,
		"config":                  model.Config,
		"sensitive_config":        model.SensitiveConfig,
		"flat_config":             model.FlatConfig,
		"loaded_layers":           model.LoadedLayers,
		"secret_paths":            model.SecretPaths,
	}
	obj, diags := types.ObjectValue(objectType.AttrTypes, values)
	if diags.HasError() {
		t.Fatalf("unexpected object diagnostics: %v", diags)
	}
	raw, err := obj.ToTerraformValue(context.Background())
	if err != nil {
		t.Fatalf("unexpected terraform value error: %v", err)
	}
	return tfsdk.Config{
		Raw:    raw,
		Schema: schema,
	}
}

// readLayer runs Configure + Read through the real resolver on a single layer file.
func readLayer(t *testing.T, layer string) (resp datasource.ReadResponse) {
	t.Helper()
	ctx := context.Background()
	ds := &LayeredConfigDataSource{}
	ds.Configure(ctx, datasource.ConfigureRequest{}, &datasource.ConfigureResponse{})

	layerPath := filepath.Join(t.TempDir(), "base.yaml")
	if err := os.WriteFile(layerPath, []byte(layer), 0o644); err != nil {
		t.Fatal(err)
	}

	schemaResp := schemaResponse(t, ds)
	req := datasource.ReadRequest{
		Config: buildConfig(t, schemaResp.Schema, layeredConfigDataSourceModel{
			Layers:          stringListValue(t, []string{layerPath}),
			OnMissingLayer:  types.StringNull(),
			Variables:       types.MapNull(types.StringType),
			Secrets:         types.MapNull(types.StringType),
			FlatSeparator:   types.StringNull(),
			Config:          types.DynamicNull(),
			SensitiveConfig: types.DynamicNull(),
			FlatConfig:      types.MapNull(types.StringType),
			LoadedLayers:    types.ListNull(types.StringType),
			SecretPaths:     types.ListNull(types.StringType),
		}),
	}
	resp = datasource.ReadResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("Read panicked: %v", r)
		}
	}()
	ds.Read(ctx, req, &resp)
	return resp
}

// objectAttrs unwraps a Dynamic holding an object into its attributes.
func objectAttrs(t *testing.T, d types.Dynamic) map[string]attr.Value {
	t.Helper()
	obj, ok := d.UnderlyingValue().(types.Object)
	if !ok {
		t.Fatalf("expected object, got %T", d.UnderlyingValue())
	}
	return obj.Attributes()
}

// numberOf lowers a value to tftypes and returns it as the *big.Float Terraform sees.
func numberOf(t *testing.T, v attr.Value) *big.Float {
	t.Helper()
	if d, ok := v.(types.Dynamic); ok {
		v = d.UnderlyingValue()
	}
	tv, err := v.ToTerraformValue(context.Background())
	if err != nil {
		t.Fatalf("lowering %v: %v", v, err)
	}
	var f big.Float
	if err := tv.As(&f); err != nil {
		t.Fatalf("value %v is not a number: %v", v, err)
	}
	return &f
}

// exactDecimal is the number an HCL literal with this text has (Terraform parses at 512 bits).
func exactDecimal(t *testing.T, s string) *big.Float {
	t.Helper()
	f, _, err := big.ParseFloat(s, 10, 512, big.ToNearestEven)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func stringOf(t *testing.T, v attr.Value) string {
	t.Helper()
	if d, ok := v.(types.Dynamic); ok {
		v = d.UnderlyingValue()
	}
	s, ok := v.(types.String)
	if !ok {
		t.Fatalf("expected string, got %T (%v)", v, v)
	}
	return s.ValueString()
}

func TestLayeredConfigDataSourceRead_ScalarFidelity(t *testing.T) {
	const layer = `release_date: 2026-12-02
releases:
  2026-12-02: v1.4.0
big_id: 123456789012345678
version: 1.10
limit: .inf
`
	resp := readLayer(t, layer)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	var state layeredConfigDataSourceModel
	if diags := resp.State.Get(context.Background(), &state); diags.HasError() {
		t.Fatalf("state: %v", diags)
	}

	for name, tree := range map[string]types.Dynamic{"config": state.Config, "sensitive_config": state.SensitiveConfig} {
		t.Run(name, func(t *testing.T) {
			attrs := objectAttrs(t, tree)
			if got := stringOf(t, attrs["release_date"]); got != "2026-12-02T00:00:00Z" {
				t.Errorf("release_date = %q", got)
			}
			releases := attrs["releases"]
			if d, ok := releases.(types.Dynamic); ok {
				releases = d.UnderlyingValue()
			}
			robj, ok := releases.(types.Object)
			if !ok {
				t.Fatalf("releases: expected object, got %T", releases)
			}
			if got := stringOf(t, robj.Attributes()["2026-12-02T00:00:00Z"]); got != "v1.4.0" {
				t.Errorf("releases key: got attrs %v", robj.Attributes())
			}
			if got, want := numberOf(t, attrs["big_id"]), exactDecimal(t, "123456789012345678"); got.Cmp(want) != 0 {
				t.Errorf("big_id = %s, want %s", got.Text('g', -1), want.Text('g', -1))
			}
			if got, want := numberOf(t, attrs["version"]), exactDecimal(t, "1.1"); got.Cmp(want) != 0 {
				t.Errorf("version = %s, want exactly 1.1", got.Text('g', 30))
			}
			if got := numberOf(t, attrs["limit"]); !got.IsInf() || got.Sign() <= 0 {
				t.Errorf("limit = %s, want +Inf", got.Text('g', -1))
			}
		})
	}

	t.Run("flat_config", func(t *testing.T) {
		flat := map[string]string{}
		if diags := state.FlatConfig.ElementsAs(context.Background(), &flat, false); diags.HasError() {
			t.Fatalf("flat: %v", diags)
		}
		want := map[string]string{
			"release_date":                  "2026-12-02T00:00:00Z",
			"releases.2026-12-02T00:00:00Z": "v1.4.0",
			"big_id":                        "123456789012345678",
			"version":                       "1.1",
		}
		for k, v := range want {
			if flat[k] != v {
				t.Errorf("flat_config[%q] = %q, want %q", k, flat[k], v)
			}
		}
	})
}

func TestLayeredConfigDataSourceRead_ScalarFidelityNaN(t *testing.T) {
	resp := readLayer(t, "value: .nan\n")
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected an error diagnostic for .nan")
	}
}
