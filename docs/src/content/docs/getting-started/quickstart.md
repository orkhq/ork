---
title: Run your first environment
description: Create, inspect and tear down a local environment using the ork CLI and a shell.
---

Run the same local script in two environments, inspect their state and tear them down independently. You’ll need a shell on macOS or Linux. No cloud account or containers are required.

## 1. Install ork

On macOS with Homebrew, run

```sh
brew install orkhq/tap/ork
```

On Linux or macOS, you can also use the installer.

```sh
curl -fsSL https://tryork.dev/install | sh
```

Run `ork version` to verify your installation. See [installation options](/getting-started/installation/) for custom paths and source builds.

## 2. Create a manifest

Start in an empty directory.

```sh
ork init --name hello
```

Open the generated `ork.yaml`. The `setup` component runs a shell script on your machine. It writes a message to `$ORK_OUTPUT_ENV`, then a hook prints the captured value.

The project name is `hello`. You’ll give this particular run its own environment ID, `demo`.

## 3. Bring it up

```sh
ork up -e demo
```

Look for `hello from ork` followed by `Apply complete!`. Two directories now exist in your project.

| Path | What it holds |
| --- | --- |
| `.ork/hello/demo/` | State used for inspection, recovery and teardown |
| `.orkops/hello/demo/setup/` | The script and its output file on the local runner |

Keep both directories out of version control. On releases through `v0.1.0-dev.6`, look for the runner files under `ork/hello/demo/setup/` instead.

## 4. Inspect the result

```sh
ork state inspect -e demo
```

Find `setup` in the table. Its status should be `applied` and its stage should be `post_apply`. The table omits output values and artifact contents.

Read the saved message directly. This prints `hello from ork`.

```sh
ork state inspect -e demo --get setup.outputs.message
```

If a step failed, follow the [recovery guide](/concepts/state-and-recovery/) before continuing.

## 5. Start a second environment

From the same directory, start another instance without changing the manifest.

```sh
ork up -e demo-two
ork env ls
```

Look for two rows under the `hello` project. Both `demo` and `demo-two` should show one applied component.

## 6. Tear them down independently

```sh
ork down -e demo
ork env ls
```

The final hook prints a goodbye. ork removes `.ork/hello/demo/` and only `demo-two` remains in the list. Inspect it, then clean it up.

```sh
ork state inspect -e demo-two
ork down -e demo-two
ork env ls
```

You should now see `No saved environments found.`

The manifest and both script work directories remain. For scripts that create resources, add [destroy hooks](/concepts/lifecycle-hooks/) to handle cleanup.

## Try a second tool

[Run Docker Compose](/guides/docker-compose/) and pass a published port to a health check, or [use Terraform](/guides/terraform/) to provision infrastructure.
