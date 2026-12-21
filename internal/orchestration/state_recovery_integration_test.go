package orchestration

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ork/internal/adapters"
	"ork/pkg/events"
	"ork/pkg/logging"
	manifestcore "ork/pkg/manifest/core"
	"ork/pkg/runners"
	"ork/pkg/state"
	statebackends "ork/pkg/state/backends"
)

type testLogger struct{}

func TestMain(m *testing.M) {
	_ = os.RemoveAll(".ork")
	code := m.Run()
	_ = os.RemoveAll(".ork")
	os.Exit(code)
}

func (t testLogger) Debug(string, ...logging.Field) {}
func (t testLogger) Info(string, ...logging.Field)  {}
func (t testLogger) Warn(string, ...logging.Field)  {}
func (t testLogger) Error(string, ...logging.Field) {}
func (t testLogger) With(...logging.Field) logging.Logger {
	return t
}
func (t testLogger) AsDebugLogger() logging.DebugLogger {
	return &logging.NoopDebugLogger{}
}

type failingDestroyAdapter struct{}

func (a failingDestroyAdapter) Apply(ctx context.Context, c *manifestcore.Component, r runners.Runner) (adapters.ComponentApplyResult, error) {
	return adapters.ComponentApplyResult{State: state.EmptyComponentStateData(c.WorkDir)}, nil
}

func (a failingDestroyAdapter) Destroy(ctx context.Context, c state.ComponentState, r runners.Runner) error {
	return errors.New("planned destroy failure")
}

func (a failingDestroyAdapter) RequiredCapabilities() runners.Capabilities {
	return runners.Capabilities{}
}

func (a failingDestroyAdapter) SupportedSources() adapters.ComponentSourceSupport {
	return adapters.ComponentSourceSupport{}
}

func (a failingDestroyAdapter) ValidateAndLoadConfig(ctx context.Context, c *manifestcore.Component) (adapters.ComponentConfig, []events.Event, error) {
	return nil, nil, nil
}

func TestRunUpPersistsFailedPostApplyStage(t *testing.T) {
	stateRoot := t.TempDir()
	workRoot := t.TempDir()
	envID := "post-apply-failure"

	manifest := testManifest(stateRoot, manifestcore.Component{
		Name:    "setup",
		Type:    "script",
		Runner:  "local",
		WorkDir: workRoot,
		Source:  manifestcore.ComponentSource{Embedded: "exit 0\n"},
		Hooks: manifestcore.Hooks{
			PostApply: []manifestcore.Hook{{Command: "exit 7"}},
		},
	})

	err := RunUp(envID, manifest, testLogger{}, nil)
	if err == nil {
		t.Fatal("expected post_apply failure")
	}

	componentState := loadComponentState(t, stateRoot, envID, "setup")
	if componentState.Status != state.StatusFailed {
		t.Fatalf("status = %q, want %q", componentState.Status, state.StatusFailed)
	}
	if componentState.Stage != state.StagePostApply {
		t.Fatalf("stage = %q, want %q", componentState.Stage, state.StagePostApply)
	}
	if componentState.WorkDir == "" || len(componentState.Payload) == 0 {
		t.Fatalf("expected destroyable state to be preserved: %#v", componentState)
	}
}

func TestRunUpSkipsAppliedAndReappliesWithOption(t *testing.T) {
	stateRoot := t.TempDir()
	workRoot := t.TempDir()
	countFile := filepath.Join(t.TempDir(), "count")
	envID := "reapply"

	manifest := testManifest(stateRoot, manifestcore.Component{
		Name:    "setup",
		Type:    "script",
		Runner:  "local",
		WorkDir: workRoot,
		Source: manifestcore.ComponentSource{
			Embedded: `echo run >> "$COUNT_FILE"` + "\n",
		},
		Env: map[string]string{
			"COUNT_FILE": countFile,
		},
	})

	if err := RunUp(envID, manifest, testLogger{}, nil); err != nil {
		t.Fatalf("first up failed: %v", err)
	}
	assertLineCount(t, countFile, 1)

	if err := RunUp(envID, manifest, testLogger{}, nil); err != nil {
		t.Fatalf("second up failed: %v", err)
	}
	assertLineCount(t, countFile, 1)

	if err := RunUpWithOptions(envID, manifest, testLogger{}, nil, UpOptions{Reapply: true}); err != nil {
		t.Fatalf("reapply failed: %v", err)
	}
	assertLineCount(t, countFile, 2)
}

func TestRunUpSensitiveOutputFeedsSameRunButIsNotPersisted(t *testing.T) {
	stateRoot := t.TempDir()
	workRoot := t.TempDir()
	envID := "sensitive-output"

	manifest := testManifest(stateRoot,
		manifestcore.Component{
			Name:    "producer",
			Type:    "script",
			Runner:  "local",
			WorkDir: workRoot,
			Source: manifestcore.ComponentSource{
				Embedded: `echo "token=abc" >> "$ORK_OUTPUT_ENV"` + "\n",
			},
			Outputs: []manifestcore.Output{
				{Name: "token", Sensitive: true},
			},
		},
		manifestcore.Component{
			Name:      "consumer",
			Type:      "script",
			Runner:    "local",
			DependsOn: []string{"producer"},
			WorkDir:   workRoot,
			Source: manifestcore.ComponentSource{
				Embedded: `test "$TOKEN_FROM_PRODUCER" = "abc"` + "\n",
			},
			Env: map[string]string{
				"TOKEN_FROM_PRODUCER": "${producer.outputs.token}",
			},
		},
	)

	if err := RunUp(envID, manifest, testLogger{}, nil); err != nil {
		t.Fatalf("up failed: %v", err)
	}

	producerState := loadComponentState(t, stateRoot, envID, "producer")
	if _, ok := producerState.Outputs["token"]; ok {
		t.Fatal("expected sensitive producer output to be absent from persisted state")
	}

	consumerState := loadComponentState(t, stateRoot, envID, "consumer")
	if consumerState.Status != state.StatusApplied {
		t.Fatalf("consumer status = %q, want %q", consumerState.Status, state.StatusApplied)
	}
}

func TestRunUpBlocksOnFailedDestroyStage(t *testing.T) {
	stateRoot := t.TempDir()
	workRoot := t.TempDir()
	envID := "failed-destroy-blocks"
	manifest := testManifest(stateRoot, manifestcore.Component{
		Name:    "setup",
		Type:    "script",
		Runner:  "local",
		WorkDir: workRoot,
		Source:  manifestcore.ComponentSource{Embedded: "exit 0\n"},
	})

	current := state.New(envID, "test", &logging.NoopDebugLogger{})
	current.UpsertComponent(state.ComponentState{
		Name:    "setup",
		Type:    "script",
		Runner:  state.RunnerRef{Name: "local", Type: runners.RunnerTypeLocal},
		WorkDir: filepath.Join(workRoot, "ork", "test", envID, "setup"),
		Status:  state.StatusFailed,
		Stage:   state.StageDestroy,
	})
	saveState(t, stateRoot, envID, current)

	err := RunUp(envID, manifest, testLogger{}, nil)
	if err == nil {
		t.Fatal("expected up to block")
	}
	if !strings.Contains(err.Error(), "ork down -e <env-id>") || !strings.Contains(err.Error(), "--force") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRunDownPersistsFailedDestroyStage(t *testing.T) {
	stateRoot := t.TempDir()
	envID := "destroy-failure"
	adapterType := "test-failing-destroy"
	adapters.Register(adapterType, failingDestroyAdapter{})

	manifest := testManifest(stateRoot, manifestcore.Component{
		Name:   "setup",
		Type:   adapterType,
		Runner: "local",
	})

	current := state.New(envID, "test", &logging.NoopDebugLogger{})
	current.UpsertComponent(state.ComponentState{
		Name:    "setup",
		Type:    adapterType,
		Runner:  state.RunnerRef{Name: "local", Type: runners.RunnerTypeLocal},
		Status:  state.StatusApplied,
		Stage:   state.StagePostApply,
		Payload: map[string]interface{}{},
	})
	saveState(t, stateRoot, envID, current)

	err := RunDown(envID, manifest, testLogger{}, nil)
	if err == nil {
		t.Fatal("expected down to fail")
	}

	componentState := loadComponentState(t, stateRoot, envID, "setup")
	if componentState.Status != state.StatusFailed {
		t.Fatalf("status = %q, want %q", componentState.Status, state.StatusFailed)
	}
	if componentState.Stage != state.StageDestroy {
		t.Fatalf("stage = %q, want %q", componentState.Stage, state.StageDestroy)
	}
}

func TestRunDownForceSkipsFailedDestroyAndDeletesState(t *testing.T) {
	stateRoot := t.TempDir()
	workRoot := t.TempDir()
	envID := "force-destroy-failure"
	markerFile := filepath.Join(t.TempDir(), "force-marker")
	adapterType := "test-failing-destroy-force"
	adapters.Register(adapterType, failingDestroyAdapter{})

	manifest := testManifest(stateRoot,
		manifestcore.Component{
			Name:    "cleanup",
			Type:    "script",
			Runner:  "local",
			WorkDir: workRoot,
			Env: map[string]string{
				"MARKER_FILE": markerFile,
			},
		},
		manifestcore.Component{
			Name:   "broken",
			Type:   adapterType,
			Runner: "local",
		},
	)

	current := state.New(envID, "test", &logging.NoopDebugLogger{})
	current.UpsertComponent(state.ComponentState{
		Name:    "cleanup",
		Type:    "script",
		Runner:  state.RunnerRef{Name: "local", Type: runners.RunnerTypeLocal},
		WorkDir: filepath.Join(workRoot, "ork", "test", envID, "cleanup"),
		DestroyHooks: state.DestroyHooks{
			PreDestroy: []manifestcore.Hook{{Command: `echo forced > "$MARKER_FILE"`}},
		},
		Status:  state.StatusApplied,
		Stage:   state.StagePostApply,
		Payload: map[string]interface{}{},
	})
	current.UpsertComponent(state.ComponentState{
		Name:    "broken",
		Type:    adapterType,
		Runner:  state.RunnerRef{Name: "local", Type: runners.RunnerTypeLocal},
		Status:  state.StatusApplied,
		Stage:   state.StagePostApply,
		Payload: map[string]interface{}{},
	})
	saveState(t, stateRoot, envID, current)

	err := RunDownWithOptions(envID, manifest, testLogger{}, nil, DownOptions{Force: true})
	if err == nil {
		t.Fatal("expected forced down to report skipped failures")
	}
	var forcedErr *ForcedDownError
	if !errors.As(err, &forcedErr) {
		t.Fatalf("error = %T, want *ForcedDownError: %v", err, err)
	}
	if len(forcedErr.Failures) != 1 {
		t.Fatalf("forced failures = %d, want 1", len(forcedErr.Failures))
	}

	data, err := os.ReadFile(markerFile)
	if err != nil {
		t.Fatalf("expected force mode to continue to cleanup component: %v", err)
	}
	if strings.TrimSpace(string(data)) != "forced" {
		t.Fatalf("unexpected force marker content: %q", data)
	}

	assertStateDeleted(t, stateRoot, envID)
}

func TestRunDownUsesStoredDestroyHooksAndResolvedManifestEnv(t *testing.T) {
	stateRoot := t.TempDir()
	workRoot := t.TempDir()
	envID := "destroy-hooks"
	markerFile := filepath.Join(t.TempDir(), "destroy-marker")

	manifest := testManifest(stateRoot, manifestcore.Component{
		Name:    "setup",
		Type:    "script",
		Runner:  "local",
		WorkDir: workRoot,
		Source:  manifestcore.ComponentSource{Embedded: "exit 0\n"},
		Env: map[string]string{
			"TOKEN_FROM_PARAMS": "${inputs.destroy_token}",
			"MARKER_FILE":       markerFile,
		},
		Hooks: manifestcore.Hooks{
			PreDestroy: []manifestcore.Hook{{
				Command: `test "$TOKEN_FROM_PARAMS" = "abc" && echo destroyed > "$MARKER_FILE"`,
			}},
		},
	})
	manifest.Inputs = map[string]manifestcore.Input{
		"destroy_token": {},
	}

	if err := RunUp(envID, manifest, testLogger{}, map[string]string{"destroy_token": "abc"}); err != nil {
		t.Fatalf("up failed: %v", err)
	}

	manifest.Components[0].Hooks.PreDestroy = []manifestcore.Hook{{Command: "exit 99"}}
	if err := RunDown(envID, manifest, testLogger{}, map[string]string{"destroy_token": "abc"}); err != nil {
		t.Fatalf("down failed: %v", err)
	}

	data, err := os.ReadFile(markerFile)
	if err != nil {
		t.Fatalf("failed to read destroy marker: %v", err)
	}
	if strings.TrimSpace(string(data)) != "destroyed" {
		t.Fatalf("unexpected destroy marker content: %q", data)
	}

	assertStateDeleted(t, stateRoot, envID)
}

func testManifest(stateRoot string, components ...manifestcore.Component) *manifestcore.Manifest {
	return &manifestcore.Manifest{
		Name:    "test",
		Version: "v0alpha1",
		Metadata: manifestcore.Metadata{
			Owner: manifestcore.Owner{
				Name:  "test",
				Email: "test@example.com",
			},
		},
		State: &manifestcore.StateConfig{
			Backend: "local",
			Config: map[string]interface{}{
				"path": stateRoot,
			},
		},
		Runners: map[string]manifestcore.RunnerManifest{
			"local": {
				Type:   "local",
				Config: map[string]interface{}{},
			},
		},
		Components: components,
	}
}

func loadComponentState(t *testing.T, stateRoot string, envID string, componentName string) state.ComponentState {
	t.Helper()
	backend := statebackends.NewLocal(stateRoot, &logging.NoopDebugLogger{})
	manager := state.NewManager(state.Key{Project: "test", EnvID: envID}, backend)
	current, err := manager.Load()
	if err != nil {
		t.Fatalf("failed to load state: %v", err)
	}
	componentState, ok := current.FindComponent(componentName)
	if !ok {
		t.Fatalf("component %q not found in state", componentName)
	}
	return componentState
}

func saveState(t *testing.T, stateRoot string, envID string, current *state.OrkState) {
	t.Helper()
	backend := statebackends.NewLocal(stateRoot, &logging.NoopDebugLogger{})
	manager := state.NewManager(state.Key{Project: "test", EnvID: envID}, backend)
	if err := manager.Save(current); err != nil {
		t.Fatalf("failed to save state: %v", err)
	}
}

func assertStateDeleted(t *testing.T, stateRoot string, envID string) {
	t.Helper()
	backend := statebackends.NewLocal(stateRoot, &logging.NoopDebugLogger{})
	manager := state.NewManager(state.Key{Project: "test", EnvID: envID}, backend)
	exists, err := manager.Exists(context.Background())
	if err != nil {
		t.Fatalf("failed to check state existence: %v", err)
	}
	if exists {
		t.Fatal("expected state to be deleted")
	}
}

func assertLineCount(t *testing.T, path string, want int) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read %q: %v", path, err)
	}
	got := strings.Count(strings.TrimSpace(string(data)), "\n") + 1
	if got != want {
		t.Fatalf("line count = %d, want %d; content:\n%s", got, want, data)
	}
}

func TestSameEnvironmentInTwoProjects(t *testing.T) {
	root, work := t.TempDir(), t.TempDir()
	backend := statebackends.NewLocal(root, nil)
	const id = "pr-123"
	m := testManifest(root, manifestcore.Component{
		Name: "setup", Type: "script", Runner: "local", WorkDir: work,
		Source: manifestcore.ComponentSource{Embedded: "exit 0\n"},
	})
	for _, project := range []string{"shop", "billing"} {
		m.Name = project
		if err := RunUp(id, m, testLogger{}, nil); err != nil {
			t.Fatal(err)
		}
		current, err := backend.Load(t.Context(), state.Key{Project: project, EnvID: id})
		if err != nil {
			t.Fatal(err)
		}
		if got, want := current.Components[0].WorkDir, filepath.Join(work, ".orkops", project, id, "setup"); got != want {
			t.Fatalf("workdir %q, want %q", got, want)
		}
	}
	keys, err := backend.ListEnvironments(t.Context(), "")
	if err != nil || len(keys) != 2 || keys[0].Project != "billing" || keys[1].Project != "shop" {
		t.Fatalf("all projects: %v, %v", keys, err)
	}
	m.Name = "shop"
	if err := RunDown(id, m, testLogger{}, nil); err != nil {
		t.Fatal(err)
	}
	if exists, err := backend.Exists(t.Context(), state.Key{Project: "shop", EnvID: id}); err != nil || exists {
		t.Fatalf("shop still present: %v, %v", exists, err)
	}
	m.Name = "billing"
	if _, err := backend.Load(t.Context(), state.Key{Project: "billing", EnvID: id}); err != nil {
		t.Fatal(err)
	}
	if err := RunDown(id, m, testLogger{}, nil); err != nil {
		t.Fatal(err)
	}
}

func TestDownIgnoreNotFound(t *testing.T) {
	root := t.TempDir()
	const id = "pr-128"
	m := testManifest(root, manifestcore.Component{
		Name: "setup", Type: "script", Runner: "local", WorkDir: t.TempDir(),
		Source: manifestcore.ComponentSource{Embedded: "exit 0\n"},
	})
	if err := RunDown(id, m, testLogger{}, nil); !errors.Is(err, state.ErrNotFound) {
		t.Fatalf("default down should report missing state, got %v", err)
	}
	down := func() {
		t.Helper()
		if err := RunDownWithOptions(id, m, testLogger{}, nil, DownOptions{IgnoreNotFound: true}); err != nil {
			t.Fatal(err)
		}
		assertStateDeleted(t, root, id)
	}
	down()
	if err := RunUp(id, m, testLogger{}, nil); err != nil {
		t.Fatal(err)
	}
	down()
	down()
}

func TestDownIgnoreNotFoundRejectsInvalidState(t *testing.T) {
	root := t.TempDir()
	m := testManifest(root)
	dir := filepath.Join(root, m.Name, "pr-128")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, data := range []string{"invalid", `{"project":"other","env_id":"pr-128"}`} {
		if err := os.WriteFile(filepath.Join(dir, "state.json"), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		err := RunDownWithOptions("pr-128", m, testLogger{}, nil, DownOptions{IgnoreNotFound: true})
		if err == nil || errors.Is(err, state.ErrNotFound) {
			t.Fatalf("invalid state %q should fail cleanup, got %v", data, err)
		}
	}
}
