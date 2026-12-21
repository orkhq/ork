# Ork 1.0 manifest patterns

Use the actual repository's paths, component names and checks. These are independent examples. Run from the directory containing the referenced files.

## Minimal local lifecycle

This disposable example tests ordering and output resolution with only a POSIX shell. Replace its sample commands with project operations for a real migration.

```yaml
version: ork/1.0
name: local-check
runners:
  local:
    type: local
    config: {}
components:
  prepare:
    type: script
    runner: local
    source:
      embedded: |
        echo "instance=$ORK_ENV_ID" >> "$ORK_OUTPUT_ENV"
    outputs:
      - name: instance
  verify:
    type: script
    runner: local
    depends_on: [prepare]
    env:
      INSTANCE: "${prepare.outputs.instance}"
    source:
      embedded: |
        test "$INSTANCE" = "$ORK_ENV_ID"
```

The top-level `name` identifies the project. Use 1–63 lowercase letters, digits or internal hyphens. If omitted, Ork derives the name from the manifest directory. Check the effective name before changing it. A rename changes where Ork looks for state.

For a legacy `metadata.id` manifest, check for active environments first. The new CLI rejects that field and cannot recover the old layout automatically. Arrange any authorized teardown with the previous CLI and original manifest before moving the name to the top level. Preserve unrelated metadata.

The CLI's `-e` selects an environment within the project. The keys under `components` name the components. Use `depends_on` to order them. For environment IDs, use 3–63 lowercase letters, digits or hyphens, starting with a letter and ending with a letter or digit.

## Existing Compose project

For an existing `compose.yaml` with an `api` service listening on port 8080, the following can replace the components above. The service must publish the container port, for example `ports: ["127.0.0.1::8080"]`. Use the real readiness endpoint. Both components run on the same host and this check needs curl.

```yaml
components:
  stack:
    type: docker-compose
    runner: local
    source:
      files:
        compose.yaml: ./compose.yaml
  ready:
    type: script
    runner: local
    depends_on: [stack]
    env:
      PORT: "${stack.outputs._meta.ports.services.api.8080}"
    source:
      embedded: |
        curl -fsS --retry 12 --retry-delay 1 --retry-connrefused --max-time 5 \
          "http://127.0.0.1:$PORT/health" -o /dev/null
```

- Ork scopes the Compose project name and discovers published ports. Select a host binding deliberately. Omitting the host address can expose a service beyond localhost. A remote runner's loopback belongs to that host.
- Compose teardown includes `down -v --rmi local`. Avoid shared volumes and destructive changes to existing data. Check fixed names, writable mounts, image tags, ports and project-level naming overrides.
- The adapter stages files into a separate working directory. Recheck build contexts, relative paths, environment files and mounts from there. Prefer one complete Compose file if override order matters. The files map has no guaranteed order.

## Source and cleanup contracts

Choose one source mode per component. The keys in `source.files` and `with` are runner destinations, and values are local source paths. Use `with` for supporting files. The runner cannot assume it has the repository checkout.

- **Script** accepts `source.embedded` or `source.files`. Every file in the latter is an entrypoint. Use a single driver for ordered steps. The default shell is `sh`. Scripts can read `ORK_ENV_ID` and write scalar outputs to `$ORK_OUTPUT_ENV` or `$ORK_OUTPUT_JSON`. Declare named outputs on the producer. Scripts have no automatic inverse. Define narrowly scoped cleanup through `hooks.pre_destroy` or `hooks.post_destroy` for resources the script creates.
- **Docker Compose** accepts `source.files`. The adapter supplies reserved `_meta` outputs automatically.
- **Terraform** accepts `source.path` pointing at a module directory or `source.embedded`. Map variables through `config.vars`. Verify provider account, resource naming, module dependencies and a distinct Terraform backend key or workspace per instance before applying. Ork's state backend is separate from Terraform's. Do not import shared resources or repurpose existing state as part of routine adoption.
- **CloudFormation** is experimental. Verify the installed adapter supports the required lifecycle before promising automated provisioning or cleanup.

Use `inputs` for parameters and `${inputs.name}` for references. Prefer ignored parameter files or existing credential providers for secrets. Sensitive outputs are available only during the producing run. Never require them for a later teardown.

The default backend stores state under `.ork/<project>/<env-id>/`. Runner work directories use `<workdir>/.orkops/<project>/<env-id>/<component>/`. Keep both out of commits without hiding unrelated source. Retain state and artifacts until teardown succeeds.
