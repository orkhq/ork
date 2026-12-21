# ork
[![CLI](https://github.com/orkhq/ork/actions/workflows/cli.yml/badge.svg)](https://github.com/orkhq/ork/actions/workflows/cli.yml)

ork is an alpha-stage orchestration tool for ephemeral preview, test, and development environments.

It reads a manifest, runs components on local or remote runners, captures operational state, and tears environments down from that state. Learn more at [tryork.dev](https://tryork.dev).

## Status

ork is early and moving quickly. The core lifecycle is in place, but the manifest and adapter contracts should still be treated as alpha.

Current areas of focus:

- state-driven teardown and recovery
- local and remote runners
- script, Docker Compose, Terraform, and early CloudFormation components
- lifecycle hooks and component outputs
- state backend support for local files, AWS S3, and S3-compatible object stores
- safer handling of credentials, state, and sensitive outputs

## Quickstart

Install the CLI on macOS:

```sh
brew install orkhq/tap/ork
```

Or use the direct installer on Linux or macOS:

```sh
curl -fsSL https://tryork.dev/install | sh
```

Or build from source:

```sh
go build -o bin/ork ./cmd/ork
```

Create `ork.yaml`:

```yaml
version: ork/1.0

name: hello

metadata:
  description: Local script example
  owner:
    name: ork
    email: ork@example.com

runners:
  local:
    type: local
    config: {}

components:
  hello:
    type: script
    runner: local
    source:
      embedded: |
        echo "message=hello from ork" >> "$ORK_OUTPUT_ENV"
    outputs:
      - name: message
    hooks:
      post_apply:
        - command: echo ${hello.outputs.message}
      post_destroy:
        - command: echo ${hello.outputs.message} and bye now!
```

Run it:

```sh
bin/ork up --env-id demo
bin/ork environments list
bin/ork state inspect --env-id demo
bin/ork down --env-id demo
```

Ork identifies an environment by project and environment ID. Set top-level `name` to keep the project stable across checkouts. Otherwise Ork uses the manifest directory name. Give independent manifests in the same folder distinct names so they can both run `demo` safely.

To read one saved component output in a script, use `ork state inspect -e pr-128 --get gateway.outputs.url`.

Runner files live under `<workdir>/.orkops/<project>/<env-id>/<component>/`. Keep `.orkops/` and local state in `.ork/` out of version control. Releases through `v0.1.0-dev.6` used `ork/` for runner files. Leave those paths in place until teardown finishes.

**Alpha upgrade** — Tear down existing environments with the previous CLI before upgrading. Move `metadata.id` to top-level `name`. Ork now stores state under `.ork/<project>/<env-id>/` and does not migrate older state.

`ork environments list` (or `ork env ls`) shows environments in this project. Use `--all` for every project in the configured state backend and `-o json` for scripts. After a successful `down`, ork deletes the environment state bundle and the environment leaves the list. For repeatable CI cleanup, `ork down -e demo --ignore-not-found` succeeds when there is no saved state for that environment.

## Agent skills

Run the [skills CLI](https://github.com/vercel-labs/skills) from the root of the project where you want to use Ork.

```sh
npx skills add orkhq/ork
```

To install just one skill, append `--skill ork-migrate` or `--skill ork`.

- [`$ork-migrate`](.agents/skills/ork-migrate/SKILL.md) helps bring an existing workflow into Ork. Try “Use $ork-migrate to set up our Compose dependencies and seed script for parallel local development. Leave shared infrastructure alone.”
- [`$ork`](.agents/skills/ork/SKILL.md) works with an existing manifest. Try “Use $ork to run the integration suite in a fresh environment and clean it up afterwards.”

Running environments requires the Ork CLI and the tools used by your manifest. See the [agent skills guide](https://tryork.dev/getting-started/skills/) for example prompts and verification steps.

## Documentation

The public documentation lives in [`docs/`](docs/) and is built with Astro Starlight. Implementation contracts and architectural decisions are indexed in [`notes/README.md`](notes/README.md).

```sh
cd docs
npm install
npm run dev
```

## Development

Run the Go test suite:

```sh
go test ./...
```

Smoke tests live in `tests/`. Some require local tools or cloud credentials and are opt-in.

See [CONTRIBUTING.md](CONTRIBUTING.md) for development expectations, lifecycle review guidance, and documentation rules.

## Security

ork executes local and remote commands and persists operational state. Read [SECURITY.md](SECURITY.md) before using it with infrastructure credentials, and report suspected vulnerabilities privately.

## License

ork is licensed under the terms in `LICENSE`.
