package terraform

import (
	"context"
	"math"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestMapToTerraformDynamic(t *testing.T) {
	val, err := mapToTerraformDynamic(map[string]any{
		"name":    "app",
		"count":   3,
		"enabled": true,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if val.IsNull() {
		t.Fatal("expected non-null dynamic value")
	}
}

func TestMapToTerraformValue_Nil(t *testing.T) {
	val, typ, err := mapToTerraformValue(nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !val.IsNull() {
		t.Fatal("expected null value")
	}
	if typ != types.DynamicType {
		t.Fatalf("expected dynamic type, got %T", typ)
	}
}

func TestMapToTerraformValue_NestedObjectAndList(t *testing.T) {
	val, _, err := mapToTerraformValue(map[string]any{
		"name": "app",
		"nested": map[string]any{
			"ports": []any{80, "http"},
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if val.IsNull() {
		t.Fatal("expected non-null object value")
	}
}

func TestMapToTerraformValue_EmptyList(t *testing.T) {
	val, _, err := mapToTerraformValue([]any{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if val.IsNull() {
		t.Fatal("expected non-null tuple value")
	}
}

func TestMapToTerraformValue_UnsupportedFallbackToString(t *testing.T) {
	val, typ, err := mapToTerraformValue(struct{ Name string }{Name: "x"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if typ != types.StringType {
		t.Fatalf("expected string type, got %T", typ)
	}
	if !strings.Contains(val.String(), "x") {
		t.Fatalf("expected stringified fallback value, got %q", val.String())
	}
}

func TestMapToTerraformValue_Primitives(t *testing.T) {
	tests := []any{"value", true, 5, int64(6), 7.5}
	for _, input := range tests {
		val, _, err := mapToTerraformValue(input)
		if err != nil {
			t.Fatalf("unexpected error for %T: %v", input, err)
		}
		if val.IsNull() {
			t.Fatalf("expected non-null value for %T", input)
		}
	}
}

func TestMapToTerraformValue_ObjectTypeRoundTrip(t *testing.T) {
	val, _, err := mapToTerraformValue(map[string]any{
		"service": map[string]any{
			"name": "api",
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	_, err = val.ToTerraformValue(context.Background())
	if err != nil {
		t.Fatalf("unexpected terraform conversion error: %v", err)
	}
}

func TestMapToTerraformValue_ExactNumbers(t *testing.T) {
	tests := []struct {
		name  string
		input any
		want  string // decimal text as an HCL literal, or "+Inf" / "-Inf"
	}{
		{"int beyond 2^53", int(123456789012345678), "123456789012345678"},
		{"int64", int64(-9223372036854775808), "-9223372036854775808"},
		{"uint64 max", uint64(18446744073709551615), "18446744073709551615"},
		{"float shortest decimal", float64(1.1), "1.1"},
		{"positive infinity", math.Inf(1), "+Inf"},
		{"negative infinity", math.Inf(-1), "-Inf"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			val, typ, err := mapToTerraformValue(tt.input)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if typ != types.NumberType {
				t.Errorf("type = %v, want NumberType", typ)
			}
			got := numberOf(t, val)
			switch tt.want {
			case "+Inf", "-Inf":
				if !got.IsInf() || (got.Sign() > 0) != (tt.want == "+Inf") {
					t.Errorf("got %s, want %s", got.Text('g', -1), tt.want)
				}
			default:
				if want := exactDecimal(t, tt.want); got.Cmp(want) != 0 {
					t.Errorf("got %s, want exactly %s", got.Text('g', 40), tt.want)
				}
			}
		})
	}
}

func TestMapToTerraformValue_NaNIsAnError(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("mapper panicked on NaN: %v", r)
		}
	}()
	if _, _, err := mapToTerraformValue(math.NaN()); err == nil {
		t.Fatal("expected an error for NaN")
	}
}
