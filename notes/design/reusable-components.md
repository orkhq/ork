# Reusable components

**Proposal for discussion.** The syntax below is a design sketch. The current CLI does not load packages. Start with trusted local directories and one runner per instance.

## Decision

Let teams give a group of ordinary ork components a public interface. The caller supplies a name, inputs, dependencies and an execution target. The package author supplies an internal dependency graph and chooses which outputs to expose. ork expands the graph before execution and owns scheduling, state, retries and teardown.

An adapter knows how to operate a tool. A reusable component describes how a team uses tools together. A package may contain just one script, a Terraform module with a team default, or several components. It does not execute a second `ork up` or maintain a second state backend.

## Calling a package

A developer wants a ready PostgreSQL instance with a known fixture set. They should not need to know the Compose service name, port metadata path or readiness command.

```yaml
version: ork/1.0
name: storefront
runners:
  local:
    type: local
    config: {}

components:
  db:
    uses: ./components/seeded-postgres
    runner: local
    inputs:
      fixture: checkout

  tests:
    type: script
    runner: local
    depends_on: [db]
    env:
      PGPORT: "${db.outputs.port}"
    source:
      files:
        test.sh: ./test.sh
```

The proposed command `ork state inspect -e pr-128 --get db.outputs.port` returns a single published port. The syntax for reading an output already exists. Making a package output available through it is new.

| Caller field | Contract |
| --- | --- |
| Component key | Instance identity. Calling the same directory twice creates two independent instances. |
| `uses` | Literal path relative to the calling manifest. Exactly one of `uses` and `type` is required. |
| `runner` | Required in the first version. All children run there. The caller owns connectivity and credentials. |
| `depends_on` | Optional external dependencies. They must finish before any child starts. |
| `inputs` | Named strings or expressions in the caller's scope. An output reference requires an explicit dependency. |

Reject other fields on a call in the first version. In particular, `with` already means [files to stage](../../pkg/manifest/core/schema.go) on a native component. Do not overload it or let the caller patch private children. The caller can add another component to run additional work.

## Authoring a package

```text
components/seeded-postgres/
  component.yaml
  compose.yml
  seed.sh
  fixtures/
    checkout.sql
```

```yaml
version: ork/component-v1alpha1
inputs:
  fixture:
    required: true
    description: Fixture set to load before the database is ready.

components:
  server:
    type: docker-compose
    source:
      files:
        compose.yml: ./compose.yml

  seed:
    type: script
    depends_on: [server]
    env:
      PGPORT: "${server.outputs._meta.ports.services.db.5432}"
      FIXTURE: "${inputs.fixture}"
    source:
      files:
        seed.sh: ./seed.sh
    with:
      checkout.sql: ./fixtures/checkout.sql

outputs:
  port:
    value: "${server.outputs._meta.ports.services.db.5432}"
    description: PostgreSQL port on the selected runner.
```

The supplied Compose file defines a service called `db`, publishes `127.0.0.1::5432` and uses project-scoped volumes. The script waits for a connection with a deadline, maps an allowed fixture name to a staged file and loads it idempotently. The example assumes a Docker Compose runner with PostgreSQL client tools and suitable authentication. Loopback is local to that runner. A client on a different runner needs a reachable endpoint.

### Package boundary

- `component.yaml` has a format version, optional input declarations, a nonempty set of components and optional output declarations. No project, backend, runner definitions or nested `uses` in the first version.
- Inputs reuse ork's string, required, default, description and sensitive semantics. Reject unknown inputs, missing required values and invalid references. Never evaluate an input value again as package syntax. Pass values through structured configuration or environment fields.
- Package references resolve only to declared inputs and sibling outputs. Files resolve relative to the package directory. Reject absolute package-owned source paths, path traversal and symlinks escaping that directory. Preserve native adapter source and `with` rules.
- Public outputs are named mappings to a single internal output reference. The package owns their names and descriptions. Require actual production of each declared value. Internal outputs become available to sibling dependencies as usual. External consumers wait for **all** children, including those that produce no outputs.
- Sensitivity propagates through direct references. Reject any attempt to downgrade a sensitive value. Never persist a sensitive export or expose it through `--get`. As today, a skipped producer cannot reconstruct a transient value. A new invocation that needs one must fail clearly.
- Private names are an interface boundary. Operators still need diagnostic state. A trusted package can execute arbitrary code on the chosen runner and may access its ambient credentials. File validation and output declarations do not sandbox scripts.

## Multiple runners in a local package

**Proposed extension after the single-runner pilot.** Treat execution targets as named bindings. A package declares the roles it needs. The root manifest decides which of its runners may fill them. This works with local package directories even if remote distribution never ships.

For example, a package can publish an image from a build worker and start the service on a preview VM. Its `component.yaml` could look like this.

```yaml
version: ork/component-v1alpha1
runner_roles:
  build:
    description: Builds and pushes the image to the team's registry.
  deploy:
    description: Runs Compose with read access to the registry.

components:
  image:
    type: script
    runner: build
    source:
      files:
        publish.sh: ./publish.sh
    outputs:
      - name: ref

  web:
    type: docker-compose
    runner: deploy
    depends_on: [image]
    env:
      IMAGE_REF: "${image.outputs.ref}"
    source:
      files:
        compose.yml: ./compose.yml

outputs:
  port:
    value: "${web.outputs._meta.ports.services.web.80}"
```

The caller already defines `ci` and `preview-vm` in its root runner map. The call binds each role explicitly.

```yaml
components:
  storefront:
    uses: ./components/preview
    runners:
      build: ci
      deploy: preview-vm
```

The build script publishes an immutable image reference. The web component consumes that reference through Compose. ork transfers the value between runners. The registry makes the image available. Files, credentials, network reachability and localhost do not transfer with the output. The reported port belongs to the deployment host.

- Keep `runner: local` as the shorthand for a package without roles. When roles are declared, require a complete `runners` map and an explicit role on every child. Reject mixed forms, missing or extra bindings, undeclared roles and unknown targets. Permit both roles to bind to the same runner.
- Resolve literal bindings during graph expansion, before [runner lookup and capability checks](../../internal/orchestration/up.go). Each child must satisfy its adapter's capability requirements on the bound runner. A role name is local to the package. It never falls back to a root runner of the same name.
- Keep runner selection separate from ordinary string inputs. Do not allow a package input, environment variable or upstream output to redirect execution. If caller-side interpolation is introduced later, resolve it before planning against an explicit set of permitted runners.
- Record the resolved runner name and type per child, plus the instance's role map. Reject rebinding a live instance on retry or reapply. [Teardown](../../internal/orchestration/down.go) must use the saved binding and the original target, resolving credentials afresh. A reused runner name alone cannot prove that the host is unchanged. Fail closed if the original target cannot be verified.
- Binding a package to two runners entrusts its code with both execution contexts. Roles restrict selection. They do not prevent a package author from changing which script runs in a role. Review local package changes alongside runner permissions.

## Planning and identity

For the example, `db/server → db/seed → tests` is the execution order. The slash is for display only. Never concatenate those names into filesystem paths or use dotted component names in the existing output resolver.

1. Load each local package once per plan. Validate both scopes, source modes, references and cycles before provisioning. Include the caller and file location in diagnostics.
2. Assign each child a stable identity from the tuple of instance and child. Store the original tuple. Use a bounded, path-safe internal key with a reserved namespace and collision checks against ordinary components. Never include a version or input value in the identity. Native adapters must also preserve the instance distinction in generated resource names.
3. Attach caller dependencies to all roots and gate downstream steps on package completion. Resolve dynamic input values when their dependencies are available. Use one project, environment lock and state manager for the expanded graph.
4. Store an instance record with source identity, package digest, child identities and export bindings. Each child retains its own normal adapter checkpoints, payload, artifacts and runner reference. A package is a grouping, never an additional destroyable resource. Rebuild public outputs from saved child values instead of storing duplicate plaintext.
5. Keep ordinary state readable. Show the instance summary and child failures in inspection. Count actual executable components once in `env ls`. Report failed work using names such as `db/seed`.

## Lifecycle and recovery

| Event | Expected result |
| --- | --- |
| First apply | Persist the package plan and identity before side effects. A downstream job may use `db.outputs.port` only after seeding succeeds. |
| Seed fails | Record `db/seed` as failed. Do not start tests. Keep the server checkpoint so a retry can skip it, or tear it down on request. |
| Retry | Follow the existing [apply policy](apply-policy.md) per child. Re-evaluate exports when all children finish. A missing export fails the package without discarding completed work. |
| Reapply | Apply the same definition again under existing `--reapply` rules. Idempotence is the author's responsibility. Reapply never silently upgrades package code. |
| Down | Use stored identities and reverse the recorded child order. In this example, stop tests, run any seed cleanup, then remove the Compose project. Skip already destroyed children on retry. |
| Definition changed | Refuse to mix a live instance with a changed package. Report the expected digest and path. Require teardown with the original revision before switching versions. |
| Two instances | `orders` and `billing` may both contain a child named `server`. They must have distinct runtime names, work directories, output scopes and teardown records. |

For a local pilot, record a digest of the descriptor and all packaged source and supporting files. Require the original verified files when a retry or destroy depends on them. A cleanup worker must be able to check out that revision. Do not silently fetch current code, archive arbitrary secrets in state or assume an old runner work directory exists. Continue to require the root manifest for backend and runner access.

## Can this replace the PostgreSQL adapter?

The example above is a disposable server, which Compose already knows how to remove. A [database on a shared cluster](postgres-database.md) is a different problem. A team with a provisioning helper could package the following instead.

```yaml
version: ork/component-v1alpha1
inputs:
  template:
    required: true
components:
  allocation:
    type: script
    env:
      SEED_TEMPLATE: "${inputs.template}"
    source:
      files:
        allocate.sh: ./allocate.sh
    outputs:
      - name: name
    hooks:
      pre_destroy:
        - command: preview-db release
outputs:
  name:
    value: "${allocation.outputs.name}"
```

Here `preview-db` is a hypothetical team tool installed on the runner. Both allocation and release need a stable, environment-specific ownership key. Propose exposing `ORK_PROJECT` and `ORK_COMPONENT_INSTANCE` alongside `ORK_ENV_ID` in package scripts and hooks. The helper uses all three plus its own ownership record. Release must work even if allocation timed out before returning its output.

Packaging does not fix lost provider IDs or grant permission to drop a resource by name. Without a recoverable helper, use a native adapter with durable checkpoints or retain the existing provisioning workflow. Do not promise arbitrary `apply.sh` and `destroy.sh` pairs safe recovery.

## Distribution and rollout

1. **Local pilot.** Start with `./components/...`, native children and one runner. Compare the same seeded database in a PR preview and an agent sandbox. Validate both with two instances in one manifest. Measure how many internal details callers still need to know.
2. **Local packages with runner roles.** Validate the same package with separate build and deploy runners, then with both roles bound to one runner. Test that invalid bindings fail before any side effect and that a changed binding cannot redirect cleanup.
3. **Deferred.** Remote package loading, mutable tags, nested packages, custom lifecycle entrypoints and registries are outside this proposal. Reject remote references. A future design must address code provenance, permissions, review and verified source availability for teardown.

### Acceptance tests for the pilot

- Exercise the same package on a local runner and an SSH runner. Verify paths resolve correctly from a different checkout directory.
- Reject cycles, undeclared inputs, private references, escaping paths and instance key collisions before any child runs.
- Verify output gating, sensitive output filtering, a failed seed followed by retry, and teardown after failed export validation.
- Interrupt teardown, retry from a second worker and verify no completed child is destroyed twice. Reject substituted package files.
- Run two instances with identical child names and confirm ports, state and Compose projects remain distinct. Ordinary manifests must produce unchanged plans.
