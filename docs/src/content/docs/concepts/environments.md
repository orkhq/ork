---
title: Environments
description: How ork identifies and manages environment instances.
---

A project groups environments that share a manifest. For example, the `shop` project can have both `pr-123` and `demo`. The `billing` project can have its own `demo` on the same runner and state backend.

Set the project name at the top of the manifest.

```yaml
version: ork/1.0
name: shop
```

Without `name`, ork uses the directory containing the selected file. It lowercases the directory name, replaces runs of punctuation or spaces with a hyphen and trims surrounding hyphens. For example, `Shopping Cart/ork.yaml` becomes `shopping-cart`.

Use an explicit name for CI and shared backends. Two files in the same directory default to the same project. Switching `--file` alone does not isolate them. Renaming the project changes where ork looks for existing environments.

```sh
ork up --env-id pr-123
ork environments list
ork state inspect --env-id pr-123
ork down --env-id pr-123
```

ork scopes generated Compose project names and CloudFormation stack names. Make sure your scripts and explicitly named resources use distinct names when environments run together.

Use [`ork environments list`](/reference/cli/#environments-list) to find saved environments for the current project. Use `ork env ls --all` to see every project sharing the configured backend. The list reflects the last saved state, so a failed run can appear alongside successful ones.

## Runner files

On each runner, ork stages files under `<workdir>/.orkops/<project>/<env-id>/<component>/`. The optional `workdir` sets the base directory. For example, `workdir: /srv/work` puts the `api` component of `storefront` under `/srv/work/.orkops/storefront/pr-128/api/` for environment `pr-128`. Use `$ORK_WORKDIR` in scripts to refer to the component directory.

Runner files can remain after teardown. Keep them out of Git. Releases through `v0.1.0-dev.6` used `ork/` in place of `.orkops/`. Keep existing directories in place until `ork down` finishes because ork uses the paths saved at apply time.

## State Bundle

Each environment has a state bundle. The default local backend stores it at:

```text
.ork/<project>/<env-id>/
```

The bundle contains `state.json` and any artifacts that adapters need for teardown, such as Terraform state.

After a successful `down`, the environment state bundle is deleted.
