# Implementation Specification

This file contains the implementation strategies that support the contracts defined in `ARCHITECTURE.md` (system design), `DATABASE.md` (schema and queries), and `MODELS.md` (domain models). It covers concurrency, caching, and performance. Any change to these areas must be reflected here before implementation, so that the strategy stays in sync with the contracts it supports.

## Table of Contents

- [Database Connections](#database-connections)
  - [Entry Point](#entry-point)
  - [DSN Construction](#dsn-construction)
  - [Where Each PRAGMA Is Applied](#where-each-pragma-is-applied)
  - [Transaction Lock Mode](#transaction-lock-mode)
  - [Read-Only Connections](#read-only-connections)
- [Concurrency Model](#concurrency-model)
  - [WAL Mode](#wal-mode)
  - [Connection Pooling](#connection-pooling)
  - [Busy Timeout](#busy-timeout)
  - [Retry Logic](#retry-logic)
  - [Safe Concurrent Patterns](#safe-concurrent-patterns)
  - [Anti-Patterns to Avoid](#anti-patterns-to-avoid)
  - [Race Condition Testing](#race-condition-testing)
- [Query Caching](#query-caching)
- [Graph Store Concurrency](#graph-store-concurrency)
- [Performance Considerations](#performance-considerations)
- [See Also](#see-also)

## Database Connections

Every roadmap database is opened by `internal/db`, and only by `internal/db`. This
section is the contract for how a connection is established: the entry point, the
form of the DSN, and which settings travel in the DSN rather than being executed
against an already-open connection. `BUILD.md § SQLite Driver Rules` governs the
driver version itself.

### Entry Point

Databases MUST be opened with `sqlite.NewConnector(dsn)` followed by
`sql.OpenDB(connector)`, never with `sql.Open("sqlite", dsn)`.

`NewConnector` returns a `driver.Connector` backed by the same driver the package
registers as `"sqlite"`, so a connection it opens is identical to one `sql.Open`
would have opened. What differs is when a bad DSN is reported. `sql.Open` only
looks up the registered driver; because `modernc.org/sqlite` deliberately does not
implement `driver.DriverContext`, the DSN is not examined there at all, and a
defect in it surfaces later, from whichever query first forces the pool to dial.
`NewConnector` checks what can be checked without touching the filesystem — that
the query string parses, and that the `vfs` parameters do not conflict — so the
error is attributed to opening the database, which is where it belongs. Values
that require an open database, such as an out-of-range PRAGMA value, are still
reported when the connection is made.

Neither function connects, so the connection-pool settings below keep their
meaning and are applied to the returned `*sql.DB` exactly as before.

### DSN Construction

The DSN MUST be a SQLite `file:` URI with the database path percent-encoded. It
MUST NOT be built by concatenating the path with a `?` and a query string.

The reason is that the driver splits a DSN at the first `?` and, when the string
is not prefixed with `file:`, treats everything before it as the filename and
everything after it as driver parameters. A path containing `?` therefore opens a
different file from the one intended and feeds its own tail to the parameter
parser — which, since the driver gained validated shorthand keys, can disable
foreign-key enforcement or downgrade `synchronous` on a connection the application
believes it configured itself. Percent-encoding the path removes the possibility:
no character in a path can terminate the path component or introduce a parameter.

The construction follows <https://www.sqlite.org/uri.html>:

1. Convert every `\` to `/`. This matters only on Windows.
2. Prepend `/` when the path begins with a drive letter, so a Windows path becomes
   `/C:/Users/...`.
3. Percent-encode the result and emit it as the path component of a `file:` URI.

The driver passes `SQLITE_OPEN_URI` and, for a `file:`-prefixed DSN, hands the
whole string to SQLite rather than truncating it, so SQLite decodes the path
itself. Query parameters SQLite does not recognise are passed through to the VFS
and ignored, so the driver's own parameters are inert to it.

### Where Each PRAGMA Is Applied

A PRAGMA is connection-scoped or database-level, and that determines where it is
set. Setting a connection-scoped PRAGMA with a one-shot `Exec` is a defect: it
configures whichever single pooled connection services that call and leaves the
others on the SQLite defaults, so referential integrity or lock-waiting silently
depends on which connection a query lands on.

| PRAGMA | Scope | Applied | Value |
|--------|-------|---------|-------|
| `busy_timeout` | Connection | DSN, `_busy_timeout` | `10000` |
| `foreign_keys` | Connection | DSN, `_foreign_keys` | `1` |
| `query_only` | Connection | DSN, `_query_only` | `1`, read-only opens only |
| `journal_mode` | Database | One `Exec` after opening | `WAL` |

Connection-scoped PRAGMAs MUST be carried in the DSN using the driver's validated
shorthand keys, not the verbatim `_pragma=name(value)` form. `_pragma` values are
executed as written and are not validated, and they are the one parameter class
that can still fail partway through a DSN, leaving the settings ahead of the
failure already applied. The shorthand keys are validated against a fixed accepted
set before any parameter is applied, and are applied in an order the driver fixes
— `_busy_timeout` first, `_query_only` last — independent of the order they are
written in.

Only the primary key names are used. Each of these keys has an alias (`_fk`,
`_timeout`), and when a key and its alias both appear the alias wins; supplying
both is therefore a trap and is forbidden.

`journal_mode` is database-level: WAL is recorded in the file header, survives
reopening, and applies to every connection, so it is set once with a single `Exec`
after the database is opened and MUST NOT be carried in the DSN.

**The one exception to foreign-key enforcement: a table-rebuild migration.** Every
connection enforces foreign keys, with one bounded exception. A migration that
rebuilds a table (`DATABASE.md § Table Rebuild Procedure`) switches enforcement off
on one dedicated connection that it holds for its whole duration, because dropping
a referenced table with enforcement on fires its `ON DELETE CASCADE` actions and
deletes the rows the migration preserves. The exception is bounded in three ways:

- **One connection.** Only the connection that runs the rebuild has enforcement
  off. Every other connection of the pool keeps the DSN setting, and no statement
  outside the migration runs on the dedicated connection while enforcement is off.
- **The migration's duration.** Enforcement is switched off with
  `PRAGMA foreign_keys = OFF` immediately before the migration's transaction
  begins, and switched back on with `PRAGMA foreign_keys = ON` immediately after it
  ends, whether it committed or rolled back. The PRAGMA cannot act inside a
  transaction, which is why these two statements stand outside it.
- **Verified both ways.** `PRAGMA foreign_keys` is read back after each switch. A
  read that does not return `0` after the first switch stops the migration before
  it changes anything. A failed restoration, or a read that does not return `1`
  after it, closes and discards the connection instead of returning it to the
  pool.

`PRAGMA foreign_key_check` returning no row is a condition of the migration's
`COMMIT`, so the references that enforcement did not check during the rebuild are
checked before anything becomes durable.

### Transaction Lock Mode

A read-write open MUST carry the driver DSN parameter `_txlock=immediate`, so
every transaction begun with `BeginTx` on a read-write connection issues
`BEGIN IMMEDIATE`. The parameter is not a PRAGMA: it sets the statement the
driver issues to begin a transaction. The driver validates its value against the
set `deferred`, `immediate` and `exclusive`, and refuses the open on any other
value. A transaction requested with `sql.TxOptions{ReadOnly: true}` is begun with
a plain `BEGIN` whatever the parameter says.

A read-only open (`_query_only=1`, see
[Read-Only Connections](#read-only-connections)) MUST NOT carry `_txlock`, and
its transactions keep SQLite's default `DEFERRED` mode. An `IMMEDIATE` begin takes
the write lock, so on a connection that never writes it would only block the
writers for the length of every read.

**Rationale.** A `DEFERRED` transaction takes no lock at `BEGIN`; it takes a read
lock at its first read and tries to take the write lock at its first write. When
a transaction that has already read tries that upgrade while another connection
holds the write lock, SQLite returns `SQLITE_BUSY` at once and does not invoke the
busy handler, because waiting could not succeed while the transaction keeps what
it has already read; this is SQLite's deadlock avoidance. `busy_timeout` therefore does not apply at that
point, and the failure reaches the retry policy directly. An `IMMEDIATE`
transaction takes the write lock at `BEGIN`, before it has read anything, and the
busy handler does apply there, so a contended begin waits within `busy_timeout`
for the other writer to commit instead of failing. See
<https://www.sqlite.org/lang_transaction.html> and
<https://www.sqlite.org/c3ref/busy_timeout.html>.

### Read-Only Connections

The web interface opens databases read-only. Such a connection carries
`_query_only=1` in addition to the connection-scoped PRAGMAs above, and does not
carry `_txlock` (see [Transaction Lock Mode](#transaction-lock-mode)), so the SQLite
engine itself rejects every write — schema change, row mutation, and audit insert
alike — rather than relying on the calling code to refrain from writing. A
read-only open also runs no migrations, since DDL is a write. `journal_mode` is
not set on these connections: it is a write, and the database is already in WAL
mode from creation. `WEB.md § Read-Only Data Flow` states the requirement this
serves.

## Concurrency Model

Groadmap uses SQLite as its database backend with a carefully designed concurrency model for safe concurrent access.

### WAL Mode

Groadmap enables SQLite's Write-Ahead Logging (WAL) mode for better concurrency:

```sql
PRAGMA journal_mode = WAL;
```

WAL mode provides:
- **Readers don't block writers**: Multiple readers can access the database while a writer is active
- **Writers don't block readers**: Readers see a consistent snapshot of the database
- **Better performance**: Especially for read-heavy workloads

It is set once per database rather than per connection; see
[Where Each PRAGMA Is Applied](#where-each-pragma-is-applied).

### Connection Pooling

Groadmap is a single-user CLI tool, so the connection pool is sized for low
resource usage and predictable behaviour rather than high read concurrency.

```go
db.SetMaxOpenConns(2)                    // One for reads, one for writes
db.SetMaxIdleConns(1)                    // Keep one warm connection
db.SetConnMaxLifetime(30 * time.Minute)  // Recycle connections every 30 min
db.SetConnMaxIdleTime(10 * time.Minute)  // Close idle connections after 10 min
```

**Rationale**:
- **MaxOpenConns(2)**: SQLite serialises writes; a CLI process rarely benefits
  from more than one reader plus one writer in flight.
- **MaxIdleConns(1)**: A single warm connection avoids re-handshake on the
  next command without holding extra file descriptors.
- **ConnMaxLifetime(30 min)**: Bounds the maximum age of a pooled connection
  so long-running CLI sessions do not accumulate stale state.
- **ConnMaxIdleTime(10 min)**: Releases unused connections to free resources.

**Note**: Write operations remain serialised at the SQLite level regardless of
pool size. WAL mode is enabled so readers do not block writers and vice versa.

### Busy Timeout

A busy timeout is configured to prevent immediate failures when the database is locked:

```sql
PRAGMA busy_timeout = 10000;  -- 10 seconds
```

It is connection-scoped and therefore carried in the DSN, so that it holds on
every pooled connection and not only on the one that would have serviced a
one-shot `Exec`; see [Where Each PRAGMA Is Applied](#where-each-pragma-is-applied).

SQLite waits under `busy_timeout` only where it invokes the busy handler. It does
not invoke it when a transaction that has already read tries to upgrade to a
write; [Transaction Lock Mode](#transaction-lock-mode) begins every read-write
transaction `IMMEDIATE` so that the wait happens at `BEGIN`, where the handler
applies.

### Retry Logic

**Groadmap has one retry policy, and one package owns the whole of it.** One
loop, one worst-case total wait, and a classifier the calling site supplies. A
caller never writes the loop, the sleep, or the attempt count out for itself:
three subsystems once did, two of them read the retry count as an attempt count,
and both waited four times where the policy promised five. The loop, and not the
constants, is therefore what is shared.

**What the policy does not have is a single delay shape.** It publishes two, and
each caller selects one. The two conditions this project retries are not the same
condition, and the delay that is right for one is wrong for the other:

| Shape | Delay before each retry | Retried under it |
|-------|-------------------------|------------------|
| **The fixed ladder** | The next rung of the ladder below, taken in order | A SQLite busy or locked error; a wait for the graph store's exclusive advisory lock |
| **Full jitter** | A duration drawn uniformly at random between zero and a ceiling, the ceiling doubling from 5ms and then held at 250ms | A retriable serialisation conflict, or a revoked snapshot, returned by a graph server under the one code the server gives both |

The two shapes share everything else: the loop, the wait ordering, the rule that
a caller supplies the classifier and nothing more, and the **maximum total wait
of 2500ms**. A shape is an entry point of the one package that owns retrying. It
is never a constant moved out of that package for one caller's benefit, and never
a private loop written beside it — a second loop is the defect that produced the
single-policy rule in the first place.

**The fixed ladder:**

- **Initial delay**: 100ms
- **Maximum delay**: 1000ms
- **Maximum retries**: 5 — retries only; the first attempt is not a retry
- **Maximum attempts**: 6 — one initial attempt plus at most five retries
- **Backoff pattern**: 100ms, 200ms, 400ms, 800ms, 1000ms — one wait before each retry
- **Maximum total wait**: 2500ms — 100 + 200 + 400 + 800 + 1000

**Attempts and Retries:**

"Maximum retries" counts the attempts made after the first one, so the number of
times the operation itself runs is one greater: at most six. This section states
both figures rather than the retry count alone, because an attempt count left to
the reader to derive is a figure that two implementations of the same policy can
disagree on without either of them contradicting the text.

**Wait Ordering:**

The implementation waits before each retry, and never after an attempt it does
not retry. The ordering governs both shapes. Rules 1, 3 and 4 hold verbatim
under either; rules 2 and 5 are written with the fixed ladder's values, and under
full jitter the delay before each retry is the draw described below, and the last
attempt is the one at which the total wait is spent, or the fortieth when the cap
is reached first, rather than the sixth:

1. The first attempt runs immediately, with no preceding wait.
2. Each retry is preceded by the next delay of the backoff pattern: 100ms before
   the first retry, then 200ms, 400ms, 800ms and 1000ms before the second, third,
   fourth and fifth.
3. An attempt that succeeds returns its result immediately; no further wait and
   no further attempt happen.
4. An attempt that fails with an error the Retry Conditions below exclude returns
   that error immediately, without waiting.
5. No wait follows the sixth attempt. An operation whose every attempt fails with
   a retryable error waits 2500ms in total and then fails; it does not wait again
   after its final failure.

**Retry Conditions:**
- Only retry on SQLite busy/locked errors (`database is locked`, `SQLITE_BUSY`)
- Do not retry on schema errors, constraint violations, syntax errors, or invalid input errors

For SQLite, the policy is a backstop, not the primary means of resolving write
contention. Concurrent writers wait for one another under `busy_timeout` at the
`BEGIN IMMEDIATE` of [Transaction Lock Mode](#transaction-lock-mode); a busy or
locked error reaches the retry policy only when that wait is exhausted or when
SQLite reports one at a point where it does not invoke the busy handler.

These conditions are the classifier of the SQLite caller. Every other caller
supplies its own and takes nothing else from this one: the graph store lock
retries on lock contention alone (see
[Write Contention and Recovery](#write-contention-and-recovery), rule 3), and the
graph client retries on the code a graph server gives a serialisation conflict
and a revoked snapshot alike, and on nothing else
(`GRAPH.md § Concurrency Inside the Server`, rules 3 and 4).

**Full jitter:**

- **Delay before each retry**: a duration drawn uniformly at random from the
  interval that runs from zero to the ceiling then in force. Zero is a possible
  draw and the ceiling is a possible draw.
- **Ceiling**: 5ms before the first retry, doubling before each subsequent one —
  5, 10, 20, 40, 80, 160ms — and then held at 250ms for every retry after that.
  The ceiling grows monotonically; the delay does not, because each one is drawn
  independently, so a later delay may be shorter than an earlier one.
- **Maximum attempts**: 40 — one initial attempt plus at most thirty-nine
  retries. The cap is load-bearing rather than decorative: a draw may be near
  zero, so the total wait alone does not bound how many times the loop turns.
  The cap is also sized so that, under contention, the total wait and not the
  cap is what ends a walk. The expected draw is half the ceiling in force, so the
  expected wait is 157.5ms over the first six retries and 125ms for each retry
  after them: about 1.78s over nineteen retries, short of the total, and about
  4.28s over thirty-nine, well past it. A walk that keeps losing therefore spends
  the whole 2500ms before it reaches the cap, and the cap ends a walk only when
  an improbable run of near-zero draws occurs.
- **Maximum total wait**: 2500ms, the same total the fixed ladder spends. The
  loop stops as soon as that total is spent, so the shape changes how the waiting
  is distributed and never how long a caller can be made to wait.

**Why a second shape exists, stated as the mechanism rather than as a
preference.** A first-updater-wins serialisation conflict invites the reading
that no delay is needed at all — the winner has already committed, so the loser
should succeed on its next attempt. That reading is wrong, and it is wrong by a
wide margin rather than by a little: a loser that retries at once stays in the
contending set and keeps it saturated, so the conflict rate rises with the load
the retries themselves offer, and retrying immediately collapses under
contention where a delayed retry does not. A loser that waits removes itself from
that set. **The delay is load shedding, and the conflict rate is a function of the
offered load the retries themselves create.**

Once the delay is understood as load shedding, the shape follows from what sheds
load best inside a fixed budget. Full jitter is that shape. It spreads the
contending set over the whole interval below the ceiling instead of releasing it
in a cohort at each rung, so it clears a contended node under a load at which the
fixed ladder does not, and it does so without a longer worst case: both shapes
spend the same 2500ms total. What it costs is server work, in the form of more
attempts per contended statement, and it costs nothing at all when there is no
contention, because an uncontended statement never reaches a retry under either
shape.

**What full jitter leaves is a property of one hot node.** Writers spread across
distinct nodes barely collide; writers converging on one node collide steadily
however few of them there are, and it is only writers that all share a single
node that exhaust the retry at all. That is the shape of the residual failure —
it belongs to convergence on one node, and spreading the writes removes it rather
than moving the point at which it appears — and it is what
`GRAPH.md § Concurrency Inside the Server`, rule 8, states for the caller. This
section is canonical for the shape, and no other section restates it.

**Two ceilings and one cap that were tried and rejected, recorded so that they
are not tried again.** A jitter ceiling that does not grow is adequate against a
light contending set and collapses against a heavy one: a fixed cap of a few tens of
milliseconds cannot shed enough load. A ceiling that grows but stops at 100ms is
worse than the fixed ladder under heavy contention. The ceiling has to grow and it
has to reach a few hundred milliseconds; the cap, and not the randomisation alone,
is what sheds the load. The published ceiling of 250ms is the decision those two
rejections produced. A cap of twenty attempts was also tried and rejected: under
contention it was measured to end every exhausted walk before the total wait was
spent, so the failure it reported claimed a budget it had not used.

**Lengthening the total instead of reshaping it is rejected, and the reason is a
published derivation rather than a preference.** Walking the fixed ladder for
longer than 2500ms buys less than reshaping the delay buys, and it costs a longer
worst case where reshaping costs none. It also collides with a derivation this
project publishes: the graph store's wait budget is the statement budget plus this
policy's total (`GRAPH.md § Lock Contention`), so lengthening the total lengthens
that wait. A caller that waited 6 seconds on a conflict would sit within 1.5
seconds of the deadline at which its failure is reported as a server that did not
answer and a statement whose outcome is unknown — which, for a conflict whose
loser provably committed nothing, would be false.

**How the two shapes are proven.** Neither shape is established by timing a run.
The ladder, the ceiling sequence, the attempt caps and the 2500ms total are
proven against the delay source the policy is given: a test supplies that source,
drives the loop to exhaustion, and asserts the **sequence of delays the policy
asked for** and the number of attempts it made. A caller's selection of a shape is
proven by which entry point it calls, and the derived figures — the wait budget of
`GRAPH.md § Lock Contention`, the retry figure the conflict and the
revoked-snapshot lines render — are
proven by comparing declarations, never by observing a clock
(`BUILD.md § No Benchmarks and No Performance-Measurement Tests`).

### Safe Concurrent Patterns

**Pattern 1: Multiple Readers**
Multiple goroutines can safely read from the database simultaneously.

**Pattern 2: Single Writer**
Only one goroutine should write at a time. Use a mutex if needed:

```go
var writeMutex sync.Mutex

func safeWrite(db *DB, task *models.Task) (int, error) {
    writeMutex.Lock()
    defer writeMutex.Unlock()
    return db.CreateTask(ctx, task)
}
```

**Pattern 3: Read-While-Writing**
Readers can safely read while a writer is active (WAL mode).

**Pattern 4: Transaction Boundaries**
Use transactions for atomic operations:

```go
db.WithTransaction(func(tx *sql.Tx) error {
    // Multiple operations within a transaction
    _, err := tx.Exec("INSERT INTO tasks ...")
    if err != nil {
        return err
    }
    _, err = tx.Exec("INSERT INTO audit ...")
    return err
})
```

### Anti-Patterns to Avoid

- **Read-Write Transactions Begun `DEFERRED`**: A read-write transaction that reads before it writes fails with "database is locked" when another connection holds the write lock, without waiting under `busy_timeout`. Concurrent writer processes are a supported case: every read-write transaction is begun `IMMEDIATE` (see [Transaction Lock Mode](#transaction-lock-mode)), so they wait for one another under `busy_timeout`, and the retry policy remains a backstop (see [Retry Logic](#retry-logic)).
- **Long-Running Transactions**: Holding locks for too long blocks other operations
- **Ignoring Context Cancellation**: Always pass context for proper timeout/cancellation handling

### Race Condition Testing

Run tests with the race detector:

```bash
go test -race ./internal/db/...
```

**Test Coverage:**
- Concurrent task creation and reads
- Concurrent task updates
- Concurrent sprint operations
- Concurrent audit logging
- High concurrency stress testing

## Query Caching

The database layer implements prepared statement caching to eliminate query plan recompilation overhead for frequently executed batch operations with IN clauses.

### Problem Statement

Multiple database functions build SQL queries using `fmt.Sprintf` with `strings.Join`, creating unique query strings for each call. This prevents SQLite from caching query plans, forcing recompilation on every execution.

**Affected Operations:**
- `GetTasks` - IN clause for task IDs
- `AddTasksToSprint` - IN clause for task IDs

**The overhead is a recompilation on every execution**, because a query string
that is unique to its call can match nothing SQLite has already compiled. No
figure is published for what that costs: nothing in this project measures it, and
a figure no check re-derives is one a reader would be entitled to trust.

### Cache Strategy

Every batch operation of a given normalised size takes the same query text, so SQLite
is presented with a statement it has already compiled. The text is generated on
demand, when an operation asks for it, and nothing is precomputed when a database is
opened: opening a roadmap costs no template or placeholder generation, and a command
that issues no batch operation generates none.

**Normalised sizes.** A requested size is normalised before the text is generated:

| Requested size *n* | Normalised size |
|--------------------|-----------------|
| *n* ≤ 0 | 1 |
| 1 ≤ *n* ≤ 100 | *n* |
| 101 ≤ *n* ≤ 250 | 250 |
| 251 ≤ *n* ≤ 500 | 500 |
| *n* > 500 | 1000 |

The template of an operation is its SQL with one `?` placeholder per unit of the
normalised size, comma-separated. A placeholder list requested on its own, outside a
template, holds exactly *n* placeholders.

### Data Structures

```go
// Operation types for template keys
const (
    OpGetTasks         = "get_tasks"
    OpAddTasksToSprint = "add_tasks_to_sprint"
)
```

### Batch Processing

```go
// BatchProcessor handles chunking large ID lists into manageable batches
type BatchProcessor struct {
    batchSize int
}

// ProcessChunks splits a slice of IDs into chunks and executes fn for each
func (bp *BatchProcessor) ProcessChunks(ids []int, fn func(chunk []int) error) error
```

### Cache Requirements

These are the requirements on the cache, and every one of them is settled by
inspection rather than by measurement
(`BUILD.md § No Benchmarks and No Performance-Measurement Tests`):

- A batch operation MUST take its query text from the template of its operation
  at its normalised size, so that repeated operations of that size present SQLite
  with a query it has already compiled. The requirement is on the **identity** of
  the text: the same operation at the same requested size yields the same string on
  every call, and two requested sizes with the same normalised size yield the same
  string.
- The normalised sizes MUST be exactly those of the table above.
- Opening a database MUST NOT generate any template or placeholder list.
- A list of any length MUST be processed correctly, including one above the
  largest cached size and one above the SQLite variable limit, which
  `BatchProcessor` chunks. Correctness here is the set of rows affected, and it
  MUST NOT depend on how the list was chunked.
- The implementation MUST be safe under concurrent access, proven by the race
  detector over concurrent callers.

No throughput figure or improvement percentage is required or published. The
strategy is justified by the recompilation it removes, and that removal is visible
in the query text without timing anything.

## Graph Store Concurrency

The knowledge graph is backed by the GoGraph store, which is a separate
persistence mechanism from SQLite. This section specifies how Groadmap uses that
store at runtime. The feature itself is specified in `GRAPH.md`.

### Transactional Model and Writer Serialisation

GoGraph's store is transactional, and MVCC is its only concurrency-control
mechanism. Reads observe a consistent committed snapshot. Independent write
transactions are not excluded from one another inside a single process: a
write-write collision is detected rather than prevented, on a first-updater-wins
basis, and the losing transaction receives a retriable serialization-conflict
error. Every statement now runs inside `rmp graph serve`, which runs many
transactions concurrently in one process, so the conflict path is reachable for
any statement and a client retries a serialisation conflict rather than surfacing
it. It was unreachable only while a caller could run its own single transaction in
a process of its own, which no caller does now.
`GRAPH.md § Concurrency Inside the Server` is canonical for that. The retry runs
under the loop of [Retry Logic](#retry-logic) like every other retry in this
project, and under that policy's **full-jitter** delay shape rather than its fixed
ladder, because a conflict is a contention failure whose rate is a function of the
load the retries themselves offer; that section is canonical for both shapes and
for the reasoning that separates them.

Groadmap does not depend on the engine to serialise access to the store between
processes. It serialises it itself, at the process level, on a lock file that
Groadmap maintains in the roadmap's graph directory (`write.lock`).
**`rmp graph serve` is the only process that holds it for its lifetime**: it
takes the lock **exclusively** before it opens the store and holds it for its
process lifetime. No caller takes it, because no caller opens a store
(`GRAPH.md § Server Resolution`). The one other process that takes it is
`rmp roadmap remove`, without waiting and only while it deletes the roadmap, to
refuse a removal while a server runs (`GRAPH.md § Concurrency and Recovery`).
There is one mode, because there is one holder that opens the store, and the
lock's purpose is to admit one server per roadmap. The operating
system releases the lock when the holding process exits, so a crashed server does
not strand it. This is the lock referred to throughout
[Write Contention and Recovery](#write-contention-and-recovery); the contract it
implements is specified in `GRAPH.md § Concurrency and Recovery`, which is
canonical.

The lock deliberately spans the whole open, execution, commit, checkpoint, and
write-ahead-log truncation sequence rather than the transaction alone. That is the
span that must not interleave: a second writer that had loaded the graph before the
first writer's commit would checkpoint a full snapshot of its own stale in-memory
graph and then truncate the write-ahead log that still held the first writer's
committed change, silently losing an acknowledged write. Because the sequence is
wider than a transaction, no engine-level writer exclusion would have covered it in
any case.

Durability comes from a write-ahead log (with CRC32C integrity checks) plus atomic
on-disk snapshots; opening the store runs recovery to restore the last committed
state from the snapshot and log.

### One Realisation of the Sequence

The lock, the open, the engine construction and the checkpoint described above are
implemented **once**, in `internal/graphstore`, and every surface reaches that
sequence by calling it rather than by repeating it. This is an implementation
requirement and not an incidental fact of the current layout.

The reason is the failure mode a second copy produces. Every step above is silent
when it is wrong: a lock taken after the open rather than before it still runs, a
write-ahead-log writer closed after its lock is released still returns nil, and a
snapshot written without the registered schema is indistinguishable from a correct
one until the next open finds the schema gone. Two copies of such a sequence do not
fail loudly when they diverge; they diverge and keep passing. The project has
already had two, in `internal/commands` and `internal/web`, and the only thing
holding them together was a static gate over the one divergence anybody had thought
to fence.

`GRAPH.md § Engine Constructor by Path` states the rule in its canonical form —
one construction, in that package, reached by every surface — and `internal/testenv`
enforces both it and the matching rule for the snapshot write. A surface that needs
the store behaves differently (a longer hold, a different checkpoint cadence) varies
how it *uses* the sequence; it does not acquire a copy of it.
`rmp graph serve` is that case rather than an exception to it: it holds the
sequence open for its process lifetime and checkpoints on its own cadence
(`GRAPH.md § Durability and Checkpointing in a Long-Lived Process`), through the
same one realisation.

The same reasoning applies a second time to the two things the graph server
introduced. Deciding whether a roadmap is served, and speaking the protocol to a
server that is, are implemented **once**, in `internal/graphclient`, and reached by
`rmp graph client` and by `internal/web` alike — the second by calling the package
in its own process, never by spawning the subcommand
(`GRAPH.md § The Bolt Client`). A second resolution rule would be a second set of
answers to the questions `GRAPH.md § Server Resolution` settles, and the two copies
would diverge silently.
`ARCHITECTURE.md § 9. internal/graphclient/ and reaching a graph server` records
the boundary.

### Process Model

1. The `rmp` CLI is a short-lived process, with one exception: `rmp graph serve`
   holds the store, its engine, and its lock for the life of the process
   (`GRAPH.md § The Dedicated Graph Server`). It opens the store once, at startup,
   and closes it at shutdown. No other process opens a graph store: an
   `rmp graph client` invocation resolves the roadmap's socket, sends one
   statement, reads the answer and exits, and a web graph request does the same
   within the request. The graph store shares no connections, locks, or
   transactions with the SQLite layer; the two persistence mechanisms are fully
   independent.
2. The server takes the store lock exclusively, copies a store still in an
   earlier on-disk format to a backup before anything opens it, opens the store,
   which the engine converts during the open, removes that backup once the
   conversion has succeeded
   (`GRAPH.md § Graph Store Format Migration`), and thereafter
   runs each statement it is sent through the engine's transactional path so that
   a change it makes is committed atomically. It folds the write-ahead log on its
   own cadence and at shutdown, and releases the lock last. Opening the store is
   not a read-only operation on disk: recovery repairs an interrupted checkpoint on
   open, which is why the lock is taken before the open — and, since the open now
   happens once per server rather than once per statement, that repair happens once
   per server too (see
   `GRAPH.md § What a Statement That Writes Nothing Changes on Disk`).

### Write Contention and Recovery

1. Because `rmp graph serve` acquires Groadmap's graph store lock exclusively
   before opening the store, and holds it for its process lifetime, two servers
   started against the **same** roadmap contend for that lock and exactly one of
   them runs. No statement contends for it, because no caller takes it. The losing
   server MUST wait a bounded time and then fail; it MUST never hang indefinitely
   and MUST never corrupt the store.
2. The contention/lock failure surfaces as `utils.ErrGraphStore` (exit code 1),
   the sentinel that names the store whose lock could not be taken. No web graph
   request can reach this failure, because no request takes the lock; a request
   whose roadmap has no server running is answered HTTP 503 for the different
   reason that the graph is unavailable until a server is started
   (`WEB.md § Knowledge Graph from the GoGraph Store`).
3. A server that finds the lock held waits, and waits a bounded time. It retries the lock under the
   **loop and the fixed-ladder delay shape** of the project's single retry
   policy, the one specified for SQLite in [Retry Logic](#retry-logic): the
   first attempt is immediate, each retry is preceded by the next delay of that
   ladder, and no wait follows an attempt that is not retried. That section
   states the ladder and the wait ordering, and this rule does not restate them,
   so the two cannot diverge. What the graph store lock does **not** take from
   that section is its total. This lock has a **wait budget of its own**, the
   statement budget plus the backoff total, so the loop keeps retrying until that
   budget is exhausted rather than stopping after the five retries the SQLite
   policy makes.
   `GRAPH.md § Lock Contention` is canonical for that sizing rule and for the
   figure it yields, and this rule does not restate them. The SQLite total is not
   reused because the two locks do not
   cover the same thing: no SQLite lock is held across a statement whose cost a
   caller chooses, since Groadmap issues every SQL statement itself, while the
   graph store lock is held across an outgoing server's whole drain and shutdown.
   A wait sized against the SQLite total is therefore shorter than the tail it has
   to cover. The server retries only on lock/contention conditions and never on
   parse or execution errors. When the bounded wait is exhausted the server does
   not start, as rule 2 describes. The contract is a bounded wait and then
   failure, never an unbounded block. Nothing in a web request is exposed to this
   wait, because no request takes the lock (see rule 2); what a request spends is
   fixed by `WEB.md § HTTP Server Timeouts` and consists of the resolution probe
   and the backstop deadline alone.
4. **What the wait must cover is an outgoing server's tail, and that tail is
   bounded by the statement budget plus the fixed part.** The only contention left
   on this lock is between two `rmp graph serve` processes for the same roadmap:
   an incoming one waits for an outgoing one to finish draining, fold its
   write-ahead log and close the store. The drain is bounded by the statement time
   budget, `WEB.md § Graph Query Time Budget` being canonical for the value, and
   the fold and close are the fixed part.
   `GRAPH.md § Statement Time Budget` is canonical for what a cut statement leaves
   behind.

   Three limits survive that, and none is fixed by bounding the statement.
   `GRAPH.md § Lock Contention` states all three and is canonical for them:

   - The allowance rule 3's wait budget reserves for the **fixed** part of a hold
     is a constant, while the quantity it covers grows linearly with the store's
     size on disk. On a large enough graph the allowance is exhausted and the
     no-starvation guarantee lapses, with no statement cost involved at all.
     Nothing in the implementation measures a graph's size or enforces that bound.
   - A statement the budget cuts while it is **writing** overruns its deadline by
     a factor the statement itself sets, with no ceiling established, so its hold
     has no known upper bound and the wait does not cover one. A waiter can fail
     against a holder that is inside every published budget, and nothing
     established keeps one such statement inside the web server's write timeout.
   - A finite wait can cover only a hold that has an upper bound, and
     `rmp graph serve` holds the lock for its process lifetime, which has none, so
     no finite wait can be derived from it. That limit is not reached by bounding
     the statement and is not meant to be: no caller takes this lock at all, so no
     caller waits on a running server (`GRAPH.md § Server Resolution`). What is
     still exposed to it is a second server started against a roadmap the first is
     already serving, which is refused rather than queued, and that refusal is the
     interlock rather than a defect.
5. Recovery on open is expected to be transparent for a consistently committed
   store. A corrupt or unreadable store surfaces as `utils.ErrGraphStore` (exit
   code 1); there is no automatic graph-store repair in this version.

### Synchronous Checkpoint on Write

After a transaction that appended to the write-ahead log commits durably, a fold
of that log into a self-sufficient on-disk snapshot is owed. `rmp graph serve` is
the only process that runs one, because it is the only process that opens a store;
it folds on a cadence while it runs and again at shutdown when the log has grown.
A transaction that appended nothing owes no fold. The feature-level behaviour is
specified in `GRAPH.md § Synchronous Checkpoint on Write` and
`GRAPH.md § Durability and Checkpointing in a Long-Lived Process`; this section
records the runtime implications.

1. **Checkpoint ordering.** A fold runs inside the process that already holds the
   graph store lock, and acquires no separate lock. The in-flight fold is driven
   through the engine's own commit serialiser, so what it captures is a real
   transaction boundary rather than a graph caught mid-commit; the shutdown fold
   runs after the drain, when no statement is in flight. Holding the lock across
   the whole sequence is what makes it safe, as described in
   [Transactional Model and Writer Serialisation](#transactional-model-and-writer-serialisation).
2. **Durability boundary.** The transaction commit is the durability boundary, and
   it precedes the acknowledgement the client reads. The committed change survives
   recovery from the write-ahead log regardless of the fold's outcome. The snapshot
   is self-sufficient — it carries the node-identifier-to-key mapping, the
   tombstone set and the registered schema — so that truncating the log after the
   snapshot loses no committed data and recovery can rebuild from the snapshot plus
   any log tail alone.
3. **Write-ahead-log truncation.** After the self-sufficient snapshot is durable,
   the write-ahead log is truncated. Without truncation the log would grow for the
   whole life of the server, and the next server to open the store would replay
   that history, degrading open latency in proportion to it. Truncation bounds log
   size and keeps recovery cost proportional to the live graph size.
4. **Failure policy.** A fold that fails after the commit is already durable MUST
   NOT fail the write the client was acknowledged for. The client's result and exit
   code are unchanged; the failure is reported on the server's own stderr without
   reaching the caller. This is a degraded-but-correct state: the intact
   write-ahead log still recovers the committed state, and the next successful fold
   reconciles the snapshot. A failure before or during the commit is an ordinary
   write failure (`utils.ErrGraphEngine`, exit code 1 at the caller), not a fold
   failure, and no fold is attempted.
5. **Cost trade-off.** A full snapshot makes each fold cost proportional to
   the live graph size, because the snapshot rewrites the committed state. That
   cost is why a long-lived server folds on a cadence rather than after every
   committed write: doing the latter would make every write cost the whole live
   graph while its neighbours waited for the quiesce the capture takes. The
   cadence's value is an operational choice and is not fixed in this
   specification
   (`GRAPH.md § Durability and Checkpointing in a Long-Lived Process`, rule 6).

### Statements Against a Contended Store

A statement observes the last committed state as the store's MVCC presents it,
inside the one server process that holds the store open.

**Statements no longer contend on the graph store lock, because no caller takes
it.** That lock is taken once by `rmp graph serve` and held for its process
lifetime, so it serialises servers rather than statements (see
[Transactional Model and Writer Serialisation](#transactional-model-and-writer-serialisation)).
Concurrency between statements is resolved inside the server by the store's MVCC:
readers never block, writers do not exclude one another, and a write-write
collision is detected rather than prevented, on a first-updater-wins basis. The
client retries the loser. `GRAPH.md § Concurrency Inside the Server` is canonical
for that, and `GRAPH.md § Concurrency and Recovery` for the lock's contract.

Two consequences follow, and both are stated rather than discovered. A
long-running statement no longer blocks every other statement against the same
roadmap: two statements against one server run at the same time. And a caller that
meets a serialisation conflict on every attempt is meeting contention over one hot
node rather than concurrency in general, which is what makes spreading writes
across distinct nodes the remedy rather than reducing the writer count.

## Performance Considerations

1. **Lazy loading**: SQLite connections only opened when needed.
2. **Prepared statements**: Pre-compiled SQLite queries for repeated operations.
3. **WAL Mode**: Use `PRAGMA journal_mode=WAL;` to improve concurrency for read/write operations.
4. **Foreign Keys**: Explicitly enable `PRAGMA foreign_keys=ON;` on every connection to enforce constraints and cascading actions. The one bounded exception, the dedicated connection of a table-rebuild migration, is stated in [Where Each PRAGMA Is Applied](#where-each-pragma-is-applied).
5. **Bulk Operations**: Encapsulate multiple updates in a single transaction. Batch ID lists larger than 500 to avoid SQLite variable limits.
6. **Streaming Output, in one pass**: A command result written to `stdout` as JSON is encoded in a single pass that applies the indentation as it encodes; no second pass re-indents bytes already encoded. The bytes written are fixed by `DATA_FORMATS.md § Implementation Notes` and by these rules, which the encoder MUST reproduce exactly: two-space indentation and no prefix; one trailing newline; `<`, `>` and `&` written literally, not escaped; U+2028 and U+2029 escaped as `\u2028` and `\u2029`; an invalid UTF-8 byte in a string replaced by U+FFFD; an empty array written as `[]`. The `--ai-help` contract is produced by its own generator and is outside this rule (`DATA_FORMATS.md § AI Agent Contract`).
7. **Concurrency**: Leverage Go's concurrency for independent read operations, but ensure writes are strictly sequential per roadmap file.
8. **Read only the columns the caller uses**: A command that needs, of a set of tasks, only their ids, statuses, severities or priorities, or only how many there are, reads a projection of those columns or a `COUNT(*)`, never the complete `Task` object with its subtask count and dependency sets. The complete object is read only where the command publishes it. Likewise, a command that needs, of a sprint, only its existence or one of its columns reads `SELECT 1` or that column by the sprint's id, never the sprint with the aggregation of its member ids. The projection changes no output: the values a command reports and the decisions it takes come from the same columns either way.
9. **No highlighting registry at start-up**: The lexers and the style that highlight a fenced code block of rendered Markdown are held in a generated registry that is built once, on the first rendering of a fenced code block that declares a language, and never while the program initialises; no package compiled into the binary imports chroma's `lexers` or `styles` package, whose package-level initialisers build their whole registries. An invocation that renders no such block pays nothing for highlighting. The rule is specified in `WEB.md § Markdown Rendering`, rule 6, and `BUILD.md § Markdown Rendering Rules`, rules 5 and 6.

## See Also

- System design and module boundaries → `ARCHITECTURE.md`
- Schema, queries, and indexes → `DATABASE.md`
- Memory Layout Optimization → `MODELS.md § Memory Layout Optimization`
- Knowledge graph feature, persistence, and what Groadmap does not check about a
  statement → `GRAPH.md`
