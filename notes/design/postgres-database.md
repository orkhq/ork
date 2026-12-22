# Should ork own a PostgreSQL database?

**Proposal for evaluation.** No CLI changes. The example uses an unimplemented adapter. Keep this off the release roadmap until a trial demonstrates an advantage over a reusable script.

## The decision

A component can own one disposable database on an existing PostgreSQL cluster. Its server, provisioning role and optional seed database belong to the team. An existing database supplied to an application is a connection setting. Referencing it never gives ork permission to drop it.

The useful test is whether the database must outlive a CI worker, be shared by several components and be removed independently of the server. If Compose already starts an isolated Postgres container for each environment, that component can own the whole service. If a team already provisions databases with Terraform, consume its outputs. Avoid giving two components authority over the same resource.

## Proposed manifest

A team runs a long-lived development cluster with a sanitised, idle seed database. Two PRs need to test incompatible migrations. The runner has a PostgreSQL service profile named `preview-admin`. The application has its own lower-privilege connection settings for that cluster. Access for that role must already be provided by the team's database policy.

```yaml
version: ork/1.0
name: storefront

runners:
  local:
    type: local
    config: {}

components:
  db:
    type: postgres-database
    runner: local
    config:
      service: preview-admin
      template: storefront_seed
    outputs:
      - name: name

  migrate:
    type: script
    runner: local
    depends_on: [db]
    env:
      PGDATABASE: "${db.outputs.name}"
    source:
      files:
        migrate.sh: ./migrate.sh

  api:
    type: docker-compose
    runner: local
    depends_on: [db, migrate]
    env:
      PGDATABASE: "${db.outputs.name}"
    source:
      files:
        compose.yml: ./compose.yml
```

The Compose service must forward `PGDATABASE` to its container. The provisioning connection can differ from the endpoint reachable by the application. Never pass the admin connection string downstream. The generated name is the only public output in this example. A reviewer can retrieve it with `ork state inspect -e pr-128 --get db.outputs.name`.

## Smallest useful contract

| Field | Meaning |
| --- | --- |
| Type | `postgres-database` owns exactly one new database. No attach, import, schema, user management or reset mode. |
| Runner | Local or SSH with `Exec` and PostgreSQL client tools. The runner resolves the connection profile and credentials. No database access from the orchestrator is required. |
| Source | None. No file staging. Migrations and data seeding belong to downstream components. |
| `config.service` | Required runner-local connection profile with a maintenance database and provisioning identity. Verify the actual cluster identity independently of this mutable alias. |
| `config.template` | Optional existing seed on that cluster. Omit to create an empty database from `template0`. Never modify or delete the seed. |
| `outputs.name` | Generated database name, available when declared. Never export a password or DSN. |
| Operational state | Version, creation token, requested name, template, verified cluster identifier, database OID and owner, ownership evidence and last completed checkpoint. Exclude credentials and database contents. |

Generate a PostgreSQL-safe name from the project, environment and component plus a unique suffix per creation attempt. Keep the suffix when shortening the name. Persist the name before creation and reuse it across retries. Never accept an arbitrary database name for deletion.

Run commands through the selected runner with explicit arguments and safe SQL identifier quoting. The [SSH runner](../../pkg/runners/ssh.go) reserves stdin for its wrapper. Do not require an interactive client or stdin-based SQL. Validate privileges and cluster identity before any mutation. If a managed service cannot supply trustworthy identity, leave it outside the initial support scope.

## Ownership and failure handling

| Event | Required behaviour |
| --- | --- |
| First `up` | Save intent under the environment lock before creating anything. Reject an existing database with the chosen name. Create the database, record its identity and an ownership marker, then verify access before exposing the output. |
| Interrupted create | Reconnect to the verified target. Resume a confirmed owned database. If the name exists without sufficient evidence, stop and report what needs inspection. Never infer ownership from the name alone. |
| Repeated `up` | Follow ork's normal skip semantics for applied components. Saved status is not a live health check. |
| `up --reapply` | Verify identity and access, then return the same name. Preserve writes. Refuse changed template, missing database or changed target. Rebuilding requires explicit teardown and a new apply. |
| `down` | Stop dependants first. Connect to the maintenance database. Verify cluster, database identity and ownership again. Drop only that database. Confirm absence before marking it destroyed. |
| Missing or busy database | Verified absence on the correct cluster completes cleanup. On active sessions fail and retain state for retry. Never force-disconnect clients by default. |
| Ambiguous target or ownership | Fail closed on a changed server, replaced database, missing marker or permission error. Never drop by name after a failed check. |

PostgreSQL [cannot create a database inside a transaction](https://www.postgresql.org/docs/current/sql-createdatabase.html). A crash between creation and marking can leave a database requiring manual review. A checkpoint reduces that window without eliminating it. The adapter must account for a second race between checking identity and [dropping by name](https://www.postgresql.org/docs/current/sql-dropdatabase.html). Restrict the pilot to an admin-controlled naming scope where other actors cannot replace databases during teardown. An ork state lock alone cannot enforce this.

A template must be idle at clone time. Use a sanitised seed and test simultaneous clones against the team's workload. Separate databases isolate writes for cooperating applications. They do not establish tenant security or independent resource limits. Check [connection privileges](https://www.postgresql.org/docs/current/ddl-priv.html) before trusting other users or agents with access.

## What would the adapter actually save?

A current script component can run a team-owned provisioning helper, write `name` to `$ORK_OUTPUT_ENV` and use a `pre_destroy` hook to release the database. The consuming components above stay identical. That is a strong baseline. The [script adapter](../../internal/adapters/script.go) itself has no destroy operation, so the helper needs its own way to recover identity if the script fails before recording the output.

| Team already has | Best first choice |
| --- | --- |
| A database per Compose environment | Keep Compose. No extra database component. |
| A service that allocates and releases databases safely | Wrap its API with a script and hook. A native wrapper may add little. |
| A shared cluster and hand-written cleanup across repos | Trial the adapter. Standardising ownership checks, retries and cleanup is the potential payoff. |
| A requirement to restore backups, anonymise data or run migrations | Keep those policies in dedicated components. The proposed adapter only allocates the database. |

## How far does this transfer?

Reuse the lifecycle questions across stores. Keep the identity, provisioning and deletion logic specific to each resource.

| Candidate | Resource and tradeoff |
| --- | --- |
| PostgreSQL | One database on a shared cluster. Template cloning is optional. [Database OID and owner](https://www.postgresql.org/docs/current/catalog-pg-database.html) help detect replacement within a cluster. |
| MySQL | A database can have a similar lifetime. [Database grants survive deletion](https://dev.mysql.com/doc/refman/8.4/en/drop-database.html), so names and access policy require separate treatment. |
| Neon | A [branch](https://neon.com/docs/reference/cli-branches) has a provider ID, parent and optional expiry. It can contain more than one database. Evaluate branch ownership independently. |
| Redis | A prefix is an application convention. [Redis Cluster only supports database zero](https://redis.io/docs/latest/commands/select/). Prefer a disposable service when independent teardown matters. |

Do not add a universal store interface or require matching adapters for all engines. Consider a second native adapter only when its own lifecycle repeatedly creates work that scripts or existing infrastructure adapters handle poorly.

## What to prove after state locking

1. Compare a reusable script and hook with this proposal on a real shared development cluster. Measure setup steps, required privileges, maintenance code and manual recovery incidents.
2. Run two environments from one template. Apply incompatible migrations. Remove one and verify the other's data and seed remain intact. Retry cleanup from a fresh worker using the same state and runner access.
3. Interrupt provisioning before creation, after creation and after marking. Test a busy database, a changed connection profile and a replacement with the same name. Require zero incorrect drops and a clear recovery path for every ambiguous case.
4. Demonstrate how the owner can record intent and provider identity during [apply](../../internal/orchestration/up.go). Today the [adapter contract](../../internal/adapters/registry.go) returns operational state at completion. Prototype a narrow checkpoint mechanism if needed. Do not introduce a parallel state store for PostgreSQL.

Promote the adapter if teams can remove repeated ownership and recovery code while retaining their current access model. If the hard parts still require an external allocator or bespoke admin tooling, publish a recipe and keep the adapter deferred.
