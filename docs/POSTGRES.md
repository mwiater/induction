# PostgreSQL pipeline configuration

Induction can load pipeline YAML from PostgreSQL while retaining local file
loading. PostgreSQL is optional for normal local pipeline execution.

The supported deployment uses:

| Resource | Value |
| --- | --- |
| Host | `<POSTGRES_HOST>` |
| Port | `5432` |
| Database | `appdb` |
| Schema | `induction` |
| Table | `pipeline_configs` |
| Read role | `induction_reader` |
| Write role | `induction_writer` |

The read role is used for pipeline execution and inspection commands. The
write role is used only by `syncPipelines`, `addPipelines`, and
`removePipelines`.

## Database setup

The database may run on the existing PostgreSQL host or in the PostgreSQL 18
container described by `.local/POSTGRES_SETUP_FOR_INDUCTION.md`. Do not create
a second database for Induction.

Connect as the administrator:

```bash
docker exec -it postgres-lan psql -U admin -d appdb
```

Create the schema and table:

```sql
CREATE SCHEMA IF NOT EXISTS induction AUTHORIZATION admin;
REVOKE ALL ON SCHEMA induction FROM PUBLIC;

CREATE TABLE IF NOT EXISTS induction.pipeline_configs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL UNIQUE,
    description TEXT,
    content TEXT NOT NULL,
    version INTEGER NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT pipeline_name_not_empty CHECK (length(btrim(name)) > 0),
    CONSTRAINT pipeline_content_not_empty CHECK (length(btrim(content)) > 0),
    CONSTRAINT pipeline_version_positive CHECK (version >= 1)
);
```

The `content` column must remain `TEXT`, not `JSONB`. Induction stores and
retrieves the exact YAML bytes so comments, formatting, multiline prompts, and
final newlines are preserved.

Create the current-revision trigger:

```sql
CREATE OR REPLACE FUNCTION induction.pipeline_config_updated()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    NEW.id := OLD.id;
    NEW.created_at := OLD.created_at;
    IF NEW.content IS DISTINCT FROM OLD.content THEN
        NEW.version := OLD.version + 1;
    ELSE
        NEW.version := OLD.version;
    END IF;
    NEW.updated_at := NOW();
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS pipeline_config_update_trigger
ON induction.pipeline_configs;

CREATE TRIGGER pipeline_config_update_trigger
BEFORE UPDATE ON induction.pipeline_configs
FOR EACH ROW
EXECUTE FUNCTION induction.pipeline_config_updated();
```

## Roles and permissions

Create separate login roles. Neither role should be a superuser or receive
database administration privileges:

```sql
CREATE ROLE induction_reader
WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION;

CREATE ROLE induction_writer
WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION;
```

Set passwords interactively so they do not appear in shell history:

```text
\password induction_reader
\password induction_writer
```

Grant the reader role used by normal Induction execution:

```sql
GRANT CONNECT ON DATABASE appdb TO induction_reader;
GRANT USAGE ON SCHEMA induction TO induction_reader;
GRANT SELECT ON induction.pipeline_configs TO induction_reader;
```

Grant the writer role used by the management commands:

```sql
GRANT CONNECT ON DATABASE appdb TO induction_writer;
GRANT USAGE ON SCHEMA induction TO induction_writer;
GRANT SELECT, DELETE ON induction.pipeline_configs TO induction_writer;
GRANT INSERT (name, content) ON induction.pipeline_configs TO induction_writer;
GRANT UPDATE (name, content) ON induction.pipeline_configs TO induction_writer;
```

The writer does not need to modify `id`, `version`, `created_at`, or
`updated_at`. The trigger owns those fields. The writer does not need
`TEMPORARY` because the Induction commands use parameterized statements and
do not create staging tables.

## Client authentication

On the machine running Induction, create a protected `.pgpass` file:

```bash
touch ~/.pgpass
chmod 600 ~/.pgpass
```

Add both role entries, using the actual passwords:

```text
<POSTGRES_HOST>:5432:appdb:induction_reader:READER_PASSWORD
<POSTGRES_HOST>:5432:appdb:induction_writer:WRITER_PASSWORD
```

Alternatively set `PGPASSFILE` to another owner-only password file. Induction
does not parse the password file itself; pgx/libpq-compatible lookup handles
authentication. Never put either password in `induction.yaml`, the DSN, logs,
or session JSON.

Verify each role without printing credentials:

```bash
psql -X -w -h <POSTGRES_HOST> -p 5432 -U induction_reader -d appdb \
  -c 'SELECT name, version, octet_length(content) FROM induction.pipeline_configs ORDER BY name;'

psql -X -w -h <POSTGRES_HOST> -p 5432 -U induction_writer -d appdb \
  -c 'SELECT name, version FROM induction.pipeline_configs ORDER BY name;'
```

## Induction configuration

Configure separate passwordless DSNs. The read DSN remains least-privilege;
the write DSN is used only by commands that change rows:

```yaml
configSources:
  postgres:
    enabled: true
    connectionString: host=<POSTGRES_HOST> port=5432 dbname=appdb user=induction_reader sslmode=disable
    writeConnectionString: host=<POSTGRES_HOST> port=5432 dbname=appdb user=induction_writer sslmode=disable
    schema: induction
    table: pipeline_configs
    connectionTimeout: 5s
    queryTimeout: 10s
    resourceBaseDir: ./pipelines
```

Defaults when the source is enabled are:

- `schema`: `induction`
- `table`: `pipeline_configs`
- `connectionTimeout`: `5s`
- `queryTimeout`: `10s`

`resourceBaseDir` has no default. It must be absolute when configured and is
used for relative local resources referenced by a database-backed pipeline.

For compatibility, read access may use `connectionStringEnv` instead of
`connectionString`, with the environment variable named by that setting
(default `INDUCTION_POSTGRES_DSN`). The write commands require an explicit
`writeConnectionString`.

## Supported commands

Read-only commands use the reader DSN:

```bash
induction postgresql check
induction postgresql listPipelines
induction postgresql showPipelines research
induction postgresql validatePipelines research
induction postgresql exportPipelines research --output /path/to/research.yaml
induction postgresql comparePipelines research --file /path/to/research.yaml
induction postgresql runPipelines
```

Management commands use the writer DSN:

```bash
induction postgresql syncPipelines
induction postgresql addPipelines --pipeline pipelines/research.yaml
induction postgresql removePipelines
```

`syncPipelines` reads only immediate `.yaml` and `.yml` files in `pipelines/`
and uses each filename stem as the database name. It inserts missing rows and
updates changed rows in one transaction. It never removes rows that are not
represented by local files. Use `--directory DIR` to select another root
directory.

`addPipelines` reads one local file, uses its filename stem, and rejects the
operation when that remote name already exists. `removePipelines` lists current
rows, accepts arrow-key selection, asks for `y`/`n` confirmation after Enter,
and refreshes the list after a successful deletion or cancellation.

`runPipelines` lists remote pipelines using the reader connection. Select one
with the arrow keys and press Enter to execute it through the same path as:

```bash
induction --pipeline postgres://research
```

Example interaction:

```text
> research (v3)
  cross-domain-research (v1)

Up/Down: select  Enter: remove  q/Esc: quit

Delete "research"? [y/N] y
```

All YAML is parsed and validated through the shared Induction pipeline loader
when validation is requested or when the pipeline is executed. The database
adapter does not rewrite or normalize YAML content.

## Network and TLS

For the trusted-LAN MVP, `sslmode=disable` matches the existing deployment,
but it does not encrypt YAML traffic. Bind PostgreSQL to the intended LAN
address, restrict ingress to the LAN, and do not expose port `5432` publicly.
For untrusted networks, configure PostgreSQL TLS and use explicit settings such
as `sslmode=verify-full` with trusted certificates and a matching hostname.
Induction does not override explicit PostgreSQL TLS settings.

## Operational verification

After configuration, verify the following:

```bash
induction postgresql check
induction postgresql listPipelines
induction postgresql syncPipelines
induction postgresql comparePipelines research --file pipelines/research.yaml
```

Confirm that a second `syncPipelines` with unchanged files reports no changed
rows, that a modified file increments its database version, and that a remote
pipeline absent from `pipelines/` remains present. Keep backups of the
database and local YAML files; the table stores only the current revision.
