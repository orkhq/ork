---
title: Runners
description: Where components execute.
---

Runners are execution targets.

ork currently supports:

- `local`
- `ssh`

Adapters declare the capabilities they need. Runners expose capabilities such as:

- `Exec`
- `FileCopy`

Lifecycle hooks require `Exec`. Adapters that copy source files or artifacts require `FileCopy`.

## Local Runner

```yaml
runners:
  local:
    type: local
    config: {}
```

## SSH Runner

SSH runners execute through a remote shell wrapper and copy files over SSH/SFTP.

Set `auth.method` to `key` or `password`. Omitting it fails before the connection starts. ork reads the private key and known hosts file on the machine running the CLI. Both paths accept `~/` for that user’s home directory.

```yaml
runners:
  vm:
    type: ssh
    config:
      host: example.com
      port: 22
      user: deploy
      auth:
        method: key
        key_path: ~/.ssh/id_ed25519
      host_key:
        known_hosts: ~/.ssh/known_hosts
```

Configure exactly one host key mode. Prefer a verified `known_hosts` file. Reserve `host_key.insecure: true` for disposable development hosts. See [SSH runner settings](/reference/manifest/runners/#ssh).
