package varresolvers

import (
	"context"
	"os"
	"strings"
	"testing"

	manifestcore "ork/pkg/manifest/core"
)

const (
	unsetEnvVar = "ORK_TEST_UNSET"
	setEnvVar   = "ORK_TEST_SET"
)

func TestChainResolver(t *testing.T) {
	t.Setenv(unsetEnvVar, "")
	os.Unsetenv(unsetEnvVar)

	tests := []struct {
		name        string
		expr        string
		wantErrPart string
	}{
		{
			name:        "Scenario A - Typo in output name",
			expr:        "${producer.outputs.tokn}",
			wantErrPart: `output "tokn" not found`,
		},
		{
			name:        "Scenario D - sensitive output of a skipped component",
			expr:        "${vault.outputs.password}",
			wantErrPart: `not persisted in state`,
		},
		{
			name:        "Scenario E - Typo in input name",
			expr:        "${inputs.regoin}",
			wantErrPart: `input variable "inputs.regoin" not found`,
		},
		{
			name:        "Scenario C - Missing depends_on or a component that was never registered",
			expr:        "${db.outputs.url}",
			wantErrPart: `not yet executed`,
		},
		{
			name:        "Scenario F - Host Environment not set",
			expr:        "${ORK_TEST_UNSET}",
			wantErrPart: `env variable "ORK_TEST_UNSET" not set`,
		},
	}

	varResolver := NewEnvResolver()
	inputResolver := &InputsResolver{Inputs: map[string]string{
		"region": "eu-west-1",
	}}

	componentResolver := NewComponentResolver()
	componentResolver.RegisterComponentOutput("producer", []manifestcore.Output{{Name: "token"}}, map[string]string{"token": "abc"})
	componentResolver.RegisterUnavailableSensitiveOutputs("vault", []manifestcore.Output{{Name: "password", Sensitive: true}}, map[string]string{})

	resolvers := &ChainResolver{
		Resolvers: []Resolver{
			inputResolver,
			varResolver,
			componentResolver,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := InterpolateString(context.Background(), tc.expr, resolvers)
			if err == nil {
				t.Fatal("expected an error but got <nil>")
			}
			if !strings.Contains(err.Error(), tc.wantErrPart) {
				t.Fatalf("expected string to contain %q, got %q instead", tc.wantErrPart, err.Error())
			}
		})
	}
}

func TestChainResolverValues(t *testing.T) {
	t.Setenv(setEnvVar, "hello")

	tests := []struct {
		name string
		expr string
		want string
	}{
		{
			name: "input",
			expr: "${inputs.region}",
			want: "eu-west-1",
		},
		{
			name: "environment variable",
			expr: "${ORK_TEST_SET}",
			want: "hello",
		},
		{
			name: "component output variable",
			expr: "${producer.outputs.token}",
			want: "abc",
		},
		{
			name: "mixed - inputs & component output variable",
			expr: "${inputs.region}/${producer.outputs.token}",
			want: "eu-west-1/abc",
		},
	}

	varResolver := NewEnvResolver()
	inputResolver := &InputsResolver{Inputs: map[string]string{
		"region": "eu-west-1",
	}}

	componentResolver := NewComponentResolver()
	componentResolver.RegisterComponentOutput("producer", []manifestcore.Output{{Name: "token"}}, map[string]string{"token": "abc"})

	resolvers := &ChainResolver{
		Resolvers: []Resolver{
			inputResolver,
			varResolver,
			componentResolver,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := InterpolateString(context.Background(), tc.expr, resolvers)
			if err != nil {
				t.Fatalf("expected error to be <nil> got %q", err.Error())
			}

			if got != tc.want {
				t.Fatalf("expected want to be %q got %q instead", tc.want, got)
			}
		})
	}
}
