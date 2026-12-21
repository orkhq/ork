package adapters

import "testing"

func TestRunnerWorkDir(t *testing.T) {
	ctx := NewAdapterContext("storefront", "pr-128", nil, nil)
	for base, want := range map[string]string{
		"":          ".orkops/storefront/pr-128/api",
		"./build":   "build/.orkops/storefront/pr-128/api",
		"/srv/work": "/srv/work/.orkops/storefront/pr-128/api",
	} {
		if got := ctx.BuildRunnerWorkDir(base, "api"); got != want {
			t.Errorf("workdir %q: got %q, want %q", base, got, want)
		}
	}
}
