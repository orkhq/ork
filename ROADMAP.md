# ork roadmap

Our first priority is reliable teardown. If a CI job dies halfway through provisioning, the next job should be able to identify what ork created, clean it up safely and explain anything it couldn't remove.

These are our priorities in rough order. The sequence may change as we learn from people using the alpha. For what's available today, see the [documentation](https://tryork.dev).

## Now · Lifecycle reliability

1. **State locking.** Allow one lifecycle operation at a time per project and environment across local and object storage backends. Keep independent environments free to run in parallel.
2. **Adapter checkpointing.** Record progress around external operations so a retry can distinguish a failed request from one that succeeded before ork could save its outputs. Stop when ownership is uncertain.
3. **Runner workspace reuse.** Prefer the files used at apply time when the original workspace is intact. If files are missing, recover them from a known source where possible and explain what's needed otherwise.
4. **CloudFormation recovery.** Record the unique stack ID as early as possible, resume interrupted deletion and report why a stack failed to delete. Allow teardown after the template directory is gone.

Standalone `ork down` will continue to use the manifest to find state, resolve authentication and connect to runners. Reusing the runner workspace reduces dependencies on the original source checkout.

## Next · Adapter coverage and reuse

| Priority | Goal |
| --- | --- |
| Helm | Manage a chart release per environment and remove the right release during teardown. |
| Kubernetes | Apply raw manifests and track which resources belong to each environment. |
| OpenTofu | Extend the Terraform integration and verify apply, recovery and destroy with OpenTofu. |
| Reusable components | Define a group of components once in the repository, expose inputs and outputs, and let callers bind its runners. |

Each adapter should document its source formats, runner requirements, minimum tool versions, apply and reapply behaviour, teardown, outputs and handling of sensitive values. It should identify the checkpoints and artifacts needed to retry interrupted operations, including long-running cloud requests and setup tasks with no teardown.

## Later · Secrets and managed environments

**Secret providers.** Let teams use their existing stores and resolve secrets on the runner using its own identity where possible. Allow components to explicitly publish generated secrets back to a store. See the [secret provider proposal](notes/design/secret-providers.md).

**[orkd](#orkd-and-environment-lifetimes).** A preview should outlive the CI job that created it and expire even if the cleanup job never runs. The optional daemon would provide durable state, environment discovery, lifecycle coordination and scheduled teardown. After provisioning, authorised users could inspect, extend or tear down an environment without supplying the original manifest.

**Runner agents.** Start with remote execution and observations from the machines running the components. Use those observations for health checks, telemetry and drift detection before introducing opt-in reconciliation. See [runner agents](#runner-agents) and [health, telemetry and drift](#health-telemetry-and-drift).

## orkd and environment lifetimes

**Proposal.** The [orkd entrypoint](cmd/orkd/main.go) is a placeholder. The standalone CLI will continue to work without a daemon or agent.

Run the existing lifecycle engine behind an authenticated API. The CLI and API share planning, checkpointing and teardown behavior. Provide a built-in durable state backend for a basic installation and retain references to configured external backends where appropriate.

- Maintain a registry keyed by project and environment ID, with a unique creation identity for each lifetime. Record owner, creation time, expiry, operation history and structured events.
- Authorize listing, inspection, extension and mutation by project and environment. Serialize conflicting operations, including scheduled cleanup, across workers and coordinator restarts.
- Accept a manifest when provisioning. Resolve subsequent listing, inspection, extension and teardown from the registry. A changed definition or new apply may still require a manifest.
- Make TTL expiry part of the first managed release. A caller disappearing must not leave cleanup dependent on a CI callback.

### Recover without the original checkout

Today [down](internal/orchestration/down.go) still reads the manifest for the project, backend, inputs, runner connections and component environment. For managed environments, orkd must retain the backend configuration and authentication references needed to reach state independently of the original manifest. Define a versioned execution record for the remaining dependencies.

Record the project, environment ID, creation identity, manifest revision, ordered component checkpoints, adapter versions and payloads, runner targets, cleanup hooks, required artifacts and references to credentials or secrets. Keep credentials out of the record. Use durable references for any source or configuration needed again. Reject unattended cleanup when a required dependency exists only on an ephemeral worker.

Prove recovery by removing the original checkout, restarting the coordinator and completing teardown from another authorized session. Test interrupted apply and destroy as well as successful runs.

### Example managed workflow

The following CLI is illustrative. Assume the client is connected to orkd and the initial manifest names the project `storefront`.

```sh
ork up -e pr-128 --ttl 48h
```

From another authorized machine without a checkout, the project flag could select the registered project.

```sh
ork env ls --all
ork state inspect -p storefront -e pr-128
ork extend -p storefront -e pr-128 --ttl 24h
ork down -p storefront -e pr-128
```

Here `-p` addresses an existing project. Standalone project identity continues to come from the manifest or its directory. Report the resulting absolute expiry on creation and extension. Define whether an extension adds to the current deadline or sets a new duration from now before stabilizing the flag.

### Expiry and recovery

Persist an absolute deadline and creation identity before starting work. Scan for overdue records after restarts. When a deadline arrives, acquire the environment lock and recheck the deadline, identity and current operation. An old timer must never destroy a replacement environment. An accepted extension supersedes pending cleanup. Once teardown starts, reject extensions and report that cleanup is underway.

If apply is still running, coordinate cancellation at a safe checkpoint before teardown. Run ordinary reverse-order cleanup, including [published secret cleanup](notes/design/secret-providers.md). Keep state and artifacts on failure, retry transient failures with bounded backoff and surface unresolved cleanup to the owner. Never turn expiry into forced state deletion. Keep a history of the outcome after the active bundle is removed.

A useful acceptance test is to terminate the creating CI job, restart orkd, extend one environment and let another expire. Verify that only the expired creation is removed and that an unreachable runner leaves a recoverable record.

## Runner agents

Start with a versioned CLI invoked on demand through the existing transport, including SSH. Both standalone ork and orkd can invoke it. Keep shell execution available for adapters that do not need agent capabilities.

Instead of every adapter assembling native shell commands itself, an adapter can invoke a typed agent command through the runner transport. The agent then performs the operation inside the runner's network, filesystem, and provider-auth context.

```text
control plane or local ork
  -> lifecycle engine
    -> adapter
      -> runner transport
        -> agent CLI
          -> native tool or provider API
```

### Agent responsibilities

- inspect runner capabilities and native tool versions;
- stage or validate component source;
- execute typed Terraform, Compose, cloud, or script operations;
- use provider SDKs without moving credentials to the control plane;
- stream structured progress and diagnostics;
- return outputs, payload metadata, and artifact declarations;
- support cancellation and operation timeouts;
- report a stable machine-readable protocol version.

### Secrets on the runner

Use the agent to resolve [secret references and published outputs](notes/design/secret-providers.md) inside the selected runner’s identity and network context. Start with reads using ambient authentication. Later, allow a producer to publish directly to the user’s store and a consumer on another runner to resolve the saved reference. Negotiate these capabilities before execution. A runner lacking support must fail closed.

### Automatic installation

Automatic installation should leave an audit trail for each step.

1. Detect runner operating system and architecture.
2. Select a version compatible with the invoking Ork release.
3. Download from a trusted release source or use an existing cached binary.
4. Verify checksum and, when available, signature or provenance.
5. Install into an Ork-owned directory without modifying unrelated system tools.
6. Run a capability and protocol handshake before lifecycle work begins.

Offline and restricted runners should be able to use a preinstalled agent or a configured artifact mirror. Automatic installation must not silently require root access.

### Why agents come later

The current shell-based runner model is operationally simple and exposes real adapter requirements. Building agents after several adapters exist lets the protocol reflect observed common operations instead of mirroring one adapter's assumptions.

Agents should reduce runner setup and improve typed operations, but they must not erase the runner boundary. Provider SDK calls performed by an agent still use runner-local identity and network access.

## Health, telemetry and drift

Start with orkd periodically invoking one-shot agent checks. Collect supported runtime observations automatically and run explicitly configured application probes from the appropriate network. Consolidate results by project, environment, component and runner. Show timestamps and sources so an operator can distinguish a stale observation from a recent failure.

| View | Question | Source |
| --- | --- | --- |
| Desired | What should exist? | Versioned environment definition and declared checks |
| Applied | What did ork last do? | Durable lifecycle checkpoints, outputs and resource identities |
| Observed | What is running now? | Timestamped agent probes and adapter observations |

For example, a Compose API can be applied successfully, fail its health check and still be running the intended image. A healthy frontend can be running an unexpected image. Show health and drift separately. An unreachable runner means the observation is stale or unknown. A completed seed script has no ongoing service health to check.

Expose last check time, endpoint discovery, resource usage where available, and consolidated diagnostics through inspection and the API. Keep observations separate from teardown records. Scope access, redact sensitive data at the runner and bound retention. Avoid collecting raw process environments or unrestricted logs by default.

Consider a persistent agent later for outbound-only networks, streaming telemetry or lower detection latency. Validate the need against the cost of operating a long-lived process.

## Optional reconciliation

Start by reporting drift and the evidence behind it. Let adapters declare which differences they can detect and which repairs are safe to repeat. Require explicit opt-in for automatic changes. Developers may have modified a running environment intentionally.

Before repair, confirm the observation is fresh, the definition and creation still match, and teardown is not pending. Use the same operation lock and event history as manual changes. Bound attempts and surface persistent failures. Never infer permission to recreate a resource from a failed health check alone.

Webhooks, broader scheduling, organization policies and a dashboard can build on the same API as the product matures.

## Design principles

- ork coordinates the tools teams already use.
- Components execute in their selected runner context.
- State-backend authentication belongs to the Ork control process.
- Runner and provider authentication remain scoped to the runner.
- Keep reusable credentials out of persisted state.
- Every successful apply path must define a credible teardown or explicitly document why it cannot.
- The control plane, CLI and agents share the same lifecycle contracts.
- Protocol and persisted-state changes require versioning and migration rules.

## Open design questions

### Components and distribution

- Would a dedicated PostgreSQL adapter make database creation and cleanup substantially safer or easier than a [reusable component](notes/design/reusable-components.md)? We'll [evaluate that first](notes/design/postgres-database.md) before expanding to other stores.
- How should teams verify and trust remotely distributed components? We'll start with local components and defer remote packages and a registry until that question is settled.

### Runner agent protocol

- One general agent CLI versus a small family of adapter-specific agent CLIs.
- Whether native tools remain external dependencies or selected agents bundle libraries/SDKs.
- How agent and adapter versions negotiate compatibility.
- How bootstrap works for hosts without outbound internet access.
- How signed releases, checksums, mirrors, and rollback are managed.
- Which operations need streaming RPC semantics rather than one-shot CLI execution.
- How the control plane delegates runner identity without storing long-lived credentials.

These questions should be answered through prototypes and adapter experience before the protocol is declared stable.
