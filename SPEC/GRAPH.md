# Knowledge Graph

## Table of Contents

- [Overview](#overview)
- [Functional Requirements](#functional-requirements)
- [Backing Engine: GoGraph](#backing-engine-gograph)
  - [Dependency](#dependency)
  - [Dependency Maturity Risk](#dependency-maturity-risk)
  - [Engine Construction and Lifecycle](#engine-construction-and-lifecycle)
  - [Engine Constructor by Path](#engine-constructor-by-path)
  - [Synchronous Checkpoint on Write](#synchronous-checkpoint-on-write)
- [Persistence Layout](#persistence-layout)
- [Graph Store Format Migration](#graph-store-format-migration)
- [Multi-Layer Modelling Conventions](#multi-layer-modelling-conventions)
  - [Node Key Uniqueness](#node-key-uniqueness)
- [What Groadmap Does Not Check](#what-groadmap-does-not-check)
- [Literal-Aware Normalization](#literal-aware-normalization)
- [Cypher Input Source and Precedence](#cypher-input-source-and-precedence)
  - [No Positional Query: A Stray Token Is Refused](#no-positional-query-a-stray-token-is-refused)
  - [Maximum Query Length](#maximum-query-length)
  - [Bounded Standard-Input Read](#bounded-standard-input-read)
  - [Standard Input That Supplies No Query](#standard-input-that-supplies-no-query)
- [Schema Management](#schema-management)
  - [Accepted Schema Statements](#accepted-schema-statements)
  - [Schema Object Names](#schema-object-names)
  - [Altering and Recreating an Index](#altering-and-recreating-an-index)
  - [Schema Failure Classes](#schema-failure-classes)
  - [Recovered Schema on Every Surface](#recovered-schema-on-every-surface)
- [Query Notifications as Diagnostics](#query-notifications-as-diagnostics)
- [Query Plans: The EXPLAIN and PROFILE Prefixes](#query-plans-the-explain-and-profile-prefixes)
- [Write Counters: What a Statement Changed](#write-counters-what-a-statement-changed)
- [Field Length Limits](#field-length-limits)
- [Error Handling and Exit Codes](#error-handling-and-exit-codes)
- [The Dedicated Graph Server](#the-dedicated-graph-server)
  - [Socket Path and Permissions](#socket-path-and-permissions)
  - [Socket Path Length](#socket-path-length)
  - [Server Startup](#server-startup)
  - [Server Shutdown and the Drain](#server-shutdown-and-the-drain)
  - [Server Options](#server-options)
  - [Processor Parallelism](#processor-parallelism)
  - [Server Diagnostics on Stderr](#server-diagnostics-on-stderr)
  - [Concurrency Inside the Server](#concurrency-inside-the-server)
  - [Durability and Checkpointing in a Long-Lived Process](#durability-and-checkpointing-in-a-long-lived-process)
  - [Server Resolution](#server-resolution)
  - [The Bolt Client](#the-bolt-client)
  - [Received Result Ceiling](#received-result-ceiling)
  - [Serving on a Non-Default Socket](#serving-on-a-non-default-socket)
- [Concurrency and Recovery](#concurrency-and-recovery)
  - [What a Statement That Writes Nothing Changes on Disk](#what-a-statement-that-writes-nothing-changes-on-disk)
  - [Statement Time Budget](#statement-time-budget)
  - [Peak Resident Memory](#peak-resident-memory)
  - [Statement-Scoped Memory Release](#statement-scoped-memory-release)
  - [Lock Contention](#lock-contention)
- [Constraints](#constraints)
- [Acceptance Criteria](#acceptance-criteria)
- [See Also](#see-also)

## Overview

The knowledge graph turns a roadmap into a queryable "second brain": a single
place where an AI agent records and retrieves the project's elements and the
relationships between them, so the agent can answer questions about the project
without re-reading every source file.

Each roadmap owns one knowledge graph. The graph is a free-form knowledge space.
Groadmap does not impose a fixed schema on it: the agent decides what nodes,
edges, labels, and properties to model. The graph is independent of the
roadmap's SQLite tasks and sprints data in this first version; the two stores
are not linked, and graph operations never read or write the `project.db`
database.

The graph is accessed through the `rmp graph` command and its two subcommands.
`serve` opens one roadmap's graph once and serves it over a Unix domain socket for
as long as the process runs, and `client` sends a statement to a running server and
prints what comes back; both are specified in
[The Dedicated Graph Server](#the-dedicated-graph-server). The graph is backed by
the external GoGraph module, which provides a labelled property graph, a Cypher
engine, durable on-disk persistence, and the Bolt version 5 server `serve` runs.

**The graph is reached through a running server and through nothing else.**
`rmp graph serve` is the only process that ever opens a roadmap's graph store, and
every statement runs inside it. `rmp graph client` sends a statement to that server,
and the web graph data endpoint sends its statement through the same client, over
the same socket, speaking the same protocol (see
`WEB.md § Knowledge Graph from the GoGraph Store`). Neither of those two surfaces
opens the store, neither takes its advisory lock, and neither has a second way in.
With no server listening for the selected roadmap, each reports that the graph is
unavailable rather than reaching the store itself. The rule is stated once, in
[Server Resolution](#server-resolution).

**`rmp graph client` runs whatever Cypher it is given.** Groadmap does not classify
a statement, does not route it by the clauses it contains, and does not refuse it on
the ground of what it would read, write, or delete. A read, a write, a deletion, and
a schema change all reach the engine through the same statement surface and the one
execution path. What Groadmap still refuses is stated in
[Error Handling and Exit Codes](#error-handling-and-exit-codes), and what it
deliberately does not examine is stated in
[What Groadmap Does Not Check](#what-groadmap-does-not-check).

**The web graph data endpoint is the second surface onto the same graph, and it
behaves the same way.** It sends the statement it is given to the same server,
through the same client, so everything this file says about a statement holds of one
that surface sends from the web query bar (see `WEB.md § Graph Data Endpoint`). That
surface does two things with a statement which the CLI does not. It decides whether
to append a node `LIMIT` to it, which is a decision about the response's size and
refuses nothing (see
[Literal-Aware Normalization](#literal-aware-normalization)). And it refuses,
without sending it, a statement carrying an `EXPLAIN` or `PROFILE` prefix, because
the graph it draws has no place for a plan (see
[Query Plans: The EXPLAIN and PROFILE Prefixes](#query-plans-the-explain-and-profile-prefixes),
rule 3). Neither examines what a statement does.

## Functional Requirements

1. `rmp graph` provides two subcommands: `serve`, which opens the roadmap's graph
   and serves it over a Unix domain socket for as long as the process runs; and
   `client`, which sends a Cypher statement to a running server. `client` accepts
   any Cypher statement the engine accepts and runs it; there is no per-statement
   operation-class check, and there is no third subcommand.
2. `graph client` and `graph serve` each require a target roadmap, selected with
   the shared `-r` / `--roadmap` flag (see
   `COMMANDS.md § Roadmap Selection (Always Required)`).
3. `client` reads its Cypher from the `-q` / `--query` flag, or from standard
   input when the flag is absent, and never from a positional argument: a query
   written bare on the command line is refused (see
   [Cypher Input Source and Precedence](#cypher-input-source-and-precedence)).
4. The output mirrors what the executed statement returns. A statement that
   produces result columns returns those columns and rows as JSON to stdout, in
   the shape defined in `DATA_FORMATS.md § Graph Query Result`; a statement that
   produces none returns `{"ok": true}` (see
   `DATA_FORMATS.md § Graph Write Result`). A statement that changed the graph
   adds one member to whichever of those two shapes it produced, `counters`,
   naming what it changed; a statement that changed nothing adds none and is
   unchanged in every byte (see
   [Write Counters: What a Statement Changed](#write-counters-what-a-statement-changed)
   and `DATA_FORMATS.md § Graph Query Counters`). A statement
   written with an `EXPLAIN` or `PROFILE` prefix is the single exception to that
   discriminator: it always returns the columns-and-rows shape, carrying the
   captured plan, and never `{"ok": true}` (see
   [Query Plans: The EXPLAIN and PROFILE Prefixes](#query-plans-the-explain-and-profile-prefixes)).
5. Every statement runs inside a single transaction on the transactional
   execution path, and a statement that changes the graph is durable before its
   result is acknowledged (see
   [Engine Constructor by Path](#engine-constructor-by-path) and
   [Durability and Checkpointing in a Long-Lived Process](#durability-and-checkpointing-in-a-long-lived-process)).
6. The server MUST fold the write-ahead log into a self-sufficient on-disk
   snapshot and truncate the log, on a cadence while it runs and again at
   shutdown, each time when, and only when, the log has grown since it was last
   folded. This checkpoint
   bounds write-ahead-log growth and keeps recovery cost proportional to the live
   graph size rather than to the total history of writes. The condition under
   which a fold is owed is stated in
   [Synchronous Checkpoint on Write](#synchronous-checkpoint-on-write) and the
   server's application of it in
   [Durability and Checkpointing in a Long-Lived Process](#durability-and-checkpointing-in-a-long-lived-process).
   A transaction that appended nothing to the write-ahead log owes no fold; what
   such a statement does change on disk is specified in
   [What a Statement That Writes Nothing Changes on Disk](#what-a-statement-that-writes-nothing-changes-on-disk).
7. A checkpoint that fails after the transaction has already committed durably
   MUST NOT fail the user-visible write. The write succeeded, the write-ahead log
   is durable, and the next successful checkpoint reconciles the snapshot;
   recovery still works from the intact write-ahead log. The statement returns its
   normal success result, the caller's exit code is unchanged, and the checkpoint
   failure is surfaced through the server's own diagnostics (see
   [Synchronous Checkpoint on Write](#synchronous-checkpoint-on-write) and
   [Server Diagnostics on Stderr](#server-diagnostics-on-stderr)).
8. The graph for a roadmap is stored under that roadmap's home directory and is
   created by `rmp graph serve` on first use (see
   [Persistence Layout](#persistence-layout) and
   [Server Startup](#server-startup), step 1).
9. Errors are written as plain text to stderr and map to the existing exit-code
   conventions (see [Error Handling and Exit Codes](#error-handling-and-exit-codes)).
10. `rmp graph client` surfaces, on stderr, exactly the advisory notifications
    the engine returns for the statement it ran, as one plain-text diagnostic line
    per notification. Groadmap does not generate notifications; the engine alone
    decides which statements carry them, and Groadmap emits whatever it is given
    (which may be none). Notifications never change the stdout success output or
    the exit code (see
    [Query Notifications as Diagnostics](#query-notifications-as-diagnostics)).
11. `rmp graph client` is also the surface through which the knowledge graph's
    schema is managed. It accepts the schema-mutating DDL statements
    `CREATE INDEX`, `DROP INDEX`, `CREATE CONSTRAINT` and `DROP CONSTRAINT`, and
    the schema-introspection commands `SHOW INDEX(ES)` and `SHOW CONSTRAINT(S)`,
    because it accepts every statement the engine accepts. What each statement
    does, how a schema object is named, why changing an index is two invocations
    rather than one, and how a schema failure surfaces are specified in
    [Schema Management](#schema-management).
12. A statement runs under a time budget, enforced by the server that executes it
    and carrying one value for every surface. A statement that exhausts it is
    cancelled, its transaction rolls back whole, no checkpoint runs on its
    account, and the caller fails with `utils.ErrGraphEngine` (exit code 1); no
    new exit code is introduced. What the budget does to a statement is specified in
    [Statement Time Budget](#statement-time-budget), the bound the server applies
    in [Server Options](#server-options), and
    `WEB.md § Graph Query Time Budget` is canonical for the value.
13. `rmp graph serve` opens one roadmap's graph store, holds it for the life of
    the process, and serves it over a Unix domain socket using the engine's own
    Bolt version 5 server. The socket and its permissions, the startup and
    shutdown sequences, the options the server is given, and what the server
    guarantees are specified in
    [The Dedicated Graph Server](#the-dedicated-graph-server).
14. `rmp graph client` sends one statement to a running server over that socket
    and prints the result. It has no second path: a roadmap with no server
    listening is a failure for this subcommand and never a fall back onto the
    store (see [The Bolt Client](#the-bolt-client)).
15. `rmp graph client` and the web graph data endpoint resolve the socket in force
    before they send anything — the path derived from the roadmap, or, on
    `graph client`, the value of its `--socket` flag. Against a served roadmap the
    statement goes to the server; with no server listening neither surface reaches
    the store, and each reports that the graph is unavailable. Neither ever takes
    the store's advisory lock. The rule, its four states, and the outcome each
    surface reports for each state are specified once in
    [Server Resolution](#server-resolution).
16. A statement produces the same result whichever of the two surfaces carried
    it: each publishes the same values for the same elements, through the same
    mapping, and which surface carried the statement is not observable in what the
    engine answered. The documents that carry those values differ by design —
    `rmp graph client` publishes the columns-and-rows object and the web graph
    data endpoint publishes a graph view of nodes and edges — so what is common
    between the two surfaces is the values and never the response body (see
    [Acceptance Criteria](#acceptance-criteria), criterion 78). The one value that
    may legitimately differ between two runs of the same statement is a query
    plan's measured duration, which describes the execution rather than the result
    and which two executions measure independently;
    `DATA_FORMATS.md § Graph Client Result`, rule 5, is canonical for that
    boundary.
17. `rmp graph client` publishes the query plan the engine
    captured for a statement written with an `EXPLAIN` or a `PROFILE` prefix,
    rather than discarding it. The plan appears under `plan` for an `EXPLAIN` and
    under `profile` for a `PROFILE`, never under both, and a statement carrying
    neither prefix produces the output it produced before, byte for byte. What
    each prefix does, which statements each admits, and the rules under which the
    plan's figures are published are specified in
    [Query Plans: The EXPLAIN and PROFILE Prefixes](#query-plans-the-explain-and-profile-prefixes);
    the JSON is fixed in `DATA_FORMATS.md § Graph Plan Node`.
18. The client that `rmp graph client` and the web graph data endpoint share
    pulls a statement's result in batches of 1000 rows and receives at most
    256 MiB of record bytes for one statement. A result that exceeds that
    ceiling is not published in part: the client stops receiving it, and the
    invocation fails with `utils.ErrGraphEngine` (exit code 1) or the request
    with HTTP `400`. What is counted, how the reception ends, and what a writing
    statement's failure means are specified in
    [Received Result Ceiling](#received-result-ceiling).

## Backing Engine: GoGraph

### Dependency

The graph is backed by the external module GoGraph, consumed at the canonical
module path `github.com/FlavioCFOliveira/GoGraph`. GoGraph provides:

- A labelled property graph (LPG) parameterised as node identifier type `string`
  and edge weight type `float64`.
- A Cypher engine in the `cypher` package that parses and executes Cypher
  against the graph.
- A durable, directory-based store combining a write-ahead log, atomic on-disk
  snapshots, and recovery on open (see [Concurrency and Recovery](#concurrency-and-recovery)).

GoGraph declares, in the `go` directive of its own `go.mod`, the minimum Go
version it requires. Adopting the graph feature therefore sets a floor under
Groadmap's own required Go version, which cannot be older than GoGraph's minimum.
Groadmap's required Go version is otherwise set independently of GoGraph.
`BUILD.md § Go Toolchain` is the authoritative statement of the required Go version
and of the build implications.

### Dependency Maturity Risk

GoGraph is consumed at a pre-1.0 (`v0.y.z`) tag. Because that is a `v0` version, it
is consumable directly at the bare module path `github.com/FlavioCFOliveira/GoGraph`,
and `go.mod` pins a clean exact tag at that path. This exact-tag pin satisfies the
pinning mitigation below directly. The pinned version is written in `go.mod` alone,
and `BUILD.md § External Dependencies` governs it; `BUILD.md § Go Toolchain` records
the Go version floor GoGraph imposes, which is a different fact about the same
dependency.

As a `0.y.z` release, the pinned tag signals under Semantic Versioning that GoGraph's
public API is not yet stable: it may change while the module matures toward `1.0.0`, and such
changes can land without a major-version bump. The following residual risks remain:

1. **Pre-1.0 API instability.** The engine constructors, result types, helper
   functions, and on-disk format named in this specification may change between
   `0.y` releases. A GoGraph upgrade can therefore alter the integration surface
   that this specification depends on.
2. **On-disk format change across pre-1.0 releases.** The store's snapshot and
   write-ahead-log format may change between `0.y` releases, which could make a graph
   written by one release unreadable by a later one, or a graph the later release has
   opened unreadable by the earlier one. Groadmap converts no graph format itself: it
   depends entirely on the engine reading the format its predecessor wrote, and on
   the engine performing whatever conversion a new format needs. An on-disk-format
   change that the newer engine does not read would make an existing graph
   unreadable, and nothing in Groadmap could repair it.

   Five format changes of this kind have occurred, and the engine absorbed all
   five. In the first, the snapshot's `labels.bin` component moved from format
   version 1 to format version 2: the edge record gained a slot field, so that a
   relationship type on parallel edges survives a checkpoint. The engine kept reading format version 1
   as the deliberate upgrade path, and the first fold after the upgrade rewrote the
   component at format version 2, which the older release does not read.

   In the second, the write-ahead log changed from a **single file** to a
   **segmented log**: a control file carrying the store's identity and the position
   from which the log is retained, numbered segment files, and frames that carry
   their own logical position. The snapshot manifest moved to a version the older
   release refuses. The engine performs the conversion itself, one way, the first
   time it opens the store for writing: it writes the control file, seals the
   single-file log with a record the older release cannot decode — or, where that
   file held no history, replaces it with a stub of that one record — and continues
   in segments; a sealed file that held history is replaced by the stub at the first
   fold afterwards, which the pinned engine takes during that same open (the
   fourth change below). From that first open on, the older release refuses the
   directory, even when no statement has been run against it. This is
   the first of the two format changes for which Groadmap takes a backup before
   the conversion, so that a conversion that fails leaves the store as it was,
   restorable by hand for the earlier engine; a conversion that succeeds removes
   the backup, and [Graph Store Format Migration](#graph-store-format-migration)
   is canonical for the backup, the detection that triggers it, its removal, and
   the restore.

   In the third, the engine dropped undirected and simple graphs: every graph is a
   directed multigraph, and the snapshot manifest moved to a new version, stamped
   on every manifest the engine writes. The engine still reads the earlier manifest
   versions, so a store written by the previous engine opens without conversion;
   the first fold afterwards writes the new manifest version, which the older
   release refuses. The write-ahead-log format did not change. The engine also
   carries a one-way migration for a store whose manifest declares an undirected or
   a simple graph: it folds each undirected edge into one directed relationship
   and skips each duplicate insertion a simple graph skipped. That migration never
   applies to a Groadmap store. The engine reads a store's shape from its snapshot
   manifest alone, every manifest the engine has written for a Groadmap store
   declares a directed multigraph, and a store with no manifest records no shape
   and is replayed as a directed multigraph. Groadmap takes no backup for this
   change: the rules of [Graph Store Format Migration](#graph-store-format-migration)
   are unchanged, and a store still in the single-file format is backed up by them
   before the conversion this engine still performs.

   In the fourth, the engine stores each relationship property once, in the
   relationship's own slot, where it had kept it in two places; the snapshot
   manifest and the write-ahead log's control file each moved to a new version,
   and the log's frames gained new versions. A store written before this change —
   its snapshot manifest older than the new version, or, with no manifest, a
   control file at the earlier version or a single-file log that holds a record —
   is migrated by the engine during the open itself, before the open returns: the
   earlier history is replayed and folded into a snapshot written in the new
   manifest version, the log is converted to segments if it was a single file and
   the folded part of it is reclaimed, and the control file is rewritten at the
   new version. Unlike the third change, this one does not wait for a fold, and it
   rewrites how every stored relationship property is held. From that open on,
   the older release refuses the directory, even when no statement has been run
   against it, and it reports the refusal as a corrupt write-ahead-log control
   file although nothing is damaged. This is the second format change for which
   Groadmap takes a backup before the conversion, under the same rules as the
   first: [Graph Store Format Migration](#graph-store-format-migration) is
   canonical for both, and for the misleading refusal (rule 11).

   In the fifth, the snapshot's `edgehandles.bin` component moved to a new
   format version. The engine still reads every earlier version of the
   component, and nothing is rewritten by opening or reading a store: a store
   written by the previous engine that is opened and read, and receives no
   write, is left byte for byte as it was. The first fold after a write rewrites
   the component in the new format version, which the older release does not
   read. The snapshot manifest did not change version, and neither did the
   write-ahead log, so nothing the engine's own readings of rule 2 of
   [Graph Store Format Migration](#graph-store-format-migration) report
   distinguishes a store that holds the component in an earlier version;
   telling one apart would require Groadmap to parse a file of the store, which
   that rule forbids. Groadmap therefore takes no backup for this change, as it
   takes none for the first: the change is documented and not detected. From
   that fold on, the older release refuses the directory, and it reports the
   refusal as a corrupted snapshot component although nothing is damaged
   ([Graph Store Format Migration](#graph-store-format-migration), rule 11).

   All five migrations are **one-way**. Reverting to an earlier pinned engine after a
   successful conversion is not an available recovery step at all. Naming
   these components records the evidence behind mitigation 4 below; the internal
   layout of the graph directory remains owned by GoGraph and is not specified by
   Groadmap beyond what [Persistence Layout](#persistence-layout), rule 5, names.

3. **A widened Cypher statement surface.** `rmp graph client` runs whatever the
   engine accepts, so the set of statements the engine accepts is Groadmap's
   Cypher surface, and it widens with the engine rather than with a Groadmap
   release. Groadmap neither publishes that set nor bounds it. The widening is
   invisible to the two checks an upgrade would otherwise rely on: a diff of
   removed or re-signed exported symbols finds nothing, because nothing was
   removed, and re-running the acceptance criteria finds nothing, because no
   existing criterion mentions a statement form that did not previously exist.

   One place in the product still reads that surface, and it is the one the
   widening can break. The web graph data endpoint injects a node `LIMIT` into the
   statement it is given unless the statement admits no `LIMIT` clause, which it
   decides from the statement's own grammar: a statement with no top-level `RETURN`
   carries no projection for a `LIMIT` to attach to (see
   `WEB.md § Graph Data Endpoint`, Suppression 2). The decision reads the
   statement's top level only, and never the body of a subquery, so a `RETURN` or
   a `LIMIT` that a subquery body carries decides nothing. That rule is general,
   so a new statement form is covered by it without having to be foreseen. A new
   subquery form is covered too, provided it delimits its body with braces, which
   is how the endpoint tells a body from the top level. What the widening
   can still introduce is a form that **does** carry a top-level projection and yet
   admits no `LIMIT` — a new sibling of the schema-introspection class, which is the
   one class the general rule does not reach and which the endpoint therefore
   recognises by name. Such a form is injected into and then fails in the parser — a
   statement `rmp graph client` runs becoming unusable through the endpoint, with a
   diagnostic that names the injected clause rather than the cause.

Mitigations required by this specification:

1. Groadmap MUST pin GoGraph to an exact version in `go.mod` (a specific immutable
   reference, not a floating or branch reference), so builds are reproducible. The
   pinned exact tag is written in `go.mod` alone, and
   `BUILD.md § External Dependencies` governs it.
2. The graph feature MUST be implemented behind Groadmap's own command and
   error-handling boundary (this specification). Behind that boundary GoGraph is
   not confined to one integration layer: it is imported by the production packages
   that `ARCHITECTURE.md § 6. internal/commands/graph.go and the GoGraph dependency`
   names, and an upstream API change is absorbed in whichever of those packages use
   the API that changed.
3. Upgrading GoGraph is a change that MUST be re-validated against the acceptance
   criteria in this file before release.

   **The re-validation MUST cover the relationship behaviours recorded in
   [What Groadmap Does Not Check](#what-groadmap-does-not-check), and MUST cover
   each of them in both directions.** Those items state measured properties of the
   pinned engine rather than properties of Cypher. Items 4, 5 and 8 record
   relationship behaviours an earlier pinned engine got wrong and the pinned engine
   gets right, and item 9 a value the earlier engine stored silently and the pinned
   engine refuses; each is a boundary an engine change can move back, and an
   assertion that checks only one side of it is satisfied by an engine in which the
   other side has regressed. For item 4: that a relationship property removal
   through an incoming pattern, and through an undirected one anchored on either
   endpoint, removes the property from every relationship the pattern bound,
   **and** that an assignment through the same patterns still persists and a
   `DELETE` over them still removes every relationship they matched. For item 8:
   that a `MERGE` that matched, over a node pair joined in the pattern's direction
   by several relationships, binds each of them once, so that an assignment, a
   removal and a `DELETE` through the binding reach every matched relationship and
   no other, and that a `MERGE` whose inline property map one of them satisfies
   creates none; that a `DELETE` through a relationship bound by `CREATE`, or by a
   `MERGE` that created it, on a pair a relationship already joined in that
   direction deletes the created relationship and keeps every pre-existing one;
   **and** that the relationships the statement did not bind keep every property
   they held. For item 5: the reads it names are still resolved correctly. For
   item 9: that each write form it names is still refused and stores nothing.
   And for [Error Handling and Exit Codes](#error-handling-and-exit-codes), rule 9:
   that a failed statement which had created a relationship between two nodes
   already joined in that direction still leaves every relationship of the pair as
   it found it. A removal's reach was once decided by the data rather than by the
   statement, so item 4's fixture MUST fix the stored orientation of every
   relationship it measures and read each one back; a statement's shape does not
   tell the assertion what to expect.
4. **An existing graph directory MUST remain readable across a GoGraph upgrade, and
   this MUST be demonstrated empirically rather than assumed.** Before an upgrade is
   released, a graph directory written under the previously pinned version MUST be
   opened with the new version and verified to read back the same content: the same
   node count, the same relationship count, the same distribution of relationship
   types, and the same total number of properties carried by relationships; and
   every index the directory declared MUST still be declared. A write MUST then be
   executed against that same directory, followed by a fold of the write-ahead
   log, and the verification repeated, so that the check covers both reading the
   old format and rewriting the directory in the new one: a snapshot component
   can be rewritten in a new format version at the first fold after a write and
   at no earlier point (risk 2, the fifth change), so a check that
   stops before that fold proves nothing about the rewritten component. The
   demonstration MUST be an automated test. The directory MUST hold relationships
   of more than one type that carry properties, at least one declared index, and
   an acknowledged write that no snapshot covers, because a format change can
   rewrite how relationship properties are stored and can migrate the log's
   history during the open, and a directory without them passes a check that
   proves nothing about either. Backward compatibility MUST NOT be inferred
   from release notes alone, because Groadmap has no migration path of its own for a
   graph it can no longer open. An upgrade that fails this check MUST NOT be released.

   **Where the engine being adopted performs a conversion for which
   [Graph Store Format Migration](#graph-store-format-migration) requires a backup,
   the check MUST also cover the backup.** The directory written under the
   previously pinned version MUST be opened by `rmp graph serve` built against the
   new version, which MUST take the backup
   [Graph Store Format Migration](#graph-store-format-migration) requires and, once the conversion has succeeded, remove it. Because that removal
   leaves no backup to check, the backup's fitness is verified on a failed
   conversion: with the open made to fail after the backup is taken, the backup
   that is kept, restored in place of the graph directory as that section
   describes, MUST be opened by `rmp graph serve` built against the previously
   pinned version and verified to read back the same content by the same
   measures. A backup that the earlier engine cannot open is not the way back that
   section promises, and an upgrade whose backup fails this check MUST NOT be
   released either.

5. **Which statements admit no `LIMIT` clause MUST be re-verified against the new
   engine.** Before an upgrade is released, the rule in
   `WEB.md § Graph Data Endpoint`, Suppression 2, MUST be re-checked against the
   engine being adopted, in both of its halves. The general half: a `LIMIT` MUST
   still attach only to a top-level projection, so that a statement with no
   top-level `RETURN` still admits none — a grammar in which a `LIMIT` attaches
   anywhere else invalidates the rule rather than one of its cases. The named half:
   the schema-introspection class MUST still be the only form that carries a
   projection and admits no `LIMIT`, and any new form of that kind the engine
   accepts MUST be added there deliberately rather than left to fail in the parser
   once the endpoint injects into it. The top-level reading MUST be re-checked
   as well: every subquery form the engine accepts MUST still delimit its body
   with braces, and a subquery form the engine adds MUST be added to the form
   table of `WEB.md § Graph Data Endpoint` deliberately. A regression test MUST
   assert, form by form, which statements the endpoint injects into and which it
   leaves alone — every row of that table, in which a `RETURN` or a `LIMIT` inside
   each of the `CALL { ... }`, `EXISTS { ... }`, `COUNT { ... }` and
   `COLLECT { ... }` bodies is shown to decide nothing — and MUST cover the
   injecting half as well: a test that only checks suppression is satisfied by an
   endpoint that injects nothing at all. Symbol-level compatibility
   is NOT sufficient evidence here: the surface can widen with no symbol change at
   all.

### Engine Construction and Lifecycle

`rmp graph serve` is the only process that performs this sequence, and it performs
it once, at startup, rather than once per statement. On starting, the
implementation:

1. Resolves the graph directory for the selected roadmap (see [Persistence Layout](#persistence-layout)).
2. Takes the store's advisory lock, exclusively, before opening the store, and
   holds it until step 6 has completed (see
   [Concurrency and Recovery](#concurrency-and-recovery)).
3. Opens the GoGraph store rooted at that directory, recovering any committed
   state from the snapshot and write-ahead log. When the store is still in an
   earlier on-disk format the engine converts, it first copies the store to a backup, and
   opens it only once the backup is complete and durable (see
   [Graph Store Format Migration](#graph-store-format-migration)). When the
   recovery reports that it did not complete cleanly, the sequence stops here:
   the write-ahead log is not opened for writing, nothing later in this sequence
   runs, and the server refuses the store (see
   [Concurrency and Recovery](#concurrency-and-recovery)).
4. Constructs the Cypher engine that will run the statement: it wraps the
   recovered graph and a write-ahead-log writer in a transactional store and
   constructs a store-backed engine over that store. The transactional store is
   built by the recovery result's own handoff, `Result.NewStore`, and by no
   other constructor, because the handoff **resumes the write-ahead log's
   transaction sequence** from the highest sequence the recovered log holds.
   The sequence is therefore strictly increasing across every reopen of the
   store, including a reopen after a kill that left a torn tail. A store built
   without that handoff restarts the sequence at its first value on every open,
   so one log comes to hold two different transactions under the same sequence
   number; recovery tells transactions apart by that number, so after two
   unclean stops with a write between them the store can no longer be opened at
   all. The same handoff also keeps the per-transaction operation cap the store
   enforces no looser than the bound the recovery replayed under, so the store
   never commits a transaction its own next recovery would refuse. There is one
   such construction and it is fixed by
   [Engine Constructor by Path](#engine-constructor-by-path).
5. Runs the statement through the engine's transactional path
   (`RunInTx` / `RunInTxAny`), so that a change it makes is committed atomically.
   It then iterates the result (`Columns`, then `Next` / `Record` until exhausted,
   checking `Err`), serialises it to JSON, and writes it to stdout.
6. After a transaction that appended to the write-ahead log has committed durably,
   produces a self-sufficient snapshot of the committed graph state and truncates
   the write-ahead log, synchronously, before the process exits (see
   [Synchronous Checkpoint on Write](#synchronous-checkpoint-on-write)).
7. Closes the result and the store, ensuring committed writes are durable, and
   closes the engine (`Engine.Close`), then exits. Closing the engine stops the
   engine's background reclamation goroutine and waits for it to end, so no
   goroutine of the engine outlives the shutdown. It runs after the drain and
   after the shutdown checkpoint, and it writes nothing to the store: it touches
   neither the write-ahead log nor `snapshot/`, so it changes nothing that
   [Durability and Checkpointing in a Long-Lived Process](#durability-and-checkpointing-in-a-long-lived-process),
   rule 4, requires an idle shutdown to leave byte for byte. It is a different
   call from the transactional store's own close, which the shutdown does not
   make (same section, rule 4).

**There is one execution path, because nothing decides between two.** Groadmap
does not examine a statement to learn whether it reads or writes, so it cannot
choose an execution path from the statement. Choosing the transactional path for
every statement is the only choice that is correct for every statement: a writing
statement run on an engine constructed without a transactional store executes
against the recovered in-memory graph, commits nothing, writes nothing to the
write-ahead log, and still reports success, so the write is lost silently and the
caller has no reason to look again. The reverse cost — a statement that changes
nothing running inside a transaction and holding a write-ahead-log writer it never
uses — is paid in resources rather than in correctness, and it is the cost this
specification accepts.

Parameter binding: when query parameters are supported, the implementation binds
them through GoGraph's parameter-binding path (`RunInTxAny`, which accepts
`map[string]any`, or `cypher.BindParams` followed by `RunInTx`).

The exact Go types, function signatures, and any wrapper structs are
implementation details for `go-developer`; this specification fixes the
behaviour, not the Go API.

**Engine options.** The implementation constructs the engine with the pinned
engine's default options, and **an engine default is not changed on the strength
of an upstream release note.** The engine ships planner optimisations that can
regress a particular query shape, and it documents them; adopting a non-default
option because upstream describes a regression somewhere would be tuning by
assumption, and the note describes the engine's workload rather than Groadmap's.
Changing one is a change to this specification, decided here and stated with the
reason it is being made, before it is a change to the code.

The pinned engine's known selective-multi-label regression is the worked example,
and it is settled without reference to any figure: the regression is reachable
only through the parallel-scan tier, that tier is gated on a live node count above
a threshold of tens of thousands of nodes, and a roadmap knowledge graph of a few
hundred nodes cannot reach the gate at all. The option that would suppress it
therefore stays at its default and Groadmap keeps the intra-query parallelism the
default provides. What settles it is the gate the graph cannot reach, which is a
structural fact about this product's data, not a comparison of two timings.

### Engine Constructor by Path

**This section is the single authoritative statement of which GoGraph engine
constructor Groadmap uses on each path.** No other section of this specification,
and no other SPEC file, states it independently; every one of them refers here
instead. The table covers every Cypher engine Groadmap constructs.

| Path | Surface | GoGraph constructor | Transactional store and write-ahead-log writer |
|------|---------|---------------------|------------------------------------------------|
| Transactional | `graph serve` | `cypher.NewEngineWithStoreAndRecovery`, over a transactional store, given the whole recovery result the store open returned | Both are opened: the write-ahead-log writer over `wal`, and the transactional store over the recovered graph and that writer, built by the recovery result's handoff, which resumes the transaction sequence |

There is **one** path and **one** surface on it. `rmp graph serve` is the only
process that opens a roadmap's graph store, so it is the only process that
constructs an engine at all (see
[The Dedicated Graph Server](#the-dedicated-graph-server)).

**The construction is literally one, in `internal/graphstore`, and the server
reaches it rather than repeating it.** That package owns the graph store's whole
lifecycle — the exclusive advisory hold, the recovery open, the write-ahead-log
writer, the transactional store, the engine over them, and the checkpoint — and
the server is on this path by calling it. A second construction anywhere in the
product is a second path, whatever constructor it names.

**The single row is the whole table, and the rule it carries is checkable in
production source.** `rmp graph client` and the web graph data endpoint open no
store: they reach the graph through the Bolt client alone
([Server Resolution](#server-resolution)), and a client constructs no engine. The
requirement is therefore that **exactly one** construction exists in the whole of
production source, on one path, in one package. What the server decides around
that construction is how long the sequence is held open and when the checkpoint
runs, not what is constructed (see
[Durability and Checkpointing in a Long-Lived Process](#durability-and-checkpointing-in-a-long-lived-process)).

Groadmap constructs an engine through no other constructor. The pinned engine
also exposes `NewEngine`, `NewEngineWithOptions`, `NewEngineWithRegistry`,
`NewEngineWithStore`, `NewEngineWithStoreAndConstraints`,
`NewEngineWithStoreAndSchema`, and `NewEngineWithOpened`; Groadmap uses none of
the seven, and adopting one is a change to this table before it is a change to
the code.

**`NewEngineWithOpened` is declined for what it is bound to, not for what it
builds.** It takes the store the engine's composed open returns and applies the
constructor this table gives to that store and to that open's recovery result, so
the engine it builds is the same engine. What it cannot be given is the store this
section's lifecycle opens: the composed open performs the recovery open, the
write-ahead-log open and the transactional store's construction itself, in one
call, and adopting the constructor means adopting that open in place of the
sequence `internal/graphstore` owns. That sequence stays Groadmap's own: it builds
the transactional store through the recovery result's handoff, `Result.NewStore`,
which resumes the transaction sequence exactly as the composed open does, and it
refuses a store whose recovery was not clean, as the composed open does by
default (see [Engine Construction and Lifecycle](#engine-construction-and-lifecycle),
steps 3 and 4). Adopting the composed open is a change to the lifecycle this
specification fixes, so it is decided here first, if ever, and the constructor is
not adopted as a refactor.

**Why the one path must be the transactional one.** The server executes
caller-supplied Cypher and does not examine it, so a statement that arrives — from
`rmp graph client` or from the web page's query bar alike — may write, delete, or
change the schema (see `WEB.md § Graph Data Endpoint`). A server constructed
without a transactional store would run such a statement against its own in-memory
graph, acknowledge the commit, and lose it when the process ended. The write would
be reported as done and would not exist. Both surfaces read their answer from that
one engine, so the constructor this table fixes is what makes either surface's
answer true.

**Why the constructor takes the whole recovery result rather than the schema
alone.** The declined `NewEngineWithStoreAndSchema` re-registers the same
constraints and the same index definitions, under the same declared names, and
answers every statement identically. What it does not carry is the snapshot's
index payloads, so an engine built through it **rebuilds every index by a full
scan of the recovered graph** each time the store is opened. The constructor this
table gives loads each index from the payload the snapshot already holds, wherever
recovery certifies that safe, and falls back to the same rebuild where it does
not.

**The reason that difference matters is what a rebuild is amortised over.**
"Each time the store is opened" now means once per server, because
`rmp graph serve` is the only process that opens one, so a full-scan rebuild is
paid at startup and then spread over every statement that server answers. That is
a far better position than the one this choice was originally made in, when a
store was opened once per command and the rebuild was amortised over nothing at
all. The constructor is kept: a rebuild the operator waits for at startup is
still a cost, it grows with the graph, and nothing about the change makes the
declined constructor preferable. What the change removes is the argument's
urgency, not its direction.

**No speed-up is claimed at present scale, and none is asserted anywhere.** A
knowledge graph of a few hundred nodes — the size the project's own graph reached
while the project maintained one — occupies about a megabyte, and at that size a
full-scan rebuild is small work. It is not small because the
indexes would go unused: the engine admits a seek only for a label whose
population reaches a floor the engine owns — one floor, gating every seek plan it
has, over hash and comparison-ordered indexes alike — and several of that graph's
labels were above the floor the pinned engine applied, so a plan over a graph of
that shape can select an index. The opportunity exists; what this specification
declines to claim is a gain, because claiming one would mean publishing a
comparison of timings, and this project publishes none
(`BUILD.md § No Benchmarks and No Performance-Measurement Tests`). The
constructor is therefore chosen for what happens as a graph grows, and for the
index payloads and declared names it carries, and **not** on any assertion that
it makes a statement faster today. Should a future change be made for speed, it
is a change to this table and it is argued here first.

**The floor's value is deliberately not restated here, and no conclusion above
rests on it.** It is an engine-internal constant, set from the engine's own
tuning rather than from any property of index seeks in general, and the engine has
already lowered it by more than an order of magnitude between two releases this
project pinned in succession. Restating the number would give this specification
a fact that a dependency bump can falsify in silence: no exported symbol changes,
so a symbol diff reports nothing, and no acceptance criterion in this file names
the constant, so re-running the criteria reports nothing either. That is the
hazard [Dependency Maturity Risk](#dependency-maturity-risk) describes for the
statement surface, in a second guise. Naming the floor as an engine-owned
threshold, and claiming nothing that depends on its value, is what keeps the
paragraph true across the next bump.
[Engine Construction and Lifecycle](#engine-construction-and-lifecycle) states
the parallel-scan gate's threshold in the same shape, as an order of magnitude
rather than a constant, for the same reason.

**The recovery result handed to the constructor MUST be the one that opened this
store.** It is the result of the completed store open for this roadmap's graph
directory, in the same invocation or the same request, and it is passed whole
rather than as extracted fields — which is the reason the engine offers it in that
shape: a handoff the caller must remember to perform is one a caller eventually
forgets, and forgetting this one is silent, costing correctness nothing and
rebuilding everything. A result from any other open would describe a different
graph, and neither the engine nor the store can detect the substitution, because
the mismatch is in the caller's wiring and not on disk.

**The engine is given the schema the store open recovered, and it may not be
given less.** Opening the store returns the graph together with the index and
constraint definitions committed to it. A constructor that takes the graph alone
discards those definitions, and an engine built that way reports an empty schema
whatever the store holds: `SHOW INDEXES` answers with no rows, and `DROP INDEX`
fails as though the index had never been created. Passing the recovered schema is
not an optimisation; it is what makes the engine report the schema the store
actually holds.

**The constructor this table gives is the one the engine documents for the
recovery-then-write-ahead-log open sequence this section's lifecycle performs, and
the alternative it replaces is not merely less informative.** The engine
recommends `NewEngineWithOpened` for a store opened through its composed open, and
documents this table's constructor as the one that composed constructor applies
to the store and the recovery result. An engine opened over a store that holds
durable constraints without being given them does not report an empty constraint
set: it re-registers what it finds in the store under **synthesised** names, so a
constraint the caller created as `spec_key_uq` is reported under a name the caller
never chose and cannot use in a `DROP CONSTRAINT`. Secondary indexes are not
re-registered at all. The engine emits a warning at construction saying so and
naming a constructor that avoids it. The constructor this table gives avoids it
too, because it re-registers the recovered definitions under their declared names,
so the names Groadmap reports are the names the caller declared.

**Moving a surface off this path is a change to this table first.** It is decided
here on the same footing that
[Engine Construction and Lifecycle](#engine-construction-and-lifecycle) requires
before an engine option is changed, and it requires an answer to the question this
section settles: what runs the statements that write, and how a lost write is
prevented.

### Synchronous Checkpoint on Write

**This section fixes what a checkpoint is: the condition under which one is
owed, what the snapshot it writes MUST contain, and what a failed one means.**
`rmp graph serve` is the only process that runs one, because it is the only
process that opens the store
([Engine Constructor by Path](#engine-constructor-by-path)); when it runs one, and
how often, is stated in
[Durability and Checkpointing in a Long-Lived Process](#durability-and-checkpointing-in-a-long-lived-process),
which applies this section's condition rather than declaring a second one.

**A checkpoint is synchronous with respect to the party that requests it, not
with respect to the writers.** Two parties request one: the in-flight fold, at a
due instant of the cadence, and the shutdown sequence, after the drain. Each hands
the fold to the engine's checkpoint routine, which runs it on a goroutine of its
own, and waits until the fold has finished and returned its outcome. No fold is
requested and then left unobserved, which is why the server holds the error of
every fold it takes (see the failure policy below). What orders a fold against
everything else is fixed as follows:

- **The capture is a transaction boundary.** The fold captures the graph through
  the engine's commit serialiser, which excludes writers while the capture is
  taken, so no transaction is in the capture in part.
- **The truncation does not exclude writers, and needs not to.** Removing the
  folded prefix of the write-ahead log happens after the snapshot is durable and
  after the log's control file records the captured boundary as the point from
  which the log is retained. It removes only whole segments every record of which
  lies below that boundary, and no writer ever appends to such a segment, so it
  runs while writers commit.
- **Writing the snapshot does not exclude writers.** Between the capture and the
  truncation, while the snapshot is serialised and written, writers keep
  committing. What they append lies beyond the captured boundary, survives the
  truncation, and is left to a later fold (see
  [Durability and Checkpointing in a Long-Lived Process](#durability-and-checkpointing-in-a-long-lived-process),
  rule 10).
- **Two folds never overlap.** The in-flight fold and the shutdown fold pass
  through one gate that admits a single fold at a time, and the shutdown stops
  the in-flight fold, waiting for one in progress to finish, before it takes its
  own.

**What decides whether a checkpoint is owed is the write-ahead log, not the
statement.** Groadmap does not examine a statement to learn whether it writes, so
it cannot decide in advance. The transaction runs, and a fold is owed only when
that transaction appended to the write-ahead log. A statement that appended
nothing owes none, and neither the snapshot directory nor the log is touched on
its account (see
[What a Statement That Writes Nothing Changes on Disk](#what-a-statement-that-writes-nothing-changes-on-disk)).
Folding unconditionally would rewrite a full snapshot of the whole graph after
every statement, including one that only counted nodes, which is a cost
proportional to the graph paid for no change at all.

Sequence and durability boundary:

1. The transaction commit is and remains the durability boundary. Once the write
   transaction has committed durably, the user's change is persisted in the
   write-ahead log and is guaranteed to survive recovery, independent of whether
   the checkpoint that follows succeeds.
2. When a fold is owed, the server writes a full snapshot of the committed graph
   state as of one transaction boundary, at the moments
   [Durability and Checkpointing in a Long-Lived Process](#durability-and-checkpointing-in-a-long-lived-process)
   fixes: at a due instant of its cadence while it runs, and at shutdown before
   it closes the store. The snapshot MUST be
   self-sufficient: it carries the node-identifier-to-key mapping needed to
   interpret the graph on its own, it captures the set of deleted (tombstoned)
   nodes, and it captures the **registered schema** — the definitions of every
   index and every constraint the graph carries — so that the snapshot plus any
   write-ahead-log tail is enough to reconstruct the graph and truncating the log
   loses no committed data. Because the deletion tombstone set is part of the
   snapshot, a node deleted by a write stays deleted after the log is truncated
   and the store is reopened; it does not reappear on recovery. Because the schema
   definitions are part of the snapshot, an index or a constraint created by a
   write is still registered after the log is truncated and the store is reopened;
   it does not vanish.

   **The schema clause of this requirement is load-bearing and MUST NOT be read as
   a restatement.** An index or constraint definition is committed data that lives
   in the write-ahead log until a snapshot carries it. A snapshot that omits it,
   followed by the truncation in step 3, destroys it: the next invocation opens a
   graph whose schema is empty, `SHOW INDEXES` reports nothing, a `DROP` of the
   object fails as though it had never existed, and — the worst of the three — a
   `UNIQUE` constraint stops being enforced while the data it was declared to
   protect is still there. One checkpoint is enough to do this, and a server takes
   one at shutdown whenever the log has grown. A snapshot that carries the graph but not
   its schema is therefore not self-sufficient in the sense this requirement uses,
   and the implementation MUST write the schema-carrying form (see
   [Schema Management](#schema-management)).

   **The schema the snapshot carries is the one the engine holds registered at
   the moment of the checkpoint**, obtained from the engine that executes the
   server's statements. It MUST NOT be a set Groadmap accumulates, remembers, or
   reconstructs on its own: the engine is the only party that knows what is
   registered after a statement has run, and a second record kept beside it would
   be a copy free to disagree with it. The checkpoint therefore runs with access
   to that engine, which is a consequence of this requirement rather than an
   independent design choice.
3. After the self-sufficient snapshot is durable, the write-ahead log is
   truncated. Truncation bounds the log's growth: without it the log grows with
   every write for the life of the graph (see [Concurrency and Recovery](#concurrency-and-recovery)).

   **Truncation discards the folded prefix in whole segments, and that is all it
   means.** The log is a sequence of segment files, and every record in it carries
   a logical position that only grows: a fold does not reset positions, and
   discarding a prefix does not move them. The fold records in the log's control
   file the position up to which its snapshot covers the log, and then removes
   every segment all of whose records lie below that position. A segment that also
   holds a record at or beyond it is kept whole, as is the segment currently being
   written. Recovery replays only the records at or beyond the recorded position,
   so a retained record the snapshot already covers costs nothing at the next open.
   The consequence a reader of the directory sees is that the log on disk does not
   shrink after every fold: a log shorter than one segment is not shortened at all,
   and the bound truncation keeps is the unfolded records plus at most the part of
   one segment that precedes them. The segment size is the engine's and is not
   restated here.

Failure policy:

1. **A checkpoint is never part of a statement's result.** The server folds at a
   due instant of its cadence or at shutdown, never inside the statement whose
   commit made the fold owed, and every write it folds was acknowledged when its
   transaction committed durably. A checkpoint failure therefore fails no write:
   the client that sent the write has already received its normal success result
   (the `RETURN`-mirroring shape or `{"ok": true}`) and exit code 0, and nothing
   the fold does afterwards changes either.
2. A failed checkpoint is a degraded-but-correct state: the write-ahead log is
   intact, so recovery still restores the committed state, and the next
   successful checkpoint reconciles the snapshot. The server goes on serving, and
   a failed in-flight fold leaves the log grown, so the next due instant attempts
   the fold again. **One cause of checkpoint failure does not reconcile, and is a
   condition of its own**: a field the snapshot format cannot carry is committed
   graph state, so every later checkpoint refuses for the same reason until that
   field is removed (see [Field Length Limits](#field-length-limits), rules 6 to
   9).
3. The checkpoint failure is surfaced on the server's own stderr, as a record of
   the kind [Server Diagnostics on Stderr](#server-diagnostics-on-stderr)
   governs. No client is told: no statement is waiting on the fold, and the
   condition is the operator's to act on. A shutdown checkpoint that fails is
   reported the same way, and the server still exits with the code
   [Server Shutdown and the Drain](#server-shutdown-and-the-drain) fixes for a
   graceful stop.
4. A failure that occurs **before or during** the commit (the transaction does
   not commit durably) is a normal write failure, not a checkpoint failure: the
   write did not succeed, it makes no fold owed, and the caller fails with
   `utils.ErrGraphEngine` (exit code 1) per
   [Error Handling and Exit Codes](#error-handling-and-exit-codes).

Performance trade-off: a full snapshot makes each fold cost proportional to the
live graph size (the snapshot rewrites the committed state), in exchange for a
write-ahead log that stays bounded and a recovery cost proportional to the live
graph size rather than to the full write history. That cost is what makes the
server fold on a cadence rather than after every committed write, which is the
division
[Durability and Checkpointing in a Long-Lived Process](#durability-and-checkpointing-in-a-long-lived-process)
fixes. The trade-off is recorded in
`IMPLEMENTATION.md § Graph Store Concurrency`.

The exact GoGraph snapshot and truncation calls, and any wrapper structs, are
implementation details for `go-developer`; this specification fixes the
behaviour, not the Go API.

## Persistence Layout

Each roadmap's knowledge graph is stored in a dedicated subdirectory of that
roadmap's home directory:

```
~/.roadmaps/<name>/
├── project.db            # SQLite database (tasks, sprints, audit)
├── project.db-wal        # SQLite sidecar (when present)
├── project.db-shm        # SQLite sidecar (when present)
├── graph.sock            # Graph server socket, mode 0600 (present only while a server runs)
├── graph-backup-YYYYMMDDTHHMMSSZ/  # Copy of graph/ before a format migration; removed once the migration succeeds
└── graph/                # Knowledge graph store (GoGraph)
    ├── write.lock        # Groadmap's store access lock (see Concurrency and Recovery)
    ├── wal.control       # Write-ahead-log control file: store identity, retained-from position (GoGraph-owned)
    ├── wal.d/            # Write-ahead-log segments (GoGraph-owned)
    ├── wal               # One-record seal stub that makes an engine predating the segmented log refuse the directory; a sealed log still holding history only after an interrupted conversion, which the next open completes (GoGraph-owned)
    └── snapshot/         # On-disk snapshot, present after the first write
        ├── manifest.json   # Snapshot manifest (GoGraph-owned)
        ├── tombstones.bin  # Deleted-node tombstone set (present only when the graph has tombstoned nodes; GoGraph-owned)
        ├── constraints.bin # Declared constraint definitions (present only when the graph carries declared schema; GoGraph-owned)
        ├── indexdefs.bin   # Declared index definitions (present only when the graph carries declared schema; GoGraph-owned)
        └── ...             # Snapshot data files (GoGraph-owned)
```

Rules:

1. The graph store is a **directory**, not a single file, because GoGraph
   persists through an on-disk snapshot plus a write-ahead log. The directory is
   `~/.roadmaps/<name>/graph/`.
2. **The graph directory is created by `rmp graph serve`, and by nothing else.**
   A server started for a roadmap that has no graph yet creates the directory,
   with mode `0700`, and opens an empty store in it (see
   [Server Startup](#server-startup), step 1). `rmp graph client` and the web
   graph data endpoint never create it, because neither opens a store at all (see
   [Server Resolution](#server-resolution) and `WEB.md § Security and
   Constraints`, rule 4). A read run against a roadmap whose graph has just been
   created returns an empty result; it is not an error.
3. The `snapshot/` subdirectory (including its `manifest.json`) is produced by the
   synchronous checkpoint that follows a transaction that wrote (see
   [Synchronous Checkpoint on Write](#synchronous-checkpoint-on-write)). It is
   expected to be present after the first statement that changed the graph. A
   graph against which no statement has ever written has no `snapshot/`
   subdirectory and holds a write-ahead log in which recovery finds no
   transaction, because the snapshot is produced by the checkpoint and the
   checkpoint has never run. Such a directory holds `write.lock`, and it holds that
   only once a statement has actually opened the store.
4. **The graph directory and every directory below it have mode `0700`, and
   every file below it has mode `0600`, from the instant each is created.** The
   graph directory is `0700`, consistent with the roadmap home directory and the
   data directory (see `ARCHITECTURE.md § Directory Structure`), and the rule
   reaches every entry below it at any depth: `write.lock`, every entry the engine
   creates — the write-ahead log's segment directory, its segments, the
   single-file log or its stub, the control file, the engine's own lock file,
   `snapshot/` and everything in it — and every directory a checkpoint creates,
   fills, renames or removes while it runs, the staging directory it writes a
   snapshot into before renaming it to `snapshot/` among them. This rule is the
   canonical statement of the modes of the graph store;
   `ARCHITECTURE.md § Open-Time Permission Enforcement` is canonical for the
   roadmap database and does not govern `graph/`.

   **Why Groadmap enforces the modes and not the engine.** The engine chooses the
   mode of every entry it creates. It creates its files owner-only, but it creates
   some of its directories — the snapshot directory, the staging directory a
   checkpoint publishes as `snapshot/`, and the index directory inside a snapshot
   — at permission bits that only the process umask narrows, so under a common
   umask they are readable and traversable by the user's group. The two outer
   fences, the graph directory and the roadmap home, both `0700`, keep every
   other account out of such a directory whatever its own mode is; the modes of
   this rule are the fence that still holds where an outer one has been lost, as
   the `0600` on `project.db` is for the roadmap database. Groadmap adapts to the
   engine's choice rather than depending on a change to it.

   **The modes hold at creation, through the server's umask.** On a platform with
   POSIX file modes, `rmp graph serve` sets its process umask to `0077` before it
   creates anything ([Server Startup](#server-startup), step 1) and keeps it for
   the life of the process. Every mode the engine asks for is then narrowed by the
   kernel in the same system call that creates the entry, so a directory below
   `graph/` is `0700` or narrower, and a file `0600` or narrower, from its first
   instant, with no interval in which it is wider. The umask is the mechanism
   because it is the only one that covers an entry the engine creates between two
   checkpoints, or inside a checkpoint before it publishes, as fully as one
   present when the server starts: a new write-ahead-log segment, a checkpoint's
   staging directory and the files written into it, the `snapshot/` it becomes,
   and every entry the conversion of
   [Graph Store Format Migration](#graph-store-format-migration) creates. A pass
   that changed modes after the store is opened and after each checkpoint does
   **not** meet this rule: it leaves every entry the engine creates at the
   engine's mode from its creation until the pass reaches it, and a checkpoint
   creates and fills its staging directory before it publishes it.

   **The umask is process-wide, and that is acceptable for this process.** It
   narrows everything `rmp graph serve` creates, not only the engine's entries,
   and every one of those is owner-only by its own rule: the graph directory and
   `write.lock` (this rule), the socket and the staging directory it is bound in
   ([Socket Path and Permissions](#socket-path-and-permissions), rules 3 and 8),
   and a format-migration backup
   ([Graph Store Format Migration](#graph-store-format-migration), rule 4). The
   server writes no other file; its diagnostics go to stderr. The umask therefore
   narrows nothing the server is required to create at a wider mode, and it
   replaces none of those rules: each of them still sets its own mode explicitly,
   so each holds under any umask the server is started with. An entry that a
   later rule requires the server to create at a mode wider than owner-only
   contradicts this rule, which must be changed first.

   **An entry that is already wider is repaired before the store is opened.** The
   umask governs only what the server creates. A store can carry a wider entry
   that it did not create — one written by a build of `rmp` that predates this
   rule, by an engine before a format conversion, or restored by hand from a
   backup or an archive — and the engine replaces such an entry, if at all, only
   when a later checkpoint rewrites it. Therefore, on a platform with POSIX file
   modes, `rmp graph serve` walks `graph/`, the directory itself included, after
   it holds the store's exclusive lock and before the backup and the open
   ([Server Startup](#server-startup), step 6), and brings every directory to
   `0700` and every regular file to `0600`:
   - it reads each entry's mode first, and changes nothing on an entry already at
     its mode;
   - it never follows a symbolic link, and it changes the mode of no entry that
     is neither a directory nor a regular file; such an entry does not fail this
     walk, and what it means to the backup and to the open is decided where those
     are specified;
   - it reads the mode again after a change, and an entry whose mode it cannot
     change, or that is still not at its mode after the change, fails the start
     before the backup and the open, as a store that cannot be opened:
     `utils.ErrGraphStore`, exit code 1, with the open-or-recovery line of
     `COMMANDS.md § Serve Error Cases`. A store whose entries cannot be made
     private is not served.

   The walk runs while the lock is held and before the engine opens the store, so
   no other process creates, renames or removes an entry of `graph/` while it
   runs.

   **On Windows neither mechanism applies.** Windows has no process umask, and a
   file's mode there toggles only its read-only attribute and grants and refuses
   no account anything. Access to the graph store on Windows is governed by the
   access-control list its entries inherit from the roadmap home directory, as it
   is for the socket ([Socket Path and Permissions](#socket-path-and-permissions),
   rule 3).
5. The internal file names and on-disk format inside `graph/`, including the
   layout and contents of `snapshot/` and `wal.d/` and the format of `wal`,
   `wal.control`, `manifest.json`, `tombstones.bin`, `constraints.bin`, and
   `indexdefs.bin`, are owned by GoGraph and are not specified here. The one exception is `write.lock`, which GoGraph
   knows nothing about: Groadmap creates and maintains it, and it is specified in
   [Concurrency and Recovery](#concurrency-and-recovery). Its contents are never
   read or written; only the advisory lock on it carries meaning.

   Three of the snapshot's components are **optional**, and each is emitted only
   when the graph has something for it to hold: `tombstones.bin` when the graph
   has tombstoned (deleted) nodes, `constraints.bin` when constraints are
   declared over it, and `indexdefs.bin` when indexes are. A graph that has never
   had a node deleted, and one over which no schema has ever been declared, need
   contain none of them.

   The last two are named here rather than left to the diagram's ellipsis because
   they are what makes a guarantee stated elsewhere true. They carry the declared
   schema across the write-ahead-log truncation that follows every checkpoint, and
   so they are the on-disk form of the requirement in
   [Synchronous Checkpoint on Write](#synchronous-checkpoint-on-write) that a
   snapshot be self-sufficient, and of the criterion that a schema change survives
   a reopen. A snapshot written without them, over a graph that carries schema,
   loses that schema the moment the log is truncated.

   **Their arrival is not a format change, and no migration is implied.** Both
   entries are additive: they are appended to the manifest's file list without
   changing the manifest version, exactly as `tombstones.bin` was. A store written
   before either existed is read unchanged, and a reader that predates one of them
   ignores the unrecognised file name rather than failing. Nothing about them
   affects [Dependency Maturity Risk](#dependency-maturity-risk), risk 2, which
   concerns a format change that a newer engine does not read.

   Apart from `write.lock`, Groadmap treats the directory as an opaque store
   managed through the engine. The diagram above names an entry only to document
   that it is expected to appear, and never to specify its internal format; it is
   not an exhaustive listing of what the engine may place there, and an entry it
   does not name is not thereby forbidden.
6. Removing a roadmap (`rmp roadmap remove <name>`) deletes the entire roadmap
   home directory recursively, which includes `graph/`. No separate graph-removal
   command is required (see `COMMANDS.md § Remove Roadmap`). The removal is
   refused, and deletes nothing, while a graph server holds the store's lock
   (see [Concurrency and Recovery](#concurrency-and-recovery)).
7. The roadmap home directory layout, including the graph subdirectory, is
   described in `ARCHITECTURE.md § Directory Structure`. This file is the
   canonical source for the `graph/` subdirectory.
8. **`graph.sock` is the graph server's socket, and it is not part of the
   store.** It lives in the roadmap home directory rather than inside `graph/`,
   because `graph/` is GoGraph's directory and `write.lock` is the one entry in it
   Groadmap owns. It carries no data: it is a rendezvous point, it exists only
   while a server is running or has been killed without removing it, and deleting
   it while no server is running loses nothing.
   [Socket Path and Permissions](#socket-path-and-permissions) is canonical for
   its path, its mode, and what a leftover one means. A roadmap that has never
   been served has no such entry, and a roadmap served on a non-default path has
   it wherever `--socket` put it.
9. **A `graph-backup-YYYYMMDDTHHMMSSZ/` directory is a copy of `graph/` taken
   before a format migration, and it is not part of the store.** It lives in the
   roadmap home beside `graph/`, is written by `rmp graph serve` only, and is
   removed by the same start once the conversion it protects has succeeded. One
   remains only where a conversion or an open failed, or where its removal failed
   or never ran; such a backup is never read, changed or removed by any later `rmp`
   command, and a roadmap home may hold several. A directory of the same name
   carrying the suffix `.partial` is an incomplete copy, or a backup whose removal
   did not finish, and is never a backup.
   [Graph Store Format Migration](#graph-store-format-migration) is canonical for
   both.

## Graph Store Format Migration

The pinned engine reads and writes one on-disk format, and it converts a store
written in an **earlier format** one way, the first time it opens that store
([Dependency Maturity Risk](#dependency-maturity-risk), risk 2). Two earlier
formats are converted: the **single-file** write-ahead-log format, which the
engine converts to the segmented log, and the **earlier relationship-property
format**, in which each relationship property was held in two places, which the
engine converts to one. A store in the single-file format is in both, and one
open converts it from both. A build of `rmp` pinned to an engine that predates the
format a store was converted to refuses the converted store. Groadmap converts
nothing itself. What it adds is a backup: before the engine first opens a store
in an earlier format, `rmp graph serve` copies the store beside it, so that the
store as it was before the conversion remains available to such a build.

**The policy is automatic migration with a prior backup.** There is no prompt, no
flag and no way to decline: a server that finds a store in an earlier format
backs it up, lets the engine convert it, and removes the backup once the
conversion has succeeded (rule 9). The backup protects the conversion, not the
choice of engine: while one exists, because a conversion failed, the store can be
restored by hand for an earlier engine (rule 12); once a conversion has
succeeded, there is no way back to an engine that reads the earlier format.

Rules:

1. **`rmp graph serve` takes the backup, at one point of its startup.** It is the
   only process that opens a store, so it is the only one that can meet a store
   before its conversion. The backup is taken in step 6 of
   [Server Startup](#server-startup): after the exclusive lock of step 2, after
   the socket is bound, and before the store is opened — that is, before the
   engine reads, repairs or converts anything inside `graph/`. A start that finds
   the store in an earlier format takes exactly one backup, and a start that
   does not takes none.
2. **What counts as an earlier format.** The detection uses only the engine's own
   read-only inspection of the write-ahead log and the engine's own reading of the
   snapshot manifest; Groadmap parses no file of the store itself, and neither
   reading changes anything on disk. A store is in an earlier format when it is in
   either of the following:
   - **The single-file format**, when both of the following hold:
     - its write-ahead log has **no control file**, as the inspection reports it;
       and
     - `graph/` holds the single-file log `wal`, or a snapshot directory —
       `snapshot/`, or `snapshot.bak/`, the form an interrupted checkpoint leaves.
   - **The earlier relationship-property format**, when its write-ahead log has a
     control file and either of the following holds:
     - its snapshot manifest declares a version older than the one the pinned
       engine writes, the manifest read being the one recovery loads:
       `snapshot/manifest.json`, or `snapshot.bak/manifest.json` when the first
       does not exist; or
     - it has no manifest in either place, and its control file declares the
       version the engine gives to history written in the earlier
       relationship-property format.

   A directory whose log has a control file and that is in neither format has
   already been converted and is opened without a backup. That includes a store
   whose manifest is current but whose control file still declares the earlier
   version: a conversion interrupted after it published its snapshot, which an
   earlier engine already refuses because of that snapshot, and which the open
   completes. A directory that meets the first condition of the single-file format
   and not the second holds no store yet — a graph directory created at step 1 of
   [Server Startup](#server-startup) and never opened — and is opened without a
   backup: the engine creates the segmented log in it directly. An inspection that
   fails, because the directory holds segments without a control file or a
   control file the engine reports as damaged, and a manifest the engine's reading
   refuses, take no backup and fail the start as a store that cannot be opened
   (`utils.ErrGraphStore`, exit code 1, the open-or-recovery line of
   `COMMANDS.md § Serve Error Cases`), since the open would refuse the same
   directory. A single-file log that holds no record is still the single-file
   format: the conversion replaces it, and the earlier engine then refuses the
   directory although nothing was ever written to it.
3. **The backup's location and name.** The backup is the directory
   `~/.roadmaps/<name>/graph-backup-<T>/`, beside `graph/` in the roadmap home,
   where `<T>` is the UTC instant at which the backup starts, to the second, in
   the ISO 8601 basic format `YYYYMMDDTHHMMSSZ` — for example
   `graph-backup-20261012T153000Z`. The basic format is used rather than the
   extended one that `DATA_FORMATS.md § Dates - ISO 8601 with UTC` fixes for data,
   because a colon is not a portable character in a file name; the instant it
   names is still UTC and still ISO 8601. The roadmap home is the location
   because it is on the same file system as the store, so the final rename of
   rule 5 is atomic; because it is inside the `0700` fence the roadmap home
   already is (`ARCHITECTURE.md § Directory Structure`); because `rmp roadmap
   remove` removes it with the roadmap; and because `graph/` itself is the
   engine's directory, in which Groadmap places nothing but `write.lock`.
4. **What the backup holds, and at which modes.** The backup is a copy of every
   entry of `graph/`, recursively and byte for byte, under the same relative path,
   except `write.lock`: that file carries no content, this server holds its lock,
   and a restored store does not need it (rule 12). Every directory of the backup,
   the backup itself included, is created with mode `0700`, and every file with
   mode `0600`, whatever mode the entry it copies carries; the engine chooses the
   modes of the entries it creates, some of its directories are wider than `0700`
   under a common umask, and a copy sets its own modes rather than inherit any
   ([Persistence Layout](#persistence-layout), rule 4). Only regular files and directories are copied. An entry of any
   other type — a symbolic link, a socket, a device, a named pipe — fails the
   backup (rule 7): a link is never followed and never copied, so the backup can
   neither read nor reproduce anything outside `graph/`.
5. **The backup is complete or it does not exist under its name.** The copy is
   assembled in a staging directory, `graph-backup-<T>.partial/`, beside the final
   name. Each file is written and then synchronised to disk; each directory is
   synchronised once its entries are in place; the staging directory is then
   renamed to `graph-backup-<T>/`, and the roadmap home is synchronised so that the
   rename itself is durable. Only once that synchronisation has returned does the
   server open the store. A directory carrying a backup's final name is therefore
   always a complete copy of the store as it was before the conversion, and a crash
   at any point of the copy leaves at most a `.partial` directory and an
   unconverted store, which the next start backs up afresh.
6. **An earlier backup is never overwritten, never reused, and never removed by
   a later start.** The staging directory is created exclusively: when an entry
   of any type already exists at the staging name or at the final name, the
   backup fails (rule 7) and nothing at either name is touched. A backup taken by
   an earlier start, under another instant, is left exactly as it is and is not
   consulted: every start that finds the store in an earlier format takes a
   new one. That is what gives a store restored from a backup, and written to
   again by an earlier engine, a backup of its newer state before it is converted
   a second time. The one backup `rmp` ever removes is the one the same start
   took, under rule 9; a backup left by an earlier start — one whose conversion
   or open failed, or one whose start ended before it could remove it — and a
   `.partial` directory left by an interrupted start are neither read, reused
   nor removed by any later one, and removing them is the operator's decision.
7. **A backup that fails leaves the store unconverted, and the server does not
   start.** Whatever fails — an existing entry at either name, an entry of a type
   rule 4 does not copy, a read of the store, a write, a synchronisation or the
   rename — the store is not opened and the engine converts nothing, so every
   entry of `graph/` but `write.lock`, which step 2 may have created, is byte for
   byte what the server found. The server removes the staging directory it
   created, as far as it can; a staging directory it could not remove is left as
   rule 6 describes. It then closes the listener it bound, releases the lock and
   exits with `utils.ErrGraphStore`, exit code 1, writing the backup line
   `COMMANDS.md § Serve Error Cases` publishes; a caller connected to the bound
   socket in the meantime sees its connection dropped, as it does when the store
   open fails (see [Server Startup](#server-startup)). The sentinel is the store's
   because the failure is the store's: the server declined to open it.
8. **The backup runs inside the store's exclusive hold.** The lock of step 2 of
   [Server Startup](#server-startup) is held from before the backup starts until
   the server stops, so no other server can open, recover or convert the store
   while it is being copied or while its backup is being removed, and
   `rmp roadmap remove` is refused for the whole of both, because it takes that
   lock without waiting ([Concurrency and Recovery](#concurrency-and-recovery)).
   The copy is therefore of a directory nothing else is changing. The backup takes
   and releases no lock of its own.
9. **A backup whose conversion succeeded is removed by the start that took it.**
   The conversion has succeeded when both of the following hold, in this order:
   the store open of step 6 of [Server Startup](#server-startup) — recovery,
   which converts a store in an earlier format that holds history, the
   write-ahead-log open, which converts a single-file store that holds none, and
   the engine's construction — has returned without an error; and the readings of
   rule 2, made again after that open, find the store in neither earlier format. Only
   then, and still inside step 6, before the socket is announced, does the server
   remove the backup it took in this start, and no other: it first renames
   `graph-backup-<T>/` to `graph-backup-<T>.partial/`, so that no moment of the
   removal leaves an incomplete copy under a backup's final name, and then removes
   that directory and everything in it, and synchronises the roadmap home.
   - **The removal is reported.** A removal that completes writes one structured
     record at level `INFO` naming the absolute path of the backup removed.
   - **A removal that fails does not fail the server.** The store is open,
     converted and correct whether or not its backup is gone, so a failure of the
     rename or of the removal writes one structured record at level `WARN` naming
     the absolute path that remains — the final name when the rename failed, the
     `.partial` name when the removal failed after it — and the server goes on to
     step 7 and serves. What remains is left as rule 6 describes, and no later
     start removes it. This is the same division
     [Synchronous Checkpoint on Write](#synchronous-checkpoint-on-write)'s failure
     policy draws for a checkpoint: a failure that leaves everything acknowledged
     intact is a diagnostic for the operator, not an end to the process.
   - **When the conversion does not succeed, the backup is kept, and its path is
     reported.** A store open that fails after the backup was taken, and an open
     after which the store is still in an earlier format, both end the start as a store
     that cannot be opened (`utils.ErrGraphStore`, exit code 1, the
     open-or-recovery line of `COMMANDS.md § Serve Error Cases`, or the
     not-clean-recovery line when the recovery returned no error and reported
     itself not clean, as [Concurrency and Recovery](#concurrency-and-recovery)
     requires). Before that line,
     the server writes one structured record at level `WARN` naming the absolute
     path of the backup it kept and stating that the store may already have been
     partly converted by the engine. The backup is the store as it was before the
     engine touched it, and rule 11 is the way back to it.
   - **A process that ends between the conversion and the removal** — killed
     outright, or stopped before step 6 completes — leaves the backup in place
     under its final name. The next start finds the store converted, takes no
     backup and removes none, so that backup stays until the operator removes it.
10. **The operator is told where each backup is and what became of it.** When a
    backup completes, the server writes one structured record at level `INFO`
    naming the backup directory's absolute path, of the kind
    [Server Diagnostics on Stderr](#server-diagnostics-on-stderr), rule 1,
    governs; together with the record of rule 9 that reports its removal, its
    retention after a failed conversion, or a removal that failed, it is queued
    before the socket announcement and so reaches stderr before the announcement
    reaches stdout, or before the error line of a start that fails. A start that
    takes no backup writes none of these records. What each record must convey is
    fixed here; its wording is not.
11. **The conversion is the engine's, and it is complete when the open returns.**
    Once the backup is durable, the store is opened as on every start, and the
    engine converts it during the open. A store in an earlier format that holds
    history — a single-file log that holds a record, or any store in the earlier
    relationship-property format — is converted by recovery, before recovery
    returns and only when recovery is clean: the earlier history is replayed and
    folded into a snapshot written in the manifest version the pinned engine
    writes; a single-file log gains the control file and the first segment, and is
    sealed and then replaced by its one-record stub; the folded part of the log is
    reclaimed; and the control file is rewritten at the version the pinned engine
    writes. For a single-file store opened from a snapshot that stands alone,
    recovery also records beside the log that the log's history requires that
    snapshot. A single-file store whose log holds no record and that has no
    snapshot holds no history; it is converted when the write-ahead log is opened
    for writing, which writes the control file and the first segment and replaces
    `wal` with the stub. Either way, no history written in an earlier format
    remains unfolded once the open has returned: the snapshot the conversion wrote
    is the snapshot the store is opened from, so the conversion leaves no fold
    owed, and a server that then receives no write writes nothing
    ([Durability and Checkpointing in a Long-Lived Process](#durability-and-checkpointing-in-a-long-lived-process),
    rules 4 and 10). A recovery that is not clean converts nothing, and the store
    is refused with its log left byte for byte as the server found it
    ([Concurrency and Recovery](#concurrency-and-recovery)).

    **The engine's own record of the conversion is forwarded, and it decides
    nothing.** Every conversion recovery performs of a store in the earlier
    relationship-property format — a single-file store whose log holds a record
    included — makes the engine emit exactly one structured record during the
    open, once the control file has been rewritten at the version the pinned
    engine writes, whether the store had a snapshot or not. Completing a
    conversion interrupted after it published its snapshot, which rule 2 opens
    without a backup, also emits exactly one record, stating that the conversion
    was completed. A single-file store converted when the write-ahead log is
    opened for writing, which holds no history, and a recovery that is not clean,
    which converts nothing, emit none. The record is at level `INFO`, or at level
    `WARN` when the engine counted relationship pairs whose converted state may
    differ from what the earlier engine's Cypher read. The record is emitted
    through the default logger of the process, which `rmp graph serve` routes to
    its own stderr handler, and the server forwards it whenever the engine emits
    it. That record is one of the server's structured records
    ([Server Diagnostics on Stderr](#server-diagnostics-on-stderr), rule 1): the
    server writes it to stderr with the engine's level, message and attributes
    unchanged, and, being emitted during step 6 of
    [Server Startup](#server-startup), it is queued and so reaches stderr before
    the socket announcement reaches stdout. Its level changes nothing else: a
    `WARN` record neither fails the start nor keeps the backup, which rule 9
    removes as after any conversion that succeeded, and the server serves the
    store. Groadmap does not interpret the record; its wording and attributes are
    the engine's and are not fixed here.

    **An earlier engine refuses the converted store, and its message misleads.**
    From the conversion on, `rmp graph serve` built against an engine that
    predates the format the store was converted to fails to open the directory,
    with the open-or-recovery line of `COMMANDS.md § Serve Error Cases` and exit
    code 1, even when no statement has been run against the store since. The
    detail that line carries is the earlier engine's, and it names neither the
    format nor the conversion: over a store converted from the earlier
    relationship-property format, an engine that predates that conversion reports
    `wal: control file is corrupt`, although nothing in the store is damaged.
    The fifth change of risk 2 produces a refusal of the same kind without a
    conversion: once the pinned engine has folded a write into a store, an engine
    that predates that change refuses the directory with the open-or-recovery
    line and exit code 1, and the detail it carries is
    `recovery: snapshot open: snapshot: directory corrupted: snapshot: edgehandles.bin corrupted: unsupported version 5`,
    although nothing in the store is damaged; a store the pinned engine has only
    opened and read, without a write and its fold, is still opened by that
    engine. Groadmap cannot change what an earlier build reports.
    That detail, from an earlier build over a store that a later build has served,
    means a store written in a later format, not a damaged one; the store is
    intact for the build that wrote it, and rule 12 states what way back remains.
12. **There is a way back to an earlier engine only while a backup exists, and
    after a successful conversion there is none.** A conversion that succeeded
    removes its backup (rule 9), so a converted store cannot be returned to an
    engine that reads the earlier format: no `rmp` command restores or re-creates
    an earlier format, and the converted store is the only copy.
    A store whose snapshot component the pinned engine has rewritten in a later
    format version at a fold — the fifth change of risk 2 — has no way back
    either, and never had a backup: no conversion took place, the readings of
    rule 2 find the store in neither earlier format, and so no backup is taken
    before the fold that rewrites the component. From that fold on, an engine
    that predates the change refuses the store (rule 11), and no `rmp` command
    rewrites the component in its earlier version.
    A backup exists after a conversion or open that failed (rule 9), and after a
    removal that failed or a process that ended before the removal; while one
    does, and only then, the operator can restore it by hand: stop every
    `rmp graph serve` for that roadmap; move `graph/` aside or delete it; rename the
    chosen `graph-backup-<T>/` to `graph/`; and run a build of `rmp` pinned to an
    engine that reads the format the backup holds. Every write the converted store
    accepted after the backup was taken is lost by the restore. The restored
    directory has no `write.lock`, which the next server creates. A later start of
    a build pinned to an engine that converts that format finds the restored store
    in an earlier format again, and takes a new backup before the engine converts
    it again (rule 6).
13. **A backup costs a copy's worth of disk while it exists.** A backup is as
    large as the store it copies. The one a successful conversion leaves is
    removed by that start; any other is removed with the roadmap by
    `rmp roadmap remove`, and otherwise only by the operator.

## Multi-Layer Modelling Conventions

The graph "will always tend to be a multi-layer graph": the project is captured
across several conceptual layers (for example, specification, code, and
decisions), with relationships within and across layers. GoGraph's labelled
property graph expresses layers through **node and edge labels** and **typed
properties**, not through separate stores.

This section provides **conventions and recommendations only**. Groadmap does
not enforce a schema, does not reject queries that ignore these conventions, and
does not create any nodes or labels on the agent's behalf. The agent is free to
model the graph however it chooses.

Recommended conventions:

1. **Layer as a label.** Tag each node with a label that names its layer, such
   as `Spec`, `Code`, `Decision`, `Dependency`, or `Requirement`. A node may
   carry more than one label.
2. **Identity as a property.** Give each node a stable, human-meaningful
   identifier property (for example, `key` or `name`) so the agent can `MERGE`
   on it without creating duplicates.
3. **Cross-layer relationships as typed edges.** Use edge types that read as
   verbs, such as `IMPLEMENTS`, `DEPENDS_ON`, `DECIDED_BY`, `REFERENCES`, or
   `SUPERSEDES`, to connect nodes within and across layers.
4. **Properties for attributes.** Store attributes (titles, statuses, file
   paths, timestamps) as node or edge properties using the value types GoGraph
   supports (see `DATA_FORMATS.md § Graph Query Result`).

Example layers and relationships (illustrative, not mandatory):

- A `Spec` node `MERGE`d on `key: "user-authentication"` linked by `IMPLEMENTED_BY`
  to a `Code` node `MERGE`d on `path: "internal/auth/jwt.go"`.
- A `Decision` node recording why JWT was chosen, linked by `MOTIVATES` to the
  `Spec` node and by `SUPERSEDES` to an earlier `Decision`.
- A `Dependency` node for an external library linked by `REQUIRED_BY` to the
  `Code` node that imports it.

### Node Key Uniqueness

Convention 2 above recommends giving each node a stable identifier property. A
knowledge graph built with the `graph` command that follows it names that property
`key`. This subsection is canonical for what the uniqueness of that property
means, for which comparison decides that two keys are the same, and for who is
responsible for holding the property true.

**The invariant.** Within one knowledge graph, no two nodes carry the same `key`,
so that `MATCH (n {key:'...'})` written without a label binds at most one node.
Two keys are **the same key** when their **Unicode Normalization Form C** forms
are equal — NFC, the canonical composition of the full canonical decomposition, as
UAX #15 defines it. The comparison is defined on string values, which is what the
identifier convention gives `key`.

**Groadmap does not enforce this invariant. It is a convention the caller
honours.** No `rmp` command rejects, rewrites, deduplicates, or reports a second
node carrying a key that is already in use — neither under the NFC comparison
above nor under byte equality. Three properties of the product produce that
outcome together, and every one of them would have to change for enforcement to
exist:

1. **Groadmap places no uniqueness constraint on a graph, and one placed by the
   caller would not enforce this invariant anyway.** Groadmap emits no constraint
   DDL of its own on any code path, so no `rmp` command puts a constraint on a
   graph as a side effect of anything else it does. A caller may declare one
   deliberately, because `graph client` runs `CREATE CONSTRAINT` like any other
   statement (see
   [Schema Management](#schema-management)); that is the caller's own instrument,
   which Groadmap neither issues, requires, nor assumes. It would not make this
   convention enforced, because the two judge sameness differently: this section's
   invariant is judged on the **NFC** form, while the engine's `UNIQUE`
   enforcement compares a string property's **raw bytes**, with no normalisation
   of any kind. A `UNIQUE` constraint on `key` therefore refuses a byte-identical
   repetition and admits the very pair this convention calls a violation — a
   precomposed key beside its decomposed twin. Declaring one narrows the gap; it
   does not close it, and the audit below remains the way a violation is found.
2. **A node's identity in the store is not its `key`.** GoGraph identifies a node
   by an internal `uint64`, which `DATA_FORMATS.md § Graph Query Result` describes
   as ephemeral and explicitly not a stable business key. Two nodes carrying the
   same `key` are two identities to the store, and nothing in the engine relates
   one to the other.
3. **Keys are compared only inside the caller's own Cypher.** A pattern such as
   `MATCH (n:Spec {key:'...'})` compares the literal against the stored value as
   strings, byte for byte. The engine performs no normalisation of its own and
   offers the caller none: `normalize` is not in GoGraph's function registry, and a
   query that calls it is refused as an unknown function.

**Normalisation is for comparison only.** The `key` a node carries is exactly the
bytes the caller supplied. Groadmap does not normalise a key on the way in, does
not store a normalised form beside it, and does not normalise it on the way out;
what `rmp` stores and renders is the caller's own text. NFC decides only whether
two keys count as the same key when the convention is being judged. This is the
same rule the web tasks page's search already applies to task text
(`WEB.md § Roadmap Tasks Page`), and it is stated the same way here so that the
product does not hold two answers to one question.

#### What the convention means in practice

The consequence of enforcing nothing and comparing on NFC is that the two halves
of the rule reach different things, and a reader has to be able to predict which:

1. **`MATCH (n {key:'...'})` matches by bytes, not by NFC.** A caller who writes
   one spelling of a key reaches only the node whose stored key is byte-for-byte
   that spelling. NFC is the specification's comparison for judging the
   convention; it is not the engine's comparison for binding a pattern, and no
   part of the product makes it so.
2. **Two spellings of one key under NFC are therefore two nodes**, indistinguishable
   wherever `rmp` renders them, since each renders the text the caller supplied and
   the two render identically. Either spelling binds exactly one of the two, and
   neither binds both.
3. **That is a caller error, and the product does not prevent it.** What the
   product owes instead is that the error can be **found**: the condition is
   detectable after the fact by the audit below. The state this specification
   closes is not that the invariant can be broken — under a convention it always
   can — but that breaking it used to leave no trace.
4. **The byte-wise duplicate audit does not report this condition, by
   construction.** `MATCH (n) WHERE n.key IS NOT NULL RETURN n.key, count(*)`
   groups on the stored bytes, so two spellings of one key are two groups of one,
   and the audit reports no duplicate while rendering its two rows identically.
   That query remains correct for what it checks — nodes that repeat a key
   byte-for-byte — and the audit below is its companion, not its replacement.

A graph whose keys are all repository-relative paths, Go package paths, or ASCII
slugs never meets this condition, because NFC is the identity on ASCII text; it
becomes reachable the first time a key carries a character outside ASCII.

#### Auditing the convention

Because the invariant is a convention, the specification owes a way to detect a
violation rather than a rule that prevents one. **The audit runs in two steps, and
the second is outside the engine**: GoGraph's function registry holds no
normalising function, so no single Cypher query can group keys by their NFC form.
A query that claimed to would not run.

**Step 1 — read every key, with `rmp graph client`.** This statement reads and
changes nothing:

```cypher
MATCH (n) WHERE n.key IS NOT NULL
RETURN id(n) AS id, labels(n) AS labels, n.key AS key
ORDER BY key, id
```

**Step 2 — group the returned keys by their NFC form.** Report every group that
holds more than one distinct byte sequence. Each such group is one violation of
the invariant, and the `id` and `labels` columns of its rows identify the nodes
that carry it. An audit that finds no such group has found no violation.

Notes:

1. Step 1 returns **every** keyed node, not a candidate subset. The audit is
   therefore incapable of missing a violation by narrowing to the wrong candidates,
   which is the failure a cleverer query would risk. The cost is the full key list,
   which the graph of a single roadmap returns in one response.
2. `ORDER BY key, id` orders by the stored bytes and not by the NFC form, so it
   does **not** bring the members of a violating group together. It is there to make
   the response deterministic for a given graph, so that the audit's output can be
   compared across runs.
3. `id` is GoGraph's internal identifier and is **ephemeral**, exactly as
   `DATA_FORMATS.md § Graph Query Result` requires. The audit uses it to tell the
   nodes of one group apart within a single response, and it MUST NOT be recorded
   as the way to reach a node afterwards.
4. The audit reads; it changes no node and no key. Resolving a violation it reports
   is the caller's decision, because only the caller knows which of the two
   spellings the artefact is meant to carry.
5. **Every key step 2 receives is valid UTF-8, even where the stored key is
   not.** Step 1's result is published JSON, and a stored string holding bytes
   that are not valid UTF-8 is published with each such byte replaced by `U+FFFD`
   (see `DATA_FORMATS.md § Property-Type Mapping`). Step 2 therefore never
   normalises an invalid byte. The cost falls on the rare key that holds one: two
   keys that differ only in their invalid bytes arrive as one byte sequence, so
   step 2 sees one spelling where the store holds two, and the byte-wise duplicate
   audit returns them as two rows that print identically. A statement's literals
   cannot carry such a key, and the one route measured to store one is a
   parameter bound by a Bolt client other than `rmp` (see
   `DATA_FORMATS.md § Property-Type Mapping`).

## What Groadmap Does Not Check

`rmp graph client` hands the statement to the engine. Between reading the
statement and running it, Groadmap checks its length and nothing else about its
content: it does not parse it, does not classify it, does not inspect the patterns
it binds, and does not inspect the values it would write. The web graph data
endpoint is bound by this section identically for every statement it sends,
because it runs that statement on the same path (see `WEB.md § Graph Data Endpoint`).
Beyond its node-`LIMIT` decision, which refuses nothing, the one question that
endpoint asks of a statement before sending it is whether the engine's parser
reports an `EXPLAIN` or `PROFILE` prefix, and it refuses a statement that carries
one rather than send it (`WEB.md § Query-Bar Error Handling`, rule 12). That
question classifies nothing about what the statement does.

This section enumerates what follows. Items 1, 2, 3, 6 and 7 are hazards: a real
outcome of a real statement, silent, reporting success. They are stated here so
that a caller meets them in the specification rather than in the store.

Items 4, 5, 8 and 9 are not hazards at the pinned engine, and each says so. Items
4 and 8 record relationship writes that an earlier pinned engine misdirected,
silently, and that the pinned engine is measured to direct to the relationship the
statement bound; item 5 records the reads beside them, which were correct at both
engines; and item 9 records a property value an earlier engine stored other than
as written, silently, and that the pinned engine refuses. They are kept, in place,
for two reasons. These item numbers are cited from elsewhere in this
specification and are not renumbered. And each is a measured property of the
pinned engine rather than a property of Cypher, so each is re-measured whenever
the pin moves, in both directions, because an engine change can move any of them
back (see [Dependency Maturity Risk](#dependency-maturity-risk), mitigation 3).

1. **A statement runs whatever it says.** There is no subcommand whose contract is
   "this cannot delete". A statement that deletes reaches the engine the same way
   one that counts does, so the protection against deleting through a command
   believed to be read-only is the caller's own care with the text it supplies.

2. **A statement whose bytes are not valid UTF-8 executes.** The engine decodes
   the statement to characters before its grammar runs and replaces every byte
   that decodes to no character with `U+FFFD` (REPLACEMENT CHARACTER). The
   statement the engine executes is therefore not the statement the caller wrote,
   and no later point can recover the byte the caller supplied. A write stores a
   value that was never supplied; a match compares against a literal that was never
   supplied, so a row that should have matched does not and the command reports
   success having found nothing; and a deletion gated by such a literal removes
   nothing and still reports success.

3. **A property value carrying a control character is stored.** Cypher decodes
   escape sequences inside a string literal — among them `\b` (backspace), `\f`
   (form feed), and `\uXXXX`, a code point written as four hexadecimal digits — so
   a statement whose own text is pure ASCII can write a value that carries a real
   control character. `SET n.body = 'red\u001b[31m'` writes an `ESC` (`U+001B`)
   into the store, and every later surface that renders that value renders the
   control character with it. The free-text control-character constraint that
   governs task and sprint fields (`MODELS.md § Task`) does not reach
   knowledge-graph property values.

4. **A relationship property removal reaches every relationship the pattern
   bound, whichever way the pattern walked it.** `REMOVE e.k` through an incoming
   pattern, through an undirected pattern anchored on either endpoint, through a
   pattern over a node pair joined in **both** directions, and behind a `WHERE`
   that selects one relationship of such a pair removes the property from exactly
   the relationships the pattern bound, and from no other, and a read-back through
   an outgoing pattern finds it gone from each.
   `MATCH (v:Test {key:'…'})<-[e]-(s) REMOVE e.last_commit` removes
   `last_commit` from every relationship that points at `v`, and the write
   counters count each removal (see
   [Write Counters: What a Statement Changed](#write-counters-what-a-statement-changed)).

   **This is the reverse of what an earlier pinned engine did, and it is why the
   item is kept.** That engine took the endpoint pair a removal addresses from the
   columns the expansion emitted, which carry the relationship the way the
   pattern walked it rather than the way storage holds it, so it removed the
   property only where the node at the pattern's left position was the stored
   source. Every other removal was dropped, without an error and without a
   counter, and how much of a removal survived was decided by the data rather than
   by the statement. A store restored for such an engine
   ([Graph Store Format Migration](#graph-store-format-migration), rule 12) is
   served by it again, and a statement that must hold under either engine is
   written as a removal through an outgoing pattern, or as an assignment of
   `null` — `SET e.last_commit = null` — each of which removed the property under
   both.

   **The assignment forms and `DELETE` are as they were.** `SET e.k = …`,
   `SET e.k = null`, `SET e = {…}` and `SET e += {…}` reach the relationship the
   pattern bound whichever way the pattern walked it, and a `DELETE` over an
   incoming or undirected pattern removes every relationship it matched. The
   boundary between a removal and these forms is the one an engine change is most
   likely to move, which is why it is re-measured in both directions (see
   [Dependency Maturity Risk](#dependency-maturity-risk), mitigation 3).

5. **A relationship read through an incoming or undirected fixed-length pattern
   is reported correctly, and this is measured rather than assumed.** It was
   correct under the earlier pinned engine too, where item 4's removals were not,
   and it is stated so that the one is not inferred from the other. Reading a
   bound relationship resolves its
   identity, its type and its stored orientation whichever way the pattern walked
   it, including on the shape that is hardest for an engine to get right: a node
   pair joined in **both** directions, where an implementation that inferred the
   relationship from the endpoint pair alone would find one in the emitted order
   and report the forward leg twice. Measured at the pinned engine version, on such a pair, every
   one of the following is correct — a projection over an undirected pattern
   reports each relationship once; `startNode(e)` and `endNode(e)` under an
   incoming pattern report what storage holds; a `WHERE` predicate over the
   relationship selects the relationship the traversal bound; a `SET` whose
   right-hand side reads the relationship persists the true value; and a `DELETE`
   gated by such a predicate removes the relationship the predicate names and
   leaves its sibling in place. The same holds for a **variable-length**
   relationship (`-[e*1..2]-`, and equally `-[e*1..1]-`), for a projected **named
   path** (`MATCH p=(a {key:'…'})-[e]-(b) RETURN p`), and for a bare `DELETE e`.

   Items 4 and 5 now draw no line between **reading** a relationship, assigning one
   of its properties, and **removing** one: each reaches the relationship the
   traversal bound. In
   `MATCH (n)-[e]-(m {key:'b'}) WHERE startNode(e).key = 'b' REMOVE e.stamp`,
   the predicate is evaluated against the stored orientation, binds the one
   relationship it names, and the removal behind it removes `stamp` from that
   relationship and from no other.

   This is a statement about GoGraph at the pinned tag and about nothing else.
   Groadmap does not verify it per statement, cannot repair it if a later engine
   regresses, and does not refuse the shape: acceptance criterion 38's fourth
   bullet is the assertion that would fail if it stopped holding, and mitigation 3
   of [Dependency Maturity Risk](#dependency-maturity-risk) is what makes that
   assertion run before a new engine is adopted.

   Reading through an outgoing pattern is correct whatever the data and whatever
   the engine, because nothing about the stored orientation has to be recovered.
   That form therefore remains the one to reach for where a statement must hold
   independently of the pin, and both directions are read in one statement as the
   union of the two outgoing legs:

   ```
   MATCH (a {key:'…'})-[e]->(x) RETURN type(e) AS t, x.key AS k
   UNION ALL
   MATCH (x)-[e]->(a {key:'…'}) RETURN type(e) AS t, x.key AS k
   ```

6. **A schema statement carrying a further clause after it executes in part.** The
   engine's schema parser stops as soon as its grammar is satisfied and discards
   the rest of the statement without an error, without a notification, and without
   any other trace. Handed
   `CREATE INDEX spec_key FOR (n:Spec) ON (n.key) MATCH (m) SET m.reviewed = true`,
   the engine creates the index, drops the `MATCH ... SET` on the floor, and
   returns success, so `rmp graph client` prints `{"ok": true}` and exits 0 for a
   statement half of which never ran. This is a property of the engine's schema
   parser and applies to the four schema-mutating DDL statements; a
   schema-introspection command carrying a further clause is refused by the engine
   itself, which names the unsupported clause and discards nothing.

7. **A schema-introspection command written with anything but a single space
   between its two keywords fails as a syntax error.** The engine decides whether
   to route a statement to its schema-introspection parser by testing it against
   the literal prefixes `SHOW CONSTRAINT` and `SHOW INDEX`, each carrying exactly
   one space; it trims leading whitespace and leading comments before that test, so
   the separator between the two keywords is the only spacing that matters. A
   statement that misses those prefixes by its spacing is routed to the general
   Cypher grammar, which has no `SHOW` production and rejects it with a diagnostic
   that reports `SHOW` as unexpected and lists the clause keywords it did expect.
   Nothing in that message points at the spacing, so it reads as though schema
   introspection were unsupported, while the identical statement with a single
   space returns its result set. `SHOW  INDEXES` fails; `SHOW INDEXES` succeeds.
   The same is true of the four DDL forms: `CREATE   INDEX ...` is refused by the
   general grammar rather than routed to the schema parser, and
   `CREATE INDEX ...` is not.

8. **A relationship bound by a `MERGE` or a `CREATE` is the relationship that
   clause matched or created, including where several relationships join the same
   two nodes in the pattern's direction.** How the binding was made decides what
   the statement acts on, and at the pinned engine each case is measured to act
   on the relationship it bound and on no other.

   **A `MERGE` that matched existing relationships.** A `MERGE` whose relationship
   pattern joins two nodes the statement has already bound, over a node pair that
   several relationships join in the pattern's direction, matches **every** one of
   them, and emits one row per relationship it matched, each row binding a
   different one. `SET e.k = …`, `SET e = {…}`, `ON MATCH SET` and `REMOVE e.k`
   therefore act on every matched relationship once, `DELETE e` deletes every
   matched relationship and no other, and the write counters report exactly those
   effects. A relationship pattern carrying an inline property map is compared
   against each relationship the pair holds, so a `MERGE` whose map an existing
   relationship satisfies matches it and creates nothing. A statement that means
   one relationship of such a pair names it — by a type, or by a property in the
   pattern's map — rather than relying on the `MERGE` to choose one.

   **A `CREATE`, or a `MERGE` that created the relationship.** On a node pair that
   a relationship already joins in the direction the clause creates one, the
   created relationship takes every assignment, every removal and every deletion
   on itself — `SET e.k = …`, `SET e = {…}`, `SET e += {…}`, `ON CREATE SET`,
   `REMOVE e.k` and `DELETE e`, the last whether the relationship is projected
   across a `WITH` first or not — and the pair's pre-existing relationships keep
   every property they held.

   **This is the reverse of what an earlier pinned engine did, and it is why the
   item is kept.** That engine bound one relationship of such a pair to every row
   a matching `MERGE` emitted, so writes and removals landed on that one, the
   counters overstated them, a `DELETE` removed as many relationships as rows, and
   an inline-map `MERGE` could create a duplicate; and a `DELETE` through a
   relationship bound by `CREATE` deleted a pre-existing relationship of the pair
   instead of the created one. All of it reported success. Under that engine, and
   so under a store restored for it
   ([Graph Store Format Migration](#graph-store-format-migration), rule 12), the
   sound form was to bind the relationship again with `MATCH` before writing or
   deleting it, and that form remains correct under both engines:
   `MERGE (a)-[:VERIFIED_BY]->(b) WITH DISTINCT a, b MATCH (a)-[e:VERIFIED_BY]->(b) SET e.last_commit = '…'`.

9. **A property value that is a list holding `null` is refused, and the statement
   writes nothing.** Every write form refuses it, on a node and on a relationship
   alike: an assignment (`SET n.k = [1, null, 2]`), an entry of a replacing or
   merging map (`SET n = {k: [null, 1]}`, `SET n += {k: [1, null]}`), and an
   inline property map in a `CREATE` or `MERGE` pattern
   (`CREATE (:Spec {k: [null, 'x']})`). The statement fails with
   `utils.ErrGraphEngine` and exit code 1 through the ordinary parse-or-execution
   line of [Error Handling and Exit Codes](#error-handling-and-exit-codes), rule 2,
   and that line ends in the engine's own diagnostic, which names the refused kind
   of value; the transaction rolls back whole, so neither the refused key nor any
   other effect of the statement is stored. A list that holds no `null` is stored
   as written (see `DATA_FORMATS.md § Graph element mapping`, rule 1), and `null`
   assigned on its own removes the property, as Cypher defines.

   **The item is kept because an earlier pinned engine accepted such a value
   silently.** It reported success while storing nothing for an assignment, while
   dropping only that entry of a map, and while storing an inline map's list with
   its `null` elements removed. A store restored for that engine
   ([Graph Store Format Migration](#graph-store-format-migration), rule 12) is
   served by it with that behaviour again.

**Items 4, 8 and 9 describe the engine, not Groadmap, and Groadmap holds no
position from which to change them in either direction.** Each is a measured
property of the engine at the pinned tag, as item 5 is. What reaches Groadmap is a
committed transaction reporting success, or an engine refusal, and the write
counters a success carries describe the engine's own accounting rather than which
element changed. Had any of them stayed wrong, detecting it would have required
reading the element back and comparing, which is the caller's statement to write
and not Groadmap's to insert; and recognising the statement shapes instead is what
the paragraph below rules out. What keeps them true is mitigation 3 of
[Dependency Maturity Risk](#dependency-maturity-risk), which re-measures each in
both directions before a new engine is adopted.

**None of the items above is a reason for Groadmap to inspect a statement.** A
check for any one of them would introduce the coupling this specification does not
carry: Groadmap would hold an opinion about which Cypher the engine ought to run,
that opinion would be narrower or wider than the engine's own on the day the
engine changed, and the caller would be refused a statement the engine would have
executed or admitted one it would not. The statement surface belongs to
the engine (see [Dependency Maturity Risk](#dependency-maturity-risk), risk 3).
What this specification owes instead is that these outcomes are written down.

## Literal-Aware Normalization

A decision taken about a Cypher statement by inspecting its text MUST run on a
**masked normalization** of that statement, never on the raw string. The mask
neutralizes the contents of Cypher string literals, comments, and backtick-quoted
identifiers, so that a keyword appearing only inside a property value can never
affect the decision.

One such decision exists in the product, and this section is canonical for the
normalization it runs on: the web graph data endpoint decides whether to inject a
node `LIMIT` into the statement it was given, which requires it to know whether the
statement already carries a top-level `LIMIT` and whether it is a form that admits
one at all (see `WEB.md § Graph Data Endpoint`). `rmp graph client` takes no such
decision and performs no masking: it checks the statement's length and runs it.

Masking rules:

1. **String literals (mandatory).** Both single-quoted (`'...'`) and
   double-quoted (`"..."`) Cypher string literals are masked. Masking replaces
   the interior characters of each literal with a neutral placeholder character
   (for example, a space), while leaving the surrounding statement structure
   intact. The quote delimiters and the overall positions of surrounding tokens
   are preserved so that the decision sees the same statement shape with only the
   literal contents neutralized.
2. **Backslash escape sequences.** While scanning a string literal, a backslash
   escape sequence (for example `\"`, `\'`, `\\`) does not terminate the literal:
   an escaped quote is part of the literal value, not its closing delimiter. The
   scanner honors these escapes so that a literal ends only at its true,
   unescaped closing quote.
3. **Comments and backtick identifiers (robustness).** For robustness, keyword
   text inside line comments (`// ...` to end of line), block comments
   (`/* ... */`), and backtick-quoted identifiers (`` `...` ``) MUST likewise not
   influence the decision, and is masked under the same neutralization. The
   string-literal masking in rule 1 is the mandatory normative requirement; the
   comment and backtick-identifier masking is an additional robustness
   requirement applied by the same normalization.

The statement that is actually executed against the store is always the
**original, unmodified** statement, with only the endpoint's own `LIMIT` clause
appended where it injects one. Masking affects the decision and never the text
that runs.

The masked normalization validates no Cypher syntax and refuses nothing. A
statement is not rejected on anything the mask reveals; the mask exists so that a
`LIMIT` written inside a string literal is not mistaken for the statement's own.

## Cypher Input Source and Precedence

`rmp graph client` obtains its Cypher from one of two sources:

1. The `-q` / `--query "<cypher>"` flag.
2. Standard input, read under a bound, when the `--query` flag is absent. This
   allows piping a statement, for example
   `cat statement.cypher | rmp graph client -r myproject`.

Whichever source carries it, a query is subject to the maximum length stated in
[Maximum Query Length](#maximum-query-length) below.

**These two sources are the only ones, and this section is canonical for
them.** A statement reaches `graph client` through the `--query` flag or through
standard input and through nothing else: there is no `--statement` flag, and a
statement written as a positional argument is refused. Where the statement is sent
once it has been read is fixed by [The Bolt Client](#the-bolt-client).

Precedence and rules:

1. When `--query` is present and non-empty, its value is used and standard input
   is not read.
2. When `--query` is absent, the query is read from standard input. The read is
   bounded and is **not** a read to EOF: see
   [Bounded Standard-Input Read](#bounded-standard-input-read) below.
3. When `--query` is absent and standard input supplies no query, the command
   fails with `utils.ErrRequired` (exit code 2) and the message
   `Error: required parameter missing: no query supplied`. Standard input supplies
   no query in each of these cases:
   - Standard input is a terminal, meaning an interactive character device.
   - Standard input is already at end of stream: it is closed, or it is connected
     to a source that carries nothing, such as `/dev/null`.
   - Everything standard input carries is whitespace, so nothing remains after
     the trim of rule 5.

   A terminal is refused **without being read at all**, so an invocation that
   forgot the flag fails at once instead of waiting for a query nobody is going
   to type. The other two cases are decided as soon as the stream ends (see
   [Standard Input That Supplies No Query](#standard-input-that-supplies-no-query)).
4. When `--query` is present, its value is the token that immediately follows it.
   Written in the joined form, `--query=<cypher>` or `-q=<cypher>`, the flag carries
   its value in the same token instead: the value is the text after the first `=`,
   later `=` characters included, and no following token is read. The command
   fails with `utils.ErrRequired` (exit code 2) whenever that value is absent. The
   value is absent in either of these cases:
   - There is no following token, or the following token is empty or contains only
     whitespace; in the joined form, the text after the `=` is empty or contains only
     whitespace.
   - In the separate form, the following token is flag-like: it begins with `--` (a
     long flag), or with a single `-` immediately followed by an ASCII letter (a
     short flag). A flag-like
     token is the next flag the user supplied, not a query value, so it is never
     silently swallowed as the query.

   A following token that begins with `-` immediately followed by a digit or a
   decimal point (a negative numeric literal such as `-1` or `-0.5`) is not
   flag-like. It is a legitimate query value: the command accepts it and passes it
   to the engine like any other query, and the engine then accepts or rejects it on
   its own Cypher-validity merits.
5. Leading and trailing whitespace is trimmed from the query before execution.
   The trim happens **after** the length check, which counts the bytes as
   supplied (see [Maximum Query Length](#maximum-query-length)).

Standard input carries the Cypher query itself here: what `graph client` reads
from it is the instruction it runs, not a value it stores. Other
commands accept standard input as well, and the cross-cutting input rule is
stated in `DATA_FORMATS.md § Input`, which is the canonical statement of every
command that reads standard input: it lists the `--query` of `graph client`
together with the `--body` of the comment subcommands of the `task` and `sprint`
families.

### No Positional Query: A Stray Token Is Refused

The two sources above are the only two. `graph client` accepts **no positional
argument at all**: it declares a maximum of zero, which is what
`COMMANDS.md § Positional Arity by Command` publishes for it. A Cypher query
written bare on the command line is therefore not a third source. It is an excess
positional argument, and the subcommand refuses it.

`graph serve` declares a maximum of zero as well, but refuses an excess
positional argument under the CLI-wide wording of
`COMMANDS.md § Positional Arguments`, rule 1, rather than the line below, because
it takes no Cypher statement at all and the hint names two sources it does not
have.

The rules are:

1. **Which tokens are positional arguments at all.** This must be settled before
   a token can be called unexpected, because it decides which of two errors a
   `-`-prefixed token draws. Rule 4 of the precedence rules above is canonical
   for the classification: a
   token is flag-like when it begins with `--`, or with a single `-` immediately
   followed by an ASCII letter. Every other token is a positional argument,
   including a `-` followed by a digit or a decimal point (`-1`, `-0.5`) and a
   bare `-`. A flag-like token that `graph client` does not define is refused as
   an unknown flag, under the CLI-wide wording `COMMANDS.md § Positional Arguments`
   rule 5 publishes. A token in the joined form is judged by its part before the
   first `=`, so `--query=<cypher>`, `-q=<cypher>`, and `--socket=<path>` are flags
   `graph client` defines, and `--zzz=1` is an unknown flag named `--zzz`. Every
   other stray token is refused by rule 2 below. This is
   the one point on which `graph client` and the comment subcommands classify
   the same token differently, and each states its own rule: on a comment
   subcommand a stray `-1` is an unknown flag
   (`COMMANDS.md § Comment Positional Argument Contract`, rule 2).
2. **The refusal.** An invocation that supplies a positional argument is refused
   with `utils.ErrInvalidInput` (exit code 2) and this line on stderr:

   ```
   Error: invalid input: unexpected argument "X" (graph queries use --query or stdin)
   ```

   `X` is the offending token, quoted and echoed exactly as the user supplied it.
3. **Only the first offending token is named.** The tokens are examined left to
   right and the first positional argument ends the invocation, so
   `rmp graph client -r <roadmap> --query "<cypher>" alpha beta` names `alpha`
   and never mentions `beta`.
4. **The position of the offending token does not matter; the order of the
   tokens decides which refusal is reached.** A stray token written before the
   flags is refused exactly as one written after them. When an invocation carries
   both a stray token and a `--query` whose value is absent (rule 4 of the
   precedence rules above), the left-to-right examination settles it: whichever
   comes first is the error reported. Both carry exit code 2.
5. **Where the refusal lands in the subcommand's order.** Roadmap selection runs
   first, so an invocation that names no roadmap and has none selected fails with
   `utils.ErrNoRoadmap` (exit code 3) even when it also carries a stray token.
   Everything else runs after the refusal. The stray token is refused:
   - **before the roadmap is resolved and before any server is reached**, so an
     invocation naming a roadmap that does not exist exits 2 and not the 4 that
     roadmap would otherwise draw, and no statement is sent;
   - **before standard input is read**, so a subcommand that was given no
     `--query` never blocks on, and never consumes, a stream a producer is still
     writing to;
   - **before the maximum-length check**, so an over-long query offered alongside
     a stray token exits 2 and not the 6 of
     [Maximum Query Length](#maximum-query-length).

   A refused invocation therefore does nothing: it connects to no server, creates,
   changes and deletes nothing, leaves the snapshot directory and the
   write-ahead log untouched on disk, and writes zero bytes to stdout. An excess
   positional argument is not a dispatch failure, so no help follows it: stderr
   carries the error line and the AI-agent hint alone
   (`HELP.md § Error message format`).
6. **The parenthetical is part of the published line, not an incidental hint.**
   ` (graph queries use --query or stdin)` is appended to the canonical CLI-wide
   line, and a caller that matches the line matches it in full, hint included.
   The reason is the one `COMMANDS.md § Published Error Strings Are Exact` gives
   for every other error line: a reader must not have to work out which half of a
   line is normative. Its absence on the comment subcommands is not a divergence
   between two copies of one wording. The hint names the two sources of a
   **Cypher query**, which only `graph client` has; the comment subcommands,
   whose body has two sources of its own, publish the canonical line without it,
   and a hint naming `--query` would be false on them. An edit to either family
   must therefore keep the shared part of the line shared and keep this hint
   confined to `graph client`.

### Maximum Query Length

A Cypher query MUST NOT exceed **1 MiB, which is 1048576 bytes**. A query longer
than that is refused with `utils.ErrValidation` (exit code 6) and the message:

```
Error: validation error: query exceeds maximum length of 1048576 bytes
```

The rules are:

1. **The maximum counts bytes, not characters.** This is a real difference from
   the comment body's cap, which counts 16384 **characters**
   (`COMMANDS.md § Comment Body Input Source and Precedence`), and the two units
   are each correct for what they measure. A comment body is stored text whose
   length is a property the user reads back, so it is counted in the units the
   user wrote it in. A query is an instruction that is executed and discarded,
   never stored, and the harm this maximum exists against is memory, which is
   counted in bytes. A 1 MiB query written in multi-byte characters therefore
   carries fewer than 1048576 characters, and that is the intended reading.
2. **The maximum applies to both sources.** A query is refused at the same length
   whether it arrived through `--query` or through standard input, so the same
   text never passes at one door and fails at the other. The count is taken over
   the bytes as supplied, before the trim of rule 5 above.
3. **The length check runs first.** It precedes the opening of the graph store
   and the engine. An over-long query is never parsed and never executed; nothing
   in the graph changes and stdout stays empty.
4. **Why 1 MiB and not something tighter.** One MiB is roughly a million
   characters, which is generous even for a graph bootstrap script carrying
   hundreds of `MERGE` statements, while the unbounded read this replaces would
   buffer whatever a producer sent and hand the whole of it to the engine's parse
   attempt. A maximum that someone reaches while doing ordinary work is a
   maximum that gets widened later, and widening a published limit is worse than
   choosing it well once. A 64 KiB cap was considered and declined for exactly
   that reason.

### Bounded Standard-Input Read

When the query comes from standard input, the command does **not** read the
stream to EOF. It consumes at most one byte beyond the maximum — 1048577 bytes —
because that one byte already settles the verdict:

- While what has arrived still fits within the maximum, reading continues.
- The moment one byte more than the maximum has arrived, the verdict is fixed,
  because no later byte can bring the count back down. The command stops reading
  and fails with exit code 6 and the message given above.
- Peak memory is therefore bounded by the maximum and does not grow with the
  amount the writer sends.

This is a security property and not an implementation detail: an over-long query
is refused without ever being buffered, so a producer that writes without limit
cannot drive the command's memory. The unbounded read this replaces had the
opposite property — what it retained, and what it then handed to the engine's
parse attempt, was whatever the producer chose to send, over a "query" that was
never going to be accepted. The property is proven by what the command
**consumes**: it reads at most 1048577 bytes however many are offered, which is
countable at the stream (`BUILD.md § No Benchmarks and No Performance-Measurement
Tests`).

A producer still writing when the command exits observes the usual broken-pipe
result. The bound is a promise about what `rmp` consumes and retains, not about
what the producer manages to write: the operating system's pipe buffer holds
bytes the command never reads, so a writer may push somewhat more than 1048577
bytes before the pipe breaks.

**A read that fails is a failure of the stream, not of the statement.** The two
ordinary outcomes of a bounded read — a stream shorter than the bound, with or
without content — are not failures and are not reported as such. Anything else
is: the command stops, exits 1, and prints
`Error: I/O error: reading query from stdin: <detail>`, where `<detail>` is the
operating system's own text. `COMMANDS.md § Client Error Cases` publishes the
line, and [Error Handling and Exit Codes](#error-handling-and-exit-codes)
classifies it. The sentinel names the stream because the stream is what failed:
no store has been opened, no server has been contacted, and there is no statement
yet to correct. A directory redirected onto standard input is the plainest way to
reach it.

One difference from the comment body's bounded read is deliberate and must not be
"aligned" away. That read looks past its cap for trailing whitespace, so that the
verdict it reaches is exactly the verdict a read-to-EOF implementation would
reach after trimming. This read does not: the maximum counts the bytes standard
input supplies, so a stream of 1048576 bytes of Cypher followed by trailing
whitespace is refused even though trimming that whitespace would have brought it
to the maximum. The simpler rule is the right one here because a query's length
is not a value anybody reads back, and a producer that pads a megabyte of Cypher
with more whitespace is not a case worth reading further for.

### Standard Input That Supplies No Query

Rule 3 above refuses an empty, whitespace-only, or terminal standard input with
exit code 2. For the terminal, the refusal comes **before any read**, and that
is part of the contract rather than a remark about how fast the check happens to
be: the command MUST NOT wait for input on a terminal, and MUST fail with exit
code 2 instead.

The failure this closes was observed rather than imagined. An invocation that
omitted `--query`, with a terminal on standard input, printed nothing and never
returned; it was terminated after roughly forty minutes. Nothing on the command
line looks wrong, no diagnostic appears, and any automated caller — a script, a
CI step, an agent — blocks indefinitely. This half of the unbounded read is the
cheaper one to trigger: it needs no hostile input and consumes no memory. An
interactive terminal is not a source `graph client` ever expects a statement
from, because the two documented ways to supply one are the flag and a pipe or a
redirection.

The exit code is 2 and not the 6 that an over-long query carries, and the two
MUST NOT be collapsed into one class. Supplying no query at all is a missing
required parameter, which is exit code 2 across the CLI; supplying a query the
command refuses to accept is a validation failure, which is exit code 6. The
comment body reaches the same two verdicts for the same two conditions
(`COMMANDS.md § Comment Body Input Source and Precedence`, rule 3 for the missing
body and the bounded read for the over-long one).

## Schema Management

`rmp graph client` is how a knowledge graph's schema — its indexes and its
constraints — is managed. This section is canonical for that: which statements the
engine accepts, what each of them does, how a schema object is named, why changing
an index is two invocations rather than one, and how a schema failure reaches the
caller.

**The surface is the engine's own Cypher, not a Groadmap verb.** A schema
statement is written through `--query` or standard input exactly as every other
graph statement is (see
[Cypher Input Source and Precedence](#cypher-input-source-and-precedence)):

```bash
rmp graph client -r <roadmap> --query "CREATE INDEX spec_key FOR (n:Spec) ON (n.key)"
rmp graph client -r <roadmap> --query "SHOW INDEXES"
rmp graph client -r <roadmap> --query "DROP INDEX spec_key"
```

Groadmap adds no `index` subcommand, no `--create` / `--drop` flags, and no
vocabulary of its own. The consequence is deliberate and is the reason the choice
was made: the set of schema statements Groadmap supports is exactly the set the
pinned engine supports, so it widens or narrows with the engine rather than with
a Groadmap release, and Groadmap never has to decide what a schema statement
means. What Groadmap owns is what happens when the engine refuses one.

**Groadmap declares no schema object of its own.** No `rmp` command creates,
drops, or requires an index or a constraint as a side effect of anything else it
does, and no Groadmap code path emits schema DDL. Every schema object in a
knowledge graph is one its owner asked for, through this subcommand (see
[Constraints](#constraints), rule 1). A graph that has never been given one is
fully functional: indexes are an optimisation the caller may choose, and
constraints are an integrity rule the caller may choose.

### Accepted Schema Statements

| Statement | What it does | Success output |
|-----------|--------------|----------------|
| `CREATE INDEX [name] [IF NOT EXISTS] FOR (n:Label) ON (n.property) [OPTIONS {...}]` | Registers an index on one node property and back-fills it from the data already in the graph | `{"ok": true}` |
| `CREATE INDEX [name] [IF NOT EXISTS] FOR ()-[r:TYPE]-() ON (r.property) [OPTIONS {...}]` | Registers an index on one property of the relationships of one type and back-fills it from the data already in the graph; the pattern may also be written with a direction, `()-[r:TYPE]->()` or `()<-[r:TYPE]-()` | `{"ok": true}` |
| `CREATE LOOKUP INDEX [name] [IF NOT EXISTS] FOR ()-[r]-() ON [EACH] type(r)` | Registers an index of relationships by their type, over every relationship type | `{"ok": true}` |
| `DROP INDEX <name> [IF EXISTS]` | Removes the index carrying that name, whatever its kind | `{"ok": true}` |
| `CREATE CONSTRAINT [name] [IF NOT EXISTS] FOR (n:Label) REQUIRE n.property IS UNIQUE` (or `IS NOT NULL`, or `IS :: <TYPE>`, also written `IS TYPED <TYPE>`) | Validates the data already in the graph and, only if it passes, registers the constraint | `{"ok": true}` |
| `DROP CONSTRAINT <name> [IF EXISTS]` | Removes the constraint carrying that name | `{"ok": true}` |
| `SHOW INDEX(ES)` and `SHOW CONSTRAINT(S)`, each with an optional `YIELD` / `WHERE` / `RETURN` projection tail | Lists the registered schema, altering nothing. `SHOW CONSTRAINTS` reports the type a property-type constraint requires in its `propertyType` column | `{columns, rows}` |

Rules:

1. **The accepted statement surface belongs to the engine.** The table above
   describes what the pinned engine accepts; it is not a grammar Groadmap
   defines, and Groadmap MUST NOT rewrite, complete, or normalise a schema
   statement before executing it. A statement outside the engine's grammar is
   refused by the engine (see
   [Schema Failure Classes](#schema-failure-classes)).
2. **An index covers at most one property, and a constraint exactly one node
   property.** A property index covers one property of the nodes carrying one
   label, or one property of the relationships of one type; a lookup index covers
   no property and indexes relationships by their type. The engine supports no
   composite (multi-property) index or constraint, no constraint over a
   relationship, no key constraint, and no lookup index over nodes, and refuses
   each. A constraint is a uniqueness rule, a presence rule, or a property-type
   rule, which requires every node carrying the label that holds the property to
   hold a value of the declared type and does not require the property to be
   present; the engine supports no other kind, and enforces each of the three on
   every later write as well as on the data present when it is created.
3. **Index kinds are the engine's own vocabulary.** A property index is a hash
   index by default; a comparison-ordered index, and a bit-sliced index over an
   integer property, are requested through the statement's `OPTIONS` map. The
   bit-sliced kind is accepted on a node property only. A lookup index is
   requested through its own statement form rather than through `OPTIONS`. These
   are not the index kinds of any other Cypher implementation, and a statement
   written against another implementation's vocabulary is refused by the engine.
4. **A schema statement runs on the one execution path, and the engine runs it
   outside the transaction.** The server holds the store's exclusive lock, has the
   transactional store and the write-ahead-log writer already open, and runs the
   statement through the engine's transactional entry point, exactly as it does
   for every other statement (see
   [Engine Constructor by Path](#engine-constructor-by-path)). The engine itself
   recognises a schema statement there and executes it outside the transaction it
   would otherwise open, because a schema change is not transactional in this
   engine. Groadmap MUST NOT attempt to make one transactional, MUST NOT wrap it
   in a transaction of its own, and MUST NOT report it as one: a schema statement
   that succeeds has taken effect, and there is nothing to roll back it into.
5. **A successful schema-mutating statement owes a fold.** It appends to the
   write-ahead log, so the condition of
   [Synchronous Checkpoint on Write](#synchronous-checkpoint-on-write) is met and
   the server folds on its cadence or at shutdown. The snapshot that fold writes
   MUST carry the registered schema, for the reason that section gives: without it
   the truncation that follows destroys the definition the statement created.
6. **The output shape follows the columns the statement produces.** A
   schema-mutating statement produces none and returns `{"ok": true}`; a
   schema-introspection command produces the listing and returns the
   `{columns, rows}` shape (see `DATA_FORMATS.md § Graph Write Result`).
7. **Every other rule that binds a graph statement binds a schema statement.**
   Roadmap selection, the refusal of a positional argument, the maximum query
   length, and the bounded standard-input read all apply unchanged.

### Schema Object Names

1. **A declared name is used verbatim.** `CREATE INDEX spec_key FOR (n:Spec) ON
   (n.key)` registers the index under `spec_key`, with nothing appended and
   nothing folded.
2. **An omitted name is derived by the engine, and the derived name is not the
   one a reader would guess.** For an index the derived name is the lowercased
   label, the lowercased property, and the index kind, joined by underscores: an
   unnamed hash index on `Spec.title` is registered as `spec_title_hash`. An index
   on a relationship property takes the same shape from the lowercased
   relationship type and the property, with `rel_` written before the kind: an
   unnamed hash index on the `weight` property of `DEPENDS_ON` relationships is
   registered as `depends_on_weight_rel_hash`. An unnamed lookup index is
   registered as `rel_type_lookup`. For a constraint the label-and-property shape
   is used with the kind spelled as the rule it enforces, `type` for a
   property-type rule. The derivation is the engine's, not Groadmap's.
3. **Removal is by name only.** `DROP INDEX` and `DROP CONSTRAINT` take a name,
   never a label-and-property pair, so a caller who did not declare a name must
   first learn the derived one.
4. **`SHOW INDEXES` and `SHOW CONSTRAINTS` are the authoritative report of what a
   schema object is called**, and are the way a caller learns a derived name. A
   schema listing is ordered deterministically, so two invocations against an
   unchanged graph produce the same rows in the same order.
5. **Declaring a name is the recommended practice, and Groadmap does not enforce
   it.** A named object is dropped by the name its author wrote; an unnamed one is
   dropped by a name the engine chose, which changes if the index kind changes.
   This is a recommendation, in the same sense as
   [Multi-Layer Modelling Conventions](#multi-layer-modelling-conventions): no
   `rmp` command requires a name or rejects a statement for omitting one.

### Altering and Recreating an Index

**The engine has no statement that changes an index in place.** There is no
`ALTER INDEX`, no `REBUILD INDEX`, and no `CREATE OR REPLACE INDEX`; each of the
three is refused by the parser as an unrecognised statement. Changing an existing
index — its kind, or its definition — and rebuilding one are therefore not single
statements, and Groadmap composes nothing on the caller's behalf. Both are the
caller issuing two statements in two invocations:

```bash
rmp graph client -r <roadmap> --query "DROP INDEX spec_ord"
rmp graph client -r <roadmap> --query "CREATE INDEX spec_ord FOR (n:Spec) ON (n.ord) OPTIONS {indexType: 'btree'}"
```

Altering is a drop followed by a create with a different definition; recreating
is a drop followed by a create with the identical definition, and the rebuild is
the back-fill the create performs.

**The pair is not atomic, and the consequence MUST be stated to the caller rather
than discovered.** The two invocations are two processes, each taking and
releasing the store's exclusive lock, and nothing spans them. If the second fails
— a rejected definition, a lock it cannot take, a machine that stops between the
two — the index is **dropped and not recreated**, and the graph is left with no
index where it had one. Nothing in Groadmap detects that state, reports it, or
repairs it; the caller learns of it from `SHOW INDEXES`. Queries stay correct
throughout, because an index is an access path and never a source of results, so
what is lost is speed rather than answers.

**Groadmap MUST NOT offer an atomic alter, and MUST NOT simulate one.** The
engine runs a schema change outside any transaction, so a Groadmap-side wrapper
could not roll the drop back; it could only re-issue the create, which is not the
same guarantee and would report success for a repair that may itself fail. A
composed operation that is atomic in name only is worse than two statements the
caller can see.

**Both halves cost time proportional to the graph.** A create back-fills the
index from every node carrying the label, and a drop discards that work. On a
roadmap knowledge graph this is small, and the point of stating it is that it
does not stay small if the graph grows.

### Schema Failure Classes

| Failure | Refused by | Sentinel | Exit code |
|---------|-----------|----------|-----------|
| `CREATE INDEX` or `CREATE CONSTRAINT` whose object already exists, without `IF NOT EXISTS` | The engine | `utils.ErrGraphEngine` | 1 |
| `DROP INDEX` or `DROP CONSTRAINT` naming an object that does not exist, without `IF EXISTS` | The engine | `utils.ErrGraphEngine` | 1 |
| A definition the engine does not support — a composite index or constraint, a constraint over a relationship, a key constraint, a bit-sliced index over a relationship property, a lookup index over nodes, or a constraint kind it does not implement | The engine | `utils.ErrGraphEngine` | 1 |
| `CREATE CONSTRAINT` that the data already in the graph does not satisfy | The engine, having validated the data and registered nothing | `utils.ErrGraphEngine` | 1 |
| A schema statement whose keyword spacing the engine does not route to its schema parser | The engine's general Cypher grammar, as a parse error | `utils.ErrGraphEngine` | 1 |

Rules:

1. **Every schema failure is the engine's, and every one of them exits 1.**
   Groadmap refuses no schema statement of its own, so there is no second class to
   tell apart by exit code. An engine refusal carries the engine's diagnostic text
   after the wording Groadmap fixes (see
   [Error Handling and Exit Codes](#error-handling-and-exit-codes), rule 2). The
   engine's diagnostic text is not specified here, for the reason
   `COMMANDS.md § Graph Management` gives for every engine diagnostic: it belongs
   to the engine and changes with it.
2. **A duplicate create and a drop of an absent object are engine failures, not
   validation failures, and they exit 1 rather than 6.** They are stated
   explicitly because the exit code is the opposite of what a reader may expect:
   both look like input errors, and neither is one. Groadmap cannot know whether
   an object exists without opening the store, so the check belongs where the
   knowledge is. A caller that wants either to be a no-op writes `IF NOT EXISTS`
   or `IF EXISTS`, which the engine accepts and which makes the statement succeed
   silently.
3. **A `CREATE CONSTRAINT` refused by the existing data MUST NOT surface as an
   unexplained engine error.** The engine validates the graph's current data
   before registering a constraint and refuses the statement when the data does
   not satisfy it: a uniqueness rule over a property that already holds a repeated
   value, a presence rule over a property some node already lacks, or a
   property-type rule over a property some node already holds with a value of
   another type. Nothing is
   registered and nothing is changed. Groadmap's obligation is to surface the
   engine's diagnostic intact, so that the caller learns which rule failed and on
   which property, rather than only that the command exited 1.
4. **A failed schema statement leaves the schema as it was.** No partial
   registration exists in any of the classes above; the object is either
   registered or it is not.
5. **A misleading diagnostic is a failure class of its own, and the caller meets
   it here.** The last row of the table is the spacing hazard of
   [What Groadmap Does Not Check](#what-groadmap-does-not-check), item 7, seen from
   the exit-code side: the message names `SHOW` or the clause keyword as
   unexpected and never names the separator, so a caller reading it has no route
   from the diagnostic to the cause. Nothing in Groadmap improves that message.

### Recovered Schema on Every Surface

**Every surface reports the schema the store actually holds.** `rmp graph client`
and the web graph data endpoint each answer a schema-introspection command from
the definitions the store open recovered, under the names the caller declared. The
two agree because they construct the same engine from the same recovery result,
which is what [Engine Constructor by Path](#engine-constructor-by-path) requires.

**An engine that is not given the recovered schema reports an empty one, and
reports it as the truth.** `SHOW INDEXES` answers with zero rows whatever the
store holds — not an error, and not a partial answer — and `DROP INDEX` fails as
though the index had never been created. That is why the constructor is given the
recovery result whole, and why a surface may not be moved to a constructor that
takes less.

**The web graph data endpoint reports a schema listing as no graph.** Its response
carries nodes and edges, and a schema-introspection command returns tabular rows
and neither a node nor an edge, so the walk over the result collects nothing and
the endpoint answers `{"nodes": [], "edges": []}` with HTTP `200`. That answer is
indistinguishable from a statement that genuinely matched nothing, and it is the
answer every statement that returns no graph element gets from this endpoint — a
`MATCH (n) RETURN count(n)` as much as a `SHOW INDEXES` (see
`WEB.md § Graph Data Endpoint`). A schema listing is obtained from
`rmp graph client`, which returns the rows.

## Query Notifications as Diagnostics

The Cypher engine may attach **advisory notifications** to a query result.
A notification is computed at parse and plan time and is available as soon as the
query has run; it is informational guidance, not an error. The classic example is
a Cartesian-product warning: a `MATCH` with two or more patterns that share no
variable forces the engine to combine every match of one pattern with every match
of the other, which can be expensive and is usually unintended.

Behaviour:

1. `rmp graph client` MUST, after the statement has run, surface on stderr
   exactly the notifications the engine returns for that statement, as a
   human-readable diagnostic line per notification. Groadmap does not generate
   notifications and does not decide which statements carry them; it only surfaces
   what the engine supplies, which may be none.
2. Notifications are surfaced generically: the implementation emits whatever
   notifications the engine returns for the query, whatever their code, severity,
   or category. The set of notifications the engine produces may grow across
   GoGraph versions; this behaviour is not limited to any specific notification
   and does not hardcode the Cartesian-product case.
3. Each emitted diagnostic line is plain text, one line per notification, and
   includes at least the notification's severity, its stable machine-readable
   code, and its description, in a readable form. A representative line for the
   Cartesian-product warning reads:
   `INFORMATION Neo.ClientNotification.Statement.CartesianProductWarning: this query builds a cartesian product between disconnected patterns.`
4. Notifications are advisory and never change the outcome of the command. The
   stdout output is exactly the existing success output for that statement,
   unchanged, whichever of the published shapes it is: the `columns`/`rows` shape
   for a statement that produces columns, `{"ok": true}` for one that produces
   none, and the plan-bearing `columns`/`rows` shape for one written with an
   `EXPLAIN` or `PROFILE` prefix (see `DATA_FORMATS.md § Graph Query Result`,
   `DATA_FORMATS.md § Graph Write Result`, and
   [Query Plans: The EXPLAIN and PROFILE Prefixes](#query-plans-the-explain-and-profile-prefixes)).
   The exit code is unaffected and remains 0 on success.
5. A query that produces no notifications writes nothing extra to stderr.

This is consistent with the existing stderr-diagnostic pattern: notifications use
the same channel as the non-fatal checkpoint diagnostic (see functional
requirement 7 and
[Synchronous Checkpoint on Write](#synchronous-checkpoint-on-write)). One
invocation may therefore emit, on stderr, both any query notifications and, if a
post-commit checkpoint fails, the non-fatal checkpoint diagnostic; neither changes
the success stdout output or the exit code.

The exact GoGraph notification accessor, the notification type, and its field
names are implementation details for `go-developer`; this specification fixes the
behaviour, not the Go API.

The set of notifications that exist is determined entirely by the backing engine.
Groadmap's contract is to surface exactly what the engine returns for the
statement it executed. Whether a notification appears for a given statement
therefore follows the engine's behaviour, and this specification does not promise
that any particular statement will produce one.

## Query Plans: The EXPLAIN and PROFILE Prefixes

A Cypher statement may be written with an `EXPLAIN` or a `PROFILE` prefix. The
engine then captures the query plan it built and carries it beside the ordinary
result, and `rmp graph client` publishes it. A statement written with neither
prefix is unaffected in every respect, and the shape it produces does not change
by one byte.

The two prefixes answer two different questions, and the difference between them
is the whole reason both exist:

| Prefix | What it does | What it returns |
|--------|--------------|-----------------|
| `EXPLAIN` | Plans the statement and executes **nothing** | The statement's own column signature, zero rows, and the plan the engine would have run, carrying the planner's **estimates** |
| `PROFILE` | Executes the statement | The statement's real rows, and the same plan carrying what each operator actually **cost** |

### What each prefix does

1. **`EXPLAIN` executes nothing, and that is a safety property before it is a
   diagnostic one.** `EXPLAIN MATCH (n:Spec) DETACH DELETE n` deletes no node,
   writes no relationship, and appends nothing to the write-ahead log. A caller
   may reach for the prefix to inspect a statement it is unsure of, which is
   exactly the case in which executing the statement would be the worst possible
   answer.
2. **`PROFILE` executes the statement in full**, because a measurement of a run
   that did not happen is not a measurement. Its rows are the statement's own
   rows, unchanged and complete: a caller that prefixed a statement with
   `PROFILE` still asked for its answer.
3. **Both prefixes are recognised without regard to case.** `EXPLAIN` and
   `explain` select the same behaviour, and so does any other mixture of cases;
   the same holds for `PROFILE`. The prefix is part of the engine's grammar
   rather than a token `rmp` scans for, and `rmp graph client` does not inspect
   the statement here any more than it does anywhere else (see
   [What Groadmap Does Not Check](#what-groadmap-does-not-check)).

   **The web graph data endpoint refuses both prefixes, and it recognises them
   through the same grammar.** The node-and-edge document that endpoint answers
   with has no place for a plan, so it asks the pinned engine's own parser
   whether a statement carries a prefix and refuses one that does, without
   sending it. It scans for no token of its own, so what counts as a prefix
   there is exactly what counts as one here. What this section says a prefixed
   statement produces is therefore reachable through `rmp graph client` alone;
   `WEB.md § Query-Bar Error Handling`, rule 12, is canonical for the refusal.
4. **`PROFILE` executes a statement that writes, and applies its writes exactly
   once.** A writing statement carrying the prefix — `CREATE`, `MERGE`, `SET`,
   `REMOVE`, `DELETE` and `DETACH DELETE` among its clauses — runs as it runs
   without the prefix: it commits, its writes are durable before the result is
   acknowledged, and they are applied once, not once to be measured and once
   more. Its output carries the `profile` tree beside the statement's rows, and
   the `counters` member after it, with the same values the statement publishes
   without the prefix (see
   [Write Counters: What a Statement Changed](#write-counters-what-a-statement-changed),
   rule 10). A caller who wants a writing statement's plan without its effect
   uses `EXPLAIN`, which executes nothing (rule 1); `PROFILE` is not a way to
   inspect a write safely, and a caller must not reach for it as one.

   **An earlier pinned engine refused a `PROFILE` of a write, and the caller was
   not told why.** Its Bolt server classified the refusal as a server fault and
   replaced the diagnostic with generic text naming only the session, so the
   invocation failed with `utils.ErrGraphEngine` and exit code 1 and wrote
   nothing. The pinned engine has no such refusal. The change matters to a caller
   in one direction only: a statement that an earlier build refused now writes,
   so a script that relied on the refusal to keep a `PROFILE` of a write
   harmless relied on something that no longer holds.
5. **A writing statement's plan is a logical plan, and it is published as one.**
   A write's operators bind to an open transaction, so there is no physical
   operator tree to walk outside one, and opening one is precisely what `EXPLAIN`
   must not do. `EXPLAIN` therefore captures the logical plan for a writing
   statement and the physical plan for every other. The consequence is visible in
   the published JSON and is specified with the shape rather than hidden: a
   logical plan node names its operator as the plan line reads, with any detail
   already inside that name, and carries neither a separate detail nor an
   estimate (see `DATA_FORMATS.md § Graph Plan Node`).
6. **Neither prefix is accepted on a schema statement.** `CREATE INDEX`,
   `DROP INDEX`, `CREATE CONSTRAINT`, `DROP CONSTRAINT`, `SHOW INDEXES` and
   `SHOW CONSTRAINTS` are not statements the prefix grammar admits, and a
   prefixed one fails to parse. The invocation reports the engine's parse
   diagnostic with `utils.ErrGraphEngine` and exit code 1, exactly as any other
   statement the engine will not parse does (see
   [Schema Failure Classes](#schema-failure-classes)).

### What the client publishes

7. **The plan is published under one of two keys, and never under both.** An
   `EXPLAIN` publishes `plan`; a `PROFILE` publishes `profile`. The split is not
   a stylistic choice and must not be collapsed into one key with a mode flag
   beside it: it mirrors the engine's own two accessors and the two fields the
   Bolt protocol carries for the same purpose, and its effect is that **no reader
   can mistake an estimate for a measurement**. A figure under `plan` is what the
   planner predicted before anything ran. A figure under `profile` is what a run
   cost. A single key would have made the two indistinguishable at exactly the
   moment a reader is deciding whether to trust a number.
8. **A statement carrying either prefix always returns the columns-and-rows
   envelope, and never `{"ok": true}`.** This is the one point at which the
   prefixes depart from the discriminator every other statement obeys. That
   discriminator is whether the statement produces result columns (see
   `DATA_FORMATS.md § Graph Write Result`), and a writing statement that carries
   no `RETURN` clause produces none — so an `EXPLAIN` of one would otherwise
   publish `{"ok": true}`, which is
   the exact object a real, committed write publishes. A caller reading it would
   be told that a statement succeeded in doing something, when the statement did
   nothing at all and the plan it was asked for had been discarded. A prefixed
   statement that declares no result columns therefore publishes an empty
   `columns` array, an empty `rows` array, and its plan.

   **The departure costs nothing in compatibility, and the reason is recorded
   here so that it is not reasoned through again.** The output of a prefixed
   statement has no earlier contract to break: this specification is the only
   place a shape for one is fixed, and the prefixes are admitted by the engine
   the project pins rather than by anything a caller could have relied on
   before. What a consumer may have built against is the output of an
   *unprefixed* statement, and rule 9 leaves that untouched. So the discriminator
   is departed from exactly where no consumer exists, and honoured everywhere one
   might.
9. **A statement carrying neither prefix keeps its current output byte for
   byte.** Neither key appears, and no other member is added, removed, or
   reordered. An existing consumer of `rmp graph client` parses exactly what it
   parsed before and requires no change. This is the
   guarantee rule 8's departure is bounded by, and it is not a courtesy: it is
   what makes the departure safe.
10. **The published plan is the engine's own plan, rendered rather than
    re-derived.** The fidelity that `DATA_FORMATS.md § Graph Client Result`
    requires is not weakened by the plan and is not re-established for it by
    inspection: the plan a client receives over the protocol is mapped back onto
    the engine's own plan representation, exactly as a value crossing the
    protocol is mapped back onto the engine's value model, and one serialisation
    then produces the JSON. Every key the mapping decides therefore carries what
    the engine reported under it, and nothing is recomputed from the rendered
    text.

    The exception is a `profile` tree's `timeNs`, and it is an exception no
    implementation could remove. That key measures the execution that produced
    it, so two runs of one statement measure two durations and both figures are
    correct. An `EXPLAIN` publishes no `timeNs` at all and is identical in every
    byte across two runs, as is any statement carrying neither prefix.
    `DATA_FORMATS.md § Graph Client Result`, rule 5, is canonical for the
    boundary and for what a caller may rely on across it.

    Nothing about the protocol the plan crossed is observable in the published
    JSON. A caller parses the shape this section fixes and learns nothing from it
    about the transport, which is the same opacity the published values are
    under.

### The four honesty rules a reader must not get wrong

The plan's numbers are published under rules that exist because the alternative
in each case is a figure a reader would act on and should not. Each rule is
stated here because it is a property of the diagnostic, not of the encoding;
`DATA_FORMATS.md § Graph Plan Node` fixes which key each rule governs.

11. **A figure nobody counted is omitted, never published as zero.** The engine
    distinguishes an operator whose storage accesses were counted and came to
    zero from an operator whose accesses nobody counted at all, and the published
    JSON keeps that distinction by omitting the key in the second case. A zero
    would be a measurement claim, and the second case has no measurement to
    claim. The engine's own text rendering prints `?` for the same state, for the
    same reason.
12. **A rejection count of zero is published, and its absence means something
    else.** An operator that has a rejection mechanism and rejected nothing
    reports zero, deliberately: a filter that rejected nothing is precisely the
    finding a reader of a slow plan is looking for. Only an operator with no
    rejection mechanism at all omits the key. The asymmetry against rule 11 is
    intended — there, an absent key admits that a figure exists and was not
    counted; here, an absent key states that there is no figure to have.
13. **An operator's time is inclusive of its children.** The figure is the
    wall-clock time attributed to the operator including everything it drew from
    the operators beneath it. A reader who sums the times of a plan's nodes
    double-counts every level of the tree; the root's figure is the one that
    describes the statement. It is published as a whole number of nanoseconds
    rather than as a millisecond value, so that what is published is the integer
    the engine already holds, and the fidelity rule 10 states holds by
    construction rather than by a formatter's conversion (see
    `DATA_FORMATS.md § Graph Plan Node`, rule 12).
14. **The storage-access count is a count of access-path record reads and never
    of property reads.** This is a deliberate divergence from Neo4j, which
    additionally charges one hit per property read, and it is published because a
    caller comparing the two products otherwise concludes that the figure is
    wrong. It is not: it counts a different thing, and it counts that thing
    exactly.

### What is unchanged by a prefix

15. **Notifications are surfaced for a prefixed statement exactly as for any
    other**, and this is one of the things `EXPLAIN` is for: the
    Cartesian-product warning for a disconnected multi-pattern `MATCH` reaches
    stderr without the statement ever running. Notifications remain advisory and
    change neither the stdout output nor the exit code (see
    [Query Notifications as Diagnostics](#query-notifications-as-diagnostics)).
16. **The statement time budget applies unchanged.** A `PROFILE` executes, so it
    can exhaust the budget and be cut like any other statement; an `EXPLAIN`
    plans only, and the budget bounds the planning (see
    [Statement Time Budget](#statement-time-budget)).
17. **An `EXPLAIN` changes nothing on disk beyond what any statement that writes
    nothing changes.** It appends nothing to the write-ahead log, so no
    checkpoint runs and no snapshot is written, which is the rule functional
    requirement 6 already states for every such statement (see
    [What a Statement That Writes Nothing Changes on Disk](#what-a-statement-that-writes-nothing-changes-on-disk)).
18. **The prefix introduces no flag, no subcommand, no sentinel error, and no
    exit code.** It is part of the statement text a caller already supplies
    through `--query` or standard input, and it reaches the engine through the
    path every statement reaches it through.

## Write Counters: What a Statement Changed

A statement that changed the graph reports what it changed. The engine keeps,
for each statement it executes, a set of counters recording the write effects
that were actually applied — nodes and relationships created and deleted,
properties written, labels added and removed, indexes and constraints added and
dropped — and `rmp graph client` publishes them beside the statement's result.
`DATA_FORMATS.md § Graph Query Counters` is canonical for the
published shape, the key set and the omission rules; this section fixes the
behaviour.

**The reason the member exists is that `{"ok": true}` answers a different
question.** It says a statement succeeded, which is worth knowing and is not the
thing a caller writing to a graph most needs to know. Two invocations that both
print it may have created a node and matched an existing one, or deleted a
thousand relationships and deleted none. The counters separate those cases
without the caller having to issue a second, reading statement to find out —
which is the only way it could have found out before, and which reads a graph
that other writers may have changed in the meantime.

Behaviour:

1. **The counters are read after the result has been fully drained and before
   the transaction is committed.** They are accumulated by the write path as the
   statement's operators run, so they are final only once every operator has been
   driven to exhaustion; and the commit is what releases the result, so a read
   after it is a read of something that no longer exists. This is the same window
   in which the query plan and the advisory notifications are taken, and for the
   same two reasons (see
   [Query Notifications as Diagnostics](#query-notifications-as-diagnostics) and
   [Query Plans: The EXPLAIN and PROFILE Prefixes](#query-plans-the-explain-and-profile-prefixes)).
2. **`rmp graph client` publishes them as the graph server reported them.** The
   server that ran the statement returns them with its result, and `rmp graph
   client` publishes them beside that result. The web graph data endpoint does not
   publish them: its document carries nodes and edges only
   (`DATA_FORMATS.md § Graph View Data`). The identity
   `DATA_FORMATS.md § Graph Client Result` requires binds them with no exception:
   they describe the statement and the graph, not the duration of the run, which
   is the one thing that section exempts.
3. **A statement that failed or was rolled back publishes no counters, because
   it publishes nothing at all.** A failing invocation writes nothing to stdout
   (see `DATA_FORMATS.md § Fundamental Principle`), so the question of what its
   counters said does not arise. This holds for every failure class alike: a
   statement the engine refused, one the time budget cut, one whose commit
   failed, and one that lost every attempt of the retry policy against a server.
   The counters live with the statement's own write path, so an abandoned
   statement's counts are discarded rather than carried into the next one.
4. **A statement that changed nothing publishes no counters either, and its
   output is unchanged in every byte.** This covers every read, every `EXPLAIN`
   — which executes nothing — and every write whose effects came to nothing,
   such as a `MERGE` that matched an existing element or a `DELETE` whose
   pattern matched no row. It is what makes the member additive rather than a
   change to the published contract: a consumer that never issues a writing
   statement never sees a byte it did not see before.
5. **The counters count effects, not observability, and this specification
   claims nothing about the second.** A counter is incremented at the point the
   write path applies the change. It is not a statement that the change can
   afterwards be read back, and it must not be read as one:
   [What Groadmap Does Not Check](#what-groadmap-does-not-check) enumerates the
   ways in which a statement that the engine accepted and executed can leave the
   graph other than as its author intended, and publishing a count does not
   remove any of them. What the counters add is a signal where there was none;
   what they do not add is a guarantee that was never there.

### The one figure the protocol carries folded

6. **`propertiesWritten` is one member covering two engine counters, on both
   paths, and the constraint that decides it is the protocol's.** The engine
   counts a property assignment and a property removal separately, following
   openCypher, which names `+properties` and `-properties` as two distinct side
   effects. The Bolt protocol that carries a served result does not: its
   statistics vocabulary has a single properties counter and no counterpart for
   a removal. A result that reached a caller through `rmp graph client` therefore
   arrives with the two already summed, and no second channel exists anywhere in
   the protocol from which the split could be recovered.
7. **The published key is therefore named for the sum, and the fold is not a
   choice this specification can avoid.** Every result crosses the protocol, so
   the split is not available to any caller. Three alternatives were considered
   while a second path still existed, and each failed a requirement this feature
   is under; they are recorded because the reasoning still bears on the name:
   - Publishing the split wherever it happened to be available and the sum
     elsewhere would make one statement publish different key sets at different
     times, which is precisely what `DATA_FORMATS.md § Graph Client Result`
     forbids.
   - Publishing the sum under a key named for an assignment — a
     `propertiesSet` carrying a removal — asserts an effect that did not occur.
     This specification already refuses that trade for a plan's figures, where a
     count nobody took is omitted rather than published as a zero
     ([Query Plans: The EXPLAIN and PROFILE Prefixes](#query-plans-the-explain-and-profile-prefixes),
     rule 11), and the principle does not weaken because the number here happens
     to be convenient.
   - Omitting the property counter entirely leaves a statement whose only effect
     was on properties — every `SET` and every `REMOVE` that touches no label —
     with a change to report and no member to report it in. Its block would be
     present, because the statement changed something, and empty, which
     `DATA_FORMATS.md § Graph Query Counters`, rule 2, does not allow.
8. **What the fold costs, stated plainly, and what it does not.** A caller
   cannot tell, from `propertiesWritten` alone, whether a statement assigned two
   properties, removed two, or did one of each. That is a real loss and it is
   published rather than hidden. What it does not cost is the member's purpose:
   distinguishing a `MERGE` that created from one that matched, a `DELETE` that
   removed nothing from one that removed a thousand, and a schema statement that
   registered an index from one that found it already present, all rest on the
   node, relationship and schema counters, and every one of those crosses the
   protocol faithfully. A caller that must know which of the two property
   effects occurred knows it from the statement it wrote.
9. **The remedy is upstream and is not available here.** Restoring the split
   would require the protocol's statistics map to carry a properties-removed
   figure alongside the one it has — an extension to the wire vocabulary, not a
   change to how Groadmap reads it. Until such a figure exists on the wire, the
   fold is the only arrangement that keeps every requirement in this section and
   in `DATA_FORMATS.md § Graph Client Result` true at the same time: every
   statement crosses the protocol, so there is no route by which the split could
   reach a caller. Should the figure appear, `propertiesWritten` may be replaced
   by the two separate members; nothing in this specification is written so as to
   make that harder than it needs to be.
10. **The counters never appear beside a `plan`, and appear beside a `profile`
    exactly when the profiled statement changed the graph; neither surface has to
    arrange either.** An `EXPLAIN` executes nothing, so it has no applied effect
    to count. A `PROFILE` executes the statement, a writing one included, and
    applies its writes once (see
    [Query Plans: The EXPLAIN and PROFILE Prefixes](#query-plans-the-explain-and-profile-prefixes),
    rules 1 and 4), so a `PROFILE` of a statement that changed the graph carries
    both its `profile` tree and its `counters`, the counters holding exactly what
    the same statement publishes without the prefix, and a `PROFILE` of one that
    changed nothing carries no counters under rule 4. These are the engine's
    outcomes, and this specification records them rather than imposing them;
    `DATA_FORMATS.md § Graph Query Counters`, rule 5, fixes the member order.

## Field Length Limits

A statement writes labels, property keys and property values into two durable
formats, and each format bounds how long a field it will carry. The bounds are
the engine's. This specification does not set them, does not raise them and does
not lower them; what it fixes is what the caller is told when a field exceeds
one, and what Groadmap does next.

**The two formats do not bound a field alike, and that is why this section has
two halves rather than one rule applied twice.** A committed write goes into the
write-ahead log; a checkpoint later folds the committed state into a snapshot
(see [Synchronous Checkpoint on Write](#synchronous-checkpoint-on-write)). The
log bounds a field by the capacity of the length prefix its frame reserves, which
is an encoding limit. The snapshot bounds one by what its own reader is required
to accept, which is an anti-exhaustion control — a reader that allocated for any
length a prefix could express would allocate gigabytes on an untrusted file. The
two are set independently and neither is uniformly the stricter: for a label and
for a property key the log's bound is by far the tighter, and the engine enforces
that same figure on every layer it has, refusing the field as soon as the
statement writes it and before the statement has changed anything, so neither
the commit nor the snapshot's bound is ever reached; for a property value and for a
node key the snapshot's is the tighter by a factor of four, so a field can be
short enough to commit and too long to fold. Such a field is durable, correct,
recoverable and unfoldable at the same time. Rules 6 to 9 exist for exactly that
field, and they are not a wording variant of rules 2 to 5.

**The figures are read from the pinned GoGraph version and are recorded here as
evidence, not as the rule.** They move with the engine, a version bump may move
any of them, and no line Groadmap publishes repeats one from this page: every
published line carries the figure the engine reported for the run that produced
it (see [Dependency Maturity Risk](#dependency-maturity-risk)).

| Field | Write-ahead log, at commit | Snapshot, at checkpoint | Which bound binds |
|-------|----------------------------|-------------------------|-------------------|
| Node or edge label | 65535 bytes | 1 MiB | The log's figure, a sixteenth of the snapshot's, enforced by the engine before the statement changes anything |
| Node or edge property key | 65535 bytes | 1 MiB | The log's figure, a sixteenth of the snapshot's, enforced by the engine before the statement changes anything |
| Index or constraint identifier | 65535 bytes | 64 KiB | Neither: the engine's Cypher parser bounds it far below both |
| Property value, list element, list element count | 4294967295 bytes | 1 GiB | **The snapshot**, at a quarter of the log's bound |
| Node key | 4294967295 bytes, enforced by the node-key codec | 1 GiB | **The snapshot**, at a quarter of the log's bound |
| Labels or properties on one edge-handle record | — | 1 Mi | The snapshot, at a ceiling no graph the engine produces approaches |

**The binding bound for a property value is 1 GiB, and a caller who reads only
the log's figure is misled.** A 2 GiB value is inside the log's bound, so it
commits, and it is acknowledged, durable and recoverable. It is outside the
snapshot's, so from that moment every checkpoint of that graph fails, the
write-ahead log is never folded again and never reclaimed, and it grows for as
long as the value remains. The last column of the table above is therefore the
column that matters when writing, and 1 GiB is the number to write under.

Behaviour:

1. **Groadmap checks no field length, and MUST NOT.** It cannot: a statement's
   fields are the values its expressions produce, so learning them means
   executing the statement, which is what the engine does. A pre-check would have
   to reimplement the engine's evaluator to guess at a bound the engine owns, and
   it would be wrong in the direction that matters — refusing writes the engine
   accepts. This is the same reasoning that puts the write-ahead log, and not the
   statement's text, in charge of whether a checkpoint runs
   ([Synchronous Checkpoint on Write](#synchronous-checkpoint-on-write)). Every
   rule below describes what Groadmap does with a refusal the engine has already
   made.
2. **A statement the engine refuses for an over-long field publishes a line of
   its own on `rmp graph client`.** It carries `utils.ErrGraphEngine` and exit code 1, as an ordinary parse
   or execution failure does, and it is nonetheless not that failure's line. The
   two conditions were otherwise separated only by the engine's diagnostic tail,
   which [Error Handling and Exit Codes](#error-handling-and-exit-codes), rule 2,
   deliberately declines to specify and which a caller therefore cannot lawfully
   match: a caller reading `graph query failed: ` had to parse English to learn
   whether to correct the statement's syntax or to shorten one of its values.
   This is the same defect, and the same remedy, as the statement time budget and
   the exhausted serialisation retry, which each hold a line of their own for the
   same reason (rules 6 and 7 of that section).
3. **What a caller may rely on to recognise the class is `rmp`'s own text, and
   inside the binary the failure code the engine's server assigns.** Externally,
   the fixed prefix of the published line is the whole of the contract:
   `COMMANDS.md § Graph Management` publishes the exact line. Internally, the
   condition reaches `rmp` as a failure the engine's Bolt server has already
   classified from the engine's own sentinels, under one of two codes:
   `Neo.ClientError.Schema.TokenLengthError` for a token — a label, a
   relationship type, a property key or a schema identifier — longer than the
   engine's token limit, and `Neo.ClientError.Data.DataUnsupportedByStoreFormat`
   for any other field a durable format cannot carry. `rmp` recognises the class
   by those two codes and by nothing else, as it recognises the budget class by
   its code. The conflict class is the one exception in the product: its code is
   shared with the revoked snapshot, so the message decides between the two, and
   [Concurrency Inside the Server](#concurrency-inside-the-server), rule 4,
   states why and how a rewording is caught. The field-length class MUST NOT be
   recognised by matching the engine's message text: that text is the engine's
   to reword, a match on it fails silently at the next version bump, and the
   whole point of a code is that it survives the wording.
4. **The published line ends in the engine's diagnostic, and the resulting echo
   is deliberate.** The engine formats every such refusal with the field kind and
   both figures — the length the field occupies and the maximum in force — and
   that is the most useful part of the line, because it names which of the
   statement's fields is at fault and by how much. It follows `rmp`'s own text
   unchanged, untrimmed and **last**, which is where every other published line
   carrying an engine or operating-system diagnostic puts it, and which is what
   lets a test assert the whole of `rmp`'s half and none of the engine's. The two
   halves therefore both say the field is too long, and that repetition MUST NOT
   be tidied away by editing, trimming or re-deriving the engine's half: doing so
   would put `rmp` back to parsing a diagnostic that rule 3 forbids it to match.
   `rmp`'s half accordingly names no field kind of its own — it defers to the
   engine's, which is the only one that knows.
5. **Nothing is written, the store stays usable, and the exit code is
   unchanged.** The refused statement's transaction is rolled back and applies
   nothing, so the graph holds no part of the statement — not the elements it
   created before the over-long field, and not the properties it set on them.
   Measured, an ordinary write submitted immediately after such a refusal
   returned `{"ok": true}` and a following `MATCH` counted it. The refusal adds
   no exit code and moves no condition between sentinels
   ([Constraints](#constraints), rule 5).
6. **A checkpoint the engine refuses for an over-long field is a condition of its
   own, and what separates it from every other checkpoint failure is that it
   cannot heal.** A checkpoint that fails because a disk is full, a permission is
   wrong or a write is interrupted may succeed the next time it runs, and both
   the existing rule and the existing diagnostic are built on that expectation:
   the write succeeded, the log is intact, and the next successful checkpoint
   reconciles the snapshot
   ([Synchronous Checkpoint on Write](#synchronous-checkpoint-on-write), failure
   policy;
   [Durability and Checkpointing in a Long-Lived Process](#durability-and-checkpointing-in-a-long-lived-process),
   rule 7). Here that expectation is false. The field the snapshot refuses is
   committed graph state; every later capture captures the same state, so every
   later checkpoint refuses for the same reason. **The condition is permanent
   until the offending field is removed or shortened.** Nothing in the
   environment changes it, no amount of waiting resolves it, and a diagnostic
   that told the operator the next checkpoint would reconcile the snapshot would
   be telling them to wait for something that will not happen. That is why this
   is a condition of its own and not the general one worded better.
7. **What the failure costs is bounded growth lost, not data.** The engine's
   guard fires while the capture is still being assembled, before any snapshot
   file is written and before the write-ahead log's prefix is truncated. Every
   acknowledged commit therefore remains durable in the log, recovery still
   restores it in full, and the store stays open and usable. What is lost is the
   truncation: the log keeps growing for as long as the offending field is in the
   graph, and every open replays more of it, so recovery time grows with it. That
   is a real and unbounded cost, and it is the reason the condition must be
   reported rather than absorbed — but it is not a durability failure, and a
   diagnostic that read as one would be worse than none.
8. **The checkpoint that returns its error MUST classify it; a failure observed
   without its error MUST NOT pretend to.** Both of the graph server's checkpoints
   return an error to Groadmap: the shutdown checkpoint, and the in-flight fold,
   which Groadmap requests itself
   ([Durability and Checkpointing in a Long-Lived Process](#durability-and-checkpointing-in-a-long-lived-process),
   rules 5 and 9). Each MUST recognise `store/snapshot.ErrFieldTooLong` with
   `errors.Is` and report this condition rather than the general one. A failure
   Groadmap can observe only through the engine's statistics value, which carries
   the last failure as a **rendered string** and not as an error, gives
   `errors.Is` nothing to match, and matching the string is what rule 3 forbids;
   a report built from that value alone stays the general one — with the engine's
   own text inside it, which is where an operator reads the kind. This is a limit
   of what the engine exposes; it is stated as one rather than closed by a text
   match, and it is the boundary an implementation MUST observe rather than work
   around.
9. **The report says what is safe, what did not happen, that it will not happen
   again, and what to remove.** Wherever rule 8 requires the classification, the
   diagnostic MUST carry four things: that every acknowledged commit is still
   durable and recovery still restores it; that the log was not folded, and that
   the log therefore grows and the next open replays more of it; that the
   condition will persist through every later checkpoint while the field remains;
   and that the remedy is to shorten or remove the offending field with a
   statement. The last two are what make this report different from every other
   checkpoint diagnostic, all of which describe a condition the operator waits
   out or repairs in the environment. They are also what makes the report worth
   emitting more than once: the log still holds the unfolded bytes after a
   refused fold, so the server attempts the fold again at **every due instant**
   of its cadence and at shutdown, every attempt refuses, and the diagnostic
   recurs with each
   ([Durability and Checkpointing in a Long-Lived Process](#durability-and-checkpointing-in-a-long-lived-process),
   rules 4 and 9). A record that recurred at every attempt saying only that a
   checkpoint had failed would train an operator to ignore the one message that
   names an unbounded, permanent cost. **No literal for these diagnostics is
   published in this specification or in `COMMANDS.md`.** Each is a log record
   on the server's own stderr
   ([Server Diagnostics on Stderr](#server-diagnostics-on-stderr)) and not a line
   any invocation returns: the write whose commit made the fold owed has already
   been acknowledged to its client with its normal result and exit code 0
   ([Synchronous Checkpoint on Write](#synchronous-checkpoint-on-write), failure
   policy), so no report is an error line and none belongs in the error tables
   that `COMMANDS.md § Published Error Strings Are Exact` governs. What is fixed
   is the content above, not the wording.
10. **Two neighbouring refusals are outside this class, and an implementation
    MUST NOT fold them in.** A node key longer than the write-ahead log's
    unsigned 32-bit prefix is refused by the engine's node-key codec, which does
    not wrap the engine's field-length sentinel; it reaches the caller through the
    ordinary parse-or-execution line of
    [Error Handling and Exit Codes](#error-handling-and-exit-codes), rule 2. An
    assembled write-ahead-log frame over the engine's frame ceiling — which a
    single list property of many individually-legal elements can reach without
    any one of them being over-long — is refused by the log's framer under a
    sentinel of its own, and reaches the caller the same way. The engine's server
    gives neither of them either of the two codes of rule 3. Both are genuine
    length refusals in spirit; neither is this class, because the class is
    defined by the code `rmp` matches and not by the shape of the complaint.
11. **A schema identifier does not reach the write-ahead log's bound.** The
    engine's Cypher parser bounds an index or constraint name, label and property
    far below 65535 bytes at the point the statement is parsed, so a schema
    statement meets that bound first and is refused there, with its own message
    and as an ordinary engine refusal (see
    [Schema Failure Classes](#schema-failure-classes)). The field kinds a Cypher
    statement can drive into rule 2's refusal are therefore a node or edge label
    and a node or edge property key — the two a caller writes in a pattern.
12. **What is checkable end to end, and what is not.** The 65535-byte bound on a
    label and on a property key is reachable from a statement that fits inside
    the maximum query length, so rule 2's refusal, rule 5's intact store and the
    published line are all drivable against the compiled binary, and
    [Acceptance Criteria](#acceptance-criteria) 68 and 69 drive them. The bounds
    that govern a property value are not, in either format: a literal of a
    gigabyte does not fit inside the maximum query length, and a regression test
    cannot materialise a field of that size at all — one that tried would measure
    the machine rather than the product. Rules 6 to 9 are therefore not drivable
    end to end either, since the only way to a refused checkpoint is a field of
    that size. Their coverage lives in two places instead, and this specification
    says where rather than implying an end-to-end check exists. The engine's own
    suite covers each guard at the boundary of its own constant, which is where
    that coverage belongs, because the constants are the engine's. Groadmap's
    coverage is of the classification alone, driven with a fabricated error that
    wraps the engine's sentinel: what Groadmap owns on this path is the decision
    of which line or which diagnostic to publish, and that decision is testable
    without a field of any particular size. Criterion 70 fixes that division and
    forbids a criterion that attempts the field itself.
13. **The published line is reachable through `rmp graph client` at the pinned
    engine, through the failure code the engine's server assigns, and it is a line
    of that surface alone.** Every statement runs inside
    `rmp graph serve` and every result crosses a Bolt connection, so what a
    caller can be told about this refusal is what that connection carries. The
    engine's Bolt server classifies the refusal as a **client** fault, under a code
    that belongs to this condition alone — one for an over-long token and one for
    any other over-long field (rule 3) — and forwards the engine's diagnostic
    unchanged, so the line `rmp` publishes carries both the class, in `rmp`'s
    half, and the field kind and both figures, in the engine's. The engine also
    logs the diagnostic in full, under the same session, as a record of the kind
    [Server Diagnostics on Stderr](#server-diagnostics-on-stderr), rule 1,
    governs.

    **An earlier pinned engine did not separate the condition, and the line was
    then unreachable.** That engine's server gave the refusal the code it also
    gave every other argument the engine refused — a numeric argument out of
    range, for one — so neither the code nor anything else that crossed the
    connection told the class apart, and the caller read the ordinary
    parse-or-execution line of
    [Error Handling and Exit Codes](#error-handling-and-exit-codes), rule 2, ending
    in the engine's diagnostic. The line stayed published, as not yet reachable,
    because the remedy belonged in the engine and was small: a code of the
    condition's own. The pinned engine supplies it, so the client reaches the line
    through the code-matching it already uses for the conflict and the budget
    classes, and `rmp graph client` writes the line. A store restored
    for an earlier engine ([Graph Store Format Migration](#graph-store-format-migration),
    rule 12) is served by that engine's server again, and against it the caller
    reads the parse-or-execution line again; the sentinel and the exit code are the
    same either way.

    **What is unaffected by which engine serves the statement.** The sentinel is
    `utils.ErrGraphEngine` and the exit code is 1; nothing is written and the store
    stays usable (rule 5); no condition moves between sentinels and no exit code is
    added.

    **Groadmap MUST NOT widen the match to recover the class some other way.** A
    code that the engine's server also gives to refusals that are not an over-long
    field — the argument-error code above, for one — MUST NOT select this line,
    because publishing it for every argument error would publish it for refusals
    that are not this condition; and matching the forwarded text is what rule 3
    forbids. The two codes rule 3 names are the whole of the match.

    **The web graph data endpoint publishes no field-length line, and answers this
    class as an execution failure.** A statement the query bar sends that the
    engine refuses for an over-long field is answered HTTP `400 Bad Request` with
    `kind` `execution`, and its `error` is `query failed to execute: ` followed by
    the engine's diagnostic — the same diagnostic that ends the CLI's line — exactly
    as for any other statement that fails in the engine
    (`WEB.md § Query-Bar Error Handling`, rules 2, 4 and 7). The endpoint's `kind`
    set is closed and holds no field-length class, so the class is told apart there
    by the diagnostic's text alone, which is for the user to read and for no
    program to match.

    **No identity is broken by this.** The identity
    [Functional Requirements](#functional-requirements), rule 16, and
    `DATA_FORMATS.md § Graph Client Result` fix binds a statement's success output
    and exit code, not the error text each surface writes, and with one path every
    caller of `rmp graph client` reads the same line.

## Error Handling and Exit Codes

Graph subcommands use the exit-code mapping defined in
`ARCHITECTURE.md § Error Handling` and `ARCHITECTURE.md § Exit Codes`. They
introduce no exit code of their own.

They do carry three sentinels of their own, `utils.ErrGraphEngine`,
`utils.ErrGraphStore` and `utils.ErrGraphServer`, all three mapping to exit
code 1. `ARCHITECTURE.md § Sentinel Error Catalogue` is canonical for what each
one means and for why the three are kept apart; the table below assigns every
condition a graph subcommand can reach to a sentinel, and every graph failure
among them to one of those three. No graph failure carries `utils.ErrDatabase`:
the only database a roadmap has is its `project.db`, which no graph operation
reads or writes ([Constraints](#constraints), rule 2).

One row of the table is not a graph failure at all. A read of standard input that
fails carries `utils.ErrIO`, because what failed is the stream the statement was
to arrive on and not the graph: neither the store nor a server has been touched at
that point, and the statement does not yet exist. It is listed here because
`graph client` can reach it, and a table that claims to assign every condition a
graph subcommand can reach would be incomplete without it.

| Condition | Sentinel | Exit code |
|-----------|----------|-----------|
| No roadmap selected and none provided via `-r` | `utils.ErrNoRoadmap` | 3 |
| Selected roadmap does not exist, which includes a roadmap home path that is not a directory (see rule 10 below) | `utils.ErrNotFound` | 4 |
| The roadmap name given to `-r` / `--roadmap` is a form `COMMANDS.md § Existing Roadmap Name Resolution` refuses | `utils.ErrValidation` | 6 |
| No query supplied: `--query` absent and standard input empty, whitespace only, or a terminal; or `--query` present with an empty, whitespace-only, or absent value (see [Cypher Input Source and Precedence](#cypher-input-source-and-precedence)) | `utils.ErrRequired` | 2 |
| `graph client` receives a positional argument, a bare Cypher query included; it accepts none (see [No Positional Query: A Stray Token Is Refused](#no-positional-query-a-stray-token-is-refused)) | `utils.ErrInvalidInput` | 2 |
| Query longer than the maximum query length of 1 MiB, from either source (see [Maximum Query Length](#maximum-query-length)) | `utils.ErrValidation` | 6 |
| The query was to come from standard input and the read of the stream itself failed (see [Bounded Standard-Input Read](#bounded-standard-input-read)) | `utils.ErrIO` | 1 |
| Cypher fails to parse or execute in the engine, a schema statement included (see [Schema Failure Classes](#schema-failure-classes)) | `utils.ErrGraphEngine` | 1 |
| A label, relationship type or property key the statement writes is longer than the engine's token limit, or another field it writes is longer than a durable format can carry, and the engine refuses the statement (see [Field Length Limits](#field-length-limits)) | `utils.ErrGraphEngine` | 1 |
| The statement exhausts the statement time budget and is cancelled (see [Statement Time Budget](#statement-time-budget)) | `utils.ErrGraphEngine` | 1 |
| Every attempt of the client's retry policy loses a serialisation conflict against a graph server (see [Concurrency Inside the Server](#concurrency-inside-the-server), rule 9) | `utils.ErrGraphEngine` | 1 |
| Every attempt of the client's retry policy meets a revoked snapshot: the server refuses a read-only statement because concurrent writes outpaced it (see [Concurrency Inside the Server](#concurrency-inside-the-server), rules 3, 4 and 9) | `utils.ErrGraphEngine` | 1 |
| A statement that commits in batches, through `CALL { ... } IN TRANSACTIONS`, stops before completing; the batches committed before the failure remain committed (see rule 13 below) | `utils.ErrGraphEngine` | 1 |
| The result the statement returns exceeds the received result ceiling of 256 MiB, so the client stops receiving it and publishes nothing of it (see [Received Result Ceiling](#received-result-ceiling), and rule 14 below) | `utils.ErrGraphEngine` | 1 |
| A single message of the statement's answer, in practice one row of its result, exceeds the protocol library's limit on one message or its decoder's budget for one message, so the client closes the connection and publishes nothing of the result (see [Received Result Ceiling](#received-result-ceiling), rule 4, and rule 15 below) | `utils.ErrGraphEngine` | 1 |
| `graph serve` cannot open, recover, read, or write the graph store, or cannot create its directory (I/O or corruption), or cannot bring the graph directory or an entry below it to the mode `0700` or `0600` it requires (see [Persistence Layout](#persistence-layout), rule 4) | `utils.ErrGraphStore` | 1 |
| `graph serve` recovers the graph store without an error, but the recovery reports that it did not replay the log cleanly; the write-ahead log is left unchanged and the store is not served (see [Concurrency and Recovery](#concurrency-and-recovery), and rule 11 below) | `utils.ErrGraphStore` | 1 |
| `graph serve` finds the graph store in an earlier on-disk format and cannot complete the backup that must precede its conversion; the store is neither opened nor converted (see [Graph Store Format Migration](#graph-store-format-migration), rule 7) | `utils.ErrGraphStore` | 1 |
| `graph serve` cannot bring the data directory `~/.roadmaps/` or the roadmap home directory `~/.roadmaps/<name>/` to `0700`, or cannot verify it (see [Server Startup](#server-startup), step 1) | `utils.ErrIO` | 1 |
| `graph serve` finds the graph store's exclusive lock still held when the bounded wait is exhausted, so another server is likely already running for the roadmap (see [Lock Contention](#lock-contention), rule 3) | `utils.ErrGraphStore` | 1 |
| The roadmap's socket answers but no server can be reached through it, or the connection fails for a reason other than the socket being absent or refusing (see [Server Resolution](#server-resolution)) | `utils.ErrGraphServer` | 1 |
| The connection to a server is lost after the statement has been sent, other than by the client's own close on a message larger than it accepts (see [Server Resolution](#server-resolution), rule 4) | `utils.ErrGraphServer` | 1 |
| A server does not answer within the caller's backstop deadline (see [Server Resolution](#server-resolution), rule 7) | `utils.ErrGraphServer` | 1 |
| `graph client` finds no server listening for the selected roadmap (see [The Bolt Client](#the-bolt-client)) | `utils.ErrGraphServer` | 1 |
| A resolved socket path is longer than the platform's bound, whether derived from the roadmap or supplied through `--socket` (see [Socket Path Length](#socket-path-length)) | `utils.ErrGraphServer` | 1 |
| `graph serve` cannot bind its socket, or a live server already answers on the resolved socket (see [Server Startup](#server-startup)) | `utils.ErrGraphServer` | 1 |
| The engine fail-stops while `graph serve` is serving: a statement is refused with the engine's fail-stop error, and the server shuts down (see [Server Diagnostics on Stderr](#server-diagnostics-on-stderr), and rule 12 below) | `utils.ErrGraphServer` | 1 |
| Successful execution, and a server stopped by `SIGINT` or `SIGTERM` after a graceful shutdown | — | 0 |

Rules:

1. **The maximum query length is the only condition on which Groadmap refuses a
   statement's content, and it is the only cause of exit code 6 a statement can produce.**
   Exit code 6 remains the CLI's validation class and is reached from other
   commands for their own reasons (see `ARCHITECTURE.md § Exit Codes`); within the
   graph feature the over-long query is its single cause on a statement. The one
   other cause of exit code 6 on the two graph subcommands is not about a
   statement at all: a roadmap name that is a form
   `COMMANDS.md § Existing Roadmap Name Resolution` refuses is refused with exit code 6 by both,
   exactly as by every subcommand that takes `-r`, and that section is canonical
   for it. The three refusals that
   precede the engine are all decided by `graph client` before it resolves the
   roadmap or reaches any server: the
   stray-positional refusal (exit code 2), the missing-query refusal (exit
   code 2) and the maximum-length refusal (exit code 6), all three stated in
   [Cypher Input Source and Precedence](#cypher-input-source-and-precedence). A
   statement refused by any of the three never reaches the engine and changes
   nothing. The stray-positional refusal is settled while the arguments are still
   being read, so it precedes the maximum-length refusal always; against the
   missing-query refusal it does not, because a `--query` whose value is absent
   is settled in the same left-to-right pass and the earlier token wins (see
   [No Positional Query: A Stray Token Is Refused](#no-positional-query-a-stray-token-is-refused),
   rule 4).
2. A Cypher parse or execution failure reported by the engine is wrapped as
   `utils.ErrGraphEngine` (exit code 1). The sentinel names the engine because
   the engine is what refused the statement, and because the action it calls for
   is to correct the statement rather than to touch anything else. The message
   carries a fixed prefix and then the engine's diagnostic text;
   `COMMANDS.md § Graph Management` publishes the exact line, and the engine's
   half of it is not specified there or here.
3. Errors are written as plain text to stderr and carry the standard AI-agent
   hint (see `HELP.md § Error message format`).
4. The graph feature introduces no new exit codes, and MUST NOT. Its three
   sentinels all map to exit code 1, the code the graph subsystem returned for
   every one of these conditions before the sentinels existed, so a consumer that
   branches on an exit code sees no change. A further sentinel, if one is ever
   needed, MUST be added following the procedure in
   `ARCHITECTURE.md § Adding New Error Types`, and MUST map to a code the
   catalogue already publishes. The dedicated graph server and its client add no
   code either: every failure either of them can produce is carried by a sentinel
   this table names, and
   `ARCHITECTURE.md § Exit Codes of the Graph Server and Client` enumerates the
   codes each subcommand can return.
5. **A statement that the engine executes, and that does the wrong thing quietly,
   carries exit code 0 and no diagnostic.** Every hazard listed in
   [What Groadmap Does Not Check](#what-groadmap-does-not-check) reaches the
   caller as a success, because that is what the engine reports. No exit code in
   the table above distinguishes them, and none is added to: an exit code that
   claimed to would require the inspection this specification does not perform.
6. **A statement the time budget cuts fails in the same class and publishes a
   line of its own.** It carries `utils.ErrGraphEngine` and exit code 1, as rule
   2's engine failures do: the statement had reached the engine and was running
   there when the budget cut it, and the action the caller must take is on the
   statement. It introduces no new exit code (see
   [Constraints](#constraints), rule 5). Its message is not
   rule 2's message: the whole of it is `rmp`'s own text, it names the budget that
   was exceeded, it states that nothing was written, and it says what to do about
   it. `COMMANDS.md § Graph Management` publishes the exact line, and
   [Statement Time Budget](#statement-time-budget) states the behaviour behind it.
7. **An exhausted serialisation retry fails in the same class and publishes a
   line of its own too.** It carries `utils.ErrGraphEngine` and exit code 1, as
   rule 2's engine failures and rule 6's budget exhaustion do, and for the same
   reason: the statement reached the engine and the engine's transaction manager
   refused every attempt of it. It carries the engine's sentinel even though the
   statement is valid, because what failed is this execution of it and the action
   the caller must take is still on the statement — run it again. It introduces
   no new exit code. Its message is neither rule 2's nor rule 6's. The whole of it is `rmp`'s own text;
   it names the contention rather than the statement, it states that nothing was
   written, and it names the remedy — run the statement again, and spread
   concurrent writes across distinct nodes. Every statement is now executed by a
   server, so this condition is reachable for any statement rather than for a
   subset of them; it was unreachable while a caller could run its own single
   transaction in its own process (see
   [Concurrency and Recovery](#concurrency-and-recovery)).
   `COMMANDS.md § Graph Management` publishes the exact line, and
   [Concurrency Inside the Server](#concurrency-inside-the-server) states the
   behaviour behind it.

   **A retry exhausted on revoked snapshots belongs to this rule and publishes a
   second line.** The engine's server reports a revoked snapshot under the code
   it gives a lost conflict, the client retries both under the same policy, and
   it tells them apart by the message alone
   ([Concurrency Inside the Server](#concurrency-inside-the-server), rules 3
   and 4). The failure carries `utils.ErrGraphEngine` and exit code 1, for the
   reason the conflict does: the statement reached the engine, and the engine
   refused every attempt of it. It introduces no new exit code. Its message is
   not the conflict line: the whole of it is `rmp`'s own text; it names the
   revoked snapshot rather than the statement or a contending writer, it states
   that nothing was written, and it names the remedy — run the statement again,
   narrow the read, or run it when writes are quieter.
   `COMMANDS.md § Client Error Cases` publishes the exact line.

8. **An over-long field fails in the same class and publishes a line of its own
   too, and it is the fourth that does.** It carries
   `utils.ErrGraphEngine` and exit code 1, as rule 2's engine failures, rule 6's
   budget exhaustion and rule 7's exhausted retry do: the statement reached the
   engine, and the engine refused to make it durable. It introduces no new exit
   code. Its message is none of the other three's. Unlike rule 6's and rule 7's,
   it is **not** wholly `rmp`'s own text: `rmp` writes the class, the statement
   that nothing was written and the action to take, and then ends the line with
   the engine's diagnostic, because that diagnostic names which field is at fault
   and by how much and no text `rmp` could write would know that. What `rmp`'s
   half supplies is the class — the thing rule 2's line could not distinguish. `COMMANDS.md § Graph Management` publishes the exact line, and
   [Field Length Limits](#field-length-limits) states the behaviour behind it,
   including the second half of the condition that reaches the caller as a
   diagnostic on a successful invocation rather than as an error at all, and
   including how the line is reached: the engine's Bolt server forwards the
   diagnostic under a code that belongs to this condition alone, and `rmp`
   recognises the condition by that code
   ([Field Length Limits](#field-length-limits), rules 3 and 13).
9. **A failed statement leaves the graph's content as it found it, including a
   statement that had created a relationship between two nodes already joined in
   the same direction.** The one statement this rule does not cover is a statement
   that commits in batches, whose committed batches outlive its failure by design
   (rule 13). The engine undoes such a relationship by its own
   identity, so the pair's pre-existing relationships keep their type and every
   property they held. Measured at the pinned engine, for a statement that creates
   a relationship between two nodes already joined in that direction and then
   fails — through an evaluation error, a property value the engine refuses, and
   the statement time budget — every relationship of the pair reads back as it did
   before the statement ran, and the lines of rules 6, 7 and 8, which say that
   nothing was written, are true of the graph's content.

   **The rule is kept, under its number, because an earlier pinned engine broke
   it.** That engine left one of the pair's pre-existing relationships replaced by
   the relationship the failed statement was creating, carrying the new type and
   no properties, while reporting the failure with those same lines; a checkpoint
   made the replacement permanent. A store restored for that engine
   ([Graph Store Format Migration](#graph-store-format-migration), rule 12) is
   served by it with that defect again, and a caller of such a server that needs
   certainty reads the node pair back after any failure of a statement that
   creates a relationship. The rule is re-measured whenever the pin moves (see
   [Dependency Maturity Risk](#dependency-maturity-risk), mitigation 3).

   **"Nothing was written" speaks of the graph's content, and not of every byte
   in the store.** A failed or cut statement that had created nodes before it
   failed can leave the engine's node-identifier reservations in the write-ahead
   log, and the identifiers those reservations describe stay reserved across a
   restart and later folds
   ([Durability and Checkpointing in a Long-Lived Process](#durability-and-checkpointing-in-a-long-lived-process),
   rule 8). Neither changes a node, a relationship, a property, a label, an index
   or a constraint.

10. **A roadmap exists, for both graph subcommands, only when its home is a
    directory that holds `project.db`.** `rmp graph serve` and `rmp graph client`
    each refuse a roadmap that does not exist, at the step at which they resolve
    the roadmap, with `utils.ErrNotFound`, exit code 4, and the not-found line
    `COMMANDS.md § Graph Management` publishes for it.
    Three shapes of `~/.roadmaps/<name>` are a roadmap that does not exist: no
    entry of that name; a directory that holds no `project.db`; and an entry that
    is neither a directory nor a symbolic link, such as a regular file. The third
    is not a failure of the filesystem and not a server that cannot be reached: a
    regular file where a roadmap home would be is refused with the same line, the
    same exit code and at the same point as a name under which nothing exists.
    `rmp graph serve` therefore creates no directory in its place and reaches none
    of the later steps of [Server Startup](#server-startup), and `rmp graph client`
    probes no socket beneath it. A symbolic link at that path is not covered by
    this rule: it is refused as `ARCHITECTURE.md § Directory Structure` requires
    for a roadmap home that is a symbolic link. The name is matched against the
    listing of `~/.roadmaps/` byte for byte, letter case significant, so a name that
    differs from a roadmap's only in letter case is a name under which no entry
    exists (`COMMANDS.md § Existing Roadmap Name Resolution`). The definition is the CLI-wide one
    of `COMMANDS.md § Roadmap Selection (Always Required)`, which every other
    roadmap-scoped subcommand applies in the same way.
11. **A recovery that was not clean ends the start with a line of its own.** It
    carries `utils.ErrGraphStore` and exit code 1, because what failed is the
    store on disk and what the operator must act on is that store; the statement
    is not involved, since no statement has been accepted. It is not the
    open-or-recovery line: that line reports a recovery that returned an error,
    and this one a recovery that returned none and still did not replay the log
    cleanly, which is the case a server would otherwise have opened for writing.
    The exact line is:

    ```
    Error: graph store error: graph store recovery was not clean; the write-ahead log was left unchanged and the store was not served: <detail>
    ```

    `<detail>` is the recovery's own account of the damage, the engine's text and
    not specified here. Nothing precedes the line on stdout: the socket is not
    announced. [Concurrency and Recovery](#concurrency-and-recovery) states the
    behaviour behind it.
12. **A fail-stopped engine ends the server with a line of its own.** It carries
    `utils.ErrGraphServer` and exit code 1. It does not carry
    `utils.ErrGraphEngine`, whose action is to correct the statement: the
    statement that met the fail-stop is not at fault, every later statement would
    be refused alike, and the action this failure calls for is to restart the
    server, which rebuilds the engine's indexes from the store. Once the
    condition is recognised the server starts no further checkpoint, and its
    shutdown skips the shutdown checkpoint, so no index payload is written from
    the undefined state; every acknowledged commit is already durable in the
    write-ahead log. The whole line is `rmp`'s own text:

    ```
    Error: graph server error: the graph engine fail-stopped and refuses every statement; the server has shut down. Restart rmp graph serve to rebuild the indexes from the store.
    ```

    The client whose statement met the fail-stop is not given this line: it
    receives the engine's refusal as a statement failure, under rule 2.
    [Server Diagnostics on Stderr](#server-diagnostics-on-stderr) states the
    behaviour behind it.
13. **A statement that commits in batches may fail after committing some of
    them, and its failure says so.** The engine accepts
    `CALL { ... } IN TRANSACTIONS [OF n ROWS]` in a statement sent outside an
    explicit transaction, which is how every Groadmap surface sends a statement,
    and Groadmap accepts it as it accepts every statement the engine accepts. Each
    batch commits as a transaction of its own, before the next one starts. A
    failure in a batch rolls that batch back and stops the statement; every batch
    committed before it stays committed and durable. Such a statement is therefore
    **not atomic**, and the failure of one is the one failure after which the
    graph's content is not as the statement found it (rule 9).

    It carries `utils.ErrGraphEngine` and exit code 1, as rule 2's engine failures
    do: the statement reached the engine and the engine stopped it. It introduces
    no new exit code. It is recognised by the failure code the engine's server
    gives this condition and no other, and never by the diagnostic's text. That
    code is classified ahead of the cause of the failure, so a batch that exhausts
    the statement time budget, loses a serialisation conflict, or writes a field
    too long for a durable format arrives under it, and the lines of rules 6, 7
    and 8 — each of which says that nothing was written — are never written for a
    statement that commits in batches.

    **The statement is never retried.** The code is not the serialisation-conflict
    code, so the client's retry policy
    ([Concurrency Inside the Server](#concurrency-inside-the-server), rule 4)
    does not engage, and the client MUST NOT retry it on any other ground: a retry
    would apply the committed batches a second time.

    **The line reports the committed batches whenever the engine transmits their
    number, and the pinned engine transmits it for every cause.** The failure
    crosses the protocol as a code and a message. For every cause of the failure,
    the message the pinned engine's server forwards begins with the engine's own
    description of it, which names the batch that failed — or states that the
    failure came after the last batch — and states how many earlier batches
    remain committed, and continues with the cause, sanitised as the server
    sanitises every failure: a cause internal to the engine is replaced by a
    generic message naming the server session and nothing else. The client
    writes one of two lines, both of them `rmp`'s own text up to the engine's
    diagnostic, which ends each line so that the cause, or the session a generic
    cause names, can be found in it:

    - when the forwarded diagnostic states the number of batches that remain
      committed, the line states that number, and says that the statement
      stopped before completing and was not retried; against the pinned engine
      this is the line written;
    - when it does not, the line states that some batches may have been committed
      before the failure and that their number is unknown, and says the same of
      completion and retry. This line is the fallback for a diagnostic that
      carries no description in the form the client reads — an engine that
      reworded or withheld it.

    Each line tells the caller to read the graph back before running the statement
    again. The number is taken from the forwarded diagnostic and from nothing
    else, and a diagnostic that does not state it in the form the client reads
    selects the second line, so a reworded diagnostic can withhold the number but
    can never make the client report a wrong one. `COMMANDS.md § Graph Management`
    publishes both exact lines.
14. **A result over the received result ceiling fails in the same class and
    publishes a line of its own.** It carries `utils.ErrGraphEngine` and exit
    code 1. The client, and not the engine, stopped the statement's result, but
    the sentinel follows the action the failure calls for rather than the party
    that detected it: the server and the connection were healthy, and what the
    caller must act on is the statement, by bounding the rows it returns or
    narrowing what each row carries. `utils.ErrGraphServer` would point at the
    server or the `--socket` path, neither of which is at fault. It introduces no
    new exit code. The whole line is `rmp`'s own text: it names the ceiling and
    its figure, states that nothing was printed and that any change the statement
    made was committed, and names the remedy — add a `LIMIT`, or narrow the
    `RETURN`. It never states that nothing was written, because a writing
    statement has committed before its first row is returned
    ([Received Result Ceiling](#received-result-ceiling), rule 7).
    `COMMANDS.md § Client Error Cases` publishes the exact line.
15. **A single row larger than the client accepts in one message fails in the
    same class and publishes a line of its own.** It carries
    `utils.ErrGraphEngine` and exit code 1, for rule 14's reason: the server
    and the connection were healthy until the client closed the connection
    itself, and what the caller must act on is the statement, by narrowing what
    its rows carry. It is not reported as a lost connection with an unknown
    outcome, under `utils.ErrGraphServer`, because neither half of that report
    would be true: the connection was closed by this side, and the outcome is
    known — the statement ran, and any change it made was committed before its
    first row was returned ([Received Result Ceiling](#received-result-ceiling),
    rule 7). It introduces no new exit code. It is recognised by matching the
    protocol library's error, through `errors.Is`, against the chunk reader's
    message-too-large sentinel and the decoder's decoded-memory sentinel, and
    never by the error's text; it is not retried, under the retry policy or
    otherwise. Its message is a hybrid line, as rule 8's is: `rmp` writes the
    class, states that nothing was printed and that any change the statement
    made was committed, and names the remedy — narrow the `RETURN` to fewer or
    smaller values — and then ends the line with the library's own error text,
    because that text states which limit was met and by how much, and no text
    `rmp` could write would know it. The remedy names no `LIMIT`, because a
    `LIMIT` bounds the number of rows and one row is at fault. It is not the
    ceiling's line either: that line names a figure the result did not reach
    and a `LIMIT` that would not clear the failure. Raising either limit is not a remedy
    Groadmap offers: no flag, environment variable or request parameter
    changes them on either surface
    ([Received Result Ceiling](#received-result-ceiling), rule 4).
    `COMMANDS.md § Client Error Cases` publishes the exact line.

## The Dedicated Graph Server

`rmp graph serve` turns a roadmap's knowledge graph into a service. It opens that
roadmap's store once, holds it for the life of the process, and answers Cypher
statements over a Unix domain socket until it is told to stop. `rmp graph client`
is its counterpart: a client that sends one statement to a running server and
prints what comes back. The command-line contract for both — every flag, its
default, and its failure — is `COMMANDS.md § Graph Management`. This section is
canonical for what the server is, what it guarantees, and what it does not.

**The protocol is Bolt version 5, and the server is the engine's own.** Groadmap
defines no protocol. It builds the same engine every other surface builds (see
[Engine Constructor by Path](#engine-constructor-by-path)), hands that engine to
GoGraph's Bolt server, and gives the server a listener. Sessions, explicit
transactions, statement timeouts, transaction quotas, and result streaming are the
engine's rather than Groadmap's, and this specification fixes only the values
Groadmap chooses and the behaviour Groadmap adds around them.

**The transport is a Unix domain socket and nothing else.** The server binds no
network port, on loopback or anywhere else, and no flag exists to make it. Access
control is therefore the filesystem's, and it is the whole of the access control
there is (see [Socket Path and Permissions](#socket-path-and-permissions)).

**The server is the only process that opens the store, and that is what the lock
now means.** A server holds the store's exclusive advisory lock for its whole
process lifetime, which is a hold no finite wait can be sized against. No surface
that reaches the graph takes that lock: `rmp graph client` and the web graph data
endpoint reach the graph
by resolving the roadmap's socket and sending the statement to the server, and
neither has a second way in. With no server listening, each reports that the graph
is unavailable rather than opening the store. That rule is stated once, in
[Server Resolution](#server-resolution), and both surfaces follow it rather than
restating it. The lock therefore has one remaining role, and it is not a queue: it
admits one server per roadmap (see [Lock Contention](#lock-contention)).

**A roadmap's graph comes into being when a server first opens it.** `rmp graph
serve` creates the roadmap's graph directory when there is none, so starting a
server is both the first step and the only step in bringing a graph into existence
(see [Server Startup](#server-startup), step 1, and
[Persistence Layout](#persistence-layout), rule 2). An operator's first use of the
graph for a roadmap is therefore `rmp graph serve -r <name>`, followed by
`rmp graph client -r <name> --query "<cypher>"` against the server it started.

### Socket Path and Permissions

The socket for roadmap `<name>` is `~/.roadmaps/<name>/graph.sock`. It sits in the
roadmap's home directory, beside `project.db` and the `graph/` store directory,
and not inside `graph/`: the contents of that directory belong to GoGraph, and
`write.lock` is the single entry in it Groadmap owns (see
[Persistence Layout](#persistence-layout), rule 5).

1. **The default path is derived from the roadmap and from nothing else.** Every
   surface that resolves a socket derives it the same way, so a caller and a
   server that name the same roadmap name the same socket without either being
   told a path.
2. **The `--socket` flag overrides that derivation on the two subcommands that
   publish it**, `graph serve` and `graph client`. The web graph
   data endpoint publishes no such flag and has nowhere to receive one, so it
   resolves the derived path and only the derived path. What follows from that
   asymmetry is stated in
   [Serving on a Non-Default Socket](#serving-on-a-non-default-socket).

   **The flag names a socket; it does not name a path through the product.** It
   changes which socket an invocation looks at, and nothing about what happens
   once it has looked. For `graph client`, a server answering there takes the
   statement, and a path that is absent or refuses is reported as no server
   listening, exactly as the derived path is: the invocation exits with code 1,
   writes `Error: graph server error: no graph server is listening on <socket>`
   with `<socket>` the absolute path the flag's value expands to (see
   [Socket Path Length](#socket-path-length), rule 1), writes nothing to
   stdout, and opens no store (see the two **Not served** states of
   [Server Resolution](#server-resolution), and
   `COMMANDS.md § Graph Server Socket Error Lines`, which publishes the line). No
   flag selects between a server and anything else, because there is nothing
   else.
3. **The socket carries mode `0600`, and it is never connectable under a wider
   mode at any instant.** It MUST NOT be left at whatever the process umask
   happens to yield. Connecting to a Unix domain socket requires **write**
   permission on the socket file, so a permissive umask leaves the socket
   connectable by the user's group, or by every account on the machine, and
   connecting to it is reaching the graph.

   **The invariant is about every instant of the socket's existence, not about
   its final state.** From the moment the socket file exists at the path until
   the moment it is removed, no process whose access the mode `0600` would deny
   can establish a connection to it. A connection is established when the kernel
   accepts it into the listener's queue, which it does from the moment the socket
   listens and before the server answers anything; a connection established in
   that interval is not revoked by a mode applied afterwards, and it reaches the
   graph as soon as the server serves. Narrowing the mode after the socket already
   listens therefore does not satisfy this rule, however short the interval, and
   neither does narrowing it before the server answers its first connection. The
   rule holds under every umask, and with the socket anywhere `--socket` may put
   it. Rule 8 fixes how the server meets it on a platform with POSIX file modes.

   **The at-every-instant invariant applies on platforms with POSIX file modes.**
   Windows has no process umask, and it does not use a file's mode to decide who
   may connect to a socket: setting the mode there changes only the file's
   read-only attribute, which grants and refuses no account anything. Access to
   the socket on Windows is governed by the access-control list the socket file
   inherits from the directory that holds it — the roadmap home
   `~/.roadmaps/<name>/` at the default path, or whatever directory `--socket`
   names. The server there binds the listener and then sets the mode to `0600`,
   so the file reports the published mode, and that order is not a breach of this
   rule: no mode exists on that platform for the order to widen.
4. **The filesystem is the access control, and the roadmap home is the outer
   fence.** The roadmap home directory is `0700` (see
   `ARCHITECTURE.md § Directory Structure`), and `rmp graph serve` establishes
   that mode before it binds (see [Server Startup](#server-startup), step 1), so
   a socket at the default path is already unreachable by another user whatever
   its own mode says. Rule 3 is the inner fence, and it is the one that still
   holds when `--socket` puts the socket somewhere else, including a directory
   other accounts can traverse and write: there, rule 3 is the whole of the
   access control from the socket's first instant.
5. **The server authenticates nobody, and says so rather than omitting it.** The
   Bolt authentication handler admits every connection. It is set explicitly,
   because the engine refuses to construct a server with no handler at all, so
   "no authentication" here is a declaration and never an oversight. A caller that
   can open the socket can read, write, delete, and change the schema of that
   roadmap's graph. This is the trust model the web graph data endpoint already
   has (see `WEB.md § Security and Constraints`), reached through a second door.
   The declaration is announced as well as written down here: the engine emits a
   warning for it at construction, which rule 6 covers together with the warning
   for the absent transport security.
6. **The connection is not encrypted, and the engine warns about both of these.**
   No transport security is configured, because the transport is a socket in the
   local filesystem and there is no network hop to protect. The engine emits a
   warning at construction for the absent transport security and a second for the
   permissive authentication handler. Both are expected, both are correct, and
   neither is a failure. Both are structured `log/slog` records rather than
   plain-text lines, and both reach stderr **before** the socket is announced on
   stdout, so a caller that waits for the announcement and then reads stderr finds
   them there. [Server Diagnostics on Stderr](#server-diagnostics-on-stderr) is
   canonical for the form those records take and for that ordering.
7. **The socket file belongs to the server and does not outlive it.** A server
   that stops removes it. A socket file left behind by a process that was killed
   is a **stale** socket: nothing is listening on it, the next server replaces it,
   and every resolver reads it as evidence that the roadmap is not served (see
   [Server Resolution](#server-resolution)).
8. **On a platform with POSIX file modes, the server binds inside a transient
   staging directory, and the name of that directory is reserved.** To meet rule 3,
   the server creates a private directory, mode `0700` or narrower, in the
   directory that holds the socket; binds and listens there at mode `0600`; gives
   the socket its published path; and then removes the name inside the staging
   directory and the staging directory itself. The names are fixed:
   - **The staging directory's name** is the reserved prefix `.rmp-bind-`
     followed by exactly six characters, each a lower-case ASCII letter or an
     ASCII digit, chosen at random. A name already taken is replaced by another
     random one of the same form.
   - **The socket's name inside it** is the single character `s`.

   The staging directory exists only while the server binds, and a server that
   starts normally leaves none behind. A server killed while it binds can leave
   one, empty or holding the one socket it had bound there; that is **staging
   residue**, and it is stale for the same reason a socket left at the published
   path is.
9. **The next server removes staging residue, and nothing else that carries the
   prefix.** On a platform with POSIX file modes, when `rmp graph serve` replaces
   a stale socket ([Server Startup](#server-startup), step 4), it also examines
   every entry of the directory that holds the socket whose name begins with
   `.rmp-bind-`, and removes an entry, together with its content, when, and only
   when, all of the following hold:
   - it is a directory, and not a symbolic link to one;
   - it is owned by the user running the server;
   - it is empty, or it holds exactly one entry, and that entry is a socket on
     which no connection is accepted.

   Every other entry that carries the prefix — a file, a symbolic link, a
   directory owned by another user, a directory with other content, or one whose
   socket accepts a connection — is **left untouched**. It does not refuse the
   start, it is not reported, and the server goes on to bind. The prefix is a
   convention Groadmap uses for its own residue, not a claim on every name that
   carries it, so an entry Groadmap cannot recognise as its own is never removed.
   A socket that accepts a connection belongs to another `rmp graph serve` that is
   binding in the same directory at that moment, which is why it is left alone.
   On Windows no staging directory is created and none is examined (rule 3).

### Socket Path Length

A Unix domain socket is named by a path in the filesystem, and the operating
system bounds how long that path may be. The bound belongs to the platform and
not to Groadmap: the kernel copies the path into the fixed-size `sun_path` field
of its socket address structure, and a path that does not fit there — terminator
included — can be neither bound nor connected to. A path over the bound therefore
names a socket that no process can create and no caller can reach, and it stays
that way for as long as the path stays what it is. Left unchecked, it surfaces as
the kernel's own `invalid argument`, which names neither the length, nor the
limit, nor anything the reader can act on.

**The bound is derived from the platform, never declared here.** It is the
capacity of the `sun_path` field, less one byte for the terminator that must have
somewhere to go. That expression is what this specification fixes; the number it
yields is not, because the number is not the same everywhere. Across the
operating systems the project's targets span (`BUILD.md § Primary Platforms`) the
same expression yields **107 bytes on Linux and Windows** and **103 bytes on
macOS, FreeBSD and OpenBSD** — two figures over nine targets, from one
expression. An implementation that hard-codes 107 is correct on two of the five
operating systems and silently wrong on the other three, where it would accept
four paths the platform cannot bind and hand the caller back the very errno this
section exists to replace. The figures above are what the derivation produces;
they are evidence for it, and they are not a substitute for it.

Behaviour:

1. **The check runs on the resolved path, not on what the caller typed.** It is
   applied after `~/.roadmaps/<name>/graph.sock` has been derived from the
   roadmap, and after a `--socket` value has been expanded to the absolute path
   the invocation will actually use. The kernel measures the resolved string, so
   a check that measured anything earlier would be measuring something else. The
   derived default path is therefore checked exactly as a supplied one is: the
   bound is a property of the path, not of how the path was chosen.
2. **The length is counted in bytes.** `sun_path` holds bytes, and a roadmap name
   may carry multi-byte UTF-8, so a path of a hundred characters can be well over
   the bound. A check that counted runes would pass paths the kernel refuses, and
   would do so only for callers whose roadmap names are not ASCII — the worst way
   for a bound to be wrong, because it would look correct everywhere it was
   tested.
3. **The check runs before the socket is used.** `rmp graph serve` performs it
   while it resolves the path, before it takes the store lock, probes the path,
   removes a stale file, or binds anything (see
   [Server Startup](#server-startup), step 1). A caller performs it before it
   probes. The purpose is to report the cause instead of the errno, and a check
   placed after the attempt would be too late to replace anything.
4. **The published line names the actual length, the derived limit, and the
   remedy.** It reports the resolved path once, the number of bytes that path
   occupies, and the number of bytes this platform allows, and it names
   `--socket` as the way to put the socket somewhere shorter. Both numbers are
   values the binary interpolates: the limit is the derived figure for the
   platform the binary is running on, so the same published line is correct on
   all nine targets. `COMMANDS.md § Graph Server Socket Error Lines` publishes
   the exact line.
5. **An over-long resolved path fails the invocation, on every surface, however
   the path was chosen.** The two subcommands that publish `--socket` —
   `graph serve` and `graph client` — each exit 1 with the line above, and the web
   graph data endpoint refuses the request with HTTP `500`; each of them does so
   both for a path the caller supplied and for the derived default path. The
   refusal is decided before the probe rather than by it, which is the one respect
   in which this condition departs from the ordinary resolution sequence.

   **On the web surface the two are reported apart, and the status is what
   separates them.** An absent socket is evidence that no server is listening *at
   this moment*: a missing dependency the operator controls, which starting a
   server clears, and the endpoint answers `503` for it. A path over the bound is
   evidence that no server can **ever** listen there: it is a permanent defect in
   the roadmap's layout, no delay and no operator action short of moving the
   roadmap alleviates it, and announcing a temporarily unavailable service would
   be false. The endpoint therefore answers `500` for it, and
   `WEB.md § Knowledge Graph from the GoGraph Store` is canonical for both
   statuses. The bound is a property of the path, and rule 1 has already fixed
   that a derived path and a supplied one are measured on the same rule.
6. **The rule is uniform because every surface genuinely needs the socket.** A
   roadmap whose derived socket path cannot be bound has a real and permanent
   defect in its layout: the path is what it is, no server can be started for that
   roadmap, and nothing the caller
   does at the moment of the call changes it. Every surface that reaches a graph
   now reaches it through a server on that socket, so a path no socket can occupy
   is fatal to every one of them on its own terms. The refusal reports that fact
   at whichever surface the operator meets first, at the first point of contact,
   where the published line already names the remedy.

   **What the bound still costs is stated rather than softened.** A home directory
   deep enough to push the derived path over the bound makes that roadmap's graph
   unreachable, because no server can be started for it. That is an ordinary
   installation and not a hypothetical: rule 8 records the bound being reached in
   practice on a three-character roadmap name. On the command line the refusal is
   recoverable without moving the roadmap, and the published line's remedy is
   truthful for both subcommands: `--socket` naming a path no longer than the `M`
   the line reports is checked and passes, so a server can be started there and a
   client can be pointed at it (rule 9 fixes `M` for `graph serve`). The web graph data endpoint has no such flag and no way to receive one,
   so for that surface the only remedy is a shorter derived path: a shorter home
   directory, or a shorter roadmap name. That asymmetry between the command line
   and the web interface is the same boundary, drawn for the same reason, that
   [Serving on a Non-Default Socket](#serving-on-a-non-default-socket) already
   states.
7. **The failure class and the exit code are unchanged; only the message
   differs.** The refusal carries `utils.ErrGraphServer` and exit code 1 — the
   same sentinel and the same code the unqualified bind failure already carried.
   This section adds no exit code, moves no condition between sentinels, and
   changes no classification (see
   [Error Handling and Exit Codes](#error-handling-and-exit-codes)). What it
   changes is what the reader is told: a length, a limit and a remedy, in place of
   a diagnostic that named the path twice and the cause not at all.
8. **The derived path reaches the bound without an unusual roadmap name.** The
   default path is the home directory, 22 fixed bytes for `/.roadmaps/` and
   `/graph.sock`, and the roadmap name. A name `roadmap create` accepts may be 50
   bytes, so a home directory of 36 bytes puts the derived path one byte over the
   107-byte figure Linux and Windows yield, and one of 32 bytes puts it over the
   103-byte figure macOS, FreeBSD and OpenBSD yield. It has been reached in practice on a three-character roadmap name under
   a deep home directory, at 139 bytes — 32 over the limit in force there. The
   bound is a live constraint on ordinary installations, and not a limit only a
   deliberately long `--socket` can find.

   **An existing roadmap may carry a longer name.** A roadmap directory made
   outside the CLI may hold a name longer than 50 bytes, which
   `COMMANDS.md § Existing Roadmap Name Resolution` accepts with no length limit
   beyond the filesystem's own. The derived path holds at least the 22 fixed bytes
   besides the name, whatever the home directory, so a name of 86 bytes or more puts it over the 107-byte figure whatever the home
   directory, and one of 82 bytes or more over the 103-byte figure. Such a roadmap
   is listed and served like any other, and its graph is refused exactly as rules
   5, 6 and 9 fix for any path over the bound, with the same line, the same exit
   code and the same HTTP status; this section adds no condition for it. The
   command-line remedy of rule 6 holds for it unchanged, and the web graph data
   endpoint's only remedy is a shorter home directory or a shorter roadmap name,
   the second being a rename the operator makes outside `rmp`, which renames no
   roadmap.
9. **On a platform with POSIX file modes, `rmp graph serve` also measures the
   transient path it binds, and refuses a target whose transient path exceeds
   the bound.** The server binds first at a path inside its staging directory
   ([Socket Path and Permissions](#socket-path-and-permissions), rule 8), and the
   bound applies to that path exactly as to the published one. The transient path
   is the directory that holds the socket, a separator, the 16-byte staging name
   (`.rmp-bind-` and six characters), a separator, and `s`, so its length in bytes
   is **the target's length, less the length of the target's final path
   component, plus 18**. For the default final component `graph.sock` (10 bytes)
   the transient path is 8 bytes longer than the target; for a final component of
   18 bytes or more it is no longer than the target, and this rule refuses nothing
   the check of rules 1 to 5 would not.

   The check runs where rule 3 places the other one — while the path is resolved,
   before the lock, the probe, the removal of a stale file, and any bind — and it
   is the same refusal: exit code 1, `utils.ErrGraphServer`, and the path-length
   line of `COMMANDS.md § Graph Server Socket Error Lines`, with its wording
   unchanged. In that line `<socket>` and `N` are the target path and the
   target's length, because the target is the path the operator chose and can
   change; `M` is the most bytes a target with that final component may occupy on
   this platform for `graph serve` — the platform's bound, less the difference by
   which the transient path exceeds the target. The line therefore stays true as
   written: `N` is greater than `M` whenever it is printed, and a `--socket` whose
   length is at most `M` is accepted. The figures of rule 8 are thresholds for the
   target, which is what `graph client` and the web graph data endpoint check;
   for `graph serve` over the default path each is 8 bytes lower. `graph client`
   and the web graph data endpoint bind nothing and check only the target, and on
   Windows `graph serve` binds no transient path and checks only the target.

### Server Startup

`rmp graph serve` performs this sequence in this order. The order is load-bearing:
each step is what makes a later one safe.

1. **Resolve the roadmap and the socket path, check the path's length, bring the
   data directory and the roadmap home to `0700`, and then create the roadmap's
   graph directory if it has none.** A roadmap that does not exist fails here,
   before anything is opened, created, or removed; a roadmap home path that is a
   regular file, or any other entry that is neither a directory nor a symbolic
   link, is a roadmap that does not exist
   ([Error Handling and Exit Codes](#error-handling-and-exit-codes), rule 10). So does a resolved socket path
   longer than the platform's bound, whether it was derived from the roadmap or
   supplied through `--socket` (see [Socket Path Length](#socket-path-length)).
   Both refusals precede the lock, the probe, the unlink and the bind, so **a
   server that cannot start touches nothing**: the permissions are applied and
   the directory is created only once both refusals have been passed, which is
   why they are the last actions of this step and not the first.

   **The process umask is set to `0077` first.** On a platform with POSIX file
   modes, before anything else in this step, `rmp graph serve` sets its process
   umask to `0077`, and it never changes it afterwards. Setting it writes nothing
   to disk, so a server that cannot start still touches nothing; setting it first
   is what places every entry the server and its engine create later, at every
   step and while it serves, under it.
   [Persistence Layout](#persistence-layout), rule 4, is canonical for why.

   **The roadmap home is held to `0700` by the server exactly as by every other
   entry point.** Once both refusals have been passed, `rmp graph serve`
   re-applies `0700` to the data directory `~/.roadmaps/` and to the roadmap home
   directory `~/.roadmaps/<name>/`, and verifies both, whatever mode either had
   before; a directory that cannot be brought to `0700` fails the start with
   `utils.ErrIO` (exit code 1), before the graph directory is created and before
   anything else in the sequence runs. The failure is classified as a directory
   the CLI writes that is not a roadmap's database
   (`ARCHITECTURE.md § Error Reuse Policy (Mandatory)`), and no exact line is
   published for it, as none is for the same failure on any other entry point.
   This is step **A** of
   `ARCHITECTURE.md § Open-Time Permission Enforcement`, which is canonical for
   it, applied by the server as every command that opens a roadmap applies it.
   It is the outer fence of rule 4 of
   [Socket Path and Permissions](#socket-path-and-permissions): the roadmap home
   holds the default socket, the graph store and `project.db`, and a server that
   left it at a wider mode would leave all three guarded by their own modes alone,
   with the outer fence down, for as long as it serves.

   **This is where a roadmap's graph comes into being, and `rmp graph serve` is the
   only thing that creates one.** The directory is `~/.roadmaps/<name>/graph/`,
   created with mode `0700` (see [Persistence Layout](#persistence-layout),
   rule 2). It has to be created here rather than at the store open of step 6,
   because the advisory lock file step 2 takes lives inside it: a server that left
   the creation to the open would report a missing graph as a lock file it could
   not open, which names the wrong thing entirely. A server started against a
   roadmap that has never had a graph therefore serves an empty one, and the first
   statement a client sends creates the first node in it.
2. **Take the graph store's exclusive advisory lock under the bounded wait**
   [Lock Contention](#lock-contention) specifies. The wait exists for one holder:
   another `rmp graph serve` for the same roadmap that is shutting down and has not
   yet released it. A server that waits rather than failing on the first collision
   is what lets a restart succeed without a pause between the two processes. When
   that wait is exhausted the server does not start, which is what admits one
   server per roadmap.
3. **Refuse to start when a live server already answers on the resolved socket.**
   The server probes the path exactly as a resolver does, under the bounded probe
   [Server Resolution](#server-resolution) fixes. A live answer means another
   server owns that socket: `rmp graph serve` fails and MUST leave the socket file
   exactly as it found it. A path that does not exist, and a path that refuses the
   connection, each carry no live server.

   **Step 2 is what makes this check sufficient, and it is why the order is this
   way round.** A server answering on *this* roadmap's default socket holds *this*
   roadmap's lock, so it would already have stopped step 2 from completing; the
   probe is therefore not the interlock for the ordinary case, and a second
   `rmp graph serve` against the same roadmap is refused by the lock without the
   incumbent's socket being touched. What the probe catches is the case the lock
   cannot: a `--socket` path some other roadmap's server owns. The two interlocks
   are different, and neither is relied on to do the other's work.
4. **Replace a stale socket file, and remove staging residue.** Once step 3 has
   established that nothing answers there, any file at the path is removed. This
   is what lets a relaunch after a kill succeed instead of failing on a name that
   is already taken. On a platform with POSIX file modes, the staging residue a
   server killed while binding left in the same directory is removed in the same
   step, under the conditions rule 9 of
   [Socket Path and Permissions](#socket-path-and-permissions) fixes; anything
   else carrying the reserved prefix is left untouched and does not stop the
   start.
5. **Bind the listener, with the socket at mode `0600` from its first
   instant.** The socket is never connectable under a wider mode, as rule 3 of
   [Socket Path and Permissions](#socket-path-and-permissions) requires; on a
   platform with POSIX file modes, a listener bound under the process umask and
   narrowed afterwards does not meet this step. On Windows the listener is bound
   and the mode set afterwards, as that rule states.

   **The processor parallelism is established first.** Before the listener is
   bound, the server establishes the Go runtime's `GOMAXPROCS` setting in force
   and writes the record that states it, as
   [Processor Parallelism](#processor-parallelism) requires. Every refusal of
   steps 1 to 4 has been passed by then, so a start refused at any of those steps
   writes no such record, while a start that fails at the bind or at step 6 has
   already written it and reports it ahead of its error line (that section, rule
   4); and the record precedes both the first accepted connection and the store
   open of step 6, so it states the value in force when engine work begins.
6. **Back the store up when it is still in an earlier on-disk format, then open the
   store and construct the engine**, through the one lifecycle
   `internal/graphstore` owns, so the server is on the same single path as the
   other two surfaces (see
   [Engine Constructor by Path](#engine-constructor-by-path)). On a platform with
   POSIX file modes, the step begins by bringing the graph directory and every
   entry below it to the modes [Persistence Layout](#persistence-layout), rule 4,
   requires; an entry that cannot be brought to its mode ends the start before
   the backup and the open, as a store that cannot be opened. The backup, when
   one is due, is complete and durable before the open begins; a backup that
   fails ends the start before the store is opened or converted; and a backup
   whose conversion succeeded is removed before step 7, while a failed conversion
   keeps it ([Graph Store Format Migration](#graph-store-format-migration), rules
   1, 5, 7 and 9). An engine
   constructed over a graph with no write-ahead log behind it accepts every write,
   acknowledges every commit, warns about nothing, and loses all of it when the
   process ends; the constructor that table fixes is the one that does not.
7. **Take `SIGINT` and `SIGTERM` over, flush the startup diagnostics to stderr,
   announce the socket on stdout, and serve — in that order.** The announcement is
   a single JSON object naming the socket the server bound, so a caller that
   supplied no `--socket` still learns the path (see
   `COMMANDS.md § Serve Output`). The flush is what puts the two warnings of rules
   5 and 6 of [Socket Path and Permissions](#socket-path-and-permissions) on
   stderr **before** that announcement, so a caller that reads stdout first and
   stderr second finds them there rather than finding nothing (see
   [Server Diagnostics on Stderr](#server-diagnostics-on-stderr)). The order inside
   this step is load-bearing in the same way as the order of the steps around it,
   and the paragraph below states why the take-over is first of the three.

**The listener is bound before the store is opened, deliberately.** Opening the
store costs up to about a second on a large graph, and a caller that resolved the
roadmap during that second would find no socket, conclude that no server is
listening, and fail — against a server that was, at that moment, starting for it.
Binding first spends that second with the socket already accepting: a caller that
arrives during it connects, waits for the handshake, and is served. When the store
open fails instead, the server closes the listener and exits, and the waiting
caller sees the connection dropped and fails as
[Server Resolution](#server-resolution) requires.

**One window remains, and it is stated rather than hidden.** Between step 2 and
step 5 the lock is held and no socket answers. A caller that resolves inside it is
told that no server is listening, which is true of that instant and false a
moment later. The window is a probe, an unlink, and a bind — microseconds, not the
store open — and the failure is immediate, deterministic, and cleared by retrying.
It is the reason the window is kept as narrow as it is rather than being allowed
to span the store open.

**A second, narrower case belongs to the interval the bind covers.** A caller that
connects between step 5 and step 7 waits for the handshake while the store opens,
and its probe deadline is 2500 ms (see
[Server Resolution](#server-resolution)). The store open grows with the graph, and
so does the backup that precedes it on the one start that converts a store; on a
graph large enough that the two outlast the probe the caller's probe expires and
the roadmap resolves as **Unreachable**. That point is not fixed here and no
figure is published for it: this project measures nothing
(`BUILD.md § No Benchmarks and No Performance-Measurement Tests`), and the
deadline is a declared constant rather than a margin over a timing. The two
failures are worth telling apart, and
the resolution rule does tell them apart: a caller in the first window is told that
nothing is listening, and one in this window is told that something answered and
could not be reached, which is the more accurate report of a server that is still
opening its store.

**The signal take-over precedes the announcement, and that is what the
announcement means.** Until step 7 runs, `SIGINT` and `SIGTERM` carry the meaning
they carry for every short-lived `rmp` invocation: the process is interrupted and
exits `130` (see `ARCHITECTURE.md § Exit Codes`). From step 7 they carry the drain
of [Server Shutdown and the Drain](#server-shutdown-and-the-drain). Ordering the
change of meaning ahead of the announcement is what makes the announced socket a
promise rather than a path: a caller that has read it is talking to a process that
drains. Announcing first would publish a server that could still be stopped the
wrong way, for as long as the take-over took.

**The take-over is a change of owner, not a re-registration, and the discipline is
enforced.** One package owns the disposition of these two signals for the whole
binary, registers for them once at the start of the process, and never
unregisters; a surface that wants the drain replaces the action taken on delivery
rather than registering for the signal itself. There is therefore no instant in
which a delivery is unowned — an instant in which a signal would kill the process
outright, or be delivered to nothing at all, instead of being drained or reported.
`internal/testenv` enforces both halves: that no production file outside that one
package handles signals, and that in each long-lived surface the take-over
precedes the announcement. `rmp web` is on the same discipline (see
`WEB.md § Server Lifecycle`), and
`ARCHITECTURE.md § Modules and Responsibilities` is canonical for the package.

### Server Shutdown and the Drain

`rmp graph serve` stops on `SIGINT` or `SIGTERM`, and it stops gracefully. The
guarantee begins at the announcement.

**Where the guarantee begins, stated rather than left to be discovered.** The
server takes the two signals over at step 7 of
[Server Startup](#server-startup), immediately before it announces its socket. A
signal that arrives earlier — during the lock acquisition, the live-server probe,
the stale-socket removal, the bind, or the store open of steps 2 to 6 — reaches an
invocation that has served nothing, acknowledged nothing, and owes no drain. It is
an interruption and it is treated as one: the process exits `130` (see
`ARCHITECTURE.md § Exit Codes`) with no drain, no shutdown checkpoint, and no
socket removal — and so, if the listener had already been bound, it leaves behind
a socket file, which the next `rmp graph serve` finds dead and removes at step 4.
That interval is dominated by the store open, so it grows with the graph
([Server Startup](#server-startup)). A supervisor sizing a grace period is sizing
it against the drain, and the drain begins at the announcement; a supervisor that
stops a server by process identifier without waiting for the announcement must
expect `130` rather than a graceful stop.

**Taking the signals over earlier is deliberately not specified.** Arming the
drain before the store is opened would hold an early signal until the accept loop
was reached to receive it, so the process would appear to ignore `SIGTERM` for the
whole of the store open, which grows with the graph and has no ceiling stated
here. Trading a prompt, correct `130` for a silence of that length is a different
specified behaviour, not a correction of this one.

**The drain is Groadmap's, because the engine has none.** The engine's own
shutdown cuts sessions rather than draining them: against an idle authenticated
session it returns without waiting for that session and leaves its client with a
broken connection. Groadmap therefore drains before it calls that shutdown at
all.

The sequence:

1. Stop accepting new connections.
2. Wait, under a bounded timeout, for the statements and explicit transactions
   already in flight to reach a quiescent point.
3. Cut what the drain could not finish, and shut the Bolt server down. The
   engine's shutdown cancels every connection's context, which is the whole of
   the cut it can perform; a session parked in a socket write does not observe a
   cancellation, so Groadmap closes that socket itself.
4. Checkpoint and truncate the write-ahead log, if the log has grown since it was
   last folded (see
   [Durability and Checkpointing in a Long-Lived Process](#durability-and-checkpointing-in-a-long-lived-process),
   rule 4).
5. Close the store and the engine, and release the exclusive advisory lock.
   Closing the engine stops its background reclamation goroutine and writes
   nothing to the store (see
   [Engine Construction and Lifecycle](#engine-construction-and-lifecycle),
   step 7).
6. Ensure the socket file is gone.
7. Exit 0.

**A fail-stopped engine stops the server through the same sequence, with three
differences: the trigger, step 4, and the exit code.** When a statement is
refused with the engine's fail-stop error, the server begins this sequence at
step 1 exactly as on a signal and runs it in the same order, except that it
**skips step 4**: no shutdown checkpoint is taken, whether or not the log has
grown since it was last folded. A fold serialises the engine's secondary indexes
as they stand in memory, and after a fail-stop their state is undefined, so a
fold could persist index payloads that the next open would load instead of
rebuilding. Skipping it loses nothing: every acknowledged commit is already
durable in the write-ahead log, which the next open replays, and that open
rebuilds the indexes from the recovered graph. At step 7 the server writes its
own error line and exits 1 instead of 0 (see
[Server Diagnostics on Stderr](#server-diagnostics-on-stderr)). The lock is
released and the socket removed as on any graceful stop.

**The queued diagnostics outlive every step of that sequence, deliberately.** The
records this teardown writes — a store that failed to close, a shutdown
checkpoint that failed — are the last account an operator has of what happened,
and the sink that keeps a blocked stderr off the serving path is a queue, so
those records could otherwise still be waiting in it when the process returned.
They are delivered after every step above and before the process exits, under a
bound of their own (see
[Server Diagnostics on Stderr](#server-diagnostics-on-stderr)).

**The drain's bound is the graph store's wait budget** — the statement budget plus
the backoff total, 7.5 seconds at the values in force (see
[Lock Contention](#lock-contention)) — reused rather than replaced by a figure of
its own, so the project keeps one set of timing numbers. It is the right quantity
because it is the one a waiter is already required to survive: the longest lawful
hold of a statement that is a read or that runs to completion.

**Step 3 reaches a session that no cancellation reaches, and it is a cut rather
than a bound.** The engine holds its serve call behind every session goroutine
and cannot tell one it is still working for from one that is stopped, so a peer
that has stopped reading fills the socket buffer, parks a goroutine in a socket
write, and holds the whole shutdown for as long as it declines to read — nothing
arms a deadline on that write (see [Server Options](#server-options)).
Groadmap separates the two cases by observation rather than by a deadline: a
connection that had one socket write outstanding when the drain began and has
that same write outstanding when the drain ends has been blocked for the whole
drain, which is longer than the longest lawful statement, and its socket is
closed. A session inside an engine call is not in a socket write at all, so it is
never selected and is still waited for without limit. Against a peer that had
stopped reading, the cut is what lets the shutdown finish at all: without it
nothing releases that write, because no deadline is armed on it (see
[Server Options](#server-options)), so the cut is the difference between a
shutdown bounded by the drain and one with no bound. Against a server inside an
undo replay the cut changes nothing, because the replay is not a socket write and
is not selected; that shutdown still ends when the replay does.

**The cut releases a goroutine and abandons nothing, which is what makes it safe
rather than merely fast.** Every step after it still runs, in the same order and
through the same code: the engine's own drain completes, so steps 4 and 5 take
the shutdown checkpoint and close the store on the ordinary path. That is why
step 3 closes a socket instead of putting a deadline on the wait. A deadline
cannot see why the wait is long, so the only deadline prompt enough to release a
blocked peer would also abandon a session inside an undo replay — and the engine
tears the durability stack down only from a fully drained exit, so abandoning
that session leaves the store to be closed while a statement is still unwinding.
Nothing acknowledged would be lost either way, but that is a race this shutdown
does not have and a deadline is the only way to introduce it.

**The shutdown says when it has cut, because the engine's account of the same
event reads as something else.** A connection closed at step 3 produces a write
error from the engine's end, and on its own that line reads as a network fault a
client caused rather than as a choice the server made, which is the difference
between an operator investigating and an operator moving on. The shutdown
therefore writes its own record at `WARN`, carrying the number of connections it
closed under a `connections` attribute — one record however many were closed, and
no record at all when nothing was cut. Its absence therefore says that nothing
was cut, and not that the shutdown was clean: a shutdown held open by an undo
replay selects no connection and writes no record either. Its presence is the
informative half, and what it means is that the shutdown closed something. It is
a `log/slog` record like every other the server writes, through the same handler
and the same sink, and
[Server Diagnostics on Stderr](#server-diagnostics-on-stderr) governs it
unchanged. It reports a count and not an identity because there is no identity to
report: a connection over a Unix domain socket carries no client address, and the
engine's own records of these same connections carry an empty one.

**What the drain guarantees:**

1. **Every acknowledged commit is durable.** This is not the drain's doing and the
   specification does not claim it is: the commit protocol makes a transaction's
   log frames durable before the acknowledgement is written, so the guarantee
   holds against an unexpected kill exactly as it holds against a signal (see
   [Durability and Checkpointing in a Long-Lived Process](#durability-and-checkpointing-in-a-long-lived-process)).
   The drain adds nothing to it.
2. **A statement in flight when the signal arrives either completes and is
   answered, or is cut whole.** A cut statement's transaction is rolled back
   entirely: it leaves no partial write and no torn state on disk, exactly as a
   statement the time budget cuts does (see
   [Statement Time Budget](#statement-time-budget)).
3. **A statement that completes during the drain is answered before the server
   stops.** That is the whole of what the drain buys over the engine's own
   shutdown, and it is worth buying: without it a client that had just committed
   would be told nothing about a change that is already on disk.

**What the drain does not guarantee, stated so that it is not read as more:**

1. **It does not guarantee completion.** The bound is finite, and past it the
   remaining sessions are cut. A cut session's client sees a broken connection
   rather than a typed failure, and cannot distinguish that from a crash. It does
   not have to: the store is consistent either way.
2. **It does not tell a client whose connection was cut between the commit and its
   acknowledgement whether the statement committed.** That window exists in every
   protocol that acknowledges a durable commit over a connection, and nothing here
   closes it. A caller that must know re-reads the graph, which is why a statement
   whose effect the caller has to confirm is written with a `RETURN` clause or
   followed by a read.
3. **It does not bound the shutdown, and nothing else does either.** Two causes
   hold a shutdown open past the drain's bound, and neither has a ceiling.

   The first is an undo replay. A statement the deadline cut while it was writing
   is inside a replay the engine takes no cancellation for, and the store cannot
   close until that call has returned. Shutdown therefore lasts as long as that
   replay lasts whatever the drain's bound says, and how long that is has no
   ceiling this specification can state (see
   [Statement Time Budget](#statement-time-budget)).

   The second is a peer parked in a socket write that step 3 did not select. The
   criterion step 3 applies is whether the peer's write is already parked when the
   mark is taken. A write that parks **after** the mark is not selected, because
   its counter has moved — the false-positive discipline working rather than
   failing — and a session parked in a socket write never reaches the row loop
   where the shutdown's cancellation would be observed. Nothing else releases it:
   the engine arms its per-message write deadline from the connection timeout, and
   Groadmap does not set that timeout (see [Server Options](#server-options)), so
   that write carries no deadline at all. Both a peer that stops reading during
   the drain and one that reads just enough that each individual write completes
   and the next one parks arrive at that case. A peer that never parks does not:
   every write completes, so the row loop keeps turning, observes the cancellation
   at the next row, and ends the stream after one more record's write.

   **The two are not unbounded in the same way, and the difference is the whole of
   the risk.** An undo replay is finite work — one inverse write per mutation,
   after which the engine call returns — so that shutdown does end on its own,
   and what is missing is a ceiling on how long it takes. A parked write is the
   other kind. The peer is under no obligation to read, so it holds that write
   for as long as it declines to, and no timer, deadline or quota in this
   product or in the engine will take it away. **A signalled server in that state
   may never exit at all, and the only remedy left is `SIGKILL`.**

   **What `SIGKILL` costs is stated here so that reaching for it is a decision
   rather than a surprise.** It skips every step of the seven-step sequence above
   that had not yet run: the drain, so a statement in flight is neither completed
   nor answered; the shutdown checkpoint of step 4, so the write-ahead log is left
   unfolded and the next open replays a longer one; and the socket removal of
   step 6, so a socket file is left behind — dead, refusing every connection,
   and removed by the next `rmp graph serve` at step 4 of
   [Server Startup](#server-startup). Two things it does **not** cost, stated
   because their absence would otherwise be read into that list: every
   acknowledged commit is still durable, by the first item of **What the drain
   guarantees** above, which holds against a kill exactly as it holds against a
   signal; and the store's exclusive advisory lock is released by the operating
   system when the process dies, so a killed server strands no lock and the next
   one starts (see [Concurrency and Recovery](#concurrency-and-recovery)).

### Server Options

The engine's server takes a set of options. Groadmap fixes some of the ones below
and leaves every other at the engine's own default. A value the engine owns is not
restated here: restating it would give this specification a fact a dependency bump
can falsify in silence, which is the hazard
[Dependency Maturity Risk](#dependency-maturity-risk) describes. One option below
is specified precisely because Groadmap does **not** fix it: what an unset option
leaves unbounded is as much a part of this server's behaviour as what a fixed one
bounds.

One of the options Groadmap fixes is the logger the engine's server reports
through, and it is specified in
[Server Diagnostics on Stderr](#server-diagnostics-on-stderr) rather than in the
list below, because what it settles is the shape of published output rather than
a bound on a session.

**The statement bound is the graph store's, and it is the declaration the other
two surfaces already read.** The server's **maximum statement timeout** is the
statement budget of [Statement Time Budget](#statement-time-budget), and it is the
one option Groadmap sets to carry that budget. A maximum alone carries it because
of the way the engine resolves a statement's effective bound: a client-supplied
timeout is clamped to the maximum, and a statement that supplies none has the
maximum applied to it unconditionally. A client therefore cannot raise its own
statement timeout above the bound this specification fixes, and cannot escape that
bound by supplying no timeout at all. One declaration governs the server and both
the surfaces that reach it, and changing it changes all of them together.

**Groadmap does not also set a default statement timeout, because a default equal
to the maximum is one bound written twice.** The maximum already reaches the
statement that names no timeout of its own, so a default beside it adds no bound.
What it would add is a second copy of the budget in the configuration — a second
thing that can be changed alone, and therefore a second thing that can disagree
with the first.

**Capping the maximum has a consequence on explicit transactions, and it is stated
rather than left to be discovered.** The engine clamps an explicit transaction's
total life by that same maximum. A `BEGIN` to `COMMIT` sequence therefore has the
same 5 seconds in total that a single statement has, however many statements it
carries. That is the price of having one bound rather than two that can disagree;
a caller with more work than fits splits it across transactions.

**Groadmap does not set the connection timeout, and leaves it at the engine's own
default.** The rule at the head of this section governs that default: the value is
the engine's, it is not restated here, and nothing below depends on what it is.
What is specified here is the mechanism, because the mechanism is what makes
leaving this option alone consequential.

**The mechanism, which the decision not to arm the option does not change.** The
engine documents that timeout as the silent gap between messages, but it reaches
both directions of the socket and it reaches them while a statement is running. On
the read side it is armed as a read deadline that stays in force while the message
loop is busy executing the previous statement, so a statement that outruns an
armed timeout destroys its own connection mid-flight, whatever the statement's own
budget says. Which of the two deadlines governs is observable in the failure: the
statement dies as a **transport** error on the connection rather than as a
statement timeout, and it does so however much larger the statement timeout is
set. On the write side it is armed
afresh before every response the server writes, every record of a streamed result
included, so an armed timeout is also what eventually fails a write to a peer that
has stopped reading. One value would govern a statement, an idle session and a
parked write, because all three are the same deadline.

**Three bounds are therefore absent, and each is stated rather than left to be
discovered.**

1. **No second, unrelated deadline sits over a statement.** This is the one
   absence that is a benefit. Nothing arms a read deadline across a running
   statement, so a statement that overruns the budget is answered whenever the
   engine returns rather than losing its connection first. The statement bound
   above is the only deadline over a statement, and it is the only one this
   specification wants there.
2. **A session that sends nothing is not reclaimed.** A client that opens a
   session and then holds it without using it keeps that session, and the
   connection slot it occupies, until it disconnects or the server stops.
   `rmp graph client` sends one statement per invocation and then disconnects, so
   this product's own client never reaches the case; a longer-lived Bolt client is
   what does.
3. **A write to a peer that has stopped reading never fails on a deadline.** The
   engine's serve call waits for every session goroutine, so that parked write
   holds its session and the session holds the server's shutdown. This is the
   consequential one.

**A signalled server may therefore never exit, and `SIGKILL` is then the only
remedy left.** [Server Shutdown and the Drain](#server-shutdown-and-the-drain),
step 3, closes the socket of a peer that was already parked when the drain began,
and that case stays bounded by the drain. A peer that parks **after** that mark —
one that stops reading during the drain, and one that trickles, reading just
enough that each individual write completes and the next one parks — is not
selected, and nothing else releases it. There is then no upper bound on that
shutdown at all. The peer is under no obligation to read, so the write parks for
as long as it declines to, and an operator whose server does not stop has
`SIGKILL` and nothing else — which skips the shutdown checkpoint, the socket
removal and the drain itself.
[Server Shutdown and the Drain](#server-shutdown-and-the-drain) is canonical for
which sessions the drain reaches and for the full cost of that kill.

**Replacing the lost bound with a Groadmap-owned one is deliberately not
specified.** Closing this residual means a second interval and a second constant
of Groadmap's own, and a selector that cuts on elapsed time rather than on
observed parking would also cut a connection that was still making progress —
the false positive the drain's own selector holds at zero. The residual is
recorded rather than chased.

**The inbound message bound MUST NOT sit below the maximum query length.** A
statement the engine accepts is a statement the server must accept, so
the server's limits on an inbound message and on a decoded payload MUST leave room
for a statement of the maximum query length (see
[Maximum Query Length](#maximum-query-length)) together with the protocol framing
around it. The engine's defaults already do; the requirement is stated so that
lowering either is recognised for what it would be — a narrowing of the statement
surface, not a tuning change.

**The connection and transaction quotas bound a count, not a cost, and in a server
that distinction is the whole of the risk.** The engine caps concurrent
connections, in-flight statements per connection, and open transactions per
principal. Every one of those is a count. What a count does not bound is what one
statement costs, and one statement can cost gigabytes of resident memory.
[Peak Resident Memory](#peak-resident-memory) is canonical for that cost, for the
accumulators it is made of, and for what does and does not bound it.

**A quota is therefore not a lever over peak resident memory, and multiplying the
two factors is not a derivation this product supports.** A quota reaches the count
and nothing available here reaches the cost, so the ceiling multiplied by a single
statement's cost would be the natural upper bound to publish — and it is not one.
The cost of N concurrent statements is not N times the cost of one, in either
direction, and this specification derives no bound of that shape (see
[Peak Resident Memory](#peak-resident-memory)). What stands without the arithmetic
is the conclusion: **no setting available here both preserves throughput and bounds
peak resident memory**, because a quota bounds how many statements may run at once
and nothing available here bounds what one of them costs.

The values of those quotas are an operational capacity decision and are not fixed
here, because this specification has no basis on which to fix them. What is fixed
here is what a quota means: it bounds the count and not the cost, it is **not** a
lever over peak resident memory, and it is set deliberately rather than left at a
default chosen for a different workload.

**One roadmap, one graph, one database.** A server serves the graph of the single
roadmap it was started for. It exposes exactly one database, under the engine's
own default name, and Groadmap does not override that name. A client selects
nothing: `rmp graph client` sends no database selection, and the statement it
sends runs against the only graph the server has.

**A routing driver is not a supported client, and the reason is the address the
server advertises.** Asked for a routing table, the engine's server answers with
the address its listener reports, which for a Unix domain socket is a filesystem
path. A client that connects to the socket directly never asks, so
`rmp graph client` never sees it and nothing about it affects this product. A
driver that speaks the routing form of the protocol would receive a path where it
expects a host and a port and would fail to parse it. Groadmap neither supports
such a driver nor works around the address: the transport is a socket, a socket
has no host and no port, and a routing table over one describes nothing.

### Processor Parallelism

**One value governs the engine's parallelism, and the server reports it on every
start.** Every parallel worker count the engine derives — the parallel scan, the
index backfill, the label count and the bulk load among them — is read from the Go
runtime's `GOMAXPROCS` setting at the moment the work starts, and from nothing
else. That setting is therefore the single lever over how many processors the
engine's work may occupy at once. It is not an engine option, so the rule of
[Engine Construction and Lifecycle](#engine-construction-and-lifecycle) that keeps
every engine option at its default is untouched by it.

1. **The server MUST establish the `GOMAXPROCS` setting in force on every start,
   automatically.** No flag, no configuration file and no action by the operator
   is involved: the server applies rule 2 or rule 3, whichever the environment
   selects, before the listener is bound and before the store is opened
   ([Server Startup](#server-startup), step 5), so the setting is established
   before any connection is accepted and before any engine work runs.
2. **When the `GOMAXPROCS` environment variable is not set, the server MUST NOT
   change the setting.** The variable counts as not set when it is absent and
   when it is present with an empty value. The value in force is then the Go
   runtime's own default `GOMAXPROCS`, which is the **usable CPU count**. The
   runtime derives that default from the CPUs available to the process: the
   machine's logical CPUs, the process's CPU affinity mask and, on Linux, the
   process's cgroup CPU quota. The count is read on the host the server is
   running on, at every start; no value specific to any host is fixed in this
   specification, in the code, or in the build.
3. **When the `GOMAXPROCS` environment variable is set, the server MUST leave the
   setting unchanged.** A value in the environment is the operator's explicit
   choice, and the server neither adjusts it nor replaces it.
4. **The server MUST write exactly one record stating the setting in force.** The
   record is a structured record of
   [Server Diagnostics on Stderr](#server-diagnostics-on-stderr), at level
   `INFO`, with the message `processor parallelism` and these attributes:

   | Attribute | Value |
   |-----------|-------|
   | `source` | `derived` when rule 2 left the runtime's default in force; `environment` when rule 3 left the environment's value in force |
   | `gomaxprocs` | The `GOMAXPROCS` setting in force once the rule has run; equal to `cpus` when `source` is `derived` |
   | `cpus` | The usable CPU count of rule 2; present only when `source` is `derived` |

   When `source` is `environment`, the record carries no `cpus` attribute. The
   runtime's derived default is not observable while an environment value is in
   force without changing the setting, which rule 3 forbids, and a count drawn
   from any other source would be a different quantity under the same name. The
   record is written once per start, at the point rule 1 places it; a start
   refused at an earlier step of [Server Startup](#server-startup) writes no such
   record. It is queued with the other startup records and reaches stderr by one
   of two paths, depending on how the start ends:

   - **A start that succeeds** flushes the record with the other startup records
     at step 7, so it reaches stderr before the socket announcement reaches
     stdout.
   - **A start that fails at or after the bind of step 5** — the bind itself, or
     the backup, the open or the engine construction of step 6 — empties the
     queue before the invocation's error line is written. The record therefore
     reaches stderr ahead of every other record of the start and ahead of the
     error line ([Server Diagnostics on Stderr](#server-diagnostics-on-stderr),
     rule 2), and stdout stays empty. The AI-agent hint keeps the position
     `HELP.md § AI_AGENT environment variable` fixes for it: when `AI_AGENT=1` is
     active, the hint line and its blank line are written first and the record
     follows them; otherwise the record is the first line and the hint follows
     the error line. A start that fails at the bind or at the backup or open
     of step 6 writes neither startup warning of
     [Socket Path and Permissions](#socket-path-and-permissions), rules 5 and 6,
     because the engine emits them only while the server is being constructed.
5. **Under rule 2, a change to the CPUs available to a running server is applied
   while it serves; under rule 3, it is not.** The Go runtime periodically
   updates its default `GOMAXPROCS` when the logical CPU count, the CPU affinity
   mask or the cgroup quota changes, and setting a custom value through the
   environment variable or by calling `runtime.GOMAXPROCS` disables those
   updates. Because the server never sets the value under rule 2, the runtime's
   automatic updates stay active, and a CPU affinity mask or cgroup quota changed
   while the server serves is applied by the runtime without a restart. Under
   rule 3 the environment's value stays in force for the life of the process.
   Under either rule, the record of rule 4 states the value in force at startup
   only; no further record is written when the runtime updates it.

**What this rule does not change.** Three neighbouring settings stay exactly as
the sections that own them fix them, and each is stated so that this rule is not
read as a general tuning of the server:

- **The parallel-scan threshold stays at the engine's default.** Whether a scan
  runs in parallel at all is still the engine's gate, as
  [Engine Construction and Lifecycle](#engine-construction-and-lifecycle)
  records; this rule changes how many workers a parallel scan may use, not when
  one is chosen.
- **Memory is untouched.** No memory budget and no Go runtime soft memory limit is
  set, and every decision of [Peak Resident Memory](#peak-resident-memory) stands.
- **The connection and transaction quotas are unchanged.** The maximum number of
  connections and every other quota of [Server Options](#server-options) are
  left as that section states.

### Server Diagnostics on Stderr

The server's stderr carries two different kinds of line, and only one of them is
the plain text the rest of this product writes.

1. **Structured records.** Everything the running server reports is a `log/slog`
   record rendered by a `slog.TextHandler` Groadmap configures: one record is one
   line of `key=value` pairs, which reads on a terminal and needs no parsing
   tool. The two startup warnings of
   [Socket Path and Permissions](#socket-path-and-permissions), rules 5 and 6,
   are records of this kind, so is the record of
   [Processor Parallelism](#processor-parallelism), rule 4, so is the one record
   the engine emits, through the default logger of the process, for every
   conversion recovery performs of a store in the earlier relationship-property
   format, with or without a snapshot, and for the completion of an interrupted
   one — forwarded unchanged at the engine's level, and deciding nothing
   ([Graph Store Format Migration](#graph-store-format-migration), rule 11) — and so
   is everything the engine reports while a session is being served. It is the same handler
   type, configured the same way, that `rmp web` uses for the same purpose
   (`WEB.md § Logger Configuration`); the two long-lived surfaces MUST NOT answer
   this question differently.
2. **The invocation's own error line.** A failure that ends the process is
   reported in the project's plain-text error form — the `Error: ` prefix, the
   sentinel, and the AI-agent hint — exactly as a short-lived `rmp` invocation
   reports one (`HELP.md § Error message format`, and
   `COMMANDS.md § Serve Error Cases` for the lines themselves). It is not a log
   record.

Beyond those two, nothing else reaches stderr while the server runs, and no
record ever reaches stdout: stdout carries the socket announcement and nothing
else, so a caller that reads it for the path is never disturbed by a diagnostic
(`COMMANDS.md § Serve Output`). The subcommand's help, which `-h` writes and
which no serving invocation writes at all, is the usual exception every command
has.

**The engine's records are this product's lines, and that is what puts them
inside the rules below.** It is tempting to read them as the engine's output,
relayed by `rmp` and therefore not `rmp`'s to answer for. That reading is false.
The engine supplies a message and its attributes; the handler supplies everything
else on the line, because `log/slog` builds the `time` attribute inside the
handler rather than at the call site, and the handler is Groadmap's. `rmp` writes
those lines. A scope that exempted them would have to be drawn around output
whose **message** `rmp` wrote, and that same scope would exempt the web server's
records, which carry database and engine error text inside them and which
`WEB.md § Logger Configuration`, rule 5, already binds.

**Every record's timestamp is the project's canonical one, and that is a
contract.** The `time` attribute is always UTC, in the single format
`YYYY-MM-DDTHH:mm:ss.sssZ` — exactly three digits of milliseconds and an explicit
`Z` — for example `2026-09-03T15:28:27.652Z`. It is UTC whatever zone the
machine is set to, so a server log line and a task's `created_at` are directly
comparable and a log read in one time zone means the same instant as the same log
read anywhere else. `slog.TextHandler` stamps records in the **local** zone with
a numeric offset by default, which is neither UTC nor `Z`-suffixed, so the
handler MUST replace that attribute rather than accept what the standard library
produces. `DATA_FORMATS.md § Dates - ISO 8601 with UTC` is canonical for the
format and for the scope of the rule; what this section adds is that the rule
reaches every record the handler renders, the engine's included. The check is
made on a machine set to a zone other than UTC, where every record a server emits
— the two startup warnings among them — MUST carry the `Z` form, and where the
same records without the replacement carry the local offset instead.

**Publishing the timestamp is deliberately not publishing the line.** What is
fixed here is the timestamp and the one-record-one-line property, and nothing
further. The order of the attributes after `time`, the rendering of the level,
and the quoting of a value that contains whitespace or a control character are
`slog.TextHandler`'s, and they belong to the Go standard library rather than to
this project; fixing them here would give this specification a fact a toolchain
upgrade could falsify in silence, which is the hazard
[Dependency Maturity Risk](#dependency-maturity-risk) states for the engine and
which applies unchanged to the standard library. The one-line property is fixed
because two other rules rest on it: a record is dropped whole or not at all, and
a value carrying a newline cannot forge a second record on an operator's console
(`WEB.md § Log Integrity` is canonical for the second).

**The minimum enabled level is `INFO`, which is a decision rather than a default
accepted.** `DEBUG` records are not emitted. The engine emits two `DEBUG` records
per connection — one when it is accepted and one when it is closed — and
`rmp graph client` opens one connection per statement, so at `DEBUG` the log
grows with the number of statements a server has answered, while at `INFO` a
server that is doing nothing wrong stays quiet however many it has answered. That
difference is in the number of records per connection, which is countable, and no
byte figure is published for it. It is the same level `rmp web` enables
(`WEB.md § Logger Configuration`, rule 3).

**The two startup warnings reach stderr before the socket reaches stdout, and
that ordering is a guarantee.** The engine emits them when the Bolt server is
constructed, after the store is opened at step 6 of
[Server Startup](#server-startup) and before step 7; the queued records are then
flushed at step 7, ahead of the announcement. A caller that waits
for the announcement on stdout and then reads stderr therefore finds both
warnings there. The guarantee has to be stated because the sink below is
otherwise non-blocking and queued: without that flush the first complete line
reaches a line-oriented reader **after** the announcement — a gap that is nothing
to a person and everything to a program — and a caller reading the two streams in
that order sees no warnings and concludes the server issued none. What the
guarantee fixes is the **order** of the two events, which is observable without
timing either of them. Those are the warnings that say every client is admitted
without
credentials and that Bolt credentials travel in cleartext, so a deployment gated
on their presence would proceed on their absence. The flush is the one place the sink's
non-blocking property is deliberately suspended, and it is safe there for a
reason that does not hold later: at that instant no session exists, so nothing it
waits on is a statement being served.

**The stream is not a complete record of what happened, and it MUST NOT be read
as an audit log.** The sink between the handler and the file descriptor is
bounded and non-blocking. It holds a fixed number of rendered records, and when
the destination stops accepting writes and that queue fills, records are
**dropped** — oldest first — while the server goes on serving at full speed. This
is a limit, and it is stated as one rather than dressed as a guarantee. It is
deliberate for a reason that outranks completeness: a diagnostic channel MUST NOT
be able to stop the server. An unbounded sink puts a diagnostic write back on the
serving path, where a stderr that stops being read — a log shipper that dies, a
supervisor that stops reading, a `| head` — blocks the goroutine serving a
session, and through it the shutdown, because the engine's serve call waits for
those goroutines. Against an undrained stderr, a server with an unbounded sink
leaves statements unanswered and does not return from `SIGTERM` at all; with the
bounded sink it answers every statement it is sent and stops when it is told to.
Those two outcomes — every statement answered or not, the process exited or not —
are what a check asserts here. Oldest-first is deliberate too: the newest
records survive, because an operator reading a log after the fact needs the
outcome of an incident, and its beginning is usually the same flood repeated.

**The loss is declared rather than silent.** Once the destination accepts writes
again, the sink writes a record stating how many records were dropped since it
last said so, so a gap in the stream is an announced gap rather than an
unexplained one. The accounting is what is guaranteed, and it has three parts:

- **Every dropped record is counted in exactly one report.** No drop goes
  uncounted, and none is counted twice.
- **The counts of the reports sum to the number of records dropped**, so every
  record written to the sink is either delivered or counted: once the destination
  has accepted everything queued, the delivered records plus the reported counts
  equal the records written.
- **Each report precedes the first delivered record that follows the records it
  counts**, so it sits in the stream where its gap is.

**The number of reports is not guaranteed.** One stall of the destination can be
announced by more than one report — records can be dropped again after a report
has been prepared and before the destination accepts it — and each such report
counts only the drops since the one before it. A reader that needs the total adds
the counts; it MUST NOT assume one report per stall, and no promise is made about
how the drops of one stall are divided among its reports. Two further
consequences follow and neither is a defect. A destination
that never recovers receives no report either — but it has received nothing at
all, so a missing report is not a further loss on top of the missing records. And
a record is dropped whole: the handler renders a record complete and writes it
once, so a drop can never emit half a line. What survives is delivered in the
order it was written — the queue drops records but never reorders them — because
a log that is not an ordered account of what happened is not much of a log.

**The queued records are delivered before the process exits.** Whatever path the
process leaves by, the queue is emptied last — after the teardown of
[Server Shutdown and the Drain](#server-shutdown-and-the-drain) has written its
own final records, such as a store that failed to close or a shutdown checkpoint
that failed. That wait is **bounded**, by the retry policy's own total rather
than by a figure invented for it (`IMPLEMENTATION.md § Retry Logic`), because the
sink being emptied may be the dead one and an unbounded wait at exit would
reintroduce on the last line the hang the bound above exists to remove.

**A fail-stopped engine is reported once, as the invocation's own error line, and
the server stops.** The engine fail-stops when a commit-time update of its
secondary indexes is cut short by a panic: their state is then undefined, and the
engine refuses every later statement, transaction and commit with its fail-stop
error (`cypher.ErrEngineFailStopped`) rather than answer from, or write into,
indexes that may be wrong. The graph and the write-ahead log remain consistent
with each other, and reopening the store rebuilds the indexes from the recovered
graph. A server that went on serving would answer every statement with the same
refusal while appearing healthy, and nothing would tell the operator that a
restart is the remedy. So:

1. **The server recognises the condition from a statement's failure.** When a
   statement it executes fails with the engine's fail-stop error, the server
   treats the engine as fail-stopped. The statement during whose commit the
   index update failed reports a failure of its own rather than the fail-stop
   error; the first statement refused afterwards is the one that triggers the
   shutdown.
2. **The server stops checkpointing at once.** From the moment it recognises
   the condition, no further in-flight checkpoint starts, whatever the cadence
   makes due, because a fold would serialise indexes whose state is undefined. A
   fold that had already started before that moment is not interrupted.
3. **The server shuts down through its ordinary sequence, without the shutdown
   checkpoint.** It runs
   [Server Shutdown and the Drain](#server-shutdown-and-the-drain) from its first
   step and skips that sequence's step 4, so the statements already in flight are
   drained, no fold is taken, the lock is released and the socket is removed.
   Every acknowledged commit stays durable in the write-ahead log, and the next
   open replays it and rebuilds the indexes from the recovered graph.
4. **The server writes exactly one line for the condition, and exits 1.** The
   line is the invocation's own error line of kind 2 above, with
   `utils.ErrGraphServer`; it is written once however many statements met the
   refusal, after the shutdown sequence and its queued records, and
   [Error Handling and Exit Codes](#error-handling-and-exit-codes), rule 12,
   publishes it.

### Concurrency Inside the Server

The store's only concurrency control is MVCC, and the server is the first place in
this product where that is observable.

Until now every statement ran in a process of its own that ran exactly one
transaction, so no two of Groadmap's transactions ever overlapped and the engine's
conflict path was unreachable. A server runs many transactions concurrently in one
process. What that means is fixed by the engine and is not Groadmap's to choose:

1. **Readers never block and are never blocked.** A read transaction takes no lock
   and pins one committed snapshot for its life.
2. **Writers do not exclude one another.** Beginning a transaction acquires
   nothing: no writer serialisation, no visibility barrier, and no lock of any
   kind. Two write transactions against the same roadmap run at the same time.
3. **A write-write collision is detected rather than prevented.** The first
   updater wins, and the loser's transaction fails with a retriable serialisation
   conflict, reported as `Neo.TransientError.Transaction.Outdated`.

   **The same code carries a second condition, a revoked snapshot, and only the
   message tells the two apart.** The engine retains, for every pinned snapshot,
   the versions that snapshot can still see, and it bounds that retention by its
   MVCC retention budget. When concurrent writes push the retained versions past
   that budget, the engine revokes pinned snapshots, and a statement reading
   under a revoked snapshot fails. The engine's Bolt server reports that failure
   under the same code, `Neo.TransientError.Transaction.Outdated`, and a failure
   crosses the protocol as a code and a message and nothing else. Only the
   message differs: for a lost conflict the server forwards the engine's own
   text, which contains `mvcc: serialization conflict`, possibly inside a longer
   message; for a revoked snapshot it forwards its generic internal-error
   message, which names the server session and nothing else. Groadmap does not
   set the retention budget, so the engine's default is in force. Every Groadmap
   surface sends each statement outside an explicit transaction, and under that
   mode only a read-only statement can have its snapshot revoked; a statement
   that writes cannot.
4. **That code is a normal outcome and MUST be retried, whichever of its two
   conditions it carries.** It is not a fault,
   it does not indicate a defect in the statement, and it MUST NOT be surfaced to
   the caller on its first occurrence. Every client this product ships retries it,
   under the loop of the project's single retry policy and under that policy's
   **full-jitter** delay shape rather than its fixed ladder (see
   `IMPLEMENTATION.md § Retry Logic`, canonical for both shapes and for the
   reasoning that chooses between them), and reports a failure only when that
   policy or the caller's own deadline is exhausted. **The policy stays single.**
   The shape is a second entry point of the one package that owns retrying,
   selected by the caller; it is never a constant moved out of that package for
   this caller's benefit, and never a loop the client keeps privately.

   **The client splits the code by its message, and that split is the one place a
   Groadmap surface reads the engine's message to classify a failure.** A failure
   under `Neo.TransientError.Transaction.Outdated` whose message contains the
   substring `mvcc: serialization conflict` is a write conflict; every other
   failure under that code is a revoked snapshot. The match is a substring match,
   so a conflict text the server wraps in a longer message is still a conflict.
   Both conditions are retried under the same policy — the same attempts, the
   same delay shape and the same total — because neither committed anything and
   a retry of either runs against a fresh snapshot. The split decides one thing
   only: which line reports a retry that is exhausted (rule 9). It is applied to
   each attempt, and the attempts of one run need not agree: a run can meet a
   conflict on one attempt and a revoked snapshot on the next. **The last
   attempt decides.** When the policy is exhausted, the line written is the one
   of the condition the last attempt was refused with — the conflict line if
   that attempt lost a conflict, the revoked-snapshot line if its snapshot was
   revoked — whatever the earlier attempts met. The code alone
   cannot decide it, because the engine's server gives both conditions that code,
   and the message is all that remains.

   **The default falls on the revoked snapshot, and that is the safe direction.**
   Were the engine to reword its conflict text, a conflict would be reported as a
   revoked snapshot, and a revoked snapshot would never be reported as a
   conflict. Both lines state that nothing was written and that the statement is
   valid and may be run again, so such a misreport changes only the second half
   of the remedy. A rewording does not pass unnoticed: a test against the real
   engine, with the retention budget forced to one byte so that a revocation is
   produced on demand, pins the split
   ([Acceptance Criteria](#acceptance-criteria), criterion 109).

   **One concurrent refusal is retriable in fact and is still not retried.** A
   transaction that frees a `UNIQUE` value — for example by deleting the node
   that holds it — releases it only once the transaction is visible. A concurrent
   transaction that writes the same value inside the window between the freeing
   transaction's commit decision and its visibility is therefore refused with a
   constraint violation, reported as
   `Neo.ClientError.Schema.ConstraintValidationFailed`, and the same write run
   again once the freeing transaction is visible succeeds. The engine's own
   changelog records this as a behaviour change, in its entry "Readers can no
   longer briefly see two holders of a `UNIQUE` value": the release was moved
   after publication so that no reader ever sees a value held twice. The clients
   this product ships do **not** retry it. They retry
   `Neo.TransientError.Transaction.Outdated` and nothing else, because both
   conditions that code carries committed nothing and succeed when run again,
   while `ConstraintValidationFailed` is equally the
   code of a genuine violation — a write of a value another node still holds —
   and the two arrive identical, so a client cannot tell which one it has. A
   retry of a genuine violation would only fail again, under a delay, and a
   policy that retried every violation would turn each one into an exhausted
   retry. The refusal therefore reaches the caller on its first occurrence, as
   any statement the engine refuses does
   ([Error Handling and Exit Codes](#error-handling-and-exit-codes), rule 2), and
   nothing was written. A caller that knows it is racing a transaction that frees
   the value MAY run the statement again; whether to do so is the caller's
   decision, because only the caller knows which case it is in.
5. **A retry is safe because the conflict is detected before anything is
   applied.** The losing transaction committed nothing, so re-running its
   statement runs it against a graph that never saw it. A statement that is not
   idempotent is therefore no less safe to retry here than it was to run once. A
   statement whose snapshot was revoked is safe to retry for a plainer reason: it
   is read-only, so it wrote nothing, and its retry takes a fresh snapshot. A
   statement that commits in batches is outside this rule: the conflict of one of
   its batches arrives under a code of its own, after earlier batches may have
   committed, and is never retried
   ([Error Handling and Exit Codes](#error-handling-and-exit-codes), rule 13).
6. **Two things still serialise inside the engine, and neither is a writer lock.**
   The application of a committed transaction to the in-memory graph runs in
   transaction-sequence order after that transaction is durable, and a checkpoint
   quiesces writers for the instant in which it captures the graph. Neither is
   observable to a client as exclusion. Both are stated so that "MVCC is the only
   concurrency control" is not read as "nothing is ordered".
7. **The delay before a retry is load shedding, and not a wait for the winner to
   commit.** Rule 3 invites the opposite reading — the first updater has already
   committed, so the loser has nothing left to wait for and should re-send at
   once — and that reading is wrong by a wide margin rather than by a little.
   A client that re-sends immediately stays in the contending set and keeps it
   saturated, so the conflict rate rises with the load the retries themselves
   offer, and a set under that load does not clear. A loser that waits removes
   itself from that set. `IMPLEMENTATION.md § Retry Logic` is canonical for the
   shape that reasoning produced.
8. **The failure this retry exists against is a property of a single hot node
   rather than of concurrency, and that is the most useful thing a caller can be
   told.** Writers spread across distinct nodes barely collide; writers
   converging on one node collide steadily however few of them there are.
   Holding the writer count fixed and varying only the number of distinct nodes
   written, only writers that all share **one** node exhaust the retry at all;
   the same writers spread over more nodes stop exhausting it.
   `IMPLEMENTATION.md § Retry Logic` is canonical for that shape, and this rule
   does not restate it. A
   caller that meets this failure is therefore not being told to reduce its
   concurrency. It is being told that all of its writers are landing on one
   node — which is the shape this project produces itself when several agents
   stamp provenance on the same node — and the remedy that removes the failure,
   rather than moving the threshold at which it appears, is to spread those
   writes across distinct nodes. The rule speaks of the conflict alone: a
   revoked snapshot is not a hot-node shape, because the statement that meets it
   writes nothing, and its remedy is the read's own (rule 9).
9. **An exhausted retry is reported as itself, and is not left to be inferred
   from the engine's diagnostic.** A caller that has spent the whole retry budget
   losing conflicts has exactly one decision to make — run the statement again,
   or correct it — and the two courses are opposite: treating contention as a bad
   statement stops work that was right, and treating a bad statement as
   contention re-runs a write that may not be idempotent. The failure therefore
   carries a line of its own, whose text is `rmp`'s own from end to end: it names
   the contention, states that nothing was written, and says what to do about it.
   `COMMANDS.md § Graph Management` publishes the exact line, and
   [Error Handling and Exit Codes](#error-handling-and-exit-codes), rule 7,
   states the class it carries.

   **A retry exhausted on revoked snapshots carries a line of its own too, and
   not the conflict's.** The conflict line tells the caller to spread concurrent
   writes across distinct nodes, which is no remedy for a read-only statement:
   it wrote nothing to spread. Its line is `rmp`'s own text from end to end as
   well: it states that concurrent writes outpaced the read and that its
   snapshot was revoked on every attempt, states that nothing was written, and
   names the remedy — run the statement again, narrow the read, or run it when
   writes are quieter. `COMMANDS.md § Client Error Cases` publishes the exact
   line.

   **A run whose attempts met both conditions reports the last one.** Every
   attempt of such a run was refused under the same code, and the line written
   is the one of the condition the last attempt met, as rule 4 states: a run
   that ends on a lost conflict writes the conflict line, and a run that ends on
   a revoked snapshot writes the revoked-snapshot line. The condition that
   stopped the statement is the one whose remedy the caller is given.

### Durability and Checkpointing in a Long-Lived Process

Durability does not weaken because the process is long-lived: a commit is durable
before it is acknowledged, and that is what makes an acknowledgement mean
something.

1. **The commit protocol is the engine's and is unchanged.** Every operation of a
   transaction is appended to the write-ahead log, then a commit marker, then one
   synchronisation to disk, and only then is the transaction applied in memory.
   The protocol's acknowledgement is written after that call returns, so a client
   reading a successful commit is reading one that is already on disk, and a crash
   recovers all of a transaction or none of it.
2. **The engine MUST be the one with a write-ahead log behind it.** An engine
   constructed over a bare in-memory graph accepts every write, acknowledges every
   commit, warns about nothing, and loses all of it when the process ends. The
   constructor that avoids this is fixed by
   [Engine Constructor by Path](#engine-constructor-by-path), and the server is on
   that one path like every other surface.
3. **The server checkpoints; it does not checkpoint per write.**
   [Synchronous Checkpoint on Write](#synchronous-checkpoint-on-write) fixes when
   a checkpoint is owed, not that one follows every write. A full snapshot after
   every committed write would make every write cost the whole live graph while
   its neighbours waited for the quiesce that capture takes, so the server folds
   at the moments rules 4 and 5 fix.
4. **The server MUST checkpoint at shutdown when, and only when, the write-ahead
   log has grown since it was last folded**, after the drain and before it
   releases the lock, so that the log the next open replays is short and the
   snapshot on disk is current. The condition is the one
   [Synchronous Checkpoint on Write](#synchronous-checkpoint-on-write) fixes, and
   the server MUST apply the single realisation of it that the store lifecycle
   owns rather than a second one beside it: one comparison and one mark, so that
   no copy can drift from it. A shutdown that owes no fold writes no snapshot and
   truncates nothing: `snapshot/` and every file of the write-ahead log are left
   byte for byte as the server found them, save only that closing the log makes
   durable whatever records were appended to it without a synchronisation of
   their own — the node-identifier reservations a failed or cut write leaves
   behind ([Statement Time Budget](#statement-time-budget), rule 3). That is what
   rule 8 below requires of the shutdown.

   **A fail-stopped engine is the one exception to this rule and to rule 5.**
   Once the server has recognised that the engine fail-stopped, it starts no
   further fold, and its shutdown takes none even when the log has grown, because
   a fold would serialise indexes whose state is undefined (see
   [Server Diagnostics on Stderr](#server-diagnostics-on-stderr)). The unfolded
   tail is left for the next open to replay.

   **"Grown since it was last folded" counts every record of the log that no fold
   has covered, including the records it already held when the server opened the
   store.** Every record in the log carries a logical position, positions only
   grow, and neither a fold nor the truncation that follows it moves them
   ([Synchronous Checkpoint on Write](#synchronous-checkpoint-on-write), step 3).
   The question is therefore always the same one: does the log's durable end lie
   beyond the position up to which the last fold covered it? The mark that answers
   it is that position. When the server opens the store, the mark is the position
   the snapshot it was opened from records as covered — the start of the log when
   the store has no snapshot — and **not** the log's end at open: a server that
   was killed leaves records beyond the snapshot's position, the next server
   replays them at open, and that replay does not fold them, so they count as
   grown from the moment the store is opened. History a store held in an earlier
   on-disk format is not such a tail: the engine folds it while it converts the
   store, before the open returns, and the snapshot that conversion wrote is the
   one the store is opened from, so the mark starts at or beyond the end of that
   history and the conversion alone owes no fold
   ([Graph Store Format Migration](#graph-store-format-migration), rule 11). A server that opens a store with such a tail folds it at
   the first due instant of its cadence (rule 9) even if it receives no write, or
   at shutdown if it stops first. A shutdown that finds no record beyond the mark
   owes nothing and writes no snapshot.

   **After a fold, the mark is a position the fold is proven to have covered, and
   never one beyond the position it captured.** The fold captures the graph at one
   transaction boundary and covers the log up to that boundary's position (rule
   10). The mark MAY be set to the log's durable end read before the fold was
   requested, which the capture is proven to have reached, rather than to the
   captured position itself; the cost of that choice is at most one further fold,
   and it never records an unfolded record as folded. A fold that failed moves
   nothing, and the fold stays owed.

   **The shutdown does not close the transactional store, and node `id()`
   values may therefore jump across a restart.** The engine issues node
   identifiers from batches it reserves in the write-ahead log, and the
   transactional store's own close appends the exact high-water mark of every
   batch, so that the next open resumes where the last identifier was issued.
   Calling that close would append to the log on every shutdown, an idle one
   included, and an idle shutdown MUST leave every file of the log byte for byte
   as it found it (this rule, and rule 10). The shutdown therefore does not call
   it, and the next open treats each reserved batch as it would after a kill:
   the identifiers left unissued in it are skipped, never reissued. The
   consequences are bounded to the value of `id()`:
   - a node created after a restart can receive an `id()` far above the highest
     one issued before it, and the gap grows with every restart;
   - `id()` values are unique and are never reused, but they are not dense and
     do not count nodes, and a caller MUST NOT infer a node count, an order of
     creation across restarts, or the absence of a node from them;
   - no node, relationship, property, label, index or constraint is affected,
     and a node's own identifier does not change across a restart.

   A caller that needs a stable, meaningful identity for a node uses its `key`
   property ([Node Key Uniqueness](#node-key-uniqueness)), not `id()`.
5. **The server MUST also checkpoint while it runs, and only when the
   write-ahead log has grown since it was last folded**, because the log
   otherwise grows for the whole process lifetime and the cost of recovering from
   a kill grows with it. That checkpoint MUST be driven through the engine's
   commit serialiser, so what it captures is a real transaction boundary and not a
   graph caught mid-commit. Its condition is rule 4's condition, applied through
   the same single realisation and the same mark, and rules 9 and 10 fix how the
   cadence consults it.
6. **The cadence of that checkpoint is an operational choice, and no value for it
   is fixed here.** Its cost is proportional to the live graph size (see
   [Lock Contention](#lock-contention)) and its benefit is proportional to how
   fast the log is growing, which is a property of the workload. Neither quantity
   is knowable from this document, and this project publishes no figure for
   either (`BUILD.md § No Benchmarks and No Performance-Measurement Tests`). What
   is fixed here is that a cadence exists and that it is bounded by something
   other than the process's lifetime.
7. **A checkpoint failure does not fail a write that has already committed
   durably.** The write succeeded, the
   log is intact, the next successful checkpoint reconciles the snapshot, and the
   failure is a diagnostic rather than a failed statement (see
   [Synchronous Checkpoint on Write](#synchronous-checkpoint-on-write)). The
   reconciliation is what an over-long field does not get: it is committed state,
   so it refuses every later checkpoint too, and the server reports it as its own
   condition on both checkpoint paths, because it holds the error of each (see
   [Field Length Limits](#field-length-limits), rules 6 to 9).
8. **An unconditional checkpoint is a wasted write of the whole graph, and it
   would break the idle guarantee; that is why rule 4's condition is a
   requirement rather than an optimisation.** A fold serialises the whole live
   graph and rewrites the whole snapshot, so a fold taken when nothing was
   appended costs work that grows with the graph and changes files that rule 10
   requires an idle server to leave byte for byte. The condition is what keeps a
   server that received no write from writing at all.

   **A cut write leaves no material residue for a fold to publish.** A statement
   the deadline cuts while it is writing is rolled back whole, and the rollback
   restores the physical state as well as the logical graph: the node keys
   the statement minted for the nodes it created are released, and the
   identifiers they held become holes that cost no memory and that the engine
   never reissues. What survives the rollback is therefore only the reservation
   of those identifiers. Measured at the pinned engine, after a seed write, one
   cut `MATCH (a),(b),(c) CREATE ()` and a shutdown, the snapshot the shutdown
   fold wrote was smaller by more than three orders of magnitude, and that fold
   shorter by more than two, than under the engine pinned before, which kept a
   place in the snapshot for every identifier the cut statement had reserved; a
   `MATCH (n)` over either store returns exactly the nodes the graph held before
   the statement ran. The control isolates the cause to the write path: one cut
   **read** over the same store appends nothing and leaves the store
   byte-identical.

   **Rule 4's condition keeps the cut statement from making a fold owed.** A cut
   statement commits nothing, so no fold is owed on its account, and neither the
   shutdown nor any in-flight fold takes one because of it. The statement does
   leave the engine's reservations for the nodes it created in the write-ahead
   log ([Statement Time Budget](#statement-time-budget), rule 3); they become
   durable at the log's next synchronisation, recovery replays them, and the
   identifiers they reserve stay reserved across a restart and are never
   reissued, including by the next fold that runs for any reason — owed by a
   genuine write, or by those records themselves as a tail no fold has covered
   (rule 4). This is the engine's behaviour and Groadmap accepts it as the
   expected one: it changes no node, relationship, property, label, index or
   constraint, and Groadmap neither prevents nor removes it.
9. **Groadmap drives the in-flight fold itself, and the cadence decides only when
   a fold is due; the condition decides whether it runs.** The engine's own
   checkpoint loop folds unconditionally: it serialises the whole graph and
   rewrites the whole snapshot at every fold it takes, whether or not anything was
   appended since the last one. The server therefore does not leave the decision
   to fold to that loop: the loop is given no cadence of its own and folds only
   when the server asks it to (see
   [Synchronous Checkpoint on Write](#synchronous-checkpoint-on-write)). At each instant the cadence of rule 6 makes a fold due, the
   server observes the write-ahead log's **durable end** — the position just past
   the last record its last synchronisation to disk covers — and folds when, and
   only when, that position lies beyond the mark of rule 4, which is to say when
   the log holds a durable record no fold has covered. That
   observation is the whole of the gate: it is taken at the instants the cadence
   makes a fold due and at no other time, it reads one value, and it costs nothing
   that grows with the graph. A due fold the gate withholds is not a fold: the
   cadence stays due, and the gate is consulted again at the cadence's next check,
   so a write that arrives after any idle interval is folded no later than the
   cadence would have folded it on a server that had never been idle. Because the
   server requests each in-flight fold, it holds that fold's error as it holds the
   shutdown checkpoint's.
10. **What the gate changes, and what it leaves exactly as it was:**
    - **An idle server writes nothing once nothing is left to fold.** A server
      that receives no write — whether no client connects or every statement it is
      sent appends nothing — and whose log held no unfolded tail when it opened the
      store leaves `snapshot/` and every file of the write-ahead log byte for byte
      as it found them for as long as it runs, at every due instant of the
      cadence, as the shutdown of rule 4 already leaves them. A server that opened the store with such a tail folds it
      once, at the first due instant, and from then on writes nothing while it
      stays idle (rule 4).
    - **A server that receives one write folds it.** The first due instant of the
      cadence after that write is durable finds the log grown and folds, whether
      or not any further write follows; a server stopped before that instant folds
      it at shutdown under rule 4. The gate never withholds a fold that would fold
      something.
    - **A write that becomes durable while a fold runs is not covered by that
      fold, and it is folded by a later one.** A fold captures the graph at one
      transaction boundary and covers the log up to that boundary; writers keep
      committing while it writes the snapshot, and what they append lies beyond it
      and survives its truncation. Those records MUST count as grown since the last
      fold, so the next due instant, or the shutdown, folds them. What a fold
      covered is therefore at most the position it captured, never the durable end
      read after it returns: taking that end as the new mark would record the
      unfolded records as folded, and a server that then received no further write
      would neither fold them in flight nor at shutdown (rule 4).
    - **The in-flight fold and the shutdown checkpoint never run at the same time**,
      and they share one mark, so each sees what the other folded.
    - **The cadence is unchanged.** When a fold becomes due, and how often the
      cadence checks, are exactly what rule 6 leaves them; the gate decides only
      whether a due fold writes. Choosing a different cadence is not part of this
      rule.
    - **The shutdown checkpoint is unchanged.** Rule 4 governs it exactly as
      before; the gate adds nothing to it and removes nothing from it.

### Server Resolution

**This section is the single statement of how a caller reaches a roadmap's graph
server, and every surface that reaches a graph follows it.** `rmp graph client`
follows it, and so does the web graph data endpoint (see
`WEB.md § Knowledge Graph from the GoGraph Store`). Neither states a rule of its
own; each states only the outcome its own surface reports for each of the four
states below.

**There is one way in, and this section is it.** `rmp graph serve` is the only
process that opens a roadmap's graph store
([Engine Constructor by Path](#engine-constructor-by-path)), so the only question a
caller has is whether a server is there. Three of the four answers below are
failures, and none of them is a fall back onto the store: no caller has a second
path to fall back to. That is what the rule buys — a server's hold on the exclusive
advisory lock lasts as long as its process does, and no finite wait can be sized
against a hold with no upper bound (see [Lock Contention](#lock-contention)), so a
caller that reached the store directly against a served roadmap would wait its
whole wait budget and then fail, on every invocation, for as long as the server
ran. Removing the second path removes that outcome rather than merely avoiding it.

**The resolution is a probe, and the probe is bounded.** The caller resolves the
socket **in force** — the path derived from the roadmap, or the value of
`--socket` where the surface publishes that flag (see
[Socket Path and Permissions](#socket-path-and-permissions), rule 2) — connects to
it, and completes the protocol handshake. The whole probe carries a deadline of the project's backoff total,
2500 ms (see `IMPLEMENTATION.md § Retry Logic`), reused here as the allowance for
a cost that is local and scheduling-bound rather than an I/O one: connecting to a
socket in the local filesystem either succeeds or fails inside the kernel, and the
handshake is one exchange with a process on the same machine. The probe is not
retried. It is spent before the statement starts.

The four states, and what each surface does with each:

In the table below, "the socket" is always the socket in force for that
invocation or request, never the derived path specifically.

| State | How the caller recognises it | `rmp graph client` | The web graph data endpoint |
|-------|------------------------------|--------------------|-----------------------------|
| **Not served: no socket** | The socket path does not exist | Fail with `utils.ErrGraphServer`, exit code 1, reporting that no server is listening | The graph is unavailable: HTTP `503` |
| **Not served: nothing listening** | The connection is refused, which is what a socket file left behind by a killed server answers | As above, and the leftover file is neither a different condition nor removed | As above. HTTP `503` |
| **Served** | The connection is accepted and the handshake completes inside the probe deadline | Send the statement to the server. Exit code 0 on success | Send the statement to the server. HTTP `200` on success |
| **Unreachable** | The connection is accepted but the handshake does not complete inside the probe deadline, or the connection fails for any reason other than the two above | Fail with `utils.ErrGraphServer`, exit code 1 | The graph is unavailable: HTTP `503` |

Rules:

1. **A leftover socket file is not a condition of its own, and no caller removes
   one.** A server that was killed leaves its socket behind, and the refusal a
   connection to it receives is the whole of the evidence needed to conclude that
   nothing is listening. For every surface that is the same fact as an absent
   socket and carries the same outcome, so the two are not distinguished in what
   the caller reports. The caller does **not** remove the file: removing one is
   the next server's business, and a caller that removed one would race a server
   that was binding it.
2. **Every answer but a completed handshake is a failure.** The two definite
   negatives above mean "no server is listening"; everything else — a handshake
   that does not complete, a permission the caller does not have, a path that is
   not a socket — means "a server could not be reached". The two are reported
   apart because they call for different actions: the first says to start a
   server, the second says that something is answering on that path and is not
   serving this roadmap's graph.
   `COMMANDS.md § Graph Server Socket Error Lines` publishes the exact line each
   of these failures writes.
3. **No caller opens the store, on any outcome.** Resolution decides whether a
   statement can run, not where it runs, because there is only one place it can
   run. A caller takes no advisory lock, creates no graph directory, and runs no
   recovery, whether the probe succeeded or failed.
4. **A connection lost once the statement has been sent is a failure, and the
   caller MUST NOT try to resolve it by running the statement again.** The
   statement may already have committed on the server: the commit is durable
   before it is acknowledged, so a connection that dies between the two leaves the
   caller unable to tell whether it happened. A second run would apply it twice.
   The
   invocation therefore fails and reports what it can honestly report — that the
   connection to the server was lost and the statement's outcome is unknown.
   `rmp graph client` fails with `utils.ErrGraphServer` and exit code 1. The web
   graph data endpoint answers HTTP `400` with the `execution` kind, because the
   failure surfaced once the statement was running, which is where
   `WEB.md § Query-Bar Error Handling` already draws that boundary. A connection
   the client closed itself is not lost: neither the close on the received
   result ceiling nor the close on a message larger than the client accepts
   falls under this rule, and each is reported by its own line
   ([Received Result Ceiling](#received-result-ceiling), rules 4 to 6).
5. **The statement crosses unchanged.** The caller sends the statement it was
   given. The node-`LIMIT` injection the web endpoint performs is applied before
   the statement is sent (see `WEB.md § Graph Data Endpoint`). Resolution decides
   whether a statement runs and changes nothing about what runs.
6. **The result is the same result on both surfaces, and the documents that
   carry it are not.** A statement produces the same values for the same elements
   whichever surface submitted it, and which surface that was is not observable in
   what the engine answered. The two then render those values differently, by
   design: the CLI publishes the columns-and-rows object and the endpoint a graph
   view of nodes and edges. `DATA_FORMATS.md § Graph Client Result` is canonical
   for the mapping that makes the first half true of a result carried over the
   protocol.
7. **The statement budget is the server's, and the caller keeps a backstop of its
   own.** The server bounds the statement at the statement budget (see
   [Server Options](#server-options)), and the caller keeps a deadline so that a
   server which answers nothing at all cannot hold it for ever. **The caller's
   deadline is the wait budget, statement budget plus backoff total, and never the
   statement budget itself.** The reason is a false report the equal values would
   produce: a statement that commits a few milliseconds before the budget expires
   has its acknowledgement in flight when a caller-side deadline of exactly the
   budget fires, and the caller would then print the budget line — which states
   that nothing was written — over a write that had succeeded. Giving the caller
   the later deadline makes the server's typed failure the one that arrives, so
   the budget line is printed only when the engine really did cut the statement
   and really did roll it back. The caller's own deadline is a backstop, and when
   it is what fires the failure is reported as an unanswered server rather than as
   a budget exhaustion: the connection is intact, the server is alive, and the
   statement's outcome is unknown. That is what a statement the budget cut
   **mid-write** looks like from outside, because the engine's undo replay runs
   past the deadline by a factor nothing bounds (see
   [Statement Time Budget](#statement-time-budget)). Both bounds are derived from
   one declaration, so they cannot disagree about the value.

   A statement genuinely cut by the budget therefore reports the same class of
   failure at either surface: exit code 1 for `rmp graph client`, and an execution
   failure with HTTP `400` for the web graph data endpoint.
8. **A retriable serialisation conflict is retried, and is not surfaced on its
   first occurrence.** It is a normal outcome (see
   [Concurrency Inside the Server](#concurrency-inside-the-server)), and a caller
   that surfaced it at once would report a defect where the store reported
   ordinary concurrency. The retry runs under the loop of the project's single
   retry policy and under that policy's full-jitter delay shape (see
   `IMPLEMENTATION.md § Retry Logic`) and is bounded additionally by the caller's
   own deadline, whichever ends first. Two outcomes follow, and each is reported
   as itself: a caller whose **retry policy** is exhausted — every attempt having
   collided — fails with a line of its own that names the contention, states that
   nothing was written, and says what to do about it, because at that point the
   conflict is the outcome and a caller unable to tell it from an invalid
   statement would have nothing to act on; `COMMANDS.md § Graph Management`
   publishes that line. A caller whose **deadline** expires first fails as that
   deadline requires, under rule 7. A revoked snapshot arrives under the same
   code as the conflict and is retried under the same policy and the same
   deadline; a caller whose retry policy is exhausted on it fails with the
   revoked-snapshot line instead, which `COMMANDS.md § Client Error Cases`
   publishes (see [Concurrency Inside the Server](#concurrency-inside-the-server),
   rules 3, 4 and 9).

   **The retry gives up with most of the caller's deadline unspent, and that is
   deliberate rather than an oversight.** The retry policy's total is 2500 ms and
   the caller's deadline is the wait budget, 7.5 seconds, so an exhausted retry
   reports its failure with roughly five seconds of that deadline still in hand.
   The headroom is not the retry's to spend: it belongs to the statement, and it
   exists so that a statement the server is still lawfully executing — for up to
   the whole statement budget, and past it while the engine undoes a cut write —
   is not cut short by the caller's own backstop, which is the whole of rule 7's
   reasoning. Spending it on retries instead would make the wait budget's
   published derivation false and would put a conflict within a second and a half
   of being reported as a server that did not answer and a statement whose
   outcome is unknown, which for a conflict whose loser provably committed
   nothing would be false rather than merely cautious. Lengthening the retry was
   considered against reshaping it and rejected in favour of the shape (see
   `IMPLEMENTATION.md § Retry Logic`), so the headroom would buy nothing the
   shape has not already bought inside 2500 ms.
9. **Resolution runs once per invocation and once per request, and its outcome is
   not cached.** A short-lived invocation has nothing to cache the outcome for, and
   a web request that cached one would act on a server that had since stopped.
10. **The path resolved is the path in force, and the surfaces differ only in
    whether a caller can set it.** `graph client` and `graph serve` each take
    `--socket` and each default it identically; the web graph data endpoint takes
    none and resolves the derived path. Everything else in this section is the
    same on both surfaces, and the asymmetry has exactly one consequence, stated
    in [Serving on a Non-Default Socket](#serving-on-a-non-default-socket).
11. **No surface has a second path, and that is now the whole of the rule.** The
    subcommand that once opened the store when nothing answered has been
    withdrawn, and the web graph data endpoint that once did the same reaches the
    graph through the same client as `rmp graph client`. What used to be a choice
    between two paths is a single question with one affirmative answer, so
    "resolution" here means finding the server and nothing more; see
    [The Bolt Client](#the-bolt-client).
12. **A resolved path longer than the platform's socket-path bound is settled
    before the probe, and it is settled the same way on every surface.** A path
    that cannot be bound cannot be listened on, so probing it can tell a caller
    nothing it does not already know. It is **not** one of the two definite
    negatives the first two states describe: those report that no server is
    listening now, while a path over the bound reports that none can ever listen
    there, and the second fact is not served by the answer the first one gets.
    The resolution therefore fails before the probe — on `rmp graph serve` and
    `rmp graph client` alike, and the web graph data endpoint refuses the request
    — whether the path was derived from the roadmap or supplied through
    `--socket`. [Socket Path Length](#socket-path-length) is canonical for the
    bound, for the line each of these failures publishes, and for why the rule is
    uniform.

### The Bolt Client

`rmp graph client` and the client half of [Server Resolution](#server-resolution)
are one implementation rather than two, and the web graph data endpoint is on that
same one. The subcommand is a thin wrapper over the shared client: the same
connection, the same statement, the same retry, and the same mapping of protocol
values onto JSON. A second implementation would be a second set of answers to
every question this section settles.

**"The same client" means the same code, not the same command.** The web graph
data endpoint reaches the graph by calling the shared client directly, in its own
process (see `ARCHITECTURE.md § 9. internal/graphclient/ and reaching a graph
server`). It MUST NOT reach it by running `rmp graph client` as a child process.
Spawning one would put a process boundary, an argument-quoting layer, an exit code
and a second copy of the output serialisation between the endpoint and the answer
it is required to give, and it would make the endpoint's behaviour depend on the
binary found on a path rather than on the code it was built from. What both
surfaces share is the mechanism; what each keeps is its own way of reporting a
failure, which is a CLI exit code on one and an HTTP status on the other.

What the subcommand adds over that shared client is what a command-line surface
adds. It reads the statement from `-q` / `--query` or from standard input under
the rules [Cypher Input Source and Precedence](#cypher-input-source-and-precedence)
already fixes, it serialises the result to stdout, it writes diagnostics to
stderr, and it chooses an exit code.

What it deliberately does not do is fall back. A roadmap with no server listening
is a failure for this subcommand and not a signal to open the store: its contract
is that it speaks to a server, and no surface may open a store the server owns.
Since the withdrawal of the direct path this is no longer a property that
distinguishes the subcommand from a sibling — there is no sibling — but it remains
the property a caller must be able to rely on: a result from this subcommand is
evidence that a server was reached.

How the shared client pulls a result from the server, and the ceiling on how much
of it the client receives, are specified in
[Received Result Ceiling](#received-result-ceiling); both receivers inherit them
from this one client.

### Received Result Ceiling

**The client receives a statement's result in bounded batches, and it receives
at most 256 MiB of it.** The engine streams a read's rows to the client as the
client pulls them, so the memory a read costs falls on the process that receives
the rows ([Peak Resident Memory](#peak-resident-memory)). This section is
canonical for how the shared client pulls a result, for the ceiling on what it
receives, and for what happens when a result exceeds that ceiling. It binds both
receivers — `rmp graph client` and the web graph data endpoint — because both
receive through the one client ([The Bolt Client](#the-bolt-client)). Neither
states a rule of its own; each states only how it reports the failure.

1. **The result is pulled in batches of 1000 rows.** Once the statement's `RUN`
   has succeeded, the client sends `PULL` with `n` set to `1000`. While the
   `SUCCESS` that ends a batch carries `has_more` set to true, the client sends a
   further `PULL` with the same `n`; once it carries `has_more` set to false, the
   result is complete. The client never sends a `PULL` whose `n` is `-1`. A
   result of at most 1000 rows therefore takes one `PULL`, and a result of more
   takes one `PULL` per started batch of 1000 rows. The batch size is a count of
   rows, not of bytes, and it is a constant of the client rather than an option
   of either surface. It decides how many records one round trip carries and
   nothing about the ceiling, which rule 3 counts per record. The statement time
   budget is unaffected: the server's deadline covers the walk over the result
   across every `PULL` of it ([Statement Time Budget](#statement-time-budget),
   rule 1), so the round trips between batches neither extend nor shorten it.
2. **The ceiling is 256 MiB per statement, and it is fixed.** It is 268,435,456
   bytes. No flag, environment variable or request parameter changes it on
   either surface, exactly as none changes the statement time budget or the
   retry budget. It is one declaration, which the client reads and from which the
   published error line renders its figure, so the value and the line cannot
   disagree.
3. **What is counted is the bytes of the records received for the statement.**
   For each `RECORD` message the client receives in answer to the statement's
   `PULL` messages, the count adds the length of that message as reassembled from
   its chunks: the PackStream encoding of the `RECORD` structure, its marker,
   signature and field list included, with the chunk headers and the
   end-of-message marker excluded. Nothing else is counted: not the `SUCCESS`
   that answers `RUN` and carries the column names, not the `SUCCESS` that ends
   each batch, and not the notifications, plan, profile or counters the final
   `SUCCESS` carries. The count belongs to one attempt. When the retry policy
   re-sends a statement ([Concurrency Inside the Server](#concurrency-inside-the-server),
   rule 4), the rows the abandoned attempt received are dropped and the count
   starts again at zero.
4. **A result is within the ceiling for as long as its count does not exceed
   it.** A result whose count equals 268,435,456 bytes is received and published
   whole. The first `RECORD` that takes the count above that value ends the
   reception: the record is dropped without being mapped, so the rows the client
   holds never amount to more than the ceiling. The client holds that one record
   transiently while it reads it.

   **A single message is bounded twice more, by the protocol library the client
   reads with, and a row larger than either bound fails on its own.** The
   library's chunk reader refuses a message whose reassembled length exceeds its
   limit on one message, and its PackStream decoder refuses a message whose
   decoded collections — lists and maps — exceed its budget for one message.
   Both values belong to the engine's module, and this specification does not
   restate them: at the pinned engine each is below the ceiling, so no single
   record can reach the ceiling on its own, and a row the engine can produce —
   the engine admits strings and lists far larger than either bound — meets
   these limits first. Every Groadmap surface reads with them unchanged; neither
   surface raises them. When either refuses a message the client reads for the
   statement, the outcome is the ceiling's in everything but its line: the
   client closes the connection and sends nothing more, as rule 5 states;
   nothing of the result is published, as rule 6 states; the statement is not
   retried; and a statement that writes keeps its committed changes, as rule 7
   states. The failure is recognised by matching the error the library returns,
   through `errors.Is`, against the chunk reader's message-too-large sentinel
   (`proto.ErrMessageTooLarge`) and against the decoder's decoded-memory
   sentinel (`packstream.ErrDecodedMemoryExceeded`), and never by the error's
   text. It is not a lost connection: the client closed the connection itself,
   the server was healthy, and the outcome is known, which is why
   [Server Resolution](#server-resolution), rule 4, does not apply to it.
   `rmp graph client` fails with `utils.ErrGraphEngine` and exit code 1 and
   writes the single-row line `COMMANDS.md § Client Error Cases` publishes,
   which ends with the library's own error text;
   [Error Handling and Exit Codes](#error-handling-and-exit-codes), rule 15,
   states why. The web graph data endpoint answers HTTP `400` with `kind`
   `execution` and that line as its `error`
   (`WEB.md § Query-Bar Error Handling`, rule 16). A row of a result is the
   message that reaches these limits in practice; another message of the
   statement's answer that exceeded one would be recognised and reported the
   same way. That both values stay below the ceiling is re-validated whenever
   the pin moves ([Dependency Maturity Risk](#dependency-maturity-risk),
   mitigation 3).
5. **On reaching the ceiling, the client closes the connection and sends nothing
   more.** It sends no `DISCARD`, no `RESET` and no `GOODBYE`. Bolt lets a client
   end its connection at any point, and each of the three messages would cost
   more than the close for nothing the client needs. A `DISCARD` makes the server
   walk the remainder of the result to produce rows nobody reads, which for the
   unbounded shapes is the rest of the statement budget. A `RESET` is answered
   only after the batch already in flight, so the client would have to go on
   reading past the ceiling to find the answer, and would then close the
   connection regardless, because it uses each connection for one attempt and
   never reuses one. A `GOODBYE` adds nothing to the close. Closing is also how
   the client already ends a statement whose caller has gone
   (`WEB.md § Graph Query Time Budget`, rule 2). The server ends the statement
   when it finds the connection closed and releases what the statement held; the
   close changes nothing on disk
   ([What a Statement That Writes Nothing Changes on Disk](#what-a-statement-that-writes-nothing-changes-on-disk)).
6. **The outcome is a failure, and no part of the result is ever presented as
   the whole of it.** Nothing of the result is published. `rmp graph client`
   writes zero bytes to stdout — no row, no column list, no `{"ok": true}` — and
   writes no notification diagnostic, because notifications travel in the final
   `SUCCESS`, which never arrives. The web graph data endpoint renders no node and
   no edge. The statement is not retried, under the retry policy or otherwise:
   the same statement over the same graph returns the same result.
   `rmp graph client` fails with `utils.ErrGraphEngine` and exit code 1, and
   writes the line `COMMANDS.md § Client Error Cases` publishes for this
   condition; [Error Handling and Exit Codes](#error-handling-and-exit-codes),
   rule 14, states why the sentinel is the engine's. The web graph data endpoint
   answers HTTP `400` with `kind` `execution` and the same line as its `error`
   (`WEB.md § Query-Bar Error Handling`, rule 15). The ceiling introduces no new
   exit code, sentinel, `kind` or HTTP status.
7. **A statement that writes is bound by the ceiling too, and its writes are not
   undone.** Groadmap does not classify a statement by what it reads or writes
   ([Overview](#overview)), so the ceiling applies to
   the rows every statement returns, whatever the statement does. At the pinned
   engine, a statement sent outside an explicit transaction — which is how every
   Groadmap surface sends one — that writes is executed and committed whole
   before its first row is returned; only a read is streamed. By the time a
   writing statement's rows can reach the ceiling, its changes are committed and
   durable, and the close does not undo them. The line therefore never says that
   nothing was written. It says that nothing was printed, which speaks of the
   result, and that any change the statement made was committed, which speaks of
   the graph. A caller that needs to know what such a statement changed reads
   the graph back. This rule is re-validated whenever the pin moves
   ([Dependency Maturity Risk](#dependency-maturity-risk), mitigation 3).
8. **Which failure is reported is decided by the order in which messages
   arrive.** A `FAILURE` the server sends before the count exceeds the ceiling —
   the statement time budget, a revoked snapshot, the engine's own row or byte
   cap, or any other engine failure — is reported as itself. A count that exceeds
   the ceiling before any such `FAILURE` arrives is reported as the ceiling,
   whatever the server would have reported later. The caller's backstop deadline
   ([Server Resolution](#server-resolution), rule 7) is decided the same way: it
   is reported only when it fires before the count exceeds the ceiling.
   Within one record, the client applies three checks in a fixed order: the
   chunk reader's limit on one message while it reassembles the record, then
   the count, then the decoder's budget while it decodes the record (rule 4). A
   record longer than the reader's limit is therefore reported as a single row
   too large, whatever the count would have become, because it is never counted;
   and a record that takes the count above the ceiling is reported as the
   ceiling, even when its collections would also have exceeded the decoder's
   budget, because it is never decoded.
9. **What the ceiling bounds, and what it does not.** It bounds the bytes the
   receiving process accepts for one statement, and with them the memory that
   process holds for the result, to a quantity proportional to the ceiling and
   not equal to it: the decoded values, and the document a surface serialises
   from them, cost a multiple of the bytes received, and no figure is published
   for that multiple (`BUILD.md § No Benchmarks and No Performance-Measurement Tests`).
   It is a bound per statement, not per process. **Known limit:** `rmp web`
   applies no process-wide limit on how many graph data requests it serves at
   once, so serving several at once it can hold the ceiling's worth for each,
   and the memory it holds for results has no bound of its own beyond that
   product (`WEB.md § Graph Query Time Budget`, rule 8). It bounds nothing
   on the graph server: what a writing statement costs the server, and the
   engine's own caps, are unchanged ([Peak Resident Memory](#peak-resident-memory)).
   A write with no `RETURN` returns no row and is never stopped by it. The
   ceiling is verified by the observables that section admits — the published
   line, the exit code, the bytes written to stdout, and the number of `PULL`
   messages sent — and never by a reading of resident memory.

### Serving on a Non-Default Socket

`--socket` moves the socket off the path every surface derives. **The command line
can follow it and the web interface cannot, and that boundary is the whole of what
this section is about.**

1. **The CLI follows, through the flag.** `graph serve` and `graph client` both
   publish `--socket` and both default it identically, so a server started on a
   non-default path is reached by giving the same path to the subcommand that
   talks to it. Nothing is lost on this side: a statement sent that way runs on the
   server, returns the same result, and carries the same exit code as one sent to a
   server on the derived path.
2. **The web graph data endpoint cannot follow, and this is not an oversight.** It
   is an HTTP handler; it has no command line, `rmp web` serves every roadmap at
   once rather than one, and no request parameter carries a socket path. It
   therefore resolves the derived path, finds nothing there, concludes that no
   server is listening, and reports the graph as unavailable — HTTP `503`, on every
   request for that roadmap's graph, for as long as that server runs on a path the
   endpoint cannot name. The status is honest about the state: a server is running
   and the endpoint cannot reach it, which the operator clears by restarting that
   server on the derived path.
3. **The residual is named rather than removed, and its shape has changed.** While
   a direct path existed, a server on a non-default socket left the web page
   waiting the whole wait budget on a lock it could never take, and answering `500`
   at the end of it. Neither the wait nor that status survives: the endpoint learns
   inside the probe deadline that nothing is listening and answers `503` at once.
   What remains is that the page cannot be served for that roadmap.
   Closing that would take a mechanism the caller does not supply — the server
   advertising its bound path somewhere every surface reads — and this
   specification does not introduce one.
4. **`--socket` is therefore specified as what it is: an option that keeps the CLI
   and costs the web page.** It exists for a server the browser is not expected to
   reach: a test harness, a diagnostic session, a socket that has to live on a
   different filesystem. A server whose roadmap is also browsed is started without
   it.
5. The refusal the web request meets in that state is the absent socket's, and it
   reports the graph as unavailable with HTTP `503`. It does not report that a
   server is running on another path, because nothing in the product knows that:
   the request probed a path the server never bound.
6. **A mistyped `--socket` fails rather than succeeding quietly.** Every mistyped
   path that could lawfully name a socket resolves to "no server is listening",
   and the invocation fails with the line
   `COMMANDS.md § Graph Server Socket Error Lines` publishes for it, naming the
   path it actually probed. No reading sends the invocation somewhere else
   instead, because no surface has a second way to a graph (see
   [Server Resolution](#server-resolution), rule 11). One class of mistyped value
   is caught earlier still: a path longer than the platform's socket-path bound
   cannot name a socket at all, so it is refused before the probe rather than
   probed (see [Socket Path Length](#socket-path-length), rule 5).

## Concurrency and Recovery

GoGraph's store is transactional, and MVCC is its only concurrency-control
mechanism. Reads observe a consistent committed state, with the one exception
stated below, which belongs to the pinned engine and not to Groadmap. Independent write
transactions are not excluded from one another inside a single process: a
write-write collision is detected rather than prevented, on a first-updater-wins
basis, and the losing transaction receives a retriable serialization-conflict
error. Groadmap relies on that intra-process behaviour, because every statement now
runs inside `rmp graph serve`, which runs many transactions concurrently in one
process. A conflict is therefore an ordinary outcome rather than an unreachable
one, and every client is obliged to retry it. What a conflict means, and the retry
it obliges, are specified in
[Concurrency Inside the Server](#concurrency-inside-the-server).

**The exception: while a cut write rolls back, an unlabelled read may observe
uncommitted state.** This is a limitation of the pinned GoGraph engine, not a
guarantee Groadmap gives or a defect Groadmap introduces, and Groadmap does not
work around it. It arrived with the engine change that made the rollback of a
write cut by its deadline linear rather than quadratic (upstream commit
`b1e9e21f`, the changelog entry "A write statement cut by its context deadline no
longer takes many times its deadline to roll back"); the engine releases
immediately before that change did not show it.

- **The affected shape is a read that scans every node without a label**, such
  as `MATCH (n) RETURN count(n)`, run while a write that the statement time
  budget cut ([Statement Time Budget](#statement-time-budget)) is being rolled
  back. Measured over a store of 600 committed nodes, during the rollback of a
  cut `MATCH (a),(b),(c) CREATE ()`, that read returned 2,361,458, then 0 for
  about two seconds, then 600; `MATCH (n) WHERE n.i IS NULL RETURN count(n)`
  returned 1,479,352 in the same window.
- **Reads anchored on a label, and reads filtered on a property value, stayed
  correct** in the same measurement and returned only committed state.
- **The exposure ends with the rollback.** Once it completes, every read again
  observes the committed state, and the cut write itself leaves no element
  behind ([Statement Time Budget](#statement-time-budget), rule 2). What is
  wrong is the answer to a read during that interval, not the stored graph.

Groadmap does not depend on the engine to serialise access to the store between
processes. It serialises it itself, at the process level, through a single advisory
lock file that Groadmap maintains in the roadmap's graph directory, `write.lock`
(see [Persistence Layout](#persistence-layout)). **`rmp graph serve` is the only
process that holds it for its lifetime.** It takes the lock **exclusively** before
it opens the store and holds it until the process stops, so the lock's purpose is
to admit one server per roadmap and to make a running server observable. No caller
takes it, because no caller opens a store (see
[Server Resolution](#server-resolution)).

**`rmp roadmap remove` is the one other process that takes it, and only to
decide whether a server is running.** It takes the lock exclusively and without
waiting before it deletes anything, refuses the removal when another process
holds it, and otherwise holds it until the roadmap home directory is gone, so no
server can start against a store that is being deleted.
`COMMANDS.md § Remove Roadmap` is canonical for the decision and the refusal.
Two obligations fall on the server so that the guarantee holds when its startup
overlaps a removal:

1. Once it holds the lock, the server confirms that the roadmap still exists, as
   `COMMANDS.md § Roadmap Selection (Always Required)` defines existence, before it
   opens the store. A roadmap removed between the resolution of step 1 of
   [Server Startup](#server-startup) and the lock is refused as a roadmap that
   does not exist, with the roadmap-not-found line and exit code `4`, and the
   server opens, creates, and binds nothing further.
2. The server never creates the roadmap home directory. It creates `graph/` only
   inside a home directory that exists, so a startup that loses the race to a
   removal fails rather than recreating a home the removal has just deleted.

**There is one lock mode, because there is one holder.** A mode that distinguished
readers from writers would have to be taken per statement by a party that knows
what the statement does, and Groadmap does not examine a statement. Held once per
process by the only process that opens the store, the exclusive mode is the mode
that is correct. Serialisation *between statements* is no longer this lock's
business at all: inside the server it is the store's MVCC that resolves concurrent
transactions (see
[Concurrency Inside the Server](#concurrency-inside-the-server)).

The operating system releases the lock when the holding process exits, so an
invocation that crashes does not strand it. The lock file itself is created by
whichever invocation first needs it, and is never removed.

The exclusive lock covers the whole sequence, not just the transaction, because
that is the span that must not interleave: a second writer that had loaded the
graph before the first writer's commit would checkpoint a full snapshot of its own
stale in-memory graph and then truncate the write-ahead log that still held the
first writer's committed change, silently losing an acknowledged write. Because
the sequence Groadmap needs serialised is wider than a transaction, no
engine-level writer exclusion would have covered it in any case.

Opening the store is itself not a read-only operation on disk, which is a second
reason the lock is taken before the open rather than around the transaction alone.
Opening it runs GoGraph's recovery step, and recovery repairs an interrupted
checkpoint before it loads anything: it removes a stale staging directory
`snapshot.tmp` unconditionally, and, when the live `snapshot/` directory carries no
manifest while `snapshot.bak/` does, it promotes the backup by renaming
`snapshot.bak` to `snapshot` and making that rename durable. Both actions repair
the very directory a checkpoint publishes into. A clean recovery of a store in an
earlier on-disk format that holds history writes to the store as well: before it
returns, it performs the one-way conversion that
[Graph Store Format Migration](#graph-store-format-migration) backs up before it,
folding that history into a new snapshot and rewriting the log's control file
(rule 11 of that section). Opening the write-ahead log for appending writes to the
store too: it discards a torn tail, removes segment files an interrupted fold left
wholly below the retained position, and, on a single-file store that holds no
history, performs the conversion to the segmented log.

Durability is provided by a write-ahead log with CRC32C integrity checks plus
atomic on-disk snapshots; on opening the store, GoGraph runs recovery to restore
the last committed state from the snapshot and log.

**A store whose recovery was not clean is refused, and nothing is written to its
log.** Recovery reports two things: an error, and whether it replayed the log
cleanly (`Result.IsClean`). The second is the stronger signal and the one
`rmp graph serve` MUST decide on. A torn last record is benign and leaves the
recovery clean. Genuine damage does not, and in one case the recovery returns no
error while reporting itself not clean: an operation that cannot be decoded inside
a transaction that had already committed (`ErrCommittedTxnCorruptOp`). The
recovered graph then holds the committed prefix before the damage and omits every
committed transaction after it. A server that went on to open that log for
writing would accept and acknowledge new writes after the damaged record, and a
later recovery would discard them with everything else beyond it: acknowledged
writes would be lost with no failure reported to anyone. The server therefore:

1. Decides after the recovery and before anything else is opened. A recovery that
   returns an error ends the start with the open-or-recovery line, as before. A
   recovery that returns no error and reports itself not clean ends the start
   with a line of its own (see
   [Error Handling and Exit Codes](#error-handling-and-exit-codes)), carrying
   `utils.ErrGraphStore` and exit code 1.
2. Opens nothing for writing. The write-ahead log is not opened for appending, no
   transactional store or engine is constructed, no fold runs, and every file of
   the write-ahead log is left byte for byte as the server found it. What the
   recovery itself repaired before it replayed anything — a stale `snapshot.tmp`
   removed, `snapshot.bak` promoted — is not undone, because it is not part of
   the log (see [What a Statement That Writes Nothing Changes on Disk](#what-a-statement-that-writes-nothing-changes-on-disk)).
   A backup taken because the store was still in an earlier on-disk format is kept,
   as after any open that fails
   ([Graph Store Format Migration](#graph-store-format-migration), rule 9).
3. Does not serve the store in any reduced mode. The engine can open such a store
   read-only, serving the committed prefix and refusing every write; Groadmap
   does not offer that mode, because an operator who kept using the graph would
   be reading a state that silently lacks committed writes. The store is left for
   the operator to inspect or restore; Groadmap repairs nothing.

### What a Statement That Writes Nothing Changes on Disk

A statement whose transaction appended nothing to the write-ahead log changes
exactly what the recovery repair above changes, and nothing else. It is not
distinguished in advance — the transaction runs, appends nothing, and commits —
and it is the write-ahead log's own state that decides whether the fold of
[Synchronous Checkpoint on Write](#synchronous-checkpoint-on-write) is owed at all.
Such a statement, whether it arrived through `rmp graph client` or through a web
graph request:

1. Adds, alters, and removes no node, relationship, property, label, index, or
   constraint, because it wrote none.
2. MUST NOT checkpoint and MUST NOT write a snapshot. The contents of `snapshot/`
   are left exactly as the statement found them.
3. MUST NOT truncate the write-ahead log. The log is left byte for byte as the
   statement found it, so a statement that wrote nothing never shortens the
   history a subsequent recovery replays.
4. MAY remove a stale `snapshot.tmp` staging directory, and MAY promote
   `snapshot.bak` to `snapshot`, as the recovery repair above describes.
5. Creates nothing. The lock file `write.lock` and the graph directory that holds
   it are both created by `rmp graph serve` before it opens the store (see
   [Server Startup](#server-startup), step 1, and
   [Persistence Layout](#persistence-layout), rule 2), so by the time any statement
   can be submitted at all, both already exist. No statement creates either, and no
   caller creates anything: a caller opens no store.

The **content** of the graph is therefore never changed by a statement that writes
nothing. What such a statement can change is the store directory's structure, and
only by completing a repair that the store open would otherwise complete instead.
Since the store is opened once per server rather than once per statement, item 4's
repair is reachable by a statement only in the sense that the server's own open
performed it before any statement ran.

### Statement Time Budget

**Every statement runs under a deadline, the server enforces it, and every
surface gets the same one.** The graph server bounds a statement at 5 seconds (see
[Server Options](#server-options)), so a statement sent by `rmp graph client` and
one sent by the web graph data endpoint are cut at the same point by the same
party. `WEB.md § Graph Query Time Budget` fixes that value, states the evidence for
it, and is canonical for it. This section is canonical for what the budget does to
a statement and for what a cut statement leaves behind. The value is one
declaration that the server and both surfaces read, so there is no second constant
to drift from the first.

The budget bounds the **variable** part of what an outgoing server's drain must
wait for — the statement, whose cost the caller chooses — for a read and for a
statement that runs to completion. It does not bound a statement the deadline cuts
while that statement is writing: the rollback at the end of this section has no
upper bound this specification can state. It does not bound the fixed part of a
shutdown either, which [Lock Contention](#lock-contention) accounts for separately,
and it bounds nothing at all about what the statement costs in memory, which
[Peak Resident Memory](#peak-resident-memory) is canonical for. That section
states what the wait derived from this budget covers, what it does not, and the
residual limits that survive.

1. **The deadline covers the execution of the statement and the walk over its
   result.** It starts when the server begins executing the statement. It does not
   cover the caller's resolution probe, the server's own store open, the recovery
   repair that open performed, or a checkpoint. Two things can end a statement
   early and they are not the same: this deadline, which cancels it inside the
   server and rolls it back, and the caller's own backstop, which abandons the
   answer without stopping the statement (see
   [Server Resolution](#server-resolution), rule 7). The web graph data endpoint
   has a third, a request whose client disconnects, which a CLI invocation does
   not (see `WEB.md § Graph Query Time Budget`, rule 2).
2. **A cut statement rolls back whole.** There is no partial write to reconcile
   and no torn state on disk, and that includes a cut statement that had created a
   relationship between two nodes already joined in that direction
   ([Error Handling and Exit Codes](#error-handling-and-exit-codes), rule 9). The
   observable is the survivor count: a writing
   statement over a Cartesian product, cut by the deadline, leaves **zero** of its
   elements behind when the store is closed, reopened from disk, and the survivors
   counted.
3. **No checkpoint runs on its account, and nothing on disk is rewritten.** A
   cut statement committed no change, so it never checkpoints and never truncates
   the write-ahead log, and `snapshot/` is left exactly as the statement found it.
   The log is left as the statement found it too, with one exception the engine
   owns: a cut statement that had created nodes before the cut leaves the
   engine's node-identifier reservations for them behind it, records the engine
   appends to the log without a synchronisation of their own and which become
   durable at the log's next synchronisation — the next commit, or the close at
   shutdown. Those records describe no node, relationship, property, label, index
   or constraint; what they do describe, and what a later fold does with it, is
   stated in rule 8 of
   [Durability and Checkpointing in a Long-Lived Process](#durability-and-checkpointing-in-a-long-lived-process).
   A cut **read** appends nothing at all, which is what
   [What a Statement That Writes Nothing Changes on Disk](#what-a-statement-that-writes-nothing-changes-on-disk)
   requires of every statement that appends nothing. The recovery repair the open
   already performed is neither undone nor repeated.
4. **The caller fails with `utils.ErrGraphEngine` (exit code 1).** The
   budget introduces no new exit code, and may not:
   [Constraints](#constraints), rule 5, forbids it. It carries the engine's
   sentinel rather than the store's because the statement was running in the
   engine when it was cut, and because what the caller must act on is the
   statement. The exact line the user reads is published in
   `COMMANDS.md § Graph Management`.
5. **The cancellation arrives through the result iteration.** The engine's
   statement call returns no error; the result's own error does, as
   `context.DeadlineExceeded`. An implementation that classified only the call's
   error would report a cut statement as an ordinary query failure and tell the
   user nothing about the budget. The classification is made once, inside the
   server, and reaches both surfaces as the same typed failure over the protocol,
   which is why one classification serves both.
6. **The budget is a limit on what a user may run, and it is published as one.**
   A statement whose work takes longer than five seconds fails, however valid its
   Cypher is and however healthy the store. The remedy is to narrow the statement,
   and narrowing is effective rather than merely available: over a graph on which
   an untargeted whole-graph `MATCH (a)-[*1..3]->(b) RETURN count(*)` is cut by
   the budget, the same traversal restricted to a label and a relationship type —
   `MATCH (a:Class)-[:DEPENDS_ON*1..3]->(b) RETURN count(*)` — completes and
   returns its row. The claim is that the one fails and the other succeeds, which
   is an outcome; no timing of either is published. The error line names that
   remedy for the same reason.

**On a cut read the deadline is honoured, and the caller gets the budget failure
rather than the answer.** A read that would otherwise run far past its deadline is
cancelled and reported, and it is reported as the budget rather than as anything
else: the observable is the published budget line and the exit code, not how long
the invocation took.

**A statement cut while it is writing does not return at the deadline, and its
overrun is a property of the statement rather than a constant.** The forward pass
is cut at the deadline exactly as a read's is. The transaction is then rolled back
whole (rule 2), and the rollback undoes every mutation the statement had already
applied before the call returns. How long that takes depends on what the statement
wrote, and the ordering measured at the pinned engine, from shortest overrun to
longest, is by the kind of write rather than by how many rows fit inside the
budget:

1. A statement that applies no row at all carries no overrun. A write-routed
   statement whose `WHERE` matches no row is in this class, so it is not the
   routing to the write path that costs the time.
2. A write that creates bare nodes carries the shortest overrun of the writing
   shapes tried.
3. A write that sets a property on existing nodes carries a longer one, a few
   times the bare-node overrun on the same store.
4. A write that creates a relationship between two matched nodes carries by far
   the longest — more than an order of magnitude beyond the bare-node overrun on a
   small store, and the longest of every shape tried at every store size tried.

The ordering is a measurement, and this specification states no mechanism for
it; the cause of each shape's overrun is not established.

**No ceiling exists and none is published.** The corpus of shapes tried is not
exhaustive, and nothing in the engine bounds the undo replay, so a shape not tried
may overrun longer than any that was. This specification therefore states no upper
bound on the hold and publishes no figure for one, and
[Lock Contention](#lock-contention) states what having no upper bound costs the
wait that must cover such a hold.

**The overrun is not a fixed cost, and whether it grows with the graph depends on
the shape.** It is not part of the fixed part of a hold: it scales with the budget
and with what the statement wrote, and a statement that writes nothing does not
carry it at all. A relationship-creating write carries the same overrun over
stores of increasing size, from a few hundred nodes to hundreds of thousands. A
bare-node write does not: its overrun grows by more than an order of magnitude
between a store of a few hundred nodes and one of a few thousand, and then stays
flat as the store grows by two further orders of magnitude, while remaining
shorter than the relationship write's. Neither is the per-megabyte cost of the
fixed part that [Lock Contention](#lock-contention) accounts for.

**The overrun cannot be cancelled once it has begun, and that is a limitation of
the engine rather than a choice Groadmap makes.** The engine cuts the forward
drain at the deadline, checking the context once per row, which is why a cut read
carries no overrun. The rollback then runs inside the same engine call, before
that call returns, and the undo replay takes no context at all: it observes no
deadline and no cancellation. There is therefore no point at which the invocation
can interrupt it, because the invocation is still inside the engine call, and the
deadline — the one mechanism this specification gives a statement — has already
done everything it can do. Bounding this hold at its source means threading a
deadline into that undo replay in the engine, which would give the write path the
same property the read path already has.

### Peak Resident Memory

**One statement can cost gigabytes of resident memory on the graph server, and
nothing in Groadmap's own configuration bounds that; what a statement's result
costs the process that receives it is bounded by the client's received result
ceiling.** This section is canonical
for what a statement costs in memory, for what that memory is made of, for what
happens when the cost cannot be served, and for the different exposure of the
three surfaces. It is a different quantity from the lock hold
[Lock Contention](#lock-contention) accounts for, and the two do not order
statements the same way.

**No figure is published for that cost.** This project keeps no
performance-measurement tests, so nothing re-derives such a figure and nothing
would catch it going stale
(`BUILD.md § No Benchmarks and No Performance-Measurement Tests`). What this
section publishes instead are the **relations** — what the cost varies with, what
it does not vary with, and what does and does not bound it — and every one of them
is a statement a reader can act on without a number.

**The cost tracks the budget, not the graph.** It is proportional to how many rows
the statement managed to apply, which the budget decides, and it is flat in the
size of the graph: the same statement at the same budget over stores of
increasing size costs the same. That is the same relation
[Statement Time Budget](#statement-time-budget) states for the hold. A statement
that applies no row costs nothing beyond the process's baseline — a write-routed
statement whose `WHERE` matches no row runs the identical Cartesian product for
its whole budget and stays at baseline, and so does a read that materialises
nothing.

**Four accumulators hold that memory, and the undo log is never the majority of
it.** [Statement Time Budget](#statement-time-budget) states that a cut write
retains every mutation it has applied so that the rollback can undo it. That is
true, and it is not where most of the memory goes. The four are:

1. the transactional store's in-memory write-ahead-log operation buffer;
2. the applied in-memory graph state;
3. the undo log;
4. the Cypher engine's index buffer.

Their shares at the deadline depend on the shape. On a write that creates bare
nodes, the first two hold about three quarters between them, the undo log about a
fifth, and the index buffer nothing. On a write that sets a property on existing
nodes, the write-ahead-log buffer is still the largest, the undo log is the
second and larger than the applied graph state, and the index buffer is material;
the first two hold under half between them. On every shape measured the undo log
holds about a quarter or less.

The shares are what decide what a repair can reach, which is why they are stated
rather than summarised as one quantity: threading a deadline into the undo replay
— the repair [Statement Time Budget](#statement-time-budget) names for the
**hold** — would leave most of this memory untouched, because the other three
accumulators are filled before the replay begins.

**A pure read costs the server nothing beyond its baseline, and its cost moves
to the process that receives its rows.** The engine streams a read's rows to the
client as the client pulls them, so the server does not hold the result. The
receiving process does: `rmp graph client` and `rmp web` each collect the rows of
the result before they answer, up to the received result ceiling of 256 MiB per
statement ([Received Result Ceiling](#received-result-ceiling)). A read over a
large Cartesian product is therefore stopped at that ceiling, and fails, rather
than running to the statement budget; what it costs the receiving process is
proportional to the ceiling, not to the rows the budget would have let it
receive. A read has no undo log, no rollback and no
overrun, so it carries none of the hold defect. Ordering the writing shapes by hold
and by memory gives two different orderings, and no mechanism this specification
can state relates them: the write that creates relationships holds the lock
longest in rollback and costs the least memory; the write that sets properties
costs the most memory, several times either of the others, with a hold between
the two; and the write that creates bare nodes has the shortest hold and a cost
between the two. **The memory defect is therefore not the availability defect
seen from another side.** The two overlap and neither contains the other, and a
repair aimed at one does not settle the other.

**There is a ceiling, it is the engine's, and it is not a useful bound.** The
engine applies a default cap on the number of rows one statement may produce. Its
value is the engine's and is not restated here (see
[Dependency Maturity Risk](#dependency-maturity-risk)); what is stated is what it
does. Given a budget long enough to reach it, a statement is cut by that cap
rather than by the deadline, at a mutation count the cap fixes. So one statement
is bounded rather than unbounded — but the bound is a row count belonging to a
constant this specification does not own, the memory it implies is of the order of
the whole memory of an ordinary machine, and it is a published limit rather than a
useful one.

**A write with no `RETURN` clause is charged half the rows it applies.** At an
explicit cap of N such a write applies **2N+2** mutations, while the same write
with a `RETURN` applies **N+1**. Those are exact counts, they hold at every cap
and on every shape checked, and they are counted rather than timed. A write
submitted without a `RETURN` is a first-class form on this surface, which
[Acceptance Criteria](#acceptance-criteria), criterion 1, requires, so the
shorter of the two forms is the one that costs twice the cap it is given. It is
the engine's behaviour, nothing in Groadmap changes it, and it is recorded
upstream.

**When the cost cannot be served the process is killed by the operating
system.** The kernel's out-of-memory killer delivers `SIGKILL`: the process
exits 137, writes nothing to stdout and nothing to stderr, and the Go runtime is
never given the chance to report. There is no Go out-of-memory panic and no
graceful failure, and Groadmap cannot produce one: on a Linux host with the
kernel's default overcommit setting, the allocation succeeds as virtual memory
and the kill arrives on a page fault, inside no code path this product can reach.
A caller sees a process that vanished.

**What that kill leaves on disk is the good half, and it is structural rather
than lucky.** After a kill at any point — during the forward pass, during the
undo replay, and against a server with several statements in flight — every
file under `snapshot/` is byte-identical to what the statement found, and
reopening the store replays every committed write with zero survivors of the
killed one. No operation of the statement reaches the log before its commit:
the write-ahead log's operation list is buffered in memory, which is the first
accumulator above, and reaches disk only when the result closes. The one record
of the statement that can precede the commit is the engine's reservation of node
identifiers for the nodes it creates, which the engine appends as it creates
them; a kill can leave those records, and a torn last record, in the log, and
recovery reads them without restoring any element. A kill at any point before
the commit is therefore indistinguishable, in the graph's content, from the
statement never having run, so [Statement Time Budget](#statement-time-budget),
rule 3, holds of a statement that is **killed** exactly as it holds of one that
is merely cut. **This is an
availability defect and not a durability one**, and the distinction is worth
stating because the two call for different remedies.

**The cost is borne by one process, and which one depends on whether the
statement writes or reads.** A writing statement's cost falls on
`rmp graph serve`, the process that executes it. A reading statement's cost falls
on the process that receives its rows: `rmp graph client`, which returns the
memory to the operating system when it exits, or `rmp web`, which is long-lived
and which [Statement-Scoped Memory Release](#statement-scoped-memory-release)
does not cover. On `rmp web`, the node `LIMIT` the graph data endpoint injects
bounds that cost for a statement that admits one; a statement that carries its
own `LIMIT`, or that admits none, is not bounded by it
(`WEB.md § Graph Data Endpoint`). Every statement, on either receiver, is bounded
by the received result ceiling, whether or not it admits that `LIMIT`. The graph
server is long-lived too, and three
consequences follow for the cost it bears, all three properties rather than
figures:

1. **A long-lived process has no exit at which to return the memory, so it MUST
   return it when the statement ends.** A short-lived invocation returns the
   memory to the operating system by exiting; a server has no exit to return it
   at, and left to its runtime it releases some of it in time and then settles at
   a floor far above the baseline it started from, where it stays for as long as
   the process is otherwise idle, because an idle runtime triggers no collection.
   That retention is a defect, and
   [Statement-Scoped Memory Release](#statement-scoped-memory-release) below is the
   requirement that removes it.
2. **The store on disk is unchanged whichever surface paid.** On the server that
   is a requirement rather than an accident: an unconditional shutdown checkpoint
   would rewrite the snapshot on every shutdown instead, which is why
   [Durability and Checkpointing in a Long-Lived Process](#durability-and-checkpointing-in-a-long-lived-process),
   rules 4 and 8, conditions the fold.
3. **The caller is answered by its own backstop, not by the statement.** The
   invocation receives the unanswered-server line and exit 1 when its backstop
   fires, while the server is still inside the engine call
   ([Server Resolution](#server-resolution), rule 7).

**Concurrency does not multiply the cost.** N clients sending the same statement
to one server at once do not cost N times what one costs, in either direction:
concurrent cut writes that create nodes cost more as writers are added, but far
less than in proportion — eight cost under three times what one costs — and
concurrent cut writes that set properties on the same nodes do not accumulate at
all, because all but one lose the serialisation conflict within milliseconds, so
their cost never piles up; concurrent heavy reads leave the server at its
baseline, because each read's rows are streamed to, and held by, the client that
sent it; on `rmp web`, which receives the rows of every graph data request in
flight, the received result ceiling bounds each request and not their sum
([Received Result Ceiling](#received-result-ceiling), rule 9). What follows is negative
and it is the point: peak resident memory in a server is not a connection ceiling
multiplied by one statement's cost, and no arithmetic of that shape may be
published here.

**Three quantities do move peak resident memory. None of them is applied, and
declining each is a decision rather than an oversight.**

1. **The engine's cap on the rows a statement may produce.** It cuts during the
   forward pass, so none of the four accumulators grows past it. On the read path
   it bounds the rows streamed, and therefore the memory of the process that
   receives them rather than the server's, although a read may reach the budget
   before it reaches the cap. Lowering it lowers peak resident memory
   proportionally on every shape, because the memory is proportional to the rows
   applied or received and the cap is a bound on exactly that. It is
   the only one of the three that bounds the write path by a count of rows rather
   than by elapsed time, so what it bounds does not vary with the speed of the
   machine or with what else is running on it.
   **Declined, and the grounds for declining it have narrowed to one.** While
   two paths existed, the first ground was coherence: a cap the server carried and
   the direct path did not would have made the same statement pass or fail
   according to whether a server happened to be running, invisibly to whoever
   wrote it. That ground is gone — every statement runs in a server, so a cap set
   there applies to every statement uniformly and nothing about it depends on what
   is running. What remains is the second ground, and it is the one this decision
   now rests on entirely: a cap publishes a ceiling on the rows any statement may
   return, and `MATCH (n) RETURN n` over the largest real knowledge graph on the
   development machine needs 44,906 of them. A cap set above that bounds nothing
   an operator meets, and one set below it refuses an ordinary read.
2. **The Go runtime's soft memory limit.** On the write path it changes a cut write's hold little: measured at the
   pinned engine, the hold was unchanged or slightly longer on a small store and
   shorter on a large one, so it neither worsens nor repairs the defect
   [Lock Contention](#lock-contention) records. **Declined**, on two costs. It
   is a soft limit and behaves like one: set below the live set, the collector
   runs continuously and the process still exceeds the limit it was given. And
   the engine derives two of its own byte budgets from it, so setting it silently
   narrows both: at the pinned version the engine-wide result-byte ceiling and
   the server's inbound decode bound are each a fraction of it. Those derivations
   are the engine's and are not restated as values here; what the decision rests
   on is that lowering the limit narrows what a caller may run and receive
   without announcing it. At the values considered the inbound bound stays above
   the maximum query length, so the rule [Server Options](#server-options) states
   is not breached — but the margin it protects is consumed silently, and a
   narrowing of the statement surface is not a thing this product does by side
   effect.
3. **The statement budget itself**, which peak resident memory is proportional
   to, by the relation stated at the top of this section. It is fixed at 5
   seconds for reasons that have nothing to do with memory, it is one declaration
   read by all three surfaces (see `WEB.md § Graph Query Time Budget`), and
   lowering it to bound memory would narrow every statement every caller may run
   on every surface at once. It is not moved for this.

**What that leaves, stated as the finding it is.** No configuration available to
Groadmap both preserves throughput and bounds peak resident memory. One statement
can still cost gigabytes at the budget in force, and far more given time; a
writing statement's cost falls on the graph server, which MUST return it to the
operating system when the statement ends
([Statement-Scoped Memory Release](#statement-scoped-memory-release)), and a
reading statement's cost falls on the process that receives its rows, where the
received result ceiling bounds it per statement
([Received Result Ceiling](#received-result-ceiling)).
That requirement bounds how long the cost is held, not how large it grows. The
bound on the size has to come from the engine, exactly as the bound on the hold does (see
[Statement Time Budget](#statement-time-budget)), and it has to be a bound on the
**work** a statement performs rather than on the result it returns. The engine's
byte budgets are its only memory-shaped guard and they account for the
materialised result alone, so a write with no `RETURN` produces rows whose
estimated size is zero and passes them untouched: a result-byte ceiling low enough
to cut a returning read outright does not cut the equivalent write at all, which
runs to its deadline. Groadmap does not bound that work from its own side, and
this specification does not claim it can.

### Statement-Scoped Memory Release

**A graph server retains no memory a statement owned once that statement has
ended.** This is a resource-hygiene requirement on `rmp graph serve`, and it holds
however the statement ended: committed, rolled back, refused by the engine, lost to
a serialisation conflict, or cut by the statement time budget
([Statement Time Budget](#statement-time-budget)). A cut statement is the case the
requirement exists for, because it is the one that accumulates the most before it
ends ([Peak Resident Memory](#peak-resident-memory)).

1. **Statement-scoped memory is everything the statement accumulated.** It is the
   four accumulators [Peak Resident Memory](#peak-resident-memory) names — the
   write-ahead-log operation buffer and the applied in-memory state of a write
   that did not commit, the undo log, and the engine's index buffer — together with
   the rows the statement materialised and the response it built. It excludes the
   committed graph itself, which the server holds for as long as it serves, and
   the server's fixed working state.
2. **When the statement ends, the server keeps no reference to any of it.** No
   cache, pool, buffer, or connection state carries a structure the statement
   built past the moment its outcome has been written to the client, whatever the
   outcome was. A rolled-back or cut write leaves no trace of its applied state in
   memory, as it leaves none on disk.
3. **The memory is returned to the operating system when the statement ends, not
   at some later collection.** Releasing the references is not enough on its own:
   a runtime that has freed memory may keep it mapped and resident until a later
   collection that an idle server never triggers. The server MUST therefore
   return the freed memory to the operating system as part of finishing the
   statement, so that an idle server does not stay resident at the high-water mark
   of the heaviest statement it has run. When other statements are still in flight,
   only the memory of the statements that have ended is owed back; the memory of
   the ones still running is theirs.

   **A statement no release overlapped is released when, and only when, the
   heap has grown past a gate.** The heap the server reads is the memory the
   runtime holds and has not returned to the operating system: the bytes in
   live and dead objects, the free spans not yet released, and the unused part
   of the spans in use. The baseline is that reading taken right after the last
   release the server made, and zero before its first. The gate is a quarter of
   the baseline or 16 MiB, whichever is larger. At the end of a statement that
   no release overlapped, the server releases when the heap exceeds the
   baseline by more than the gate, and makes no release otherwise; a growth
   equal to the gate makes none. The gate exists because each release is a full
   collection followed by a return of all free memory to the operating system:
   without it, every statement that allocated almost nothing would still pay a
   collection at its end. Its proportional term keeps a stream of small
   statements beside a large live heap from paying one each.

   **Releases continue after the outcome has been written.** The engine frees a
   statement's structures in stages after the outcome has been written, so the
   memory a release finds at a statement's end is not yet all of it. Every
   release made at a statement's end is therefore followed by settle passes,
   whatever the heap reading says: the first pass runs 250 milliseconds after
   that release and each later one 250 milliseconds after the previous; each
   pass releases and takes a new baseline; at least four passes run, a fifth or
   later pass runs only when the previous pass returned at least 16 MiB, and no
   more than eight run. A release at a later statement's end restarts the
   passes from the first. No pass runs once the server's listener has closed.

   **Ownership under overlap is decided by the statement's lifetime, not by how
   the heap grew.** A release can return only memory that is already free, so a
   release made while another statement is running leaves that statement's live
   memory in place, and from then on the heap gives no sign that this memory
   belongs to a statement: when that statement ends, its memory becomes free
   without the heap growing at all. A server that judged what is owed by the
   heap's growth since its last release would therefore keep that memory for
   as long as it stays idle. The server MUST instead attribute the debt as
   follows:

   - **A statement that a release overlapped is released at its own end,
     unconditionally: the gate does not apply to it.** A release overlaps a statement when the server makes it
     at any instant between the statement's start and its end, whatever
     occasioned it: another statement's end, a pass that follows a release, or
     the end of a checkpoint fold. At the end of such a
     statement the server returns freed memory to the operating system whatever
     the heap has done since the last release, and then goes on returning it on
     the same terms as after any other release at a statement's end, so that the
     memory the engine frees after the outcome has been written is returned too.
   - **The start MAY be taken early, and never late.** The server MAY take a
     statement's start to be the end of the previous statement on the same
     connection or, for a connection's first statement, the moment the server
     accepted that connection. An earlier start can only make the server treat
     more statements as overlapped, never fewer, so it never withholds a release
     that is owed. A start taken later than the moment the statement began to
     accumulate memory is not permitted, because the memory accumulated before it
     could then be counted into a release the statement is not seen to overlap.
   - **A connection that closes before the statement's outcome has been written
     ends that statement at the close.** The statement is owed exactly what it
     would have been owed had its outcome been written: released at the close,
     unconditionally, when a release overlapped it.
   - **A checkpoint fold the server runs while it serves is owed on the same
     terms.** Its lifetime starts when the fold starts and ends when the fold
     ends ([Durability and Checkpointing in a Long-Lived Process](#durability-and-checkpointing-in-a-long-lived-process)),
     and a fold that a release overlapped is released at its end unconditionally.

   **The price is accepted.** Each release is a full collection, whose cost grows
   with the memory still live when it runs. Under sustained concurrent load
   nearly every statement is overlapped, so nearly every statement's end pays a
   collection that also traverses the live memory of the statements still
   running. That is the cost of returning a statement's memory when the statement
   ends rather than when the server next happens to be quiet, and this
   specification chooses it.
4. **No figure is published.** The requirement is that the release is decided
   at the end of every statement: made unconditionally when a release overlapped
   the statement, and otherwise made exactly when the heap has grown past the
   gate rule 3 states. It states no resident-memory threshold, because this
   project keeps no performance-measurement tests and nothing would re-derive
   such a figure (`BUILD.md § No Benchmarks and No Performance-Measurement Tests`);
   the gate's 16 MiB and quarter, and the settle passes' interval and counts, are
   parameters this section fixes, not measured thresholds of resident memory.
   It is verified by the property, not by a measurement: that the statement's
   structures are unreachable once it has ended, and that the server returns freed
   memory to the operating system on that path, on every outcome listed above.
   For the gate the property is that a non-overlapped end whose heap growth does
   not exceed the gate makes no release and one whose growth exceeds it makes
   one ([Acceptance Criteria](#acceptance-criteria), criterion 100).
   For overlap the property is that a statement a release overlapped is released
   at its own end, however little the heap grew after that release, whether its
   start was taken when it began or at one of the earlier instants rule 3
   permits, whether its outcome was written or its connection closed first, and
   equally for a checkpoint fold. That property is verified deterministically,
   against a model of the heap and of the timer that paces the releases, by
   counting the releases the server makes; no resident memory is read
   ([Acceptance Criteria](#acceptance-criteria), criteria 96 to 99).
5. **What it does not bound.** The requirement bounds how long a statement's memory
   is held, not how much a statement may use while it runs. The peak cost of one
   statement, and the decision not to bound it from Groadmap's side, are unchanged
   ([Peak Resident Memory](#peak-resident-memory)).

### Lock Contention

**One process holds this lock for its lifetime, so one thing can contend for it
for long: another server.** `rmp graph serve` takes the graph store's exclusive
advisory lock before it opens the store and holds it until the process stops
([Server Startup](#server-startup), step 2). No caller takes it, because no caller
opens a store ([Server Resolution](#server-resolution)). The one other process that
takes it is `rmp roadmap remove`, which holds it only while it deletes the roadmap
home directory and never waits for it
([Concurrency and Recovery](#concurrency-and-recovery)). The contention this
section governs is therefore between two `rmp graph serve` processes for the same
roadmap, or between a starting server and a removal of its roadmap that holds the
lock for the length of a directory deletion.

1. A server that finds the exclusive lock held **waits**, under the bounded
   exponential-backoff policy specified in
   `IMPLEMENTATION.md § Graph Store Concurrency`. It MUST NOT block indefinitely
   and MUST NOT fail on the first collision. The wait carries a budget of its own,
   derived from the statement budget rather than from the fixed total the SQLite
   layer waits; the derivation, the 7.5 seconds it yields at the statement budget
   in force, and the hold it does not cover are stated below.
2. If the lock is still unavailable when that bounded wait is exhausted, the
   server does not start: it fails with `utils.ErrGraphStore` (exit code 1). That
   is the interlock which admits one server per roadmap.
3. **The line an exhausted wait prints MUST NOT claim to know which process holds
   the lock, because nothing records one.** The lock is advisory and carries no
   owner, and the server that failed to take it cannot find out who has it. It
   names the likely holder and does not assert it: another `rmp graph serve` is
   the only process that holds this lock for longer than a directory deletion, so
   the line says that one **may** already be running for the roadmap, which is a
   cause the reader can act on without being told a fact the product does not
   have.
   `COMMANDS.md § Graph Server Socket Error Lines` publishes the exact line.

**Waiting rather than failing fast is the policy because a restart is the ordinary
case.** A server stopped and immediately started again would otherwise fail on the
outgoing process's tail — its final checkpoint and its store close — and an
operator restarting a server has no way to know how long to pause between the two
commands. The wait removes the pause. It is not a queue for statements: statements
do not take this lock, and concurrency between them is resolved inside the server
by the store's MVCC (see
[Concurrency Inside the Server](#concurrency-inside-the-server)).

**The hold spans the process, so nothing about it is a wait a statement can
shorten.** A server holds the lock across its whole open, service and shutdown
sequence. That hold has no upper bound and is not meant to have one: it lasts as
long as the operator runs the server. A finite wait can never cover it, which is
exactly why no surface but the server is allowed to take the lock at all —
withdrawing the direct path is what removed the class of failure a wait could not
have fixed.

**The wait budget is unchanged in value, and its derivation now rests on the
shutdown tail rather than on a statement.**

```
wait budget = statement budget + backoff total
```

- **Statement budget** is the deadline `WEB.md § Graph Query Time Budget` fixes
  for a caller-supplied statement, 5 seconds. It bounds a statement that is a read
  or that runs to completion, and it is therefore the bound on what an outgoing
  server's drain may lawfully wait for before it cuts (see
  [Server Shutdown and the Drain](#server-shutdown-and-the-drain)).
- **Backoff total** is the worst-case total wait of the project's single retry
  policy, 2500 ms (see `IMPLEMENTATION.md § Retry Logic`), reused here as the
  allowance for the **fixed** part of the tail: the final checkpoint with its log
  truncation, the store close, and scheduling. It is reused rather than replaced
  by a figure of its own so that the project keeps one set of timing numbers. How
  much of the quantity it actually covers depends on the size of the graph, and is
  stated next.

At the 5-second statement budget in force, the wait budget is therefore
**7.5 seconds**.

**The allowance for the fixed part is a constant, the quantity it covers grows
with the graph, and that is a known limit of the sizing rule.** The fixed part —
the final checkpoint with its log truncation, the store close, and scheduling — is
proportional to the store's size on disk, at a rate that depends on the shape of
the data: a graph of many simple, uniform nodes is cheaper per byte than a real
knowledge graph of the same size, so there is no single rate and the real shape is
the one the rule must hold for. The allowance is 2500 ms and does not grow with
anything.

**No figure is published for that rate, for the margin it leaves, or for the size
at which the margin runs out.** Each would be a measurement, and this project
keeps none (`BUILD.md § No Benchmarks and No Performance-Measurement Tests`); a
figure here would be one no check re-derives, on a quantity that moves with the
machine as well as with the graph. What is published is the shape and its
consequence, which is what an operator has to act on:

- On the graphs this product is used for, the allowance covers the fixed part with
  a margin, and that margin is a margin rather than an order of magnitude.
- The margin shrinks as the store grows, and above some size it is gone. Past that
  point a restart against a large graph **can fail rather than wait**.
- Groadmap does not measure a graph's size, does not warn on it, and does not
  refuse to open a store above any size.

This is a known limit of the sizing rule, stated here rather than hidden. The
consequence is a failed start that an operator retries, rather than a statement
that fails: the class of caller the old limit starved no longer exists.

**One residual remains, and it is the sum of the two terms rather than either of
them.** The wait budget is derived as the drain's bound plus the fixed tail, but
an incoming server does not begin waiting at the end of the outgoing server's
drain — it begins waiting whenever the operator starts it, which may be before the
outgoing server has received its signal at all. An incoming server that arrives at
the start of a drain that then runs its own full budget waits that budget and the
fixed tail after it, which is more than the wait budget covers, and it fails while
the outgoing server is doing nothing it is not entitled to do. The outcome is
rule 2's: `utils.ErrGraphStore`, exit code 1, cleared by starting the server
again once the previous one has exited. It is recorded here rather than sized
away, because sizing it away means lengthening a wait whose only beneficiary is a
restart.

Groadmap's usage model and expectations:

1. `rmp graph serve` is a long-lived process. It opens the roadmap's store once,
   holds the exclusive lock for its process lifetime, serves statements over its
   socket, folds the write-ahead log on a cadence and at shutdown, and closes both
   the store and the lock when it stops. Every other `rmp` invocation, graph or
   not, is short-lived and takes no graph store lock at all.
2. Two `rmp graph serve` processes against the **same** roadmap contend for this
   lock, and exactly one of them starts. The implementation MUST surface an
   exhausted wait as `utils.ErrGraphStore` (exit code 1) rather than corrupting
   the store or hanging indefinitely. A second server for the same roadmap on a
   different `--socket` is refused by this lock and not by the socket probe, which
   is why the order of [Server Startup](#server-startup) puts the lock first.
3. Servers for **different** roadmaps never contend, since each roadmap has its
   own graph directory and its own lock file. `rmp graph client` invocations and
   web graph requests never contend with anything on this lock, in either
   direction, because they never take it: two clients against one server are
   resolved inside that server by MVCC, and a client against a roadmap with no
   server is a failure rather than a wait.
4. Recovery on open restores the last committed state from the snapshot and the
   write-ahead-log tail, and it runs once per server rather than once per
   statement. Because the server folds the log on a cadence and at shutdown,
   recovery genuinely exercises the snapshot path: a graph opened after a previous
   server ran is rebuilt from that snapshot plus any log entries written since the
   last fold, rather than by replaying the entire write history. The restored state
   includes deletions: a node deleted by a previous server stays deleted after the
   store is reopened, because the snapshot records the tombstone set and recovery
   reconstructs it. A graph left in a consistent committed state by a previous
   server opens cleanly. A graph whose store is corrupt or unreadable surfaces as
   `utils.ErrGraphStore` (exit code 1) at server startup; there is no automatic
   graph-store repair in this first version.
5. The graph store is independent of the SQLite layer and the SQLite WAL model
   described in `IMPLEMENTATION.md § Concurrency Model`; the two persistence
   mechanisms do not share connections, locks, or transactions.

## Constraints

1. The graph is free-form. Groadmap MUST NOT impose, validate, or auto-create a
   node/edge schema. The conventions in
   [Multi-Layer Modelling Conventions](#multi-layer-modelling-conventions) are
   recommendations only. A caller may declare indexes and constraints of its own
   through `graph client` (see [Schema Management](#schema-management)). That does
   not weaken this constraint: Groadmap declares no schema object, requires none,
   creates none implicitly, and assumes nothing about what any graph's schema
   holds. Every schema object in a knowledge graph is one its owner asked for.
2. The graph is independent of the SQLite tasks/sprints data in this version.
   Graph operations MUST NOT read from or write to `project.db`, and roadmap data
   operations MUST NOT read from or write to `graph/`.
3. Node identifiers are `string` and edge weights are `float64`, as fixed by
   GoGraph's parameterisation. Groadmap does not override these.
4. Graph operations require the `-r` / `--roadmap` flag, identical to `task` and
   `sprint` operations.
5. The graph feature MUST NOT introduce a new exit code. It carries three
   sentinels of its own — `utils.ErrGraphEngine`, `utils.ErrGraphStore` and
   `utils.ErrGraphServer` — and all three map to exit code 1, which is the code
   every condition they cover already returned. A sentinel exists to name, in the
   line the caller reads, which part of the graph subsystem failed and therefore
   which action to take; it never changes the code the process exits with (see
   [Error Handling and Exit Codes](#error-handling-and-exit-codes), rule 4, and
   `ARCHITECTURE.md § Sentinel Error Catalogue`).
6. GoGraph is pinned to an exact version in `go.mod` (see
   [Dependency Maturity Risk](#dependency-maturity-risk)).

## Acceptance Criteria

**Every criterion below that runs a Cypher statement runs it through
`rmp graph client` against an `rmp graph serve` started for that roadmap, because
that is the only way a statement reaches a graph.** Where a criterion turns on the
server being absent, it says so. Where it turns on the store's state before or
after a statement, the server is stopped before the store is inspected, so that
what is compared is a store no process holds open.

1. `rmp graph client -r <roadmap> --query "CREATE (s:Spec {key:'user-authentication'})"`
   creates the node, persists it, prints `{"ok": true}` (the statement has no
   `RETURN` clause), and exits 0. The same statement with `... RETURN s` appended
   instead returns the created node in the `columns`/`rows` shape
   (see `DATA_FORMATS.md § Graph Write Result`).
2. `rmp graph client -r <roadmap> --query "MATCH (s:Spec) RETURN s.key"` returns
   the previously created node's `key` as JSON in the shape defined in
   `DATA_FORMATS.md § Graph Query Result`, and exits 0.
3. A statement is read back correctly in a **separate** invocation, proving the
   graph persisted to `~/.roadmaps/<roadmap>/graph/` across process exits.
4. **One subcommand runs every class of statement, and the criterion MUST assert
   all four together.** Against one roadmap and in this order, each exiting 0:
   `CREATE (n:Spec {key:'k'})`, then
   `MATCH (n:Spec {key:'k'}) SET n.status = 'implemented'`, then
   `CREATE INDEX spec_key FOR (n:Spec) ON (n.key)`, then
   `MATCH (n:Spec {key:'k'}) DETACH DELETE n`. Each is submitted to
   `rmp graph client`, and a read-back after each confirms the effect. An
   implementation that refused any one of them on the ground of what it does fails
   this criterion.
5. **`serve` and `client` are the only subcommand names `rmp graph` resolves.**
   Each of `rmp graph execute`, `rmp graph create`, `rmp graph query`,
   `rmp graph update`, `rmp graph delete`, and `rmp graph search`, invoked with an
   otherwise valid `-r` and `--query`, is an unresolved subcommand name: it exits
   `127`, writes zero bytes to stdout, and writes the dispatch-failure error and
   the `graph` help to stderr (see
   `COMMANDS.md § Dispatch Failures (Unresolved Command or Subcommand Names)`).
   `execute` is named first because it is the one of the six that used to resolve,
   so it is the one an agent is likeliest to still have in memory; it takes no
   alias and no deprecation path.
   The criterion MUST assert the exit code **and** that the statement did not
   run — the graph is byte-identical afterwards — because an alias that quietly
   executed would otherwise pass an exit-code-only check on the success path.
6. `echo "MATCH (n) RETURN count(n)" | rmp graph client -r <roadmap>` reads the
   statement from standard input and returns the count, exits 0.
7. `rmp graph client -r <roadmap>` with no `--query` and no piped standard input
   fails with exit code 2 (no query supplied).
8. `rmp graph client -r <roadmap> --query "MATCH p=(a)-[*1..3]-(b) RETURN p"`
   executes a variable-length traversal and returns results, exits 0.
9. `rmp graph client -r missing-roadmap --query "MATCH (n) RETURN n"` against a
   non-existent roadmap fails with exit code 4.
10. A syntactically invalid Cypher statement fails at execution with exit code 1
    and a plain-text engine diagnostic on stderr. The exit code is what
    distinguishes an engine failure from the two refusals Groadmap owns: 1, and
    not the 2 of a missing query or the 6 of an over-long one.
11. `graph serve` and `graph client` are represented in the AI Agent Contract
    emitted by `rmp graph --ai-help` and `rmp --ai-help`, with the same fields as
    every other subcommand, and no entry remains for any of the six removed names,
    `execute` among them (see `DATA_FORMATS.md § AI Agent Contract`). The
    criterion MUST assert the absence as well as the presence, because a contract
    that still advertised `execute` would send an agent at a subcommand that exits
    `127`.
12. The graph directory `~/.roadmaps/<roadmap>/graph/` is created with `0700`
    permissions on first graph use.
13. After a successful `rmp graph client -r <roadmap> --query "CREATE ..."`, the
    snapshot manifest `~/.roadmaps/<roadmap>/graph/snapshot/manifest.json` exists,
    proving a checkpoint ran (see
    [Synchronous Checkpoint on Write](#synchronous-checkpoint-on-write)).
14. After a statement that wrote, and its checkpoint, the write-ahead log's
    control file records as covered a position at or beyond the last record of
    that write, and the log retains no segment all of whose records lie below
    that position, proving the log was bounded rather than left to grow with
    history. The criterion MUST read both through the engine's read-only
    inspection of the log rather than from a file's size: a log shorter than one
    segment is not shortened by a fold at all
    ([Synchronous Checkpoint on Write](#synchronous-checkpoint-on-write), step 3),
    so a size comparison would fail on a correct store. The segment-retention
    half MUST be driven with enough writes to fill more than one segment.
15. After a statement that wrote and its checkpoint, a subsequent read in a
    **separate** invocation returns the written data, proving recovery from the
    snapshot plus any log tail works across process exits.
16. When the checkpoint that folds a write fails, the `rmp graph client`
    invocation that sent the write has returned its normal success output (the
    `RETURN`-mirroring shape or `{"ok": true}`) and exit code 0, the failure is
    reported as a record on the server's own stderr, the server goes on serving,
    and a graceful stop still exits 0 (see
    [Synchronous Checkpoint on Write](#synchronous-checkpoint-on-write), failure
    policy).
17. **A statement that writes nothing leaves the store's data untouched, and the
    criterion MUST be run against a store whose write-ahead log is not empty.**
    After `rmp graph client -r <roadmap> --query "MATCH (n) RETURN count(n)"`,
    every file of the write-ahead log — `wal`, `wal.control` and every segment
    under `wal.d/` — is byte for byte identical to what it was before, and every
    file under `snapshot/` is unchanged, proving that a transaction which appended
    nothing neither checkpointed nor truncated the log. The comparison is made
    while the server that ran the statement is still running and before its
    cadence has first made a fold due, which is the one exception to the rule
    above that a store is inspected only once its server has stopped: a log that
    holds records beyond the position its snapshot covers when the server opens
    the store is an unfolded tail, and the
    server folds it at its first due instant or at shutdown whatever statements it
    receives (see
    [Durability and Checkpointing in a Long-Lived Process](#durability-and-checkpointing-in-a-long-lived-process),
    rule 4), so a comparison made after either would observe that fold and not the
    statement. An implementation that
    checkpointed unconditionally fails this criterion, and it fails it in the way
    that matters: it would rewrite a full snapshot on every statement (see
    [What a Statement That Writes Nothing Changes on Disk](#what-a-statement-that-writes-nothing-changes-on-disk)).
18. A statement completes an interrupted checkpoint, and this is expected
    behaviour rather than a defect. With a stale `snapshot.tmp` staging directory
    present, an invocation removes it. With `snapshot/` absent while
    `snapshot.bak/` carries a manifest, an invocation promotes the backup to
    `snapshot/`. In both cases the statement still returns the correct result and
    exits 0.
19. Two concurrent invocations against the same roadmap serialise on the exclusive
    lock, and neither fails on the first collision: the second **waits** and then
    succeeds once the first releases the lock. This holds whether or not either
    statement writes, which is what fixes the single lock mode; an implementation
    that let two non-writing statements overlap fails this criterion.
20. **A server that cannot take the lock within the bounded wait fails rather
    than hanging, and no caller ever meets that wait.** A second
    `rmp graph serve` against a roadmap an incumbent is already serving exits 1
    with a plain-text diagnostic on stderr, and does not block indefinitely. The
    criterion MUST also assert the other half: against that same incumbent, no
    `rmp graph client` invocation and no web graph data request produces a
    lock-related failure at all, because neither takes the lock (see
    [Lock Contention](#lock-contention), rules 2 and 3).
21. `rmp graph client -r <roadmap> --query "MATCH (a:Spec), (b:Code) RETURN a.key, b.path"`
    runs a disconnected multi-pattern `MATCH` and surfaces a Cartesian-product
    notification on stderr (a plain-text line carrying at least the severity, the
    stable code, and the description). The stdout JSON is exactly the normal
    `columns`/`rows` result, unchanged by the notification, and the exit code is 0
    (see [Query Notifications as Diagnostics](#query-notifications-as-diagnostics)).
22. `rmp graph client -r <roadmap> --query "MATCH (s:Spec) RETURN s.key"`, a
    statement that produces no notifications, writes nothing extra to stderr:
    stderr is empty on success, while stdout carries the normal result and the exit
    code is 0.
23. A statement longer than the maximum is refused, and the read that refuses it
    is bounded. A producer that offers `rmp graph client -r <roadmap>` far more
    than 1 MiB on standard input, with `--query` absent, sees the command exit 6
    with `Error: validation error: query exceeds maximum length of 1048576 bytes`
    on stderr while it is still writing: the pipe breaks after the producer has
    managed to send only a small fraction of what it offered, which is what
    bounds the command's peak memory. Stdout is empty and the graph is unchanged.
    The refusal is the length check's own, not the engine's: the exit code is 6
    and not the 1 an engine parse failure carries, and the message is the one
    above rather than an engine diagnostic. A legitimate statement of several
    hundred kilobytes, supplied the same way, still executes normally and exits 0,
    so the bound refuses only what the maximum forbids. Lowering the maximum below
    what ordinary work needs, or restoring a read that drains whatever it is
    offered, MUST fail this criterion (see
    [Maximum Query Length](#maximum-query-length) and
    [Bounded Standard-Input Read](#bounded-standard-input-read)).
24. An invocation that supplies no statement fails at once instead of blocking.
    `rmp graph client -r <roadmap>` with `--query` absent fails with exit code 2
    and `Error: required parameter missing: no query supplied` on stderr in each
    of the three cases the rule names: standard input at end of stream, standard
    input carrying only whitespace, and standard input connected to a terminal.
    The terminal case is the one that regressed into a hang, and what the
    criterion asserts is that **the process exits** — it is driven with a
    standard input that is never written to and never closed, so an
    implementation that reads it cannot reach the exit the criterion requires.
    The assertion is the exit and its code, never a duration
    (`BUILD.md § No Benchmarks and No Performance-Measurement Tests`).
    Criterion 7 fixes the exit code for
    the first case; this criterion fixes the message, all three cases, and the
    requirement that none of them waits (see
    [Standard Input That Supplies No Query](#standard-input-that-supplies-no-query)).
25. `graph client` refuses a positional argument.
    `rmp graph client -r <roadmap> --query "<cypher>" stray`
    exits 2, writes zero bytes to stdout, and writes to stderr the line
    `Error: invalid input: unexpected argument "stray" (graph queries use --query or stdin)`.
    The criterion MUST compare the whole line, the parenthetical included.
26. The classification of a `-`-prefixed token is asserted in both directions. A
    stray `-1` and a stray bare `-` each exit 2 and are reported as an
    **unexpected argument**, while a stray `--foo` exits 2 and is reported as an
    **unknown flag**. Of several stray tokens only the first is named: an
    invocation carrying `alpha beta` names `alpha`, and its stderr does not
    contain `beta`.
27. The refusal precedes every other check the subcommand performs, and roadmap
    selection precedes the refusal. Measured against the built binary:
    `rmp graph client stray -r <a roadmap that does not exist> --query "<cypher>"`
    exits 2 and not 4; the same invocation with no `-r` and no roadmap selected
    exits 3; and `rmp graph client -r <roadmap> stray` with a producer still
    writing to standard input exits 2 at once, reads nothing, and leaves the
    producer to observe a broken pipe. In every case stdout is empty, stderr
    carries the error line and the AI-agent hint and no help body, and the
    roadmap's `graph/` directory — its snapshot directory and its write-ahead
    log — is byte-identical before and after.
28. The rule is one rule across the two families that publish it. The line
    `graph client` emits is the line `COMMANDS.md § Positional Arguments`
    publishes for the whole CLI with this family's hint appended, and the line the
    comment subcommands emit is that same line without a hint
    (`COMMANDS.md § Comment Positional Argument Contract`). A test that asserts one
    family's wording MUST cite the other's, so that a change to either is made
    deliberately rather than by copying.
29. The specification and the implementation name the same engine constructor for
    every path. A regression test enumerates every Cypher engine the
    implementation constructs to serve a `graph` subcommand or a web graph
    request, and fails if any of them is constructed through a constructor other
    than the one [Engine Constructor by Path](#engine-constructor-by-path) gives
    for that path, or if an engine is constructed on a path that table does not
    list. This is what stops the table and the code from drifting apart again.
30. **A write submitted to the web graph data endpoint persists, and the response
    status alone does not establish this criterion.** A `GET` of
    `/roadmaps/<roadmap>/graph/data` whose `q` parameter carries
    `CREATE (n:WebProbe {key:'p'})` is answered HTTP `200`, and a subsequent
    `rmp graph client` in a separate process reports the `WebProbe` node present.
    The read-back is what the criterion turns on: an endpoint constructed without a
    transactional store answers the identical request with the identical `200` and
    stores nothing, so the status is exactly what the defect returns (see
    [Engine Constructor by Path](#engine-constructor-by-path) and
    `WEB.md § Graph Data Endpoint`).
31. The key-uniqueness convention is stated and its violation is detectable. On a
    graph seeded with two nodes whose `key` values are equal under NFC and
    different in bytes — a precomposed `U+00C9` against the decomposed
    `U+0045 U+0301`, for example — each node's stored `key` is byte-for-byte the
    value supplied, `MATCH` with either spelling binds exactly that one node and
    never both, and the byte-wise duplicate audit reports the two as separate
    single-count rows. The two-step audit of
    [Auditing the convention](#auditing-the-convention) reports the pair: step 1
    runs under `rmp graph client` and exits 0, and step 2 groups its rows by NFC
    form and names the group holding both nodes. The same audit reports nothing on
    a graph whose keys are all distinct under NFC.
32. `graph client` runs the schema statements, and each returns the shape the
    specification gives it.
    `rmp graph client -r <roadmap> --query "CREATE INDEX spec_key FOR (n:Spec) ON (n.key)"`
    prints `{"ok": true}` and exits 0.
    `rmp graph client -r <roadmap> --query "SHOW INDEXES"` exits 0 and returns the
    listing in the `{columns, rows}` shape — not `{"ok": true}`, although the
    statement carries no `RETURN` clause — with a row whose name is `spec_key`.
    `rmp graph client -r <roadmap> --query "DROP INDEX spec_key"` prints
    `{"ok": true}`, exits 0, and a subsequent `SHOW INDEXES` no longer reports the
    row. The same three hold for
    `CREATE CONSTRAINT spec_key_uq FOR (n:Spec) REQUIRE n.key IS UNIQUE`,
    `SHOW CONSTRAINTS`, and `DROP CONSTRAINT spec_key_uq` (see
    [Schema Management](#schema-management)). Each further form of
    [Accepted Schema Statements](#accepted-schema-statements) succeeds the same
    way — prints `{"ok": true}`, exits 0, is reported by `SHOW INDEXES` or
    `SHOW CONSTRAINTS` under its name, and is gone after its `DROP` —
    `CREATE INDEX dep_weight FOR ()-[r:DEPENDS_ON]-() ON (r.weight)`,
    `CREATE LOOKUP INDEX rel_types FOR ()-[r]-() ON EACH type(r)`,
    `CREATE INDEX spec_ord_bsi FOR (n:Spec) ON (n.ord) OPTIONS {indexType: 'bsi'}`,
    and `CREATE CONSTRAINT spec_ord_int FOR (n:Spec) REQUIRE n.ord IS :: INTEGER`.
    The `SHOW CONSTRAINTS` row of `spec_ord_int` carries `INTEGER` in its
    `propertyType` column. The property-type constraint is enforced, and the
    criterion MUST assert enforcement rather than the listing alone: with it
    declared, a `CREATE (:Spec {ord: 'first'})` fails with exit code 1 and a
    read-back finds no such node, while `CREATE (:Spec {ord: 7})` and
    `CREATE (:Spec {key: 'no-ord'})`, which holds no `ord`, both succeed.
33. A schema change survives the checkpoint and a reopen, and this is the
    criterion the destroyed-schema defect fails. Because a statement that writes
    checkpoints, the `CREATE INDEX` of criterion 32 truncates the write-ahead log
    and rewrites the snapshot before the process exits. In a **separate**
    invocation afterwards, `rmp graph client -r <roadmap> --query "SHOW INDEXES"`
    still reports `spec_key`. Asserting this inside the creating invocation does
    **not** establish the criterion and MUST NOT be the only assertion: an
    implementation whose snapshot carries no schema at all passes that check and
    loses the index at the process boundary. For a constraint the criterion MUST
    additionally assert **enforcement** after the reopen, because a constraint
    that is merely listed is not a constraint that is applied: with
    `spec_key_uq` declared over `Spec.key` and a node already carrying
    `'user-authentication'`, a later `rmp graph client` creating a second node
    with that same key fails, and a read-back reports one such node and not two.
    Executed against an implementation whose checkpoint dropped the constraint,
    that second create exits 0 reporting `{"ok": true}` and the duplicate is
    stored, which is the silent integrity loss this criterion exists to catch (see
    [Synchronous Checkpoint on Write](#synchronous-checkpoint-on-write)).
34. Every surface reports the schema the store holds, and the surface that cannot
    report it says nothing false about it. Against the store of criterion 32,
    `rmp graph client -r <roadmap> --query "SHOW INDEXES"` reports the row named
    `spec_key` and succeeds. The exit code alone does **not** establish this
    criterion and MUST NOT be the only assertion: an engine constructed without
    the recovered schema answers the identical statement with **zero rows** and
    exits 0, so success is exactly what the defect returns. The rows MUST be
    compared, and the name reported MUST be the one the caller declared rather
    than a name synthesised by the engine. The same statement submitted to the web
    graph data endpoint is answered HTTP `200` with `{"nodes": [], "edges": []}`,
    because the endpoint's response carries nodes and edges and a schema listing is
    neither; it MUST NOT be asserted to report the `spec_key` row (see
    [Recovered Schema on Every Surface](#recovered-schema-on-every-surface)).
35. A declared name is used verbatim and an omitted one is derived, and the drop
    accepts only the name the object actually carries.
    `CREATE INDEX spec_key FOR (n:Spec) ON (n.key)` is reported by `SHOW INDEXES`
    as exactly `spec_key`, with nothing appended.
    `CREATE INDEX FOR (n:Spec) ON (n.title)`, which declares no name, is reported
    as `spec_title_hash`. `DROP INDEX spec_title_hash` then succeeds and exits 0,
    while `DROP INDEX spec_title` fails with exit code 1 and leaves the index in
    place, which is what fixes the derived name as the only one a drop accepts. An
    unnamed constraint is likewise reported under a derived name and dropped by it
    (see [Schema Object Names](#schema-object-names)).
36. Altering an index is two invocations, and the state between them is the
    specified one rather than a defect.
    `rmp graph client --query "DROP INDEX spec_ord"` followed by
    `rmp graph client --query "CREATE INDEX spec_ord FOR (n:Spec) ON (n.ord) OPTIONS {indexType: 'btree'}"`
    each exit 0, and `SHOW INDEXES` afterwards reports `spec_ord` with the changed
    kind. Between the two invocations `SHOW INDEXES` reports the index **absent**,
    and a statement over `Spec.ord` still returns the correct rows, which is what
    establishes that the intermediate state costs speed and not answers. When the
    second invocation fails — a definition the engine refuses, for example — the
    index stays absent, `SHOW INDEXES` reports it absent, and no `rmp` command
    reports the situation or repairs it (see
    [Altering and Recreating an Index](#altering-and-recreating-an-index)).
37. The schema failure classes carry the exit codes this specification gives them,
    and every one of them is 1. Against the store of criterion 32: a second
    `CREATE INDEX spec_key FOR (n:Spec) ON (n.key)` fails with exit code **1** and
    not 6; the same statement written `CREATE INDEX IF NOT EXISTS spec_key ...`
    exits 0 and prints `{"ok": true}`; `DROP INDEX no_such_index` fails with exit
    code **1** and not 6, while `DROP INDEX no_such_index IF EXISTS` exits 0; a
    composite index, a constraint over a relationship
    (`CREATE CONSTRAINT FOR ()-[r:DEPENDS_ON]-() REQUIRE r.weight IS UNIQUE`), a
    bit-sliced index over a relationship property, a lookup index over nodes
    (`CREATE LOOKUP INDEX FOR (n) ON EACH labels(n)`), and a constraint of a kind
    the engine does not implement (`REQUIRE n.key IS KEY`) each fail with exit
    code 1, while an index over a relationship property,
    `CREATE INDEX dep_weight FOR ()-[r:DEPENDS_ON]-() ON (r.weight)`, succeeds,
    exits 0, and is reported by `SHOW INDEXES`;
    `CREATE CONSTRAINT ... REQUIRE n.key IS UNIQUE` over a property
    that already holds a repeated value,
    `CREATE CONSTRAINT ... REQUIRE n.key IS NOT NULL` over a label one of whose
    nodes lacks the property, and `CREATE CONSTRAINT ... REQUIRE n.key IS :: INTEGER`
    over a label one of whose nodes holds a string `key`, each fail with exit
    code 1, register nothing, and are absent from a subsequent
    `SHOW CONSTRAINTS`; each of those eight failures
    carries, after the fixed prefix of the parse-or-execution line, the engine's
    own diagnostic for that refusal, and not the generic text naming only a
    session that the engine's server substitutes for a failure it classifies as
    its own (see [Schema Failure Classes](#schema-failure-classes), rule 3); and
    `CREATE   INDEX spec_key FOR (n:Spec) ON (n.key)`, whose keyword spacing the
    engine does not route to its schema parser, fails with exit code **1**
    carrying a parse diagnostic, creates no index, and leaves the graph's node and
    relationship counts as they were (see
    [Schema Failure Classes](#schema-failure-classes)).
38. **The outcomes this specification declines to check are asserted as the
    specified behaviour, so that a check cannot be reintroduced without a
    deliberate change to this file.** Each of the following exits 0, and the
    criterion MUST assert the observable outcome and not only the exit code:
    - a statement whose raw bytes are not valid UTF-8 executes, and a node created
      by it is stored carrying `U+FFFD` in place of the byte supplied;
    - a `SET` whose right-hand side is a pure-ASCII string literal carrying the
      four-hex-digit Cypher escape for `U+001B` stores a value whose first code
      point after the literal's leading text is a real `U+001B`, read back through
      a subsequent statement;
    - `MATCH (v:Test {key:'…'})<-[e]-(s) SET e.last_commit = 'x'` reports success,
      and a read-back through an outgoing pattern reports `last_commit` equal to
      `'x'` on every relationship the incoming pattern bound; the same assignment
      written `MATCH (v:Test {key:'…'})-[e]-(s) SET e.last_commit = 'y'` reaches
      every relationship incident to `v`, whichever way each is stored;
    - against a node pair joined in both directions with a **different**
      relationship type each way — the fixture the criterion requires, because a
      pair whose two legs share a type cannot tell a correctly resolved read from
      one that reported the other leg — every one of the following resolves
      correctly, and each MUST be asserted on the rows and not on the exit code:
      `MATCH (s:Spec {key:'…'})-[e]-(x) RETURN type(e)` reports each incident
      relationship's type exactly once, the same multiset the `UNION ALL` of the
      two outgoing legs reports; the incoming spelling
      `MATCH (s:Spec {key:'…'})<-[e]-(x:Test) RETURN type(e), startNode(e).key, endNode(e).key`
      reports the reverse leg's type with the orientation storage holds; a `WHERE`
      over `type(e)` selects the leg it names and returns no row for its sibling; a
      `SET` deriving its value from `type(e)` persists the type the traversal
      bound; and a `DELETE` gated by such a predicate removes that relationship and
      leaves the other in place. The undirected and the incoming spelling are each
      asserted with the far endpoint bound by key and bound by label alone. This
      bullet, the third and the sixth are the three whose subject is not a hazard
      (see items 4 and 5), and they are asserted for the mirror-image reason: each
      is what fails
      if the engine stops resolving these shapes correctly, and equally what fails
      if a refusal of the shape is reintroduced;
    - `CREATE INDEX spec_key FOR (n:Spec) ON (n.key) MATCH (m) SET m.reviewed = true`
      creates the index, prints `{"ok": true}`, and leaves `m.reviewed` absent;
    - `MATCH (v:Test {key:'…'})<-[e]-(s) REMOVE e.last_commit` reports success,
      publishes a `counters` object whose `propertiesWritten` equals the number of
      relationships the incoming pattern bound, and a read-back through an
      outgoing pattern reports `last_commit` absent from every one of them and
      still present on every relationship incident to `v` that points away from
      it; and the same removal written
      `MATCH (s)-[e]->(v:Test {key:'…'}) REMOVE e.last_commit` removes it too.
    An implementation that refused any of the six fails this criterion. It is
    stated in this direction — asserting the outcome rather than the absence of a
    check — because an absence cannot be tested and an outcome can (see
    [What Groadmap Does Not Check](#what-groadmap-does-not-check)).
39. **A statement that exhausts the time budget is cut, and the criterion MUST
    assert what it left behind and not only the exit code.** An
    `rmp graph client` whose statement cannot finish inside the budget — an
    unbounded whole-graph traversal, or a multi-way Cartesian product over a graph
    large enough, the two shapes the budget cuts — exits **1**,
    writes zero bytes to stdout, and writes to stderr the budget line
    `COMMANDS.md § Graph Management` publishes, which is `rmp`'s own text
    throughout and not an engine diagnostic. **That line is the whole of the
    proof that the budget is what cut the statement**, and the criterion MUST NOT
    add an assertion on how long the invocation took, for a read or for a write
    (`BUILD.md § No Benchmarks and No Performance-Measurement Tests`): an
    invocation that failed for any other reason carries another line, so the line
    already separates the budget from every other cause, where a duration
    separates nothing and would make the criterion a measurement of the machine.
    Where the cut statement was
    a **write**, the criterion MUST also
    assert that nothing survived: in a **separate** invocation afterwards the
    graph holds none of the elements that statement was creating, and every file
    under `snapshot/` is unchanged, proving the transaction rolled back whole and
    that no checkpoint ran. The write-ahead log is not required to be unchanged:
    it MAY have gained the engine's reservation records for the nodes the
    statement created, which become durable at the log's next synchronisation and
    are carried into the snapshot by a later fold, and the criterion MUST accept
    that while asserting that no record of the log replays into an element of the
    graph ([Statement Time Budget](#statement-time-budget), rule 3). An
    implementation that classified the engine call's error and not the result's
    passes an exit-code-only check while reporting an ordinary query failure,
    which is the outcome this criterion exists to catch (see
    [Statement Time Budget](#statement-time-budget)).
40. **The budget is one value read by both surfaces, and an ordinary statement
    does not notice it.** A regression test asserts that the deadline
    `rmp graph client` applies is the same declaration the web graph data
    endpoint applies, so the CLI carries no second constant of its own, and
    changing that one declaration changes the wait budget of
    [Lock Contention](#lock-contention) with it. Every other graph criterion in
    this file still passes unchanged: a statement that completes inside the budget
    returns exactly the result its own Cypher produces, with nothing truncated and
    no ordering changed. **That every other criterion still passes is the whole of
    this half of the assertion**, and the criterion MUST NOT add a comparison of
    how long a statement took with the budget in force against how long it took
    without (`BUILD.md § No Benchmarks and No Performance-Measurement Tests`). The
    budget is observable only to a statement that would otherwise have run for
    longer than it.
41. **A server serves.** `rmp graph serve -r <roadmap>` creates
    `~/.roadmaps/<roadmap>/graph.sock` with mode `0600`, writes the socket path to
    stdout as JSON, and answers a statement sent through
    `rmp graph client -r <roadmap> --query "MATCH (n) RETURN count(n)"` with the
    same JSON `rmp graph client` returns for that statement against the same
    graph. The mode is asserted, not assumed: a socket created at whatever the
    umask yields passes every functional check in this criterion.
42. **A write through the client is durable across the server's own lifetime.**
    `rmp graph client -r <roadmap> --query "CREATE (s:Spec {key:'k'})"` prints
    `{"ok": true}` and exits 0, a subsequent read through the client reports the
    node, and after the server is stopped an `rmp graph client` in a separate
    process still reports it. The last assertion is the one that matters: an
    engine constructed without a write-ahead log behind it passes the first two
    and loses the node at exit (see
    [Durability and Checkpointing in a Long-Lived Process](#durability-and-checkpointing-in-a-long-lived-process)).
43. **A second server against the same roadmap is refused and disturbs nothing.**
    With one server running, a second `rmp graph serve -r <roadmap>` exits 1,
    writes zero bytes to stdout, and leaves the first server's socket in place:
    the socket file is still there, still carries mode `0600`, and the first
    server still answers a statement afterwards. The criterion MUST assert the
    incumbent still answers, because a refusal that had already unlinked the
    socket passes an exit-code-only check.
44. **A server relaunches over a stale socket, and loses nothing the killed one
    had acknowledged.** After a known number of commits acknowledged through the
    client, the server is killed outright. The socket file is still present.
    `rmp graph serve -r <roadmap>` against the same roadmap starts, replaces that
    file, and answers; every one of those commits is present in the graph.
45. **Exactly one process opens the store, and the criterion MUST assert the
    negative half.** With a server running for a roadmap,
    `rmp graph client -r <roadmap> --query "CREATE (n:Probe {key:'p'})"` exits 0
    and the node is visible to a second `rmp graph client` against that same
    server. With the server stopped, the identical invocation exits 1 and writes
    zero bytes to stdout, and the roadmap's `graph/` directory is byte-identical
    before and after it — no file created, none modified, no lock file appearing
    where none was. The pair is the assertion: the success alone says nothing
    about which process ran the statement, and the failure alone is satisfied by
    an implementation that fails for any reason at all.
46. **A stale socket is reported as no server listening, is recognised inside the
    probe, and is not removed.** With a socket file present at the derived path
    and nothing listening, `rmp graph client -r <roadmap> --query "MATCH (n) RETURN count(n)"`
    exits 1 and writes the **no-server** line naming that path. That line is what
    establishes the second half: a leftover socket recognised inside the probe is
    reported as no server listening, while one waited on until the probe expired
    would be reported as **Unreachable**, which carries a different published line
    (`COMMANDS.md § Graph Server Socket Error Lines`). The criterion MUST compare
    which of the two lines was written and MUST NOT assert on elapsed time
    (`BUILD.md § No Benchmarks and No Performance-Measurement Tests`). The
    leftover socket file is still present afterwards, because no caller removes
    one (see [Server Resolution](#server-resolution), rule 1).
47. **`graph client` does not fall back.** Against a roadmap with no server
    listening, `rmp graph client -r <roadmap> --query "MATCH (n) RETURN n"` exits
    1, writes zero bytes to stdout, and writes a diagnostic naming the socket path
    it tried. The graph directory is byte-identical afterwards, which is what
    establishes that the subcommand opened no store (see
    [The Bolt Client](#the-bolt-client)).
48. **A serialisation conflict is retried and is not surfaced on its first
    occurrence.** Two clients driven concurrently against the server, each running
    a write transaction over the same nodes, both ultimately succeed and both exit
    0. The criterion MUST also assert the graph afterwards: both writes are
    present. An implementation that surfaced
    `Neo.TransientError.Transaction.Outdated` to the caller instead of retrying
    fails this criterion, and so does one that reported success while discarding
    the losing statement (see
    [Concurrency Inside the Server](#concurrency-inside-the-server) and
    [Server Resolution](#server-resolution), rule 8).
49. **The web graph data endpoint reaches the graph through the client and
    through nothing else, and the criterion turns on a pair.** With a server
    running, a `GET` of `/roadmaps/<roadmap>/graph/data` whose `q` parameter
    carries `CREATE (n:WebProbe {key:'w'})` is answered HTTP `200`, and the node is
    visible through `rmp graph client` against that same server — which establishes
    that the request reached the server rather than a store of its own. With the
    server stopped, the identical request is answered HTTP `503`, the response
    carries no `kind`, and the roadmap's `graph/` directory is byte-identical
    before and after the request. Neither half is the assertion on its own: the
    `200` alone does not say which process ran the statement, and the `503` alone
    is satisfied by an endpoint that answers it unconditionally. The criterion MUST
    assert `503` specifically rather than "a 5xx", because `500` is this endpoint's
    answer to a different condition — a socket path over the platform's bound — and
    the two are deliberately kept apart (see
    `WEB.md § Knowledge Graph from the GoGraph Store`).
50. **The socket does not outlive the server.** After `SIGINT`, `rmp graph serve`
    exits 0 and `~/.roadmaps/<roadmap>/graph.sock` is gone. The store is left in a
    state a subsequent `rmp graph serve` opens cleanly, and the write-ahead log
    is short, proving the shutdown checkpoint ran (see
    [Server Shutdown and the Drain](#server-shutdown-and-the-drain)).
51. **`--socket` lets the CLI follow a server off the derived path, and the
    criterion MUST assert both halves of the boundary.** With
    `rmp graph serve -r <roadmap> --socket <path>` running on a path that is not
    the derived one:
    - `rmp graph client -r <roadmap> --socket <path> --query "CREATE (n:Probe {key:'p'})"`
      exits 0, and the node is visible to a second
      `rmp graph client -r <roadmap> --socket <path>` against that same running
      server;
    - the same `rmp graph client` **without** `--socket` finds nothing on the
      derived path and fails with exit code 1, promptly rather than after any
      wait, leaving the graph unchanged;
    - a `GET` of `/roadmaps/<roadmap>/graph/data` is answered HTTP `503` for the
      same reason, and no request can be made to answer otherwise, because the
      endpoint publishes no socket parameter.
    The second and third bullets are the criterion's point: they fix the residual
    as real and as confined to the surface that cannot carry the flag (see
    [Serving on a Non-Default Socket](#serving-on-a-non-default-socket)).
52. **An empty `--socket` value is refused on every subcommand that publishes the
    flag, and refused before anything is opened.** Each of
    `rmp graph client` and `rmp graph serve`, invoked with
    `--socket ""` and otherwise valid arguments, exits 2 and writes zero bytes to
    stdout. No store is opened, no socket is created or removed, and the roadmap's
    `graph/` directory is byte-identical before and after.
53. **A cut write served by a server leaves the snapshot unchanged and the graph
    without a survivor, and the criterion MUST compare content rather than
    size.** Over a store whose write-ahead log holds no unfolded tail, a server
    serves exactly one statement that the deadline cuts while it is writing, and
    is then stopped. Every file under `snapshot/` is compared by name, by length
    and by content digest against a fingerprint taken before that statement ran,
    and the set of files, their lengths and their digests are all unchanged: the
    shutdown owed no fold on the statement's account and took none. The graph,
    read through a server started afterwards, holds exactly the nodes and
    relationships it held before. The write-ahead log is **not** required to be
    unchanged: it MAY have gained the engine's reservation records for the nodes
    the statement created, made durable by the close at shutdown, and the
    criterion MUST accept that growth as the engine's expected behaviour while
    asserting that every record it gained is such a reservation and none replays
    into an element; a later fold carries what those records describe into the
    snapshot, which is the behaviour
    [Durability and Checkpointing in a Long-Lived Process](#durability-and-checkpointing-in-a-long-lived-process),
    rule 8, specifies. Size alone is the weak reading of the snapshot half — a
    fold whose output happened to be small would pass it while still rewriting
    the snapshot — and the property that actually holds is the stronger one: a
    shutdown that owes no fold writes no snapshot (rules 4 and 8). Content rather
    than modification time, because a fold renames a directory into place and
    timestamps move even for identical bytes. The criterion MUST also assert that
    the statement was **cut** rather than refused — it failed no sooner than the
    deadline it was given, and it did not succeed — because a statement that
    applied nothing exercises none of what this criterion is for.
54. **Every writer against one hot node ultimately succeeds, and the criterion
    MUST drive the shape that used to fail rather than a milder one.** Sixteen
    concurrent clients, each updating the **same** node through
    `rmp graph client` against one running server, all succeed: every invocation
    exits 0, and the node afterwards carries a value one of them wrote. The
    criterion MUST assert the exit code of **every** invocation rather than of a
    sample, because the failure it exists against is a fraction of one percent
    and a sampled assertion would step over it. It MUST also be shown to fail
    when the retry is put back on the fixed ladder, since a criterion that passes
    under both shapes establishes nothing about either (see
    [Concurrency Inside the Server](#concurrency-inside-the-server), rule 4, and
    `IMPLEMENTATION.md § Retry Logic`).
55. **An exhausted retry prints the published contention line, in full.** Driven
    against a server that answers every statement with the serialisation
    conflict — the code `Neo.TransientError.Transaction.Outdated` with a message
    that contains `mvcc: serialization conflict` — `rmp graph client` exits 1
    once the retry policy's total is spent, writes zero bytes to stdout, and
    writes on stderr exactly the line
    `COMMANDS.md § Client Error Cases` publishes, compared character for
    character. The criterion MUST compare the whole line rather than a prefix,
    because the distinction it exists to establish — contention as against an
    invalid statement — is carried entirely by text `rmp` chooses, and it MUST
    assert that the caller does **not** read the `graph query failed: ` line an
    invalid statement produces, which is the confusion this line was published to
    end (see
    [Concurrency Inside the Server](#concurrency-inside-the-server), rule 9).
56. **Every record the server writes to stderr carries the project's canonical
    timestamp, and the criterion MUST include records the engine produced.** With
    the machine's local zone set to a non-zero offset, a server is started,
    exercised and stopped; every record it emitted carries a `time` attribute of
    the form `YYYY-MM-DDTHH:mm:ss.sssZ`, and the two startup warnings of
    [Socket Path and Permissions](#socket-path-and-permissions), rules 5 and 6,
    are among the records checked. The criterion MUST be driven under a non-UTC
    local zone, because under UTC a handler that replaces nothing at all passes
    it; and it MUST assert the **instant** as well as the shape, because a
    handler that reformatted the local reading instead of converting it would
    satisfy the shape while naming an instant hours away (see
    [Server Diagnostics on Stderr](#server-diagnostics-on-stderr)).
57. **The two startup warnings are on stderr before the socket is on stdout.** A
    caller that starts a server, waits for the announcement object on stdout, and
    only then reads stderr finds both warnings there: the one for the absent
    authentication and the one for the absent transport security. The criterion
    MUST read stderr the way a caller reads it, a complete line at a time, because
    the defect it exists against left bytes on the stream but no complete line at
    the moment of the announcement — so a check for readable bytes would have
    passed while a line-oriented reader saw nothing (see
    [Server Startup](#server-startup), step 7).
58. **A server whose stderr has stopped being read keeps serving, still stops on a
    signal, and accounts for what it lost.** Driven with nothing draining its
    stderr and with enough records written to overflow the queue, the server
    answers every statement it is sent, and `SIGINT` or `SIGTERM` still stops it.
    Once the destination accepts writes again, the criterion MUST assert the
    invariant rather than a literal count: every record written either arrived
    whole or was counted in a dropped-record report, and the records that arrived
    are in the order they were written. A literal count would assert a scheduling
    accident; the invariant fails on a count that is short, on one that is
    inflated, and on a record that vanished without being counted at all (see
    [Server Diagnostics on Stderr](#server-diagnostics-on-stderr)).
59. **A prefixed statement returns its plan, an unprefixed one is untouched, and
    the criterion MUST assert all three parts together.** Against one roadmap:
    `EXPLAIN MATCH (n:Spec) RETURN n.key` returns the statement's declared
    columns, an empty `rows` array, and a `plan` object with no `profile` key,
    and creates, changes and deletes nothing; `PROFILE MATCH (n:Spec) RETURN n.key`
    returns the same columns, the statement's real rows, and a `profile` object
    with no `plan` key; and the same statement with no prefix returns bytes
    identical to those it returned before the prefixes were published, carrying
    neither key. The third part is the one that cannot be dropped: it is the
    guarantee an existing consumer depends on, and it is the part a change to the
    result envelope breaks silently (see
    [Query Plans: The EXPLAIN and PROFILE Prefixes](#query-plans-the-explain-and-profile-prefixes),
    rules 7 to 9).
60. **Two runs of one prefixed statement publish the same bytes, and the
    criterion MUST compare them — everything except the clock.** With a server
    serving the roadmap and one graph unchanged between them, `rmp graph client`
    is invoked twice for one `EXPLAIN` statement and the two stdout streams are
    byte for byte the same, plan included, and the criterion MUST compare complete
    stdout: the identity is over every figure in the tree and over the order the
    members are written in, and a check that merely finds a plan in both streams
    passes on two trees that disagree about both. For a `PROFILE` statement the
    criterion MUST compare complete stdout **with every `timeNs` excluded**, and
    MUST NOT compare the durations themselves. That key measures the execution
    rather than the result, two invocations are two executions, and a criterion
    that compared their clocks would fail whenever two correct measurements
    disagreed — a flaky test asserting a requirement the specification does not
    make. It MUST still assert that `timeNs` is **present** in both streams
    wherever the shape requires it, so that excluding the value does not quietly
    excuse a missing key (see `DATA_FORMATS.md § Graph Client Result`, rule 5).
61. **A write publishes its counters, a read publishes none, and the criterion
    MUST assert both halves.** Against one roadmap:
    `CREATE (:Widget {serial:'A-1', batch:7})` returns `{"ok": true}` carrying a
    `counters` object of exactly `nodesCreated` 1, `propertiesWritten` 2 and
    `labelsAdded` 1 — three members and no fourth, so the criterion fails on a
    zero that was published rather than omitted; and `MATCH (w:Widget) RETURN
    w.serial` returns its `columns` and `rows` with **no `counters` key at
    all**, in bytes identical to those it returned before the member was
    published. The second half is the one that cannot be dropped: it is the
    guarantee every existing consumer depends on, and it is the part an
    over-eager implementation breaks silently by publishing an empty object
    (see [Write Counters: What a Statement Changed](#write-counters-what-a-statement-changed)
    and `DATA_FORMATS.md § Graph Query Counters`).
62. **A write that applied nothing is distinguishable from one that applied
    something, and that is what the member is for.** Re-running a `MERGE` that
    matches the element it matched before returns `{"ok": true}` with no
    `counters` key, while its first run returned one; a `DELETE` whose pattern
    matches no row does the same; and `DROP INDEX <name> IF EXISTS` naming an
    index that exists returns a `counters` object of exactly `indexesRemoved` 1,
    while the same statement run again, with the index now absent, returns
    `{"ok": true}` with no `counters` key. The criterion MUST compare the two
    runs of the **same statement** rather than two different statements, because
    it is the difference between them that a caller reads, and MUST also assert
    that a
    `DETACH DELETE` of a connected node reports `nodesDeleted` and
    `relationshipsDeleted` and no property figure — a deletion counts no property
    removal.
63. **`propertiesWritten` is the sum of both property effects, and the criterion
    MUST drive a statement that produces both.** With a server serving the
    roadmap, a writing statement that assigns one property and removes another in
    a single pass publishes a `propertiesWritten` equal to the two effects
    together, not to the assignment alone. The criterion MUST use such a statement
    rather than a pure `SET`, because a pure `SET` passes on an implementation
    that publishes the assignment the protocol names and drops the removal it
    cannot name. Nothing is excluded from the assertion: unlike the plan of
    criterion 60, this object carries no clock, because every member of it
    describes what the statement did to the graph rather than how long the run
    took (`DATA_FORMATS.md § Graph Client Result`, rule 6).

64. **A path one byte over the bound is refused and a path exactly at the bound
    serves, and the criterion MUST assert both halves.** Against one roadmap,
    `rmp graph serve --socket <path>` is invoked twice: once with a path whose
    length is exactly the platform's bound, which binds the socket, announces it
    on stdout, answers a statement sent to it, and stops cleanly on `SIGINT`; and
    once with a path one byte longer, which exits 1, writes zero bytes to stdout,
    and leaves no file at that path. The criterion MUST construct both lengths
    from the bound it measured rather than from a literal, and it MUST keep the
    at-the-bound half: a check of the refusal alone passes on an implementation
    that is one byte too strict, and such an implementation refuses a path the
    kernel accepts on every platform at once.
65. **The refusal names the length and the limit, and the criterion MUST assert
    both numbers separately.** The line the over-long invocation writes to stderr
    reports the resolved path, the number of bytes that path occupies, and the
    number of bytes the platform allows, and the invocation exits 1. The criterion
    MUST assert that the length reported is the length of the path it supplied
    **and** that the limit reported is the bound it measured, as two distinct
    checks, because a message that printed the limit in both places — or the
    path's length in both — would satisfy a check that merely found two numbers.
    It MUST also assert that the operating system's own text is absent: an
    `invalid argument` in that line is the defect the criterion exists against.
66. **The derived default path is validated on the same rule, and every surface
    refuses it.** Against a roadmap whose derived path
    `~/.roadmaps/<name>/graph.sock` is longer than the bound, `rmp graph serve`
    invoked with **no `--socket` flag at all** exits 1 with the same line, naming
    the derived path. In that same state `rmp graph client`, invoked with no
    `--socket` flag either, exits 1 with that same line as well, writes nothing to
    stdout and does not open the store; and a web graph data request for the same
    roadmap is refused with HTTP `500`, which
    `WEB.md § Acceptance Criteria`, criterion 160, is canonical for. The criterion
    MUST assert all three, because the value of the rule is that it binds every
    surface alike: an implementation that checked only the surface which binds the
    socket would pass a check of the server alone while leaving a caller to
    resolve a path no socket can occupy and hand back the kernel's own errno. It
    MUST also assert the recovery, in the same state and against the same roadmap:
    `rmp graph serve --socket <path>` with a path inside the bound starts a
    server, and `rmp graph client --socket <path>` pointed at it returns the
    statement's result and exits 0. Without that half the criterion is satisfied by
    an implementation that refuses the roadmap's graph unconditionally, which is
    not what the rule says (see [Socket Path Length](#socket-path-length), rules 5
    and 6).
67. **The limit is derived from the platform, and the criterion MUST be capable of
    failing a hard-coded one.** The criterion MUST establish the bound
    empirically — by binding real sockets at increasing path lengths until one is
    refused — and MUST compare that measured figure against the figure the refusal
    line reports. A criterion that asserted the literal 107 would confirm the
    defect on the three operating systems whose bound is 103, and would confirm it
    silently, because it would then agree with an implementation that is wrong
    everywhere the criterion does not run. The measured comparison fails against
    any hard-coded value on at least one supported platform, and against a correct
    derivation on none.

68. **An over-long field is distinguishable from an invalid statement, and the
    criterion MUST assert the distinction in both directions.** Against one
    roadmap, a statement writing a label one byte over the engine's limit, and a
    statement writing a property key one byte over it, each exit 1 and write a
    line carrying the field-length prefix `COMMANDS.md § Graph Management`
    publishes; the same two statements at exactly the limit exit 0 and their
    elements are found by a following `MATCH`. The criterion MUST derive both
    lengths from the maximum the refusal line itself reports rather than from a
    literal, for the reason criterion 67 gives: the limit is the engine's, a
    version bump may move it, and a criterion pinned to a literal would confirm a
    stale figure instead of failing on it. It MUST also assert that a statement
    with a genuine syntax error still writes the parse-or-execution line, because
    an implementation that routed every engine failure to the new line would
    otherwise pass a check that only looked for the new one.
69. **The refused statement leaves nothing behind, and the criterion MUST assert
    the partial-write half.** The statement it refuses MUST both create a
    well-formed element and write the over-long field, in that order and in one
    pass. After the refusal, a `MATCH` for that element returns no row; an
    ordinary write then returns `{"ok": true}` and a following `MATCH` counts it.
    All three MUST be asserted. A criterion that checked only the write that
    follows would pass on an implementation that committed the statement's
    well-formed prefix and refused only its tail, which is the failure this
    criterion exists against.
70. **The property-value bound and the checkpoint condition are covered without a
    field of that size, and the criterion MUST NOT attempt one.** A field of a
    gigabyte cannot be carried by a statement inside the maximum query length and
    cannot be materialised by a regression test at all, so no criterion may try:
    one that did would measure the machine. What is asserted instead is the
    classification, driven with a fabricated error that wraps the engine's
    snapshot sentinel, and what it asserts is the content
    [Field Length Limits](#field-length-limits), rule 9, requires — that the
    diagnostic states the commits are durable, that the log was not folded, that
    the condition persists through every later checkpoint while the field
    remains, and what to remove. A criterion that asserted only that some
    checkpoint diagnostic was emitted would pass on the general one, which is the
    defect: the general one tells an operator to wait for a reconciliation that
    will never come.
71. **The healthy path stays silent, and the criterion MUST assert the whole
    stream rather than search it for one phrase.** A `graph client` that writes
    an ordinary element exits 0 and writes **zero bytes** to stderr, for a
    statement the engine raises no notification for — the criterion MUST choose
    such a statement, because a notification is the engine's to raise and shares
    that stream
    ([Query Notifications as Diagnostics](#query-notifications-as-diagnostics),
    rule 5). A graph server that starts, serves a writing statement and stops
    cleanly on `SIGINT` writes its processor-parallelism record, its two startup
    warnings and nothing further, with no checkpoint record of any kind among
    them. The criterion MUST compare the
    complete stream in both halves, because an implementation that emitted the
    new diagnostic speculatively — on every checkpoint, or on every checkpoint
    that returned any error at all — would satisfy a check that merely searched
    for the absence of one phrase, while making rule 9 meaningless by announcing
    a permanent condition that does not hold.
72. **A roadmap with no graph is brought into being by starting a server, and the
    criterion MUST drive the whole first-use path rather than the creation
    alone.** Against a roadmap whose home directory holds no `graph/` subdirectory,
    `rmp graph serve -r <roadmap>` starts, announces its socket, and creates
    `~/.roadmaps/<roadmap>/graph/` with mode `0700`. With that server running,
    `rmp graph client -r <roadmap> --query "MATCH (n) RETURN count(n)"` exits 0 and
    returns a count of zero — a read against a graph that has just been created is
    not an error — and a following
    `rmp graph client -r <roadmap> --query "CREATE (s:Spec {key:'first'})"` exits 0.
    After the server is stopped, a second `rmp graph serve` for the same roadmap
    starts over the store the first one left, and a client against it finds the
    node. The criterion MUST assert every step: an implementation that created the
    directory but refused to serve an empty graph, and one that served the empty
    graph but lost the first write, both pass a check that stops at the mode bits
    (see [Server Startup](#server-startup), step 1, and
    [Persistence Layout](#persistence-layout), rule 2).
73. **A server that cannot start creates nothing, and the criterion MUST use a
    refusal that would otherwise have reached the creation.** Against a roadmap
    that does not exist, and again against an existing roadmap whose resolved
    socket path is over the platform's bound, `rmp graph serve` exits non-zero and
    `~/.roadmaps/<roadmap>/graph/` does not exist afterwards. The second half is
    the one that matters: the roadmap is real, so only the ordering of
    [Server Startup](#server-startup), step 1 — both refusals before the creation —
    keeps the directory from being made for a server that then refuses to run. An
    implementation that created the directory first and refused afterwards would
    leave a graph store behind for a roadmap that can never be served.
74. **`rmp graph` publishes two subcommands and the help says so.** `rmp graph`
    with no subcommand, and `rmp graph --help`, each list exactly `serve` and
    `client`, name neither `execute` nor any of the five names withdrawn before it,
    and are byte-identical to one another. The criterion MUST compare the complete
    listing rather than search it for the absence of one word, because a help text
    that still described a statement-running subcommand would pass a check that
    only looked for the string `execute` (see `HELP.md § Graph family help
    specifics`).
75. **No process but `rmp graph serve` opens a graph store, and this is asserted
    against the source rather than against a run.** The whole of production source
    contains exactly one sequence that acquires the graph store's advisory lock and
    opens the store — the one `internal/graphstore` owns — and the only production
    package that reaches it is `internal/graphserve`. `internal/commands` and
    `internal/web` reach a graph only through `internal/graphclient`. A runtime
    criterion cannot establish this, because a surface that opened a store only on
    a path no test drove would pass every runtime check; `internal/testenv` is
    where the project already enforces claims of this shape (see
    [Engine Constructor by Path](#engine-constructor-by-path) and
    `ARCHITECTURE.md § Modules and Responsibilities`).
76. **The web interface never spawns `rmp graph client`, and the criterion is
    structural for the same reason as criterion 75.** The graph data endpoint's
    only route to a graph is a call into `internal/graphclient`, made inside the
    `rmp web` process rather than in a child process running the client command.
    An implementation that shelled out to the binary would satisfy every
    behavioural criterion in this file and every one in `WEB.md`, which is exactly
    why the assertion is on the source (see [The Bolt Client](#the-bolt-client)).
    The scope of that source assertion belongs to the file that owns the web
    package: `WEB.md § Acceptance Criteria`, criterion 162, fixes which files the
    sweep covers, the one exemption it makes for the browser launch that
    `WEB.md § Server Lifecycle`, step 6, requires of `rmp web`, and the three
    distinct ways the sweep MUST fail. It is stated once, in that file, so that
    two statements of it cannot drift apart.
77. **The store lock's exhausted wait is reachable only from `rmp graph serve`,
    and the criterion MUST assert the reachable half and the unreachable half
    together.** With a server running for a roadmap, a second
    `rmp graph serve -r <roadmap> --socket <a different path inside the bound>`
    exits 1 after the bounded wait and writes the store-lock line of
    `COMMANDS.md § Graph Server Socket Error Lines`, which names another
    `rmp graph serve` as the likely holder. Against the same running server, no
    `rmp graph client` invocation and no web graph data request produces any
    lock-related failure at all: each either succeeds or fails on the socket, never
    on the lock. The second half is what establishes that callers no longer take
    this lock; without it the criterion is satisfied by an implementation in which
    both still contend (see [Lock Contention](#lock-contention), rules 2 and 3).
78. **A statement's result is the same at both surfaces, and the criterion MUST
    compare them rather than check each.** Against one running server and one
    graph, the same statement submitted through `rmp graph client` and through the
    web graph data endpoint yields the same values for the same elements. The
    comparison is of the graph content each reports, not of the two response
    bodies, because the two surfaces publish different shapes by design — the CLI
    publishes the `columns`/`rows` object and the endpoint publishes nodes and
    edges (see `DATA_FORMATS.md § Graph Client Result` and
    `DATA_FORMATS.md § Graph View Data`). A criterion that compared the bodies
    would fail on a correct implementation, and one that checked only that each
    answered would pass on two independent engines.
79. **The socket is never connectable under a mode wider than `0600`, and the
    criterion MUST observe the whole bind rather than its final mode, at the
    level of the bind itself.** On a platform with POSIX file modes (see
    [Socket Path and Permissions](#socket-path-and-permissions), rule 3, for
    Windows), a test drives the server's bind step
    ([Server Startup](#server-startup), step 5) directly, in its own process and
    not through `rmp graph serve`, after setting that process's umask to `0000`
    itself, with the target path in a directory every account can traverse and
    write. From before the bind begins until it returns the listener, the target
    path is observed repeatedly, and the socket file's mode is read from the
    instant the file first appears there. No observation finds the file at a mode
    other than `0600`, and the listener accepts a connection through the target
    path once the bind has returned. A check that reads the mode only after the
    bind has returned passes an implementation that binds under the umask and
    narrows the mode afterwards, which is the implementation this criterion
    exists to fail. The criterion is stated at this level because `rmp graph
    serve` sets its own umask to `0077` before it binds
    ([Persistence Layout](#persistence-layout), rule 4): that umask is a second,
    independent layer, and a criterion run through the server would pass under it
    whatever the bind does, so it could no longer tell the two implementations
    apart. Rule 3 of [Socket Path and Permissions](#socket-path-and-permissions)
    requires the bind to hold under every umask, so each layer is held to the
    rule without the other (see
    [Socket Path and Permissions](#socket-path-and-permissions), rules 3 and 8).
80. **`rmp graph serve` brings an existing roadmap home to `0700`.** Given an
    existing roadmap whose home directory `~/.roadmaps/<roadmap>/` and data
    directory `~/.roadmaps/` are both at mode `0755`, `rmp graph serve -r
    <roadmap>` starts and announces its socket, and, while it serves, both
    directories are at `0700`. The criterion MUST assert the roadmap home and not
    only the data directory or `graph/`, because an implementation that narrows
    those two and leaves the home wide passes a check on either of them (see
    [Server Startup](#server-startup), step 1).
81. **An idle server writes nothing to the store, however many due instants of
    its cadence pass.** A server is started over a roadmap whose graph holds
    committed nodes and whose write-ahead log was folded by the previous server's
    shutdown, and whose log holds no record beyond the position that fold
    covered. With no client connected and no statement sent, the contents of
    every file under `snapshot/` and of every file of the write-ahead log are
    compared before the server starts and after at least two due instants of its
    cadence have passed, and they are identical, as are the files' modification
    times. A server that folds unconditionally rewrites the snapshot at the first
    due instant and fails this criterion, and so does one that takes the start of
    the log, rather than the position the snapshot covers, as the mark at open,
    because log positions do not restart at a fold (see
    [Durability and Checkpointing in a Long-Lived Process](#durability-and-checkpointing-in-a-long-lived-process),
    rules 9 and 10).
82. **A server that receives one write folds it while it runs, and the criterion
    MUST assert it without stopping the server.** Against a running server, one
    `rmp graph client -r <roadmap> --query "CREATE (s:Spec {key:'k'})"` is sent
    and nothing else. After the next due instant of the cadence has passed, and
    while the server is still running, `snapshot/` has been rewritten and the
    position the log's control file records as covered lies at or beyond the
    last record of that write. A criterion that
    stopped the server first would observe the shutdown checkpoint of rule 4 and
    pass an implementation whose gate withheld every in-flight fold (see
    [Durability and Checkpointing in a Long-Lived Process](#durability-and-checkpointing-in-a-long-lived-process),
    rule 10).
83. **A log tail left by a killed server is folded by the next server while it is
    idle.** A server receives a write that it acknowledges, and is killed outright
    before any fold covers it, so the log holds records beyond the position the
    snapshot covers. A new server started over
    that store replays the tail at open, receives no statement and no connection,
    and, after its first due instant of the cadence has passed and while it is
    still running, has rewritten `snapshot/`, and the position the log's control
    file records as covered lies at or beyond the last record of the
    acknowledged write; a statement then sent through `rmp graph client` still
    finds the acknowledged write. The
    criterion MUST assert the fold while the second server is still running and
    idle: a criterion that stopped it first would observe only the shutdown fold,
    and one that sent a write first would observe a fold that write made owed, so
    each would pass an implementation that took the log's length at open as
    already folded (see
    [Durability and Checkpointing in a Long-Lived Process](#durability-and-checkpointing-in-a-long-lived-process),
    rule 4).
84. **The next server removes staging residue and nothing else that carries the
    prefix, and the criterion MUST assert both halves.** On a platform with POSIX
    file modes, before `rmp graph serve` is started, the directory that holds the
    socket is given: an empty directory named `.rmp-bind-` plus six random
    characters, owned by the invoking user; a second such directory holding one
    socket on which nothing listens, named `s`; a third holding a regular file;
    a regular file whose name carries the prefix; and a symbolic link whose name
    carries the prefix, pointing at a directory. The server starts, announces its
    socket, and answers a statement. Afterwards the first two directories are
    gone, and the other three entries are present, unchanged in name, type and
    content. A criterion that asserted only the removals passes an implementation
    that removes everything carrying the prefix, and one that asserted only the
    survivors passes an implementation that removes nothing (see
    [Socket Path and Permissions](#socket-path-and-permissions), rules 8 and 9,
    and [Server Startup](#server-startup), step 4).
85. **`graph serve` refuses a target whose transient bind path exceeds the bound,
    before any bind, with the published length line.** On a platform with POSIX
    file modes, `rmp graph serve --socket <path>` with a final component
    `graph.sock` and a total length of `M` + 1 bytes, where `M` is the platform's
    bound less 8, exits 1, writes the path-length line of
    `COMMANDS.md § Graph Server Socket Error Lines` with `N` equal to that length
    and `M` equal to the bound less 8, writes nothing to stdout, and leaves no
    file and no directory at or beside the path. The same invocation with a path
    of exactly `M` bytes starts and answers a statement. `rmp graph client
    --socket` with the first path is not refused for its length, because the
    target itself is inside the bound (see
    [Socket Path Length](#socket-path-length), rule 9).
86. **A `PROFILE` of a write performs the write once and publishes both its plan
    and its counters, and the criterion MUST assert all three.** Against one
    roadmap, `PROFILE CREATE (w:Widget {serial:'P-1'}) RETURN w.serial` exits 0
    and returns the column `w.serial`, the one row `["P-1"]`, a `profile` object
    and no `plan` key, and, written after `profile`, a `counters` object of
    exactly `nodesCreated` 1, `propertiesWritten` 1 and `labelsAdded` 1; a
    following `MATCH (w:Widget {serial:'P-1'}) RETURN count(w)` returns 1, so the
    write was applied once and not twice; and
    `PROFILE MATCH (w:Widget {serial:'P-1'}) SET w.batch = 3`, which declares no
    column, returns empty `columns` and `rows` arrays, a `profile` object and a
    `counters` object of exactly `propertiesWritten` 1. The count is the part that
    cannot be dropped: a criterion that read only the output passes an engine
    that measured the write in one run and applied it in another (see
    [Query Plans: The EXPLAIN and PROFILE Prefixes](#query-plans-the-explain-and-profile-prefixes),
    rule 4, and `DATA_FORMATS.md § Graph Query Counters`, rule 5).
87. **The relationship and property-value behaviours an earlier engine got wrong
    are asserted on the read-back, in both directions.** Against a node pair `a`,
    `b` joined from `a` to `b` by two relationships of one type told apart by a
    property `n` of 1 and 2, each of the following is run on a fresh copy of that
    fixture and asserted on the rows a following read returns, not on the exit
    code: a `MERGE (a)-[e:T]->(b)` over the bound pair returning `e.n` returns two
    rows naming 1 and 2; the same `MERGE` followed by `SET e.x = 1` leaves `x`
    equal to 1 on both relationships and publishes `propertiesWritten` 2; a
    `MERGE (a)-[e:T {n:2}]->(b)` creates no relationship and publishes no
    `counters`; `CREATE (a)-[e:T {n:9}]->(b) DELETE e` leaves exactly the
    relationships whose `n` is 1 and 2; `CREATE (a)-[:U]->(b) WITH a RETURN 1/0`
    exits 1 with the parse-or-execution line and leaves exactly the two original
    relationships, each with its type and its `n`; and
    `MATCH (x {key:'a'}) SET x.k = [1, null, 2]` exits 1 with the
    parse-or-execution line while a value `x.k` held before the statement reads
    back unchanged. An implementation, or an engine, that let any of these report
    success while acting on a relationship other than the one bound, or that
    stored a list holding `null`, fails this criterion (see
    [What Groadmap Does Not Check](#what-groadmap-does-not-check), items 8 and 9,
    and [Error Handling and Exit Codes](#error-handling-and-exit-codes), rule 9).
88. **A store in an earlier format is backed up, converted, and its backup
    removed once the conversion has succeeded, and the criterion MUST assert all
    three, over each of two fixtures.** Fixture (a) is a store in the single-file
    write-ahead-log format, written by a build pinned to an engine that writes
    that format, holding nodes, relationships of more than one type, and a
    single-file log with an acknowledged write no snapshot covers. Fixture (b) is a
    store in the earlier relationship-property format, written by a build pinned to
    an engine that writes the segmented log and predates the pinned engine's
    relationship-property format, holding nodes, relationships of more than one
    type that carry properties, at least one declared index, and an acknowledged
    write no snapshot covers. Given a roadmap whose `graph/` holds either fixture,
    `rmp graph serve` is started, answers `MATCH (n) RETURN count(n)` and is
    stopped. The server's stderr carried, before the socket announcement reached
    stdout, a record naming the absolute path of a directory whose name is
    `graph-backup-` followed by eight digits, `T`, six digits and `Z`, naming a UTC
    instant no earlier than the start, and an `INFO` record naming that same path
    as removed; afterwards the roadmap home holds no `graph-backup-` directory and
    no `.partial` one; the count the statement returned includes the acknowledged
    write; for fixture (a), `graph/` now carries the write-ahead log's control
    file; and for fixture (b), the server answers, before it is stopped, the same
    relationship count, distribution of relationship types and total number of
    properties carried by relationships as the fixture held, and lists every
    index the fixture declared. A criterion that asserted only the absence of a
    backup passes an implementation that never took one, and one that ran only
    fixture (a) passes an implementation that detects only the single-file format
    (see [Graph Store Format Migration](#graph-store-format-migration),
    rules 1, 2, 9 and 10).
89. **A backup is complete and at the required modes, and it is kept when the
    open fails; the criterion MUST compare content, for each fixture.** Given
    either fixture of criterion 88 with one frame in the middle of its write-ahead
    log corrupted — the single-file log of fixture (a), a segment of fixture (b) —
    so that the engine refuses to convert or open it, a fingerprint of `graph/` is
    taken (every entry's relative path, type, length and content digest) and
    `rmp graph serve` is started. It exits 1 with the open-or-recovery line of
    `COMMANDS.md § Serve Error Cases` — or, for fixture (b), the not-clean-recovery
    line when the recovery returns no error and reports itself not clean — after a
    `WARN` record naming the absolute path of the backup it kept. That path names
    exactly one directory in the roadmap home matching the name criterion 88
    gives; its fingerprint equals the one taken before the start in every entry
    but `write.lock`, which it does not hold; every directory in it has mode
    `0700` and every file mode `0600`; and no directory whose name ends in
    `.partial` remains. A criterion that asserted only that a backup directory
    exists passes an implementation that copied half the store (see
    [Graph Store Format Migration](#graph-store-format-migration), rules 4, 5 and
    9).
90. **No backup is taken when none is due.** A server started for a roadmap that
    has no graph creates no `graph-backup-` directory, and neither does a second
    start of a store criterion 88 converted, from either fixture: after it, the
    roadmap home holds no `graph-backup-` directory and its stderr carries no
    record of a backup taken or removed (see
    [Graph Store Format Migration](#graph-store-format-migration), rules 1 and 2).
91. **A backup that fails leaves the store unconverted and the server not
    started, and the criterion MUST assert the store's bytes, for each fixture.**
    Given either fixture of criterion 88 with a symbolic link added inside
    `graph/`, pointing at a directory outside it, `rmp graph serve` exits 1, writes
    nothing to stdout, and writes the backup line `COMMANDS.md § Serve Error Cases`
    publishes; the fingerprint of `graph/`, `write.lock` aside, is unchanged, so
    the engine converted nothing; the roadmap home holds no `graph-backup-`
    directory and no `.partial` one; and the link's target is unchanged. A
    criterion that asserted only the exit code passes an implementation that
    converted the store and failed afterwards (see
    [Graph Store Format Migration](#graph-store-format-migration), rules 4 and 7).
92. **A backup an earlier start left is never overwritten or removed.** Given
    either fixture of criterion 88 and, beside its `graph/`, a directory
    `graph-backup-20000101T000000Z/` holding known content, a start of
    `rmp graph serve` takes, and after the successful conversion removes, a backup
    under its own instant, and leaves the earlier directory byte for byte as it
    was; afterwards that directory is the only `graph-backup-` directory in the
    roadmap home (see [Graph Store Format Migration](#graph-store-format-migration),
    rules 6 and 9).
93. **History a store held in an earlier format is folded during the open, and
    the conversion leaves no fold owed.** Started over either fixture of criterion
    88, each of which holds an acknowledged write no snapshot covers, a server
    that has announced its socket and has received no statement and no connection
    already holds a `snapshot/manifest.json` that the fixture did not hold byte for
    byte, and, for fixture (a), a `wal` that is the engine's one-record stub. A
    fingerprint of `graph/`, `write.lock` aside, taken then is unchanged after the
    first due instant of the cadence has passed while the server stays idle; a
    statement then sent through `rmp graph client` still finds the acknowledged
    write. The criterion MUST assert this while the server is running and idle,
    for the reason criterion 83 gives. A criterion that did not compare the two
    fingerprints passes an implementation that still counts the converted history
    as unfolded and folds it a second time (see
    [Durability and Checkpointing in a Long-Lived Process](#durability-and-checkpointing-in-a-long-lived-process),
    rules 4 and 10, and [Graph Store Format Migration](#graph-store-format-migration),
    rule 11).
94. **Every entry of the graph store is owner-only from its creation through the
    first checkpoint, and the criterion MUST observe the store while the server
    runs and while it stops, not only afterwards.** On a platform with POSIX file
    modes (see [Persistence Layout](#persistence-layout), rule 4, for Windows),
    `rmp graph serve` is started under a umask of `0000` for a roadmap that has no
    graph. Through `rmp graph client` an index is declared over a label, nodes and
    relationships carrying that label and an indexed property are created, and one
    node is deleted, so that the first checkpoint writes the index directory and
    the optional snapshot components; the server is then stopped with `SIGTERM`.
    From the server's announcement until it exits, every entry below
    `~/.roadmaps/<roadmap>/graph/` is listed and its mode read repeatedly, and,
    after it exits, once more. `snapshot/manifest.json` and `snapshot/` holding at
    least one subdirectory exist after the exit, proving that the checkpoint ran
    and created a directory below `snapshot/`; and no observation, while the
    server ran, while it stopped or afterwards, finds the graph directory or a
    directory below it at a mode other than `0700`, or a regular file below it at
    a mode other than `0600`. A criterion that read the modes only after the exit
    passes an implementation that narrows them after each checkpoint, which is the
    implementation this criterion exists to fail; one that ran the server under
    a narrow umask passes an implementation that sets none.
95. **A converted store, and any entry wider than its mode that a store carries
    when the server starts, is owner-only before the store is opened.** On a
    platform with POSIX file modes, given fixture (a) of criterion 88 with its
    `snapshot/` directory and one directory below it at mode `0750` and one
    regular file below `snapshot/` at mode `0644`, `rmp graph serve` is started
    under a umask of `0000`, answers `MATCH (n) RETURN count(n)` with the count the
    fixture holds, and is stopped with `SIGTERM`. While it serves, and again after
    it exits, the graph directory and every directory below it are at mode `0700`
    and every regular file below it at mode `0600`, the write-ahead log's control
    file and segment directory created by the conversion included; the roadmap
    home holds no `graph-backup-` directory. A criterion that asserted the modes
    only after the exit passes an implementation that leaves a wider entry in
    place until a checkpoint happens to rewrite it (see
    [Persistence Layout](#persistence-layout), rule 4, and
    [Server Startup](#server-startup), step 6).

Criteria 96 to 100 run no Cypher statement and start no server. They drive the
server's memory release directly, with the heap replaced by a model in which the
memory the runtime holds is the sum of live memory and freed memory, a release
returns the freed memory and is counted, and the timer that paces the releases
fires each scheduled call once, when the test chooses. They count releases and
read the model; they measure nothing
(`BUILD.md § No Benchmarks and No Performance-Measurement Tests`).

96. **A statement that another statement's release overlapped has its memory
    returned at its own end.** The model starts at an idle server's live memory.
    Statement A starts and its live memory grows by an amount many times that
    idle figure; statement B starts, frees a smaller amount, and ends while A is
    still live, and the release B's end makes, and every pass that follows it, run
    while A is still live. A then ends: its live memory becomes freed memory and
    the memory the runtime holds does not grow. At A's end the server makes at
    least one release, and after the passes A's end schedules have run, the model
    holds no freed memory. The criterion MUST place A's growth before B's release
    and A's end after the last pass B's release scheduled: a criterion that let A
    end while those passes were still running passes an implementation that
    judges what is owed by the heap's growth, which is the implementation this
    criterion exists to fail (see
    [Statement-Scoped Memory Release](#statement-scoped-memory-release), rules 3
    and 4).
97. **A start taken at the previous end on the connection, or at the
    connection's acceptance, is honoured.** On one connection, statement A1 ends,
    then a release made for another connection's statement runs, and only then
    does statement A2 on the first connection start growing its live memory; on a
    second, newly accepted connection, a release made for a third connection's
    statement runs before that connection's first statement grows its live memory.
    Each of the two statements, when it ends after the last pass that release
    scheduled, is released at its end and leaves the model holding no freed
    memory (see
    [Statement-Scoped Memory Release](#statement-scoped-memory-release), rule 3).
98. **A connection that closes before the statement's outcome has been written
    ends the statement, and an overlapped one is released at the close.** As in
    criterion 96, except that A's connection closes while A is live and no
    outcome is written for A: the close makes at least one release, and after the
    passes it schedules have run, the model holds no freed memory (see
    [Statement-Scoped Memory Release](#statement-scoped-memory-release), rule 3).
99. **A checkpoint fold that a release overlapped is released at its end.** As in
    criterion 96, with a checkpoint fold in the place of A: the fold starts and
    its live memory grows, a statement's release and its passes run while the fold
    is still live, and the fold then ends. At the fold's end the server makes at
    least one release, and after the passes it schedules have run, the model
    holds no freed memory (see
    [Statement-Scoped Memory Release](#statement-scoped-memory-release), rule 3).
100. **A statement no release overlapped is released exactly when the heap has
    grown past the gate.** With no release between a statement's start and its
    end, and the model's baseline set by a release, the criterion ends the
    statement twice for each of two baselines: one below 64 MiB, where the gate
    is 16 MiB, and one well above it and a multiple of four bytes, where the
    gate is a quarter of the baseline. When the memory the model holds exceeds the baseline by exactly the
    gate, the statement's end makes no release and schedules no settle pass; when
    it exceeds the baseline by the gate plus one byte, the end makes one release
    and schedules the settle passes. A criterion that used one baseline only
    passes an implementation that applies one of the two terms and not the other
    (see [Statement-Scoped Memory Release](#statement-scoped-memory-release),
    rules 3 and 4).
101. **A point is published as the point object, in two and in three
     dimensions, and returning one does not fail the client.**
     `rmp graph client --query "RETURN point({x: 1.5, y: -2}) AS p"` exits 0
     and its single cell is exactly `{"srid": 7203, "x": 1.5, "y": -2}`, with no
     `z` member; `RETURN point({longitude: 12.5, latitude: 55.25, height: 30}) AS p`
     exits 0 and its cell is exactly
     `{"srid": 4979, "x": 12.5, "y": 55.25, "z": 30}`. A point stored as a
     property is published the same way inside the `properties` object of the
     node that holds it, and so is each point of a stored list of points. A write
     that returns a point —
     `CREATE (n:Place {key: 'office', at: point({x: 3, y: 4})}) RETURN n.at` —
     exits 0 and prints the point object, and a read-back in a separate
     invocation finds the node exactly once. Exit 0 alone does not establish the
     criterion: the cells MUST be compared member by member (see
     `DATA_FORMATS.md § Property-Type Mapping`, **Point values**).
102. **Every value kind of the pinned engine has exactly one JSON mapping.** A
     regression test enumerates the value kinds the engine's value model
     declares, taking them from the engine and not from a list kept in Groadmap,
     and fails when the single realisation of the mapping has no rendering for
     one of them or more than one. The test is shown to bite: given a kind it
     cannot map, it fails naming that kind (see
     `DATA_FORMATS.md § One Realisation of the Mapping`).
103. **A batched statement whose batch fails is reported with the number of
     committed batches, and is not retried.** On a graph holding no
     `Probe` node,
     `UNWIND [1, 2, 3, 0, 5] AS i CALL { WITH i CREATE (:Probe {v: 10 / i}) } IN TRANSACTIONS OF 1 ROWS`
     exits 1, writes nothing to stdout, and writes the first batched-statement
     line of `COMMANDS.md § Client Error Cases`, with `N` equal to `3`, and
     neither the second batched-statement line nor the parse-or-execution
     line. A read-back in a separate invocation finds exactly three `Probe`
     nodes, carrying `v` values `10`, `5` and `3`: the batches before the
     failing one, each once, and nothing from the failing batch or after it.
     The count of three is what establishes that the statement was not retried,
     because a retry would have created those three a second time (see
     [Error Handling and Exit Codes](#error-handling-and-exit-codes), rule 13).
104. **A batched statement whose batch loses a serialisation conflict is
     reported with the number of committed batches, and is not retried.** With
     a batched statement whose batches each write one node and whose third batch
     loses a serialisation conflict against a concurrent writer to the node it
     updates, `rmp graph client` exits 1 and writes the first batched-statement
     line of `COMMANDS.md § Client Error Cases`, with `N` equal to `2`; it does
     not write the exhausted-conflict line and does not retry. A read-back finds
     the nodes of the two committed batches exactly once each. The criterion MUST
     produce the conflict deterministically — the concurrent writer commits
     while the third batch is open, held there by a fixture under the test's
     control — so that the number the line reports is asserted and not merely
     observed (see [Error Handling and Exit Codes](#error-handling-and-exit-codes),
     rule 13).
105. **A batched statement never meets a line that says nothing was written.** A
     batched statement whose batches together run past the statement time
     budget, after at least one batch has committed, exits 1 with one of the two
     batched-statement lines and not the budget line, and a read-back finds the
     committed batches' writes present. The same holds for a batch that writes a
     property key longer than the engine's token limit after an earlier batch
     committed: the line is a batched-statement line and not the field-length
     line (see [Error Handling and Exit Codes](#error-handling-and-exit-codes),
     rules 6, 8, 9 and 13).
106. **A revoked snapshot is retried and is not surfaced on its first
     occurrence.** Against a server whose engine's MVCC retention budget is
     forced to one byte, a read-only statement sent through `rmp graph client`
     while a concurrent writer commits has its snapshot revoked, and the client
     exits 0 and writes the statement's result to stdout. The criterion MUST
     establish that at least one attempt was refused with a revoked snapshot,
     so that a pass is never a read that met no revocation at all, and MUST
     assert the result against the graph's committed content (see
     [Concurrency Inside the Server](#concurrency-inside-the-server), rules 3,
     4 and 5).
107. **A retry exhausted on revoked snapshots prints the revoked-snapshot line,
     in full, and nothing is written.** Driven against a server that answers
     every attempt of a read-only statement with
     `Neo.TransientError.Transaction.Outdated` and the generic message the
     engine's server forwards for a revoked snapshot, `rmp graph client` exits
     1 once the retry policy's total is spent, writes zero bytes to stdout, and
     writes on stderr exactly the revoked-snapshot line
     `COMMANDS.md § Client Error Cases` publishes, compared character for
     character. It does not write the conflict line and does not write the
     `graph query failed: ` line. The number of attempts made is the retry
     policy's, the same number criterion 55 drives for the conflict. In the
     test against the real engine, a read-back afterwards finds the graph's
     content unchanged; the read-back applies to that test only, because a
     scripted server holds no graph to read back (see
     [Concurrency Inside the Server](#concurrency-inside-the-server), rule 9,
     and [Error Handling and Exit Codes](#error-handling-and-exit-codes),
     rule 7).
108. **A conflict still prints the conflict line.** Driven against a server
     that answers every attempt with `Neo.TransientError.Transaction.Outdated`
     and the message the real engine forwards for a lost serialisation
     conflict, captured from that engine rather than written by the test,
     `rmp graph client` exits 1 and writes on stderr exactly the conflict line
     `COMMANDS.md § Client Error Cases` publishes, and not the revoked-snapshot
     line (see [Concurrency Inside the Server](#concurrency-inside-the-server),
     rules 4 and 9).
109. **The split between the two conditions is pinned against the real engine,
     and survives a wrapped conflict message.** The client's classification is
     applied to failures the real engine produced, and the criterion asserts
     three outcomes: a failure the engine gave a read-only statement whose
     snapshot it revoked, with the retention budget forced to one byte, is a
     revoked snapshot; a failure it gave a transaction that lost a
     serialisation conflict is a conflict; and that conflict message with
     further text placed before and after it is still a conflict. A rewording
     of the engine's conflict text therefore fails this criterion rather than
     turning conflicts into revoked snapshots unnoticed (see
     [Concurrency Inside the Server](#concurrency-inside-the-server), rule 4).
110. **A mixed run reports the condition of its last attempt.** Driven against
     a server that answers every attempt with
     `Neo.TransientError.Transaction.Outdated`, `rmp graph client` exits 1 once
     the retry policy is exhausted and writes zero bytes to stdout. The number
     of attempts is random, because the retry policy jitters it, so the server
     cannot script which attempt is the last: it answers early attempts with
     the message of the other condition and then holds the message of the
     final condition on every attempt that follows, so that every run meets the
     other condition before its last attempt. In a run that holds the message
     of a lost serialisation conflict, stderr holds exactly the conflict line of
     `COMMANDS.md § Client Error Cases`; in a run that holds the generic message
     of a revoked snapshot, it holds exactly the revoked-snapshot line. Both
     lines are compared character for character, so that a client that
     reported the first attempt's condition fails the criterion (see
     [Concurrency Inside the Server](#concurrency-inside-the-server), rules 4
     and 9).
111. **A result at the received result ceiling is published whole, and one byte
     over it is not published at all.** Driven against a scripted server that
     answers one statement with `RECORD` messages whose reassembled lengths total
     exactly 268,435,456 bytes, `rmp graph client` exits 0 and writes every row,
     in the order the server sent them; a result just under the ceiling is
     therefore published too. Against the same server with one byte added to the
     last record, so that the total is 268,435,457 bytes, it exits 1, writes zero
     bytes to stdout, and writes on stderr exactly the ceiling line
     `COMMANDS.md § Client Error Cases` publishes, compared character for
     character. The criterion also asserts the declared value: the ceiling the
     client reads is 268,435,456 bytes, read from one declaration, and the figure
     in the line is rendered from that declaration (see
     [Received Result Ceiling](#received-result-ceiling), rules 2 to 4).
112. **A read that would exhaust the receiving process is stopped at the
     ceiling.** Over a graph of 200 `P` nodes, each carrying a key `k` of 20,000
     characters so that the ceiling is crossed after a few thousand rows, with
     little engine work, and the ceiling rather than the statement budget (see
     [Statement Time Budget](#statement-time-budget)) decides the outcome,
     `MATCH (a:P), (b:P) RETURN a.k, b.k` sent through
     `rmp graph client` exits 1, writes zero bytes to stdout, and writes on stderr
     exactly the ceiling line, compared character for character. It does not write
     the statement-budget line or the unanswered-server line, and it does not end
     on a signal. Which line was written is the observable that establishes the
     bound: the ceiling line is written only when the client stopped receiving at
     the ceiling, so the criterion reads no resident-memory figure
     (`BUILD.md § No Benchmarks and No Performance-Measurement Tests`). The server
     goes on serving: a following `MATCH (n:P) RETURN count(n)` exits 0 and
     returns `200` (see [Received Result Ceiling](#received-result-ceiling),
     rules 4, 6 and 8).
113. **The result is pulled in batches of 1000 rows.** Driven against a
     recording scripted server that answers a statement with 2500 rows, ending
     the first two batches with `has_more` set to true and the third with
     `has_more` set to false, `rmp graph client` sends exactly three `PULL`
     messages, each with `n` equal to `1000`, sends no `PULL` whose `n` is `-1`,
     and writes the 2500 rows in the order sent. Against a result of 1000 rows,
     answered with `has_more` set to false, it sends exactly one `PULL`. The
     number of `PULL` messages is a count of steps, not a measurement (see
     [Received Result Ceiling](#received-result-ceiling), rule 1).
114. **On the ceiling the client closes the connection, sends nothing more, and
     does not retry.** Driven against the recording scripted server of
     criterion 113, answering with more than the ceiling's worth of rows, the
     client sends no message after the last `PULL` before it closes the
     connection — no further `PULL`, no `DISCARD`, no `RESET` and no `GOODBYE` —
     and the server receives exactly one `RUN` for the invocation (see
     [Received Result Ceiling](#received-result-ceiling), rules 5 and 6).
115. **A writing statement over the ceiling fails, and its write stays
     committed.** Over the graph of criterion 112, the statement
     `CREATE (m:Marker {k: 'over-ceiling'}) WITH m MATCH (a:P), (b:P) RETURN a.k, b.k LIMIT 7000`,
     whose rows total more than the ceiling, sent through `rmp graph client`,
     exits 1, writes zero bytes to stdout, and writes on stderr exactly the
     ceiling line, which says that any change the statement made was committed.
     A read-back in a separate invocation, `MATCH (m:Marker) RETURN count(m)`,
     returns `1`: the write was committed before the first row was returned and
     the close did not undo it. The criterion is re-run whenever the pin moves
     (see [Received Result Ceiling](#received-result-ceiling), rule 7, and
     [Dependency Maturity Risk](#dependency-maturity-risk), mitigation 3).
116. **A failure that arrives before the ceiling is reported as itself.** Driven
     against a scripted server that sends fewer bytes of records than the
     ceiling and then a `FAILURE` carrying the statement-budget code,
     `rmp graph client` exits 1 and writes the statement-budget line and not the
     ceiling line; against one that sends more than the ceiling's worth of
     records before that `FAILURE`, it writes the ceiling line and not the
     budget line (see [Received Result Ceiling](#received-result-ceiling),
     rule 8).
117. **A row one byte over the protocol library's limit on one message fails
     with the single-row line, and a row at that limit is published.** Driven
     against a recording scripted server that answers one statement with a
     single `RECORD` whose reassembled length is one byte more than the chunk
     reader's limit — the value read from the library's own declaration,
     `proto.DefaultMaxMessageBytes`, and not written into the test as a figure —
     `rmp graph client` exits 1, writes zero bytes to stdout, and writes on
     stderr the single-row line `COMMANDS.md § Client Error Cases` publishes:
     everything up to and including `Narrow the RETURN to fewer or smaller values: `
     is compared character for character, and what follows is the text of the
     error the chunk reader returned. It does not write the lost-connection
     line. The server receives exactly one `RUN` for the invocation, and no
     message after the last `PULL` before the connection closes. Against the
     same server with the `RECORD`'s reassembled length equal to the limit, the
     client exits 0 and writes the row (see
     [Received Result Ceiling](#received-result-ceiling), rule 4, and
     [Error Handling and Exit Codes](#error-handling-and-exit-codes), rule 15).
118. **A row whose collections exceed the decoder's budget fails with the same
     line.** Driven against the recording scripted server of criterion 117,
     answering with a single `RECORD` whose reassembled length is within the
     chunk reader's limit and whose one field is a list long enough that
     decoding it exceeds the decoder's budget for one message,
     `rmp graph client` exits 1, writes zero bytes to stdout, and writes on
     stderr the single-row line, its fixed part compared character for
     character and followed by the text of the error the decoder returned. It
     does not write the lost-connection line, and the server receives exactly
     one `RUN` for the invocation (see
     [Received Result Ceiling](#received-result-ceiling), rules 4 and 8).
119. **A writing statement whose row exceeds the limit fails, and its write
     stays committed.** Against a running graph server, the statement
     `CREATE (m:Marker {k: 'oversized-row'}) RETURN reduce(s = 'x', i IN range(1, 24) | s + s) AS s`,
     whose one row carries a string of 16,777,216 characters and is therefore
     longer than the chunk reader's limit, sent through `rmp graph client`,
     exits 1, writes zero bytes to stdout, and writes on stderr the single-row
     line, its fixed part compared character for character. A read-back in a
     separate invocation, `MATCH (m:Marker {k: 'oversized-row'}) RETURN count(m)`,
     exits 0 and returns `1`: the write was committed before the row was
     returned, and the client's close did not undo it. The criterion is re-run
     whenever the pin moves (see
     [Received Result Ceiling](#received-result-ceiling), rules 4 and 7, and
     [Dependency Maturity Risk](#dependency-maturity-risk), mitigation 3).


## See Also

- CLI command contract for `graph` → `COMMANDS.md § Graph Management`
- Graph query result JSON and property-type mapping → `DATA_FORMATS.md § Graph Query Result`
- Query plan JSON for a statement written with an `EXPLAIN` or `PROFILE` prefix → `DATA_FORMATS.md § Graph Plan Node`
- The JSON shape of the write counters, their key set, and the rules that omit a zero and omit the block → `DATA_FORMATS.md § Graph Query Counters`
- Standard input as a Cypher source → `DATA_FORMATS.md § Input`
- The sibling standard-input rule for the comment body, whose cap counts characters rather than bytes → `COMMANDS.md § Comment Body Input Source and Precedence`
- GoGraph integration, directory layout, error handling → `ARCHITECTURE.md`
- The required Go version, and the version floor the GoGraph dependency contributes to it → `BUILD.md § Go Toolchain`
- Store serialisation, recovery, server-to-server lock contention, and the checkpoint trade-off → `IMPLEMENTATION.md § Graph Store Concurrency`
- The value of the statement time budget, the evidence for it, and the web graph data endpoint's own handling of a statement it cuts → `WEB.md § Graph Query Time Budget`
- Graph statements submitted through the web interface, the client it reaches them with, and what it answers when no server is running → `WEB.md § Knowledge Graph from the GoGraph Store`
- Help skeleton and AI-help entry for `graph` → `HELP.md`
- CLI contract for `graph serve` and `graph client`, every flag and every failure → `COMMANDS.md § Graph Management`
- The exit codes each of the two subcommands can return, and the packages that implement them → `ARCHITECTURE.md § Exit Codes of the Graph Server and Client`
- The shape of the client's stdout, and the mapping that makes the values it publishes exactly the engine's → `DATA_FORMATS.md § Graph Client Result`
- Where the web endpoint's HTTP answer differs from the client's exit code for the same condition → `WEB.md § Knowledge Graph from the GoGraph Store`
- The timestamp every log record carries, and which output the UTC rule binds → `DATA_FORMATS.md § Dates - ISO 8601 with UTC`
- The sibling long-lived surface's logger, on the same rule and the same handler → `WEB.md § Logger Configuration`
