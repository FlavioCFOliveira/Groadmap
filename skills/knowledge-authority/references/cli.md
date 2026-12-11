# `rmp graph` — CLI contract

Everything this skill may touch on the `rmp` CLI. All other `rmp` commands are
**out of scope**: `task`, `sprint`, `backlog`, `stats`, `audit` and `roadmap`
belong to the `roadmap-manager` skill, and `web` to neither skill.

Baseline: **Groadmap v1.23.0, graph engine GoGraph v0.19.0** (released 1.23.0
binaries use GoGraph v0.19.0, and released 1.19.0 to 1.22.0 binaries GoGraph
v0.17.2; `go version -m "$(command -v rmp)" | grep GoGraph`
names a binary's engine). The binary's own machine-readable contract is
`rmp --ai-help`; run it whenever this reference and observed behaviour disagree —
**the binary is the source of truth**. Setting `AI_AGENT=1` makes every invocation
print a one-line hint to stderr pointing at `--ai-help`; every failure appends the
same hint whatever `AI_AGENT` holds, so read the `Error:` line by pattern
(`grep '^Error:'`), never by position.

## The shape of the thing

```
rmp graph serve  -r <roadmap> [--socket <path>]
rmp graph client -r <roadmap> [-q <cypher>] [--socket <path>]
```

**Two subcommands, and the graph is reached through nothing else.** `serve` is the
only process that opens the store; `client` is the only way to run a statement.
With nothing listening, `client` fails and opens nothing — there is no fallback
path into the store.

> **The six old subcommands are gone.** `create`, `query`, `update`, `delete`,
> `search` and `execute` were subcommands of `rmp graph`; each is now an
> unresolved subcommand and exits **127**. Any script or document still invoking
> them is broken, silently in the sense that 127 is easy to mistake for a missing
> binary.

### Flags

| Flag | Applies to | Notes |
|---|---|---|
| `-r`, `--roadmap <name>` | both | **Required.** The exact name of an existing roadmap directory, letter case significant; no character set or length limit. Missing → exit 3; a name that is `.`, `..`, begins with `.`, or holds `/`, `\`, NUL, a control character or invalid UTF-8 → exit 6; no directory of exactly that name → exit 4. |
| `-q`, `--query <cypher>` | `client` | The statement. **When absent it is read from stdin.** Neither → exit 2. |
| `--socket <path>` | both | The path `serve` binds and `client` connects to. Default `~/.roadmaps/<name>/graph.sock` on both, so a server started without it is reached without it. An empty value → exit 2. |
| *(any flag twice)* | both | No flag is repeatable, under any spelling → exit 2. |
| `-h`, `--help` | both | Per-subcommand help. |

Resolve `roadmap` and `socket` from the project's `.rmp` — see SKILL.md
§ Configuration.

## `serve`

Opens the graph once, holds it and its **exclusive advisory store lock** for the
life of the process, and answers statements over a Unix domain socket. The
protocol is **Bolt version 5**, served by the graph engine's own server; rmp
defines no protocol of its own.

- **Long-lived.** It does not complete and exit. It runs until SIGINT (Ctrl+C) or
  SIGTERM, then drains work in flight, shuts down, **checkpoints**, releases the
  lock, removes its socket, and exits 0.
- **Startup output:** `{"socket": "<absolute path>"}`, written once when bound.
  That line is the signal that clients may proceed. Per-statement results go to
  the client that asked, never to this stdout.
- **Creating a graph is a side effect of serving one.** Against a roadmap that has
  never had a graph, `serve` creates `~/.roadmaps/<name>/graph/` (mode 0700) and
  serves it empty. A `serve` refused for any other reason creates nothing.
- **One server per roadmap.** A second `serve` on the same roadmap cannot take the
  store lock, fails **exit 1**, and leaves the first server's socket untouched.
  It does **not** queue.
- **It runs no statement of its own** and never touches the roadmap's SQLite
  `project.db`.
- **Security is the filesystem and nothing else.** The socket is mode 0600 (set
  explicitly, not left to umask) inside a 0700 directory; the server
  authenticates nobody. Anyone who can open the socket can read, write, delete
  and re-schema that graph. Startup logs two warnings — `NoAuthHandler` and no
  TLS — which are expected for a local socket, not faults.
- **No network.** A Unix domain socket only; no port is bound, on loopback or
  anywhere.
- **The web interface cannot be given a socket.** It resolves the derived path,
  so a server on a custom `--socket` leaves it unable to reach the graph — and it
  will also fail against the running server's lock. (The `web` command itself is
  outside this skill's scope.)
- **The roadmap cannot be removed while its server runs** (the removal is
  refused with exit 6), which is one more reason to stop a server you started.

### Socket path length

The path must fit the platform's `sockaddr_un`. Exceeding it is exit 1 with a
message that names the limit:

```
Error: graph server error: socket path is too long: /private/tmp/…/kgprobe.sock
is 120 bytes and this platform allows at most 103. Use --socket to name a
shorter path.
```

**Measured on Linux at rmp 1.19.0 (GoGraph v0.17.2): 107 bytes for `client`.
`serve` binds a staging path first, so its bound is 107 less (18 − the length
of the path's final component) when that component is shorter than 18 bytes:
99 bytes for a path ending in `graph.sock` — the derived default included — and
95 for one ending in `x.sock`; a final component of 18 bytes or more leaves it
at 107.** macOS gave 103 bytes on an earlier build and was not re-measured. The
two ends need not agree, so a path that a client accepts can still be too long
for the server. Believe the message over any remembered number.

## `client`

Sends **exactly one** Cypher statement and prints what comes back.

- **It reads and writes alike, and nothing examines the statement.** A statement
  that creates, changes, deletes or alters the schema is executed and committed.
  There is no operation-class check and no read-only subcommand.
- The statement comes from `--query`, or from **stdin** when that flag is absent.
  Prefer stdin for multi-line statements or ones with shell metacharacters.
- **It requires a server.** It resolves the socket and, with nothing listening,
  exits **1** (`no graph server is listening on <socket>`), writes nothing to
  stdout, and leaves the graph directory byte-identical. A stale socket file from
  a killed server is the same condition as no socket.
- **A retriable serialisation conflict is not an error and is not printed.** Two
  clients writing the same nodes at once is ordinary; the losing statement
  committed nothing and is re-sent under the retry policy. A failure is reported
  only once that policy or the time budget is exhausted.
- **A 5-second statement time budget** is enforced by the server. A statement
  cancelled for exceeding it **writes nothing** and exits 1 — narrow it, or split
  it. The client keeps a later deadline purely as a backstop. A **write** cut by
  the budget can take longer to roll back than that backstop allows, and the
  client then reports `did not answer within 7.5s; the statement's outcome is
  unknown` instead of the budget line (measured at rmp 1.19.0, GoGraph v0.17.2,
  on a cut Cartesian-product `CREATE`, which left no element behind). Verify such
  a write with a labelled read once the rollback is over.
- **`CALL { … } IN TRANSACTIONS [OF n ROWS]` is not atomic.** Each batch
  commits as its own transaction. A failed batch rolls back that batch only and
  stops the statement; the batches before it stay committed and durable, and the
  statement is **never retried**, not even after a serialisation conflict. It
  exits 1 with `Error: graph engine error: graph batched write stopped before
  completing and was not retried; N batch(es) committed before the failure
  remain committed. Read the graph back before running the statement again:
  <engine diagnostic>`, and the engine diagnostic names the batch that failed.
  The engine reports the number for every cause of failure, so this is the line
  written; the alternative line, `some batches may have been committed before
  the failure, and their number is unknown`, is only a fallback for a diagnostic
  the client cannot parse. Measured (GoGraph v0.19.0): 25 rows in batches of 10
  with a type-constraint violation at row 15 left exactly the first 10 nodes and
  reported `1 batch(es) committed before the failure remain committed. … failed
  in batch 2, which was rolled back; …`. Read the graph back before running it
  again.
- **Maximum statement length 1048576 bytes** → exit 6. Exit 6 has exactly one
  other cause: a `-r` value that breaks the roadmap-name character rule, which
  either subcommand refuses with exit 6 before it does anything else.

## Output (stdout JSON)

| Case | Shape |
|---|---|
| Produces result columns | `{"columns":[…], "rows":[[…],…]}` |
| Produces none | `{"ok": true}` |
| `EXPLAIN` prefix | adds `"plan": <plan node>`; **always** the columns shape |
| `PROFILE` prefix | adds `"profile": <plan node>`; never both plan and profile |
| Changed the graph | adds `"counters": {…}` |

**A point is a JSON object** wherever it appears (cell, property, list element):
`{"srid":…,"x":…,"y":…}`, plus `"z"` for a three-dimensional point — a
two-dimensional point has no `z` member at all. Measured:
`RETURN point({x: 1.5, y: -2})` → `{"srid": 7203, "x": 1.5, "y": -2}`;
`point({longitude: 12.5, latitude: 55.25, height: 30})` →
`{"srid": 4979, "x": 12.5, "y": 55.25, "z": 30}`. A returned map with the same
members prints identically.

Errors go to **stderr as plain text**, not JSON. Parse stdout for results; read
stderr on non-zero exit.

### The `counters` block

Present **only when the statement changed the graph**; a zero counter is left
out, and a statement that changed nothing — every read, a `MERGE` that matched, a
`DELETE` matching no row — carries **no `counters` key at all**.

`nodesCreated`, `nodesDeleted`, `relationshipsCreated`, `relationshipsDeleted`,
`propertiesWritten`, `labelsAdded`, `labelsRemoved`, `indexesAdded`,
`indexesRemoved`, `constraintsAdded`, `constraintsRemoved`.

**This block is the skill's write oracle.** `nodesCreated > 0` on a `MERGE` that
should have matched an existing node is the pattern-`MERGE` duplication trap
firing — see SKILL.md. Read it on every write.

`DROP INDEX … IF EXISTS` and `DROP CONSTRAINT … IF EXISTS` on an object that does
not exist return `{"ok":true}` with no counters (measured at rmp 1.19.0,
GoGraph v0.17.2).

### `EXPLAIN` / `PROFILE`

`EXPLAIN` runs nothing and reports the plan the engine would run; `PROFILE` runs
the statement and reports what the run measured. **A `PROFILE` of a writing
statement performs the write** — once, committed, with its `counters` after the
`profile` member — so it is no way to inspect a write safely; use `EXPLAIN` for
that. Plan nodes carry `operator`,
optional `detail`, `estimatedRows` and `estimatedRowsSource`; a profile adds
`rows`, `timeNs` and `dbHits` per operator (and `rowsRemovedByFilter` on a
filter).

```json
{"operator":"Project","children":[
  {"operator":"NodeByIndexSeek","detail":"seek=\"k7\"","rows":0,"timeNs":41,"dbHits":0}]}
```

The operators that decide an index question: **`NodeByLabelScan`** under a filter
(`Filter` or `ColumnarFilter`; no usable index) versus **`NodeByIndexSeek`** (hash
index), **`NodeByIndexRangeScan`** (`btree` or `bsi` index) and
**`DirectedRelationshipIndexSeek`** (relationship property index). Without a
lookup index, `MATCH ()-[r:T]->()` plans `AllNodesScan` + `Expand`. With one, a
match that filters on a property of `r` that no property index serves (for
example `WHERE r.w > 1`) plans `DirectedRelationshipTypeScan`; a bare
`MATCH ()-[r:T]->()`, and `MATCH (a)-[r:T]->(b)`, still plan
`AllNodesScan` + `Expand` (measured on GoGraph v0.18.0 and v0.19.0).

## Schema DDL — the measured support matrix

`client` runs schema statements and listings like any other. What the engine
actually accepts was probed directly against GoGraph v0.19.0; **every unsupported
form fails with exit 1**, most of them with a message naming what is not
supported.

### Indexes

| Form | Result |
|---|---|
| `CREATE INDEX <n> FOR (x:L) ON (x.p)` | **supported** → `indexesAdded: 1`, `type: hash` |
| `CREATE INDEX <n> FOR ()-[r:R]-() ON (r.p)` (also `->` / `<-`) | **supported** → `entityType: RELATIONSHIP`; an unnamed one is named `<type>_<prop>_rel_<kind>` |
| `CREATE LOOKUP INDEX [<n>] FOR ()-[r]-() ON EACH type(r)` | **supported** → `type: lookup`; unnamed → `rel_type_lookup` |
| `CREATE INDEX <n> IF NOT EXISTS FOR …` | supported; no-op returns `{"ok":true}` with no counters |
| `DROP INDEX <n>` / `DROP INDEX <n> IF EXISTS` | **supported** → `indexesRemoved: 1`; `IF EXISTS` on an absent index returns `{"ok":true}` with no counters |
| `SHOW INDEXES` | supported → columns `name, state, type, entityType, labelsOrTypes, properties` |
| `… OPTIONS {indexType:'btree'}` | supported → `type: btree`; node equality and range plan `NodeByIndexRangeScan`; on a relationship property, equality plans `DirectedRelationshipIndexSeek` and a range plans a type scan |
| `… OPTIONS {indexType:'bsi'}` on a node property | supported → `type: bsi`; for integer properties; equality and range plan `NodeByIndexRangeScan` (`detail` ends `(bsi)`) |
| `… OPTIONS {indexType:'bsi'}` on a relationship property | **rejected**, exit 1 — "indexType 'bsi' is supported for node indexes only" |
| any other `indexType` | **rejected**, exit 1 — "want 'hash', 'btree' or 'bsi'" |
| composite `ON (x.a, x.b)` | **rejected**, exit 1 — "composite indexes (multiple properties) are not supported" |
| `CREATE LOOKUP INDEX … FOR (n) ON EACH labels(n)` | **rejected**, exit 1 — "the node-label lookup index is built in" |
| `CREATE TEXT\|RANGE\|POINT\|FULLTEXT INDEX …` | **parse error**, exit 1 — not in the grammar |

Measured with an index on `Seed.key`: `MATCH (n:Seed {key:'k7'})` plans
`NodeByIndexSeek` with a hash index, while `WHERE n.key > 'k1'` plans
`NodeByLabelScan` + a filter. **A range predicate needs a `btree` (or, on an
integer node property, a `bsi`) index**; with one, `WHERE n.n > 290` plans
`NodeByIndexRangeScan` with `range=290..+inf`.

### Constraints

| Form | Result |
|---|---|
| `CREATE CONSTRAINT <n> FOR (x:L) REQUIRE x.p IS UNIQUE` | **supported** → type `UNIQUE` |
| `CREATE CONSTRAINT <n> FOR (x:L) REQUIRE x.p IS NOT NULL` | **supported** → type `NOT_NULL` |
| `CREATE CONSTRAINT <n> FOR (x:L) REQUIRE x.p IS :: <TYPE>` (or `IS TYPED <TYPE>`) | **supported** → type `PROPERTY_TYPE`, enforced on every later write; a node without the property passes |
| `… IF NOT EXISTS` | supported; no-op returns `{"ok":true}` |
| `DROP CONSTRAINT <n> [IF EXISTS]` | supported |
| `SHOW CONSTRAINTS` | supported → columns `name, type, entityType, labelsOrTypes, properties, propertyType`; `propertyType` is the required type, `null` for the other kinds |
| composite `REQUIRE (x.a, x.b) IS NODE KEY` | **rejected**, exit 1 — "composite constraints (multiple properties) are not supported" |
| relationship `FOR ()-[r:R]-() REQUIRE …` | **rejected**, exit 1 — "relationship constraints are not supported" |
| `ASSERT exists(x.p)` | **parse error**, exit 1 — `expected "REQUIRE"` |

**Every constraint is enforced.** After creating it, a violating write is
rejected:

```
Error: graph engine error: … constraint violation: UNIQUE constraint on
(Probe).key: value "a" already exists
Error: graph engine error: … constraint violation: PROPERTY TYPE constraint on
(Seed).n: value of type FLOAT is not INTEGER
```

A UNIQUE constraint also creates a **backing index** that appears in
`SHOW INDEXES` as `__uniq__<Label>.<prop>` — with **empty** `labelsOrTypes` and
`properties`, a reporting quirk. Do not mistake it for a stray index and drop it.

### Schema failure classes

- A duplicate `CREATE`, a `DROP` of something absent, an unsupported definition,
  and a `CREATE CONSTRAINT` the existing data violates all exit **1**, not 6 —
  whether an object exists is knowable only inside the graph. Write
  `IF NOT EXISTS` / `IF EXISTS` to make it a silent no-op instead.
- **`SHOW` needs exactly one space.** `SHOW  INDEXES` is a parse error (exit 1),
  and the message names `SHOW` rather than the spacing.
- **There is no `ALTER INDEX`.** Changing one is `DROP` then `CREATE` — two
  invocations, not atomic; the index is absent between them.

### One statement per invocation — a silent trap

The schema parser **stops when its grammar is satisfied and discards whatever
follows, without an error and without a notification.** Verified:

```bash
# The index IS created; the SET NEVER RUNS; exit 0 and {"ok":true}
rmp graph client -r "$R" --query \
  "CREATE INDEX trail_ix FOR (n:Probe) ON (n.name) MATCH (m:Probe) SET m.touched=true"
# -> {"ok":true,"counters":{"indexesAdded":1}}
# and afterwards: count of nodes with m.touched -> 0
```

Issue the two statements as two invocations.

## Exit codes

| Code | Meaning in the graph context |
|---|---|
| 0 | Success |
| 1 | **`serve`:** the store could not be created/opened/recovered, a store in an earlier on-disk format could not be backed up before its conversion, its lock could not be taken, or the socket could not be bound (including a path too long). **`client`:** no server listening; a Cypher parse or execution error; a statement cancelled for exceeding the 5s budget (which wrote nothing); a `CALL { … } IN TRANSACTIONS` that stopped after committing some batches. **Either:** a server unreachable through the socket. |
| 2 | No query supplied (no `-q`, empty stdin); `--socket` with an empty value; a positional argument was given; an unrecognised flag; a flag given twice |
| 3 | No roadmap selected (`-r` missing) |
| 4 | Roadmap not found |
| 6 | Exactly two causes: **`client` only**, a statement longer than 1048576 bytes; **either**, a `-r` value that breaks the roadmap-name character rule. It no longer signals an operation-class mismatch. |
| 127 | Unknown subcommand — including every one of the six removed ones |

## Storage & side effects

- The graph lives at `~/.roadmaps/<name>/graph/`, created on first `serve` with
  mode 0700. It holds `write.lock` (rmp's store lock) and the engine's own files:
  `wal.control` (the write-ahead log's control file), `wal.d/` (the log's
  segments), `wal` (a one-record stub, or a sealed single-file log awaiting its
  first fold), `wal.lock` (the log writer's lock), and `snapshot/` (present after
  the first write). The listing is not exhaustive, and every format inside
  `graph/` but `write.lock` belongs to the engine.
- **A one-way format conversion, with a temporary backup.** A store written in
  any earlier on-disk format — the single-file log of builds older than GoGraph
  v0.16.0 (no `wal.control`), or the earlier relationship-property format, which
  the GoGraph v0.17.2 builds of released rmp 1.19.0–1.22.0 write — is
  converted by the engine during the first open by a newer `serve`. Before that
  open, `serve` copies the store to `~/.roadmaps/<name>/graph-backup-<T>/`
  (`<T>` is a UTC instant, `YYYYMMDDTHHMMSSZ`) and logs the path on stderr. The
  engine's conversion of a store in the earlier relationship-property format
  logs one record of its own on stderr (`recovery: migrated a store written
  before the single edge-property format …`, at level `INFO`, or `WARN` when
  the engine counted relationship pairs whose converted state may differ from
  what the earlier engine read; neither level fails the start). Once the conversion succeeds, the same start removes the backup and
  logs that it did. After that no `rmp` command can return the store to the older format, and
  an older build refuses it with a **misleading** detail — measured: a GoGraph
  v0.17.2 build over a store a v0.18.0 build had converted exits 1 with
  `graph store unavailable: wal: control file is corrupt`, although nothing is
  damaged. When the conversion or the open fails, the backup is **kept**, its
  path is logged, and `serve` exits 1; a backup that cannot be completed leaves
  the store unconverted and `serve` exits 1 with
  `graph store backup failed; the store was not migrated: <detail>`. A
  `graph-backup-<T>/` left behind is never read or removed by a later `rmp`
  command — removing it, or restoring it by hand for an older build, is the
  operator's decision. A `graph-backup-<T>.partial/` is an incomplete copy, never
  a backup.
- **A second one-way change, with no backup.** A GoGraph v0.19.0 build rewrites
  the snapshot's `edgehandles.bin` in a newer format (version 5) at the first
  checkpoint (fold) after a write; opening or reading a store rewrites nothing.
  No conversion is detected and no backup is taken. From that fold on, a
  GoGraph v0.18.0 build refuses the store with exit 1 and a **misleading**
  detail, although nothing is damaged — measured: `graph store unavailable:
  recovery: snapshot open: snapshot: directory corrupted: snapshot:
  edgehandles.bin corrupted: unsupported version 5`. A store a v0.19.0 build has
  only read still opens on v0.18.0. No `rmp` command rewrites the file in its
  earlier version.
- The roadmap's SQLite `project.db` is **never** touched by graph commands.
- `serve` binds `~/.roadmaps/<name>/graph.sock` (mode 0600) and removes it on
  shutdown; it writes to the store's write-ahead log and `snapshot/` on behalf of
  the statements clients send.
- `client` opens no store, takes no lock, and creates no directory.
- Writes are durable independently of the server's lifetime: each is committed
  before its acknowledgement returns, and shutdown checkpoints. While no server
  runs the graph is **unreachable, not empty**.

## Canonical examples

```bash
R=myproject

# Start the server (long-lived — background it, wait for the socket line)
nohup rmp graph serve -r "$R" > /tmp/kg-$R.log 2>&1 &
grep -q '"socket"' /tmp/kg-$R.log   # poll until true

# Read
rmp graph client -r "$R" --query "MATCH (n:Package) RETURN n.path, n.importPath"

# Read via stdin (multi-line / special characters)
echo "MATCH (n) UNWIND labels(n) AS l RETURN l, count(*) AS c ORDER BY c DESC" \
  | rmp graph client -r "$R"

# Write, and read the counters
rmp graph client -r "$R" --query \
  "MERGE (s:Spec {path:'docs/cypher.md'}) ON CREATE SET s.title='Cypher'"

# Traversal (no special subcommand — it is just a statement)
rmp graph client -r "$R" --query \
  "MATCH (a:Package)-[:CONTAINS*1..3]->(b:Package) RETURN DISTINCT b.path"

# Schema
rmp graph client -r "$R" --query "SHOW INDEXES"
rmp graph client -r "$R" --query "CREATE INDEX spec_path IF NOT EXISTS FOR (n:Spec) ON (n.path)"

# Plan and measurement
rmp graph client -r "$R" --query "EXPLAIN MATCH (n:Spec {path:'docs/cypher.md'}) RETURN n.title"
rmp graph client -r "$R" --query "PROFILE MATCH (n:Spec {path:'docs/cypher.md'}) RETURN n.title"

# Stop the server (checkpoints, releases the lock, removes the socket)
kill -TERM "$(pgrep -f "rmp graph serve -r $R")"
```

## Cypher dialect notes (measured, GoGraph v0.19.0)

- **Subqueries:** `CALL { WITH x … RETURN … }` (import variables with a leading
  `WITH`; the `CALL (x) { … }` scope form is a parse error), and `COLLECT { … }`,
  `COUNT { … }` and `EXISTS { … }` expressions all work.
- **`CALL { … } IN TRANSACTIONS [OF n ROWS]`** works, and is not atomic — see
  `client` above.
- **Dynamic property keys:** `SET n[k] = v` and `REMOVE n[k]`, on nodes and
  relationships, with `k` a string expression; `n[k]` also reads.
- **Planner hints:** `USING INDEX n:L(p)` and `USING SCAN n:L` are honoured
  (`EXPLAIN` shows the hinted operator). A hint no predicate can serve is
  refused, exit 1, with `SemanticError.InvalidHint`.

- **`||` concatenates** two strings or two lists (GoGraph v0.19.0; a parse
  error on earlier engines): `'Neo' || '4j'` → `"Neo4j"`, `[1,2] || [3,4]` →
  `[1,2,3,4]`. A `null` operand yields `null`. It converts nothing: any other
  operand pair exits 1 with `InvalidArgumentType: operator "||" expects two
  Strings or two Lists, got String and Integer`.
- **`+` with a string and a non-string scalar concatenates** through
  `toString()` (GoGraph v0.19.0; `null` on earlier engines): `'t' + 1` →
  `"t1"`, `1.5 + 't'` → `"1.5t"`, `'t' + true` → `"ttrue"`,
  `'d' + date('2024-01-02')` → `"d2024-01-02"`. A `null`, map, node,
  relationship, path or point operand still yields `null`, and string + list
  still prepends to the list (`'t' + [1,2]` → `["t",1,2]`).
- **Stricter argument checks** (GoGraph v0.19.0), each exit 1:
  - A temporal constructor map (`date()`, `localtime()`, `time()`,
    `localdatetime()`, `datetime()`) refuses a key outside its component
    groups with `ArgumentError: InvalidArgumentValue` — e.g.
    `date({year:2024, month:1, day:2, hour:3})` → `date(): hour is not
    supported for Date`, `date({year:2024, Month:1})` → `no such temporal
    component: Month`.
  - `duration()` refuses a non-numeric map component; the client then shows
    only `An internal error occurred. See server logs for details (session:
    …)`, and the server's stderr names the cause (`duration() argument 0: got
    String, want Integer or Float for component days`). `quarters` is accepted
    (`duration({quarters:1})` → `"P3M"`); an unparsable duration string still
    yields `null`.
  - A list comprehension, quantifier (`any`, `all`, `none`, `single`) or
    `reduce` over a non-list source fails: at compile time with
    `SyntaxError.InvalidArgumentType` when the source is known not to be a
    list (`[x IN 5 | x]`, or a variable bound to a scalar literal), otherwise at
    run time with `InvalidArgumentType: the iteration source of … must be a
    List, got Integer` (e.g. over a scalar property). A `null` source still
    yields `null`.
- `CALL db.labels()` and `CALL db.relationshipTypes()` work and are the cheapest
  label/edge-type inventory.
- `MATCH … MATCH …` (two separate clauses) is accepted and is the prescribed way
  to link existing nodes.
