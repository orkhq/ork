---
name: ork
description: Operate existing Ork ephemeral environments. Use for environment discovery, inspection, provisioning, testing, troubleshooting and teardown, including coding tasks that need services in a repository with an Ork manifest. For first-time adoption or converting existing tooling to ork.yaml, use ork-migrate.
---

# Work with Ork environments

Use the project's existing Ork workflow for tasks that need running services. A review, documentation edit or investigation may need only static checks or saved state. Do not provision just because a manifest exists.

## Establish context and ownership

- Find the intended manifest, working directory, input sources and repository instructions. Check `ork version` and the relevant command help if capability is uncertain. If the CLI is absent, look for a repository wrapper or local binary. Do not invent commands or install software as a side effect of inspection.
- Use the same working directory, manifest, state location and input flags throughout the task. Examples assume `ork.yaml` and no extra inputs. Add `-f path/to/ork.yaml` and `--params-file path` as needed. CLI `--param` values override file values. Keep credentials out of command history and reports.
- Identify the project from top-level `name` or the normalized manifest directory name. Files in the same directory can share a project. Check the backend before reading it. `ork env ls -o json` lists the current project. Use `--all` for authorized cross-project discovery. Different projects can reuse an environment ID. Listing does not lock the environment.
- If the manifest uses legacy `metadata.id`, preserve the original manifest and state for recovery with the older CLI. Changing the name or backend can hide existing resources. An empty listing after a change does not establish that cleanup succeeded.
- For a named environment, verify the saved project and environment ID, runner targets and ownership before changing anything. A matching name or record does not establish permission. Do not reuse another task's environment by default. If discovery is unavailable or fails, never treat it as an empty result.

## Inspect and use

```sh
ork env ls
ork state inspect -e "$id"
```

Use the table first. It shows the last recorded component statuses, stages and runners. For a known output, use `--get` and check the exit status. For example, if the Compose component is `stack` and the service is `api`, the following reads the host port assigned to container port 8080.

```sh
ork state inspect -e "$id" --get stack.outputs._meta.ports.services.api.8080
```

Raw state may contain payloads, source, paths and operational data. Avoid dumping it in chat or logs. A saved `applied` status does not prove readiness. Confirm the endpoint from the correct runner or network and run the project's actual checks. An SSH runner's localhost is remote.

## Start a task-owned environment

1. Read the manifest and referenced scripts, Compose files, hooks and infrastructure targets before running them. Check external effects and any required authorization. A new ID does not isolate fixed ports, shared volumes, cloud resources, Terraform state or credentials. For parallel agents, use separate workspaces and appropriately isolated workers.
2. Pick a fresh task-specific ID such as `agent-42-a81fc2`. Valid IDs match `^[a-z][a-z0-9-]{1,61}[a-z0-9]$`. Confirm it is unused, including shared runner paths. Avoid concurrent writes to the same project and environment.
3. Record the project, chosen ID and original manifest revision for cleanup. Run `ork up -e "$id"`, inspect the result and perform the target test. Check for persistent state even if startup fails. Do not claim ownership of pre-existing resources found after a collision.
4. Preserve requested artifacts, test results and patches outside disposable directories before teardown. For a requested preview or demo, report how to access and remove it and leave it available for its intended lifetime.

## Recover and clean up

- For temporary test environments created in this task, run `ork down -e "$id"` when finished, including after test failures. For an existing environment, act only on a clearly authorized target. Check the saved identity, original runner access, destroy hooks and volume ownership first. Compose teardown can remove volumes and local images.
- After an interrupted apply, inspect the failed stage and partial resources. Retry only after addressing the cause and verifying that rerunning the step is safe. Normal `up` skips applied components. `--reapply` reruns them and may repeat external effects. Sensitive outputs from skipped producers are unavailable.
- For destroy-stage failures, preserve state and artifacts, fix the cause and retry `down` when authorized. Never automatically use `down --force` or delete state directories. Force can discard recovery data while leaving resources behind.
- Verify successful teardown with a fresh listing and relevant resource checks. If the state vanished unexpectedly or cleanup failed, report the uncertainty, remaining resources and next safe command. Include the project and environment ID, checks performed and whether the environment was retained or removed.
