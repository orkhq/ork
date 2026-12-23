package varresolvers

import (
	"context"
	"fmt"
	"strings"

	manifestcore "ork/pkg/manifest/core"
)

// InputsResolver resolves declared manifest inputs after defaults and supplied
// parameters have been merged.
type InputsResolver struct {
	Inputs map[string]string
}

// NewInputsResolver applies defaults and validates required inputs.
func NewInputsResolver(inputs map[string]string, schema map[string]manifestcore.Input) (*InputsResolver, error) {
	for key := range schema {
		if _, ok := inputs[key]; !ok {
			if def, ok := schema[key]; ok {
				if def.Default == "" && def.Required {
					return nil, fmt.Errorf("input variable %q is required but not provided", key)
				}

				inputs[key] = def.Default
			}
		}
	}

	return &InputsResolver{Inputs: inputs}, nil
}

func (r *InputsResolver) Resolve(ctx context.Context, expr string) (string, error) {
	if !r.CanResolveExpr(expr) {
		return "", fmt.Errorf("%q is not an input reference", expr)
	}
	parts := strings.Split(expr, ".")

	if val, ok := r.Inputs[parts[1]]; ok {
		return val, nil
	}

	return "", fmt.Errorf("input variable %q not found", expr)
}

// CanResolveExpr reports whether expr is an inputs.<name> reference.
func (r *InputsResolver) CanResolveExpr(expr string) bool {
	parts := strings.Split(expr, ".")
	return len(parts) == 2 && parts[0] == "inputs"
}
