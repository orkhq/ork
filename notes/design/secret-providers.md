# Secret providers and published outputs

**Proposal.** The YAML below sketches a future contract. The current CLI does not implement `secrets`, `publish` or the project and environment expressions shown here. Do not run these examples against an existing store.

## Decision

Let teams bring their own secret store. Declare a named provider once, read existing secrets by reference and publish new values directly from the component that produces them. The provider supplies access to the store. The producer owns the lifecycle of its published outputs. A separate component for each write would add an extra dependency and could force a plaintext handoff.

Today [component interpolation](../../internal/orchestration/up.go) happens in the orchestrating process. Declared sensitive outputs are available during that invocation and omitted from saved outputs. The [component resolver](../../pkg/varresolvers/component.go) cannot recover those values when a later run skips an applied producer. Publishing gives a runner a way to recover a specific output across runs without persisting its value in Ork state.

## Read an existing secret

```yaml
version: ork/1.0
name: storefront

secrets:
  myaws:
    type: aws/secretsmanager
    config:
      region: eu-west-1
      secret_id: storefront/shared

components:
  smoke:
    type: script
    runner: checks
    env:
      API_TOKEN: "${secrets.myaws.api_token}"
    source:
      files:
        smoke.sh: ./smoke.sh
```

These excerpts omit runner definitions. In this example, the provider reads the `api_token` property of an existing structured secret. The `checks` runner uses its own ambient identity. Reading grants Ork no ownership of the secret. Neither teardown nor TTL expiry may delete or change it.

Keep provider configuration specific to the store. AWS Secrets Manager, Google Secret Manager and 1Password are candidates. A provider must document how a property maps to a key, field or version, and which authentication modes it supports. Support read-only providers. Advertise publishing, version lookup and conditional deletion separately. Validate capabilities before starting work that depends on them.

## Publish a sensitive output

```yaml
version: ork/1.0
name: storefront

secrets:
  previews:
    type: aws/secretsmanager
    config:
      region: eu-west-1

components:
  database:
    type: terraform
    runner: infra
    source:
      path: ./database
    outputs:
      - name: password
        sensitive: true
        publish:
          provider: previews
          key: "previews/${project.name}/${environment.id}/database"
          on_destroy: delete

  api:
    type: docker-compose
    runner: app
    depends_on: [database]
    env:
      DB_PASSWORD: "${database.outputs.password}"
    source:
      files:
        compose.yaml: ./compose.yaml
```

The API keeps the existing component output syntax. The output declaration tells Ork to pass a reference between runners. For project `storefront` and environment `pr-128`, the proposed destination is `previews/storefront/pr-128/database`. Qualify keys further when multiple installations share a store.

1. The planner checks the dependency, provider and runner capabilities. Require `sensitive: true` and an explicit retention policy for published outputs. Reject ambiguous references and unsupported destinations before apply.
2. The control process checkpoints the intended destination and an ownership token unique to this environment creation. A later run may reuse the same environment ID.
3. The producer agent captures the value on `infra` and writes it directly to the provider with its runner identity. It returns a receipt containing the provider reference, object identity, version when supported and ownership evidence.
4. Ork saves the receipt before releasing dependent work. A later invocation can restore this reference when the producer is skipped. Unpublished sensitive outputs retain their current process-local lifetime.
5. The agent on `app` reads the referenced value with its own identity just before launching the consumer. It needs read access only. A denied read fails that step without falling back to the controller’s credentials.

## Resolution boundary

Represent deferred references as typed values through planning, state recovery and runner dispatch. The current [string resolver](../../pkg/varresolvers/base.go) would materialize a value too early. Start with whole-value references in component environment variables. Reject interpolation into command text, paths, runner bootstrap, state-backend configuration and other unsupported fields.

Keep resolved values and store credentials out of controller inputs, event payloads, diagnostics, inspection responses and telemetry. The agent must capture a published value before ordinary output transport. Reject execution on runners or adapters that cannot honor that boundary. Never fetch a secret on the controller as a compatibility fallback.

The receiving process can still print or persist a value. Native artifacts such as Terraform state may contain plaintext independently of output filtering. Review artifact handling before enabling a producer. If the deployment requires values to stay on the runner, block transfer of artifacts that could violate that requirement. See the [security model](../architecture/security-model.md) and [artifact persistence](../architecture/artifact-persistence.md).

## Failure, ownership and cleanup

| Situation | Required behavior |
| --- | --- |
| Destination already exists | Refuse to overwrite an unrelated object. A matching path alone proves no ownership. |
| Producer applied, publish failed | Preserve the producer’s teardown data and mark publication incomplete. Block dependents. Retry only if the agent can recover the output safely. |
| Write succeeded, receipt missing | Reconcile the saved intent with provider-side ownership evidence. If ambiguous, stop for review. |
| Consumer fails or the runner goes offline | Keep the reference and retry with authorized runner access. Do not silently substitute a different secret version. |
| Explicit `on_destroy: retain` | Leave the object in the store and report the retained reference to the owner. |
| Explicit `on_destroy: delete` | After the last dependent, destroy operation and hook that needs it, conditionally delete only the verified environment-owned object. |
| Ownership changed or deletion fails | Preserve the checkpoint for recovery. Never force deletion to satisfy a TTL. |

Manual and scheduled teardown use the same rules. Deletion needs a separate checkpoint so a retry can finish cleanup even when the producer has already been destroyed. Reject automatic deletion if a provider cannot enforce the required ownership checks.

## Rollout and acceptance criteria

Start with named, read-only references on an agent-capable runner. Then add publication, recovery across invocations and finally verified cleanup. A first end-to-end test should use two identities, interrupt the controller after a write, resume without reapplying the producer and verify that an unrelated secret survives teardown. Check controller-side events, state and captured artifacts for a test sentinel.

Open questions include provider-specific version pinning, rotation during reapply, revocation, and how to handle a new environment that reuses a key pending deletion. Coordinate these decisions with the [runner agent roadmap](../../ROADMAP.md#runner-agents).
