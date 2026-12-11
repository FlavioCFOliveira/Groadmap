# Application Version Specification

The SPEC itself is not versioned (see `SPEC/README.md` and `CLAUDE.md` § Versioning Policy). Git tags are the canonical record of past application and schema versions.

## Versioning Strategy

### Application Version

The application version is defined in `cmd/rmp/main.go`:

```go
const version = "X.Y.Z"
```

This version is:
- Compiled into the binary at build time
- Displayed via `rmp version`, `rmp --version`, and `rmp -v`, which are three equivalent forms of the same request (`COMMANDS.md § Version`), together with the commit the binary was built from (see Build Identification)

The constant is the only source of the version number the binary reports. No linker
flag sets it, and none can: the Go linker's `-X` flag assigns a package-level string
variable, never a constant.

The constant does not name release artefacts. A release archive such as
`rmp-v1.2.1-linux-amd64.tar.gz` takes its version from the `v*` tag whose push
triggered the release workflow, not from this constant (see
`BUILD.md § Artifact Structure`). The Release Process below is what keeps the two
equal: it bumps the constant (step 2) before it creates the tag (step 8).

### Build Identification

Two builds of one version are not necessarily the same program. The version constant
changes only when a release bumps it, so a binary built from an unreleased commit, or
from a working tree with uncommitted changes, carries the same version as the released
binary. `rmp --version` therefore also reports the commit the binary was built from,
and whether that working tree had uncommitted changes, so that such a binary can be
told apart from the release.

#### Mechanism

The binary reads the build information that the Go toolchain embeds in the binaries
it builds, through `runtime/debug.ReadBuildInfo`. When `go build` or `go install`
compiles the main package inside a git working tree, with `-buildvcs` at its default
value `auto` or at `true`, the toolchain records the state of that tree among the build
settings. The two values differ only when the toolchain finds a repository but cannot
record its stamp: `auto` then builds an unstamped binary, and `true`, which both
workflows pass, fails the build instead.
Nothing else carries it: no linker flag, no build tag, no generated source file, and
no workflow step, and none may be added to carry the commit or to alter the recorded
state.

The binary reads exactly two build settings:

| Build setting | What the toolchain records | What the binary does with it |
|---------------|----------------------------|------------------------------|
| `vcs.revision` | The full hash of the checked-out commit | Displays its first seven characters |
| `vcs.modified` | `true` when git reports uncommitted changes in the working tree, otherwise `false` | Displays the `modified` marker when the value is exactly `true` |

It reads no other setting. In particular it does not read `vcs.time`, and it does not
read the main module's version, which the toolchain derives from the repository's tags:
the version number comes from the constant alone, and a second source could disagree
with it.

**What counts as modified.** The toolchain takes `vcs.modified` from git's own status
of the working tree at build time. A modified or staged tracked file sets it to `true`,
and so does an untracked file that git does not ignore. A file git ignores, such as
anything under `bin/`, does not. Measured on the Go version `BUILD.md § Go Toolchain`
requires: a clean commit with one new untracked file builds with `vcs.modified=true`,
and the same commit with one new ignored file builds with `vcs.modified=false`.

#### Short commit

The displayed commit is the first seven characters of `vcs.revision`, always exactly
seven. It is a fixed-length prefix, not git's abbreviation: `git rev-parse --short`
prints as many characters as the repository needs for a unique prefix, which can be
more than seven, so a test that compares the displayed commit with git MUST compare it
with the first seven characters of `git rev-parse HEAD`.

#### The three displays

| Build information | Line on stdout |
|-------------------|----------------|
| `vcs.revision` is at least seven characters long, and `vcs.modified` is not `true` | `Groadmap version <version> (commit <commit>)` |
| `vcs.revision` is at least seven characters long, and `vcs.modified` is exactly `true` | `Groadmap version <version> (commit <commit>, modified)` |
| Anything else | `Groadmap version <version> (commit unknown)` |

`<version>` is the application version constant, with no leading `v`, and `<commit>`
is the short commit. "Anything else" is closed: it is a binary for which
`runtime/debug.ReadBuildInfo` reports no build information, one whose build information
carries no `vcs.revision`, and one whose `vcs.revision` is shorter than seven
characters. The third display does not consult `vcs.modified`. The exact output of each
form of the command, with examples, is in `COMMANDS.md § Version`.

#### When there is no version-control data

The toolchain omits every `vcs.*` setting, and the binary shows the third display, in
each of the following cases. Each was measured on the Go version
`BUILD.md § Go Toolchain` requires:

- `go run ./cmd/rmp` does not stamp the binary it builds.
- A test binary built by `go test` carries no `vcs.*` settings either, so a unit test
  cannot observe the stamp of a real build through its own build information.
- A build from a copy of the source without its `.git` directory, such as an extracted
  source archive, carries none.
- A build with `-buildvcs=false` carries none.
- A build on a host where the `git` command cannot be run carries none under the
  default `-buildvcs=auto`: the build succeeds and the binary is simply unstamped.
  Under `-buildvcs=true`, which both workflows pass, the same build fails and writes
  no binary. The flag does not change the copy-without-`.git` case above: that build
  still succeeds unstamped with the flag present, and it is the workflows' stamp check
  that fails the build job on such a binary, before the release workflow uploads it (see
  `DEPLOY.md § How a Released Binary Carries Its Commit`).

`go install github.com/FlavioCFOliveira/Groadmap/cmd/rmp@<version>` belongs to the
same case, for the reason `go help build` gives under `-buildvcs`: the toolchain stamps
a binary only when the main package, the main module containing it, and the current
directory are all in the same repository, and a module built from the module cache is
in none.

The third display is therefore not a defect of the binary that shows it. It is a defect
of a release: a released binary MUST show the first display, naming the commit its tag
names (see `DEPLOY.md § How a Released Binary Carries Its Commit`).

#### Acceptance criteria

1. Two binaries of one version, built with `go build` from two different commits, each print a line naming the first seven characters of `git rev-parse HEAD` at the commit it was built from, so the two lines differ.
2. A binary built with `go build` from a working tree holding an uncommitted change to a tracked file prints `, modified` after its commit; a binary built from the same commit with a clean working tree does not.
3. `go run ./cmd/rmp --version` prints `Groadmap version <version> (commit unknown)`.
4. The rule that turns build information into one of the three displays is verified by a test that supplies the build information itself — at least a clean revision, a modified revision, no build information, no `vcs.revision`, and a `vcs.revision` shorter than seven characters — rather than by the build information of the test binary, which carries none.
5. No test compares a version line with a literal version number: a test that needs the number takes it from the application version constant.
6. `cmd/rmp/main.go` declares `version` as a constant, and neither workflow passes a `-X` linker flag.

### Database Schema Version

The database schema version is managed separately via `internal/db/schema.go`:

```go
const SchemaVersion = "X.Y.Z"
```

- Used for database migrations
- Stored in database `_metadata` table
- Independent from application version

## Semantic Versioning

Groadmap follows Semantic Versioning (SemVer):

```
vMAJOR.MINOR.PATCH

Example: v1.2.1
```

### Version Components

- **MAJOR**: Incompatible API changes or major architectural changes
- **MINOR**: New functionality, backward compatible
- **PATCH**: Bug fixes, backward compatible

## Version Independence

The application version and schema version are independent:

- Application version follows release cadence and SemVer
- Schema version increments only when a migration is added in `internal/db/migrations.go`
- Schema updates can happen without application version bumps and vice versa

## Migrations

This section covers **database schema** migrations, which alter the contents and structure of a roadmap's SQLite database. They are distinct from the **filesystem layout** migration, which relocates a roadmap's database within the data directory and is specified in `ARCHITECTURE.md § Filesystem Layout Migration`. The two mechanisms are independent: a schema migration runs when a specific database is opened; the layout migration runs once at startup against the data directory.

Neither covers the knowledge-graph store. Its on-disk format belongs to GoGraph, which converts a store in an earlier format one way when it opens it, and `rmp graph serve` backs the store up before that conversion (`GRAPH.md § Graph Store Format Migration`). That conversion is not a schema migration: it records nothing in `_metadata`, it does not change `SchemaVersion`, it is not part of the Migration Chain Guarantee below, and it neither requires nor causes a schema migration. A binary that refuses a converted graph store does so as a graph-store open failure (`GRAPH.md § Error Handling and Exit Codes`), not under `Database Schema Newer Than the Binary`, and its roadmap database is unaffected.

The `_metadata` table records the active schema version. Migration steps and their descriptions live in `internal/db/migrations.go`; the migration history is recoverable via `git log internal/db/migrations.go`.

### Current Schema Version

`SchemaVersion = "1.18.0"` (defined in `internal/db/schema.go`).

### Database Schema Newer Than the Binary

A binary supports exactly the schema versions up to its own `SchemaVersion`. It
knows every migration up to that version and nothing after it, so it cannot know
what a later migration changed: which columns exist, which rules the data obeys,
which values an enum may hold. Reading such a database could misreport it, and
writing to it could break an invariant the newer binary relies on. A database whose
stored schema version is newer than the binary's is therefore refused.

**The rule.** On every open of a roadmap database, before any table other than
`_metadata` is read and before anything is written, `rmp` reads
`_metadata.schema_version` and compares it with its own `SchemaVersion`, numerically
and component by component, so that `1.10.0` is newer than `1.9.0`. When the stored
version is newer, the open is refused:

- **For every command.** The refusal applies to every command that opens a roadmap
  database, those that only read it and those that write it alike. No command reads
  such a database in a degraded mode.
- **The line.** The command fails with `utils.ErrDatabase` and exit code `1`, and
  writes the line `DATABASE.md § Opening a Roadmap Database File` publishes for
  this condition. The line names the database file, states both versions — the one
  the database records and the one the binary supports — and the remedy, upgrading
  `rmp`, and carries no text of the SQLite driver.
- **Nothing is written.** The database file's contents are byte for byte what they
  were: no connection setting is written into the file, no migration runs, no schema
  is created, no row is read beyond `_metadata` and none is changed, no audit entry
  is written, and `_metadata.schema_version` is never lowered. Nothing is written to
  stdout. The only change the open may already have made is the mode repair of
  `ARCHITECTURE.md § Open-Time Permission Enforcement`, which precedes this check.
- **The web interface.** Its startup schema migration meets the refusal like any
  other open and treats it as a roadmap that could not be migrated, which is
  non-fatal (`WEB.md § Startup Schema Migration`, rule 6). Its read-only open path
  applies the same check, and a request that reads such a database is a read
  failure on the affected route, answered as `WEB.md § Routes and Pages` answers
  any other read failure.

A stored version equal to `SchemaVersion` is opened as it is, and an older one is
migrated forward as `Migration Chain Guarantee` below specifies.

### Migration Chain Guarantee

**The binary migrates a database created at any earlier schema version to the
current one.** The guarantee covers every schema version from the first, `1.0.0`,
which is the schema the binary created before any migration existed, to the
version immediately before `SchemaVersion`, whether or not a release published that
version. Opening such a database applies the pending migrations of
`internal/db/migrations.go`, and the result satisfies all of the following:

1. **Every intermediate migration is applied, in strict sequence.** The migrations
   whose target version is newer than the stored version are applied in ascending
   order of target version, compared numerically. None is skipped, none is
   reordered, and none is applied twice. A database at `1.0.0` passes through every
   migration up to `SchemaVersion`, one at a time.
2. **Each migration runs in its own transaction.** The migration's statements and
   the update of `_metadata.schema_version` to its target version commit together,
   or not at all. A migration that fails rolls back its own statements, leaves the
   database at the version the previous migration reached, and fails the invocation
   as `DATABASE.md § The failure surface` specifies; the migrations already
   committed stay committed, and the next open resumes from there.
3. **Each migration is idempotent.** Applying a migration to a database that
   already carries its effects changes nothing and raises no error, and opening a
   database already at `SchemaVersion` applies no migration at all.
4. **All data is preserved.** Every row of every table survives the chain with
   every value it held, except where the section of a migration below states a
   change that migration makes — a repair, a reclassification, or a backfill — and
   then exactly that change.
5. **The chain ends correct.** After the last migration,
   `SELECT value FROM _metadata WHERE key = 'schema_version'` returns
   `SchemaVersion`, `PRAGMA integrity_check` returns the single row `ok`, and
   `PRAGMA foreign_key_check` returns no row.

**The test suite verifies the chain from every released schema version.** It keeps
one fixture database for each released schema version, starting with the first,
`1.0.0`. A schema version is released when a published release of `rmp` creates new
databases at it. `1.0.0` has a fixture whether or not a release published it,
because it is the first version of the chain. Each fixture:

1. is a database at exactly that schema version, created by the schema of that
   version and populated with realistic data that exercises every table the version
   has;
2. is immutable once added: a later change to the schema adds a fixture for its own
   version when it is released, and never edits an existing one;
3. is migrated by the current binary on a copy, never in place, and the test
   asserts every item of the guarantee above for that copy: the final version is
   `SchemaVersion`, the integrity and foreign-key checks are clean, every row the
   fixture held is present with its values except for the changes the migrations
   below state, and a second open applies nothing.

A release that introduces a new schema version adds the fixture for that version in
the same release.

### Migration Commands

```sql
-- Check current version
SELECT value FROM _metadata WHERE key = 'schema_version';

-- Update version after migration
UPDATE _metadata SET value = '1.3.0' WHERE key = 'schema_version';
```

### Migration 1.1.0 → 1.2.0

```sql
-- Enforce at most one OPEN sprint at a time
CREATE UNIQUE INDEX IF NOT EXISTS idx_one_open_sprint ON sprints(status) WHERE status = 'OPEN';

-- Update schema version
UPDATE _metadata SET value = '1.2.0' WHERE key = 'schema_version';
```

### Migration 1.2.0 → 1.3.0

```sql
-- Add completion_summary column to existing databases
ALTER TABLE tasks ADD COLUMN completion_summary TEXT CHECK(completion_summary IS NULL OR length(completion_summary) <= 4096);

-- Update schema version
UPDATE _metadata SET value = '1.3.0' WHERE key = 'schema_version';
```

### Migration 1.6.0 → 1.7.0

Adds the required `title` column to the `sprints` table and backfills every
existing sprint with a deterministic title derived from its identifier, so that
pre-existing sprints satisfy the `NOT NULL` constraint after the column is added.

```sql
-- Add the title column only when it does not already exist (see
-- DATABASE.md § Migration Idempotency (ALTER TABLE ADD COLUMN)). When absent, run:
ALTER TABLE sprints ADD COLUMN title TEXT NOT NULL DEFAULT '' CHECK(length(title) <= 255);

-- Backfill each existing sprint with the literal title 'Sprint ' || id
-- (for example, sprint 5 becomes "Sprint 5")
UPDATE sprints SET title = 'Sprint ' || id;

-- Update schema version
UPDATE _metadata SET value = '1.7.0' WHERE key = 'schema_version';
```

This migration is idempotent: the `ADD COLUMN` step is guarded by the
column-existence check specified in `DATABASE.md § Migration Idempotency (ALTER TABLE ADD COLUMN)`, so
re-running the migration set against an already-migrated database is a no-op
rather than an error. Fresh databases created at schema version 1.7.0 receive the
`title TEXT NOT NULL` column directly from the `sprints` CREATE TABLE statement
and require no backfill.

### Migration 1.7.0 → 1.8.0

Adds the required `order_index` column to the `sprints` table and backfills every
existing sprint with a deterministic, collision-free execution order, so that
pre-existing sprints satisfy the `NOT NULL`, `> 0`, and uniqueness invariants
after the column and its unique index are added. The backfill assigns
`1, 2, 3, ...` in `created_at` ascending order, with `id` ascending as the
tie-breaker, so the resulting order is deterministic and reproducible.

The column is added with a temporary default of `0` so that the `ADD COLUMN`
succeeds against existing rows under the `NOT NULL` constraint; the backfill then
overwrites every row with a unique positive value before the unique index is
created. (SQLite cannot add a `NOT NULL` column without a default to a table that
already has rows.)

The `ADD COLUMN` statement deliberately carries **no** column-level
`CHECK(order_index > 0)`. SQLite evaluates a column-level `CHECK` against the
column `DEFAULT` for every existing row at `ADD COLUMN` time, so pairing
`DEFAULT 0` with `CHECK(order_index > 0)` would fail with "CHECK constraint
failed" on any populated table. A retrofitted column-level `CHECK` is accepted
only when the column `DEFAULT` satisfies it — as it does for the `title` column
added by the `1.6.0` → `1.7.0` migration above, whose `DEFAULT ''` satisfies
`CHECK(length(title) <= 255)` — and the sentinel `DEFAULT 0` required here does
not satisfy `> 0`. The `CHECK(order_index > 0)` therefore exists **only** on
freshly created databases, where it is part of the `sprints` `CREATE TABLE`
definition (see `DATABASE.md § sprints Table`). On migrated databases the column carries no
column-level `CHECK`; the positive (`> 0`) invariant on those databases is
upheld by the positive deterministic backfill below, the `idx_sprints_order`
unique index, and application-level model validation on every write.

```sql
-- Add the order_index column only when it does not already exist (see
-- DATABASE.md § Migration Idempotency (ALTER TABLE ADD COLUMN)). When absent, run:
-- No column-level CHECK is added here: SQLite evaluates a retrofitted CHECK
-- against the column DEFAULT for every existing row, so CHECK(order_index > 0)
-- would fail against the DEFAULT 0 used to satisfy NOT NULL on existing rows.
ALTER TABLE sprints ADD COLUMN order_index INTEGER NOT NULL DEFAULT 0;

-- Backfill a deterministic, unique, positive execution order across all sprints,
-- ordered by created_at ascending, then id ascending as the tie-breaker.
UPDATE sprints
SET order_index = (
    SELECT COUNT(*)
    FROM sprints AS s2
    WHERE s2.created_at < sprints.created_at
       OR (s2.created_at = sprints.created_at AND s2.id <= sprints.id)
);

-- Create the unique index that enforces order uniqueness across the roadmap.
CREATE UNIQUE INDEX IF NOT EXISTS idx_sprints_order ON sprints(order_index);

-- Update schema version
UPDATE _metadata SET value = '1.8.0' WHERE key = 'schema_version';
```

This migration is idempotent: the `ADD COLUMN` step is guarded by the
column-existence check specified in `DATABASE.md § Migration Idempotency (ALTER TABLE ADD COLUMN)`, the
backfill is a deterministic full-table assignment that yields the same result on
every run, and the index creation uses `IF NOT EXISTS`. Re-running the migration
set against an already-migrated database is therefore a no-op. Fresh databases
created at schema version 1.8.0 receive the `order_index` column and the
`idx_sprints_order` unique index directly from the `sprints` schema definition
and require no backfill.

### Migration 1.8.0 → 1.9.0

Adds the two comment tables, `task_comments` and `sprint_comments`, and the one
index each of them needs. The migration adds no column to any existing table, so
the `ALTER TABLE ADD COLUMN` guard specified in
`DATABASE.md § Migration Idempotency (ALTER TABLE ADD COLUMN)` does not apply here. The migration is
inherently idempotent: every `CREATE` statement carries `IF NOT EXISTS`, and the
closing `UPDATE _metadata` writes the same literal on every run.

There is no backfill. Comments are new data with no pre-existing source, so an
already-populated database migrates to two empty tables, and every existing task
and sprint simply has no comments until one is written.

```sql
-- Task comments. The CHECK enumerates exactly the seven types a task comment
-- accepts (see DATABASE.md § task_comments Table).
CREATE TABLE IF NOT EXISTS task_comments (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    task_id INTEGER NOT NULL,
    type TEXT NOT NULL CHECK(type IN ('FINDING', 'HYPOTHESIS', 'TEST', 'DECISION', 'PROGRESS', 'UPDATE', 'NOTE')),
    body TEXT NOT NULL CHECK(length(body) <= 4096),
    created_at TEXT NOT NULL,
    updated_at TEXT,
    FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_task_comments_task_created ON task_comments(task_id, created_at ASC);

-- Sprint comments. The CHECK enumerates exactly the four types a sprint comment
-- accepts (see DATABASE.md § sprint_comments Table).
CREATE TABLE IF NOT EXISTS sprint_comments (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    sprint_id INTEGER NOT NULL,
    type TEXT NOT NULL CHECK(type IN ('FINDING', 'DECISION', 'PROGRESS', 'UPDATE')),
    body TEXT NOT NULL CHECK(length(body) <= 4096),
    created_at TEXT NOT NULL,
    updated_at TEXT,
    FOREIGN KEY (sprint_id) REFERENCES sprints(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_sprint_comments_sprint_created ON sprint_comments(sprint_id, created_at ASC);

-- Update schema version
UPDATE _metadata SET value = '1.9.0' WHERE key = 'schema_version';
```

Unlike the `1.8.0` migration, this one creates whole tables rather than
retrofitting a column onto a populated one, so the `CHECK` constraints stated
above are present on migrated databases exactly as they are on fresh ones: the
`CREATE TABLE` statement is the same statement in both cases, and there are no
existing rows for a new constraint to be evaluated against. Migrated and freshly
created databases therefore end up with identical comment tables, and the
application-level validation described in
`COMMANDS.md § Comment Field Constraints` is a first line of defence rather than
the only one.

The two tables reference `tasks(id)` and `sprints(id)` with `ON DELETE CASCADE`,
which SQLite enforces only when `foreign_keys` is on. That PRAGMA is connection
scoped and is carried in the DSN of every connection the application opens (see
`IMPLEMENTATION.md § Where Each PRAGMA Is Applied`), so deleting a task or a
sprint deletes its comments.

### Migration 1.9.0 → 1.10.0

Drops the `specialists` column from the `tasks` table. The task model carries no
such field, so the column holds data no part of the application reads or writes.

**This migration destroys data, and that is its purpose.** Every value stored in
`tasks.specialists` is discarded and is not recoverable from the database
afterwards. There is no backfill, no archive column, and no audit entry recording
the discarded values: the migration removes a field, and removing it means removing
what it held. A roadmap whose tasks carried a value therefore loses it, which is the
intended outcome of the change and not a side effect of it.

The `DROP COLUMN` step is guarded by the column-existence check specified in
`DATABASE.md § Migration Idempotency (ALTER TABLE DROP COLUMN)`, which is the
`ADD COLUMN` guard applied with the opposite sense: the statement runs only while
the column is still present. Re-running the migration set against an
already-migrated database is therefore a no-op rather than a "no such column"
error. Fresh databases created at schema version 1.10.0 never have the column,
because it is absent from the `tasks` `CREATE TABLE` statement (see
`DATABASE.md § tasks Table`), and so need no drop.

```sql
-- Drop the specialists column only while it still exists (see
-- DATABASE.md § Migration Idempotency (ALTER TABLE DROP COLUMN)). When present, run:
ALTER TABLE tasks DROP COLUMN specialists;

-- Update schema version
UPDATE _metadata SET value = '1.10.0' WHERE key = 'schema_version';
```

The single `ALTER TABLE ... DROP COLUMN` statement is sufficient and no table
rebuild is required, because `specialists` is a plain nullable `TEXT` column: it is
not a primary key or part of one, carries no `UNIQUE` constraint, is not indexed, is
named in no `CHECK` constraint and in no partial index, is used by no foreign key
and by no generated column, and appears in no view and in no trigger. The other
columns of `tasks` keep their values, their `CHECK` constraints, and their
`DEFAULT` clauses; the table's indexes and its `parent_task_id` self-reference
survive the drop unchanged.

**The audit log is not rewritten.** The `audit` table keeps every row it already
holds, including rows whose `operation` is `TASK_ASSIGN` or `TASK_UNASSIGN`. Those
two operations are not in the valid set the application writes and accepts, and no
command reaches them by name, but the migration deletes no audit row: a roadmap's
recorded history stays complete. The `operation` column carries no `CHECK`, so the
retained rows need no schema accommodation (see `DATABASE.md § audit Table`).

### Migration 1.10.0 → 1.11.0

Adds the two commit-tracking columns, `commit_open` and `commit_close`, to the
`tasks` table. Both are nullable `TEXT` columns carrying a git commit hash in the
format specified in `DATABASE.md § Commit Hash Format Constraint`, and each takes
that section's `CHECK` constraint with the column.

**There is no backfill, and there can be none.** The two values record which commit
a task was started from and which commit it was concluded at. Groadmap holds no
record of either fact for work already done: it runs no git command and reads no
repository, so nothing in the database or on disk could supply a truthful value for
a task that reached `DOING` or `COMPLETED` before this migration. Every existing
task therefore migrates with NULL in both columns, and it keeps them until its next
transition into `DOING` or into `COMPLETED` supplies a value. A task that is already
`COMPLETED` when the migration runs keeps a NULL `commit_close` permanently unless
it is reopened and completed again.

Consequently the two columns are nullable even though the CLI makes them mandatory
on the transitions that write them. The mandatory rule governs the transition, not
the column: it guarantees that no task can enter `DOING` or `COMPLETED` from now on
without a hash, and it says nothing about tasks that reached those states earlier.
Making either column `NOT NULL` would require inventing a value for that history,
which is exactly what this migration refuses to do.

Both `ADD COLUMN` steps are guarded by the column-existence check specified in
`DATABASE.md § Migration Idempotency (ALTER TABLE ADD COLUMN)`, so re-running the
migration set against an already-migrated database is a no-op rather than a
"duplicate column name" error. The two guards are independent: a database that
somehow carries one column and not the other is brought to the full shape.

The `CHECK` constraint travels with each `ADD COLUMN` statement, so a migrated
database enforces the commit-hash format exactly as a fresh one does. SQLite does
not re-validate existing rows when a column is added, and it does not need to here:
every existing row receives NULL in the new column, and NULL satisfies the
constraint. Fresh databases created at schema version 1.11.0 receive both columns,
with the same constraints, directly from the `tasks` `CREATE TABLE` statement (see
`DATABASE.md § tasks Table`).

```sql
-- Add each column only when it does not already exist (see
-- DATABASE.md § Migration Idempotency (ALTER TABLE ADD COLUMN)). When absent, run:
ALTER TABLE tasks ADD COLUMN commit_open TEXT CHECK(commit_open IS NULL OR (length(commit_open) BETWEEN 7 AND 64 AND commit_open NOT GLOB '*[^0-9a-f]*'));
ALTER TABLE tasks ADD COLUMN commit_close TEXT CHECK(commit_close IS NULL OR (length(commit_close) BETWEEN 7 AND 64 AND commit_close NOT GLOB '*[^0-9a-f]*'));

-- Update schema version
UPDATE _metadata SET value = '1.11.0' WHERE key = 'schema_version';
```

No index is created on either column. Neither is a filter, a sort key, or a join
key for any query in `DATABASE.md § Main SQL Queries`: both are read as part of the
`Task` object and are never searched. An index would cost write time on every status
change and buy nothing.

### Migration 1.11.0 to 1.12.0

Adds the two new columns of the `audit` table, `related_entity_id` and
`commit_hash`, and reclassifies the legacy `TASK_STATUS_CHANGE` entries whose
destination state the stored data determines beyond doubt.

**This migration needs no table rebuild.** Both changes to the table's shape are new
columns, and `ALTER TABLE ... ADD COLUMN` carries each column's `CHECK` constraint
with it. Nothing about an existing column changes: `entity_type` keeps its
`CHECK(entity_type IN ('TASK', 'SPRINT'))` unaltered, `entity_id` keeps its
definition unaltered, and no constraint is widened, narrowed, or added to a column
that already exists. The migration is therefore two guarded `ALTER TABLE` statements
and a set of `UPDATE` statements — no replacement table, no row copy, no drop, and no
rename. The rebuild procedure that altering an existing column's constraint would
require is deliberately not used here (see
`DATABASE.md § Table Rebuild Procedure`).

Both `ADD COLUMN` steps are guarded by the column-existence check specified in
`DATABASE.md § Migration Idempotency (ALTER TABLE ADD COLUMN)`, so re-running the
migration set against an already-migrated database is a no-op rather than a
"duplicate column name" error. The two guards are independent: a database that
somehow carries one column and not the other is brought to the full shape. SQLite
does not re-validate existing rows when a column is added, and it does not need to:
every existing row receives NULL in each new column, and NULL satisfies both
constraints. Fresh databases created at schema version 1.12.0 receive both columns,
with the same constraints, directly from the `audit` `CREATE TABLE` statement (see
`DATABASE.md § audit Table`).

```sql
-- Add each column only when it does not already exist (see
-- DATABASE.md § Migration Idempotency (ALTER TABLE ADD COLUMN)). When absent, run:
ALTER TABLE audit ADD COLUMN related_entity_id INTEGER CHECK(related_entity_id IS NULL OR related_entity_id > 0);
ALTER TABLE audit ADD COLUMN commit_hash TEXT CHECK(commit_hash IS NULL OR (length(commit_hash) BETWEEN 7 AND 64 AND commit_hash NOT GLOB '*[^0-9a-f]*'));
```

No index is created on either column, for the reason stated in
`DATABASE.md § audit Table`: neither is a predicate of any audit read.

**The physical column order differs between a migrated and a fresh database, and
nothing may depend on it.** `ADD COLUMN` appends, so a migrated `audit` table ends
`... entity_id, performed_at, related_entity_id, commit_hash`, while a table created
fresh from the `CREATE TABLE` statement ends
`... entity_id, related_entity_id, commit_hash, performed_at`. The two are
equivalent, because every statement in this specification names its columns
explicitly and none uses `SELECT *` or positional binding (see
`DATABASE.md § Query Audit Entries`). No migration reorders the columns to make the
two layouts identical: a reorder would require a table rebuild, and it would buy
nothing that naming the columns does not already guarantee.

#### Neither new column is backfilled

Every pre-existing audit entry keeps NULL in both new columns. This is not a
shortcut, and there is no truthful backfill available for either:

- **`commit_hash`** records which commit a task was started from or concluded at.
  Groadmap holds no record of either fact for work already done: it runs no git
  command and reads no repository. The two columns that could have supplied a value,
  `tasks.commit_open` and `tasks.commit_close`, were themselves introduced only in
  1.11.0 and are NULL for every task that existed before it, so they carry nothing to
  copy. Copying a task's current commit values onto a historical entry would also be
  wrong in principle: the entry records a moment, and the task's current value is the
  result of every transition since.
- **`related_entity_id`** records the counterpart entity of the operation that wrote
  the entry. Eight combinations of operation and producing command write a
  counterpart at schema 1.12.0 or later (see
  `DATABASE.md § The Two Entities of a Relational Operation`), and **Groadmap already
  wrote exactly four of them before this migration**, so a database reaching the
  migration can hold stored entries of those four with no counterpart recorded:
  `SPRINT_ADD_TASK`, `SPRINT_REMOVE_TASK`, `TASK_ADD_DEP` and `TASK_REMOVE_DEP`. The
  list is complete — the last paragraph of this bullet accounts for the other four —
  and the migration recovers the counterpart of none of the four. The reason differs
  between the two sprint operations and the two dependency operations.

  A stored `SPRINT_ADD_TASK` entry names its sprint and nothing else, and a stored
  `SPRINT_REMOVE_TASK` entry does the same, so the task each refers to is not
  recoverable. The `sprint_tasks` table shows which tasks are members of that sprint
  **now**, which is a different question: it cannot say which of them a given entry
  was about, it says nothing about tasks since removed, and a sprint with N entries
  and N members offers no correspondence between the two sets. For
  `SPRINT_REMOVE_TASK` the table is worse than silent, because the task such an entry
  records is one that membership no longer lists, unless it was added back later.
  Inferring a value from it would fabricate a fact, so the migration does not attempt
  it.

  A stored `TASK_ADD_DEP` or `TASK_REMOVE_DEP` entry names one task of the pair, and the
  other task of the same pair is named by the sibling entry that the same invocation
  wrote against it. Both ids therefore survive somewhere in the table, and this is what
  separates the dependency pair from the sprint pair above. The counterpart is still not
  recoverable, because nothing ties the two entries of one invocation together: they
  share only `performed_at`, which no constraint makes unique, so two dependencies added
  in the same millisecond leave four `TASK_ADD_DEP` entries and three ways to split them
  into pairs, with nothing in the table saying which split happened. The
  `task_dependencies` table answers the same different question that `sprint_tasks`
  answers for the sprint pair: it holds the dependencies that exist **now**, it offers
  no correspondence when a task has several, and the edge a `TASK_REMOVE_DEP` entry
  records is by definition no longer there. Pairing entries on a non-unique timestamp,
  or reading a pair off current dependencies, would each assert a fact the database does
  not hold, so the migration attempts neither.

  The other four combinations raise no backfill question at all. `TASK_STATUS_SPRINT`
  and the `sprint remove-tasks` form of `TASK_STATUS_BACKLOG` are the counterpart
  entries that would name a sprint: no version of Groadmap before schema 1.12.0 wrote
  either operation, and the reclassification below never produces one, so no stored
  entry carries either value when the migration runs. `SPRINT_MOVE_TASK_OUT` and
  `SPRINT_MOVE_TASK_IN` arrived at schema 1.12.0 as well, replacing the legacy
  `SPRINT_MOVE_TASK`, and the reclassification produces neither: it rewrites only
  `TASK_STATUS_CHANGE` entries, and it leaves every `SPRINT_MOVE_TASK` entry as it
  stands (see `DATABASE.md § audit Table`).

#### Reclassifying `TASK_STATUS_CHANGE`

The migration rewrites the `operation` of a `TASK_STATUS_CHANGE` entry to the
destination-specific operation **only when the stored data determines that
destination by exact equality**. The rule has no tolerance window, no nearest-match,
and no ordering heuristic:

An entry is reclassified when its `performed_at` is **exactly equal** to exactly one
of the owning task's three lifecycle timestamps:

| Timestamp matched | New operation |
|---|---|
| `tasks.started_at` | `TASK_STATUS_DOING` |
| `tasks.tested_at` | `TASK_STATUS_TESTING` |
| `tasks.closed_at` | `TASK_STATUS_COMPLETED` |

An entry is **not** reclassified, and keeps the value `TASK_STATUS_CHANGE`, in each
of these cases:

1. Its `performed_at` matches none of the three timestamps. This covers a transition
   to `BACKLOG`, which stamps no timestamp, and a task later reopened, which clears
   the timestamps that would have matched.
2. Its `performed_at` matches more than one of the three. Two transitions recorded at
   the same instant leave no evidence of which one the entry recorded.
3. The task named by `entity_id` no longer exists. A deleted task takes its
   timestamps with it.

```sql
-- Each statement rewrites only the entries whose destination is unambiguous: the
-- timestamp it matches must be equal, and neither of the other two may also equal it.
UPDATE audit
SET operation = 'TASK_STATUS_DOING'
WHERE operation = 'TASK_STATUS_CHANGE'
  AND entity_type = 'TASK'
  AND EXISTS (
      SELECT 1 FROM tasks t
      WHERE t.id = audit.entity_id
        AND t.started_at = audit.performed_at
        AND (t.tested_at IS NULL OR t.tested_at <> audit.performed_at)
        AND (t.closed_at IS NULL OR t.closed_at <> audit.performed_at)
  );

UPDATE audit
SET operation = 'TASK_STATUS_TESTING'
WHERE operation = 'TASK_STATUS_CHANGE'
  AND entity_type = 'TASK'
  AND EXISTS (
      SELECT 1 FROM tasks t
      WHERE t.id = audit.entity_id
        AND t.tested_at = audit.performed_at
        AND (t.started_at IS NULL OR t.started_at <> audit.performed_at)
        AND (t.closed_at IS NULL OR t.closed_at <> audit.performed_at)
  );

UPDATE audit
SET operation = 'TASK_STATUS_COMPLETED'
WHERE operation = 'TASK_STATUS_CHANGE'
  AND entity_type = 'TASK'
  AND EXISTS (
      SELECT 1 FROM tasks t
      WHERE t.id = audit.entity_id
        AND t.closed_at = audit.performed_at
        AND (t.started_at IS NULL OR t.started_at <> audit.performed_at)
        AND (t.tested_at IS NULL OR t.tested_at <> audit.performed_at)
  );
```

The three statements are independent of each other and of their order: the exclusion
clauses make their `WHERE` conditions mutually exclusive, so no entry can satisfy two
of them. They are also idempotent: an entry the first run rewrites no longer carries
`TASK_STATUS_CHANGE`, so a second run matches nothing.

`t.started_at = audit.performed_at` is false when `t.started_at` is NULL, because a
comparison with NULL yields NULL rather than true. The NULL cases therefore need no
extra guard on the matched timestamp, only on the two excluded ones.

#### What the migration must not do

1. **It must not infer.** Only exact timestamp equality reclassifies an entry.
   Choosing the nearest timestamp, ordering the entries and assigning destinations by
   position, or reading a task's current status to guess the destination are all
   forbidden: each would write a fact the database does not hold.
2. **It must not reclassify `TASK_UPDATE` or `SPRINT_UPDATE`.** A field edit stamps
   no timestamp anywhere, so which field an entry recorded is unknowable. No entry
   carrying either operation is touched.
3. **It must not reclassify `SPRINT_MOVE_TASK`.** Such an entry names one sprint and
   no task, so neither the pair of sprints involved nor the task that moved is
   recoverable.
4. **It must not delete or renumber any entry.** No `DELETE`, no `id` rewrite, and no
   compaction. The `audit` table after the migration holds exactly the entries it
   held before, with the same `id` values and the same `performed_at` values; only
   some `operation` values change.
5. **It must not write an audit entry of its own.** A migration is not a roadmap
   operation.

#### Consequence: four operations survive as LEGACY

Because reclassification is deliberately incomplete, entries carrying
`TASK_STATUS_CHANGE` remain in migrated databases, and entries carrying
`TASK_UPDATE`, `SPRINT_UPDATE`, and `SPRINT_MOVE_TASK` remain untouched. All four
values therefore stay in the published operation catalogue, marked LEGACY: they are
accepted as `audit list --operation` filter values so the entries stay reachable by
name, and no command writes any of them from 1.12.0 onward (see
`DATABASE.md § audit Table`).

```sql
-- Update schema version
UPDATE _metadata SET value = '1.12.0' WHERE key = 'schema_version';
```

#### Acceptance criteria

1. Applying the migration to a database at 1.11.0 leaves `SELECT COUNT(*) FROM audit` unchanged, and leaves `SELECT MIN(id), MAX(id) FROM audit` unchanged.
2. Every entry whose `operation` was not `TASK_STATUS_CHANGE` before the migration carries the same `operation` after it.
3. `SELECT COUNT(*) FROM audit WHERE commit_hash IS NOT NULL OR related_entity_id IS NOT NULL` returns 0 immediately after the migration.
4. An entry whose `performed_at` equals the owning task's `started_at` and equals neither `tested_at` nor `closed_at` carries `TASK_STATUS_DOING` after the migration, and the equivalent holds for `tested_at` and `closed_at`.
5. An entry whose `performed_at` equals two of the owning task's timestamps still carries `TASK_STATUS_CHANGE` after the migration.
6. An entry whose `entity_id` names no existing task still carries `TASK_STATUS_CHANGE` after the migration.
7. An entry whose `performed_at` matches none of the three timestamps still carries `TASK_STATUS_CHANGE` after the migration.
8. Running the migration set twice against the same database produces the same result as running it once, and raises no error.
9. After the migration, `SELECT value FROM _metadata WHERE key = 'schema_version'` returns `1.12.0`.
10. After the migration, an `INSERT` into `audit` with `related_entity_id = 0` fails, and one with `commit_hash = 'ABC1234'` fails.

### Migration 1.12.0 → 1.13.0

Makes the `sprint_tasks` ordering index unique, so that no two member tasks of one
sprint can hold the same `position` and the sprint's planned execution order is total.
The invariant, the reasons it is required, and the rules every write path must follow
to preserve it are specified in
`DATABASE.md § sprint_tasks Table (1:N Relationship)` (Position Uniqueness Within a
Sprint). The general rules this migration follows are specified in
`DATABASE.md § Introducing a Uniqueness Constraint over Existing Rows`.

The migration adds no column, so the `ALTER TABLE ADD COLUMN` guard specified in
`DATABASE.md § Migration Idempotency (ALTER TABLE ADD COLUMN)` does not apply, and it
rebuilds no table, because the constraint is carried by an index rather than by a
table-level `UNIQUE` clause.

#### The existing index is tightened, not duplicated

`idx_sprint_tasks_order` already covers `(sprint_id, position ASC)`. A separate unique
index over the same pair would be an exact duplicate, so the migration drops the
existing index and recreates it under the same name as `UNIQUE`. The schema ends with
one index over those columns, serving both the ordering reads and the constraint (see
`DATABASE.md § Index Design Rationale`).

#### Existing rows are repaired before the index is created

The repair runs first, while no unique index is in force, so its intermediate states
cannot violate one. It renumbers every sprint's positions to a dense `0..N-1` run
ordered by `position` ascending with `task_id` ascending as the tie-breaker, which
preserves the planned order wherever that order is unambiguous and settles it
deterministically wherever it is not. The ranking is computed in a subquery rather
than by a correlated count over the table being written, because a correlated count
would observe rows the same statement had already moved and could leave duplicates
behind; see `DATABASE.md § Introducing a Uniqueness Constraint over Existing Rows`
(The repair must not read its own writes).

The repair is not conditional on finding a violation. A database that already
satisfies the constraint and whose positions are already dense receives the value each
row already holds, so the statement is a no-op for it; a database with gaps has them
closed; a database with duplicates has them separated.

```sql
-- 1. Repair: renumber each sprint's positions to a dense 0..N-1 run, preserving the
--    planned order and breaking ties by task_id. Runs before the unique index exists.
UPDATE sprint_tasks
SET position = ranked.new_pos
FROM (
    SELECT sprint_id, task_id,
           ROW_NUMBER() OVER (
               PARTITION BY sprint_id
               ORDER BY position ASC, task_id ASC
           ) - 1 AS new_pos
    FROM sprint_tasks
) AS ranked
WHERE sprint_tasks.sprint_id = ranked.sprint_id
  AND sprint_tasks.task_id   = ranked.task_id;

-- 2. Replace the non-unique ordering index with its unique form, under the same name.
DROP INDEX IF EXISTS idx_sprint_tasks_order;
CREATE UNIQUE INDEX IF NOT EXISTS idx_sprint_tasks_order ON sprint_tasks(sprint_id, position ASC);

-- Update schema version
UPDATE _metadata SET value = '1.13.0' WHERE key = 'schema_version';
```

#### What the migration must not do

It MUST NOT delete, truncate, or otherwise discard a `sprint_tasks` row in order to
make the index succeed. A duplicate position is an ambiguous order, not a redundant
membership: both tasks are genuine members of the sprint and both must survive. If the
index cannot be created even after the repair, the migration fails and the whole
transaction is rolled back, leaving the database exactly as it was and
`_metadata.schema_version` at `1.12.0`. The failure surface — exit code `1`, empty
stdout, and the message shape on stderr — is specified in
`DATABASE.md § Introducing a Uniqueness Constraint over Existing Rows` (The failure
surface).

It MUST NOT rank the repair by `added_at`. That would produce a valid dense run while
silently replacing each sprint's planned order with the order its tasks happened to be
added in.

#### Acceptance criteria

1. Applying the migration to a database at 1.12.0 leaves `SELECT COUNT(*) FROM sprint_tasks` unchanged, and leaves the set of `(sprint_id, task_id)` pairs unchanged.
2. After the migration, `SELECT COUNT(*) FROM (SELECT sprint_id, position FROM sprint_tasks GROUP BY sprint_id, position HAVING COUNT(*) > 1)` returns 0.
3. After the migration, every sprint's positions are a dense `0..N-1` run: for every `sprint_id`, `MIN(position)` is 0 and `MAX(position)` is `COUNT(*) - 1`.
4. For a sprint whose positions were already distinct before the migration, the relative order of its tasks by `position` is the same after the migration as before it.
5. For a sprint holding two tasks at the same position before the migration, the task with the lower `task_id` holds the lower position after it.
6. `PRAGMA index_list('sprint_tasks')` reports `idx_sprint_tasks_order` with `unique = 1`, and reports no second index over `(sprint_id, position)`.
7. After the migration, an `INSERT` or `UPDATE` that would give two tasks of one sprint the same `position` fails with a `UNIQUE` constraint error; the same position in two different sprints is accepted.
8. Running the migration set twice against the same database produces the same result as running it once, and raises no error.
9. A database whose `sprint_tasks` rows already satisfy the constraint and are already dense is byte-for-byte unchanged in that table by the repair step.
10. After the migration, `SELECT value FROM _metadata WHERE key = 'schema_version'` returns `1.13.0`.
11. A fresh database created at 1.13.0 receives the unique `idx_sprint_tasks_order` directly from the `sprint_tasks` schema definition and requires no repair.
12. `sprint reorder`, `sprint move-to`, `sprint top`, `sprint bottom` and `sprint swap` all succeed against a migrated database, including on a full reversal of a sprint's order and on a swap of two adjacent tasks.

### Migration 1.13.0 → 1.14.0

Renumbers the task positions of every sprint to the dense run `0..N-1`, closing the
gaps that four write paths left behind before they were taught to compact. The
invariant this repairs, the behaviours that are wrong without it, and the write paths
that must uphold it from now on are specified in
`DATABASE.md § Position Density Within a Sprint`. The general rules this migration
follows are specified in
`DATABASE.md § Introducing a Uniqueness Constraint over Existing Rows`.

The migration adds no column, so the `ALTER TABLE ADD COLUMN` guard specified in
`DATABASE.md § Migration Idempotency (ALTER TABLE ADD COLUMN)` does not apply, and it
rebuilds no table. It changes no table definition and no index definition either: the
schema after the migration is the schema before it, and only the values held in
`sprint_tasks.position` change.

#### Why the repair is a migration and not the repair of one database

Teaching the write paths to compact stops new gaps from appearing; it does nothing
about the gaps already committed. The measured instance was a sprint holding 39
members at the positions `0` to `36`, `53` and `57`, produced by the source side of
`sprint move-tasks`, which re-parents rows away from a sprint without repairing the
run it leaves behind.

The gap is not cosmetic. `sprint move-to`, `sprint top` and `sprint bottom` decide
whether they have work to do by comparing the moved task's **stored** position against
the **target rank**, so over a sparse run a real move is read as no move at all and is
still reported as a success. Every installation that has ever run one of the four
paths carries the same damage, and only a migration reaches those installations.

#### The unique index comes down before the repair runs

This is the one structural difference from `Migration 1.12.0 → 1.13.0`, which runs the
same repair without touching any index: there the unique index did not yet exist, and
here it already does.

The repair is a single multi-row `UPDATE`. SQLite applies such a statement row by row,
checks the unique index as each row is written, and offers no deferred check, and the
order in which it visits the rows follows the physical layout rather than the position
order. Whenever the two disagree, a row moving down can land on a value that a row not
yet rewritten still holds.

This was measured rather than assumed. Against the pinned driver, a sprint holding the
positions `0`, `2` and `5` whose rows sat in the reverse physical order failed with
`UNIQUE constraint failed: sprint_tasks.sprint_id, sprint_tasks.position` and left the
run untouched, while the same three rows in ascending physical order succeeded. A
migration that works only when the rows happen to be laid out conveniently is not a
migration, so the index is dropped for the duration of the repair. That is exactly the
sequence `DATABASE.md § Introducing a Uniqueness Constraint over Existing Rows` (The
required sequence) requires, and exactly the reason that section gives for it: with no
unique index in force, the intermediate states of the repair cannot violate one.

#### Recreating the index is what makes the migration fail closed

`CREATE UNIQUE INDEX` validates every existing row, so if the repair ever left two
members of one sprint sharing a position, the statement fails, the single transaction
the migration runs in is rolled back, the repair is undone with it, and
`_metadata.schema_version` keeps its previous value. The database is left exactly as it
was. The failure surface — exit code `1`, empty stdout, and the message shape on
stderr — is specified in
`DATABASE.md § Introducing a Uniqueness Constraint over Existing Rows` (The failure
surface).

#### The ordering keys are what make the repair honest

The repair ranks each sprint's rows by `position` ascending, with `task_id` ascending
as the tie-breaker. `position ASC` keeps the order the roadmap's owner planned: this
migration changes the **values** a sprint's members hold and never their **sequence**.
`task_id ASC` settles deterministically the cases that `position` alone leaves
undecided.

The ranking is computed in a subquery that is evaluated as a unit and joined to the
target, rather than by a correlated count over the table being written, because a
correlated count observes rows the same statement has already rewritten; see
`DATABASE.md § Introducing a Uniqueness Constraint over Existing Rows` (The repair must
not read its own writes).

#### The repair is unconditional, and the migration is idempotent

The repair is not guarded by a count of gaps. A database whose sprints are already
dense receives, in every row, the value that row already holds. A measurement of one
database establishes nothing about anyone else's, which is why the repair always runs.

The index step is a `DROP INDEX IF EXISTS` followed by a `CREATE UNIQUE INDEX IF NOT
EXISTS`, and the repair assigns an already dense sprint the values it already holds, so
re-applying the whole migration is a no-op.

```sql
-- 1. Take the unique ordering index down for the duration of the repair, so that the
--    intermediate states of the multi-row UPDATE cannot violate it.
DROP INDEX IF EXISTS idx_sprint_tasks_order;

-- 2. Repair: renumber each sprint's positions to a dense 0..N-1 run, preserving the
--    planned order and breaking ties by task_id. The ranking is computed over the
--    whole table before any row is written, so no row is ranked against a value this
--    statement has already changed.
UPDATE sprint_tasks
SET position = ranked.new_pos
FROM (
    SELECT sprint_id, task_id,
           ROW_NUMBER() OVER (
               PARTITION BY sprint_id
               ORDER BY position ASC, task_id ASC
           ) - 1 AS new_pos
    FROM sprint_tasks
) AS ranked
WHERE sprint_tasks.sprint_id = ranked.sprint_id
  AND sprint_tasks.task_id   = ranked.task_id;

-- 3. Put the constraint back, under the same name and over the same columns, so the
--    schema ends with exactly one index there, serving both the ordering reads and
--    the uniqueness constraint.
CREATE UNIQUE INDEX IF NOT EXISTS idx_sprint_tasks_order ON sprint_tasks(sprint_id, position ASC);

-- Update schema version
UPDATE _metadata SET value = '1.14.0' WHERE key = 'schema_version';
```

#### What the migration must not do

It MUST NOT delete, truncate, or otherwise discard a `sprint_tasks` row in order to
make the index succeed. Every membership row that existed before the migration exists
after it, attached to the same sprint and the same task.

It MUST NOT rank the repair by `added_at`. That would produce a valid dense run while
silently replacing each sprint's planned order with the order its tasks happened to be
added in, which is data loss dressed up as a repair.

It MUST NOT share its repair statement with `Migration 1.12.0 → 1.13.0`, which runs the
same SQL. A migration is a frozen historical artefact, so two migrations reading one
shared definition would mean that a future edit to either one silently rewrites the
recorded behaviour of the other on the databases that have already applied it. The
statement is transcribed in each migration instead.

#### Acceptance criteria

1. Applying the migration to a database at 1.13.0 leaves `SELECT COUNT(*) FROM sprint_tasks` unchanged, and leaves the set of `(sprint_id, task_id)` pairs unchanged.
2. After the migration, every sprint's positions are a dense `0..N-1` run: for every `sprint_id`, `MIN(position)` is 0 and `MAX(position)` is `COUNT(*) - 1`.
3. For every sprint, the relative order of its member tasks by `position` is the same after the migration as before it.
4. A sprint holding 39 members at the positions `0` to `36`, `53` and `57` before the migration holds the positions `0` to `38` after it, with its members in the same relative order.
5. A sprint whose rows sit in a physical order that disagrees with their position order is renumbered successfully, and the migration raises no `UNIQUE` constraint error.
6. After the migration, `PRAGMA index_list('sprint_tasks')` reports `idx_sprint_tasks_order` with `unique = 1`, and reports no second index over `(sprint_id, position)`.
7. A database whose sprints are already dense reads back from `sprint_tasks` exactly the values it held before the migration.
8. Running the migration set twice against the same database produces the same result as running it once, and raises no error.
9. If the index creation fails, `_metadata.schema_version` remains `1.13.0` and `sprint_tasks` holds exactly the rows and values it held before the migration.
10. After the migration, `SELECT value FROM _metadata WHERE key = 'schema_version'` returns `1.14.0`.
11. A fresh database created at 1.14.0 receives its positions from the write paths alone and requires no repair.
12. Against a migrated database, `sprint move-to`, `sprint top` and `sprint bottom` move a member that previously sat above a gap, instead of reporting success without moving it.

### Migration 1.14.0 → 1.15.0

Replaces the index set of the `tasks`, `sprint_tasks`, `audit` and
`task_dependencies` tables with the one `DATABASE.md § DDL - Table Creation` declares.
Six indexes are dropped because each duplicates another index, or a leading prefix of
one, or the implicit index of a constraint. Four indexes are recreated under the same
name with the ordering columns of the reads they serve appended, so that those reads
need no sort step. One index is added for the severity ordering of the task listing.
The reasons for each index are in `DATABASE.md § Index Design Rationale`.

The migration adds no column and rebuilds no table, and it changes no row: only index
definitions change. No read returns different rows or a different order after it.

```sql
-- 1. Drop the indexes that duplicate another index or a prefix of one.
DROP INDEX IF EXISTS idx_tasks_status;          -- prefix of idx_tasks_status_priority
DROP INDEX IF EXISTS idx_tasks_priority;        -- prefix of idx_tasks_priority_created
DROP INDEX IF EXISTS idx_sprint_tasks_task_id;  -- duplicate of the UNIQUE(task_id) index
DROP INDEX IF EXISTS idx_sprint_tasks_lookup;   -- duplicate of the PRIMARY KEY index
DROP INDEX IF EXISTS idx_task_deps_task_id;     -- prefix of the PRIMARY KEY index
DROP INDEX IF EXISTS idx_audit_performed_at;    -- duplicate of idx_audit_date

-- 2. Recreate four indexes under the same name, with the ordering columns appended.
DROP INDEX IF EXISTS idx_tasks_status_priority;
CREATE INDEX IF NOT EXISTS idx_tasks_status_priority ON tasks(status, priority DESC, created_at ASC);
DROP INDEX IF EXISTS idx_tasks_type;
CREATE INDEX IF NOT EXISTS idx_tasks_type ON tasks(type, priority DESC, created_at ASC);
DROP INDEX IF EXISTS idx_audit_entity;
CREATE INDEX IF NOT EXISTS idx_audit_entity ON audit(entity_type, entity_id, performed_at DESC);
DROP INDEX IF EXISTS idx_audit_operation;
CREATE INDEX IF NOT EXISTS idx_audit_operation ON audit(operation, performed_at DESC, entity_type);

-- 3. Add the index of the severity ordering.
CREATE INDEX IF NOT EXISTS idx_tasks_severity_priority ON tasks(severity DESC, priority DESC, created_at ASC);

-- Update schema version
UPDATE _metadata SET value = '1.15.0' WHERE key = 'schema_version';
```

The migration runs in one transaction, like every migration: a failure rolls every
step back and leaves `_metadata.schema_version` at `1.14.0`. Re-applying it is a no-op
in effect, because every drop is guarded by `IF EXISTS` and every creation by
`IF NOT EXISTS`, and a recreated index is dropped and created again with the same
definition.

#### Acceptance criteria

1. After the migration, `PRAGMA index_list` on `tasks`, `sprint_tasks`, `audit` and `task_dependencies` reports, table by table, exactly the indexes a fresh database created at 1.15.0 reports, and `PRAGMA index_xinfo` reports the same columns, order and direction for each of them.
2. After the migration, none of `idx_tasks_status`, `idx_tasks_priority`, `idx_sprint_tasks_task_id`, `idx_sprint_tasks_lookup`, `idx_task_deps_task_id` or `idx_audit_performed_at` exists.
3. The migration leaves the row count of every table unchanged, and leaves every row unchanged.
4. After the migration, the query plans of the task listing filtered by status, filtered by type, and sorted by status or by severity, and of the audit read filtered by operation and of the entity history, taken from the production builders, name the index `DATABASE.md § Index Design Rationale` assigns to each and contain no `TEMP B-TREE`.
5. On a database whose rows tie on every ordering key, every task listing and every audit read returns the same rows in the same order before and after the migration.
6. Running the migration set twice against the same database produces the same result as running it once, and raises no error.
7. If any step fails, `_metadata.schema_version` remains `1.14.0` and the index set is the one the database held before the migration.
8. After the migration, `SELECT value FROM _metadata WHERE key = 'schema_version'` returns `1.15.0`.

### Migration 1.15.0 → 1.16.0

Brings existing rows under the sprint membership invariant
(`STATE_MACHINE.md § Sprint Membership and the BACKLOG Status`), which application
code enforces from this version on (`DATABASE.md § Sprint Membership Invariant
Enforcement`).
The invariant has two halves: a sprint member is never in `BACKLOG`, and a task in
`SPRINT`, `DOING` or `TESTING` belongs to a sprint. Before 1.16.0 neither was
enforced, and three commands produced a member in `BACKLOG` status:
`task stat <ids> BACKLOG` from `SPRINT`, `task stat <ids> BACKLOG` from `COMPLETED`,
and `task reopen` from `COMPLETED`. No command produces an active task outside every
sprint, but data written outside these rules may hold one. The migration repairs both.
It adds no table, column, index or trigger: the schema uses no triggers
(`DATABASE.md § Business Rules Are Enforced by Application Code`).

**Repair A: an active task outside every sprint returns to `BACKLOG`.** Every task in
`SPRINT`, `DOING` or `TESTING` status that has no `sprint_tasks` row is set to
`BACKLOG`, and the fields removal from a sprint clears are cleared: `started_at`,
`tested_at`, `closed_at`, `completion_summary` and `commit_close` become NULL, and
`commit_open` and every other column are kept. Each such task receives exactly one
audit entry, the operation removal from a sprint writes:

| Column | Value |
|--------|-------|
| `operation` | `TASK_STATUS_BACKLOG` |
| `entity_type` / `entity_id` | `TASK` / the repaired task |
| `related_entity_id` | NULL: no sprint is party to the repair, because the task belongs to none |
| `commit_hash` | NULL |
| `performed_at` | The migration's one timestamp (below) |

**Repair B: a sprint member in `BACKLOG` becomes `SPRINT`.** Every sprint member found in `BACKLOG` status is set to `SPRINT`. It
keeps its `sprint_tasks` row, its sprint and its `position`, and every other column
of the task is left as it is. Each repaired task receives exactly one audit entry,
written before the status is changed, so that the statement that selects the members
to record reads rows the repair has not yet rewritten:

| Column | Value |
|--------|-------|
| `operation` | `TASK_STATUS_SPRINT`, the operation that records a task entering `SPRINT` in a sprint |
| `entity_type` / `entity_id` | `TASK` / the repaired task |
| `related_entity_id` | The sprint the task belongs to |
| `commit_hash` | NULL |
| `performed_at` | One timestamp for the whole migration, the moment it runs, in the format of `DATA_FORMATS.md § Dates - ISO 8601 with UTC` |

The entries are the record of a status change the database really underwent, which
is why this migration writes audit entries while the migration to 1.12.0 writes none
of its own: that one reclassified entries and changed no task. A roadmap that holds no
such member receives no entry.

The two repairs touch disjoint sets of tasks — repair A only tasks with no
`sprint_tasks` row, repair B only tasks with one — and neither can create a violation
the other would have to repair: repair A writes `BACKLOG` on non-members only, and
repair B writes `SPRINT` on members only. Both invariants therefore hold once both
have run. Every audit entry is written
before the status change it records, so each selecting statement reads rows the
repair has not yet rewritten.

```sql
-- A1. Record repair A: one TASK_STATUS_BACKLOG entry per active task outside every
--     sprint, with no counterpart sprint.
INSERT INTO audit (operation, entity_type, entity_id, related_entity_id, commit_hash, performed_at)
SELECT 'TASK_STATUS_BACKLOG', 'TASK', t.id, NULL, NULL, ?
FROM tasks t
WHERE t.status IN ('SPRINT', 'DOING', 'TESTING')
  AND NOT EXISTS (SELECT 1 FROM sprint_tasks st WHERE st.task_id = t.id)
ORDER BY t.id ASC;

-- A2. Repair A: return those tasks to BACKLOG, clearing what removal from a sprint
--     clears and keeping commit_open.
UPDATE tasks
SET status = 'BACKLOG', started_at = NULL, tested_at = NULL, closed_at = NULL,
    completion_summary = NULL, commit_close = NULL
WHERE status IN ('SPRINT', 'DOING', 'TESTING')
  AND id NOT IN (SELECT task_id FROM sprint_tasks);

-- 1. Record repair B: one TASK_STATUS_SPRINT entry per sprint member in BACKLOG,
--    naming its sprint, before the repair rewrites the rows this reads.
INSERT INTO audit (operation, entity_type, entity_id, related_entity_id, commit_hash, performed_at)
SELECT 'TASK_STATUS_SPRINT', 'TASK', st.task_id, st.sprint_id, NULL, ?
FROM sprint_tasks st
JOIN tasks t ON t.id = st.task_id
WHERE t.status = 'BACKLOG'
ORDER BY st.task_id ASC;

-- 2. Repair B: every sprint member in BACKLOG becomes SPRINT; membership, position
--    and every other column are kept.
UPDATE tasks SET status = 'SPRINT'
WHERE status = 'BACKLOG' AND id IN (SELECT task_id FROM sprint_tasks);

-- 3. Verify: the sprint membership guard is applied to every task of the roadmap;
--    a violation it finds fails the migration.
--    See DATABASE.md § Sprint Membership Invariant Enforcement

-- Update schema version
UPDATE _metadata SET value = '1.16.0' WHERE key = 'schema_version';
```

The steps run in this order inside the migration's one transaction, and the
verification runs last, over every task, so the migration commits only a roadmap
that satisfies both halves. A failure rolls every step back, the audit entries included, and leaves
`_metadata.schema_version` at `1.15.0`. Re-applying the migration is a no-op in
effect: after the repairs no member is in `BACKLOG` and no active task is outside
every sprint, so steps A1, A2, 1 and 2 select nothing,
and the verification finds nothing.

#### Acceptance criteria

1. On a database holding sprint members in `BACKLOG` status, or tasks in `SPRINT`, `DOING` or `TESTING` status that belong to no sprint, after the migration neither remains: `SELECT COUNT(*) FROM tasks WHERE status IN ('SPRINT', 'DOING', 'TESTING') AND id NOT IN (SELECT task_id FROM sprint_tasks)` returns `0`, and `SELECT COUNT(*) FROM sprint_tasks st JOIN tasks t ON t.id = st.task_id WHERE t.status = 'BACKLOG'` returns `0`.
2. Every repaired task is in `SPRINT` status, belongs to the sprint it belonged to, holds the `position` it held, and has every other column unchanged.
3. The migration writes exactly one `TASK_STATUS_SPRINT` entry per task repair B repairs, with `entity_type = TASK`, `entity_id` the task, `related_entity_id` its sprint, NULL `commit_hash`, and one `performed_at` shared by all of them, and writes no audit entry other than these and the `TASK_STATUS_BACKLOG` entries of criterion 4.
4. A task in `BACKLOG` status that belongs to no sprint is unchanged, and receives no entry. A task in `SPRINT`, `DOING` or `TESTING` status that belonged to no sprint is in `BACKLOG` after the migration, with `started_at`, `tested_at`, `closed_at`, `completion_summary` and `commit_close` NULL and `commit_open` unchanged, and has exactly one new `TASK_STATUS_BACKLOG` entry with NULL `related_entity_id`, NULL `commit_hash`, and the shared `performed_at`. A `COMPLETED` task that belongs to no sprint is unchanged.
5. After the migration, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'trigger'` returns `0`: the migration installs no trigger.
6. Running the migration set twice against the same database produces the same result as running it once, writes no second set of entries, and raises no error.
7. If any step fails, `_metadata.schema_version` remains `1.15.0`, and the `tasks` and `audit` tables are the ones the database held before the migration.
8. After the migration, `SELECT value FROM _metadata WHERE key = 'schema_version'` returns `1.16.0`.

### Migration 1.16.0 → 1.17.0

Drops `idx_sprints_created_at`, the index on `sprints(created_at)`, which serves no
statement the application issues (`DATABASE.md § Index Design Rationale`). A fresh
database created at 1.17.0 never holds it, because
`DATABASE.md § DDL - Table Creation` does not declare it; the migration brings every
existing database to the same index set.

The migration drops one index and does nothing else. It adds no table, column,
index or trigger, rebuilds no table, and changes no row: no read returns different
rows or a different order after it. The schema uses no triggers
(`DATABASE.md § Business Rules Are Enforced by Application Code`).

```sql
-- 1. Drop the index that serves no statement.
DROP INDEX IF EXISTS idx_sprints_created_at;

-- Update schema version
UPDATE _metadata SET value = '1.17.0' WHERE key = 'schema_version';
```

The migration runs in one transaction, like every migration: a failure rolls every
step back and leaves `_metadata.schema_version` at `1.16.0`. Re-applying it is a
no-op, because the drop is guarded by `IF EXISTS`.

#### Acceptance criteria

1. A database created at any earlier schema version, once migrated, and a fresh database created at 1.17.0 both report `1.17.0` from `SELECT value FROM _metadata WHERE key = 'schema_version'`.
2. For every table, `PRAGMA index_list` on the migrated database reports exactly the set of indexes it reports on the fresh database, and `PRAGMA index_xinfo` reports the same columns, order and direction for each of them.
3. After the migration, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = 'idx_sprints_created_at'` returns `0`.
4. The migration leaves the row count of every table unchanged, and leaves every row unchanged.
5. After the migration, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'trigger'` returns `0`: the migration installs no trigger.
6. Opening the migrated database a second time applies no migration step, changes no row and no index, and raises no error.
7. If any step fails, `_metadata.schema_version` remains `1.16.0` and the index set is the one the database held before the migration.

### Migration 1.17.0 → 1.18.0

Raises the maximum length of six free-text columns from 4096 to 16384 characters:
`tasks.functional_requirements`, `tasks.technical_requirements`,
`tasks.acceptance_criteria`, `tasks.completion_summary`, `task_comments.body`, and
`sprint_comments.body` (`DATABASE.md § Field Length Validation`). A fresh database
created at 1.18.0 receives the new `CHECK` constraints directly from
`DATABASE.md § DDL - Table Creation`. The migration brings every existing database to
the same definitions.

SQLite cannot alter an existing column's `CHECK` constraint, so the migration
rebuilds the three tables `tasks`, `task_comments`, and `sprint_comments` by the
procedure of `DATABASE.md § Table Rebuild Procedure`, which is canonical for every
step below. The procedure runs on one dedicated connection with foreign-key
enforcement switched off for the migration's duration only
(`IMPLEMENTATION.md § Where Each PRAGMA Is Applied`). With enforcement on, dropping
`tasks` would cascade into `sprint_tasks`, `task_dependencies`, and
`task_comments` and delete their rows.

The migration changes no value. Every row of every table survives with every value
and id it held, each rebuilt table keeps its `AUTOINCREMENT` counter exactly, and
every index and foreign key the fresh schema declares exists afterwards. The column
order of each rebuilt table becomes the order of its fresh definition, which a
migrated `tasks` table did not always have. Nothing depends on that order
(`Migration 1.11.0 to 1.12.0`). The migration adds no table, column, or trigger. The
schema uses no triggers (`DATABASE.md § Business Rules Are Enforced by Application
Code`), so there is none to preserve.

The statements below are frozen at the 1.18.0 definitions. A later change to
`DATABASE.md § DDL - Table Creation` adds a migration of its own and does not
edit these.

```sql
-- Steps 1 and 2, on the dedicated connection and outside any transaction.
PRAGMA foreign_keys = OFF;
PRAGMA foreign_keys;  -- must return 0, otherwise stop and fail with nothing changed

-- Step 3. Begin the migration's one transaction (BEGIN IMMEDIATE).

-- Steps 4 to 9 for tasks.
CREATE TABLE tasks_new (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    title TEXT NOT NULL CHECK(length(title) <= 255),
    status TEXT NOT NULL DEFAULT 'BACKLOG' CHECK(status IN ('BACKLOG', 'SPRINT', 'DOING', 'TESTING', 'COMPLETED')),
    type TEXT NOT NULL DEFAULT 'TASK' CHECK(type IN ('USER_STORY', 'TASK', 'BUG', 'SUB_TASK', 'EPIC', 'REFACTOR', 'CHORE', 'SPIKE', 'DESIGN_UX', 'IMPROVEMENT')),
    functional_requirements TEXT NOT NULL CHECK(length(functional_requirements) <= 16384),
    technical_requirements TEXT NOT NULL CHECK(length(technical_requirements) <= 16384),
    acceptance_criteria TEXT NOT NULL CHECK(length(acceptance_criteria) <= 16384),
    created_at TEXT NOT NULL,
    started_at TEXT,
    tested_at TEXT,
    closed_at TEXT,
    completion_summary TEXT CHECK(completion_summary IS NULL OR length(completion_summary) <= 16384),
    commit_open TEXT CHECK(commit_open IS NULL OR (length(commit_open) BETWEEN 7 AND 64 AND commit_open NOT GLOB '*[^0-9a-f]*')),
    commit_close TEXT CHECK(commit_close IS NULL OR (length(commit_close) BETWEEN 7 AND 64 AND commit_close NOT GLOB '*[^0-9a-f]*')),
    parent_task_id INTEGER REFERENCES tasks(id),  -- the final name, never tasks_new
    priority INTEGER NOT NULL DEFAULT 0 CHECK(priority >= 0 AND priority <= 9),
    severity INTEGER NOT NULL DEFAULT 0 CHECK(severity >= 0 AND severity <= 9)
);

INSERT INTO tasks_new (id, title, status, type, functional_requirements, technical_requirements,
    acceptance_criteria, created_at, started_at, tested_at, closed_at, completion_summary,
    commit_open, commit_close, parent_task_id, priority, severity)
SELECT id, title, status, type, functional_requirements, technical_requirements,
    acceptance_criteria, created_at, started_at, tested_at, closed_at, completion_summary,
    commit_open, commit_close, parent_task_id, priority, severity
FROM tasks;

DELETE FROM sqlite_sequence WHERE name = 'tasks_new';
INSERT INTO sqlite_sequence (name, seq) SELECT 'tasks_new', seq FROM sqlite_sequence WHERE name = 'tasks';

DROP TABLE tasks;
ALTER TABLE tasks_new RENAME TO tasks;

CREATE INDEX idx_tasks_created_at ON tasks(created_at);
CREATE INDEX idx_tasks_status_priority ON tasks(status, priority DESC, created_at ASC);
CREATE INDEX idx_tasks_type ON tasks(type, priority DESC, created_at ASC);
CREATE INDEX idx_tasks_priority_created ON tasks(priority DESC, created_at ASC);
CREATE INDEX idx_tasks_severity_priority ON tasks(severity DESC, priority DESC, created_at ASC);
CREATE INDEX idx_tasks_parent_task_id ON tasks(parent_task_id);

-- Steps 4 to 9 for task_comments.
CREATE TABLE task_comments_new (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    task_id INTEGER NOT NULL,
    type TEXT NOT NULL CHECK(type IN ('FINDING', 'HYPOTHESIS', 'TEST', 'DECISION', 'PROGRESS', 'UPDATE', 'NOTE')),
    body TEXT NOT NULL CHECK(length(body) <= 16384),
    created_at TEXT NOT NULL,
    updated_at TEXT,
    FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE
);

INSERT INTO task_comments_new (id, task_id, type, body, created_at, updated_at)
SELECT id, task_id, type, body, created_at, updated_at FROM task_comments;

DELETE FROM sqlite_sequence WHERE name = 'task_comments_new';
INSERT INTO sqlite_sequence (name, seq) SELECT 'task_comments_new', seq FROM sqlite_sequence WHERE name = 'task_comments';

DROP TABLE task_comments;
ALTER TABLE task_comments_new RENAME TO task_comments;

CREATE INDEX idx_task_comments_task_created ON task_comments(task_id, created_at ASC);

-- Steps 4 to 9 for sprint_comments.
CREATE TABLE sprint_comments_new (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    sprint_id INTEGER NOT NULL,
    type TEXT NOT NULL CHECK(type IN ('FINDING', 'DECISION', 'PROGRESS', 'UPDATE')),
    body TEXT NOT NULL CHECK(length(body) <= 16384),
    created_at TEXT NOT NULL,
    updated_at TEXT,
    FOREIGN KEY (sprint_id) REFERENCES sprints(id) ON DELETE CASCADE
);

INSERT INTO sprint_comments_new (id, sprint_id, type, body, created_at, updated_at)
SELECT id, sprint_id, type, body, created_at, updated_at FROM sprint_comments;

DELETE FROM sqlite_sequence WHERE name = 'sprint_comments_new';
INSERT INTO sqlite_sequence (name, seq) SELECT 'sprint_comments_new', seq FROM sqlite_sequence WHERE name = 'sprint_comments';

DROP TABLE sprint_comments;
ALTER TABLE sprint_comments_new RENAME TO sprint_comments;

CREATE INDEX idx_sprint_comments_sprint_created ON sprint_comments(sprint_id, created_at ASC);

-- Step 10. Must return no row; any row rolls the transaction back and fails the migration.
PRAGMA foreign_key_check;

-- Update schema version
UPDATE _metadata SET value = '1.18.0' WHERE key = 'schema_version';

-- Step 11. COMMIT.

-- Step 12, on every path that issued step 2, before the connection is released.
PRAGMA foreign_keys = ON;
PRAGMA foreign_keys;  -- must return 1, otherwise close and discard the connection
```

The migration runs in one transaction, like every migration. A failure at any
step inside it rolls every step back and leaves `_metadata.schema_version` at
`1.17.0`, with all three tables, their rows, indexes, and counters as they were.
Foreign-key enforcement is restored on that path too. Re-applying the migration is a
no-op in effect: rebuilding a table that already has the 1.18.0 definition yields
the same rows, ids, counters, definitions, and indexes.

#### Acceptance criteria

1. A database created at any earlier schema version, once migrated, and a fresh database created at 1.18.0 both report `1.18.0` from `SELECT value FROM _metadata WHERE key = 'schema_version'`.
2. For `tasks`, `task_comments`, and `sprint_comments`, `PRAGMA table_xinfo` on the migrated database reports the same columns, in the same order, with the same type, `notnull`, `dflt_value`, and `pk`, as on the fresh database, and `PRAGMA foreign_key_list` reports the same foreign keys.
3. On the migrated database, for each of the six columns the migration widens, a value of exactly 16384 characters is accepted by a direct `INSERT` or `UPDATE` and a value of 16385 characters is refused with a `CHECK` constraint failure. The other constraints of the three tables are unchanged: for example, a `tasks.title` of 256 characters and a task comment of type `FINDINGS` are still refused.
4. The migration leaves the row count of every table unchanged, including `tasks`, `sprint_tasks`, `task_dependencies`, `task_comments`, `sprint_comments`, `sprints`, and `audit`, and leaves every row unchanged, with every id and every value as before.
5. For each of `tasks`, `task_comments`, and `sprint_comments`, `SELECT seq FROM sqlite_sequence WHERE name = '<table>'` returns after the migration exactly the value it returned before, including on a fixture whose rows with the highest ids were deleted before the migration. A table that had no `sqlite_sequence` row has none after it, and the `sqlite_sequence` rows of every other table are unchanged. The first row inserted into each rebuilt table after the migration receives the id `seq + 1`.
6. After the migration, `PRAGMA foreign_key_check` returns no row and `PRAGMA integrity_check` returns the single row `ok`.
7. After the migration, the foreign keys act on the rebuilt tables. Deleting a task deletes its `sprint_tasks`, `task_dependencies`, and `task_comments` rows; deleting a sprint deletes its `sprint_comments` rows; and inserting a `task_comments` row whose `task_id` names no task is refused.
8. For every table, `PRAGMA index_list` on the migrated database reports exactly the set of indexes it reports on the fresh database, and `PRAGMA index_xinfo` reports the same columns, order, and direction for each of them.
9. After the migration, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'trigger'` returns `0`, and `SELECT COUNT(*) FROM sqlite_master WHERE name LIKE '%\_new' ESCAPE '\'` returns `0`.
10. After the migration, whether it succeeded or failed, `PRAGMA foreign_keys` returns `1` on every connection the application then uses, including the connection that ran the migration if it was returned to the pool.
11. If any step fails, including a step-10 check that finds a row on a fixture holding a foreign-key violation written before the migration, `_metadata.schema_version` remains `1.17.0`, and the three tables, their rows, indexes, and `sqlite_sequence` values are the ones the database held before the migration.
12. Opening the migrated database a second time applies no migration step, changes no row and no index, and raises no error.
13. On a 1.17.0 fixture holding exactly two foreign-key violations written before the migration, the invocation exits `1`, writes nothing to stdout, and its stderr line ends with the `<detail>` that `DATABASE.md § The Rebuild Sequence`, step 10, specifies: `foreign key check found 2 violation(s); first: table <child-table> rowid <rowid> references <parent-table>`, where the three values are those of the first row `PRAGMA foreign_key_check` returns on a copy of the fixture. Running the same invocation again against the unchanged fixture writes the same line.

## Release Process

A release is published by pushing directly to the repository. It MUST NOT go through a pull request, at any step.

The release validation MUST guarantee that the GitHub workflows pass: the version tag is pushed only after the CI workflow has passed on `main`, and the release is published only when the release workflow that the tag push triggers succeeds.

1. Run the pre-release vulnerability check on the tree being released and act on its result before going further (see Pre-Release Vulnerability Check)
2. Bump the version constant in `cmd/rmp/main.go`
3. Update `CHANGELOG.md` and add the release notes file `release-notes/v<version>-<date>.md`
4. Commit the changes on the release branch
5. Merge the release branch into `main`
6. Push `main`, and only `main`: `git push origin main`
7. Wait for the run of the CI workflow (`.github/workflows/ci.yml`, see `BUILD.md § CI Workflow`) that this push triggers, and confirm that the run as a whole concluded successfully, every one of its jobs passing: the `test` job (the gates, with the race detector and coverage), the `e2e` job, and the `build` matrix. The tag MUST NOT be created or pushed before this run has succeeded. If the run fails, the tag is not pushed: the failure is corrected on the release branch, and the procedure resumes at step 4
8. Create the annotated git tag on the `main` commit that the CI run validated: `git tag -a v<version> -m "Release v<version>"`
9. Push the tag: `git push origin v<version>`
10. The tag push triggers the release workflow (`.github/workflows/release.yml`, see `BUILD.md § Release Workflow`), which builds the binaries and publishes the GitHub Release. The release is published only when that workflow succeeds; if it fails, see Correcting a Failed Release Workflow

Past releases are discoverable via `git tag --list` and `git log v<previous>..v<current>` — no Version History table is kept here.

### Correcting a Failed Release Workflow

When the release workflow fails after the tag was pushed, and no GitHub Release exists for that tag, the project owner MAY decide to correct the same version and re-cut its tag, rather than cut a new version. Re-cutting deletes the tag, locally and on the remote, and recreates it on the corrected `main` commit. Because it rewrites a published tag, it MUST NOT be done without the project owner's explicit confirmation, given for that tag.

The correction itself follows the Release Process from step 4: it is committed on the release branch and merged into `main`, `main` is pushed, and the recreated tag is pushed only after the CI run on that push has succeeded.

### Pre-Release Vulnerability Check

This check is a required step of every release. It is deliberately step 1,
because a vulnerability found here changes `go.mod` and `SPEC/BUILD.md`, and
those changes belong in the release commit rather than in a follow-up.

Run it from the repository root, against the exact tree being released:

```bash
govulncheck ./...
```

The report separates vulnerabilities whose code is actually called from those
merely present in the module graph. The release engineer treats the two
differently:

| What the report shows | What the release engineer does |
|-----------------------|--------------------------------|
| Nothing (`No vulnerabilities found`) | Continue to step 2 |
| A standard-library vulnerability that **is called** | Stop. Raise the Go floor to the release that fixes it, as `BUILD.md § Go Toolchain` requires: set the `go` directive in `go.mod` to that release, record the advisory behind it in `BUILD.md § Go Toolchain`, re-run `govulncheck ./...`, and continue only once it reports nothing. The release MUST NOT be published on the old floor |
| A vulnerability outside the standard library that **is called** | Stop. Remediating it means changing a dependency, and the pins are governed by `BUILD.md § External Dependencies`, which forbids floating them casually. Refer the decision to the project owner, and do not publish the release while it is open |
| A vulnerability that is reported but **not called** | Continue; it does not block the release. Record it in the release notes so the judgement is visible to whoever reads them |

`govulncheck` exits 0 when it finds nothing and non-zero when it finds
vulnerabilities, so a scripted release can test the exit status. The
called-versus-not-called distinction, however, is read from the report itself,
not from the exit status.

**This check is not a validation gate.** The gate set is the six gates in
`BUILD.md § Validation Gates`, enforced identically in all three places, and
`govulncheck` is not one of them: neither `make check` nor either workflow runs
it. Making it a gate would turn a pipeline red because an advisory was published
between two commits, with nothing in the repository having changed. The
obligation belongs to the release procedure instead, where a person reads the
report and decides.

**`govulncheck` is not pinned to a version**, unlike the tools behind the `lint`
and `security` gates. Those are pinned so that a gate returns the same verdict
everywhere it runs. This check is the opposite case: its purpose is to reflect
the vulnerability database as it stands at release time, so a run that reported
nothing before may legitimately report something now. Install it with:

```bash
go install golang.org/x/vuln/cmd/govulncheck@latest
```

**Why this step exists.** A release was prepared, passed `make check`, passed the
full end-to-end suite, and was tagged — and its binaries would have shipped
carrying four standard-library vulnerabilities reachable from Groadmap's own
code, two of them on the `rmp web` request path. Every gate was green, because no
gate inspects published advisories. Nothing in the procedure required anyone to
look, so nobody did. This step is what requires someone to look.
