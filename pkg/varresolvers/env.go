package varresolvers

import (
	"context"
	"fmt"
	"os"
	"strings"
)

// EnvResolver resolves an expression as an operating-system environment name.
type EnvResolver struct{}

// NewEnvResolver creates an environment resolver.
func NewEnvResolver() *EnvResolver {
	return &EnvResolver{}
}

func (r *EnvResolver) Resolve(ctx context.Context, expr string) (string, error) {
	if !r.CanResolveExpr(expr) {
		return "", fmt.Errorf("%q is not an environment variable", expr)
	}
	val, ok := os.LookupEnv(expr)
	if !ok {
		return "", fmt.Errorf("env variable %q not set", expr)
	}
	return val, nil
}

// CanResolveExpr reports whether expr is an env variable reference e.g: ORK_OUTPUT_ENV.
func (r *EnvResolver) CanResolveExpr(expr string) bool {
	return !strings.Contains(expr, ".")
}
