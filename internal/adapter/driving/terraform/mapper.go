package terraform

import (
	"context"
	"fmt"
	"math"
	"math/big"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// mapToTerraformDynamic converts a map[string]any to a types.Dynamic wrapping a types.Object.
func mapToTerraformDynamic(m map[string]any) (types.Dynamic, error) {
	v, _, err := mapToTerraformValue(m)
	if err != nil {
		return types.DynamicNull(), err
	}
	return types.DynamicValue(v), nil
}

// mapToTerraformValue recursively converts a Go value to an attr.Value + attr.Type pair.
func mapToTerraformValue(v any) (attr.Value, attr.Type, error) {
	if v == nil {
		return types.DynamicNull(), types.DynamicType, nil
	}

	switch val := v.(type) {
	case map[string]any:
		attrTypes := make(map[string]attr.Type, len(val))
		attrVals := make(map[string]attr.Value, len(val))
		for k, mv := range val {
			childVal, childType, err := mapToTerraformValue(mv)
			if err != nil {
				return nil, nil, fmt.Errorf("key %q: %w", k, err)
			}
			attrTypes[k] = childType
			attrVals[k] = childVal
		}
		objVal, diags := types.ObjectValue(attrTypes, attrVals)
		if diags.HasError() {
			return nil, nil, fmt.Errorf("creating object: %s", diags.Errors()[0].Detail())
		}
		return objVal, objVal.Type(context.Background()), nil

	case []any:
		if len(val) == 0 {
			tupleVal, diags := types.TupleValue([]attr.Type{}, []attr.Value{})
			if diags.HasError() {
				return nil, nil, fmt.Errorf("creating empty tuple: %s", diags.Errors()[0].Detail())
			}
			return tupleVal, tupleVal.Type(context.Background()), nil
		}
		elemTypes := make([]attr.Type, len(val))
		elemVals := make([]attr.Value, len(val))
		for i, item := range val {
			ev, et, err := mapToTerraformValue(item)
			if err != nil {
				return nil, nil, fmt.Errorf("list index %d: %w", i, err)
			}
			elemTypes[i] = et
			elemVals[i] = ev
		}
		tupleVal, diags := types.TupleValue(elemTypes, elemVals)
		if diags.HasError() {
			return nil, nil, fmt.Errorf("creating tuple: %s", diags.Errors()[0].Detail())
		}
		return tupleVal, tupleVal.Type(context.Background()), nil

	case string:
		sv := types.StringValue(val)
		return sv, types.StringType, nil

	case bool:
		bv := types.BoolValue(val)
		return bv, types.BoolType, nil

	case int:
		return numberValue(new(big.Float).SetInt64(int64(val)))

	case int64:
		return numberValue(new(big.Float).SetInt64(val))

	case uint64:
		return numberValue(new(big.Float).SetUint64(val))

	case float64:
		return floatValue(val)

	default:
		// Fallback: convert to string representation
		sv := types.StringValue(fmt.Sprintf("%v", val))
		return sv, types.StringType, nil
	}
}

func numberValue(f *big.Float) (attr.Value, attr.Type, error) {
	return types.NumberValue(f), types.NumberType, nil
}

// floatValue converts a float64 to the Terraform number an HCL literal with the same text would have:
// the shortest decimal that round-trips the float64, parsed at Terraform's 512-bit precision, so 1.1
// arrives as 1.1 rather than its binary approximation. Infinities are kept; NaN cannot be represented.
func floatValue(v float64) (attr.Value, attr.Type, error) {
	switch {
	case math.IsNaN(v):
		return nil, nil, fmt.Errorf("NaN is not supported")
	case math.IsInf(v, 0):
		return numberValue(big.NewFloat(v))
	}
	f, _, err := big.ParseFloat(strconv.FormatFloat(v, 'g', -1, 64), 10, 512, big.ToNearestEven)
	if err != nil {
		return nil, nil, fmt.Errorf("converting %v to a number: %w", v, err)
	}
	return numberValue(f)
}
