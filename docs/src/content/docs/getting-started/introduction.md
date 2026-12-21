---
title: Introduction
description: Create, inspect and tear down independent environments from one ork manifest.
---

ork is a CLI for creating and managing ephemeral environments. Define the infrastructure, services and scripts your application needs in `ork.yaml`. Use the same manifest for a branch, a developer, a test run or a coding agent.

ork is in alpha. The `ork/1.0` value in `ork.yaml` identifies the manifest format. Fields and adapter behaviour can still change between releases.

## One project, two environments

Suppose your project is called `storefront`. Two branches change different parts of the checkout flow. From the directory containing your manifest, start an environment for each branch.

```sh
ork up -e feature-checkout
ork up -e feature-payments
ork env ls
```

For a project with four components, the list might look like this, with the last update time omitted.

```text
ENVIRONMENT       PROJECT     COMPONENTS  STATUS
feature-checkout  storefront  4           applied: 4
feature-payments  storefront  4           applied: 4
```

When the checkout review is complete, remove just that environment.

```sh
ork down -e feature-checkout
ork env ls
```

The payments environment keeps its own state and working directories. Run `ork down -e feature-payments` when its review is finished.

## How it works

- **Define the work.** [Components](/concepts/components/) can run scripts, start Compose services, provision Terraform modules or use the early CloudFormation adapter.
- **Choose where it runs.** Assign each component a [local or SSH runner](/concepts/runners/). ork follows dependencies and passes outputs such as published ports to later steps.
- **Inspect and recover.** [Saved state](/concepts/state-and-recovery/) records what ran and where. Use `ork state inspect` to check recorded progress and a health check to confirm a service is responding.

For parallel runs, use dynamic ports and give external resources distinct names. To run different builds, supply the appropriate image tag or source for each environment. The environment ID alone does not select a Git branch.

## Get started

[Run two local environments](/getting-started/quickstart/) with just a shell, [explore team workflows](/use-cases/) or [install the agent skills](/getting-started/skills/) to adopt ork in an existing repository.
