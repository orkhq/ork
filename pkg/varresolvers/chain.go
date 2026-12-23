package varresolvers

import (
	"context"
	"fmt"
)

// ChainResolver tries resolvers in order until one recognizes an expression.
type ChainResolver struct {
	Resolvers []Resolver
}

func (c *ChainResolver) Resolve(ctx context.Context, expr string) (string, error) {
	for _, r := range c.Resolvers {
		if r.CanResolveExpr(expr) {
			return r.Resolve(ctx, expr)
		}
	}
	return "", fmt.Errorf("could not resolve %q", expr)
}

func (c *ChainResolver) CanResolveExpr(expr string) bool {
	for _, r := range c.Resolvers {
		if r.CanResolveExpr(expr) {
			return true
		}
	}
	return false
}
