# Data extension

## Guiding principles

Start with the simplest design that meets the need. Reuse Framework capabilities
and keep the extension focused on database work. Add complexity only when
experience building real applications shows a benefit that justifies the extra
work for application authors and maintainers.

Design the public API as a coherent whole. Make breaking changes where they
improve the design and update affected callers and tests directly. Omit
compatibility shims and migrations. Document only the intended behavior.

Use Framework's configuration ownership model to protect shared resources.
The operator sets resource limits in the executor owner's configuration. Each
extension enforces the limits appropriate to its operations. Applications and
skills cannot override those limits. Operator policy never supplies missing
application settings or credentials.

### Extension independence

Each extension owns its implementation, configuration interpretation, resource
management, lifecycle, and provider-specific behavior. Framework supplies
general-purpose execution, configuration delivery, validation, transformation,
cancellation, and diagnostics through its public contracts.

Adding an extension should ordinarily require no Framework changes. Any proposed
Framework enhancement must address a general-purpose need that benefits
Framework independently of the extension that prompted it.

Share implementation across extensions in the extensions repository when
demonstrated reuse justifies it.

## Binary resources

Use Framework's public `SkillResources` API to exchange temporary binary data
between skills in the same session. Framework owns resource creation, storage,
metadata and cleanup. A returned reference or session ID grants no access
after execution. To retain bytes, persist them through a storage extension
during execution and return the provider's identifier.

## Data hosting and ownership

Users choose their storage provider and grant their applications access through
Loomspan extensions. Cloud supports storage extensions in the same way it supports
other extensions. Supabase is an early integration target. Cloud leaves the choice
of provider to the user and has no recommended or default provider.

Users retain ownership and administrative control of their external data. They
manage provisioning, capacity, billing, backups, and retention with their provider.
In the initial release, Loomspan Cloud does not provision application databases,
meter external storage, or bill users for storage capacity. Deleting a Loomspan
application leaves its externally stored data intact.

## Documentation

Each extension owns its setup and usage guidance, including provider-specific
connection examples. This keeps the guidance useful to developers who use
Loomspan Framework directly. Cloud documentation covers Cloud-specific tasks
such as setting application variables. Provider documentation remains the
reference for administering the storage service.

## Extension configuration

Extensions use Loomspan Framework's existing executor configuration, skill
configuration, variable resolution, and publication mechanisms. The Decisions
extension illustrates how Framework delivers these settings. Each extension
interprets and validates its settings and manages its runtime resources.

In Loomspan Cloud, extensions must never fall back to Cloud's own configuration
or credentials. If required application settings are missing, the operation
fails. This rule applies to every extension.

## PostgreSQL extension

The first database extension will provide generic PostgreSQL connectivity using
standard PostgreSQL protocols and drivers.

The extension will operate independently of the database hosting provider and
Loomspan Cloud. Supabase will be an initial integration and verification target,
with provider-specific configuration guidance maintained within the extension's
documentation.

Provider-specific behavior will be accommodated through standard connection
configuration wherever practical. Additional provider-specific extensions may be
introduced when capabilities or authentication requirements justify them. Shared
implementation components may be extracted as those needs emerge.

Compatibility claims for individual hosting providers will be based on
verification against those providers.

### Integration dependencies

Build the PostgreSQL extension in `loomspan-extensions`, using Decisions as the
reference for Framework integration. Both the extension and the Cloud engine
need a Framework build with `consumerConfigGenerationId()` (PR 39) and the
session resource API and transform support (PR 40 series). Verify the actual
artifacts in the target environment before integration.

Cloud enforces [outbound network protections](../../security/network-isolation.md)
across extensions. Keep deployment-specific destination restrictions out of
the PostgreSQL extension. Development can proceed independently. Verify the
Cloud boundary before exposing arbitrary destinations to untrusted users.

### Named connections

Applications can define multiple named PostgreSQL connections in their executor
configuration. Each skill selects a connection by name in its configuration.
Cloud uses its existing application configuration and variable management for
these connections. No separate connection management system is needed.

Each named connection uses individual properties. V1 accepts the following
fields and leaves JDBC URL construction to the extension.

| Property | Required | Default |
| --- | --- | --- |
| `host` | Yes | — |
| `port` | No | `5432` |
| `database` | Yes | — |
| `username` | Yes | — |
| `password` | Yes | — |
| `ssl_mode` | No | `verify-full` |
| `ssl_ca_certificate` | No | No additional CA |

Use Framework variable references such as `{ $var: CRM_PASSWORD }` for
credentials. V1 does not accept connection strings or arbitrary driver options.

### Transport security

The operator controls permitted SSL modes through executor owner configuration.
By default, only `verify-full` is permitted. It requires encryption, certificate
chain validation, and hostname verification. Each named connection can select
a permitted mode. The extension rejects prohibited modes and fails on
certificate validation errors without falling back to a weaker mode.

V1 uses the configured Java trust store by default. Applications can supply an
additional PEM-encoded CA certificate for a single named connection. Trust stays
local to that connection. The extension accepts certificate contents, never a
filesystem path, and leaves the engine's global trust store unchanged.

In Cloud, paste the complete multiline PEM, including its BEGIN and END lines,
into an application variable such as `CRM_CA_CERTIFICATE`. Reference it in the
connection as `ssl_ca_certificate: { $var: CRM_CA_CERTIFICATE }`. Changes take
effect on the next successful publication.

### Parameterized SQL and JSONB

Application authors can ask an AI companion to design the database and skills
together or generate skills for an existing schema. They choose the tables,
relationships, and constraints. Skills can use relational columns, JSONB
documents, or both in the same query.

The application author defines the SQL statement in the skill configuration
and declares the skill's input schema. Runtime inputs cannot supply SQL text,
table names, or other SQL fragments.

JSONB support preserves structured values across the skill boundary. A skill
can accept an object or array as a JSONB parameter and return JSONB results as
structured values without requiring the caller to encode or parse JSON strings.

Separate extensions will handle file and object storage, such as Amazon S3.

### SQL parameter binding

As with the Decisions extension, Framework validates business input and applies
any JSLT `input_transform` before passing the resulting object to the executor.
Authors can omit the transform when the input already has the expected shape.

Named SQL parameters match top-level executor input properties directly. For
example, `:customerId` takes its value from `customerId`. The PostgreSQL executor
binds values through prepared statements and handles PostgreSQL type conversion,
including JSONB.

Apply these rules to the executor input after any `input_transform`:

- Bind each referenced property with a non-null value to its named SQL parameter.
- Bind an explicitly supplied null as SQL `NULL`.
- If any referenced property is missing, fail the skill before executing SQL.
- Ignore input properties the SQL statement does not reference.

Bind each JSON object or array, including an empty array, as a single JSONB
value. V1 does not expand arrays into lists of placeholders or bind them as
native PostgreSQL arrays. Authors can use PostgreSQL functions to work with
individual elements. For example, given `{"customerIds":[103,205,307]}`:

```sql
SELECT id, name, state
FROM customers
WHERE id IN (
  SELECT value::integer
  FROM jsonb_array_elements_text(:customerIds)
)
```

#### Scalar parameter types

Configure pgJDBC with `stringtype=unspecified` and bind strings with
`setString`. PostgreSQL infers the type from the SQL context. The extension
does not inspect string contents or implement its own type inference.
Authors can use explicit SQL casts to select a type or resolve ambiguity,
for example `:customerId::uuid IS NULL`.

Bind booleans and numbers using their corresponding JDBC types, preserving
the precision available in the executor input. The initial extension
introduces no separate mapping language or general parameter type declarations.

#### Binary input parameters

Bind a `SkillResource` directly as binary data through JDBC `setBinaryStream`.
Without an `input_transform`, Framework resolves inputs marked with
`x-loomspan-resource: true` into handles automatically. An `output_transform`
alone does not change this behavior. No `binary_parameters` entry is required
for a handle.

Input JSLT receives verified references for marked resource fields and can
rename or duplicate them. Its result reaches the executor as JSON. List the
final SQL parameter names in `config.binary_parameters` to resolve strings as
binary inputs. In this example only `content` supplies bytes.

```yaml
input_schema:
  type: object
  properties:
    attachment: {type: string, x-loomspan-resource: true}
    caption: {type: string}
  required: [attachment, caption]
input_transform:
  language: jslt
  expression: '{"content": .attachment, "caption": .caption}'
config:
  connection: crm
  binary_parameters: [content]
  sql: |
    INSERT INTO documents (content, caption)
    VALUES (:content, :caption)
```

For each listed non-null parameter, call `invocation.resources().resolve(value)`.
Framework accepts a live handle or a valid reference in the current session.
Fail before SQL execution if resolution fails. Unlisted strings retain ordinary
string binding even when they begin with `ref://`. Missing parameters still
fail and explicit nulls bind as SQL `NULL`.

#### Named parameter syntax

Authored SQL accepts only named parameters. After the `:`, a name starts with
a letter or underscore and continues with letters, digits or underscores.
Match top-level executor input keys exactly, including case. Bind the same
value at every occurrence of a repeated name. Use `input_transform` to extract
nested properties. Parameter names do not support property paths.

Recognize parameters only outside string literals, quoted identifiers,
dollar-quoted text (including tagged delimiters), line comments and block
comments. Preserve PostgreSQL casts in both `:customerId::uuid` and
`CAST(:customerId AS uuid)`. Each expression binds only `customerId`.

Reject positional placeholders such as `$1` and JDBC `?` while preserving
PostgreSQL operators such as JSONB `?`, `?|` and `?&`.

Evaluate existing libraries against these requirements before implementing
a custom SQL scanner.

### SQL execution results

Statements that produce a result set, including writes with `RETURNING`, return
a JSON object containing a `rows` array. Each row is an object keyed by the
returned column labels, including aliases. A single row stays in the array.
An empty result is a successful response with `{"rows": []}`. The initial
result omits `rowCount` because callers can use the array length.

Data modification statements without a result set return an object containing
`affectedRows`, including when zero rows changed.

The executor preserves structured JSONB values and represents SQL nulls as JSON
nulls. Authors use Framework's `output_transform` to shape the business result
and `output_schema` to validate it.

#### Numeric results

- Return numeric columns as JSON numbers by default.
- Preserve each value and its available precision during serialization. Use
  `BigDecimal` for `NUMERIC` and `DECIMAL` without converting through `double`.
- Authors can cast a column to text, for example `customer_id::text AS customer_id`,
  when a caller needs a string to avoid precision loss.

#### Date and time results

Return date and time values as ISO 8601 strings. Preserve fractional seconds
when present, including microseconds. Keep the stored offset for `TIMETZ` and
normalize `TIMESTAMPTZ` to UTC. Leave `TIME` and `TIMESTAMP` without a time zone.

| PostgreSQL type | Example JSON value |
| --- | --- |
| `DATE` | `"2026-12-19"` |
| `TIME` | `"14:30:00"` |
| `TIMETZ` | `"14:30:00-08:00"` |
| `TIMESTAMP` | `"2026-12-19T14:30:00"` |
| `TIMESTAMPTZ` | `"2026-12-19T22:30:00.123456Z"` |

#### UUID results

Return PostgreSQL `UUID` values as lowercase, hyphenated JSON strings, such as
`"550e8400-e29b-41d4-a716-446655440000"`. Preserve SQL `NULL` as JSON null.
Another skill can pass the string directly as a parameter using the existing
string type inference rules. No UUID-specific configuration or transformation
is required.

#### PostgreSQL array results

Automatically return native PostgreSQL arrays as JSON arrays. Apply the
existing result conversion rules to each element. Preserve element order,
null elements and multidimensional nesting. Omit PostgreSQL subscript bounds
because JSON arrays cannot represent them.

Return an empty array as `[]` and a SQL `NULL` array as JSON null. Both native
arrays and JSONB arrays produce JSON arrays on output. Passing either result
to another skill as an input array binds it as a single JSONB value.

#### Binary results

For each non-null `BYTEA` value, stream the JDBC column into a Framework
resource through `invocation.resources().create(...)`. Close the source stream
and put the generated `reference()` string in the JSON row under the column
label. This lets downstream skills use the bytes without embedding them in JSON.
Preserve SQL `NULL` as JSON null. An empty `BYTEA` produces a valid zero-byte
resource with its own reference.

Authors who need inline text can select `encode(content, 'base64') AS content`
or `encode(content, 'hex') AS content`. Those expressions return ordinary text.
The extension provides no binary encoding settings.

### Example PostgreSQL skills

Both skills use the application's named `crm` connection. These examples assume
a `customers` table with a generated integer `id` and a JSONB `attributes` column.

#### Create a customer

The input transform extracts the state from a nested address and passes the
attributes object intact. For a database result of `{"rows":[{"id":103}]}`,
the output transform publishes `{"customerId":103}`.

```yaml
name: createCustomer
description: Create a new customer
executor: postgresql

input_schema:
  type: object
  properties:
    customer:
      type: object
  required: [customer]

input_transform:
  language: jslt
  expression: |
    {
      "name": .customer.name,
      "state": .customer.address.state,
      "attributes": .customer.attributes
    }

config:
  connection: crm
  sql: |
    INSERT INTO customers (name, state, attributes)
    VALUES (:name, :state, :attributes)
    RETURNING id

output_transform:
  language: jslt
  expression: |
    {
      "customerId": .rows[0].id
    }

output_schema:
  type: object
  properties:
    customerId:
      type: integer
  required: [customerId]
```

#### Find customers

The caller's properties already match the SQL parameters. The output transform
returns the matching customers as an array, including `[]` when none match.

```yaml
name: findCustomers
description: Find active customers in a particular state.
executor: postgresql

input_schema:
  type: object
  properties:
    state:
      type: string
    minimumRevenue:
      type: number
  required: [state, minimumRevenue]

config:
  connection: crm
  sql: |
    SELECT id, name, annual_revenue, attributes
    FROM customers
    WHERE state = :state
      AND annual_revenue >= :minimumRevenue
      AND active = true
    ORDER BY annual_revenue DESC

output_transform:
  language: jslt
  expression: .rows
```

### SQL execution and transactions

Each PostgreSQL skill invocation executes a single SQL statement against a single
named connection. PostgreSQL manages statement-level transaction semantics.

Application authors may use PostgreSQL functions, common table expressions, and
other native database capabilities to implement atomic operations involving
multiple changes.

The initial extension will not provide multi-statement execution configuration
or transaction coordination across skill invocations. Reconsider these capabilities
when demonstrated application requirements justify their complexity.

Database commits are independent of subsequent Framework output processing and
downstream workflow execution. A failure in either step does not roll back a
committed write.

### Error handling and retries

The PostgreSQL extension uses Framework's existing executor failure and
diagnostic mechanisms. Configuration errors, parameter binding failures,
database errors, and execution timeouts fail the skill. Successful statements
that return no rows or affect zero rows remain successful.

Framework already provides both mechanisms through its executor API. The
extension calls `invocation.diagnostics().error(message)` to record useful
database details, including the SQLSTATE code when available. Recording a
diagnostic alone leaves the execution outcome unchanged. The executor propagates
the exception so Framework handles the failed skill through its usual path.

This design decision is settled. All PostgreSQL-specific error handling belongs
in the extension. The work requires no new Framework error handling, exception
types, or diagnostic APIs.

The extension does not automatically retry SQL execution. A database change
may have committed before a failure became observable. Application authors
design retry-safe operations where needed.

### Operator-controlled resource limits

The PostgreSQL extension enforces operator-configured limits on query duration,
returned rows, and result size in bytes for each invocation. If a result exceeds
either size limit, the skill fails explicitly. The extension never silently
truncates results.

The operator also caps concurrent database operations and open database
connections across all applications and named connections in the engine.
Idle connections count toward the open connection limit.

The extension respects Framework cancellation signals and uses the shorter of
the operator's timeout and any remaining Framework execution time. It uses
existing Framework configuration and lifecycle APIs to enforce these limits.

### Connection pooling

The PostgreSQL extension owns the HikariCP pools and shares one housekeeping
scheduler across them within the engine. It creates pools on first use, isolates
them by application and named connection, and respects the connection settings
captured for each invocation.

The operator sets the maximum size of each pool, which defaults to one connection.
Set `minimumIdle` to zero and retire idle connections so inactive applications
can release capacity.

Framework delivers the operator's settings. The extension configures HikariCP
to enforce each pool's maximum and enforces the aggregate connection limit
across its pools. Pool lifecycle and resource accounting stay in the extension.

### Generation-based resource lifecycle

The extension keys each pool by the executing YAML skill's captured
`consumerConfigGenerationId()` and named connection. Every successful
application publication starts a fresh generation, even with identical settings.
New work creates pools on first use. Pools never cross generations, so the
extension does not compare configurations or credentials to decide reuse.
A failed publication leaves the serving generation and its pools unchanged.

Previously admitted work retains its original settings and uses its own
generation's pools, even if it first requests a connection after republication.
All generations share the same operator-controlled aggregate limits.

Use Framework's `SkillReloader.onGenerationRetired()` notification to release
the retired generation's pools once its work has finished. Keep independent
idle cleanup and close all remaining pools at shutdown because retirement
notifications are best effort.

### Database session cleanup

V1 relies on HikariCP's standard cleanup when a connection returns to the pool.
The extension does not issue `DISCARD ALL` or add a custom session reset.

HikariCP resets JDBC state it tracks. Session changes made through SQL, such as
`SET TIME ZONE`, can persist when another invocation reuses that connection.
Skill authors should keep statements self-contained and avoid relying on
session state either persisting or being cleared between invocations.

### Resource availability and contention

Following the TypeSafe transport in the Decisions extension, the PostgreSQL
extension waits a bounded time for resources. The operator controls the
acquisition timeout, which defaults to five seconds. An earlier Framework
deadline or cancellation ends the wait sooner.

When the engine reaches its aggregate connection limit, the extension may
retire idle connections to accommodate new requests without interrupting
active operations.

If the extension cannot acquire the required resources in time, the skill fails
through Framework's existing failure and diagnostic mechanisms. The extension
does not automatically retry execution.

Defer advanced scheduling, resource reservations, and prioritization until
application requirements justify them.
