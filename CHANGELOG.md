# Changelog

All notable changes to **Groadmap** (`rmp`) are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/)
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [1.23.0] - 2026-12-11

### Added

- **The task page of `rmp web` has a Relationships card** (`65a6484`, rmp task
  #677; `7727c3a`, #678; `SPEC/WEB.md § Roadmap Task Page`, criteria 64, 225 to
  227 and 311; `SPEC/DATABASE.md § List the Related Tasks of One Task`). The card
  stands in the main column, between the Markdown field cards and the Comments
  card. It lists the tasks related to the task in up to three blocks, in this
  order: **Blocks** (the tasks that depend on it), **Depends** (the tasks it
  depends on) and **Sub-tasks** (its direct subtasks). Each row shows the task
  reference, its type, its linked title and its status badge. Only a block that
  lists at least one task is rendered; a task with no relationship shows the card
  with the single line `No related tasks`. The three relationships are read with
  one fixed, parameterised query (`db.ListRelatedTasks`), and the page still loads
  no script.
- **A roadmap switcher in the top navbar of `rmp web`** (`76a0446`, `65257ae`,
  #679; `SPEC/WEB.md § UI Framework`, rules 13, 14, 19 and 21, criteria 108 and
  312 to 324). The navbar names the selected roadmap in a Tabler dropdown button
  that lists every roadmap, the selected one marked `active` with
  `aria-current="true"`. Choosing another roadmap keeps the current view; from a
  sprint's or a task's own page it opens the corresponding list, and from the
  index it opens the dashboard. Each item's address is computed on the server.
  The roadmap list is read on every request, and a failure to read it answers
  the page with HTTP `500`.
- **Existing roadmap folders are accepted by their exact directory name**
  (`b48b1c0`, `51f42f7`, #680; `SPEC/COMMANDS.md § Existing Roadmap Name
  Resolution`, new; `SPEC/ARCHITECTURE.md § Directory Structure`, rule 9). A name
  given to `-r` / `--roadmap`, to `roadmap remove`, to `graph serve` and `graph
  client`, or in a `rmp web` address now selects a roadmap when it equals, byte for
  byte and with letter case significant, the name of a directory under
  `~/.roadmaps/` that holds `project.db`, whether or not `roadmap create` would
  accept that name. `roadmap list` lists every such directory under its exact
  name, and `rmp web` percent-encodes the name in every link. `roadmap create`
  keeps the creation rule (`^[a-z0-9_-]+$`, at most 50 characters, no reserved
  name). What this changes for names that were refused before is listed under
  **What breaks**.
- **The knowledge graph runs on GoGraph `v0.19.0`, which adds point values and
  batched transactions to the Cypher `rmp graph` accepts** (`242d9af`, #661;
  `1dfe033`, #662 to #665; `1c46a22`, #682; `SPEC/GRAPH.md`,
  `SPEC/DATA_FORMATS.md`, `SPEC/COMMANDS.md § Client Error Cases`). Measured with
  the `1.22.0` and `1.23.0` binaries against the same statements:
  - `RETURN point({x: 1.5, y: -2})` fails on `1.22.0` with exit `1` and
    `unknown function "point"`. On `1.23.0` a point is published as
    `{"srid": <int>, "x": <float>, "y": <float>}`, with a `"z"` member for a
    three-dimensional point. A non-finite coordinate is published as `null`, and
    a point whose structure tag disagrees with the dimension of its SRID is
    refused.
  - `CALL { ... } IN TRANSACTIONS` fails to parse on `1.22.0`. On `1.23.0` it
    commits in batches. It is not atomic: when a batch fails, the batches already
    committed stay committed, the statement is never retried, and `rmp graph
    client` exits `1` with
    `Error: graph engine error: graph batched write stopped before completing and was not retried; N batch(es) committed before the failure remain committed. Read the graph back before running the statement again: <diagnostic>`.
    When the engine does not transmit the count, the line says that their number
    is unknown. With GoGraph `v0.19.0` the engine transmits the count for every
    failure cause, so the count-unknown line remains only as a fallback.
  - The schema surface follows the engine: relationship-property, `LOOKUP` and
    `bsi` indexes, property-type constraints, and the `propertyType` column of
    `SHOW CONSTRAINTS` (#665; `tests/test_64_graph_schema_management.py`).
  - The engine also supports the `||` operator on strings and lists, and `+`
    between a string and a scalar concatenates through `toString()` (measured by
    `41edcae` and recorded in the `knowledge-authority` skill).
  - The web graph data endpoint answers a failed batched statement with HTTP
    `400`, kind `execution`, and the same line (`SPEC/WEB.md § Query-Bar Error
    Handling`, rules 7 and 13).
- **Three graph failures have their own published lines** instead of a line that
  misnames them. Each exits `1` under `graph engine error: `, and the web graph
  data endpoint answers each with HTTP `400`, kind `execution`, and the same
  line.
  - **A revoked read snapshot** (`dc478d1`, #666; `SPEC/GRAPH.md § Concurrency
    Inside the Server`, rules 3 to 5, 8 and 9). The engine reports a read-only
    statement whose snapshot it revoked under the same code as a write conflict,
    `Neo.TransientError.Transaction.Outdated`. The client now tells the two apart
    by the message: a message containing `mvcc: serialization conflict` remains a
    write conflict, and any other is a revoked snapshot. Both are retried under
    the same policy, and when every attempt meets a revoked snapshot, the client
    prints
    `Error: graph engine error: graph read snapshot revoked: concurrent writes outpaced the read and its snapshot was revoked on every attempt within the <budget> retry budget; nothing was written. The statement is valid — run it again, narrow the read, or run it when writes are quieter.`
  - **A result above the received result ceiling** (`caf5636`, #675; see
    **Changed**).
  - **A single row larger than one Bolt message** (`03eb4ce`, #676; see
    **Fixed**).
- **The engine's record of a store conversion is forwarded to the server's
  stderr before the socket is announced**, for every conversion of a store in the
  earlier relationship-property format, a store without a snapshot included
  (`242d9af`, `bd8892a`, #683; `SPEC/GRAPH.md § Graph Store Format Migration`,
  rule 11, and `§ Server Diagnostics on Stderr`, rule 1).

### Changed

- **The text limits rise from 4096 to 16384 characters** (`3a079f2`, #681;
  `SPEC/MODELS.md`, `SPEC/COMMANDS.md`, `SPEC/DATABASE.md § Table Rebuild
  Procedure`, `SPEC/VERSION.md § Migration 1.17.0 → 1.18.0`). The raised fields
  are a task's `functional_requirements`, `technical_requirements`,
  `acceptance_criteria` and `completion_summary`, and the body of a task comment
  and of a sprint comment: the flags `-fr`, `-tr`, `-ac`, `--summary` and
  `--body`. Measured: a 5000-character `--functional-requirements` is refused by
  `1.22.0` with exit `6` and accepted by `1.23.0`. Titles (255) and sprint
  descriptions (2048) are unchanged. The help texts and the AI Agent Contract
  quote 16384; the contract takes the value from the model constants. The
  database moves to schema `1.18.0`; see **Database**.
- **`rmp graph client` and the web graph data endpoint receive results in
  batches and stop at 256 MiB** (`caf5636`, #675; `SPEC/GRAPH.md § Received Result
  Ceiling`, functional requirement 18, criteria 111 to 116). The client requests
  1000 records at a time (`PULL {n: 1000}`), and further batches while the server
  reports more, never the whole result at once. Only the reassembled `RECORD`
  messages count toward the ceiling, which restarts with every attempt. **A
  result that crosses 256 MiB is now refused**: the record that crosses it is
  dropped unread, the connection is closed, the statement is not retried, nothing
  is printed, and the client exits `1` with
  `Error: graph engine error: graph result exceeded the 256 MiB received result ceiling; nothing was printed, and any change the statement made was committed. Add a LIMIT, or narrow the RETURN to fewer or smaller values.`
  `1.22.0` requested the whole result at once (`PULL {n: -1}`) and received it
  with no limit. Reaching the
  ceiling within the 5-second statement budget takes a statement that returns
  very large values; the test fixture returns 20,000-character strings
  (`6964128`, #689).
- **Engine argument checks are stricter in GoGraph `v0.19.0`** (measured by
  `41edcae`, #685, and recorded in the `knowledge-authority` skill). A temporal
  constructor map (`date()`, `localtime()`, `time()`, `localdatetime()`,
  `datetime()`) refuses a key outside its component groups; `duration()` refuses a
  non-numeric map component, and the client then shows only the engine's generic
  internal-error text; a list comprehension, quantifier or `reduce` over a source
  that is not a list fails. Each exits `1`. Statements that `1.22.0` accepted in
  these forms are refused by `1.23.0`.
- **A store in any earlier on-disk format is backed up before the engine converts
  it** (`242d9af`, #661; `SPEC/GRAPH.md § Graph Store Format Migration`, rules 1,
  2, 6, 9, 11 and 12). Besides the single-file write-ahead log of builds older than
  GoGraph `v0.16.0`, `rmp graph serve` now detects the earlier
  relationship-property format, which the GoGraph `v0.17.2` builds of `1.19.0` to
  `1.22.0` write. It copies the store to `~/.roadmaps/<name>/graph-backup-<T>/`
  before the open, skips an interrupted conversion, fails the start on a
  manifest the engine refuses, and removes the backup once the conversion has
  succeeded. The conversion is one-way; see the upgrade note below.
- **GoGraph `v0.19.0` rewrites `edgehandles.bin` in format 5** at the first
  checkpoint after a write (`760e939`, #684; `SPEC/GRAPH.md § Dependency Maturity
  Risk`, risk 2 and mitigation 4; `§ Graph Store Format Migration`, rules 11 and
  12). The manifest stays at version 6, so the change is not detected and no
  backup is taken. A store only read by `1.23.0` is not rewritten.
- **The README is restructured** (`1d580af`). It keeps a short overview,
  installation, a five-step quick start and a documentation index. The reference
  material moves to the new `DOCS/guide.md` (installation details, roadmap
  selection, commands, conventions, exit codes, project structure), and
  task-oriented questions to the new `DOCS/faq.md`.

### What breaks

The version is the owner's decision. A strict reading of Semantic Versioning
2.0.0 gives `MAJOR` for the first three items below; `1.23.0` is published
instead, as `1.15.0`, `1.15.2` and `1.16.0` were. The minor digit is therefore
not a promise that nothing breaks.

- **A name given to `-r` / `--roadmap` that breaks the creation rule, outside the
  forms the open rule refuses, exits `4` instead of `6`** (`b48b1c0`, #680). The
  `1.22.0` specification stated that such a name "is refused with exit code 6 on
  every one of them". Measured on `rmp task list -r <name>` with both binaries:

  | `-r` value | `1.22.0` | `1.23.0` |
  |---|---|---|
  | `Launchpad` (no such directory) | `6`, `Error: Roadmap name must only contain lowercase letters, numbers, underscores, and hyphens` | `4`, `Error: resource not found: roadmap "Launchpad"` |
  | `con`, `help` | `6`, `Error: validation error: "con": roadmap name is a reserved system name` | `4`, `Error: resource not found: roadmap "con"` |
  | a 60-character name | `6`, `Error: Roadmap name must not exceed 50 characters (got 60)` | `4`, `Error: resource not found: roadmap "<name>"` |
  | `Legacy_Plan` (a directory holding `project.db`) | `6` | `0`, the roadmap is selected |

  `roadmap remove <name>` follows the same rule. A script that tells an invalid
  name (exit `6`) from a missing roadmap (exit `4`) receives `4` for these names.
- **The refusal line for the forms still refused with exit `6` is new.** `.`, `..`, a
  name that begins with `.`, or one that holds `/`,
  `\`, NUL, a control character or invalid UTF-8 is refused with
  `Error: Roadmap name must not be empty, hidden, or contain path separators, control characters, or invalid UTF-8`.
  `1.22.0` printed the character-rule line for these names. Measured on `../x`
  and `.hidden`. `-r ""` still exits `3` with the no-roadmap-selected line.
- **`roadmap list` can return more elements.** It lists every directory under
  `~/.roadmaps/` that holds `project.db` and whose name the open rule accepts.
  `1.22.0` skipped silently every directory whose name broke the creation rule.
  The AI Agent Contract records the change: every `--roadmap` flag drops its
  `max_length` of 50 and its regular expression, and the exit-`6` conditions of
  the 51 subcommands that take `-r`, and of `roadmap remove`, are rewritten.
- **A result above 256 MiB is refused** by `rmp graph client` and the web graph
  data endpoint, where `1.22.0` returned it (see **Changed**). The owner records
  this as a behaviour change of a safety limit.
- **Some statements that `1.22.0` accepted are refused by the stricter engine
  argument checks** (see **Changed**).
- **A database opened by `1.23.0` and a graph store converted or written by it
  can no longer be opened by `1.22.0`.** See the upgrade note under **Database**
  and the store-format items above.

### Fixed

- **A single row larger than one Bolt message is no longer reported as a lost
  connection** (`03eb4ce`, #676; `SPEC/GRAPH.md § Received Result Ceiling`, rules 4
  and 8, criteria 117 to 119). When the Bolt library refuses a message after `RUN`
  because it exceeds its limit on one message or its decoder's budget,
  `rmp graph client` now exits `1` with
  `Error: graph engine error: graph result has a single row larger than the client accepts in one message; nothing was printed, and any change the statement made was committed. Narrow the RETURN to fewer or smaller values: <protocol diagnostic>`,
  instead of the `graph server error: ` line of a lost connection. The exit code
  is unchanged; the line and its subsystem prefix change. The statement is not
  retried.
- **The web graph endpoint judges `LIMIT` and `RETURN` at the top level of the
  statement only** (`1dfe033`, #664; `SPEC/WEB.md`, criteria 304 to 306). A
  `LIMIT` or `RETURN` inside a `CALL`, `COUNT`, `EXISTS` or `COLLECT` subquery no
  longer decides whether the endpoint injects its node limit.

### Changed - dependencies

| Module or tool | `1.22.0` | `1.23.0` | Note |
|---|---|---|---|
| Go (`go.mod` floor) | `1.27.4` | `1.27.5` | Release cut; see **Security** |
| `github.com/FlavioCFOliveira/GoGraph` | `v0.17.2` | `v0.19.0` | `242d9af` (`v0.18.0`), `1c46a22` (`v0.19.0`) |
| `github.com/klauspost/compress` (indirect) | `v1.19.2`, in the module graph only | `v1.20.5`, recorded in `go.mod` | `242d9af`; the commit records that it fixes GO-2026-6865 |

  No other module changes. chroma stays `v2.27.0`, `modernc.org/sqlite` stays
  `v1.64.0`, and the `golangci-lint` (`v2.15.0`) and `gosec` (`v2.30.0`) pins are
  unchanged.

### Security

- **The Go floor `1.27.5` fixes four reachable standard-library advisories**
  (release cut; `SPEC/BUILD.md § Go Toolchain`, which now lists nineteen).
  `govulncheck ./...` on go1.27.4 reported them as called and exited `3`:
  - GO-2026-7052 (`net/http`, excessive CPU when forwarding many HTTP/2
    trailers), reachable from `rmp web`'s server (`http.Server.Serve`,
    `http.Server.Shutdown`) and from `rmp skills install`'s HTTP client;
  - GO-2026-7051 (`net/http`, excessive CPU in IDNA processing) and GO-2026-7049
    (`net/http`, an HTTP/2 connection through an HTTPS proxy pooled under the
    target's authority), both reachable from `rmp skills install`'s HTTP client;
  - GO-2026-7038 (`encoding/json`, excessive memory from unused decoding errors),
    reachable from `rmp`'s JSON encoding and decoding (`internal/utils/json.go`)
    and from the reading of the graph snapshot manifest.

  Two further advisories, GO-2026-7037 (`net/http`) and GO-2026-7039
  (`mime/multipart`), were reported as present but not called. On go1.27.5
  `govulncheck ./...` reports no vulnerabilities, called or not.
- **The web graph data endpoint and `rmp graph client` bound the memory a result
  can take** to the 256 MiB received result ceiling (see **Changed**).
- **`.gosec.yaml` registers the `#nosec G304` of `findListedEntry`**
  (`51f42f7`, #680): 81 suppressions, 64 outside test files.

### Database

- **Schema `1.18.0`, migrated on the first open** (`3a079f2`, #681;
  `SPEC/VERSION.md § Migration 1.17.0 → 1.18.0`). The migration rebuilds `tasks`,
  `task_comments` and `sprint_comments` with the SQLite twelve-step procedure on
  one dedicated connection, so that their `CHECK` constraints read
  `length(...) <= 16384`: foreign keys are switched off before `BEGIN` and
  verified, `sqlite_sequence` is preserved, `PRAGMA foreign_key_check` runs before
  `COMMIT`, and foreign keys are restored on every path. Historical migrations are
  unchanged. **The migration is one-way**: measured, `1.22.0` refuses a migrated
  database with exit `1` and
  `Error: database error: <path> has schema version 1.18.0, newer than schema version 1.17.0 supported by this rmp; upgrade rmp to open it`.

### Internal

These change no output of the binary.

- **Agent skills.** `knowledge-authority` is updated for GoGraph `v0.18.0`
  (`db07a97`, #668) and `v0.19.0` (`41edcae`, #685), every changed statement
  re-measured on a build of that engine. The shipped skills no longer cite
  repository paths, and `TestSkills_AlignedWithContract` now reports a path that
  starts with `SPEC/`, `DOCS/` or `cmd/rmp` (`d6983ac`, #674;
  `SPEC/SKILLS.md § Enforcement`, item 4). `roadmap-manager` requires complete,
  self-contained tasks whose titles name the goal in two to six words
  (`95cd641`). The release cut aligns both skills with `1.23.0`, records that
  `1.23.0` is built against GoGraph `v0.19.0`, and corrects their description of
  `-r`, which still gave the creation rule: both skills now state the open rule
  and its exit codes (`6` for a forbidden form, `4` for no directory of exactly
  that name), and `roadmap-manager` separates the creation rule of
  `roadmap create` from the rule of `-r`, `roadmap remove` and `roadmap list`.
- **Documentation gates follow the restructured README** (`4539be1`, #673;
  `8743fd7`, #672; `0e64ba1`, #671). The documented-value gates of
  `internal/aihelp` read `README.md`, `DOCS/guide.md`, `DOCS/faq.md` and
  `DOCS/commands/*.md`; `tests/test_60` reads the exit-code table from
  `DOCS/guide.md`; `tests/test_75` copies the files outside `DOCS/` that a `DOCS/`
  link targets.
- **Specification.** `SPEC/GRAPH.md § Peak Resident Memory` and `SPEC/WEB.md §
  Graph Query Time Budget`, rule 9, restate the memory cost of a read as measured
  on GoGraph `v0.18.0` (`c892685`, #667). `DOCS/commands/web.md` lists the batched
  failure among execution errors (`4320ae4`, #663).
- **Tests.** New Go tests cover the related-tasks query and card, the roadmap
  switcher, the open rule (`internal/utils`, `internal/commands`,
  `internal/web`), the 1.18.0 migration against the 1.17.0 fixture and every chain
  fixture, point decoding, batched failures, the revoked snapshot, the received
  result ceiling, the oversized message, the subquery-aware `LIMIT`, and both
  store upgrades over fixtures written by GoGraph `v0.17.2` and `v0.18.0` builds.
  The E2E suites `test_06`, `test_16`, `test_19`, `test_35`, `test_42`,
  `test_44`, `test_50`, `test_55`, `test_59`, `test_60`, `test_63`, `test_64`,
  `test_65`, `test_70`, `test_74`, `test_75` and `test_76` follow the changes, and
  no suite is added; the ceiling fixtures no longer depend on host load
  (`6964128`, #689).

### Known Issues

- **Node `id()` values jump across a restart of `rmp graph serve`** and are not
  dense (#634). Identity is the `key` property, never `id()`.
- **While a write cut by the statement budget runs and rolls back, an unlabelled
  read can return wrong counts** (#633). On GoGraph `v0.19.0` the measured errors
  are under-counts and, during the rollback, counts of 0 or partial counts for
  about a second; the over-counts measured on `v0.18.0` did not occur. Reads
  anchored on a label stay correct.
- **A write of a `UNIQUE` value that a concurrent transaction is freeing can be
  refused** with `Neo.ClientError.Schema.ConstraintValidationFailed`, and the
  shipped clients do not retry it (#638).
- **`rmp audit list --help` still says `TASK_STATUS_BACKLOG` carries `null` "from
  'task stat'"**, which `task stat` cannot produce since `1.18.0`.
- **`rmp backlog --help` and `rmp backlog list --help` still say no 0-9
  validation is enforced on `--priority`.** The binary refuses `-p 12` with exit
  `6`.
- **`1.23.0` does not re-check sprint membership on open.** The `1.18.0`
  migration runs `PRAGMA foreign_key_check` only.
- **`modernc.org/libc` is a later release than `modernc.org/sqlite` requires**
  (`v1.82.14` against the `v1.80.1` that `modernc.org/sqlite v1.64.0` declares).
  The project accepts the risk deliberately (`SPEC/BUILD.md § SQLite Driver
  Rules`).
- **The web query bar's `EXPLAIN`/`PROFILE` prefix check runs outside the
  5-second budget**, because the engine's parser takes no context.

### Notes

- **`1.23.0` is published as `MINOR` by the owner's decision.** It adds
  backward-compatible functionality (the Relationships card, the roadmap
  switcher, roadmaps selected by their exact directory name, point values,
  batched transactions, higher text limits) and changes the exit code and the
  refusal line of `-r` for names outside the open rule, which a strict reading
  classifies as `MAJOR`. The breakage is listed under **What breaks** rather than
  argued away.
- **Upgrading converts data one way.** The database moves to schema `1.18.0` on
  the first open, a graph store written by `1.19.0` to `1.22.0` is converted on the
  first `rmp graph serve` (with a temporary backup), and `edgehandles.bin` moves to
  format 5 at the first checkpoint after a write. Keep a copy of `~/.roadmaps/`
  if you may need to return to `1.22.0`.

## [1.22.0] - 2026-12-03

### Added

- **`rmp web --allow-host <name>[,<name>...]` restricts the host names the web
  interface accepts** (`2935996`, rmp task #660; `SPEC/WEB.md § Security and
  Constraints`, rule 13, and `§ Bind Address and Port Selection`, item 7;
  `SPEC/COMMANDS.md § Web Interface`). With the flag, a request is served only
  when its host part is one of the bind's base names, a name the machine is known
  by, or one of the names listed; any other host part is answered `403` with
  `host not allowed`. The base names are `localhost` on every bind, plus
  `127.0.0.1`, `[::1]` and the bind host on a loopback bind, the bind host on a
  specific bind, and any IP literal on an all-interfaces bind.
  - **The machine's own names** are the hostname, its first label,
    `<first label>.local`, its canonical name, and the reverse-DNS names of every
    address on an interface that is up, which covers Tailscale MagicDNS names.
    They are looked up only when the flag is given: at startup, concurrently, each
    lookup bounded by 2 seconds, so the startup is delayed by at most 2 seconds;
    and again in the background, at most once every 30 seconds, when a request
    names an unknown name. No request waits on a lookup, and the request's own
    name is never resolved.
  - **The value** is one comma-separated list. Each element must be a DNS host
    name without a port or a trailing dot, whose last label is not a number, so no
    IP literal is accepted. Names are compared ignoring ASCII case, with no
    wildcard. An invalid element refuses the invocation with exit `2` and
    `Error: invalid input: invalid value for --allow-host: "X" is not a host name`,
    naming the first invalid element, before the listener is bound. A second
    occurrence of the flag is refused with exit `2` and
    `Error: invalid input: repeated flag: --allow-host`.
  - The flag changes neither the bind nor the startup line. The AI Agent Contract
    gains the flag and the new exit-`2` condition, and the command's
    description, usage line and `network` side effect are revised; nothing else
    in the contract changes apart from `tool.binary_version`.
  - Covered by `TestParseArgs_AllowHostElements`,
    `TestAllowHost_AdmitsExactlyTheNamesItIsGiven`,
    `TestRequestGuard_EachBindClassWithAndWithoutAllowHost`,
    `TestMachineNames_HostnameIsServedOnEveryBindClass`,
    `TestMachineNames_ResolverNamesAreServedAndForwardResolutionAdmitsNothing`,
    `TestMachineNames_ARefusedNameStartsOneRateLimitedRefresh`,
    `TestServe_GatheringNeverStallsOrStopsTheStartup`,
    `TestRunServer_ShutdownDoesNotWaitForARefresh`, and by
    `tests/test_35_web_interface.py` and `tests/test_55_error_string_parity.py`.

### Changed

- **Security-relevant: `rmp web` no longer checks the request's host name by
  default** (`2935996`, #660; `SPEC/WEB.md § Security and Constraints`, rules 1,
  3 and 13). Without `--allow-host`, only the port is checked, on every bind: a
  request that names any host with the bound port is served, so the interface is
  reachable through the machine's hostname, its mDNS name and VPN names such as
  Tailscale MagicDNS. In `1.21.0` a loopback bind served only `127.0.0.1`,
  `localhost`, `[::1]` and the bind host, and refused every other name with `403`.
  Measured on a loopback bind with both binaries: `Host: evil.example:<port>` and
  `Host: <hostname>:<port>` received `403` from `1.21.0` and `200` from `1.22.0`;
  a request naming the wrong port received `403` from both.
  - **The default no longer defends against DNS rebinding.** A page whose name is
    rebound to the interface's address is treated by the browser as the
    interface's own origin, passes the cross-site refusal, and is served: it can
    read every roadmap and run any Cypher statement, writes included, against any
    roadmap's knowledge graph. `--allow-host` is the defence. The cross-site
    refusal (rule 14) is unchanged.
  - No request that `1.21.0` served is refused by `1.22.0`.
  - No setting reproduces the `1.21.0` check exactly: `--allow-host` requires at
    least one name, and it also admits the machine's own names and, on a specific
    bind, `localhost`.
- **The web interface is built on Tabler `v1.8.0`, and its icons are inline SVG**
  (`f49a847`, `c3426b9`, rmp tasks #649, #650 and #651; `SPEC/WEB.md § UI
  Framework`, rule 23; `SPEC/BUILD.md § Vendored Web Assets`, rules 3, 5 and 9).
  - The vendored Tabler CSS, JavaScript and vendors stylesheet are those of
    `@tabler/core` `1.8.0`; ApexCharts stays `7.0.0`, the release Tabler `1.8.0`
    pins.
  - The Tabler Icons webfont (`tabler-icons.min.css` and 48 `.woff2` files) is
    removed, and `/static/vendor/tabler-icons/tabler-icons.min.css` now answers
    `404`. The 19 outline icons the pages use are vendored unmodified from
    `@tabler/icons` `3.55.0` under `static/vendor/tabler-icons/outline/` and are
    rendered inline as `<svg>` elements, with `aria-hidden="true"`, through one
    template helper, `icon`. An unknown icon name fails the template, so no page
    is served with a missing icon.
  - The project's nine `.bg-*-lt` badge colour overrides are removed: on Tabler
    `1.8.0` every badge variant reaches at least 4.5:1 contrast with the vendored
    colours alone. Icons that are direct children of a button no longer carry the
    `me-1` utility; Tabler's own `.btn .icon` rule spaces them.
  - The sprint-board column toggle and the graph labels-sidebar toggle switch
    between their two icons through the `hidden` attribute.
- **The vendored D3.js is `v7.9.2`** (was `v7.9.0`; `34be673`, #655). The commit
  records `7.9.1` and `7.9.2` as packaging and tooling releases, with every `d3.*`
  name `static/graph.js` uses still exported. d3-sankey stays `v0.12.3`.

### Changed - dependencies

| Module or tool | `1.21.0` | `1.22.0` | Note |
|---|---|---|---|
| Go (`go.mod` floor) | `1.27.3` | `1.27.4` | `88a3d92`; see **Security** |
| `github.com/dlclark/regexp2/v2` | `v2.11.0` | `v2.14.0` | `79054a4` |
| `github.com/yuin/goldmark` | `v1.8.6` | `v1.8.7` | `79054a4` |
| `golang.org/x/sys` | `v0.49.0` | `v0.50.0` | `f09e34b` |
| `golang.org/x/text` | `v0.43.0` | `v0.44.0` | `79054a4`; Unicode data stays `17.0.0` |
| `modernc.org/sqlite` | `v1.61.0` | `v1.64.0` | `79054a4`; the bundled SQLite stays `3.54.1` |
| `modernc.org/libc` (indirect) | `v1.79.1` | `v1.82.14` | `79054a4` |
| `modernc.org/memory` (indirect) | `v1.12.1` | `v1.13.1` | `79054a4` |
| `actions/setup-go` (CI and release) | `v7.0.0` | `v7.1.0` | `b453a13` |
| Tabler (vendored web asset) | `v1.7.1` | `v1.8.0` | `f49a847` |
| Tabler Icons (vendored web asset) | `v3.50.0` (webfont) | `v3.55.0` (SVG files) | `f49a847` |
| D3.js (vendored web asset) | `v7.9.0` | `v7.9.2` | `34be673` |

  The indirect modules `roaring/v2` (`v2.32.1`), `bitset` (`v1.30.0`),
  `go-strftime` (`v1.2.0`) and `golang.org/x/exp` move with them (`1a266e4`).
  GoGraph stays `v0.17.2` and chroma stays `v2.27.0`.

### Security

- **The Go floor `1.27.4` fixes GO-2026-6859** (`net/http`: HTTP/1 server crash
  from a `MaxBytesReader` header race), which `govulncheck` reported as reachable
  from `rmp web`'s server and from `rmp skills install`'s HTTP client (`88a3d92`,
  #652; `SPEC/BUILD.md § Go Toolchain`). The floor now covers fifteen reachable
  standard-library advisories. `govulncheck ./...` reports no vulnerabilities on
  the released tree.
- **The default host check of `rmp web` is relaxed**; see **Changed**.

### Internal

These change no output of the binary.

- **The `#nosec G203` of the icon helper is registered** in `.gosec.yaml`
  (`c857c22`, #650): the register counts 80 suppressions, 63 outside test files.
  This restored `TestNosecRegisterAccountsForEverySuppressionInTheSource`, which
  `f49a847` had broken between the two releases.
- **`knowledge-model.md` is removed** from the repository root (`a09a7ce`),
  together with the three tests whose subject it was (`e4434e1`, #658);
  `SPEC/GRAPH.md § Node Key Uniqueness` no longer cites it. The `rmp graph`
  feature and the tests of its acceptance criterion 31 are unchanged.
- **Tests:** new Go tests for the icon helper, the vendored SVG files, the CSS
  colour functions Tabler `1.8.0` uses, the machine names and the host check;
  `tests/test_35_web_interface.py` and `tests/test_55_error_string_parity.py`
  follow the new markup, the new default and the new error line;
  `cmd/rmp/workflow_e2e_job_test.go` names `actions/setup-go` `v7.1.0`.
- **Project documents:** `CLAUDE.md` working-practice revisions (`d48a3b4`,
  `a09a7ce`); the `SPEC/BUILD.md` verification checklist names the seven direct
  dependencies (`1a4a1be`, #659).
- **The release cut aligns both shipped skills with `1.22.0`**, and the
  `knowledge-authority` skill records that `1.22.0` is built against GoGraph
  `v0.17.2`. The README heading of the web interface's security paragraph no
  longer describes the host allowlist as the default.

### Known Issues

- **Node `id()` values jump across a restart of `rmp graph serve`** and are not
  dense (#634). Identity is the `key` property, never `id()`.
- **While a write cut by the statement budget rolls back, an unlabelled read can
  observe uncommitted state** (#633).
- **A write of a `UNIQUE` value that a concurrent transaction is freeing can be
  refused** with `Neo.ClientError.Schema.ConstraintValidationFailed`, and the
  shipped clients do not retry it (#638).
- **`rmp audit list --help` still says `TASK_STATUS_BACKLOG` carries `null` "from
  'task stat'"**, which `task stat` cannot produce since `1.18.0`.
- **`rmp backlog --help` and `rmp backlog list --help` still say no 0-9
  validation is enforced on `--priority`.** The binary refuses `-p 12` with exit
  `6`.
- **`1.22.0` does not re-check sprint membership on open**, as in `1.21.0`.
- **`modernc.org/libc` is a later release than `modernc.org/sqlite` requires**
  (`v1.82.14` against the `v1.80.1` that `modernc.org/sqlite v1.64.0` declares).
  The project accepts the risk deliberately (`SPEC/BUILD.md § SQLite Driver
  Rules`).
- **The web query bar's `EXPLAIN`/`PROFILE` prefix check runs outside the
  5-second budget**, because the engine's parser takes no context.

### Notes

- **`1.22.0` is `MINOR` under a strict reading of Semantic Versioning 2.0.0.**
  The release adds an optional flag and relaxes a refusal: no invocation that
  `1.21.0` accepted is refused, no request that `1.21.0` served is refused, and
  the AI Agent Contract only gains entries, apart from the revised texts of
  `rmp web` and `tool.binary_version`. The relaxation withdraws the DNS-rebinding defence from
  the default, which is a security-relevant change recorded above; it does not
  make any working use fail.
- **No SQLite schema change.** Databases stay at schema `1.17.0`.

## [1.21.0] - 2026-11-03

### Added

- **`rmp graph serve` reports its processor parallelism on every start**
  (`5ab6696`, `f487e36`, rmp tasks #645 and #647;
  `SPEC/GRAPH.md § Processor Parallelism`, `SPEC/COMMANDS.md § Serve Output`).
  Before the listener is bound, the server writes one `INFO` record to stderr
  with the message `processor parallelism` and the attributes `source`,
  `gomaxprocs` and, when `source` is `derived`, `cpus`. Every parallel worker
  count of the graph engine is read from the Go runtime's `GOMAXPROCS` setting,
  so this record states the one value that governs them.
  - **The setting itself is not changed.** When the `GOMAXPROCS` environment
    variable is absent or empty, the Go runtime's default stays in force
    (`source=derived`, `gomaxprocs` equal to `cpus`, the usable CPU count), and
    the runtime keeps updating it when the CPU affinity mask or the cgroup quota
    changes. When the variable is set, the operator's value is left unchanged
    (`source=environment`, no `cpus` attribute).
  - `5ab6696` first set `GOMAXPROCS` to twice the usable CPUs; `f487e36`
    withdrew that before any release, because the measurement of rmp task #646
    found no significant difference between the two values. No released binary
    has set `GOMAXPROCS`.
  - The parallel-scan threshold, the memory budgets and the connection and
    transaction quotas are unchanged.
  - Covered by `TestProcessorParallelism_Derivation`,
    `TestSettleProcessorParallelism_LeavesTheSettingAndRecords`,
    `TestServe_DerivesProcessorParallelismBeforeTheAnnouncement`,
    `TestServe_LeavesAnEnvironmentParallelismUnchanged` and
    `TestServe_ARefusedStartWritesNoParallelismRecord`.

### Changed

- **Compatibility: on a `rmp graph serve` start that fails at or after the bind,
  the `Error:` line is no longer the first line of stderr** (`5ab6696`,
  `c91e305`, #648; `SPEC/GRAPH.md § Server Startup`, step 5, and
  `§ Processor Parallelism`, rule 4; `SPEC/COMMANDS.md § Serve Output`). This
  covers a failure at the bind itself, at the pre-migration backup, at the store
  open and at the engine construction. The `processor parallelism` record
  precedes the `Error:` line, and stdout stays empty. With `AI_AGENT=1` the
  AI-agent hint line and its blank line come first, then the record, then the
  `Error:` line; otherwise the record is the first line and the hint follows the
  `Error:` line. A start refused before the bind (steps 1 to 4) writes no record,
  so its stderr is unchanged. A script that reads the error with `head -1` must
  select it with `grep '^Error:'` instead.
- **On a successful start, the `processor parallelism` record precedes the two
  startup warnings on stderr** (`5ab6696`), and all three still reach stderr
  before the socket object reaches stdout. The stdout announcement is unchanged.

### Internal

These change no output of the binary.

- **The E2E suite expects the record** (`5ab6696`, `c91e305`):
  `tests/base_test.py` gains `split_serve_failure_stderr`, which validates the
  single leading record (its `source`, `gomaxprocs` and `cpus` attributes, its
  UTC timestamp and its position relative to the AI-agent hint) and returns the
  stderr after it; `tests/test_65` asserts the record and then the `Error:` line
  on a failed bind; `tests/test_55` accepts the record ahead of the bind and
  backup failure lines only; `tests/test_69` expects it among the startup
  records of a healthy server.

### Notes

- **`1.21.0` is `MINOR` under a strict reading of Semantic Versioning 2.0.0**,
  and matches the owner's decision of 2026-11-03. The release adds one stderr
  diagnostic record. The project's output contract places machine-readable
  output on stdout, which is unchanged; the reordering of stderr on a late
  `rmp graph serve` failure is recorded above as a compatibility note.
- **No SQLite schema change.** Databases stay at schema `1.17.0`.
- **No dependency change.** `go.mod` and `go.sum` are unchanged since `1.20.0`;
  the graph engine stays at GoGraph `v0.17.2`.

## [1.20.0] - 2026-10-28

### Added

- **`rmp skills install` installs the two agent skills `rmp` ships**
  (`2f6a484`, `10f14a3`, `38e5d02`; `SPEC/SKILLS.md § Skills Install Command`,
  `SPEC/COMMANDS.md § Skills Management`). It downloads the archive of the
  repository's `main` branch from `github.com` over HTTPS, extracts only
  `skills/roadmap-manager` and `skills/knowledge-authority` into a private
  staging directory, validates them, and replaces both skills entirely in the
  first skills directory that accepts them: global
  (`/etc/claude-code/.claude/skills` on Linux), then user
  (`$CLAUDE_CONFIG_DIR/skills` or `~/.claude/skills`), then project
  (`.claude/skills` in the working directory). Every other skill is left
  untouched. The replacement is rename-based with rollback, so the installed
  skills are never left partially replaced.
  - It is non-interactive and has no confirmation flag: `--yes` and `--force`
    are unknown flags, refused with exit `2` before anything is downloaded.
  - It operates on no roadmap and does not accept `-r`.
  - On success it writes one JSON object, `{"scope", "directory", "skills",
    "source", "skipped"}`; each tier tried and not used is a warning on stderr
    and an element of `skipped`.
  - `SIGINT` or `SIGTERM` undoes the swap in progress, removes the temporary
    directories and exits `130` with nothing on stdout.
  - GitHub publishes no checksum for a branch archive, so none is verified; the
    integrity of what is installed rests on the authenticated HTTPS connection
    and the structural validation of the archive.
- **Each shipped skill states when to run the command** (`10f14a3`): after `rmp`
  is installed or upgraded, and when its declared `rmp-version` differs from
  `rmp --version`. The AI Agent Contract gains the `skills` command and the
  pitfall `skills_install_confirmation_flag`; nothing else in it changes.

### Fixed

- **A graph store killed twice, the first time with a torn log tail, opens
  again** (`57714ee`, rmp task #631). Each open restarted the write-ahead log's
  transaction sequence at `1`, so the log could hold two transactions under one
  number, and recovery then refused the store
  (`op names a node key the commit annex does not bind`). The sequence now
  resumes from the recovered maximum on every open. Covered by
  `TestServe_ResumesTheTransactionSequenceAcrossATornReopen`.
- **A store whose recovery did not replay the log cleanly is refused instead of
  served** (`57714ee`, #632). Serving it could acknowledge writes that a restart
  then lost. `rmp graph serve` exits `1` under `utils.ErrGraphStore` with the
  new line
  `Error: graph store error: graph store recovery was not clean; the write-ahead log was left unchanged and the store was not served: <detail>`.
  Covered by `TestServe_RefusesAStoreWhoseRecoveryWasNotClean` and `tests/test_55`.
- **A fail-stopped graph engine shuts the server down** (`57714ee`, #635). The
  engine fail-stops when a commit-time index update fails, and then refuses
  every statement. The server now recognises it, performs no further fold or
  shutdown checkpoint, drains, and exits `1` under `utils.ErrGraphServer` with
  the new line
  `Error: graph server error: the graph engine fail-stopped and refuses every statement; the server has shut down. Restart rmp graph serve to rebuild the indexes from the store.`
  Every acknowledged commit stays durable. Covered by
  `TestServe_AFailStoppedEngineShutsTheServerDownWithoutAFold`.
- **The graph store closes the engine before releasing its lock** (`57714ee`,
  #636), so no GoGraph goroutine outlives the server. Covered by
  `TestServe_LeavesNoGoGraphGoroutineBehind`.
- **GoGraph's recovery warnings use the server's log format** (`9c1462f`, #640).
  The `WARN` record the engine's recovery writes before the store opens was
  rendered with the standard `log` package's local-time prefix; it is now a
  server record with a UTC `Z` timestamp, as
  `SPEC/GRAPH.md § Server Diagnostics on Stderr` requires. Covered by
  `TestServe_UncleanRecoveryWritesOnlyServerRecordsToStderr`, under a non-UTC
  `TZ`.

### Internal

These change no output of the binary.

- **README and `DOCS/commands/skills.md`** document `rmp skills install` and
  when to run it (`38e5d02`).
- **The specification documents three limitations of GoGraph `v0.17.2`**
  (`57714ee`, #633, #634, #638; `SPEC/GRAPH.md`): see **Known Issues**.
- **The shipped `knowledge-authority` skill is re-measured on GoGraph `v0.17.2`**
  (`69090e1`, #639): the socket path limits are corrected to the measured values,
  and the census and integrity queries carry a caution about unlabelled reads
  during a rollback. The release cut aligns both skills with `1.20.0`.
- **New tests**: 33 Go tests of `internal/skillsinstall` against a local
  `httptest` server, with no network and no real user directory (`10f14a3`); the
  E2E suite `test_79` (`10f14a3`); the recovery and fail-stop regression tests
  above (`57714ee`, `9c1462f`). `tests/test_55`, `test_60` and `test_70` follow
  the new error lines and the new command.
- **The engine-constructor gate recognises the recovery handoff**, and the test
  helper `WALFrame` exposes each record's transaction sequence (`57714ee`).

### Known Issues

- **Node `id()` values jump across a restart of `rmp graph serve`** and are not
  dense (#634; `SPEC/GRAPH.md`). Measured with both `1.19.0` and `1.20.0`: a node
  created before a restart received `id()` `140`, the next one after it `165`.
  Identity is the `key` property, never `id()`.
- **While a write cut by the statement budget rolls back, an unlabelled read can
  observe uncommitted state** (#633). Reads anchored on a label or filtered on a
  property value stay correct, and the exposure ends with the rollback.
- **A write of a `UNIQUE` value that a concurrent transaction is freeing can be
  refused** with `Neo.ClientError.Schema.ConstraintValidationFailed`, and the
  shipped clients do not retry it (#638); the same write run again succeeds.
- **`rmp audit list --help` still says `TASK_STATUS_BACKLOG` carries `null` "from
  'task stat'"**, which `task stat` cannot produce since `1.18.0`.
- **`rmp backlog --help` and `rmp backlog list --help` still say no 0-9
  validation is enforced on `--priority`.** The binary refuses `-p 12` with exit
  `6`.
- **`1.20.0` does not re-check sprint membership on open**, as in `1.19.0`.
- **`modernc.org/libc` is a later release than `modernc.org/sqlite` requires**
  (`v1.79.1` against the `v1.79.0` that `modernc.org/sqlite v1.61.0` declares).
  The project accepts the risk deliberately (`SPEC/BUILD.md § SQLite Driver
  Rules`).
- **The web query bar's `EXPLAIN`/`PROFILE` prefix check runs outside the
  5-second budget**, because the engine's parser takes no context.

### Notes

- **`1.20.0` is `MINOR` under a strict reading of Semantic Versioning 2.0.0**,
  and matches the owner's decision of 2026-10-28. The release adds a command and
  fixes defects. Apart from `tool.binary_version`, the AI Agent Contract only
  gains entries. The two new `rmp graph serve` exit-`1` lines replace serving a
  store or an engine that could no longer guarantee durability or answer any
  statement; the `1.19.0` specification promised neither behaviour, so they are
  classified as fixes.
- **No SQLite schema change.** Databases stay at schema `1.17.0`.
- **No dependency change.** `go.mod` and `go.sum` are unchanged since `1.19.0`;
  the graph engine stays at GoGraph `v0.17.2`.

## [1.19.0] - 2026-10-28

### Changed - BREAKING

These changes come from the graph engine upgrade, GoGraph `v0.15.0` to `v0.17.2`
(`5687e48`, `1550047`, `72cc0d1`), and are specified in `47ca57e`. They affect
`rmp graph client` only. Each was measured on 2026-10-28 by running the same
statement against a `v1.18.0` binary built from its tag and against the `1.19.0`
tree, each in an isolated `HOME`.

- **`PROFILE` of a writing statement executes the write.** `1.18.0` refused it
  with exit `1`, the line
  `graph query failed: An internal error occurred. See server logs for details (session: <id>)`,
  and nothing written. `1.19.0` commits the statement once, exits `0`, and
  publishes the `profile` tree beside the rows. A caller who wants a writing
  statement's plan without its effect uses `EXPLAIN`, which executes nothing
  (`SPEC/GRAPH.md § Query Plans: The EXPLAIN and PROFILE Prefixes`, rule 4).
- **`counters` can appear beside `profile`.** `1.18.0` published, in
  `SPEC/DATA_FORMATS.md § Graph Query Counters` rule 5, that a consumer may rely
  on never seeing `counters` beside `plan` or `profile`. That guarantee now holds
  for `plan` only: a `PROFILE` of a statement that changed the graph publishes
  `counters` after `profile`, with the values the same statement publishes
  without the prefix.
- **A property value that is a list holding `null` is refused.** `1.18.0`
  accepted it with exit `0` and stored it other than as written: an assignment
  stored nothing, a map entry was dropped, an inline map stored the list without
  its `null` elements. `1.19.0` refuses every write form with exit `1` and the
  parse-or-execution line ending in the engine's diagnostic
  (`a list containing null is not a valid property value`); the statement writes
  nothing (`SPEC/GRAPH.md § What Groadmap Does Not Check`, item 9).
- **A field too long for the store's durable format has its own error line.**
  `1.18.0` reported it through
  `Error: graph engine error: graph query failed: <engine diagnostic>`. `1.19.0`
  writes the line `SPEC/COMMANDS.md § Client Error Cases` already published,
  `Error: graph engine error: graph field too long; nothing was written. Shorten the field the engine names: <engine diagnostic>`,
  selected by the two failure codes the engine's server now assigns
  (`Neo.ClientError.Schema.TokenLengthError`,
  `Neo.ClientError.Data.DataUnsupportedByStoreFormat`). The exit code (`1`) and
  the sentinel are unchanged. The web graph data endpoint answers the condition
  as an `execution` failure carrying the engine's diagnostic.
- **Migration guidance.** A script that relied on `PROFILE` to keep a write
  harmless must use `EXPLAIN`. A consumer that assumed `counters` and `profile`
  exclusive must accept both. A writer that stored lists holding `null` must
  drop the `null` elements first. A program that matched `graph query failed: `
  to detect an over-long field must match `graph field too long; ` instead.

### Added

- **Web: a roadmap dashboard is the landing page** (`5bf0457`, `479b0c9`,
  `2a491dc`, `7ac0a75`, `ad926a5`). `GET /roadmaps/{name}` shows a KPI row (open,
  completed and backlog tasks, each with a type-breakdown donut, and the average
  velocity `rmp stats` reports), the current sprint with its progress row and
  segmented status bar, work in progress, the highest-severity open tasks,
  upcoming sprints and recent activity. Every figure is read in one read-only
  transaction, reusing the CLI's own velocity and audit queries. The chart data
  travels in an `application/json` element, so the Content-Security-Policy keeps
  `script-src 'self'`. ApexCharts and the Tabler vendors stylesheet are vendored
  for the charts.
- **Web: a Sprint progress card on the sprint page** (`c8c48bd`, `3918718`): a
  radial gauge of the member tasks in the `WAITING`, `DOING` and `CLOSED` board
  columns beside Sprint details, with the completed percentage at its centre, a
  server-rendered legend and the total in the subheader (`<n> Tasks`). Its counts
  equal the board's column badges by construction.
- **`graph serve` backs up a store in the earlier on-disk format before the
  engine converts it** (`5687e48`). See **Changed** below, and the new error
  line `Error: graph store error: graph store backup failed; the store was not migrated: <detail>`
  (exit `1`), written when the backup cannot be completed; the store is then
  neither opened nor converted.
- **The GitHub Release body is the version's `CHANGELOG.md` section**
  (`005a8fd`). `scripts/changelog-section.sh` extracts it; the release workflow
  fails before creating a release when the section is missing, empty or
  duplicated.

### Changed

- **Web: the sprints page moves to `/roadmaps/{name}/sprints`** (`5bf0457`).
  Measured: under `1.18.0`, `GET /roadmaps/{name}` answered `200` with the
  sprints page and `/roadmaps/{name}/sprints` answered `404`; under `1.19.0` the
  first answers `200` with the dashboard and the second `200` with the sprints
  page. The sidebar lists Dashboard, Sprints, Tasks, Audit and Graph, and the
  roadmap index links land on the dashboard. A bookmark of the old landing URL
  now opens the dashboard.
- **The graph store converts one way on its first `1.19.0` start**
  (`5687e48`, `1550047`). `rmp graph serve` copies a store that still keeps its
  write-ahead log in the single-file format to
  `~/.roadmaps/<name>/graph-backup-<T>/`, lets the engine convert it during the
  open, and removes the copy once the conversion has succeeded, reporting both
  steps on stderr at `INFO`. The copy is kept, and its path reported, when the
  conversion or the open fails. The converted store holds `wal.control` and
  `wal.d/`. Measured: a store written by `1.18.0` was converted and served by
  `1.19.0` with its 4 nodes intact; `1.18.0` then refused it with exit `1` and
  `Error: graph store error: graph store unavailable: wal: unsupported frame version`.
  There is no way back except restoring a backup taken before the upgrade
  (`SPEC/GRAPH.md § Graph Store Format Migration`).
- **Relationship writes reach the relationship the statement bound**
  (`5687e48`). Under `1.18.0` each of the following reported success while
  acting on the wrong relationship or on none
  (`SPEC/GRAPH.md § What Groadmap Does Not Check`, items 4 and 8):
  - `REMOVE e.k` through an incoming or undirected pattern removes the property
    from every relationship the pattern bound, and the counters count each
    removal. Measured: `MATCH (v:Test {key:'t1'})<-[e]-(s) REMOVE e.last_commit`
    left the property in place under `1.18.0` and removed it under `1.19.0`,
    reporting `propertiesWritten: 1`.
  - A `MERGE` that matches over a node pair joined several times in the
    pattern's direction matches every such relationship, one row each, so
    writes, `DELETE` and the counters act on exactly the matched relationships;
    an inline-map `MERGE` no longer creates a duplicate.
  - `DELETE` through a relationship bound by `CREATE` deletes the created
    relationship, not a pre-existing one of the pair.
  The first was measured; the other two are covered by
  `internal/commands/graph_mergebinding_test.go` and
  `graph_relwrite_test.go`. The sound forms the skills and the specification
  recommended, a re-binding
  outgoing `MATCH` or an assignment of `null`, remain correct.
- **A statement cut by the 5-second budget leaves, at most, node-identifier
  reservations in the write-ahead log** (`5687e48`), which change no node,
  relationship, property, label, index or constraint. `1.18.0` left the log as
  the statement found it (`SPEC/GRAPH.md § Statement Time Budget`, rule 3).
- **Web: rendered Markdown follows CommonMark line breaks** (`d102b44`). A single
  newline inside a paragraph is a soft break, shown as a space; two trailing
  spaces or a trailing backslash still produce `<br>`. `1.18.0` rendered every
  newline as `<br>`. Plain multi-line graph property values keep their breaks.
- **Web: rendered Markdown fills its container** (`b1ba436`); the `80ch` cap on
  the sprint page is removed.
- **Web: the vendored Tabler is upgraded from `v1.6.0` to `v1.7.1`, and Tabler
  Icons from `v3.46.0` to `v3.50.0`** (`5687e48` to `v1.6.1` and `v3.49.0`, then `e178208`).
  The icon font is served as 48 `unicode-range` `woff2` chunks instead of one
  `woff2`, `woff` and `ttf`. Every page renders a `<main>` holding the page
  header and body, and the six scrollable tables are focusable, labelled
  regions.
- **The CI workflow publishes nothing** (`3d97685`, `c7fdf44`). The `dev`
  pre-release and the CI build artefacts are removed; `release.yml` is the only
  workflow that publishes. The release process now requires a green CI run on
  `main` before the tag is pushed (`SPEC/VERSION.md § Release Process`).

### Changed - dependencies

| Module or tool | `1.18.0` | `1.19.0` | Note |
|---|---|---|---|
| Go (`go.mod` floor) | `1.27.1` | `1.27.3` | `5687e48` (`1.27.2`), `72cc0d1` (`1.27.3`); see **Security** |
| `github.com/FlavioCFOliveira/GoGraph` | `v0.15.0` | `v0.17.2` | `5687e48` (`v0.16.0`), `1550047` (`v0.17.0`), `72cc0d1` (`v0.17.2`) |
| `github.com/dlclark/regexp2/v2` | `v2.2.1` | `v2.11.0` | `5687e48`, `72cc0d1` |
| `golang.org/x/sys` | `v0.48.0` | `v0.49.0` | `1100822` |
| `golang.org/x/text` | `v0.42.0` | `v0.43.0` | `5687e48` |
| `modernc.org/sqlite` | `v1.59.0` | `v1.61.0` | `5687e48`, `72cc0d1` |
| `modernc.org/libc` (indirect) | `v1.76.0` | `v1.79.1` | `5687e48`, `72cc0d1` |
| `golangci-lint` (Makefile pin) | `v2.14.0` | `v2.15.0` | `9ec078d` |
| `gosec` (Makefile pin) | `v2.29.0` | `v2.30.0` | `5687e48`, `9ec078d` |
| Python for the E2E job (CI and release) | `3.12` | `3.14` | `9ec078d` |
| Tabler (vendored web asset) | `v1.6.0` | `v1.7.1` | `5687e48`, `e178208` |
| Tabler Icons (vendored web asset) | `v3.46.0` | `v3.50.0` | `5687e48`, `e178208` |
| ApexCharts (vendored web asset) | — | `7.0.0` | New, `5bf0457` |

  The indirect modules `roaring/v2`, `bitset`, `go-humanize`, `go-strftime` and
  `golang.org/x/exp` move with them (`5687e48`, `72cc0d1`).

### Fixed

- **A failed graph statement no longer replaces an existing relationship**
  (`5687e48`; `SPEC/GRAPH.md § Error Handling and Exit Codes`, rule 9).
  Measured: after `CREATE (a:Svc {key:'api'})-[:OLD {p:1}]->(b:Svc {key:'db'})`,
  the failing statement
  `MATCH (a:Svc {key:'api'}),(b:Svc {key:'db'}) CREATE (a)-[:NEW]->(b) WITH a RETURN 1/0`
  left the pair joined by `NEW` with no properties under `1.18.0`, and by
  `OLD {p: 1}` under `1.19.0`.
- **A property value the engine cannot store is refused with the engine's own
  diagnostic** (`5687e48`). Measured: `CREATE (n:Probe {key:'map', bad:{a:1}})`
  exits `1` under both; `1.18.0` wrote generic text naming only the session,
  `1.19.0` ends the line in
  `InvalidPropertyType: a nested list or map is not a valid property value`.
- **Graph server memory is released at the end of a statement that overlapped a
  release** (`c67db02`). A release made while a statement ran counted that
  statement's live heap into the baseline, so its end never passed the growth
  gate and up to 2 GiB stayed resident.

### Security

- **Every entry of the graph store is `0700` or `0600`** (`0be25e0`). GoGraph
  created `snapshot/`, `snapshot/indexes/` and its fold staging directory at
  `0750`. `rmp graph serve` now sets its umask to `0077` first, on POSIX, and
  repairs the modes of the whole store before opening it; an entry it cannot fix
  fails the start with `utils.ErrGraphStore`.
- **The Go floor `1.27.3` fixes ten standard-library advisories reachable from
  Groadmap's code** that the `1.27.1` floor of `1.18.0` did not:
  GO-2026-6599 and GO-2026-6600 (`html/template`); GO-2026-6603, GO-2026-6609,
  GO-2026-6611, GO-2026-6612, GO-2026-6613 and GO-2026-6617 (`net/http`);
  GO-2026-6607 (`crypto/tls`); GO-2026-6809 (`crypto/x509`)
  (`5687e48`, `72cc0d1`; `SPEC/BUILD.md § Go Toolchain`). `govulncheck ./...`
  reports no vulnerabilities on the released tree.

### Internal

These change no output of the binary.

- **New E2E suite `test_78`** for the changelog section extraction (`005a8fd`);
  new Go tests for the store migration, the write-ahead-log state, fold retention,
  store modes, the shutdown drain, the dashboard and the sprint progress card.
- **Test determinism fixes** (`61d9dfb`, `d83e05d`, `d2f5c9e`, `eeaac2f`,
  `acb2c8f`): tests select records by id or operation where the order admits
  ties, and drive the log sink and the memory releaser deterministically.
- **The gosec suppression register accounts for every annotation again**
  (`46cc54d`), and five directory `chmod` calls to `0700` are registered as
  justified (`5687e48`).
- **The vendored-asset rules name ApexCharts** (`87bf9f7`); a code comment on
  sprint position uniqueness is corrected (`1d6e941`).
- **The shipped `knowledge-authority` skill** states the measured `DROP INDEX`
  counters (`05bcb22`) and the behaviour of each engine (`5687e48`, `1550047`).
- **Project instructions** (`fb60f18`, `4d35c14`).

### Known Issues

- **`rmp audit list --help` still says `TASK_STATUS_BACKLOG` carries `null` "from
  'task stat'"**, which `task stat` cannot produce since `1.18.0`.
- **`rmp backlog --help` and `rmp backlog list --help` still say no 0-9
  validation is enforced on `--priority`.** The binary refuses `-p 12` with exit
  `6`.
- **`1.19.0` does not re-check sprint membership on open**, as in `1.18.0`.
- **`modernc.org/libc` is a later release than `modernc.org/sqlite` requires**
  (`v1.79.1` against the `v1.79.0` that `modernc.org/sqlite v1.61.0` declares).
  The project accepts the risk deliberately (`SPEC/BUILD.md § SQLite Driver
  Rules`).
- **The web query bar's `EXPLAIN`/`PROFILE` prefix check runs outside the
  5-second budget**, because the engine's parser takes no context. The release
  notes give the detail.

### Notes

- **Why this is `1.19.0`, and what the number does not tell you.** A strict
  reading of Semantic Versioning 2.0.0 gives `MAJOR`: the items under **Changed -
  BREAKING** withdraw a refusal and a guarantee that `1.18.0` published, refuse
  writes `1.18.0` accepted, and move a condition to another error line.
- **The number is the owner's decision, against the strict `2.0.0` reading,**
  taken on 2026-10-28 and recorded here, as for `1.18.0`. Do not read the minor
  digit as a promise that nothing breaks. Upgrading is safe unless a program of
  yours runs `PROFILE` on writing statements, assumes `counters` never accompanies
  `profile`, writes lists holding `null`, or matches the error line of an
  over-long graph field.
- **No SQLite schema change.** Databases stay at schema `1.17.0`.
- **The graph store is converted forward and is not rolled back.** Back up
  `~/.roadmaps/<name>/graph/` before the first `1.19.0` `graph serve` if you may
  need to return to `1.18.0`.

## [1.18.0] - 2026-10-02

### Changed - BREAKING

- **Sprint membership is now an enforced invariant, and six commands change
  behaviour to keep it.** The invariant has two halves: a sprint member is never
  in `BACKLOG`, and a task in `SPRINT`, `DOING` or `TESTING` always belongs to a
  sprint. One application guard checks it inside the transaction of
  `task create`, `task stat`, `task reopen`, `sprint add-tasks`,
  `sprint move-tasks`, `sprint remove-tasks` and `sprint remove` (`ea76fd8`).
  - **`task stat <ids> BACKLOG` is refused (exit `6`) for every sprint member.**
    `1.17.3` set the status and left the task in its sprint. A task now leaves its
    sprint only through `rmp sprint remove-tasks`, which is the one command that
    yields `BACKLOG`. A non-member is already `BACKLOG` or is `COMPLETED`, which
    has no transition to `BACKLOG`, so `task stat ... BACKLOG` can no longer
    succeed at all.
  - **A `COMPLETED` task stays in the sprint it was completed in.**
    `sprint move-tasks`, `sprint remove-tasks` and `sprint add-tasks` refuse it
    with exit `6` and the line
    `task N is COMPLETED in sprint #M; a completed task stays in the sprint it was completed in`.
    `1.17.3` moved it, through `move-tasks` and through `add-tasks` alike, and
    `remove-tasks` set it to `BACKLOG` and took it out of the sprint.
    `sprint remove` is refused while the sprint holds a `COMPLETED` member, with
    `cannot remove sprint #M: completed tasks stay in their sprint: #N`;
    `1.17.3` removed the sprint.
  - **An unfinished task changes sprint keeping its status.** `sprint move-tasks`,
    and `sprint add-tasks` naming a task held by another sprint, keep the task's
    status and tracking fields, and record the change under the new audit
    operation `TASK_SPRINT_CHANGE`. A move now writes three audit rows per task:
    `SPRINT_MOVE_TASK_OUT`, `SPRINT_MOVE_TASK_IN` and `TASK_SPRINT_CHANGE`.
  - **`task reopen` returns a `DOING`, `TESTING` or `COMPLETED` task to `SPRINT`
    inside its sprint, at its position.** `1.17.3` returned a `SPRINT`, `DOING`,
    `TESTING` or `COMPLETED` task to `BACKLOG`: the first three left their sprint,
    and a `COMPLETED` task stayed a member. A task already in `SPRINT` is now skipped
    with the stderr note `task #N is already in SPRINT`, exit `0`. `task reopen` is
    now refused (exit `6`) while the task's sprint is
    `CLOSED`, and when reopening `COMPLETED` tasks would take the sprint past its
    `max_tasks` cap (`7d4beff`). `1.17.3` reopened into a `CLOSED` sprint.
  - **`sprint add-tasks` counts against the `max_tasks` cap only the named tasks
    that are not already members of the sprint.** `1.17.3` counted every named
    task, so naming an existing member could exceed the cap.
  - **Migration guidance.** A script that parked sprint work with
    `task stat <id> BACKLOG` must call `rmp sprint remove-tasks -r <roadmap>
    <sprint-id> <id>` instead. A script that moved finished work between sprints
    must leave it where it is, or reopen it first. The schema `1.16.0` migration
    repairs existing violations once, on first open (see **Database migrations**
    below).

- **Stricter input validation, with new exit codes and error lines.** Each item
  below was measured against both binaries (`ea76fd8`, `7d4beff`).
  - **A repeated flag is a usage error (exit `2`) on every subcommand**:
    `Error: invalid input: repeated flag: -t`. `1.17.3` kept the last value.
  - **The priority and severity filters of `task list` and `backlog list` are
    range-checked.** `-p 12` is exit `6`
    (`priority must be between 0 and 9, got 12`); `1.17.3` returned `[]` with
    exit `0`.
  - **A bounded integer flag that is not an integer no longer leaks `strconv`
    text.** `-p x` still exits `2`, and now reads
    `invalid value for --priority: "x" is not an integer in 0-9`.
  - **A sign without digits is an id format error (exit `2`)**, not a range error
    (exit `6`): `task get -` now reads `invalid task ID: "-" (must be a positive integer)`.
  - **Date filters accept strict RFC 3339 or `YYYY-MM-DD` within
    `1970-01-01`..`9999-12-31`.** `--since 0001-01-01` is now refused with exit
    `6`; `1.17.3` accepted it.
  - **`comment-edit --type` refuses piped data with exit `2`**:
    `standard input carries data, but it is not read when --type is given; supply the new body with --body`.
    `1.17.3` exited `0` and ignored the data.
  - **A roadmap name's length is counted in characters**, not bytes: a 101-character
    name reads `(got 101)`, where `1.17.3` reported its 202 bytes.
  - **`roadmap list` and the web index omit a directory whose name breaks the
    roadmap name rules.** `1.17.3` listed `Bad Name`, `-dash` and `UPPER` beside
    valid roadmaps; `1.18.0` lists only the valid ones.
  - **A regular file in the place of a roadmap home is a roadmap that does not
    exist**: exit `4` (`resource not found: roadmap "<name>"`), and `404` on the
    web interface. `1.17.3` exited `1` with an operating-system error.
    `roadmap create` over such a file still exits `1`, now with the line
    `cannot create roadmap "<name>": <path> is occupied and is not a directory`.
  - **The ordering commands report a non-member with one line**,
    `task N is not in sprint #M` (exit `6`), where `1.17.3` printed
    `task N does not belong to sprint M`.
  - **A relative `HOME` is refused** (exit `1`):
    `home directory "<value>" is not an absolute path; refusing to locate the data directory under it`.
  - **`roadmap remove` is refused (exit `6`) while a graph server runs for the
    roadmap**: `cannot remove roadmap "<name>": a graph server is running for it; stop the server first`.
    `1.17.3` removed it.
  - **A database whose schema is newer than the binary is refused, with nothing
    written** (exit `1`):
    `<path> has schema version <x>, newer than schema version 1.17.0 supported by this rmp; upgrade rmp to open it`.
  - **Other opening changes:** a symbolic-link database file or sidecar is
    refused before any permission change, and a file that is not SQLite is
    refused. A zero-byte `project.db` is initialised; `1.17.3` failed on it with
    exit `1` and `no such table: tasks`.
  - **Every subcommand that takes `-r` lists the invalid-roadmap-name exit `6`** in
    its help and in the AI Agent Contract.
  - **`audit list --entity-id` uses the canonical invalid-ID line**:
    `invalid entity ID: "abc" (must be a positive integer)`, where `1.17.3` printed
    `invalid entity ID: abc`.
  - **Migration guidance.** A program that parses error lines or branches on exit
    codes must be checked against the items above. `rmp --ai-help` publishes every
    subcommand's exit-code conditions; its `schema_version` stays `2.0.0`, its
    command set and flag names are unchanged, and its `AuditOperation` enum gains
    `TASK_SPRINT_CHANGE`.

- **The plain-text help changes on every subcommand.** Each of the 55
  subcommand helps differs from `1.17.3`. Every subcommand except the three
  `roadmap` subcommands gains the repeated-flag condition under exit `2`; the
  subcommands that take `-r` gain the invalid-roadmap-name condition under exit
  `6`; the helps of the commands above describe their new behaviour. The `roadmap`
  helps change for other reasons: `roadmap list` states that entries breaking a
  name rule are skipped, `roadmap create` gains the occupied-entry exit `1`, and
  `roadmap remove` gains the graph-server refusal under exit `6`. Besides the
  version header, the global help changes two lines: `backlog` now reads "a BACKLOG
  task belongs to no sprint", and `web` no longer calls the interface read-only.
  The family helps of `task`, `sprint` and `audit` change. Only `rmp ai-help
  --help` is unchanged.

- **Web: each task has its own page, and the task modal and its JSON endpoint are
  gone** (`6d2251b`). `GET /roadmaps/{name}/tasks/{id}` serves a read-only page
  with the sprint context, the details, the four Markdown fields and the
  comments. `GET /roadmaps/{name}/tasks/{id}/data` now answers `404`; under
  `1.17.3` it answered `200` with the task as JSON. Sprint board cards, and task
  titles on the Tasks page, link to the task page. Migration: read task data with
  `rmp task get` instead of the endpoint.

- **Web: cross-site and foreign-host requests are refused** (`2f991be`). A request
  guard runs before routing on every request, `/static/` included. It enforces a
  `Host` allowlist per bind kind, and refuses a `Sec-Fetch-Site` other than
  `same-origin` or `none` and a foreign or `null` `Origin`, with a `403`
  `text/plain` answer. `1.17.3` answered `200` to each of these. A request the
  client abandoned is answered `499` and logged at `INFO`, never as a `5xx`.
  Migration: a reverse proxy or a client that sends another `Host` is refused.

- **Web: the Tasks page is one filtered, paginated list instead of a board**
  (`134c4ad`, `967740c`, `9dcb330`). The table has seven columns (ID, Title,
  Type, Status, Severity, Priority, Created), and the title is the only link.
  Filtering and pagination run on the server through the `q`, `sprint`,
  `status`, `type`, `page` and `size` query parameters; `status` and `type` are
  repeatable. Page sizes are 10, 25, 50 and 100; the default view shows every
  status except `COMPLETED`, 25 rows per page. The filter state persists in the
  `rmp_tasks_filters` cookie, and the route's responses carry `Vary: Cookie`.
  The "Min priority" and "Min severity" filters are removed, and their `priority`
  and `severity` URL parameters are now ignored. Search runs on the server through
  a GET form; under `1.17.3` it ran in the browser and rewrote the URL with
  `history.replaceState`.

- **Web: page titles read `<roadmap> - <area> - <hostname>`** (`4e7e971`), the
  index `Roadmaps - <hostname>`, and a task page `#<id> <title> - <roadmap> -
  <hostname>`. They no longer contain `Groadmap`.

- **Web: the sprint details datagrid holds only Created, Started and Closed**
  (`14db500`). The sprint order and capacity are no longer displayed. The sprint
  status summary line is removed (`b9d4163`).

### Added

- **The agent skills ship with the release** (`80e29ef`, `84d3327`).
  `skills/roadmap-manager` and `skills/knowledge-authority` are Claude Code
  skills that drive `rmp`. The release workflow packages them as
  `rmp-skills-v1.18.0.tar.gz` with `rmp-skills-v1.18.0.tar.gz.sha256`, and
  `install-skills.sh` installs the latest release's archive, after SHA-256
  verification, into `$CLAUDE_CONFIG_DIR/skills` or `~/.claude/skills`,
  replacing each of the two skills entirely and touching no other skill. A Go
  test holds both skills to the AI Agent Contract and to the binary version.
  For this release both skills were re-measured against the `1.18.0` binary and
  declare `rmp-version: "1.18.0"`.
- **Web: Markdown rendering of free-text fields** (`efc5f48`, `705c320`): the
  task requirement fields, acceptance criteria and completion summary, task and
  sprint comment bodies, and the sprint description render as HTML on the server.
  Raw HTML is omitted, a dangerous URL renders as text, external links open with
  `rel="noopener noreferrer"`, a remote image renders as a link to it, headings are
  demoted to `h4`-`h6`, and code blocks are highlighted.
- **Web: timestamps display as `YYYY-MM-DD HH:mm:ss` in UTC** inside a `<time>`
  element carrying the stored value (`6ffb033`). The CLI and JSON keep ISO 8601.
- **Web: collapsible sprint board columns** (`f7c2241`); a column with no task
  starts collapsed when the sprint holds at least one task (`8543d8a`).
- **Web: sprint board cards carry the id and the task type in their badge line**
  (`ce0f031`, `9d46a71`, `34e83b4`). The `#<id>`, a plain line under the title in
  `1.17.3`, becomes a black badge at the start of the badge line; severity now
  precedes priority (`S<n> P<n>`, where `1.17.3` showed `P<n> S<n>`); and a
  colour-coded task type badge is added. The sprint status badge sits in the page pretitle (`180a5a9`).
- **Audit operation `TASK_SPRINT_CHANGE`**, for a task that changed sprint and
  kept its status (`ea76fd8`).

### Changed

- **Database migrations: schema `1.14.0` → `1.17.0`**, run automatically and
  transactionally on first open.
  - `1.15.0` (`4c7153e`): drops six duplicate or prefix indexes and recreates the
    task and audit indexes as composites matching their `ORDER BY` clauses.
  - `1.16.0` (`ea76fd8`): repairs sprint-membership violations. An active task
    outside every sprint returns to `BACKLOG` with a `TASK_STATUS_BACKLOG` audit
    row; a sprint member in `BACKLOG` becomes `SPRINT` with a
    `TASK_STATUS_SPRINT` audit row. It then checks every task with the guard.
  - `1.17.0` (`9bb76da`): drops the unused `idx_sprints_created_at` index. No row
    changes.
  - The size `roadmap list` reports changes with the new index set. A freshly
    created roadmap measures 135,168 bytes under `1.18.0` and 155,648 under
    `1.17.3`; `4c7153e` records growth on its 20,000-task scenario.
- **`rmp web --help` states what the interface writes** (`2f991be`). It no longer
  says the interface never writes or is reachable only from the local machine. It
  says every page is read-only and no roadmap database is written, that the
  knowledge-graph query bar runs the Cypher typed into it, writes and deletes
  included, without authentication, and that on loopback no other machine can
  connect. `README.md` and `DOCS/commands/web.md` say the same.
- **Web: the vendored Tabler is upgraded from `v1.4.0` to `v1.6.0`**, CSS and
  JavaScript together (`b9d4163`), and the Inter italic face is vendored, so italic
  is no longer synthesised (`705c320`). The sprint board's three column counts sum
  to the sprint's task count. Dark-theme badge text and the focus outline meet
  WCAG 2.2 AA contrast on the Tasks list and the sprint board (`134c4ad`).
- **`roadmap create` builds `project.db` under a temporary name and claims it
  atomically**, so exactly one of several concurrent creators wins and the others
  exit `5` (`7d4beff`). Schema creation and its metadata run in one transaction,
  so a failure leaves no partial schema (`4c7153e`).
- **`graph serve` re-establishes mode `0700` on `~/.roadmaps/` and the roadmap
  home at start**, and its socket-length check also measures the transient
  staging path, refusing before any bind (`120e1e6`). It never creates a roadmap
  home (`7d4beff`).

### Changed - dependencies

| Module or tool | `1.17.3` | `1.18.0` | Note |
|---|---|---|---|
| Go (`go.mod` floor) | `1.27.0` | `1.27.1` | `9dfa598` |
| `github.com/yuin/goldmark` | — | `v1.8.6` | New. Markdown rendering (`efc5f48`) |
| `github.com/alecthomas/chroma/v2` | — | `v2.27.0` | New. Syntax highlighting (`efc5f48`) |
| `github.com/dlclark/regexp2/v2` | — | `v2.2.1` | New direct requirement, for one chroma lexer (`628d8c7`) |
| `golangci-lint` (Makefile pin) | `v2.13.1` | `v2.14.0` | `9dfa598` |
| `gosec` (Makefile pin) | `v2.28.0` | `v2.29.0` | `8e31cb4` |
| Tabler (vendored web asset) | `v1.4.0` | `v1.6.0` | `b9d4163` |
| Inter italic face (vendored web asset) | — | from `@fontsource-variable/inter` | `705c320`, SIL Open Font License 1.1 |

  `github.com/FlavioCFOliveira/GoGraph` stays at `v0.15.0`, and
  `modernc.org/sqlite` at `v1.59.0`. `goldmark-highlighting` was added in
  `efc5f48` and removed in `628d8c7`, so it is not a dependency of this release.
  The chroma lexers and the `github-dark` style are a generated, committed copy in
  `internal/highlight`, carrying chroma's MIT notice.

### Fixed

- **Concurrent `sprint add-tasks` processes no longer exit `1`** (`704e8e2`).
  Read-write SQLite transactions begin `IMMEDIATE`, so they wait under the busy
  timeout instead of receiving `SQLITE_BUSY` on the lock upgrade.
- **The loser of a concurrent `sprint start` or `sprint reopen` receives the
  refusal the sequential case prints** (`7d4beff`, `d48bb9e`). When the winner has
  opened the same sprint, the loser is refused with
  `cannot start sprint with status OPEN` or `cannot reopen sprint with status OPEN`
  (exit `6`). Under `1.17.3` it could instead receive the driver's text for
  `idx_one_open_sprint`, or, when it had read the sprint as `PENDING` before the
  winner committed, `sprint #N is already open — close it first`, as if another
  sprint were open. `7d4beff` repeats the status and open-sprint checks inside the
  transaction; `d48bb9e` makes the open-sprint check made before the transaction
  ignore the caller's own sprint. `sprint close` and every sequential invocation
  are unchanged.
- **A cancelled graph statement is no longer committed** (`2f991be`): the client
  closes the Bolt connection on cancellation, so the server cancels the
  statement. A deadline keeps its published outcome.
- **Migration `1.13.0` handles `v1.0.0`-release databases** lacking
  `sprint_tasks.position` and `idx_one_open_sprint`, and migration `1.1.0` is
  idempotent. One immutable fixture per released schema version and a chain test
  cover the full migration path (`7d4beff`).

### Security

- **Cross-site writes and DNS rebinding against `rmp web` are closed**
  (CWE-352, CWE-350; `2f991be`). See the request guard under
  **Changed - BREAKING**.
- **The graph server's socket is never connectable at a wider mode**
  (`120e1e6`). On POSIX it is bound inside a private `0700` staging directory, set
  to `0600` there, and hard-linked into place; before, another user could connect
  in the window before the `chmod`. Startup removes same-user staging residue.
- **Symbolic-link database files and sidecars are refused before any `chmod`**,
  and a non-SQLite file is refused (`7d4beff`).
- **Markdown is rendered safely** (`efc5f48`): raw HTML is omitted and dangerous
  URLs render as text. The Content-Security-Policy is unchanged.
- **The `rmp_tasks_filters` cookie is `HttpOnly` and `SameSite=Lax`**
  (`9dcb330`); `Secure` is deliberately unset because `rmp web` serves plain HTTP
  only, and `19b9dfe` registers that as a gosec G124 suppression.

### Performance

The figures below are the ones each commit recorded when it was made. They are
attributed, not re-measured: `52f21a2` removed every
benchmark and measurement test, so no gate reproduces them.

- `4c7153e`: opening a database no longer pre-builds placeholder text
  (6.75 ms / 9.78 MB to 1.62 ms / 15 KB); velocity and burndown pin their join
  order (`stats` 125.7 to 37.3 ms); `roadmap create` 177 to 49 ms; lean
  projections (`sprint show` 57.8 to 34.9 ms); batched audit writes (1,000 rows
  15.4 to 5.98 ms); position renumbering touches only the affected range.
- `628d8c7`: the chroma registry is no longer initialised at start-up
  (`rmp --version` 16.43 to 6.00 ms; `task get` 17.99 to 7.99 ms); single-pass
  indented JSON.
- `f3c6127`: the web Tasks page reads in two phases (default page 109.70 to
  34.02 ms).
- `8c2f83d`: chunked JSON output (`sprint tasks` on a 4,000-task sprint 67.3 to
  52.4 ms); velocity applies its five-sprint limit in a subquery before counting,
  with byte-identical output (`stats` 26.4 to 14.6 ms); index-served `audit stats` (67.6 to 23.9 ms); one-read burndown;
  id-only web listing (default page 34.4 to 10.6 ms).
- `120e1e6`: an idle graph server writes 0 bytes, where it wrote about 255 KB per
  due checkpoint instant; it folds only when the write-ahead log grew.
- `7d4beff`: the graph server returns freed statement memory to the operating
  system at statement end and after every checkpoint that ran.

### Internal

These change no output of the binary.

- **No benchmarks and no measurement tests** (`52f21a2`). Timed behaviour is
  proven deterministically through seams, and an AST gate fails on any
  `Benchmark` function. The `heavy` build tag and `make test-heavy`, added there,
  were removed in `134c4ad` together with the browser copy of the search they
  tested.
- **The end-to-end suite is a required CI and release job** (`ed2bed6`); nothing
  is built or published unless it passes. The Makefile asserts the pinned
  `golangci-lint` and `gosec` versions and reports every `PATH` copy on a
  mismatch.
- **Native fuzz targets** for the untrusted-input parsers (`15604e4`).
- **Every SPEC DDL block is held byte-identical to `schema.go`** by a test
  (`0f515ad`); the task transition table is declared once (`9bb76da`).
- **Test harness hardening** (`4e801db`): two flaky gates fixed; the new `test_75`
  checks every `Error:` line and relative link in `DOCS/` and `README.md`. The new
  `test_76` (`7d4beff`) covers the correctness and security fixes, and `test_77`
  (`80e29ef`) the skills installer.
- **The schema `1.17.0` migration-chain fixture** is added, so the chain test
  starts from every released schema version (`01dc938`).
- **Directory-creation failures under `graph serve` are classified as I/O errors
  at the source**, with messages and exit codes unchanged (`120e1e6`).
- **The generated chroma files are stored byte-exact**, so a clean checkout passes
  the staleness test (`0a1be6d`).
- **The graph server's drain test parks a blob of `0xFF` bytes instead of zeros**
  (`d48bb9e`). Zero byte pairs are zero-length chunk headers, the response
  scanner's worst case, and exceeded the test's 30-second window on a loaded CI
  runner.
- **Specification and documentation corrections** (`8053d49`, `35d3e37`,
  `f58becd`, `d31f5e4`); the new `SPEC/SKILLS.md` (`390249a`); project
  instructions and knowledge model (`abc427a`, `ab013a8`, `bd6e163`).

### Known Issues

- **`rmp audit list --help` still says `TASK_STATUS_BACKLOG` carries `null` "from
  'task stat'"**, which `task stat` can no longer produce, because it can no
  longer set `BACKLOG` (see **Changed - BREAKING**). A `null` row now
  comes only from a binary older than `1.18.0` or from the `1.16.0` migration.
- **`rmp backlog --help` and `rmp backlog list --help` still say no 0-9
  validation is enforced on `--priority`.** The binary refuses `-p 12` with exit
  `6`, and `backlog list --help` lists that refusal under its own exit codes.
- **`1.18.0` does not re-check sprint membership on open.** The `1.16.0` repair
  runs once. A violation written afterwards by an older binary (see
  **Downgrading** in the release notes) stays until a membership command touches
  the task.
- **`modernc.org/libc` is a later release than `modernc.org/sqlite` requires**
  (`v1.76.0` against the `v1.75.7` that `modernc.org/sqlite v1.59.0` declares).
  The project accepts the risk deliberately (`SPEC/BUILD.md § SQLite Driver
  Rules`).
- **Graph engine items, unchanged at GoGraph `v0.15.0`:** a failed statement can
  replace an existing relationship; a list property holding `null` is not stored
  as written; a property value the engine cannot store is refused with generic
  text. The release notes list each with its reproduction.
- **Further items, listed in the release notes:** two more engine hazards that
  report success (`SPEC/GRAPH.md § What Groadmap Does Not Check`, items 4 and 8),
  the published field-length line that has no producer at the pinned engine, and
  the web query bar's `EXPLAIN`/`PROFILE` prefix check, which runs outside the
  5-second budget.

### Notes

- **Why this is `1.18.0`, and what the number does not tell you.** A strict
  reading of Semantic Versioning 2.0.0 gives `MAJOR`. The items under **Changed -
  BREAKING** change exit codes, error lines and command behaviour that `1.17.3`
  produced, and remove a web endpoint; that is not backward-compatible.

- **The number is the owner's decision, against the strict `2.0.0` reading.** The
  project publishes `1.18.0` by the owner's explicit decision, recorded here. It
  follows the same decision taken for `1.17.2` and `1.17.3`, and is the ninth
  consecutive release published under a smaller digit than the strict reading
  gives.

  **So do not read the minor digit as a promise that nothing breaks.** Upgrading
  is safe unless a program of yours parks sprint tasks with `task stat ...
  BACKLOG`, moves `COMPLETED` tasks between sprints, matches error lines or exit
  codes listed above, repeats a flag, reads the web task data endpoint, or reaches
  `rmp web` through another host name or origin.

- **The database migrates forward and is not rolled back.** The first `1.18.0`
  command on a roadmap raises its schema from `1.14.0` to `1.17.0`. A `1.17.3`
  binary still opens a `1.17.0` database without refusal, and can write
  sprint-membership violations into it; the release notes record the measurement.

## [1.17.3] - 2026-09-18

### Changed - BREAKING

- **The plain-text help changes shape, and the AI-agent sentence changes both its
  wording and its position.** The change reaches the global help, every family
  help, every subcommand help, the leaf helps, and the hint written to stderr
  after a failed invocation.
  - **The sentence gains the word `usage`.** It now reads:

    ```
    AI agents usage: run `rmp --ai-help` for a machine-readable command contract.
    ```

    `1.17.2` opened it `AI agents:` where it now opens `AI agents usage:`. The
    remainder of the sentence is unchanged.
  - **It no longer opens the help.** It now sits on the line immediately after
    each help's `Usage:` line. Under `1.17.2` it was the first line written, at
    every level, followed by a blank line.
  - **The global help opens with its versioned title:**
    `Groadmap v1.17.3 - A CLI tool for managing technical roadmaps`. Under
    `1.17.2` the first line was the AI-agent line, and the title two lines below
    it read `Groadmap - A CLI tool for managing technical roadmaps`, carrying no
    version. Only the global help carries a title; a family help and a
    subcommand help still open with their `Usage:` line.
  - **The stderr error hint carries the new sentence** in its unchanged position,
    at the end of the failure report.
  - **The recovery help written to stderr after a dispatch failure is the stdout
    help minus that one line.** It omits the sentence because the failure report
    already ends with the hint that carries it, and printing both would put the
    same sentence on stderr twice.
  - **Unchanged:** the output of `rmp --version`, `rmp -v`, `rmp version` and
    `rmp --ai-help`, byte for byte. Every exit code. The wording of every other
    help line. No command, subcommand or flag was added or removed.
  - **The test to apply:** you are unaffected unless a program matches the first
    line of a help, matches the old sentence, which opened `AI agents:`, or depends
    on the line offset at which a help's content begins.

### Changed - dependencies

| Module | `1.17.2` | `1.17.3` | Note |
|---|---|---|---|
| `github.com/FlavioCFOliveira/GoGraph` | `v0.14.2` | `v0.15.0` | A pre-1.0 `MINOR` release. `go.sum` records the new checksums. No source change was required, and every gate and the full end-to-end suite pass at the new pin |

  The Go floor stays at `1.27.0`, and the tool pins stay at
  `golangci-lint v2.13.1` and `gosec v2.28.0`.

### Internal

These change no output of the binary.

- **The specification no longer names a version of anything the build consumes.**
  `SPEC/` used to carry the version of each Go module, of the Go toolchain, and of
  `golangci-lint`, `gosec` and `golangci-lint-action`, so every upgrade had to
  edit the specification in the same commit. The authorities are now single and
  executable:
  - `go.mod` is the single source of the module versions and of the toolchain
    floor;
  - the `Makefile` variables `GOLANGCI_LINT_VERSION` and `GOSEC_VERSION` are the
    authoritative tool pins, with copies in `.github/workflows/ci.yml` and
    `.github/workflows/release.yml` that the `test` gate holds equal to them.

  Raising a tool pin therefore means editing the `Makefile` and both workflows in
  one commit; the `test` gate fails when a copy is left behind. Raising a module
  or the toolchain touches `go.mod` alone.
- **The Local Tool Resolution failure lines name the Makefile.** Each now reads
  `... but the Makefile pins {pin}` where it used to name the specification.
- **The gate tests were renamed and widened.** `TestWorkflowToolPinsMatchMakefile`
  and `TestMakefileAssignsEachToolPinOnce` replace the tests that compared the
  pins with `SPEC/BUILD.md`, `TestWorkflowsNameTheSameLintActionPin` is new, and
  three fixture tests were added.

### Known Issues

- **The CI workflow's `test` step on `main` times out at 30 minutes.** It did so
  for release `1.17.2`, in
  `TestClientNFC_AgreesWithTheModuleOnEveryInteractingPair` run under `-race
  -coverprofile`, and the same is expected for this tag. The Release workflow —
  the one that builds the binaries and publishes the release — runs the tests
  without coverage and passes, so the published artefacts are unaffected. Work to
  move that sweep and other heavy tests behind a `heavy` build tag is in progress
  and is **not** part of this release.
- **`modernc.org/libc` is a later release than `modernc.org/sqlite` requires**
  (`v1.76.0` against the `v1.75.7` that `modernc.org/sqlite v1.59.0` declares).
  The project accepts the risk deliberately (`SPEC/BUILD.md § SQLite Driver
  Rules`). Unchanged from `1.17.2`.
- **`SPEC/DEPLOY.md § Release Checklist` still lists "Documentation updated
  (`SPEC/VERSION.md`, `SPEC/README.md`)".** The specification carries no version
  state, and this release changes neither file. Unchanged from `1.17.2`.
- The remaining engine and CLI items published under **Known Issues** in
  `release-notes/v1.17.2-20260916.md` were not re-verified on this tree. Nothing
  in this release touches the code behind them.

### Notes

- **Why this is `1.17.3`, and what the number does not tell you.** A strict
  reading of Semantic Versioning 2.0.0 gives `MAJOR`. The item under **Changed -
  BREAKING** changes lines that `1.17.2` produced on stdout and on stderr, and
  that is not a backward-compatible bug fix, which is all a `PATCH` may contain.

- **The number is the owner's decision, against the strict `2.0.0` reading.** The
  project publishes `1.17.3` by the owner's explicit decision, taken on 2026-09-18
  and recorded here. It follows the same decision taken for `1.17.2`, and is the
  eighth consecutive release published under a smaller digit than the strict
  reading gives.

  **So do not read the patch digit as a promise that nothing breaks.** The test
  to apply is short: **upgrading is safe unless a program of yours reads the
  plain-text help or the stderr hint** — matching a help's first line, matching
  the old `AI agents:` opening, or depending on where a help's content
  starts. Everything a machine is meant to read — `rmp --ai-help`, the JSON on
  stdout, the exit codes — is unchanged.

- **There is no database migration.** The SQLite schema version is unchanged at
  `1.14.0`. GoGraph `v0.15.0` required no source change, and a store written by
  `1.17.2` opens unchanged.

## [1.17.2] - 2026-09-16

### Changed - BREAKING

- **The version line names the build.** `rmp --version`, `rmp -v` and `rmp version`
  now append the commit the binary was built from, in parentheses:
  `Groadmap version 1.17.2 (commit <commit>)`, `(commit <commit>, modified)` for a
  build from a tree with uncommitted changes, or `(commit unknown)` when the Go
  toolchain recorded no version-control data. `<commit>` is exactly seven characters.
  `1.17.1` printed `Groadmap version 1.17.1` and nothing after it.
  - **Unchanged:** the line still begins `Groadmap version <version>`, so the version
    is still the third whitespace-separated word, and the three forms still write
    the same line.
  - **The test to apply:** you are unaffected unless a program compares the whole
    line with `Groadmap version <version>`, or reads anything after the version.
    `SPEC/COMMANDS.md § Version` now publishes what a script may rely on.

- **An unrecognised flag written after or between positional arguments is refused
  with the unknown-flag line, before the roadmap is opened.** This applies to the 31
  `task`, `sprint`, `roadmap`, `backlog` and `audit` subcommands that read their
  positional arguments by position. Each such invocation now exits `2` with
  `Error: invalid input: unknown flag: <flag>`, writes nothing to stdout and changes
  nothing.
  - **After the last positional argument**, the flag used to be discarded and the
    command did its work. Invocations that succeeded on `1.17.1` now exit `2`, and
    invocations naming a roadmap or an entity that does not exist exit `2` where they
    exited `4`: `rmp sprint get -r <name> <missing-id> --foo` did so. See **Fixed**.
  - **Between two positional arguments**, on the 14 subcommands that take two or
    more, the flag used to be read as the next positional argument and refused by
    that slot's own check. `1.17.1`'s `SPEC/COMMANDS.md` published that behaviour
    for `task add-dep`, `task remove-dep` and the five sprint ordering commands.
    `rmp task add-dep -r <name> 1 --foo 2` wrote
    `Error: invalid input: invalid dependency task ID: "--foo" (must be a positive integer)`,
    and `rmp task prio -r <name> 1 --foo 3` exited `6` with
    `Error: validation error: invalid priority: must be 0-9`. Both now exit `2` with
    the unknown-flag line.
  - **Unchanged:** a `-`-prefixed token written before the first positional argument,
    or with no positional argument after it, still stands in that slot and is refused
    by the slot's own check.
  - **The test to apply:** you are unaffected unless an invocation writes a flag the
    subcommand does not declare after or between its positional arguments. Run it
    once: an exit `2` naming an unknown flag names the token to remove.

- **A help token asks for help only in a token position.** `1.17.1`'s
  `SPEC/HELP.md` said that `--help`, `-h` and the word `help` asked for help anywhere
  in the argument list, so the word written as a flag's value printed the help and
  did nothing else. The word `help` written as the value of a flag the subcommand
  declares with a value is now that flag's value.
  `rmp task create -r <name> -t help -fr … -tr … -ac …` printed the help at exit `0`
  and created nothing; it now creates a task titled `help`.
  `rmp graph client -r <name> --query=help` sends the statement `help`.
  `SPEC/HELP.md § Help tokens` defines the rule.
  - **The test to apply:** you are unaffected unless an invocation passes the word
    `help` as a flag's value and expects the help.

- **`help` is a reserved roadmap name.** `rmp <command> -r help` printed the help at
  exit `0`; it now exits `6` with
  `Error: validation error: "help": roadmap name is a reserved system name`, the line
  `con` and `nul` already produced. `rmp roadmap create help` still prints the help
  and creates nothing, so no command can create such a roadmap. A directory named
  `help` made outside the CLI is listed by `rmp roadmap list` and reachable by no
  command.
  - **The test to apply:** you are unaffected unless an invocation passes `-r help`
    or `--roadmap help`.

- **`rmp graph serve`, `rmp graph client` and `rmp web` name an unknown flag without
  its `=value`.** `rmp graph serve -r <name> --zzz=1` wrote
  `Error: invalid input: unknown flag: --zzz=1`, and now writes
  `Error: invalid input: unknown flag: --zzz`, as the other commands already did. The
  exit code stays `2`.
  - **The test to apply:** you are unaffected unless a program matches that line
    for one of these three commands, including the `=value`.

- **`rmp task edit` with no field flags checks that the roadmap and the task exist.**
  `1.17.1` published that such an invocation succeeds with exit `0`, and it did so
  even for a task or a roadmap that does not exist. It now faces every check a
  field-carrying edit faces, except the checks on field values. A missing task exits
  `4` with `Error: resource not found: task N not found`, a missing roadmap exits `4`,
  and an invalid roadmap name exits `6`.
  - **Unchanged:** on an existing task it still exits `0`, changes nothing and writes
    no audit entry.
  - **The test to apply:** you are unaffected unless you run `rmp task edit` with no
    field flags and rely on exit `0` when the task or the roadmap may not exist.

- **The `rmp web` graph data endpoint refuses an `EXPLAIN` or `PROFILE` statement.**
  `1.17.1`'s `SPEC/GRAPH.md` said a statement from the web query bar behaves exactly
  as it does through `rmp graph client`.
  `GET /roadmaps/{name}/graph/data?q=EXPLAIN …` answered HTTP `200` with an empty
  graph that could not be told from a statement that matched nothing. A `PROFILE`
  read answered `200` with its nodes. Both now answer HTTP `400`, without sending
  the statement to the graph server, with
  `{"error": "query not run: the query bar cannot show a query plan; remove the EXPLAIN or PROFILE prefix, or run the statement with rmp graph client", "kind": "plan_prefix"}`.
  - **The error object's `kind` gains a third value**, `plan_prefix`, beside
    `invalid_limit` and `execution`.
  - **The prefix is examined after the `limit` and before the server is looked up.**
    A prefixed statement is therefore refused with `400` even when no graph server
    is running.
  - **Unchanged:** a statement with neither prefix is answered byte for byte as
    before, and `rmp graph client` still runs `EXPLAIN` and `PROFILE`.
  - **The test to apply:** you are unaffected unless a client of the graph data
    endpoint sends a prefixed statement, or handles `kind` as a closed set of two
    values.

### Added

- **`rmp graph serve` and `rmp graph client` accept a flag's value in the joined
  form.** `--socket=<path>`, `--query=<cypher>` and `-q=<cypher>` are read as
  `--socket <path>`, `--query <cypher>` and `-q <cypher>` are, and the value is the
  text after the first `=`. `1.17.1` refused each with exit `2`, and wrote
  `Error: invalid input: unknown flag: --query=RETURN 1 AS one`. The roadmap
  selector is still read in the separate form only, so `--roadmap=<name>` selects no
  roadmap and exits `3`.

### Fixed

- **A misspelled flag after the positional arguments was discarded, and the command
  ran.** `rmp roadmap remove <name> --foo` removed the roadmap at exit `0`, and
  `rmp task remove -r <name> <id> --foo` removed the task.
  `SPEC/COMMANDS.md § Positional Arguments`, rule 5, already required the refusal
  that 31 subcommands now apply (see **Changed - BREAKING**).
  `rmp sprint add-tasks` also read every token after the sprint id as part of its id
  list, so such a flag was refused as a malformed task id. It now reads only its
  second positional argument as the list.

- **The graph engine's effect now equals the effect it reports.** GoGraph `v0.14.2`
  fixes four defects that `rmp graph client` exposed. Each was driven against both
  binaries:
  - **A `SET` that assigned a node, a relationship or a path to a property reported
    success and stored nothing (GoGraph #2816).** The replacing form was worse:
    `SET a = {other: b}` exited `0` and left node `a` with no properties at all. Both
    now exit `1` with the engine failure line, and the node keeps its properties.
  - **An undirected `SET` over a pair of opposed relationships wrote one of them
    (GoGraph #2817).** `MATCH (a)-[r:R]-(b) SET r.w = 1` over `a→b` and `b→a`
    reported two property writes and left one relationship without the property. It
    now writes both. `SPEC/GRAPH.md § What Groadmap Does Not Check`, item 4, is
    narrowed to `REMOVE` accordingly.
  - **`DROP INDEX <name> IF EXISTS` on a missing index reported
    `"indexesRemoved": 1` (GoGraph #2818).** It now reports no counters.
  - **Three client faults reached the caller as "An internal error occurred"
    (GoGraph #2819).** An over-long field, an unsupported schema definition, and a
    `NOT NULL` constraint that existing data violates now arrive after
    `Error: graph engine error: graph query failed: ` with the engine's own
    diagnostic. The exit code stays `1`. The first and the third were driven
    against both binaries. The second is stated by the engine's changelog.

- **The help's exit codes contradicted the AI Agent Contract.** Twenty-nine
  subcommand helps omitted codes that their contract entry declared. The `Exit codes`
  block of all 55 subcommand helps is now rendered from the command registry, so it
  lists the codes of the contract entry in the same order, each with its conditions
  word for word. The block's wording and layout change on every help.

- **The AI Agent Contract omitted conditions the binary produces.** Nine subcommands
  that refuse an id outside `1`-`2147483647` with exit `6` now declare that code, and
  other subcommands gain the same condition beside their existing code `6`.
  `sprint move-tasks` declares its refusals of a `CLOSED` source or destination
  sprint. `sprint update` declares the code-`2` refusal of an invocation that
  supplies no field. `task stat` declares its missing positional argument. The
  contract gains 9 exit-code entries and 63 conditions (484 → 547) across 35
  subcommands. `schema_version` stays `2.0.0`, and no key is added or removed.

- **Two builds of different commits printed the same version line.** The line now
  names the commit (see **Changed - BREAKING**). Both release workflows build with
  `-buildvcs=true`, and each build job fails before upload when `go version -m` shows
  no `vcs.revision` in the binary. No workflow passes `-X`, and `SPEC/DEPLOY.md` no
  longer claims an `-X main.version` flag.

- **`install.sh` never recognised an installed version, so it reinstalled every
  time.** It searched the version line for a leading `v` that the line never
  carried. It now reads the third word of the line, provided the first two are
  `Groadmap version`. With the latest release already installed, it prints
  `Already up to date` and exits `0` without downloading. It reads the lines of
  `1.17.1` and `1.17.2` alike.

- **`make lint` and `make security` ran whichever tool `PATH` found first.** They now
  run the binary in `go env GOBIN`, or else in the `bin` directory of the first
  `GOPATH` entry. Each fails, naming both versions, when that binary's version
  differs from the pin in `SPEC/BUILD.md`.

- **Published error strings disagreed with the binary.**
  `SPEC/COMMANDS.md § Published Error Strings Are Exact` now governs every
  specification file that publishes an error string. `sprint close` publishes its
  active-task refusal and its `--force` warning. The `sprint show` not-found row
  matches the binary. `task add-dep` and `task remove-dep` publish separate format
  and range rows for each id. `SPEC/GRAPH.md` no longer describes a store fallback
  that does not exist: a client with no server exits `1` with the no-server line.

### Changed - dependencies

- GoGraph `v0.14.1` → `v0.14.2`. It is a patch release with an unchanged exported API
  and no store-format change: a store written by `1.17.1` opens unchanged.
- `golang.org/x/text` `v0.41.0` → `v0.42.0`. The release fixes the composition defect
  that `SPEC/BUILD.md § Unicode Data Rules`, rule 3, cited when it forbade
  `norm.NFC`. The server's normalisation for the roadmap tasks board search and the
  knowledge-graph key audit is now `norm.NFC` itself. Tests hold the browser's copy
  of the rule equal to it over every code point and every interacting pair of code
  points, and the tables shipped to the browser are byte-identical.
- `golang.org/x/sys` `v0.47.0` → `v0.48.0`. The four bindings Groadmap uses are
  unchanged.
- `modernc.org/sqlite` `v1.58.0` → `v1.59.0`.
- Indirect: `modernc.org/libc` `v1.75.6` → `v1.76.0`,
  `github.com/RoaringBitmap/roaring/v2` `v2.27.0` → `v2.28.0`, and `golang.org/x/exp`
  `v0.0.0-20260824195058-e88cd73687aa` → `v0.0.0-20260908205506-85c1c2202aba`.
- The Go floor stays at `1.27.0`, and the tool pins stay at `golangci-lint v2.13.1`
  and `gosec v2.28.0`.

### Known Issues

- **`modernc.org/libc` is a later release than `modernc.org/sqlite` requires**
  (`v1.76.0` against `v1.75.7`). The driver's author requires the two to match, and
  the mismatch is an accepted runtime risk in the storage engine that no validation
  gate detects (`SPEC/BUILD.md § SQLite Driver Rules`, rules 2 to 4).
- **A failed graph statement can replace an existing relationship.** A statement
  that creates a relationship between two nodes already joined in the same
  direction, and then fails, leaves one of the existing relationships replaced by
  the new one, with the new type and no properties. It then exits `1` with a line
  that says nothing was written. This is an engine defect, and `1.17.1` shows it
  too (`SPEC/GRAPH.md § Error Handling and Exit Codes`, rule 9).
- **Three engine hazards report success.**
  - A relationship property `REMOVE` persists only where the pattern walked the
    relationship in its stored direction.
  - A relationship bound by `MERGE` or `CREATE` over a node pair that more than one
    relationship joins is not reliably the one matched or created.
  - A list holding `null` is not stored as written.

  See `SPEC/GRAPH.md § What Groadmap Does Not Check`, items 4, 8 and 9.
- **A property value the engine cannot store is refused with generic text.** The
  caller reads `graph query failed: An internal error occurred. See server logs for
  details (session: <id>).`, and the diagnostic that names the key goes only to the
  server's stderr (`SPEC/DATA_FORMATS.md § One Realisation of the Mapping`).
- **The published field-length line has no producer.** An over-long field arrives
  through the parse/execution line with the engine's diagnostic
  (`SPEC/COMMANDS.md § Client Error Cases`; `SPEC/GRAPH.md § Field Length Limits`,
  rule 13).
- **The web query bar's prefix check is outside the 5-second budget.** The parse
  that detects `EXPLAIN` or `PROFILE` takes no context. At the parser's 1 MiB
  ceiling, it measured 2.44 s to 2.72 s and 1.46 GiB for one request
  (`internal/web/data.go`, `refusePlanPrefix`; rmp task #499).
- **`SPEC/DEPLOY.md § Release Checklist` still lists "Documentation updated
  (`SPEC/VERSION.md`, `SPEC/README.md`)".** The specification carries no version
  state (`SPEC/VERSION.md`), and no release updates those files.

### Notes

- **Why this is `1.17.2`, and what the number does not tell you.** A strict reading
  of Semantic Versioning 2.0.0 gives `MAJOR`. The first six items under **Changed -
  BREAKING** change a result, a line or an exit code that `1.17.1` produced. Four of
  them had been published by `1.17.1`'s own specification: the between-positionals
  line, the help-token rule, the no-field edit and the web endpoint. None of these
  is a backward-compatible bug fix, which is all a `PATCH` may contain.

- **The number is the owner's decision, against the strict `2.0.0` reading.** The
  project publishes `1.17.2` by the owner's explicit decision, taken on 2026-09-16
  and recorded here. This is the seventh consecutive release published under a
  smaller digit than the strict reading gives:
  - `1.15.0`, `1.16.0` and `1.17.0` as a `MINOR`;
  - `1.15.1`, `1.15.2` and `1.17.1` as a `PATCH`.

  The `1.17.0` entry counts "three predecessors" and omits `1.15.1`. It is left as
  published, and the omission is recorded here.

  **So do not read the patch digit as a promise that nothing breaks.** The test to
  apply is short: **upgrading is safe unless one of the following applies to you:**
  - **a program of yours matches the whole `rmp --version` line;**
  - **you write an undeclared flag after or between positional arguments, pass the
    word `help` as a flag value, or pass `-r help`;**
  - **you match an unknown-flag line of `graph serve`, `graph client` or `web`
    including its `=value`;**
  - **you rely on `rmp task edit` with no fields exiting `0` for a task or roadmap
    that may not exist;**
  - **a client of yours sends `EXPLAIN` or `PROFILE` to the web graph data
    endpoint, or treats its error `kind` as a closed set.**

- **What did NOT change.** No command, subcommand or flag was added or removed. The
  top-level exit-code catalogue and the contract's `schema_version` are unchanged.
  The graph server package, `internal/graphserve`, is unchanged apart from its tests.

- **There is no database migration.** The SQLite schema version is unchanged at
  `1.14.0`. GoGraph `v0.14.2` changes no store format, so a store written by
  `1.17.1` opens unchanged. A downgrade to `1.17.1` brings back the four engine
  defects under **Fixed**.

## [1.17.1] - 2026-09-14

### Changed - BREAKING

- **The AI Agent Contract moves to `schema_version` `2.0.0`, and a consumer of the
  `1.0.0` shape cannot read it.** `rmp --ai-help` changes shape in two places.
  - **Each subcommand's `exit_codes` is a list of objects, not of integers.** Every
    entry is `{"code": <integer>, "conditions": [<string>, ...]}`, on all 56
    subcommands, and each condition says when that code is produced. The lists were
    also incomplete and are now widened: the subcommands declaring code `2` go from
    18 to 56, code `4` from 44 to 52, and code `6` from 38 to 41, for 268 entries
    where there were 219.
  - **A subcommand's `prerequisites` key is omitted when it has none.** Under
    `1.0.0` every subcommand carried the key, always as an empty list. Now 46
    subcommands carry a populated list and 10 carry no key at all.
  - **Additive, and breaking nothing on its own:** each pitfall gains `wrong_exit`
    and `wrong_stderr`, the exit code and the exact stderr line its wrong example
    produces.
  - **Unchanged:** the top-level `exit_codes` catalogue, `conventions`, `enums`,
    `global_flags`, and the set of 56 subcommands.
  - **The test to apply:** you are unaffected unless a program reads
    `rmp --ai-help`. Such a program must accept objects in `exit_codes` and a missing
    `prerequisites` key, and it can tell the two shapes apart by `schema_version`.

- **`rmp graph serve` no longer bounds an idle session or its own shutdown.** The
  graph engine, GoGraph `v0.14.1`, ships its connection timeout disabled, and
  Groadmap now leaves it so rather than setting it to 60 seconds as `1.17.0` did.
  - **A session that sends nothing is no longer closed after 60 seconds.** It keeps
    its connection, and the connection slot it occupies, until the client
    disconnects or the server stops.
  - **A signalled server may never exit.** A client that stops reading a result
    after the shutdown has begun, or that reads just enough for each write to
    complete and the next to park, is released by nothing, because no deadline is
    armed on a socket write. `SIGKILL` is then the only remedy. Under `1.17.0` the
    connection timeout ended that case after 60 seconds.
  - **One stderr line changes its closing clause.** The `WARN` record for the
    connections the shutdown closed keeps its identifying message, "the graph
    server's shutdown closed connections whose peer had stopped reading", and its
    `connections=` count. Its last clause, "so nothing else would have ended those
    sessions before the connection timeout", now reads "and no deadline is armed on
    such a write, so nothing else would have ended those sessions at all".
  - **Unchanged:** a client that had already stopped reading when the signal arrived
    is still cut by the drain; the 5-second statement budget still applies to a
    client that asks for no timeout of its own; and a peer that connects and never
    speaks Bolt is still dropped by the engine's handshake timeout.
  - **The test to apply:** you are unaffected unless a Bolt client other than
    `rmp graph client` holds a session open without using it and relies on the
    server to close it, or a supervisor waits for `rmp graph serve` to exit after
    `SIGTERM` without escalating to `SIGKILL`. `rmp graph client` sends one statement
    per invocation and then disconnects.

- **`rmp stats` and `rmp roadmap list` refuse an unrecognised flag.** Both used to
  discard it and print their normal result at exit `0`, alone among the commands of
  the CLI. Each now exits `2` with `Error: invalid input: unknown flag: <flag>` and
  writes nothing to stdout, as the rule in `SPEC/COMMANDS.md § Positional Arguments`
  already required.
  - **`rmp roadmap list` declares no flag, so `-r <name>` is refused too**, as
    `unknown flag: -r`.
  - **The refusal comes before the roadmap is looked up.**
    `rmp stats -r <missing> --nosuchflag` exits `2`, where it exited `4`.
  - **A help token after the selector now prints help on `stats`.**
    `rmp stats -r <name> --help`, `-h` and `help` print the command's help at exit
    `0`, where `1.17.0` ignored the token and printed the report. A help token is
    served before any other check: `rmp stats -r <name> --zzz --help` prints help
    where `1.17.0` printed the report, and `rmp stats --zzz --help` prints help where
    `1.17.0` exited `3`. See **Fixed**.
  - **Unchanged:** `rmp stats -r <name>` and `rmp stats --roadmap <name>` print the
    same report, and `rmp roadmap list` the same listing, byte for byte.
  - **The test to apply:** you are unaffected unless an invocation passes
    `rmp roadmap list` any flag other than a help token, or passes `rmp stats`
    anything besides `-r <name>` or `--roadmap <name>`. Run the invocation once: an
    exit `2` naming an unknown flag names the token to remove, and help printed where
    you expected the report names a help token to remove.

### Fixed

- **An indexed `MATCH` could return a wrong answer.** GoGraph `v0.14.1` fixes the
  equality index seek, which was blind to writes the same statement had made: it
  lost rows the statement had written, and returned rows whose indexed value had
  changed away from the one sought, with no explicit transaction involved. An
  equality lookup of a node by an indexed property is such a seek. The same
  release closes four index-build paths that could put a row in an index that the
  graph does not contain, or leave one out.
  - **A graph store written before `v0.14.1` rebuilds its secondary indexes once
    when a server first opens it**, and the snapshot manifest gains an additive
    `index_builder_epoch` field at the next checkpoint. No data changes and no
    migration step is needed.

- **The AI Agent Contract published claims the binary contradicted.**
  - **The declared exit codes were incomplete.** A subcommand could exit `2`, `4` or
    `6` without declaring it; the widened lists are described above.
  - **Four pitfall examples did not demonstrate their own lesson.**
    `graph_client_without_a_server` published a socket path that exists only on the
    machine that wrote it, and now uses the `<socket>` placeholder.
    `missing_commit_hash_on_transition` took its argument from `git` rather than
    from `rmp`, and now carries a literal hash. `complete_with_open_dependencies`
    could not reach the dependency guard it describes, and now does.
    `invalid_roadmap_name` was split by the shell before `rmp` saw it, and is now
    quoted.
  - **The `record_task_working_log` workflow omitted two prerequisites of its final
    step:** the task must be in `TESTING` with no open dependency, and the caller
    must supply the commit hash.
  - **`rmp task next` did not say that a task it returns may be blocked.** The help
    text and the contract now state that the listing ignores dependencies, and name
    `rmp task blockers` as the command that answers whether a task can be finished.

- **Five `sprint` help texts said the command prints nothing.** `sprint reorder`,
  `move-to`, `swap`, `top` and `bottom` each print a JSON success object, and their
  help now says so. `SPEC/COMMANDS.md § Move Task to Top/Bottom` made the same false
  claim and is corrected.

- **Published error strings disagreed with the binary.** The `SPEC/COMMANDS.md`
  Task Ordering tables now publish the seven lines the binary really prints, and
  both completion-guard strings in `SPEC/STATE_MACHINE.md` recover the
  `validation error: ` prefix they had dropped.

- **`rmp roadmap list --help` and `rmp stats --help` did not list exit code `2`.**
  Both now do, matching the refusal described above.

- **`rmp stats` ignored a help token written after the roadmap selector.**
  `SPEC/HELP.md` requires a handler to serve `--help`, `-h` and `help` anywhere in
  its arguments before any other parsing, as `task list` already did. `rmp stats`
  looked only at its first argument, so `rmp stats -r <name> --help` printed the
  report, and a help token after an unknown flag or a stray argument never reached
  the help. It now serves the three tokens in any position, printing byte for byte
  what `rmp stats --help` prints; `--helpful` and `-help` are still refused, and an
  unknown flag without a help token still exits `2`.

- **`rmp web` printed its help without the AI-agent banner when the help token was
  not first.** `rmp web --no-open --help`, `--port 0 --help` and
  `--host 127.0.0.1 --help` printed the help without the banner that
  `SPEC/HELP.md § AI agent banner` requires on every help printer; they now print
  what `rmp web --help` prints, byte for byte. Because the help is now served before
  any other parsing, `rmp web --zzz --help` and `rmp web <stray-argument> --help`
  (exit `2`), and `rmp web --port abc --help` and `rmp web --port --help` (exit `6`),
  print the help and exit `0`. `--helpful` and `-help` are still refused.

- **`SPEC/DATA_FORMATS.md` required each subcommand's exit codes to be exhaustive
  without saying over what.** The rule now covers the conditions a caller controls
  (flags, standard input, positional arguments, the roadmap selector and the
  roadmap's state), and does not enumerate faults in the environment.

### Notes

- **Why this is `1.17.1`, and what the number does not tell you.** A strict reading
  of Semantic Versioning 2.0.0 gives `MAJOR`. The contract's new shape cannot be
  read by a consumer of the old one, which `SPEC/DATA_FORMATS.md` itself classifies
  as a major change of the contract. `rmp graph serve` withdraws a published bound
  on idle sessions and on shutdown. And two commands refuse invocations that
  succeeded on `1.17.0`. None of these is a backward-compatible bug fix, which is
  all a `PATCH` may contain.

- **The number is the owner's decision, against the strict `2.0.0` reading.** The
  project publishes `1.17.1` by the owner's explicit decision, taken on 2026-09-14
  and recorded here; `1.18.0` and `2.0.0` were considered and not taken. This is the
  sixth consecutive release published under a smaller digit than the strict reading
  gives: `1.15.0` as a `MINOR`, `1.15.1` and `1.15.2` as a `PATCH`, and `1.16.0` and
  `1.17.0` as a `MINOR`.

  **So do not read the patch digit as a promise that nothing breaks.** The test to
  apply is short: **upgrading is safe unless a program of yours reads
  `rmp --ai-help`, a Bolt client of yours holds a session to `rmp graph serve` open
  without using it or your supervisor waits for the server to exit without
  escalating to `SIGKILL`, or you pass `rmp stats` anything besides its roadmap
  selector or `rmp roadmap list` any flag.**

- **What did NOT change.** No command, subcommand or flag was added or removed. The
  production code that changed is confined to the flag refusal in `stats` and
  `roadmap list`, help-token routing in `stats` and `web`, the options
  `rmp graph serve` passes the engine, the contract `rmp --ai-help` generates, and
  help text. The top-level exit-code catalogue is unchanged. Of the 64 distinct help
  invocations, 55 print byte for byte what `1.17.0` printed; the nine that differ are
  the eight help texts named above and `rmp ai-help --help`, which embeds the
  contract.

- **There is no database migration; the graph engine moves to GoGraph `v0.14.1`.**
  The SQLite schema version is unchanged at `1.14.0`. The graph store's manifest
  gains one additive field and takes no version step. A store round-trips between
  `1.17.0` and `1.17.1` in both directions with its data, its indexes and its
  UNIQUE constraints intact. A downgrade to `1.17.0`, however, brings back the
  index-seek defect this release fixes.

## [1.17.0] - 2026-09-08

### Added

- **A write says what it changed.** Every statement that changes the graph now
  publishes a `counters` object beside its result, naming the effects it applied:
  `nodesCreated`, `nodesDeleted`, `relationshipsCreated`, `relationshipsDeleted`,
  `propertiesWritten`, `labelsAdded`, `labelsRemoved`, `indexesAdded`,
  `indexesRemoved`, `constraintsAdded` and `constraintsRemoved`. Until now a write
  answered `{"ok": true}`, which says a statement succeeded and not the thing a
  caller writing to a graph most needs to know: two invocations that both printed
  it may have created a node and matched an existing one, or deleted a thousand
  relationships and deleted none.
  - **The member is additive and costs no existing caller a byte.** A counter that
    is zero is left out, and a statement that changed **nothing** carries no
    `counters` key at all - every read, every `EXPLAIN`, a `MERGE` that matched an
    existing element, a `DELETE` whose pattern matched no row. Those produce
    exactly the bytes they produced before. `ok` keeps its meaning, its value and
    its position.
  - **`propertiesWritten` folds two engine counters into one, and the reason is
    published rather than hidden.** openCypher counts a property assignment and a
    property removal separately; the Bolt statistics vocabulary has one property
    counter and no counterpart for a removal, so a served result arrives with the
    two already summed and the split cannot be recovered. A `REMOVE` that reports
    `propertiesWritten` is therefore correct and not a defect. Telling a `MERGE`
    that created from one that matched rests on the node and relationship
    counters, which cross the protocol faithfully.

- **A field the durable format refuses says so, and a failed checkpoint says
  whether it can heal.** GoGraph's write-ahead log and its snapshot each refuse a
  field too long for their length prefix, and Groadmap recognised neither, so a
  caller had to read English to tell a length refusal from a Cypher syntax error.
  Each now has its own published line.
  - **Four limits, and the one that binds is not the one a reader expects.** The
    log bounds a label or property key at 65535 bytes and a property value at
    4294967295; the snapshot bounds a label or key at 1 MiB and a property value
    at 1 GiB. So for a **value** the snapshot binds at a quarter of the log's
    figure, and **1 GiB is the number to write under**.
  - **One of the two failures cannot heal, and that is what separates it.** A
    property value between 1 GiB and 4 GiB commits durably, exits `0`, and then
    fails **every checkpoint of that graph from that moment on**, because the
    offending field is committed state. The write-ahead log is never folded again
    and never reclaimed, so it grows and every open replays more of it. Every
    other checkpoint failure may succeed next time, and the general message says
    so; this one now says the opposite, because telling an operator to wait for a
    reconciliation that can never happen is worse than saying nothing.

### Changed - BREAKING

- **`rmp graph execute` is withdrawn. The graph is reached only through a running
  server.** The `graph` command keeps exactly two subcommands, `serve` and
  `client`, and every statement now travels from `client` to a `serve`. No surface
  opens the store on its own any more. `rmp graph execute` exits `127` with
  `unknown graph subcommand`, following the precedent set for the five
  subcommands withdrawn in `1.16.0`. **There is no one-shot form and none is
  planned.**
  - **Using the graph now begins by starting a server**, and starting one against
    a roadmap that has never had a graph is what **creates** it. `serve` is the
    only process that opens the store; a `serve` that is refused creates nothing.
  - **`rmp graph client` requires a server and will not quietly become
    `execute`.** With nothing listening it fails with exit code `1` rather than
    opening the store, because a subcommand that silently fell back would report a
    success that says nothing about whether a server was reached.
  - **Why.** A server holds the store's exclusive advisory lock for its whole
    life, and no finite wait can be sized against a hold with no upper bound. That
    is why a two-path resolution existed at all, and it still bit any surface that
    reached the store without resolving first. Withdrawing every such surface
    makes the resolution concept unnecessary rather than merely unused.

- **The web interface's graph page answers HTTP `503` instead of reading the
  store.** The endpoint reaches the graph in-process through the same client
  mechanism and through nothing else. With no server running for that roadmap it
  answers `503` at `WARN`, because starting a server clears the condition and
  nothing in the server is at fault. A socket path over the platform bound stays
  `500` at `ERROR`: one is a dependency awaiting an operator, the other is a
  layout that can never work.

- **Every surface refuses an over-long socket path, however the path was chosen.**
  The rule previously split on the **provenance** of the path: a `--socket` value
  over the platform's bound failed everywhere, while a **derived** path over the
  bound failed only `serve` and `client` and left the other surfaces to open the
  store. The uniform rule replaces it, by the owner's decision. The split was
  breaking a requirement stated elsewhere - that the surface a statement ran
  through is not observable in what it writes - and it reported a roadmap's broken
  layout at two surfaces while concealing it at two others.
  - **The cost is real and is not softened.** A sufficiently deep home directory
    now makes a graph unreachable through every surface at once. On the command
    line the way back is `--socket` naming a path inside the bound, given to both
    ends of the pair. The web page has no such flag, so its only remedy is a
    shorter home directory or a shorter roadmap name.

- **The store-busy lock line is withdrawn from the caller-facing surface.**
  Nothing but a server takes the store lock now, so the only contender a server
  can meet is another server.

- **The AI Agent Contract loses its `execute` entry.** `rmp --ai-help` describes
  two graph subcommands where it described three, and the `graph` command's own
  description is rewritten around the server-and-client pair. A machine consumer
  that enumerated graph subcommands from the contract sees one fewer.

### Fixed

- **An over-long socket path says so, instead of reporting the bare errno.**
  `rmp graph serve --socket <path>` with an unbindable path reported
  `cannot bind <path>: listen unix <path>: bind: invalid argument`, which prints
  the path twice, names neither its length nor the limit, and sends a reader
  looking at the roadmap, the store, or the permissions. It now names both figures
  and the remedy. **The default path is reachable**: with no `--socket` flag at
  all, a three-character roadmap name under a deep home directory produced a
  139-byte path and the server refused to start.
  - **The bound is derived, not written down**, because it is not one number:
    107 bytes on Linux and Windows, 103 on macOS, FreeBSD and OpenBSD. A literal
    `107` would have been correct on two of the five operating systems and would
    have silently accepted four unbindable paths on each of the other three.
    Length is counted in **bytes**, never in runes, so a multi-byte roadmap name
    cannot slip a path past the check.

- **`rmp sprint stats --help` described `days_elapsed` backwards.** The published
  help text said "For CLOSED sprints it spans `started_at` -> `closed_at`". A
  CLOSED sprint reports `null`: the field is set only while a sprint is `OPEN`.
  The same false sentence had been copied into `DOCS/commands/sprint.md`. This was
  published contract rather than prose, and a regression test now pins the help
  text to what the model computes.

- **`README.md` claimed `sprint remove` required a `CLOSED` sprint.** It does not:
  `PENDING`, `OPEN` and `CLOSED` are all removable, and every member task returns
  to `BACKLOG` whatever status it held. The claim was false in the dangerous
  direction, telling a reader an `OPEN` sprint was protected when it was not.

- **Four further documentation defects, each measured against the binary.**
  `DOCS/commands/stats.md` typed `sprints.current` as an integer described as an
  "identifier or count" when it is the open sprint's id or `null` and never a
  count, and carried an example whose sprint counts were arithmetically impossible
  while a sprint was open. `DOCS/commands/backlog.md` omitted `commit_open` and
  `commit_close` from the task-key list, disagreeing with `task.md`; described a
  leading `--limit` on `show-next` as ignored when it is read as the `count` and
  refused with exit `6`; and had no exit-`4` row. `DOCS/commands/web.md` omitted
  the listener-stopped cause from its exit-`1` row, and omitted
  `/roadmaps/{name}/tasks/{id}/data` from a route table the README calls the full
  route list. `DOCS/commands/sprint.md` carried a sentence classifying which
  commands carry an **Audit** block that was false in both directions.

- **`SPEC/GRAPH.md` promised a remedy the refused `PROFILE` never delivers.** The
  specification said the engine's diagnostic "names the remedy" when `PROFILE`
  refuses a writing statement. The caller in fact receives generic internal-error
  text naming only the session, because the refusal carries no sentinel and the
  engine's Bolt server classifies it as a server fault. The real diagnostic goes
  to the **server's** stderr. The rule now says so and names the remedy as the
  engine's rather than claiming it for Groadmap.

### Notes

- **Why this is `1.17.0`, and what the number does not tell you.**
  `SPEC/VERSION.md` defines `MAJOR` as "incompatible API changes or major
  architectural changes". This release contains one, and it is not a small one:

  1. **`rmp graph execute` was removed with no alias and no fallback.** Every
     script, agent prompt and stored recipe that reaches a graph without first
     starting a server stops working, and the failure is immediate rather than
     silent. This is the whole of the incompatibility, and it is enough to carry
     the bump on its own.

  Two further changes are incompatible in effect rather than in signature: the web
  graph page answers `503` where it used to read the store, and a roadmap whose
  derived socket path is over the platform bound is now refused at every surface
  rather than at two of them.

- **The number is the owner's decision and not the strict reading.** A strict
  reading gives `MAJOR`. The project publishes `1.17.0`, by the owner's explicit
  decision recorded here, on the same footing as its three predecessors: `1.15.0`
  shipped breaking changes as a `MINOR`, `1.15.2` shipped them as a `PATCH`, and
  `1.16.0` was published as a `MINOR` after being cut as `2.0.0`. Each was
  recorded at the time rather than inferred later. This entry is that record.

  **So do not read the minor digit as a promise that nothing breaks.** The test to
  apply is short: **upgrading is safe unless you invoke `rmp graph execute`, rely
  on the web graph page reaching a store with no server running, or run under a
  home directory deep enough that the derived socket path exceeds 107 bytes on
  Linux and Windows or 103 elsewhere.**

- **What did NOT change.** No exit code moved. No flag was removed or added
  outside the `graph` family. The top-level help is byte-identical to `v1.16.0`,
  and so is every subcommand help but one: `rmp sprint stats --help`, whose
  `days_elapsed` description was corrected because it was false. The published
  error-string corpus, measured on this release, is 139 distinct strings: 131
  driven against the binary and matched character for character, 3 matched on
  their head with the operating system's own tail narrowed, and 5 named and
  reasoned exemptions.

- **There is no database migration and no dependency change.** The SQLite schema
  version is unchanged at `1.14.0` and no migration was added. `go.mod` and
  `go.sum` are byte-identical to `v1.16.0`, so the graph engine is the same
  GoGraph `v0.14.0` and the graph store's on-disk format takes no version step. A
  graph written by either binary is read by the other.

## [1.16.0] - 2026-09-07

### Added

- **`rmp graph serve` turns a roadmap's knowledge graph into a service.** It opens
  that roadmap's store once, holds it and its exclusive advisory lock for the life
  of the process, and answers Cypher over a **Unix domain socket** until it is
  stopped, printing the socket it bound as `{"socket": "<path>"}` on stdout. The
  protocol is **Bolt version 5**, served by the graph engine's own server; Groadmap
  defines no protocol of its own and binds no network port. It is the second
  long-lived command, after `rmp web`: `SIGINT` or `SIGTERM` drains the work in
  flight, shuts the server down, checkpoints, releases the lock, removes the socket
  and exits `0`.
  - **One server per roadmap**, enforced by the store lock: a second
    `rmp graph serve` against the same roadmap fails with exit code `1` and leaves
    the incumbent's socket untouched. A server asked to bind a socket another
    roadmap's server owns is refused by a socket probe instead.
  - **Access control is the filesystem and there is no other.** The socket is
    created with mode `0600`, set explicitly rather than left to the umask, inside
    a roadmap home that is `0700`. **The server authenticates nobody and uses no
    transport security**, both deliberately, and the engine prints a warning for
    each at startup. Any caller that can open the socket can read, write, delete
    and change the schema of that roadmap's graph.
  - **What it buys is measured, not asserted.** A caller pays one store open for a
    whole session instead of one per invocation, and statements that used to
    serialise on the store's exclusive lock run concurrently under the store's
    MVCC. On an 8-core / 16-thread workstation, read throughput rises to roughly
    seven to eight times the single-client rate and stops rising at about **16**
    concurrent clients; past that knee another client buys under 5% more
    throughput and multiplies the 99th-percentile latency nearly fivefold. The
    server's connection ceiling is 128, set well above the knee because a refused
    connection is dropped without a protocol answer and is not retried.

- **`rmp graph client` sends one statement to a running server.** It resolves the
  same socket `serve` binds, sends the statement, and writes **byte for byte** what
  `rmp graph execute` writes for that statement against that graph. It reads and
  writes alike, and it **requires** a server: with nothing listening it fails with
  exit code `1` rather than opening the store, because a subcommand that quietly
  became `execute` would report a success that says nothing about whether a server
  was reached. A serialisation conflict — two clients writing the same nodes at
  once, which is ordinary inside a server — is retried under the project's retry
  policy rather than reported.

- **`--socket <path>` on `graph execute`, `graph serve` and `graph client`.** All
  three default it to `~/.roadmaps/<name>/graph.sock`, derived from the roadmap.
  The flag names **which socket is looked at** and nothing else: it does not force
  a server, does not forbid one, and does not select the store.

- **`EXPLAIN` and `PROFILE` publish the query plan, on `rmp graph execute` and
  `rmp graph client` alike.** A statement written with an `EXPLAIN` prefix is **planned
  and not executed**, and the invocation returns the statement's declared columns, no
  rows, and the plan under a new `plan` member. Written with a `PROFILE` prefix it is
  executed and returns its real rows together with what each operator cost, under a new
  `profile` member. **The two members are never both present**, which is what stops an
  estimate being read as a measurement: an `EXPLAIN` tree carries only `estimatedRows`
  and `estimatedRowsSource`, and never `rows`, `timeNs`, `dbHits` or
  `rowsRemovedByFilter`, because it ran nothing and a figure there would be invented.
  - **A statement written with neither prefix produces exactly the bytes it produced
    before**, so no existing caller is affected. Both members are omitted when empty.
  - **The two surfaces agree by construction rather than by vigilance.** The client
    inverts the Bolt encoding back onto the engine's own plan node rather than onto
    JSON, so both surfaces then run one mapping, in `internal/graphjson`. Measured
    across five statement classes, `EXPLAIN` output is byte-identical between
    `graph execute` and `graph client` with nothing excused; a `PROFILE` differs in
    `timeNs` alone, and it must, because that member measures the execution and the two
    subcommands are two executions. The specification's byte-identity claim was narrowed
    in five places to say so.
  - **Four measured keys are pointers rather than plain integers**, so that
    `omitempty` cannot collapse a counted zero into an uncounted one. Which is built is
    decided by the engine's own known-flags, never by the value. `timeNs` publishes
    whole nanoseconds rather than a millisecond float, so that the identity above holds
    on the integer instead of on two float formatters agreeing.
  - `SPEC/DATA_FORMATS.md § Graph Plan Node` is canonical for the shape;
    `SPEC/GRAPH.md § Query Plans: The EXPLAIN and PROFILE Prefixes` for the behaviour.
  - **A `PROFILE` of a writing statement is refused**, because profiling it would mean
    committing it, and neither prefix is accepted on a schema statement. Both exit `1`
    and carry the engine's own diagnostic.

### Changed

- **`rmp graph execute` and the web graph data endpoint route through a running
  server automatically.** Both now resolve the roadmap's socket before they open
  anything. With a server answering there, the statement is sent to it and the
  store is never opened locally; with nothing answering, the store is opened
  directly under the exclusive lock exactly as before. **No flag and no
  configuration selects this**, and the statement, the result, the output shape and
  the exit code are the same either way.
  - **Why it had to change.** A server holds the store's exclusive lock for its
    whole process lifetime, and no finite wait can be sized against a hold with no
    upper bound. Left on the direct path, both surfaces would have failed
    deterministically — every invocation and every graph page request — for as long
    as a server ran. Resolving the socket first is what stops a running server from
    disabling the two surfaces that existed before it.
  - **A leftover socket file is not an error.** A killed server leaves one behind;
    the refused connection is read as evidence that the roadmap is not served, and
    the caller proceeds on the direct path without removing the file.
  - **A probe that answers but yields no server is a failure, not a fallback.**
    Falling back there would send the caller at a lock a server may be holding, so
    `graph execute` fails with exit code `1`, and the web endpoint answers HTTP
    `500`. A connection lost after the statement was sent is likewise a failure and
    is **not** retried against the store: a commit is durable before it is
    acknowledged, so the statement's outcome is genuinely unknown and the error
    line says exactly that.
  - **The web interface cannot follow `--socket`, and the consequence is stated
    rather than buried.** It is an HTTP handler with no command line, and no request
    parameter carries a socket path. A server started with `--socket` therefore
    leaves that roadmap's graph page answering HTTP `500` on every request for as
    long as it runs. Start a server without the flag whenever the roadmap is also
    browsed.

### Changed — BREAKING

- **`rmp graph`'s five original subcommands are gone, and `execute` replaces all
  five.**
  `rmp graph create`, `rmp graph query`, `rmp graph update`, `rmp graph delete`
  and `rmp graph search` are **removed and are not aliases**: each is now an
  unresolved subcommand name and is answered as a dispatch failure — exit code
  `127`, the `graph` help on stderr, nothing on stdout. Every script, agent
  prompt and stored recipe that names one of them stops working, and the
  replacement is textual: `rmp graph execute` runs what any of the five ran.
  - **Why they could not survive as aliases.** The five differed in exactly one
    thing: the operation class each accepted, enforced before execution. That
    enforcement was withdrawn in this same cycle, and with it the only
    distinction between them — five names for one behaviour is a difference the
    CLI can no longer honour, and keeping them would have published a choice
    that no longer decides anything.
  - **`execute` runs what it is given, and the caller owns what that does.** No
    subcommand's contract says a statement cannot delete. Groadmap checks the
    statement's length and nothing else about its content, so a statement's
    effect is decided by its Cypher alone. `SPEC/GRAPH.md § What Groadmap Does
    Not Check` enumerates the hazards that follow, each of which reports
    success.
  - **Exit code `6` no longer means an operation-class mismatch.** On
    `graph execute` its only cause is a statement longer than the maximum query
    length of 1 MiB. The five refusal lines the classes published —
    `graph create accepts only CREATE/MERGE queries` and its four siblings — are
    withdrawn with them.
  - **The store lock collapses to one mode with one contention policy.**
    Groadmap cannot know before running a statement whether it will write, so
    every invocation takes the advisory lock **exclusively**, across the whole
    open, execution, commit, checkpoint and write-ahead-log truncation sequence,
    and an invocation that finds it held now **waits** under the project's
    bounded backoff instead of failing on the first collision. The cost is
    stated rather than hidden: two statements against the same roadmap serialise
    even when neither of them writes, where a shared reader hold let them
    overlap.
  - **A statement that appends nothing to the write-ahead log does not
    checkpoint.** With every statement now on the transactional path, the
    checkpoint is gated on the log having grown, so an ordinary read leaves
    `snapshot/` and `wal` exactly as it found them.
  - **The `--ai-help` contract changed shape**: the `graph` family publishes
    `execute`, `serve` and `client` where it published five, and the
    `graph_guard_rail_mismatch` pitfall is replaced by
    `graph_statement_is_not_checked`.

- **The web graph data endpoint executes the statement it is given, writes
  included, over an unauthenticated `GET`.** `GET /roadmaps/{name}/graph/data`
  no longer validates the `q` parameter. A `CREATE`, a `SET`, a `DETACH DELETE`
  or a schema `CREATE INDEX` submitted through the knowledge-graph page's query
  bar is executed, committed and checkpointed, exactly as `rmp graph execute`
  would run it. `?q=MATCH (n) DETACH DELETE n` empties the roadmap's knowledge
  graph. **This is an owner decision taken with the consequence stated**, and it
  is recorded in full in `SPEC/WEB.md § Security and Constraints`, rule 3: the
  server has no login, no token and no session, so the only access control is
  the bind address, and `--host 0.0.0.0` is now a **write** grant over every
  roadmap's knowledge graph rather than a read grant.
  - **The endpoint moved onto the transactional path**, which is what makes the
    write real rather than merely permitted. It now takes the store's exclusive
    lock before the open and holds it across the statement, the commit and the
    checkpoint, opens a write-ahead-log writer, and constructs the engine
    through `cypher.NewEngineWithStoreAndRecovery` — the same construction
    `rmp graph execute` performs. Without it, withdrawing the guard rail would
    have replaced one refusal with another: the read-path engine answers a write
    with `Run does not execute write or DDL statements`.
  - **A slow statement through the query bar now blocks the CLI**, and two graph
    pages open on the same roadmap serialise. The hold spans the statement, so
    an `rmp graph execute` against the same roadmap waits for it, bounded, and
    fails with exit code 1 when that wait is exhausted.
  - **The published `kind` set drops from five values to two.**
    `not_read_only`, `schema_introspection` and `relationship_read_direction`
    are **removed**, along with the four-deep precedence rule between them. What
    remains is `invalid_limit` and `execution`, and the only ordering left is
    that the `limit` is resolved before the statement runs.
  - **`SHOW INDEXES` is answered `200` with `{"nodes": [], "edges": []}`** —
    executed, not refused — because the rows it returns carry no node and no
    edge. The schema listing itself is read from `rmp graph execute`. A
    schema-introspection command written with anything but a single space
    between its two keywords is not routed to the engine's schema parser and
    fails there: `400` with `kind` `execution` and the engine's own diagnostic.
    The endpoint states no spacing correction of its own.
  - **A statement that writes nothing still changes nothing on disk.** The
    checkpoint is gated on the write-ahead log having grown, so an ordinary page
    load leaves `snapshot/` and `wal` byte for byte as it found them, and a
    roadmap with no `graph/` directory is still served as an empty graph without
    one being created — for a statement that would have written as much as for a
    read.
  - **`internal/graphlock` loses its shared mode.** `AcquireShared` had one
    caller left, this endpoint, and goes with it. There is one lock mode because
    there is one execution path.

### Removed — BREAKING

- **The two 32-bit ARM build targets are gone: `linux-armv6` and `linux-armv7`.** The
  release ships **nine** archives where it shipped eleven, and `install.sh` now refuses a
  32-bit ARM host **at architecture detection**, before any release asset is requested —
  the same treatment `i386` and `i686` already received. The refusal line's target list
  narrows from `amd64, arm64, armv6, armv7` to `amd64, arm64`, and the `/proc/cpuinfo`
  ARM-version fallback is deleted, because with no 32-bit ARM target left to choose
  between it has nothing to decide.
  - **A user on 32-bit-only hardware cannot upgrade.** That is Raspberry Pi Zero,
    Zero W, Pi 1 and Pi 2. `linux-arm64` is unaffected and covers the Pi 3, 4, 5 and
    Zero 2 W; a Pi 3 or later running a 32-bit operating system recovers by installing a
    64-bit one. Nothing else is affected: every other target is unchanged, and because no
    ARM variant remains, every archive is now named `{goos}-{goarch}` with no ARM
    exception.
  - **Three independent facts put 32-bit out of reach, and each alone is sufficient.**
    (1) *It does not compile.* GoGraph v0.13.0 pads its Bolt transaction registry entry
    to a hard-coded 128 bytes and asserts that size from both directions at compile time;
    on a 32-bit platform the structure reaches 80 bytes, one assertion resolves to an
    array of negative length, and `internal/graphserve` — which `rmp` cannot link
    without — fails to build. Measured per version: v0.12.0 builds for `GOARCH=arm` and
    `GOARCH=386`, v0.13.0 and v0.14.0 do not. (2) *It was never a verified
    configuration*, and this is about the version being replaced, not the new one: at
    **v0.12.0**, GoGraph's own suite compiled for 386 already failed three size-pinning
    tests and would not compile its packstream tests at all, while a control run of the
    same tests on `amd64` at the same commit passed — so the word size is the cause and
    not flakiness. (3) *The stored graph would not be portable.* GoGraph persists `int`,
    `uint` and `uintptr` as u64, so a graph written by a 64-bit build is misread by a
    32-bit one.
  - **Restoring the compile would have restored a build, not a working target.**
    Shipping those two binaries was a data-safety problem rather than a build problem,
    which is why they are withdrawn instead of repaired.

### Changed — BREAKING (error message text)

- **`database error: ` no longer covers the knowledge graph, and four new sentinels
  carve up what it used to.** The prefix survives, **narrowed to a roadmap's SQLite
  database** — its contents, its schema, a statement against it, or the `project.db`
  file. Everything else that used to arrive under it now carries one of:

  | Prefix | What failed | What the reader acts on |
  |--------|-------------|-------------------------|
  | `graph engine error: ` | The statement reached the engine and did not complete there: a parse failure, a refusal, an exhausted time budget, a lost write conflict | The **statement** |
  | `graph store error: ` | The graph store, its directory, or its exclusive advisory lock | The **filesystem** or the **lock holder** |
  | `graph server error: ` | A graph server, its socket, or the connection to it | The **server**, or `--socket` |
  | `I/O error: ` | Any other stream, socket, file or directory that is not a roadmap's database | The **stream or path** named |

  **The dividing line is the artefact, not the layer**, and one consequence looks
  inconsistent until that rule is read: moving a legacy `project.db`, or failing to
  secure it to `0600`, stays `database error:` although both are file operations,
  because the artefact is the database.

  **Anything that matches on the old text breaks.** This project treats a published
  error string as part of its contract — `tests/test_55_error_string_parity.py` builds
  a corpus of **138** published strings from `SPEC/COMMANDS.md` and drives them against
  the compiled binary: **131** are compared character for character after placeholder
  substitution, three are compared up to a placeholder whose tail is operating-system or
  SQLite text, and four have no deterministic hermetic trigger and are declared exempt.
  So this is a contract change, and it is recorded as one.

  **No exit code moved.** All four new sentinels reach exit `1` by the same fall-through
  `database error:` uses; `cmd/rmp/main.go` is byte-identical across the two commits that
  made the change, and `SPEC/ARCHITECTURE.md § Adding New Error Types` now **forbids** an
  exit-1 sentinel from having a `handleError` case at all, so the two can never disagree.
  The web interface is unaffected: its graph endpoint branches on its own error kind, so
  no HTTP status changed.

  One line also **inverts**: `Error: reading data directory <path>: database error`
  published the class where the operating system's diagnostic belongs, and is now
  `Error: I/O error: reading data directory <path>`. A new wrapping rule binds every
  wrap in the tree, published or not, to render the sentinel first.

- **The store-contention line stops naming a holder it cannot know.** It was
  `graph store is busy: another invocation still holds it after the bounded wait`; it is
  now `graph store is busy: still held when the bounded wait was exhausted, and nothing
  records the holder.` followed by the remedy for each of the two possible holders. The
  old line contradicted its own function's documented reasoning — a bounded wait is
  sized against the maximum lawful hold, and a server has none — and the two holders
  imply **opposite** remedies: an ordinary invocation releases shortly, so retrying
  works; an `rmp graph serve` holds for its whole lifetime, so retrying never will.
  Probing for a server was rejected rather than overlooked, because a server can start or
  stop between the probe and the print.

- **A batch refusal names the ids it is about.** `some tasks not found`, published at six
  sites for every shape, becomes `task N not found` for one and `tasks N, M not found`
  for several, naming exactly the missing ids in the caller's order, each once. The
  singular form follows the number **missing**, not the number supplied. Two sibling
  lines change with it: `task(s) not found: [999999 999998]` — Go's slice printer,
  bracketed and space-separated — becomes the same `tasks ... not found` form, and
  `task(s) not in sprint #N: [...]` becomes `task N is not in sprint #N` /
  `tasks N, M are not in sprint #N`. Nine commands publish these lines: `task get`,
  `task prio`, `task sev`, `task reopen`, `task remove`, `task stat`,
  `sprint add-tasks`, `sprint remove-tasks` and `sprint move-tasks`.

### Fixed

- **An `EXPLAIN` of a writing statement reported `{"ok": true}`** — byte-identical to
  what a real committed write reports — **over a statement that had written nothing**.
  The output was not merely uninformative, it was false, and nothing distinguished it
  from the real thing. Two sibling defects went with it: an `EXPLAIN` of a read returned
  an empty row set indistinguishable from a query that matched nothing, and a `PROFILE`
  discarded its measurement entirely. The cause was one discriminator — an output shape
  chosen on "does the statement declare columns", which an `EXPLAIN CREATE` does not.
  A prefixed statement now always returns the `{columns, rows}` shape, with empty arrays
  beside its plan where it declares no column of its own.

- **A repeated task id produced a false `resource not found` on all nine batch
  commands.** The membership guard compared a **count** where it meant a **set**, and the
  database returns one row per distinct id, so `rmp task get -r X 1,1` failed at exit `4`
  with nothing missing. `rmp sprint add-tasks 1 4,4` was worse still: it printed
  `task(s) not found: []` — a message asserting that ids were missing and then naming
  none — and `sprint move-tasks` refused a valid move at exit `6`. A repeated id is now
  accepted: the list is reduced to the set it denotes, each distinct task is acted on
  once, and one audit entry is written per distinct id. The arithmetic lives once, in
  `internal/utils/idlist.go`, so the two questions — *which ids are missing* and *how
  many are there* — cannot be answered inconsistently. Deduplication is applied at the
  call site rather than inside the shared id parser, deliberately: `sprint reorder`
  shares that parser and a repeat is a genuine error there.
  - **No invocation that previously succeeded now fails.** The only movement is
    failures becoming successes.

- **A `SET` or `REMOVE` on a relationship bound by a `CREATE` or `MERGE` clause in the
  same statement no longer loses the write.** The statement exited 0, created the
  relationship, and wrote none of the properties; `SET e = {…}` was worse still, because
  its `RETURN` echoed the value it had not written. The defect was the graph engine's and
  the move to **GoGraph v0.14.0** closed it. Proven by building the commit immediately
  before the dependency bump and the released tree and running the same eight statement
  shapes against both: **all eight lose the write before and all eight persist after** —
  `CREATE` with a scalar `SET`, with `SET e = {…}`, with `SET e += {…}`, through a `WITH`,
  inside a `FOREACH`, `MERGE` creating a new relationship, `MERGE` matching one that
  already existed, and both hops of a multi-hop `MERGE`.
  - **It was never reachable from a released Groadmap binary.** On `1.15.2` the guard rail
    refused a `CREATE … SET` on every one of the five subcommands, so the statement never
    reached the engine. The hazard became reachable when the guard rail was withdrawn
    earlier in this same window and was closed by the dependency bump later in it, so no
    released version both admits the statement and loses the write.
  - **One narrow case survives the repair and is not claimed as fixed.** A `SET` on a
    relationship bound by a `MERGE` that **matched** rather than created still loses the
    write when the ordered node pair already carries a parallel relationship in the same
    direction. It is published under Known Issues with its full precondition.
  - The hazard on an **undirected or incoming** `SET` is a different defect and remains
    open; see Known Issues.
  - **`SPEC/GRAPH.md § What Groadmap Does Not Check` item 8 still publishes the hazard in
    its original, broader form and is inaccurate as shipped.** Correcting a specification
    file belongs to the `specification-manager` and is deliberately not done here;
    `DOCS/commands/graph.md` carries the corrected scope.

### Changed — toolchain and dependencies

- **`modernc.org/sqlite` moves from v1.57.0 to v1.58.0, and its coupling moves with
  it.** The new driver requires `modernc.org/libc` v1.75.6 and `modernc.org/memory`
  v1.12.1, and both pins were set to exactly those — read from the driver's own
  `go.mod` inside the module cache, which `SPEC/BUILD.md § SQLite Driver Rules` Rule 4
  names as the authority, rather than floated by a `go get -u`. `modernc.org/libc` has a **newer**
  release, v1.75.7, which Rule 2 forbids adopting, and the driver's own changelog
  restates that instruction upstream. No gate can detect a mismatch here, which is why
  the two pins were read back out of that file after the fact rather than assumed.

  The release carries **SQLite 3.53.4** and drops the local super-journal patch that
  v1.56.0 had added, because upstream shipped its own fix for the journal-rollback
  data-corruption bug that patch worked around; recovery behaviour is unchanged. It
  also adds Linux **OFD locking**, which Groadmap does **not** enable: the mode is
  opt-in through `MODERNC_SQLITE_OFD_LOCK` or `OFDLocking(true)`, and with neither set
  the locking behaviour is byte for byte that of previous releases.

- **`github.com/RoaringBitmap/roaring/v2` moves from v2.26.0 to v2.27.0**, reached
  through `GoGraph/cypher`. The release carries a single change and it is additive — a
  portable 64-bit serialization API in `roaring64` — so nothing the dependency chain
  calls was removed or renamed.

- **`golang.org/x/exp` moves to v0.0.0-20260824195058-e88cd73687aa**, reached through
  `GoGraph/cypher/parser` and `antlr4-go/antlr/v4`, which imports `x/exp/slices`.

  `golang.org/x/sys` v0.47.0 and `golang.org/x/text` v0.41.0 were checked and are
  already at their latest published versions, so they did not move. GoGraph was at its
  latest when that check was made and moved afterwards, in the same release window —
  see the GoGraph entry below. The
  modules that only a dependency's own test binary reaches — `klauspost/compress`,
  `neo4j-go-driver/v5`, `testify`, `go-cmp`, `pprof`, `golang.org/x/mod`, and
  `modernc.org/cc`, `ccgo` and `gc` — are in the module graph but in neither the build
  nor `go.mod`, and did not move either.

- **`github.com/FlavioCFOliveira/GoGraph` moves from v0.12.0 to v0.14.0**, absorbing two
  upstream releases. **v0.13.0** made `EXPLAIN` and `PROFILE` parseable Cypher statement
  prefixes — until then the engine's plan renderers were reachable only from Go, so no
  Bolt client could ask for a plan — and carried seven changes marked breaking, every one
  of which turns a previously silent failure loud. **v0.14.0** made the plan's db-hits
  figure tri-state, so that a counted zero is no longer printed identically to a figure
  that was never counted, added a `RowsRemovedByFilter` column, and taught the planner to
  consume its own property statistics when ordering a disjoint-component join. Both
  releases leave `go.mod` and `go.sum` byte-identical to their predecessor, and the
  engine's openCypher TCK gate is unchanged at 3897/3897 across both.

  **One consequence is worth stating because it surprises.** Now that the planner reads
  its own statistics, **the plan a statement runs can differ according to whether the
  engine's statistics have been refreshed**. The result the statement returns is
  identical either way; only the plan that produced it, and therefore what an `EXPLAIN`
  or a `PROFILE` reports, may differ.

### Notes

- **Why this is `1.16.0`, and what the number does not tell you.** `SPEC/VERSION.md` defines `MAJOR` as
  "incompatible API changes or major architectural changes", and this release contains
  three independent incompatibilities, any one of which would carry the bump on its own:
  1. **Five subcommands were removed with no aliases.** `rmp graph create`,
     `query`, `update`, `delete` and `search` are each now an unresolved subcommand name
     answered with exit `127`. Every script, agent prompt and stored recipe that names
     one of them stops working, and no compatibility shim exists.
  2. **Two published build targets were withdrawn.** A user on 32-bit ARM hardware
     cannot upgrade at all, because the release no longer produces an archive for them.
     That is the strongest form of incompatibility a distributed binary has.
  3. **Published error strings changed across many lines.** Anything matching on the
     `database error: ` text for a graph or I/O failure breaks. This project treats
     those strings as contract and drives a 138-string corpus against the binary, 131 of
     them matched character for character, which is what makes them API rather than
     incidental output.

  Two further changes are incompatible in effect if not in signature: the web graph data
  endpoint now **executes writes** over an unauthenticated `GET`, so `--host 0.0.0.0` has
  become a write grant where it was a read grant; and the endpoint's published `kind`
  enum drops from five values to two.

- **What did NOT change, and why it does not soften the above.** No exit code moved
  anywhere. No flag was removed. The JSON success shapes are unchanged except for two
  additive, mutually exclusive members, `plan` and `profile`, which appear only for a
  statement written with an `EXPLAIN` or `PROFILE` prefix — and those prefixes only
  became parseable in this same release window, so no consumer can have depended on
  their earlier output. A statement written with neither prefix produces exactly the
  bytes it produced before. These are reasons the release is not *more* disruptive than
  it is; none of them is a reason to call it `MINOR`.

- **The number is the owner's decision and not the strict reading.** A strict reading of
  the three incompatibilities above gives `MAJOR`. The project publishes `1.16.0`, by the
  owner's explicit decision, on the same footing as its two predecessors: `1.15.0` shipped
  breaking changes as a `MINOR` and `1.15.2` shipped them as a `PATCH`, each recorded at
  the time rather than inferred later. This entry is that record.

  **So do not read the minor digit as a promise that nothing breaks.** Three things break,
  they are enumerated above, and the list is the warning the number does not carry. Read
  **Changed — BREAKING** before upgrading, and in particular before upgrading anything
  that invokes `rmp graph create`, `query`, `update`, `delete` or `search`, that runs on
  32-bit ARM, or that matches on the text of an error message.

- **There is no database migration.** The SQLite schema version is unchanged, and the
  graph store's on-disk format takes no version step — the snapshot manifest declares
  `version: 3` under both binaries. The round trip was measured in both directions with
  binaries built from the two tags, rather than assumed: a graph plus a registered index
  written by `1.16.0` reads back correctly under `1.15.2`, and a graph plus an index
  written by `1.15.2` reads back correctly under `1.16.0` with the index still `ONLINE`. The one additive
  change that an older reader cannot consume — two new columnar wire values for 1- and
  2-byte edge-weight kinds — makes it **refuse the file** rather than misread it, and
  Groadmap writes no edge weights, so it is not reachable through `rmp`.

### Known Issues

Every entry below was **re-measured against the released binary immediately before the
tag**, not carried forward. That discipline changed three of the six entries this cycle
had accumulated: one was **narrowed to a precondition** after the dependency bump repaired
most of it, one specification contradiction had already been repaired, and one could not
be reproduced at all. The last two are recorded under *Withdrawn after re-measurement*
rather than deleted in silence.

- **One statement can drive the process to gigabytes of resident memory.** Every mutation
  a statement has applied is retained until its rollback finishes, across four
  accumulators — the write-ahead-log operation buffer, the applied graph state, the undo
  log, and an index buffer — and nothing bounds how many mutations it applies before the
  time budget cuts it. Re-measured for this release under a 4 GB cgroup limit against a
  ~100 KB store: `MATCH (a),(b),(c) CREATE ()` reached a peak resident set of
  **2.6 GB** and the process took **~25 seconds** to exit, against a 5-second statement
  budget — the gap being the undo replay. An earlier run in this same cycle measured
  3.3 GB. **Neither figure is a maximum**; the cost tracks the budget and the hardware
  rather than the size of the graph. There is a ceiling: given a budget long enough, the
  engine's own row cap cuts the statement at roughly 20 GB. A pure read of the same
  Cartesian shape is cut at the budget and costs about 30 MB, so the memory cost belongs
  to the write path and the two are distinct defects rather than one seen twice. Nothing
  was written in any run, and the store was byte-identical afterwards: this is an
  availability defect, not a durability one. A short-lived `rmp graph execute` returns the
  memory by exiting; `rmp graph serve` and `rmp web` have no exit to return it at.

- **A server's shutdown is not bounded.** A statement the budget cut while it was writing
  is inside an undo replay that takes no cancellation, and the store cannot close until it
  returns. Re-measured for this release: `SIGTERM` to a server with one such statement in
  flight held for **16.2 s and 27.3 s** across two trials; an earlier run in this cycle
  measured 35.6 s. **These are the largest observed, not a maximum**, and no ceiling has
  been established. The socket is still removed and the store is still intact afterwards.
  A supervisor that escalates `SIGTERM` to `SIGKILL` after a short grace period may kill
  the server mid-replay; every acknowledged commit is still durable and the next open
  replays the log, but the shutdown checkpoint is lost.

- **A `SET` on a relationship bound by a `MERGE` that matched an existing relationship is
  silently discarded when the ordered node pair already carries a parallel relationship.**
  This is what survives of a broader hazard the move to GoGraph v0.14.0 otherwise closed
  (see **Fixed**), and the surviving precondition is narrow: all three of the following
  must hold. The relationship variable is bound by a `MERGE` clause in the same statement;
  that `MERGE` **matched** rather than created; and the same ordered pair
  `(source, target)` already carries another relationship **in the same direction**. When
  all three hold the statement exits 0, reports `{"ok": true}`, and writes nothing, while
  a following read shows the previous value. Measured: with `(a)-[:OTHER]->(b)` present,
  `MERGE (a)-[e:T]->(b) SET e = {c:2}` over an existing `T` leaves `c` at `1`; the scalar
  form behaves identically. Removing any one of the three restores the write — an isolated
  pair is correct, a parallel edge in the **reverse** direction does not trigger it, and a
  plain `MATCH ... SET` writes correctly with the parallel edge present. **Bind with
  `MATCH` rather than `MERGE`** when you intend to update a relationship that already
  exists, or set the properties in a second statement after a fresh `MATCH`.

- **An undirected or incoming `SET` on a relationship does not write every relationship it
  matched, and how much it loses depends on the data.** A write persists only where the
  row's left-hand node is the relationship's stored source and its right-hand node the
  stored target. Re-measured for this release on a single stored
  `(alice)-[:MENTORS]->(bob)`: the pattern anchored with `alice` on the left writes
  correctly; the same pattern written with `bob` on the left **silently writes nothing**,
  exits 0, reports the value it did not write, and leaves the property at its previous
  value. A fully unanchored sweep is **safe**, because each relationship is then emitted
  twice — `count(e)` returns 2 for one stored edge — and one of the two rows is correctly
  oriented. **The selective statement is the hazardous one and the sweeping one is safe**,
  which inverts a careful reader's intuition. Write through an outgoing pattern, which can
  be anchored on either endpoint. `DELETE` is unaffected and removes everything it
  matched, verified through the reversed pattern.

#### Withdrawn after re-measurement

- **The `SPEC/DATA_FORMATS.md § Graph Client Result` contradiction is gone.** It was
  published as requiring both byte-identical client output and a millisecond-precision UTC
  rendering for temporal values, which `rmp graph execute` has never produced. The file as
  released states neither: the byte-identity rule explicitly excludes `timeNs` and nothing
  else, and the temporal rule renders each of the six kinds in the ISO 8601 form of **its
  own type** rather than as an instant in UTC. Verified against the binary as well as the
  text: the same temporal statement through `graph execute` and `graph client` produces
  byte-identical output.

- **The retry-ladder exhaustion could not be reproduced.** It was published as "about 1% of
  writers to a single hot node exhaust the client's retry ladder", on a sample of 2
  failures in 200. Re-measured at 16 concurrent `rmp graph client` writers to one node over
  100 rounds — **1,600 invocations, 0 failures**, with the final counter matching the number
  of successful writes exactly, so no update was lost either. Under a stable 1% rate, zero
  failures in 1,600 trials has probability of order 10⁻⁷. **This is reported as not
  reproduced rather than as fixed**, because the original harness is not available to rule
  out a difference in how simultaneous the writers were.

## [1.15.2] - 2026-09-01

**The release in which the knowledge graph gains a schema.** `rmp graph update` becomes
the subcommand through which a roadmap's graph indexes and constraints are created,
listed and dropped. One sprint, five tasks, one feature commit. The sprint set out to
survey what the backing engine offers, and found something else: of the four obstacles
between Groadmap and index management, **three were Groadmap's own defects and not one
of them was visible from outside**. The fourth is upstream and remains.

**The number is `1.15.2`, and it is neither a pure `PATCH` nor backward compatible.**
`SPEC/VERSION.md` defines `PATCH` as "Bug fixes, backward compatible". This release
satisfies neither half exclusively. It adds a **feature** — schema management, a new
`SPEC/GRAPH.md § Schema Management` and acceptance criteria 62 to 69 — which the policy
classifies as `MINOR`. It also **narrows three published contracts**, each of which
breaks an invocation that succeeded on `1.15.1`, which a strict reading of Semantic
Versioning 2.0.0 classifies as `MAJOR`. `1.16.0` was recommended and not taken; `2.0.0`
was declined as signalling a larger rupture than the changes' real reach. The project
publishes `1.15.2` by the owner's explicit decision, recorded with its reasoning under
**Notes** so it can be reviewed rather than inferred. **The number warns nobody about
what breaks, and it announces nothing about what is new.** Read **Added** for the
feature and **Changed — BREAKING** for what stops working.

**What was silently wrong before is the most consequential part of this release.** The
graph checkpoint — which runs after *every* graph write — wrote a snapshot carrying no
schema at all, and then truncated the write-ahead log in which the `CREATE INDEX` and
`CREATE CONSTRAINT` events were the only surviving record. Both engine constructors then
discarded whatever schema the store open did recover. **A `UNIQUE` constraint therefore
stopped being enforced across a restart and admitted duplicates in silence**, and
`SHOW INDEXES` reported an empty schema whatever the store held. None of it was
reachable through `rmp` on `1.15.1`, because the guard rail refused every DDL clause on
all five subcommands — which is precisely what kept the defects invisible, and what
would have made this release's feature inert had the two shipped together.

The dependency moves to **GoGraph v0.12.0**, a non-breaking pre-1.0 `MINOR` release.
There is **no database migration**: the SQLite schema version is unchanged.

**No performance win is claimed, because none was measured.** See **Notes**, which also
corrects a figure this project had been repeating.

### Added

- **`rmp graph update` is the schema subcommand of the knowledge graph.** It is the only
  `graph` subcommand that accepts more than one operation class, and it accepts three:
  the `SET`/`REMOVE` write it already accepted, schema-mutating DDL, and schema
  introspection. `create`, `query`, `delete` and `search` are unchanged and keep
  refusing every DDL clause; `query` and `search` keep accepting introspection as the
  read-only class it always was.

  The accepted forms, established from the pinned engine rather than from what a graph
  engine is assumed to offer:

  ```
  CREATE INDEX [name] [IF NOT EXISTS] FOR (n:Label) ON (n.property)
                                      [OPTIONS {indexType: 'hash' | 'btree'}]
  DROP INDEX <name> [IF EXISTS]
  CREATE CONSTRAINT [name] [IF NOT EXISTS] FOR (n:Label)
                           REQUIRE n.property IS UNIQUE | IS NOT NULL
  DROP CONSTRAINT <name> [IF EXISTS]
  SHOW INDEXES | SHOW CONSTRAINTS   (singular aliases accepted;
                                     optional YIELD / WHERE / RETURN tail)
  ```

  Constraints are in scope deliberately, beyond the sprint's own title, so that one
  subcommand owns the schema rather than two-thirds of it.

- **Worked example.** Each line is a separate process invocation, and that is the point:
  the schema survives between them.

  ```bash
  rmp graph update -r myproject --query "CREATE INDEX spec_key FOR (n:Spec) ON (n.key)"
  # {"ok": true}

  rmp graph update -r myproject --query "SHOW INDEXES"
  # {"columns":["name","state","type","entityType","labelsOrTypes","properties"],
  #  "rows":[["spec_key","ONLINE","hash","NODE",["Spec"],["key"]]]}

  rmp graph update -r myproject --query "DROP INDEX spec_key"
  # {"ok": true}
  ```

- **Index kinds are `hash` (the default) and `btree`**, selected with
  `OPTIONS {indexType: 'btree'}`. They are GoGraph's own vocabulary and deliberately not
  Neo4j's `RANGE`/`TEXT`/`POINT`. An index or a constraint covers a **single node
  property**: composite and relationship-property forms are refused by the engine.
  `state` is always `ONLINE`, because every index is built synchronously, and
  `entityType` is always `NODE`.

- **Naming.** A declared name is used verbatim, with no suffix appended. An omitted name
  is derived as `<lowercased label>_<property>_<type>`, so
  `CREATE INDEX FOR (n:Spec) ON (n.title)` becomes `spec_title_hash`. Removal is by name
  only, and `SHOW INDEXES` is the authoritative report of the name an unnamed object was
  given.

- **Altering and recreating an index are `DROP` then `CREATE`, in two invocations, and
  they cannot be made atomic.** The engine has no `ALTER INDEX`; `REBUILD INDEX` and
  `CREATE OR REPLACE INDEX` do not exist either, and all three were probed directly
  against the parser at v0.12.0 rather than inferred from documentation, each failing
  with `cypher: parse: unexpected "<KEYWORD>" at 1:0`. Atomicity is not merely absent
  but unreachable: schema DDL does not run inside a transaction, so no invocation can
  wrap the pair. **Between the two, the index does not exist**, and a failure of the
  second half leaves it dropped and not recreated. Both halves are O(N) in the label's
  population, because `CREATE INDEX` back-fills from the data already in the graph.

- **One statement per invocation**, enforced by Groadmap rather than delegated. A schema
  statement carrying a further clause is refused with exit `6` before the store is
  opened. The check is structural — it walks the engine's own DDL grammar to find where
  the statement ends — and never a search of the query text for clause keywords, so a
  property legitimately named after a clause is accepted:
  `CREATE INDEX spec_set FOR (n:Spec) ON (n.set)` creates an index on a property called
  `set`. Before refusing, the mirror is checked against the engine's real parser and the
  statement is admitted whenever the two disagree, so a mirror that drifts fails open.
  See **Notes** for the upstream defect that makes the rule necessary.

- **Output shape.** A schema-mutating statement returns `{"ok": true}`; a
  schema-introspection command returns the `{columns, rows}` listing **although it
  carries no `RETURN` clause**, and the listing is identical to the one the same command
  returns under `rmp graph query`. `SPEC/DATA_FORMATS.md § Graph Write Result` therefore
  changes its discriminator from "has a `RETURN` clause" to "produces result columns";
  for every data-writing query the two coincide exactly, and they part company only on
  the schema statements.

- **Failure classes and their exit codes**, which are not the ones a reader expects.
  Exit `6` is the guard rail: an operation-class mismatch, a `SHOW` whose two keywords
  are not separated by exactly one space, or a second clause after a schema statement.
  Exit **`1`** is the engine: a duplicate `CREATE INDEX` or `CREATE CONSTRAINT`, a
  `DROP` naming an object that does not exist, a definition the engine does not support,
  and a `CREATE CONSTRAINT` the data already in the graph does not satisfy. Groadmap
  cannot know whether an object exists without opening the store, so the check belongs
  to the engine. Write `IF NOT EXISTS` or `IF EXISTS` to make either a silent no-op.

- **A DDL statement whose keywords are irregularly spaced is admitted by the guard rail
  and refused by the engine at exit `1`**, with the engine's parse diagnostic rather
  than a spacing message. This is the cost of the DDL matcher's deliberate whitespace
  tolerance, and it is specified rather than tolerated: the matcher is wide because its
  job on the other four subcommands is to *refuse*, and narrowing it to improve one
  diagnostic would reopen the hole those four depend on. Nothing is created and the
  graph is byte-identical afterwards.

- **The AI contract gains two pitfalls** — `graph_schema_two_statements_in_one_query`
  and `graph_schema_failure_exit_code` — and `graph_guard_rail_mismatch` is rewritten to
  say that `update` accepts three classes. The `graph` and `graph update` help screens
  document the accepted statements, the one-statement rule, the absent `ALTER INDEX`,
  and both exit codes.

- **`tests/test_64_graph_schema_management.py`**, a new E2E module that drives durability
  across the process boundary, the exit codes, and cross-surface agreement. The suite
  grows from 62 registered modules to **63**.

### Changed — BREAKING

- **The web graph data endpoint refuses a schema-introspection command: HTTP `200`
  becomes HTTP `400`.** `GET /roadmaps/<roadmap>/graph/data?q=SHOW INDEXES` returned
  `{"nodes":[],"edges":[]}` at HTTP `200` — an empty graph presented as the answer, with
  nothing to distinguish it from a query that genuinely matched nothing. It now answers
  HTTP `400` with the `schema_introspection` kind and a message naming `rmp graph query`
  as where a schema listing is obtained. The same holds for `SHOW CONSTRAINTS` and both
  singular aliases.

  | Invocation | On `1.15.1` | On `1.15.2` |
  |------------|-------------|-------------|
  | `?q=SHOW INDEXES` | `200`, `{"nodes":[],"edges":[]}` | **`400`**, `kind: schema_introspection` |
  | `?q=SHOW CONSTRAINTS` | `200`, `{"nodes":[],"edges":[]}` | **`400`**, `kind: schema_introspection` |
  | `?q=SHOW  INDEXES` (two spaces) | `400`, `kind: invalid_keyword_spacing` | **`400`**, `kind: schema_introspection` |
  | `?q=MATCH (n) RETURN n` | `200` | `200` — unchanged |

  Measured on both binaries against the same store. **Migration:** a caller that reads a
  schema listing through the web endpoint must move to `rmp graph query` or
  `rmp graph update`, which report it in full. The page draws a graph of nodes and
  edges; its response shape carries no tabular rows, and rendering one would have meant
  changing the response shape, the handler and the front end.

- **`invalid_keyword_spacing` is withdrawn from the web endpoint's published `kind`
  enum**, replaced by `schema_introspection`. The set stays closed at **five** values:
  `not_read_only`, `invalid_limit`, `schema_introspection`,
  `relationship_read_direction`, `execution`. Removing a published value is a contract
  narrowing rather than an addition, and it was chosen deliberately: with the class
  refused outright at every spacing, a spacing complaint would have prescribed a
  correction that does not work and sent the caller round a loop ending in the same
  refusal — two kinds, one correction, two round trips.

  **Migration:** a client that branches on `kind` must rename the case. **The CLI is
  untouched** and keeps the keyword-spacing rejection on `graph query`, `graph search`
  and now `graph update`, because those surfaces *accept* the class and there the
  spacing genuinely is the whole objection. The two surfaces share the classification
  and differ only in the verdict; the divergence is specified in both directions in
  `SPEC/GRAPH.md § Keyword Spacing in a Schema-Introspection Command`, which is
  canonical for it.

- **The `graph update` operation-class refusal is retired and replaced.** The string
  `graph update accepts only SET/REMOVE queries` no longer exists in the binary. The
  line is now:

  ```
  Error: validation error: graph update accepts only SET/REMOVE, index/constraint DDL, and schema-introspection queries
  ```

  The exit code is unchanged at `6` and the condition is unchanged: a data-writing
  `CREATE`, `MERGE`, `DELETE` or `DETACH DELETE` under `graph update`. Only the wording
  moved, and it had to: a message naming one class would send a caller looking for a
  schema subcommand that does not exist. `SPEC/COMMANDS.md § Published Error Strings Are
  Exact` publishes the string verbatim and `tests/test_55_error_string_parity.py` drives
  the published corpus against the binary, so the two are one contract.

  **Migration:** any automation, test, or log matcher that compares this line exactly
  must be updated. The other four subcommands' refusals are byte-identical to `1.15.1`.

- **A fourth change was reported as breaking and, measured, is not.** `graph update` now
  refuses a schema statement carrying a further clause. On `1.15.1` the same query
  already exited `6` — refused by the class rule, because `graph update` accepted no DDL
  at all — so **no invocation that succeeded on `1.15.1` fails because of this rule**;
  only the message changed. Both binaries were run to establish that rather than reading
  it off the diff. The rule is nevertheless load-bearing, because without it the new
  feature would have inherited the engine's silent discard described under **Notes**;
  it is documented under **Added**, where it belongs.

### Fixed

- **The graph checkpoint erased every index and constraint definition from disk.** This
  is the defect that reshaped the sprint, and it applied to constraints exactly as to
  indexes. `checkpointGraph` wrote the snapshot with
  `snapshot.WriteSnapshotFullWithMapperCodec`, which persists **no schema at all**, and
  then truncated the write-ahead log — where the `CREATE INDEX` events were the only
  surviving record. `runGraphWrite` performs that checkpoint after **every** graph write.
  Measured on `1.15.1`: `recovery.Open` reported `Indexes=1` before the checkpoint and
  **`Indexes=0`** after it. The definition was not merely invisible to the wrong
  constructor; it was gone from disk, and no constructor could recover what no longer
  existed.

  **What that costs is not a missing listing.** A `UNIQUE` constraint whose definition
  has been erased **stops being enforced the moment the process exits**, and the next
  write admits the duplicate it would have refused, with no error anywhere.

  The snapshot is now written with
  `snapshot.WriteSnapshotFullWithMapperCodecConstraintsAndIndexDefs`, fed from
  `Engine.ConstraintSpecsForSnapshot()` and `Engine.IndexSpecsForSnapshot()`.
  `checkpointGraph` takes the **engine** as a parameter rather than the two slices, so it
  reads them itself at the one moment they are correct — from the engine that just ran
  the statement, and **before** the log is truncated. That ordering is load-bearing and
  is specified as such.

- **Both engine constructors discarded the recovered schema.** `recovery.Open` returned
  the durable definitions correctly and neither constructor Groadmap used re-registered
  them, so `SHOW INDEXES` answered **zero rows at exit `0`** whatever the store held, and
  `DROP INDEX` failed with `index: no index by that name`. The read path moves from
  `cypher.NewEngine` to `cypher.NewEngineWithOptions` carrying the recovered constraints
  and indexes — **still opening neither a transactional store nor a write-ahead-log
  writer**, which is the guarantee the read path and the web interface depend on. The
  write path moves from `cypher.NewEngineWithStore` to
  `cypher.NewEngineWithStoreAndRecovery`.

  A second symptom of the write-path constructor is worth naming, because it is quiet:
  under the old constructor the engine **auto-registered** recovered constraints under
  **synthesised** names — `recovered_unique_Spec_key` in place of the declared
  `spec_key_uq` — so a constraint that survived could not be dropped by the name its
  author gave it.

- **The web graph data endpoint answered schema introspection with an empty graph.**
  Covered above under **Changed — BREAKING**; it is recorded here too because the old
  behaviour was a defect and not merely a different contract. The endpoint accepted the
  statement, executed it, and had nowhere to put the result, so it returned an empty
  graph at HTTP `200`.

- **`rmp graph query` and `rmp graph search` report the schema the store actually
  holds.** Both accepted `SHOW INDEXES` and `SHOW CONSTRAINTS` on `1.15.1` and answered
  zero rows regardless. The shape and the exit code are unchanged, so this is a **silent
  change in output** rather than a loud one — and it is unreachable in practice on an
  existing roadmap, because no `rmp` path on `1.15.1` could register a schema for the
  listing to omit.

- **Four false statements in `DOCS/commands/graph.md`** — that schema introspection is
  rejected by the write subcommands, that DDL is rejected by every subcommand, the
  `update` row's Rejects column, and the claim that the keyword-spacing rule applies
  under `query` and `search` only. No test gated that file, which is why the suite was
  green with it stale. The `update` section now documents every accepted statement with
  runnable examples, all of which were executed against a freshly built binary.

- **Three stale failure-class counts in code comments and one in documentation.**
  `internal/web/data.go` said "The four kinds" over a block holding five;
  `internal/web/static/graph.js` said "three"; the `handleGraphData` doc comment in
  `internal/web/pages.go` enumerated three of five; and `DOCS/commands/web.md` was two
  kinds behind, missing `relationship_read_direction`. Each now names the single
  canonical enumeration — `SPEC/WEB.md § Query-Bar Error Handling`, rule 5 — instead of
  repeating the list, which is what let four copies drift apart.

- **Fourteen sentences across `SPEC/` had become false and were corrected**, four of them
  invalidated by this sprint's own design. One had gone unnoticed since long before:
  `SPEC/DATA_FORMATS.md` stated that a query without a `RETURN` clause outputs exactly
  `{"ok": true}`, which `SHOW INDEXES` falsifies.

### Changed — toolchain and dependencies

- **GoGraph `v0.11.0` → `v0.12.0`.** A pre-1.0 `MINOR` release, non-breaking by its own
  audit: no exported identifier removed, no exported signature changed, no exported
  struct field dropped, and 51 exported identifiers added. The openCypher TCK gate is
  unchanged at **3897/3897**, over the same scenario population. The release is the
  product of a deterministic-simulation-testing campaign that found **50 module
  defects**, five of the severity-9 ones silent. GoGraph's own `go` directive stays at
  `go 1.26`, so Groadmap's Go floor of `1.27.0` is unaffected.

  The upgrade was performed mid-sprint to re-test whether the two surveyed engine
  limitations still held — **they do**, and every finding was re-measured at v0.12.0
  rather than carried over. It then turned out to bring something the survey had missed:
  `cypher.NewEngineWithStoreAndRecovery` (`cypher/index_hydration.go`), in a file that
  does not exist at v0.11.0, which GoGraph names **the recommended constructor for
  opening a persisted store**. It hydrates each index from the snapshot payload instead
  of rebuilding it by a full graph scan, and forgetting it is silent — the engine still
  opens and still answers correctly. For a CLI that opens the store, runs one statement
  and exits, "on every restart" means **on every invocation**.

- `github.com/RoaringBitmap/roaring/v2` `v2.24.0` → `v2.26.0`, indirect, pulled by
  GoGraph.

- `SPEC/BUILD.md` and `SPEC/GRAPH.md § Dependency` record the new pin. GoGraph remains
  pinned to an exact tag.

### Internal

- `internal/cypherguard/schemastatement.go`, the structural mixed-statement detector, with
  its own test file. Three simpler mechanisms were rejected with evidence, one of them
  subtle: probing the engine's DDL parser on shrinking prefixes is **unsound**, because
  `parseIndexOptions` returns successfully with no closing brace, so a statement ending
  in `OPTIONS {indexType:'hash'}` has a strict prefix that parses to an identical plan.
- `internal/commands/graph_schema_durability_test.go`, four regression tests proved by
  three separate mutations, because three independent defects produce the same zero-row
  symptom. One asserts the write-ahead log is **0 bytes** before reading anything back,
  so a pass cannot come from the log still holding the events; another asserts its own
  control first, so it states something about the constructor rather than about the store.
- `internal/web/graph_schema_introspection_test.go`, proved by five mutations, seeding a
  real index and constraint so the refusal is refusing a statement that would have had an
  answer.
- `SPEC/GRAPH.md` gains `## Schema Management` with six subsections, and
  `Operation Classes`, `Per-Subcommand Validation Rules`, `Keyword Spacing`,
  `Engine Constructor by Path`, `Synchronous Checkpoint on Write` and `Error Handling`
  are rewritten. Seven `SPEC/` files changed.

### Notes

- **On the Semantic Versioning classification.** `SPEC/VERSION.md` classifies new
  backward-compatible functionality as `MINOR` and an incompatible change as `MAJOR`.
  This release contains both, so no single class fits it, and the number was decided
  rather than derived. Three readings were put to the owner with the evidence:

  - **`2.0.0`** — the strict reading. Three published contracts were narrowed, and
    Semantic Versioning 2.0.0 makes an incompatible change to a public API a `MAJOR`
    change without regard to how small the reach is.
  - **`1.16.0`** — the recommended reading, and **not taken**: the release's defining
    change is a new feature, and `MINOR` is the class that announces one.
  - **`1.15.2`** — chosen by the owner's explicit decision.

  The reasoning for the choice, recorded so it can be reviewed: the narrowed contracts
  are all on the graph surface's edges — one machine-readable enum value on a read-only
  local web page, one status code on the same page, and one CLI error string — while the
  surface at large is a roadmap-authoring CLI rather than a library API that other code
  links against, with no compilation to break and no dependency resolver to mislead;
  and every incompatibility fails loudly and immediately rather than silently altering a
  result.

  **That does not soften the incompatibility, and it does not make this release a
  routine patch.** A reader who sees `1.15.1 → 1.15.2` and expects a drop-in replacement
  will be wrong about three things, and a reader who concludes there is nothing new to
  try will be wrong about the whole point of the release. The classification is a project
  decision; both the incompatibility and the feature are facts, and all three are stated
  here. This release states its own reading. `1.15.1` reached a comparable conclusion on
  different grounds and is not cited as cover for this one.

- **Do not run a `1.15.1` or older binary against a graph that carries schema.** This is
  the release's one real upgrade hazard, and it is a consequence of the checkpoint fix
  rather than of the feature. **Measured**, on a store holding one index and one enforced
  `UNIQUE` constraint: a `1.15.1` binary *reads* the store correctly, but its first
  **successful** graph write checkpoints through the old snapshot writer, and afterwards
  `constraints.bin` and `indexdefs.bin` are gone from `<roadmap>/graph/snapshot/`,
  `SHOW INDEXES` and `SHOW CONSTRAINTS` return zero rows, and **a duplicate that the
  constraint had refused a moment earlier is accepted at exit `0`**. Nothing warns you.
  Replace the binary on `PATH` before writing to a graph that has a schema. A roadmap
  whose graph carries no schema is unaffected, and the snapshot for such a graph is
  structurally unchanged, because the writer omits a component whose slice is empty.

- **The upstream defect that remains, and why Groadmap refuses mixed statements itself.**
  The engine's DDL sub-parser stops as soon as its grammar is satisfied and **discards
  the rest of the statement with no error, no notification and no other trace**, returning
  success. Measured at v0.12.0 on all four schema-mutating forms. The dangerous shape is
  not garbage but a valid second clause:

  ```
  CREATE INDEX ix FOR (n:Spec) ON (n.key) MATCH (m:Spec) SET m.reviewed = true
  ```

  which creates the index, silently drops the `MATCH ... SET`, and exits `0` with
  `n.reviewed` still `null`. The defect is confined to that one sub-parser: the `SHOW`
  parser and the general Cypher grammar both reject a trailing tail correctly, so it is a
  gap rather than a policy. It is not filed upstream; it is recorded here and in the
  knowledge graph so the next GoGraph bump can re-test it.

- **On scale, and a correction to a figure this project had been repeating.** The work
  was justified throughout on the ground that "the engine's planner does not seek below
  1024 nodes per label", so no index on a roadmap-sized graph could ever be used. **That
  figure is stale.** It is `rangeSeekMinLabelPopulation`, and it was `1024` at
  GoGraph v0.11.0 and is **`64`** at v0.12.0 (`cypher/range_seek_plan.go`), lowered
  upstream after measurement showed the old floor suppressing the index across the whole
  range where it wins. The premise was read at v0.11.0 and carried through the upgrade
  without being re-read.

  So the reasoning no longer holds as it was stated. This project's own graph holds
  **710 nodes**, and four of its labels are above the new floor — `Test` 278,
  `Requirement` 142, `Memory` 121, `CodeFile` 111 — where none was above the old one.

  **No performance win is claimed even so, because none was measured.** Measured through
  the CLI over a 300-node label, ten invocations each: **10 ms per invocation with no
  index and 10 to 11 ms with one**. Process start and store open dominate, and at
  roadmap scale any planner effect is below the noise this project can observe. What
  this release delivers is that a schema can exist, survive a checkpoint, and go on being
  enforced — not that a query got faster.

- **No database migration, and no JSON key changed on any existing command.** The SQLite
  schema version is unchanged. The graph snapshot gains two components,
  `constraints.bin` and `indexdefs.bin`, and only for a graph that has a schema.

- **The pre-release vulnerability check was run and is clean.** `govulncheck ./...`
  reports `No vulnerabilities found` at exit `0` against the exact tree being released,
  on the Go 1.27.0 toolchain with scanner v1.7.0 and a database updated 2026-08-28.

- **Known issues are listed in `release-notes/v1.15.2-20260901.md`, and nothing there was
  copied forward on trust.** Each item states how it was checked for this release. The one
  that can affect a user in normal use — a stranded `snapshot.bak` stopping every later
  checkpoint while the write still exits `0` — was **reproduced on this tree at GoGraph
  v0.12.0**; the snapshot archive step was read in both engine versions and is
  byte-for-byte the same, so the dependency bump neither fixed nor worsened it. This
  release makes it matter more than it did, because the snapshot now carries the schema.
  Two items `1.15.1` recorded were **not** re-verified in this cycle and are deliberately
  not repeated; they are named in the release notes rather than dropped in silence.

- See `SPEC/GRAPH.md § Schema Management`, `§ Accepted Schema Statements`,
  `§ Schema Object Names`, `§ One Statement per Invocation`,
  `§ Altering and Recreating an Index`, `§ Schema Failure Classes`,
  `§ Recovered Schema on Both Paths`, `§ Engine Constructor by Path`,
  `§ Synchronous Checkpoint on Write`, `§ Per-Subcommand Validation Rules` and
  `§ Keyword Spacing in a Schema-Introspection Command`, with acceptance criteria 62 to
  69; `SPEC/WEB.md § Query-Bar Error Handling` (rules 5 and 6, case 10) and
  `§ Graph Data Endpoint`; `SPEC/COMMANDS.md § Graph Management` and `§ Published Error
  Strings Are Exact`; `SPEC/DATA_FORMATS.md § Graph Write Result` and `§ Graph View
  Data`; `SPEC/ARCHITECTURE.md § Exit Codes`;
  `SPEC/HELP.md § Graph family help specifics`; and
  `SPEC/BUILD.md § External Dependencies`.

## [1.15.1] - 2026-08-26

A correctness release, and nothing else. Two sprints — **90 completed tasks across 87
commits** — land together under one exclusive rule: fix the defects Groadmap has today;
do not hunt for features, and do not complete features that were never built. A defect
was defined, and enforced, as a divergence between what the software **does** and what
it is **specified** to do, reproducible against the built binary. Ninety times over,
that test was applied before any code was written. Mid-sprint, eighteen members were
returned to the backlog for failing it; fourteen were later readmitted by explicit
decision, and four are still there.

**The number is `1.15.1` and the release is not backward-compatible.**
`SPEC/VERSION.md` defines `PATCH` as "Bug fixes, backward compatible"; this release
contains a dozen changes that make an invocation which succeeded on `1.15.0` fail on
`1.15.1`. Under a strict reading of Semantic Versioning 2.0.0 that is a `MAJOR` change.
The project publishes it as `1.15.1` by the owner's explicit decision, on the ground
that every change is the correction of a divergence from a contract that was **already
published** — the exit code `127`, the comma-separated id list, the "255 characters"
cap, the date-only filter form, the published error strings — so a caller relying on
the old behaviour was relying on a defect. **That does not soften the incompatibility,
and the version number does not warn anyone.** Read **Changed — BREAKING** below, and
`release-notes/v1.15.1-20260826.md`, before upgrading any automation.

**The CLI now enforces its own argument contract.** A stray positional argument was
**ignored across the whole CLI** — and on `task remove` that silence deleted some of
the tasks you named and reported success. Every command declares its maximum positional
count, and one shared enforcement point refuses the excess with exit `2` before the
database is opened. An unresolved subcommand exits **127**. A failing top-level
invocation writes **zero bytes to stdout**, where an unknown command used to print 2091
bytes of help there.

**Free text is validated the same way everywhere.** Length cap, UTF-8 encoding, control
characters, trim, emptiness — one order, seven write paths, eight fields, by flag and on
standard input. Bytes that are not valid UTF-8 are refused rather than stored; a leading
or trailing vertical tab or form feed no longer slips past the control-character rule; a
whitespace-only value is refused and stored values are trimmed; and the caps count
**Unicode code points instead of bytes**, so 255 four-byte emoji — 1020 bytes — is now
accepted.

**The knowledge graph stops answering the wrong question.** A relationship read bound by
a reverse or undirected pattern returned the **wrong edge** when a node pair carried
edges in both directions; a write bound by such a pattern was silently discarded and
reported success. Both are refused with exit `6` before the store is opened. Graph reads
also take a shared advisory lock, because opening the store is not a read-only operation
on disk.

The database schema advances **two migrations, `1.12.0` → `1.14.0`**, applied
automatically and in order. They make each sprint's task order **total and dense** and
repair gaps already committed on every installation. Neither deletes a row, a column, or
a table. See **Notes** for the migration path and the one-way consequence for sprint
ordering.

**The release grew after the two sprints closed.** The Go floor moves from 1.26.6 to
**1.27.0** and the pinned linter to **`golangci-lint` v2.13.1**. The Go move is not a
version bump: `golang.org/x/text`'s `unicode/norm` picks its character data by build
constraint on the toolchain, so the board search now normalises against **Unicode
17.0.0**. The five shipped tables grew strictly additively and exactly **two** searches
stop matching, both named below. Raising the floor also exposed a latent correctness
defect that had made **Groadmap's NFC stop being NFC** for twelve code points; fixing it
is the most consequential change in the release.

### Changed — BREAKING

- **A stray positional argument is refused across the whole CLI.** Twenty paths were
  measured as changing from silently ignored (exit `0`) to refused (exit `2`), across
  the `task`, `sprint`, `audit`, `backlog`, `roadmap` and `stats` families and the six
  global forms. The line is `Error: invalid input: unexpected argument "X"`, with `X`
  echoed as supplied.

  | Invocation | On `1.15.0` | On `1.15.1` |
  |------------|-------------|-------------|
  | `rmp task remove 2 3` | Exit **0**; task `2` deleted, `3` discarded in silence | Exit **2**; **nothing deleted** |
  | `rmp roadmap create alpha beta` | Exit 0; `alpha` created, `beta` ignored | Exit **2**; **neither created** |
  | `rmp backlog show-next 5 10` | Exit 0; trailing token tolerated | Exit **2** |
  | `rmp version check`, `rmp --help sprint` | Exit 0 | Exit **2** |
  | `rmp task get 1 2` | Exit 0 | Exit **2** |

  Enforcement is reached **by construction** from each command's own declaration, in the
  only place in the binary that invokes a subcommand handler, so it covers every command
  that exists and every command that will be added. The refusal precedes the store:
  `rmp task remove -r <missing-roadmap> 3 4` exits `2`, not the `4` a missing roadmap
  gives. The comma-separated form is untouched — `rmp task remove 2,3` still removes
  both — and `SPEC/COMMANDS.md § Remove Task` always said the separator exists precisely
  so that a mistyped list loses no data. The contract was correct and simply unenforced.

  The `graph` family already refused a stray token on `1.15.0` and its line, hint
  included, is byte-identical. The other three families that had their own wording —
  `web`, `ai-help`, and the comment subcommands — keep theirs, exempted by a declaration
  field rather than by a name list inside the dispatcher.

- **An unresolved subcommand exits `127`, not `2`.** `rmp task bogus`, and the same for
  `sprint`, `backlog`, `audit`, `graph`, and `roadmap`. An unresolved **top-level**
  command already exited `127` and is unchanged. The binary moved to the contract, not
  the contract to the binary: two tables in `SPEC/ARCHITECTURE.md` and the
  machine-readable AI contract had published `127` for this case all along. The line
  changes with the exit code, because the classification sentinel that mapped the case
  to `2` went with it: `Error: invalid input: unknown task subcommand: bogus` becomes
  `Error: unknown task subcommand: bogus`. The top-level `Error: unknown command: bogus`
  is unchanged, and a bare family still exits `0` with its help on stdout. One
  carve-out stays at exit `2` and is documented in two places — an unrecognised scope
  selector on `--ai-help`, where the name selects a contract section rather than being
  dispatched. All five family help screens that lacked it now list `127`, as `roadmap`
  already did, and so do the six corresponding `DOCS/commands/*.md` pages.

- **A failing invocation writes nothing to stdout.** `rmp bogus` wrote **2091 bytes** of
  general help to stdout, prefixed by a second copy of the AI-agent hint, so the hint
  appeared once per channel in one run; it now writes **0 bytes** there and 2190 bytes
  to stderr, the growth being the family help now appended after the error. `rmp` and
  `rmp --help` are unchanged at 2090 bytes on stdout. The leak was confined to the
  unresolved top-level command; an unresolved subcommand already wrote nothing there.

  The invoked family's help now follows the error on **stderr**, which settled a
  contradiction inside the specification — `SPEC/COMMANDS.md` said the help is displayed
  after the error and `SPEC/HELP.md` said help is never auto-appended — in favour of
  `COMMANDS.md`. The scope is deliberately narrow: only a dispatch failure appends help.
  A missing parameter, an unknown flag, a bad enum value, a not-found resource, and a
  database error keep the error line and the hint alone.

- **Free text that is not valid UTF-8 is refused.** Eight fields — the four on `task`,
  the two on `sprint`, the comment body, and `completion_summary` — accepted and stored
  the bytes, which JSON then rendered as U+FFFD, so the output disagreed with the store.
  They now exit `6` with
  `Error: validation error: <field>: the value is not valid UTF-8`, on both the flag and
  the standard-input path.

  **Knowledge-graph property values are covered by the same rule, on all five `graph`
  subcommands**, reads included. There the consequence was worse: the engine replaces
  every invalid byte with U+FFFD before its grammar runs, so a write stored a value
  nobody supplied, and a read or a `DELETE` matched a literal that was never supplied and
  reported success having found or removed nothing. The control-character rule
  deliberately does **not** extend to graph reads, because it objects to what is stored
  and refusing a read that names one would make existing data unreadable rather than
  merely unwritable.

- **A leading or trailing VT or FF no longer evades the control-character rule.** Both
  are whitespace to `strings.TrimSpace`, which ran first, so an edge-positioned one was
  stripped before the check saw it and a body made only of a VT was reported as never
  having arrived. An interior VT or FF was already refused, with the identical message,
  so **only the edge positions change**. A 655-probe differential sweep against the
  previous binary returned 599 identical results, 56 changed, and **zero cases that went
  from refused to accepted**.

- **A whitespace-only value in a required free-text field is refused, and stored values
  are trimmed.**

  | Invocation | On `1.15.0` | On `1.15.1` |
  |------------|-------------|-------------|
  | `rmp task create -t "   " ...` | Exit **2**, `Error: required parameter missing: --title` | Exit **6**, `Error: validation error: title cannot be empty` |
  | `rmp sprint create -t "   " -d "   "` | Exit **0**; both stored verbatim | Exit **6** |
  | `rmp sprint create -t "  Padded Title  " ...` | Stored **with** the padding | Stored as `Padded Title` |

  The counter-intuitive fact that made this dangerous: `sprint create` was correct before
  the change **only because it did not trim at all**. The mandatory sequence is content
  rules on the raw value, then the trim, then the emptiness judgement on the trimmed
  value; adding the trim without that ordering would have reproduced the hole
  `task edit` already carried. The observable signature of the correct order is that a
  value made only of VT is refused as a **control character** and never as empty.

- **Reverse and undirected relationship patterns are refused in the graph family.** Two
  defects, one root, both upstream in GoGraph v0.11.0 and both reproduced against the
  engine directly with no Groadmap code in the path.

  On a node pair carrying `gateway-[:CALLS]->authstore` and
  `authstore-[:REPLIES_TO]->gateway`, `1.15.0` answered
  `MATCH (gateway)<-[e]-(b) RETURN type(e), e.weight` with exit `0` and `CALLS, 1` — the
  **forward** edge, where the correct answer is `REPLIES_TO, 2`; the undirected form
  returned two rows, both `CALLS, 1`. On the write side, an undirected
  `SET e.weight = 7` returned `{"ok": true}` at exit `0` having written only the
  outgoing edge, and a purely reverse `SET` wrote nothing while reporting the same
  success.

  Both now exit `6`, raised **before the store is opened**, and the web query bar answers
  HTTP `400` with the new kind `relationship_read_direction`. Correction was investigated
  first and is impossible: the consumer receives a bare scalar with no relationship
  identity, and a `WHERE` over the corrupted value drops the row inside the engine.

  What triggers the refusal is an **expression use** of the relationship variable, which
  is narrower than "any reverse pattern": `graph query` and `graph search` are refused;
  `graph update` and `graph delete` are refused when the variable is read or written; a
  plain `DELETE e` that never reads `e` still succeeds; and `graph create` never reaches
  the guard, its clause-class check refusing a `MATCH` query first. Detection runs over
  the engine's own parsed AST rather than the query text, so an arrow inside a string
  literal cannot trip it and each `UNION` branch is scanned in its own scope.

  **If you write Cypher against `rmp graph`, the undirected cross-reference idiom must be
  rewritten** as the union of two outgoing legs.

- **A schema-introspection query with irregular keyword spacing is refused, and its exit
  code moves from `1` to `6`.** `SHOW  INDEXES` with two spaces passed the guard rail,
  was admitted as an ordinary read, and died in the engine parser with a diagnostic
  listing every clause keyword except `SHOW` — reading as though `SHOW` were unsupported
  when the identical query with one space worked. It is now refused by the guard rail
  with the accepted spelling, rebuilt from the canonical uppercased keyword so no user
  byte reaches stderr. The web endpoint answers HTTP `400` with a kind of its own,
  `invalid_keyword_spacing`, rather than reusing `not_read_only`, which would publish a
  false classification: a `SHOW` is read-only whatever its spacing.

- **An over-long Cypher query is refused by Groadmap rather than by the engine.** The
  limit is unchanged at 1 048 576 bytes and now applies at **both** doors, `--query` and
  standard input. Exit `1` and
  `Error: database error: graph query failed: cypher: parse: ... query too large` become
  exit `6` and `Error: validation error: query exceeds maximum length of 1048576 bytes`,
  and the input is no longer buffered in full first. A `graph` subcommand invoked with no
  query and a terminal on standard input now exits `2` immediately instead of waiting
  forever for input that will never arrive.

- **`sprint update` no longer discards a flag supplied empty.** It treated the empty
  string as its flag-absent sentinel, so it could not tell a flag that was not supplied
  from one supplied empty.

  | Invocation | On `1.15.0` | On `1.15.1` |
  |------------|-------------|-------------|
  | `rmp sprint update 1 -t ""` | Exit **2**, "at least one of ... is required" — false, a flag *was* supplied | Exit **6**, `Error: validation error: title cannot be empty` |
  | `rmp sprint update 1 -t "" -d "text"` | Exit **0**; title silently discarded, description applied | Exit **6**; **nothing mutated** |

  Validation runs before the database is opened, so a rejected update mutates nothing by
  construction rather than by rollback. `sprint update` and `task edit` now agree on both
  exit code and wording for the identical input shape.

- **`sprint list` changes its result order and fills two fields.** The order moves from
  `created_at DESC` to `order_index` ascending — the planned execution order the field
  exists for — so a script reading the first element gets a different sprint. No order
  was previously published, so nothing documented breaks; the ascending order is now a
  published guarantee and is stated on both help surfaces. Separately, `task_count` was
  `0` and `tasks` was `null` for every sprint on every call; both are now populated,
  `task_count` being `len(tasks)` so the two cannot disagree, and an empty sprint
  yielding `[]` rather than `null`. `tasks` carries ids, not objects.

- **Dozens of error messages were rewritten.** If you match `rmp` stderr by string,
  assume every match needs re-checking; at least 35 distinct before/after pairs were
  measured by driving both binaries, and the true figure is higher. Four kinds of change:

  | Kind | On `1.15.0` | On `1.15.1` |
  |------|-------------|-------------|
  | A sentinel printed twice | `validation error: invalid task type: "NOPE": invalid task type` | `validation error: invalid task type: "NOPE"` |
  | A range rule spelled per call site | `validation error: invalid priority: must be 0-9 (got 99)` | `validation error: priority must be between 0 and 9, got 99` |
  | | `validation error: --max-tasks must be between 1 and 10000 (got 0)` | `validation error: max_tasks must be between 1 and 10000, got 0` |
  | | `validation error: --entity-id must be between 1 and 2147483647 (got 0)` | `validation error: entity_id must be between 1 and 2147483647, got 0` |
  | | `validation error: limit must be between 1 and 100` | `validation error: limit must be between 1 and 100, got 0` |
  | | `validation error: Position must be an integer between 0 and 2147483647` | `validation error: position must be an integer between 0 and 2147483647` |
  | | `validation error: invalid task ID: 0 (must be positive)` | `validation error: task_id must be between 1 and 2147483647, got 0` |
  | A field named two ways | `validation error: functional-requirements: control characters ...` | `validation error: functional_requirements: control characters ...` |
  | A class stated twice | `resource not found: from sprint: resource not found: sprint 999` | `resource not found: from sprint 999` |
  | | `Error: validation error: validation error: "CON": ...` (graph only) | `Error: validation error: "CON": ...` |

  A **seventeen-site** sweep found the doubled sentinel, not the one site reported. The
  entity-id rule keeps its deliberate, published exit-code split: the eight comment
  subcommands classify an out-of-range positional id as exit `2` misuse, every other
  surface as exit `6`; the class became a parameter and the wording did not. The
  date-filter refusal now names the flag and both accepted forms. And a value that breaks
  two rules at once resolves differently: a 300-character title carrying a BEL reported
  `title: control characters are not allowed` and now reports
  `field exceeds maximum size: title exceeds maximum length of 255 characters`.

- **Smaller observable changes.** A no-op `sprint move-to`, `top` or `bottom` now writes
  its audit entry, as the specification always required and both siblings already did, so
  `audit list` counts change. Database failures from the comment subcommands now carry
  the `database error:` sentinel the specification publishes in six rows. The retry
  policy runs six attempts rather than five, so `failed after 5 attempts` becomes
  `failed after 6 attempts` and the worst-case wait moves from about 1500 ms to 2500 ms.
  A graph **read** can now wait under that backoff and fail with exit `1` and
  `graph store is busy` while a writer holds the lock. Under `AI_AGENT=1` a suppressed
  AI-agent hint no longer leaves its separator behind, each suppressed path losing exactly
  one byte. `rmp version` is a documented invocation form and all six global forms take
  arity `0`. And `task next` no longer applies a priority tiebreaker that
  `SPEC/COMMANDS.md` already said does not order that listing.

- **The board search reads Unicode 17.0.0, and exactly two searches stop matching.**
  The Go floor moves to **1.27.0**, and inside `golang.org/x/text` v0.41.0
  `unicode/norm` selects its character data with a build constraint on the toolchain
  (`tables15.0.0.go` under `!go1.27`, `tables17.0.0.go` under `go1.27`). The module
  version did not move and no line of `go.mod` names a Unicode version, so the toolchain
  that runs the build decides; `SPEC/BUILD.md § Unicode Data Rules`, Rule 5 requires that
  to be treated as a change to the board search rather than as a toolchain bump.

  The five shipped tables changed **additively** — zero existing values changed, nothing
  removed: `FOLD_TABLE` 1433 → 1488 code points (+55), `DECOMP_TABLE` 2061 → 2081 entries
  (+20), `CCC_TABLE` 922 → 968 code points (+46), `COMPOSE_TABLE` 941 → 961 entries (+20),
  `SPACE_TABLE` unchanged. Eight of the twenty new composites come from the new character
  data; the other twelve were always in it and were being discarded by the NFC defect
  fixed below. Everything added belongs to a script Unicode 16.0 or 17.0 introduced —
  Garay, Todhri, Tulu-Tigalari, Gurung Khema, Kirat Rai, Ol Onal, Beria Erfe and Tai Yo —
  plus eight Latin and Cyrillic letters that gained a case fold. **No term in ASCII,
  Latin-1, Greek, or any script the board already searched changes result.**

  **Two searches do stop matching**, and both are Todhri titles that now compose to a
  single code point: `U+105D2 U+0307` becomes `U+105C9` and `U+105DA U+0307` becomes
  `U+105E4`. Because the search is substring containment over the normalised text, a term
  consisting of the bare combining mark `U+0307` no longer occurs in such a title.
  `U+0307` is the one second element among the twenty that already existed under Unicode
  15.0.0 and that a `1.15.0` user could therefore have typed. Stored bytes are untouched:
  normalisation is for comparison only.

### Changed — widenings

Neither of these can break a caller; both change what the binary accepts.

- **Length caps count Unicode code points, not bytes.** All eight capped fields counted
  `len()` in Go while `SPEC/MODELS.md` said "255 characters" and the SQLite `CHECK`
  counted characters in TEXT semantics: two of the three authorities already agreed and
  the Go layer was the dissenter. 255 accented Latin characters (510 bytes) and 255
  four-byte emoji (1020 bytes) are now accepted; 256 code points is still refused. The
  message needed no rewording — it always read
  `exceeds maximum length of N characters` and has simply become true — and no schema
  change was required. Graphemes are deliberately not the unit and no normalisation is
  introduced.
- **The audit date filters accept the date-only form** that `SPEC/COMMANDS.md`, the AI
  contract and the README all published while the binary exited `6`. Both `audit`
  subcommands now accept the date-only and full RFC 3339 forms through the same entry
  point `task list` uses. **A bare date means the first instant of its day in UTC**, so
  `--until` excludes the day it names: measured against 19 entries all timestamped
  `2026-08-26T07:3x`, `--until 2026-08-26` returns 0 rows and `--until 2026-08-27`
  returns all 19. That reading is load-bearing and is now specified. The shared
  `ParseISO8601` was deliberately **not** widened: its thirteen remaining callers parse
  stored timestamps the code itself wrote.

### Changed — toolchain and dependencies

- **The required Go version moves from 1.26.6 to 1.27.0**, and
  `SPEC/BUILD.md § Minimum Go Version` was restructured to say why. Three constraints now
  bear on the floor and only the third sets it: GoGraph contributes a minor floor of 1.26;
  the four reachable standard-library advisories are fixed on the 1.26 and 1.27 lines
  alike, so neither reaches past 1.26; and the third reason is a decision rather than a
  consequence — the project builds on the current Go release line, and moving onto it is
  also what makes the board search read Unicode 17.0.0. One `MUST` was disambiguated in
  passing: an advisory raises the floor to the earliest **stable** release carrying the
  fix, since the section otherwise contradicted itself by naming a release candidate.

- **`modernc.org/sqlite` moves from v1.56.0 to v1.57.0, and its coupling holds without
  moving.** v1.57.0 requires exactly the `modernc.org/libc` v1.74.4 and
  `modernc.org/memory` v1.11.0 that v1.56.0 required; the two `go.mod` files hash
  identically, which proves the require blocks are byte-for-byte equal rather than merely
  compatible. No gate can detect a mismatch here, which is why it was checked by hand.
  GoGraph v0.11.0, `golang.org/x/sys` v0.47.0 and `golang.org/x/text` v0.41.0 were checked
  and are already at their latest.

- **The pinned linter moves from `golangci-lint` v2.12.2 to v2.13.1.** The version is
  named in four places and all four move together: `SPEC/BUILD.md`, the
  `golangci-lint-action` invocation in `.github/workflows/ci.yml` and in
  `.github/workflows/release.yml`, and the install comment in the `Makefile`. The new
  linter was run against the tree **before** the pin was touched and reports **0 issues**,
  so nothing is suppressed and nothing new is accommodated.

  It also changes the shape of a hazard the `v1.15.0` notes recorded as a Known Issue: on
  a machine where a snap-installed `golangci-lint` precedes `~/go/bin` on `PATH`,
  `make lint` runs the snap's build rather than the pinned one **and still exits 0**. That
  snap is v2.13.1, so the two version numbers now agree — which removes the discrepancy
  that exposed the shadow while leaving the shadow itself. `SPEC/BUILD.md § Linter`
  previously said `--version` "confirms which binary is on `PATH`", which was already
  false; it now requires `which -a golangci-lint` first, because `--version` answers
  truthfully about whichever binary `PATH` resolves first. The release checklist item that
  repeated the same false claim moved with it.

- **`govulncheck` moves from v1.3.0 to v1.7.0.** It is deliberately not pinned —
  `SPEC/BUILD.md` requires `@latest` so the check reflects the vulnerability database as it
  stands at release time — so this is a toolchain refresh rather than a specification
  change. It reports no vulnerabilities. `gosec` was checked and is already at its pinned
  v2.28.0.

- **Five GitHub Actions move, three of them across a major version:**
  `actions/checkout` v6.0.2 → **v7.0.1**, `actions/setup-go` v6.4.0 → **v7.0.0**,
  `golangci/golangci-lint-action` v9.2.1 → **v9.3.0**, `codecov/codecov-action` v6.0.1 →
  **v7.0.0**, and `softprops/action-gh-release` v3.0.0 → **v3.0.2**. The three majors were
  read before they were taken: `checkout` v7 blocks fork checkouts on
  `pull_request_target` and `workflow_run`, and this project uses neither trigger;
  `setup-go` v7 and `codecov` v7 are an ESM migration and a signing-key change, with no
  movement in the interface either workflow uses.

### Added

- **Two schema migrations, `1.12.0` → `1.14.0`.** `1.12.0` → `1.13.0` makes each
  sprint's task order **total**, renumbering positions to a dense `0..N-1` run and
  replacing `idx_sprint_tasks_order` with its `UNIQUE` form under the same name.
  `1.13.0` → `1.14.0` makes the order **dense**, repairing gaps already committed, and
  drops the unique index for the duration of the repair. Neither adds a column, rebuilds
  a table, or deletes a row. Both are idempotent and both fail closed.
- **The full audit operation catalogue on both help surfaces and in the AI contract.**
  Every one of the 43 operations is published with the entity type it is written against
  and a `legacy` flag marking the four retained for reading historical rows only. The
  classification is **declared and never inferred from the name**: prefix and entity type
  agree on all 39 operations written today, but labelling a group by prefix turns a
  presentation grouping into a factual claim that becomes wrong the day a `TASK_*`
  operation is written against a sprint. `legacy` is a pointer to a boolean so that it
  publishes `false` and omits absent. The six mutating subcommands name the operations
  each writes. Additive: no existing key changed.
- **`commit_hash` and `related_entity_id` on the read-only web audit log page**, so the
  interface no longer shows less than the log holds. The presentation is **bound** to the
  task detail modal's rather than reimplemented: a test extracts the relevant function
  body from the served JavaScript and fails if the placeholder or either class set
  diverges, in both directions. The hash renders verbatim; abbreviation is the
  stylesheet's and never the renderer's.
- **Five new Go packages**, taking the module from 9 to 14: `internal/backoff` (the single
  retry loop), `internal/graphlock` (the graph store's advisory lock), `internal/graphkeys`
  (the executable form of the key-uniqueness audit), `internal/terminal` (the one `ioctl`
  that answers whether a stream is a terminal), and `internal/unicodenorm` (the NFC rule).
- **Eleven new end-to-end modules**, taking the registered suite from 51 to 62:
  `test_53_e2e_harness_binary_staleness`, `test_54_audit_enrichment_e2e`,
  `test_55_error_string_parity`, `test_56_graph_read_direction`, `test_57_positional_arity`,
  `test_58_ai_contract_error_parity`, `test_59_graph_property_value_content`,
  `test_60_docs_readme_contract_completeness`, `test_61_family_help_dispatch_exit_code`,
  `test_62_graph_stray_positional_order`, and `test_63_roadmap_name_refusal_parity`.
- **`golang.org/x/text` v0.41.0** as the fourth direct module dependency, pinned to an
  exact version, used only for canonical decomposition and canonical ordering.
- **Three tests for `internal/unicodenorm`, which shipped `1.15.0` with none.**
  `TestIsCompositionExcluded_IsFullCompositionExclusion` holds the exclusion predicate to
  `Full_Composition_Exclusion` over the whole of Unicode **in both directions**, because a
  false positive drops a composite Unicode composes, a false negative admits one it
  excludes, and a single total would let the two cancel.
  `TestNFC_AgreesWithTheModuleOnEverySingleCodePoint` requires the package's NFC to equal
  `golang.org/x/text/unicode/norm`'s over all 1 112 064 single code points — the direct
  assertion that Groadmap's NFC is NFC, and stronger than counting exclusions.
  `TestNFC_ComposesTheQuickCheckMaybeCodePoints` is the named regression for the twelve,
  written as a statement about NFC's **output** so that it keeps testing what matters
  however the predicate is later spelled. The reference is the Unicode Character Database
  transcribed into the test, neither derived nor fetched: UAX #15 states that two of the
  property's four sources cannot be computed from the decomposition mappings, the module
  cannot supply the other two because `Properties.Decomposition` returns the full
  recursive decomposition, asking the module would make the test measure itself, and a
  network fetch would follow a moved property in silence.

### Fixed

- **Groadmap's Normalization Form C had stopped being Normalization Form C, and raising
  the Go floor is what exposed it.** `internal/unicodenorm.IsCompositionExcluded` read
  `norm.NFC.QuickSpanString(s) != len(s)`, which `SPEC/BUILD.md` described as the
  `NFC_QC=No` lookup. It is not: it answers `NFC_QC != Yes`, which is `No` **or**
  `Maybe`, and `NFC_QC=Maybe` is carried by every code point that can be the second
  element of a primary composite — precisely the code points that are *not* excluded from
  composition. Under Unicode 15.0.0 the two questions had one answer, because no code
  point then carried both a canonical decomposition and `NFC_QC=Maybe`, so the confusion
  was invisible. Unicode 16.0.0 introduced twelve that do — `U+113C5`, `U+113C7`,
  `U+113C8`, `U+16121` through `U+16128`, and `U+16D68` — and for those the package
  decomposed and never recomposed.

  **The predicate was wrong on 132 code points, not twelve**; the other 120 are combining
  marks that `BuildComposition` filters downstream, so they never reached the table.
  Twelve was the symptom and 132 was the defect. It now reads
  `!norm.NFC.IsNormalString(string(r))`, which is exact set equality with
  `Full_Composition_Exclusion` as the Unicode Character Database publishes it, in **both**
  Unicode versions, and which returns a property of its argument rather than a transformed
  string. Two figures `SPEC/WEB.md` publishes about the rule — **1117** code points
  changed and **0** disagreements with the reference module — were false under the
  defective predicate and are true again, and they now survive a change of Unicode version
  instead of being pinned to one. `SPEC/BUILD.md § Unicode Data Rules`, Rule 3 is rewritten
  to name `IsNormalString`, to forbid `QuickSpanString` as that lookup, and to record the
  twelve code points as the evidence.

- **The end-to-end harness ran against any binary it found**, with no staleness check
  against the source, and two of its four candidate paths were under the current working
  directory — so a run from the wrong directory drove a foreign binary and nothing said
  so. **A green run was not evidence.** The harness now restricts candidates to the
  repository root, compares the binary's mtime against the newest file compiled into it
  (including the directories pulled in by `//go:embed`, which closed a blind spot on the
  web assets), and rebuilds or refuses with the compiler's own error.
- **A test class added to a registered module was silently skipped.** Three modules named
  their suite classes in a fixed tuple. The dangerous part was not the tuple but the
  comment above it, which promised the opposite of what the code did. The runner now
  fails when a registered module defines a suite class it never references; 41 of the
  registered modules are non-exempt and genuinely covered.
- **Five tests had never executed on any run the suite has ever made.**
  `tests/test_49_install_platform_guards.py` had no runner and no main block, so running
  it the way the suite runs it defined the classes, executed nothing, and exited `0`. The
  suite counted it as passed every time.
- **Sprint task positions were neither unique nor dense.** `position` is now `UNIQUE`
  within a sprint, enforced by the schema, and every member holds exactly one of
  `0..N-1`. A plain unique index **breaks three commands** — `reorder`, `swap` and
  `move-to` all assigned sequentially over values still occupied — so they now park into
  a disjoint negative range before assigning, and `MoveTaskToPosition` stopped shifting
  ranges altogether. The four write paths that opened a gap are all removals and now
  compact in the same transaction, and the obligation follows the row rather than the
  command, since three of the four repair a sprint the caller never names.

  The gap was never cosmetic: `sprint move-to`, `top` and `bottom` compare the moved
  task's **stored** position against the **target rank**, so over a sparse run a real
  move was read as no move at all and still reported as a success.

  A live TOCTOU was found and closed in the same cycle: `ReorderSprintTasks` checked list
  completeness in a read **outside** its write transaction. Reproduced under a concurrent
  add, not hypothesised.
- **`sprint add-tasks` re-parents a task that already belongs to another sprint**, and
  `SPEC/COMMANDS.md` now says so. Two specification files contradicted each other and the
  owner ratified what ships, so no behaviour changed.
- **The published validation order for sprint task assignment was the reverse of what the
  binary applies**, and the exit code is contract, so a caller branching on `4` versus `2`
  was branching on which document it had read. Established by measurement: eighteen
  sibling invocations report the lexical fault and suppress the existence one, 18 of 18,
  with no counter-example in the CLI. Correcting the code was declined — it would change a
  shipped exit code. The reported pair was a lower bound; the whole list, now eleven
  steps, was corrected.
- **`audit list` validated its enums a second time, in different words**, leaving the
  model parsers with no caller at all. `invalid operation` was published **nowhere**,
  which is exactly why its divergence survived while its sibling's did not: an unpublished
  string is invisible to the only gate that catches this class of drift.
- **The bounded backoff slept four times where the specification, and the code's own
  comment, promised five.** Four sites stated the policy and a fifth was found in the web
  layer, correct then and due to go stale. `internal/backoff` owns the **loop**, not the
  constants: sharing constants would not have caught this defect, because the constants
  agreed all along and the loop bodies did not. Statements of these numbers in production
  Go drop from four to one, and a structural gate holds that only `internal/backoff` may
  block on a duration in production code.
- **The board search missed a task whose title is stored in a different Unicode
  normalisation form.** A term and a task's searchable text are both normalised to NFC
  before folding, for comparison only — the bytes `rmp` stores and renders are untouched.
  NFC and not NFD, because the search performs substring containment; two passes and not
  one, because one pass leaves the result outside NFC on 70 of 1 440 384 sequences;
  normalisation before the fold, because the two orders differ on 74 of them. The
  behaviour delta is exactly 1117 of 1 112 064 code points, none of them ASCII. That
  sequence count is sized by the Unicode version and moved with it: it is the product of
  1488 folding code points and 968 non-starters, where `1.15.0` had 1433 against 922 for
  1 321 226, and the old value was reproduced exactly before the new one was computed.
- **Roughly thirty published statements that execution refuted.** All 128 error strings
  `SPEC/COMMANDS.md` publishes were driven against the binary and compared character for
  character, and every one of the 234 rows carrying both a string and an exit code had its
  exit code driven too: nine rows were wrong and are fixed. The whole `Example.Stderr`
  surface of the AI contract — 68 strings — is now driven against the compiled binary;
  eight were stale, two of them publishing a **longer** line than the binary. The
  `Error Code Mapping` table was removed from `SPEC/ARCHITECTURE.md`, all nineteen
  symbolic identifiers it published existing nowhere in the Go source. `SPEC/BUILD.md`
  counted two direct dependencies where `go.mod` carries four, which is why
  `golang.org/x/sys` was subject to no pinning rule and no release-gate check. Six README
  filter examples published a comma-separated value the binary rejects. Six
  `DOCS/commands/*.md` pages omitted exit code `127` and one omitted `2`. Three
  cross-references named a heading that occurs twice in `SPEC/DATABASE.md`.
  `SPEC/ARCHITECTURE.md`'s `SPEC/` tree omitted `GRAPH.md`.

### Security

- **`install.sh` verifies the archive against its published SHA-256 before extracting.**
  The mitigation already existed and was already published by the release pipeline; it was
  simply never used. Two judgements were made rather than defaulted: the script **aborts**
  rather than warning when no hashing tool exists, because the documented invocation is
  `curl` piped into `bash` and whoever benefits from a control that fails open is exactly
  whoever replaced the archive; and there is **no opt-out flag**. `SPEC/DEPLOY.md` states
  what the check does **not** protect against, which was a requirement rather than a
  courtesy.
- **`install.sh` no longer stages in a predictable temporary directory.** Every download
  lands in a directory created by `mktemp -d`, mode `0700`, verified after creation and
  failing closed. The previous `mkdir -p /tmp/rmp_install_$$` succeeds on an existing
  directory, so a local user could pre-create all 32768 PIDs and swap the archive between
  the verification and the extraction — CWE-367 and CWE-377, defeating the checksum gate
  that had just been added. The non-obvious check: the parent is refused when
  world-writable **without** the sticky bit, because there a local user can rename the
  `0700` directory away after creation.
- **Reading the knowledge graph no longer mutates its on-disk store.** Graph reads take a
  **shared** advisory lock across the store open alone, because GoGraph's recovery removes
  a stale staging directory and can promote a backup snapshot — both repairing the very
  directory a concurrent writer publishes into. Measured with a writer holding for four
  seconds and a marker planted in the staging directory: before, the CLI read returned in
  15 ms and the HTTP `GET` in 13 ms and **both destroyed the marker**; after, both wait
  2512 ms and refuse, and the marker survives.
- **`columnExists` no longer interpolates an unguarded table name into SQL.** The safety
  was a property of the call sites, not of the function, and the `#nosec` that documented
  it is the same annotation that would have kept the scanner silent about a future caller
  passing a variable: a suppression is a permanent blindfold, and it does not expire when
  its reason does. The empty string is a correctness argument independent of any attacker:
  `pragma_table_info('')` is valid SQL returning zero rows, so an unguarded empty name
  reports every column absent and the caller then runs an `ALTER TABLE` at a table nobody
  named.
- **The `.gosec.yaml` register of accepted findings is gated, not merely refreshed.** The
  proof that the gate was the point came from the repository's own history: `v1.15.0`
  brought the register up to date and added no check, and within the day five suppression
  sites moved without it. The gate parses with `go/ast`, because the rule that a `#nosec`
  counts only at the head of a comment group is not expressible in `grep`, and because
  `grep` is blind to the `//gosec:disable` syntax.
- **Agent worktrees are gitignored.** The `security` target already excluded
  `.claude/worktrees` from the scanner while git was never told to ignore it, leaving a
  full second checkout one `git add -A` away from the repository.

### Performance

- **The web sprints page no longer reads any sprint's member tasks.** It paid a full
  member-task read per sprint to produce one integer. The new `sprintsSource` interface
  carries `ListSprints` alone, so **the N+1 is not expressible on this path** rather than
  merely absent from it. Member-task reads go from one per sprint to zero at 0, 1, 3, 5
  and 12 sprints, and median page time over 200 sprints went from **38.5 ms, linear in
  sprint count, to 10.9 ms, flat**. The rendered page is byte-identical before and after.
- **`sprint list` resolves the whole listing in one grouped read.** Measured at the driver
  boundary: 2 statements for 1, 2, 3, 4, 5 and 50 sprints alike, against 2+N for the
  per-sprint alternative on the same instrument.

### Internal

- **The tool-exclusion gate stopped reporting its own precondition as a defect.**
  `TestPathsExcludedFromAToolAreIgnoredOrDeliberatelyTracked` pairs every path a tool is
  configured to skip against a `.gitignore` rule, and it counted an exclusion as checked
  only when the path was **present on disk**. Every one of them is absent from a clean
  checkout, so the non-vacuity floor fired and the suite failed in CI while passing on a
  working machine, where an earlier test had left `.claude/worktrees` behind. It fired on
  the first build of this release. An exclusion now counts as checked when the tree can
  decide it — the path is present, **or** git already carries a rule naming it — which is
  true in a fresh clone and leaves untouched the four exclusions that are golangci-lint's
  inherited defaults, naming directories this project does not have and should not be
  asked to ignore. Verified in a fresh clone, and both failure directions were reproduced:
  dropping the `.gitignore` rule with the directory present still names the real defect,
  and dropping both still fires the floor.

- **All fifteen unreached exports of `internal/db` were retired** and the allow-list
  emptied: two promoted onto the command layer's transaction, thirteen deleted. Three of
  the thirteen had already drifted from the shipped path with nothing reporting it — one
  wrote no audit entry and left `completion_summary` behind on a reopening, one reproduced
  a data-corruption defect the shipped path had already fixed, and one wrote a governed
  field underneath every free-text rule. Observable behaviour was proved unchanged by
  comparing 27 command invocations byte for byte — exit codes, stdout, stderr and the
  resulting databases row by row — against a binary built from the previous commit.
- **Eleven error-wrapping sites moved from `%s`/`%v` to `%w`**, so the chain carries both
  the classification sentinel and the specific one. Seventeen residual `%v` sites are named
  and left, because none discards a project-owned sentinel. Proved behaviour-neutral by
  capturing thirteen refusals as exit code plus SHA-256 of stderr before and after: all
  thirteen byte-identical.
- **`TaskUpdate.Validate` had no production caller** and eight assertions were pinned to
  it. The verdict — dead residue rather than missing wiring — was established from git in
  three links before anything was removed, and every deleted assertion was checked against
  live coverage before it went.
- **Structural and specification-parsing gates** were added throughout, each deriving its
  expectation rather than restating it, and each proved non-vacuous by reintroducing the
  defect: the cross-reference resolver (978 references over 683 headings in 15 documents,
  0 unresolved, 0 ambiguous); the example-invocation validator (409 invocations over 24
  files, all 59 subcommands reached); the `SPEC/` directory-listing parser; the
  SCREAMING_SNAKE symbol gate; the positional-arity parity gate; the object-key parity
  gates, which reflect over each struct's JSON tags so the expected set cannot itself go
  stale; the engine-constructor gate; the `.gosec.yaml` register gate; the `.gitignore`
  gate; the backoff singleton gate; and the range-rule caller register.

### Notes

- **On the Semantic Versioning classification.** `SPEC/VERSION.md` defines `PATCH` as
  "Bug fixes, backward compatible", and this release is not backward compatible. Under a
  strict reading of Semantic Versioning 2.0.0 the changes above are `MAJOR` changes. The
  project publishes them as `1.15.1` by the owner's explicit decision, taken after the
  objection was raised and answered, on the ground that every one is the correction of a
  divergence from a contract that was already published, that the surface is the
  roadmap-authoring CLI rather than a linked library API, and that every incompatibility
  fails loudly and immediately rather than silently altering a result — in several cases
  the *old* behaviour being the silent one. **This does not soften the incompatibility.**
  Treat the release as breaking if you drive `rmp` from automation.

  The two commits that landed after the version was set do not change that reasoning. The
  NFC fix is the correction of a divergence in its purest form: the specification said the
  package read `Full_Composition_Exclusion` and it did not. The Unicode data move is the
  one addition that is *not* a correction — it is a deliberate adoption of the current Go
  release line — and it is published as a breaking change for that reason. Neither turns a
  previously successful invocation into a failing one, so the count of changes that do is
  unchanged.

- **The two migrations are forward-only, and neither deletes anything.** They run
  automatically and in order on the first command against an existing roadmap. Both rank
  each sprint's rows by `position` ascending with `task_id` ascending as the tie-breaker,
  so **the values change and the sequence never does**: an unambiguous planned order is
  preserved exactly, and an ambiguous one — two members sharing a position — is settled
  deterministically. Both run the repair with no unique index in force, which was measured
  rather than assumed: against the pinned driver, a sprint holding positions `0`, `2` and
  `5` whose rows sat in reverse physical order failed with
  `UNIQUE constraint failed: sprint_tasks.sprint_id, sprint_tasks.position` when the index
  was left in place. Recreating the index is what makes each migration fail closed: if a
  repair ever left two members sharing a position, the statement fails and the whole
  transaction rolls back.

- **Do not run a `1.15.0` binary against a migrated roadmap.** Once a roadmap reaches
  schema `1.14.0` its ordering index is `UNIQUE`, and a `1.15.0` binary's
  `sprint reorder`, `sprint move-to` and `sprint swap` assign positions sequentially over
  values still occupied, because the parking step arrived in this release. Measured on
  both binaries against the same migrated database: exit **1** with
  `Error: updating position for task 4: constraint failed: UNIQUE constraint failed: sprint_tasks.sprint_id, sprint_tasks.position (2067)`.
  Reads are unaffected — no column was added or removed — so it is the three ordering
  commands that break. Replace the binary on `PATH` first.

- **Build this release with Go 1.27.0 or later; an older toolchain is a second downgrade
  risk.** `go.mod` declares `go 1.27.0`, so under the default `GOTOOLCHAIN=auto` there is
  nothing to install by hand and a `GOTOOLCHAIN` pinned lower fails instead of building:
  `go: go.mod requires go >= 1.27.0 (running go 1.26.6; GOTOOLCHAIN=go1.26.6)`. The
  refusal is the point. The Unicode version the board search reads is a property of the
  toolchain that ran the build and of nothing else — no line of `go.mod` pins it, and the
  `go` directive is a floor, not a ceiling — so a build made on Go 1.26.x reads Unicode
  15.0.0 while the JavaScript tables this release ships were generated from Unicode
  17.0.0. The two would disagree on 55 folds, 20 decompositions, 46 combining classes and
  20 composites, and the guard test that holds the client's copy of the rule equal to the
  server's fails for exactly that reason. The floor was raised to 1.27.0 to make that
  combination unreachable rather than merely inadvisable.

- **The installer is now hard-fail on integrity.** Every archive must have its
  `<archive>.sha256` published beside it, which the release workflow does, and the
  installing host must have `sha256sum`, `shasum`, or `openssl`, and `mktemp`. Missing any
  of them, the script exits `1` before requesting a single release asset, with a message
  naming the tool. There is no opt-out flag and none will be added.

- **No JSON key changed, and no default moved.** Verified by key-set diff against the
  `1.15.0` binary across the task, sprint, comment, audit-entry, `sprint show`,
  `sprint stats`, `stats`, and `roadmap list` objects, and by running all 52 happy-path
  command invocations on both binaries: identical exit codes throughout.

- **The pre-release vulnerability check was run and is clean.** `govulncheck ./...`
  reports `No vulnerabilities found` at exit `0` against the exact tree being released.
  Nothing is reported, called or otherwise, so nothing needed recording or deciding.

- **Known issues were rebuilt from scratch for this release** and are listed in
  `release-notes/v1.15.1-20260826.md`. Items earlier releases recorded were re-verified by
  execution rather than copied forward: two are fixed by this release and have been
  dropped, one is confirmed still live by reproducing it, one is reframed as the
  environment hazard it really is, and six are new.

- See `SPEC/COMMANDS.md § Positional Arguments`, `§ Positional Arity by Command`,
  `§ Published Error Strings Are Exact`, `§ Published Field Names in Validation Messages`
  and `§ Entity Identifier Range`; `SPEC/GRAPH.md § Relationship Read Direction`,
  `§ Node Key Uniqueness`, `§ Engine Constructor by Path` and `§ Concurrency and
  Recovery`; `SPEC/DATABASE.md § Position Uniqueness Within a Sprint`, `§ Position Density
  Within a Sprint` and `§ Introducing a Uniqueness Constraint over Existing Rows`;
  `SPEC/VERSION.md § Migration 1.12.0 → 1.13.0` and `§ Migration 1.13.0 → 1.14.0`;
  `SPEC/DEPLOY.md § Checksum Verification` and `§ Staging Directory`; and
  `SPEC/BUILD.md § Minimum Go Version`, `§ External Dependencies`, `§ Unicode Data Rules`
  (Rules 3, 5 and 6), `§ SQLite Driver Rules` and `§ Linter`; and
  `SPEC/WEB.md § Roadmap Tasks Page`.

## [1.15.0] - 2026-08-21

The release in which a task stops being a status and starts being a record. Three
sprints land together. Groadmap gains **comments** — a typed, timestamped log
attached to a task or a sprint, so that work can answer, months later and to
someone who was not there, what was tried, what was found, and why it went the way
it did. It gains **commit tracking**: entering `DOING` and reaching `COMPLETED` now
require the git commit that brackets the work, so a task points at the code history
that produced it. Its **audit log stops being generic**: `TASK_STATUS_CHANGE`
gives way to five destination-named operations, `TASK_UPDATE` and `SPRINT_UPDATE`
give way to one entry per changed field, relational operations name **both**
entities instead of one, and every entry can carry the commit that bracketed it.
The operation catalogue grows from 23 to **43**. The read-only **web interface** is
rebuilt around how work is actually read: the roadmap tasks page becomes a Kanban
board with header search and three filters, the sprint page's member-task table
becomes a three-column board that cannot disagree with its own summary line, and
the server's absorbed errors — previously discarded — are now written to the
console through `log/slog`.

Two things are **removed or made mandatory** and will break callers. The task
`specialists` field is gone entirely, taking `task assign` and `task unassign` with
it. And `task stat <ids> DOING` and `task stat <ids> COMPLETED` now **refuse to run**
without `--commit-open` and `--commit-close` respectively. Both are described in
full in the two BREAKING sections below; read them before upgrading.

Under a strict reading of Semantic Versioning 2.0.0, the two backward-incompatible
changes above are `MAJOR` changes: existing invocations that succeeded on `1.14.0`
now fail on `1.15.0`. The project has deliberately chosen to publish them as
**`1.15.0`**, on the ground that the affected surface is the roadmap-authoring CLI
rather than a consumed library API, and that both failures are loud, immediate, and
exit non-zero rather than silently changing a result. That choice does not soften
the incompatibility, and the two sections below state plainly what stops working.

The database schema advances **four migrations in one release, `1.8.0` → `1.12.0`**,
applied automatically and in order on the first command run against an existing
roadmap. See **Notes** for the migration path and what is not reversible.

### Removed — BREAKING

- **The task `specialists` field is gone, end to end.** The field recorded which
  specialists a task was assigned to. It is removed from the model, from storage,
  from the command surface, from the web interface, and from the audit catalogue.
  Nothing replaces it.

  **What stops working:**

  | Invocation | Result on `1.15.0` |
  |------------|--------------------|
  | `rmp task assign <ids> <specialists>` | Exit **2** — unknown subcommand |
  | `rmp task unassign <ids> <specialists>` | Exit **2** — unknown subcommand |
  | `rmp task create ... -sp/--specialists <v>` | Exit **2** — unknown flag |
  | `rmp task edit <id> -sp/--specialists <v>` | Exit **2** — unknown flag |
  | `rmp task list -sp/--specialists <v>` | Exit **2** — unknown flag |

  **What changes in output.** The `Task` JSON object no longer carries a
  `specialists` key, on any command that returns a task (`list`, `get`, `next`,
  `subtasks`, `blockers`, `blocking`) and on the web interface's task detail modal.
  A consumer that reads `task["specialists"]` must stop doing so; a consumer that
  reads it defensively sees the key simply absent.

  **What is deleted, and is not recoverable.** Migration `1.9.0 → 1.10.0` drops the
  `tasks.specialists` column. The stored values go with it and cannot be recovered
  from the database afterwards. A caller who needs them must export them **before**
  running a `1.15.0` binary against the roadmap; see **Notes**.

  **The audit catalogue loses two operations.** `TASK_ASSIGN` and `TASK_UNASSIGN`
  are removed from `ValidAuditOperations` and are no longer accepted by
  `rmp audit list --operation`. Historical rows carrying those values are **not**
  deleted — the migration touches no audit row — but they can no longer be selected
  by operation.

### Changed — BREAKING

- **A task can no longer start or finish without recording where in the code
  history it did so.** `rmp task stat <ids> DOING` now requires `--commit-open`
  (short `-co`) and `rmp task stat <ids> COMPLETED` now requires `--commit-close`
  (short `-cc`). Both invocations previously succeeded with no flag at all; both
  now **exit 6** and change nothing.

  ```bash
  # 1.14.0 — succeeded
  rmp task stat -r myproject 42 DOING
  rmp task stat -r myproject 42 COMPLETED --summary "Shipped"

  # 1.15.0 — the same invocations exit 6 and change nothing
  # Error: --commit-open is required when transitioning to DOING
  # Error: --commit-close is required when transitioning to COMPLETED

  # 1.15.0 — what to write instead
  rmp task stat -r myproject 42 DOING --commit-open $(git rev-parse HEAD)
  rmp task stat -r myproject 42 COMPLETED --commit-close $(git rev-parse HEAD) --summary "Shipped"
  ```

  **Every route into those two states is affected**, including the re-entry into
  `DOING` from `TESTING`. On a re-entry the supplied hash **replaces** the stored
  one; no history of earlier values is kept.

  **Each flag is rejected on any other target state** (exit 6), mirroring the rule
  that already governs `--summary`. `--commit-open` on a target other than `DOING`
  and `--commit-close` on a target other than `COMPLETED` are refused.

  **One hash applies to the whole batch.** Every task named in a comma-separated
  `<task-ids>` receives the same value, exactly as every task receives the same
  `--summary`. A caller needing different hashes issues separate commands.

  **Validation runs before anything is resolved or written.** The commit flags are
  checked at step 4 of the `stat` validation order — before ID resolution and before
  any mutation — so a batch in which any check fails leaves every task in the batch
  untouched.

  **Format, and what Groadmap does not do.** A commit hash is 7 to 64 hexadecimal
  characters, stored lowercase, and enforced by a `CHECK` constraint as well as by
  the application. Groadmap **derives nothing**: it invokes no git command, reads no
  working directory, inspects no repository, and does not check that the hash names
  a commit that exists anywhere. The caller supplies the value.

  **Neither field is editable.** `task create` accepts neither flag, because a task
  is created in `BACKLOG`, and `task edit` cannot change either value. A wrong hash
  is corrected by performing the transition again where the state machine allows it.

  **Practical impact on automation.** Any script, agent, or CI step that drives
  `task stat ... DOING` or `task stat ... COMPLETED` must be updated to pass a hash.
  There is no environment variable, no configuration key, and no opt-out.

### Added

- **Comments on tasks and sprints: a durable record of findings and decisions.**
  Groadmap recorded what work was planned and what state it was in, but nothing of
  what was learned while doing it. A comment is a typed, timestamped log entry
  attached to a task or a sprint; a task or sprint holds as many as the work needs,
  and the log is read oldest first, because the order is the story it tells.

  Eight new subcommands, four in each family, in the flat form
  `<family> comment-<verb>`. There is no separate `rmp comment` family and no
  three-level `rmp task comment add` form.

  | Subcommand | Alias | Takes | Purpose |
  |------------|-------|-------|---------|
  | `task comment-add` / `sprint comment-add` | `c-add` | the TASK's or SPRINT's id | Add one typed comment |
  | `task comment-list` / `sprint comment-list` | `c-ls` | the TASK's or SPRINT's id | List the log, oldest first, optionally filtered by `--type` |
  | `task comment-edit` / `sprint comment-edit` | `c-edit` | the COMMENT's own id | Change the type and/or the body |
  | `task comment-remove` / `sprint comment-remove` | `c-rm` | the COMMENT's own id | Delete one comment, irreversibly |

  `comment-add` emits `{"id": <int>}`, `comment-list` emits an array, and the two
  mutating subcommands emit empty stdout on success, following the conventions the
  rest of the CLI already uses.

- **A per-entity comment type, mandatory and without a default.** A task comment
  accepts `FINDING`, `HYPOTHESIS`, `TEST`, `DECISION`, `PROGRESS`, `UPDATE`, and
  `NOTE`; a sprint comment accepts only `FINDING`, `DECISION`, `PROGRESS`, and
  `UPDATE`. The asymmetry is deliberate: a sprint records how the sprint went, not
  the execution diary of its individual tasks, so the three task-only values are
  rejected on a sprint with exit code 6 and a message naming the valid set. The
  database enforces the same two subsets independently, through a `CHECK`
  constraint on each comment table.

  `-y, --type` therefore carries two unrelated enums in the `task` family: a task
  type on `list`, `create`, and `edit`, and a comment type on the comment
  subcommands. A value from one set is rejected by the other. Each family's help
  lists only its own set, and the AI Agent Contract exposes them as two separate
  enum keys, `TaskCommentType` and `SprintCommentType`.

- **A comment body from standard input.** The body is supplied through `--body` or,
  when that flag is absent, read from standard input — the same mechanism the
  `graph` subcommands already use for `--query`, so a multi-line finding can be
  piped or redirected in without shell quoting. There is no `--body-file` flag and
  no path argument; the commands open no file. On `comment-edit` standard input is
  read only when `--type` is absent too, so a type-only edit never blocks waiting
  for input. `--type` is validated before the body is resolved, so a missing or
  invalid type fails immediately rather than leaving the command waiting on input it
  would reject anyway. Bodies are trimmed at the edges, preserve interior line
  breaks, are capped at 4096 characters, and reject control characters like every
  other free-text field. The read is **bounded**: it stops the moment the body
  cannot fit, so an oversized body is refused without ever being buffered.

- **Comments on the read-only web interface.** The task detail modal renders the
  task's comments as a chronological timeline placed last in the modal body, and
  the dedicated sprint page gains a Comments card, after the member-tasks card,
  holding the sprint's own comments. Both show, per entry, the type as a neutral
  badge, the creation timestamp, an edited marker when the comment has been
  changed, and the body with the author's line breaks preserved; both show a clear
  empty state when there is nothing recorded yet. The comments of every task
  rendered on a page are loaded in one grouped query, never one query per task. The
  interface displays comments and never writes them: the CLI remains the sole write
  path.

- **`commit_open` and `commit_close` on the task model.** Two nullable fields
  recording the commit the work started from and the commit it was concluded at.
  Both are returned on every `Task` JSON object, `null` until the task reaches
  `DOING` and `COMPLETED` respectively, and both are shown on the web interface's
  task detail modal. See the BREAKING section above for how they are written.

- **Five destination-named audit operations replace one generic status
  operation.** `TASK_STATUS_BACKLOG`, `TASK_STATUS_SPRINT`, `TASK_STATUS_DOING`,
  `TASK_STATUS_TESTING`, and `TASK_STATUS_COMPLETED`. The audit log previously
  recorded that a task's status changed but never to what; the destination was
  recoverable only by replaying the whole history. `TASK_STATUS_CHANGE` is retained
  as a **LEGACY** value — still accepted by `audit list --operation`, never written
  again.

- **Nine per-field audit operations replace two generic update operations.**
  `TASK_TITLE_CHANGE`, `TASK_TYPE_CHANGE`, `TASK_FUNCTIONAL_REQUIREMENTS_CHANGE`,
  `TASK_TECHNICAL_REQUIREMENTS_CHANGE`, `TASK_ACCEPTANCE_CRITERIA_CHANGE`,
  `SPRINT_TITLE_CHANGE`, `SPRINT_DESCRIPTION_CHANGE`, `SPRINT_MAX_TASKS_CHANGE`, and
  `SPRINT_ORDER_CHANGE`. An edit now writes **one entry per field supplied**, in the
  deterministic field order the `UPDATE` statement is built with, all sharing one
  `performed_at`. A row is written per flag **supplied**, not per value that
  differs: supplying a value equal to the stored one still writes its row, exactly
  as `task prio` already did. `TASK_UPDATE` and `SPRINT_UPDATE` join the LEGACY
  group.

  This also settles an inconsistency: `task prio <id> 5` wrote
  `TASK_PRIORITY_CHANGE` while `task edit <id> -p 5`, performing the identical
  mutation, wrote `TASK_UPDATE`. Both now write `TASK_PRIORITY_CHANGE`.

- **A directional pair replaces the single move operation.**
  `SPRINT_MOVE_TASK_OUT` and `SPRINT_MOVE_TASK_IN` are written against the source
  and the destination sprint respectively, so a sprint's history records losing
  tasks as well as gaining them. `SPRINT_MOVE_TASK` joins the LEGACY group.

- **Six comment audit operations.** `TASK_COMMENT_CREATE`, `TASK_COMMENT_UPDATE`,
  `TASK_COMMENT_DELETE`, `SPRINT_COMMENT_CREATE`, `SPRINT_COMMENT_UPDATE`, and
  `SPRINT_COMMENT_DELETE`. Each is written in the same transaction as the change it
  records, and each is logged against the **parent** entity, never against the
  comment: the entry names the task or the sprint, so a deleted comment still
  leaves a trace that it existed and was removed. Listing comments is a read and
  writes no audit entry.

- **Two new audit columns, and two new keys on every audit entry.**
  `related_entity_id` names the counterpart of a relational operation, and
  `commit_hash` carries the commit that bracketed the work. Both are returned on
  **every** entry returned by `rmp audit list` and `rmp audit history`, `null` where
  unused, taking the entry from five keys to **seven**.

- **A structural guarantee on both new columns.** `LogAuditTx`, the package's only
  audit writer, refuses a commit hash on any operation outside
  `TASK_STATUS_DOING` and `TASK_STATUS_COMPLETED`, and refuses a counterpart on any
  operation outside the eight relational ones. The invariant is enforced by the
  writer rather than restated at each call site: the wrong call cannot compile a row
  into existence.

- **The roadmap tasks page is a Kanban board.** `/roadmaps/{name}/tasks` presents
  every task of the roadmap as a read-only board of five fixed status columns, each
  header carrying a count badge. The page reads every task of the roadmap, so its
  per-column counts state facts about the roadmap rather than about a page of it.
  Each card is a `<button>`, reachable by pointer, touch, and keyboard, and opens
  the read-only task detail modal. The board is the page's only task presentation:
  there is no table view.

- **Header search and three filters on the tasks board.** A search box in the page
  header plus `type`, `priority`, and `severity` filters, carried in the URL as the
  `q`, `type`, `priority`, and `severity` query parameters. On a cold load they are
  applied in memory over the rows already read; narrowing in the browser issues no
  request at all, because every card is already in the document. The search term is
  trimmed and case-folded with the **server's** whitespace set and mapping, not the
  browser's, so the same term selects the same cards on both paths.

- **The task detail modal is filled on demand from a JSON endpoint.** Opening a task
  fetches that task's fields and comments, so the page's own read does not grow with
  the number of tasks rendered.

- **The sprint page's member tasks are a three-column board.** `WAITING`
  (`BACKLOG` or `SPRINT`), `DOING` (`DOING` or `TESTING`), and `CLOSED`
  (`COMPLETED`) — the same grouping the sprint's status summary line already uses,
  so the column counts and the line agree by construction rather than by
  coincidence. Each column is ordered by the question it answers: `WAITING` by
  planned in-sprint execution order, because it is a queue; `DOING` and `CLOSED`
  most-recent-first, because they are records of what has happened.

- **A structured console log for `rmp web`.** The server absorbs every per-request
  failure into an HTTP status and keeps serving, and its response body is
  deliberately opaque so no internal detail reaches the browser. That detail was not
  merely withheld, it was **discarded**: every `500` path dropped the error value and
  no package imported `log/slog`, so an operator facing a failing page had a silent
  terminal. The console is now the counterpart of the opaque response: one
  `key=value` record per failure on **stderr**, carrying the method, the path, the
  roadmap, the subject, the status, and the error, with UTC timestamps in the
  project's canonical ISO 8601 form. A rejected query-bar query is a `WARN` (the
  user's query failed); a server failure is an `ERROR`. The three ad-hoc
  `warning: ` lines at startup — non-loopback bind, unreadable roadmap list,
  per-roadmap migration skip — become `WARN` records, so stderr speaks with one
  voice.

  Deliberate exclusions, specified rather than omitted: `404` and `405` are not
  logged, there is no access log, and the client address is not recorded. Logging
  ordinary navigation would bury genuine failures under every mistyped URL. Stdout
  still carries only the startup URL object, and the log adds no flag, no
  configuration surface, and no dependency.

- **A per-request time budget on the graph data endpoint.** The endpoint executes
  the caller's query under a **5-second deadline** covering both the run against the
  engine's read path and the walk over the result. The deadline is derived from the
  request's own context, so a client that disconnects still cancels immediately and a
  client that stays connected can no longer hold a query running indefinitely. The
  budget bounds the **work**; the injected node `LIMIT` bounds only the **result**,
  and neither substitutes for the other. Exhausting the budget is an ordinary query
  execution failure: HTTP `400` with `kind` `execution`, no new status, no new error
  class, and the server keeps serving.

### Changed

- **Database schema `1.8.0` → `1.12.0`, in four migrations.** They are applied
  automatically, in order, on the first command run against an existing roadmap.

  | Migration | What it does |
  |-----------|--------------|
  | `1.8.0` → `1.9.0` | Adds the `task_comments` and `sprint_comments` tables and one index each, `idx_task_comments_task_created` and `idx_sprint_comments_sprint_created`, both on `(parent_id, created_at ASC)` to serve the oldest-first read directly |
  | `1.9.0` → `1.10.0` | **Drops** `tasks.specialists`. No table rebuild: the column is plain nullable `TEXT`, not indexed, in no `CHECK`, no foreign key, no view, and no trigger |
  | `1.10.0` → `1.11.0` | Adds `tasks.commit_open` and `tasks.commit_close`, each nullable `TEXT` carrying its own `CHECK` (`NULL`, or 7 to 64 lowercase hexadecimal characters). No backfill and no index |
  | `1.11.0` → `1.12.0` | Adds `audit.related_entity_id` and `audit.commit_hash`, then **reclassifies** historical `TASK_STATUS_CHANGE` rows onto the five destination-named operations |

  The two comment tables are independent, so comment ids are **per-family**:
  `rmp task comment-edit 7` and `rmp sprint comment-edit 7` address two unrelated
  comments, and an id that exists only in the other family is a not-found condition
  (exit code 4).

- **Historical audit entries are reclassified, by exact equality and nothing else.**
  A `TASK_STATUS_CHANGE` row becomes `TASK_STATUS_DOING`, `TASK_STATUS_TESTING`, or
  `TASK_STATUS_COMPLETED` only when its `performed_at` equals **exactly one** of the
  owning task's three lifecycle timestamps. It keeps `TASK_STATUS_CHANGE` when it
  matches none (a transition to `BACKLOG` stamps no timestamp, and a reopening clears
  the ones that would have matched), when it matches more than one, and when the task
  no longer exists. The `audit` table is never rebuilt: no `DELETE`, no id rewrite, no
  compaction, no new index, no backfill of the two new columns, and no audit entry of
  the migration's own. Ids, `entity_type`, `entity_id`, and `performed_at` are
  untouched on every row.

- **The audit operation catalogue grows from 23 to 43 operations**, four of them in a
  documented **LEGACY** group — `TASK_STATUS_CHANGE`, `TASK_UPDATE`, `SPRINT_UPDATE`,
  and `SPRINT_MOVE_TASK`. LEGACY values are published last in
  `ValidAuditOperations` and remain accepted by `audit list --operation`, so a query
  still reaches the rows already stored, while no code path writes them again.

- **Relational audit operations name both entities.** Adding three tasks to a sprint
  previously wrote three rows identical in every column but `id`, all naming the
  sprint; which tasks were added was recorded nowhere, and `audit history TASK <id>`
  showed nothing even though the task's status had changed. `sprint add-tasks` and
  `sprint remove-tasks` now write a mirrored pair — the sprint-scoped row naming the
  task in `related_entity_id`, and the matching task-scoped status row — and both
  dependency writers name the counterpart task.

- **`task reopen` and the other three routes back to `BACKLOG` clear
  `commit_close` and preserve `commit_open`.** The four routes are
  `task stat <ids> BACKLOG`, `task reopen`, `sprint remove-tasks`, and
  `sprint remove`. The asymmetry is deliberate and differs from the lifecycle
  timestamps, which are all cleared: reopening invalidates where the work **ended**,
  not where it began.

- **The web interface's page chrome is rebuilt.** The read-only footer is removed
  from every page, the selected roadmap is named in the top navbar, and every page
  header is rendered through one shared partial. The sprints page tabs are coloured
  by the status each one groups, rather than all three carrying a fixed neutral
  badge.

- **Two full-height regions have their height computed by the layout** — the tasks
  board and the knowledge-graph card — instead of being sized by subtracting from
  the viewport.

- **The vendored Tabler Icons webfont advances `3.44.0` → `3.46.0`.** Every other
  vendored web asset was audited against the registry and the release feed and was
  already current. No rendering change; the licence is unchanged.

### Fixed

- **A guard-rail bypass let DDL through on an interface documented as read-only.**
  A non-ASCII homoglyph smuggled a schema-DDL statement past the Cypher guard rail:
  the engine's own classifier folds `U+0131` to `I` and `U+017F` to `S` through
  `strings.ToUpper`, while the guard rail's discriminator used Go's `(?i)`, which is
  Unicode simple case folding and does **not** contain the `I`/dotless-i pair. The
  guard rail therefore saw an ordinary read where the engine saw DDL, and an
  unauthenticated `GET` on the read-only web interface reached the index and
  constraint executors. The classifier now evaluates each discriminator twice — over
  the masked text and over its `strings.ToUpper` copy, the exact transformation the
  engine applies — which can only add detections, so no legitimate read became
  rejected.

- **A node-limit bypass and an unbounded standard-input read** were closed in the
  same adversarial pass. Seven further findings from that audit were recorded as
  tracked tasks rather than left undocumented.

- **The `0600` guarantee on `project.db` is now enforced on every open, not only at
  creation.** Opening an existing database neither re-applied nor verified the mode,
  while the surrounding directories were re-hardened to `0700` and re-verified every
  time. A database arrives mis-permissioned in ordinary ways — restored from an
  archive that carried no modes, copied off a FAT or NTFS mount, `rsync`'d without
  `-p`, produced under a permissive `umask`. Groadmap now hardens and verifies on
  every open and **fails** when the file cannot be hardened.

- **A roadmap directory that is a symbolic link now fails with exit code 1, not 2.**
  The specification classified the refusal as a database error; the code raised a
  misuse error. A symlink is a condition of the filesystem's state, not a syntax or
  flag error, and exit 2 is documented as misuse. Two call sites were already
  contradicting the old classification, `rmp web` among them.

- **`rmp --ai-help` published stale wording for 16 of the 43 audit operations.**
  Four were actively wrong rather than merely dated: `TASK_STATUS_CHANGE`,
  `TASK_UPDATE`, `SPRINT_UPDATE`, and `SPRINT_MOVE_TASK` are LEGACY values that the
  per-destination and per-field operations replaced, yet the contract still
  described them as the live way to record a status change, an edit, or a move. An
  agent reading only the contract was told to expect operations no command writes.
  The contract is regenerated verbatim from the canonical catalogue and gated
  byte-for-byte at test time, so it cannot drift again in either direction.

- **`DOCS/commands/audit.md` listed 21 of the 43 operations and denied the commit
  feature's existence.** Both commit-carrying operations were absent, the full
  per-destination and per-field families were missing, the four LEGACY names were
  presented as live, and both `Output:` lines said an entry has five keys where the
  contract requires seven. The command help under-documented the same shape in two
  places, so `commit_hash` was undiscoverable from `rmp audit list --help`. A new
  enum-coverage gate now requires the document to name every operation the code can
  write, and to name none it cannot.

- **`DOCS/commands/task.md` documented a `stat` command that no longer runs.** Its
  usage line, flag table, rules, and examples showed `task stat ... DOING` and
  `task stat ... COMPLETED` with no commit flag — invocations that now exit 6. The
  section now documents both flags with their mandatory states, format, batch
  semantics, and error table; `reopen` states that it clears `commit_close` and
  preserves `commit_open`; the Task object key list gains `commit_open` and
  `commit_close`; and the output-format line no longer names the removed `assign`
  and `unassign` subcommands. `DOCS/commands/sprint.md` states what
  `remove-tasks` and `remove` clear when a member task falls back to `BACKLOG`.

- **The sprint board's own defects**, settled during the rebuild: three review
  findings on the sprint board, the tasks board columns widened and the card body
  tightened, the audit page's tree experiment reverted at the owner's request, and a
  search term folded with the browser's mapping instead of the server's.

- **Six stale specification defects settled against the binary rather than against
  each other.** `DATABASE.md`'s reopen SQL did not clear `completion_summary` while
  two other files said it did — observation settled it, and `DATABASE.md` was wrong
  rather than outvoted. Six `DATABASE.md` sections documented a `SELECT` shape no
  query in the repository has ever used, which is what hid `subtask_count`.
  `COMMANDS.md` claimed an ordering flag sorts by severity where the code and the
  binary's own help sort by sprint position, carried a malformed table row, and gave
  fifteen invalid-id messages that differed from the bytes the binary prints.
  `STATE_MACHINE.md` omitted the manual `SPRINT` → `BACKLOG` transition, making a
  reachable state look impossible. The sprint summary line's own example was
  arithmetically impossible.

- **A test class that never ran.** `tests/test_22_task87_sprint_capacity.py`
  declared `TestAC6CapacityPctZero` twice; Python binds the name to whichever
  definition it evaluates last, so the first was never collected. The two bodies
  were diffed before anything was touched and were functionally identical, so no
  coverage was at risk — the defect is that anyone correcting the assertions had an
  even chance of editing the definition that does not run.

### Internal

- **Three unreachable `internal/db` helpers were deleted, and the class that
  produced them is now gated.** `DeleteSprint` duplicated the transaction in
  `commands.sprintRemove` and had already drifted from it, so a published atomicity
  guarantee was being asserted against a copy the binary does not run.
  `LogAuditEntry` and `LogAuditEntriesBatch` opened their own connection, which the
  architecture forbids for an audit row: it must be written inside the transaction
  of the modification it records, or it can outlive a rollback. `LogAuditTx` is now
  the package's only audit writer. A new AST sweep fails on any exported identifier
  in `internal/db` that no non-test file names, and fails in both directions, so the
  allow-list may only shrink.

- **The Go test suite is hermetic** and no longer writes to the developer's home
  directory.

- **A fourth enum-coverage gate** joins the help gate, the specification gate, and
  the contract gate, this one over `DOCS/commands/audit.md`.

- **196 end-to-end call sites across 26 modules** were updated to pass a commit
  hash, through a `commit_flags_for(status)` helper for the sites that build the
  target status dynamically. No assertion was weakened; several were strengthened,
  because tests asserting a transition guard would otherwise have started passing
  for the wrong reason — a missing flag rather than the guard.

- **The end-to-end module index is complete and gated against the registry**, so a
  module cannot be added without being registered.

- **The `.gosec.yaml` suppression register is reconciled with the tree.** The
  register declares that a suppression not listed in it is a review failure, and one
  had become unlisted — `#nosec G306` in `internal/db/permissions_test.go`. Three
  per-class counts had drifted as code moved, and the register's own stated total was
  one short of the grep it cites. It now lists all eight classes and 53 suppressions
  with locations and reasons. Nothing about what is scanned or suppressed changed:
  the file is comments only, and the `security` gate reports 0 issues before and
  after.

### Notes

- **On the Semantic Versioning classification.** This release contains two
  backward-incompatible changes, either of which would justify a `MAJOR` bump under
  a strict reading of Semantic Versioning 2.0.0. The project has deliberately
  published them under `1.15.0`. Both incompatibilities fail loudly and
  immediately — exit 2 for the removed surface, exit 6 for the missing commit
  flags — and neither silently changes a result. Read **Removed — BREAKING** and
  **Changed — BREAKING** above before upgrading any automation.

- **Export `specialists` before you upgrade, if you need it.** Migration
  `1.9.0 → 1.10.0` drops the column, and the values are not recoverable from the
  database afterwards. Run the export with a `1.14.0` binary or read the column
  directly:

  ```bash
  # Before running any 1.15.0 command against the roadmap
  sqlite3 ~/.roadmaps/<name>/project.db \
    "SELECT id, title, specialists FROM tasks WHERE specialists IS NOT NULL;" \
    > specialists-backup.txt
  ```

- **The four migrations are forward-only.** They run automatically and in order on
  the first command against an existing roadmap, and there is no downgrade path: a
  `1.14.0` binary opening a roadmap migrated to schema `1.12.0` will not read it.
  Back up `~/.roadmaps/<name>/` before the first `1.15.0` command if you may need to
  return.

- **No audit history is lost.** The `1.11.0 → 1.12.0` migration appends columns and
  rewrites the `operation` value of matching rows only. It deletes nothing,
  renumbers nothing, and compacts nothing; ids, `entity_type`, `entity_id`, and
  `performed_at` are identical before and after. Rows the migration cannot determine
  keep `TASK_STATUS_CHANGE`, which remains queryable.

- **Comments are strictly additive.** No existing command contract, exit code, or
  state transition changes on their account. Comments are accepted in every task and
  sprint status, including `COMPLETED` and `CLOSED`; no comment subcommand checks or
  changes an entity's status, no comment ever gates a transition, and `task reopen`
  does not touch comments. The `Task` and `Sprint` JSON objects carry no `comments`
  array and no comment count: comments are read only through `comment-list` and the
  web interface.

- **An edit is a replacement.** `comment-edit` replaces the stored body in place and
  stamps `updated_at`; the previous text is not retained anywhere and cannot be
  recovered. The audit log records that an edit happened, not what it replaced.

- **The web interface remains read-only throughout.** `GET` and `HEAD` only. The
  board moves nothing, the modal edits nothing, and no route added in this release
  writes. No new exit code and no new schema requirement come from the web work.

- **Known issues were rebuilt from scratch for this release** and are listed in
  `release-notes/v1.15.0-20260821.md`. Items earlier releases recorded were
  re-verified by execution rather than copied forward; one — the sprints page's
  non-semantic tab badges — is fixed by this release and has been dropped.

- See `SPEC/COMMANDS.md § Set Task Status`, `§ Task Comments` and
  `§ Sprint Comments`, `SPEC/MODELS.md § Task` and `§ Comment Type`,
  `SPEC/DATABASE.md § Comments` and `§ audit Table`, `SPEC/DATA_FORMATS.md
  § Task Comment`, `SPEC/STATE_MACHINE.md § Commit Tracking Fields`,
  `SPEC/WEB.md § Server Logging`, `§ Task Detail Modal` and `§ The Tasks Board`,
  and `SPEC/VERSION.md § Migration 1.8.0 → 1.9.0` through
  `§ Migration 1.11.0 → 1.12.0`.

## [1.14.0] - 2026-08-17

A release that widens what the project can ship and tightens how it ships it. The
build matrix grows from nine targets to **eleven**: `openbsd/amd64` and
`openbsd/arm64` join it, and the two Windows targets — listed as Primary Platforms
for several releases — now actually compile, having never done so. Schema
introspection (`SHOW INDEXES` / `SHOW CONSTRAINTS`) becomes a specified,
deliberately accepted read-only operation class on the `rmp graph` read
subcommands and the read-only web query bar; it already executed, but only because
the guard rail failed to recognise it. Underneath, the embedded GoGraph
knowledge-graph engine moves three minor releases forward, from `v0.8.1` to
`v0.11.0`, and the SQLite driver moves from `v1.53.0` to `v1.56.0`. Three database
correctness and security fixes land, the most important of which stops a database
**path** redirecting an open to a different file or switching off foreign-key
enforcement. The **minimum Go version rises to 1.26.6**, remediating four standard
library advisories reachable from Groadmap's own code, two of them on the `rmp web`
request path. A release-pipeline hardening pass closes two defects affecting every
artefact the project has published: archives shipped **without the project's
licence file**, and a `v*` tag could publish binaries with neither the linter nor
the security scanner having run anywhere in the pipeline.

Under Semantic Versioning 2.0.0 this is a **MINOR** release: it adds
backward-compatible functionality — two new build targets, two specified targets
that now build and ship, and a newly specified accepted operation class. No `rmp`
command, subcommand, flag, exit code, or JSON success schema is added, removed, or
renamed, and no exit code changes meaning. The database schema version remains
`1.8.0`, so there is **no SQLite migration**. The GoGraph upgrade, however, does
carry a **one-way** on-disk rewrite of the graph store's `labels.bin` from snapshot
format version 1 to version 2; see Upgrade Notes below. The Go floor rise is a
build-time requirement, not a runtime contract change: it constrains who can
compile the project, not what the binary does.

### Added

- **Two OpenBSD build targets; the matrix reaches eleven.** `openbsd/amd64` and
  `openbsd/arm64` are now built and published as
  `rmp-{version}-openbsd-{arch}.tar.gz`. `modernc.org/sqlite` `v1.56.0` added them
  to its own supported-platform table, and the storage engine was the only
  component that could have held them back — the binary is pure Go and links no C
  library. Both are **build-verified, not runtime-verified**: the binaries are
  cross-compiled and checked with `file(1)`, never executed, because no OpenBSD
  host is available. A new Architecture Verification criterion pins that check (the
  ELF note must read `version 1 (OpenBSD)`), and the same honest statement now
  covers `freebsd/amd64`, which was in the same undocumented position. Found and
  fixed in the same cycle: `install.sh` had no OpenBSD case in `detect_os`, so a
  released OpenBSD archive could never have been installed by the documented
  one-line installer. See `SPEC/BUILD.md § Supported Build Targets` and
  `SPEC/DEPLOY.md § Platform Detection`.
- **The two Windows targets compile and ship.** `SPEC/BUILD.md` listed
  `windows/amd64` and `windows/arm64` among the Primary Platforms and required
  every matrix target to build, but neither compiled: `acquireGraphWriteLock`
  called `syscall.Flock` from a file with no build tag and no platform
  counterpart, and that symbol does not exist on Windows. Seven of the nine targets
  built; the break was invisible because no gate compiled the matrix. The system
  calls now sit behind `lockGraphWriteFile` / `unlockGraphWriteFile`, implemented
  with `flock(2)` (`LOCK_EX|LOCK_NB`, under `//go:build unix` rather than
  `!windows`, which would also admit `plan9`, `js`, and `wasip1`) and with
  `LockFileEx` (`LOCKFILE_EXCLUSIVE_LOCK|LOCKFILE_FAIL_IMMEDIATELY` — without the
  second flag `LockFileEx` blocks, turning the immediate failure
  `SPEC/GRAPH.md § Concurrency and Recovery` requires into a hang). The exclusion
  contract is identical on both platforms. Guarded by
  `cmd/rmp/build_targets_test.go`, which builds every target on every `go test` and
  parses the Primary Platforms table out of the specification, and by
  `internal/commands/graph_lock_test.go`.
- **Schema introspection as a specified read-only operation class.**
  `SHOW INDEX` / `SHOW INDEXES` / `SHOW CONSTRAINT` / `SHOW CONSTRAINTS`, in any
  case and with an optional `YIELD` / `WHERE` / `RETURN` projection tail, are
  accepted by `rmp graph query`, `rmp graph search`, and the read-only `rmp web`
  query bar, and rejected by `rmp graph create`, `update`, and `delete`. The class
  is published on every contract surface: the command help, the machine-readable AI
  contract, `internal/aihelp/pitfalls.go`, `README.md`, and
  `DOCS/commands/graph.md`. See `SPEC/GRAPH.md § Schema Introspection` and
  acceptance criteria 23–27.

### Fixed

- **Graph guard rail — schema introspection is recognised, not admitted by
  omission.** The engine gained the `SHOW` commands and the `FOREACH` clause, and
  extended its own `cypher/ir.IsDDL` to report the former as DDL. Because
  `cypher.QueryHasWritingClause` returns false for whatever `IsDDL` accepts, and
  Groadmap's DDL discriminator matches only `(CREATE|DROP)\s+(INDEX|CONSTRAINT)`, a
  `SHOW` query reached the guard rail as **neither a write nor DDL** and passed the
  read-only check — a verdict reached because nothing matched, not because the
  class had been judged read-only. Such a verdict cannot be reviewed, cannot be
  tested for intent, and silently absorbs whatever clause family the engine gains
  next. `Classes` now carries `Introspect`, set from a statement-anchored (`\A`),
  case-insensitive matcher evaluated on the masked query, and `IsReadOnly` decides
  through an explicit switch. The verdict is unchanged for every input that existed
  before. Anchoring is what stops a label, variable, or property named `show` —
  `CREATE (n:Panel {show:'indexes'})` — being read as an introspection command.
  Groadmap's DDL class stays deliberately narrower than the engine's: `CREATE
  INDEX` changes the schema, `SHOW INDEXES` only reports it. `FOREACH` carries no
  discriminator of its own and is classified by the writing clauses its body
  contains — sound only because a `FOREACH` body may hold nothing else, a
  containment property now pinned by tests.
- **Database — a database path can no longer redirect the open or inject
  connection parameters.** `internal/db` built every DSN as
  `fmt.Sprintf("%s?_pragma=...", dbPath)`. The driver splits a DSN at the first
  `?` and, unless the string starts with `file:`, keeps only what precedes it as
  the filename, so a database path containing `?` **opened a different file from
  the one intended** and everything after the `?` was parsed as driver query
  parameters. The blast radius grew with the driver upgrade: before `v1.55.0` the
  shorthand keys did not exist, so a path tail spelling `_foreign_keys=0` or
  `_synchronous=off` was ignored and the failure was a silent wrong-file open;
  since `v1.55.0` those keys are recognised, so a path could **switch off
  referential integrity or downgrade durability** on a connection the application
  believed it had configured itself. The roadmap name is validated; the home
  directory the path is rooted in is not. `dsnWithPragmas` gives way to
  `dsnFor(dbPath, readOnly)` over a new `uriPath` helper following the SQLite URI
  specification: convert `\` to `/`, prepend `/` to a leading drive letter,
  percent-encode, and emit `file:///path` (absolute) or `file:path` (relative). The
  drive-letter test is on the string rather than on `runtime.GOOS`, so it cannot
  turn a relative path into an absolute one. Nothing changes for an ordinary path.
  Guarded by `internal/db/dsn_test.go`, which reads the opened file back from
  `pragma_database_list` rather than inferring it, under six hostile home
  directories. See `SPEC/IMPLEMENTATION.md § Database Connections` and
  `SPEC/ARCHITECTURE.md § Robustness and Reliability`.
- **Database — connection PRAGMAs travel in the driver's validated DSN keys.**
  `foreign_keys`, `busy_timeout`, and `query_only` travelled as
  `_pragma=name(value)`, a form executed exactly as written and never validated,
  and the one DSN parameter class that can fail partway through a DSN: a bad value
  is rejected by SQLite only as it runs, **after every earlier `_pragma` has
  already taken effect**, leaving the connection half-configured. Driver `v1.55.0`
  added first-class keys for exactly these three settings, checked against a fixed
  accepted set before any parameter is applied, so a malformed value fails the
  connection outright. Only the primary key names are used: each has an alias
  (`_fk`, `_timeout`) which wins when both are supplied, so carrying a key and its
  alias together is a trap, avoided by construction. `journal_mode` stays out of
  the DSN — it is database-level, recorded in the file header, and set once by
  `configureConnection`. Measured on `v1.56.0`, both forms produce the same end
  state, so this changes failure behaviour only, not steady-state behaviour.
- **Database — every database opens through the driver's connector.**
  `sql.Open` is documented as not connecting, and `modernc.org/sqlite` deliberately
  does not implement `driver.DriverContext`, so the DSN was not examined there at
  all: a defect in it surfaced not on opening the database but on **whichever query
  first forced the pool to dial**, mid-command and attributed to that query.
  `v1.56.0` added `NewConnector`, which validates as much of the DSN as can be
  checked without touching the filesystem; `sql.OpenDB` builds the `*sql.DB` from
  it and registers nothing process-globally. Connections are otherwise identical.
  See `SPEC/IMPLEMENTATION.md § Entry Point`.
- **Installer — unsupported architectures are rejected at detection, not at
  download.** `install.sh` mapped `i386` and `i686` to `arch="386"` while the guard
  that followed rejected only `"unknown"`, so a 32-bit x86 host passed straight
  through platform detection and failed much later on an HTTP download for
  `rmp-{version}-linux-386.tar.gz` — **an asset no release has ever produced**. The
  user saw a download error instead of being told the platform is unsupported.
  `detect_arch` now returns `"unsupported"` for an architecture it recognises but
  the build does not serve, keeping `"unknown"` for one it does not recognise at
  all, and the guard rejects both — rejecting only one is exactly how this defect
  arose. Both guards report the raw `uname` output rather than the mapped name,
  because the mapping is what failed, and the OS guard was given the same shape, so
  the message for an unsupported operating system changes too. No working
  installation is lost: no published binary has ever existed for 32-bit x86.
  Guarded by `tests/test_49_install_platform_guards.py`, which asserts that nothing
  is requested once a guard fires.
- **Installer — the Windows branch extracts the archive.** It previously moved the
  downloaded archive into place as `rmp.exe`, harmless only while no Windows asset
  existed. Publishing `.zip` archives would have turned a clean download failure
  into silent corruption — measured against the pre-fix script, it exited 0,
  printed `SUCCESS`, and installed a file reported as Zip archive data. The branch
  now requires `unzip` and extracts from the archive root; when `unzip` is missing
  it installs nothing and exits 1, naming the tool and the manual download URL. The
  Linux and macOS paths are unchanged and gain no new tool requirement. Guarded by
  `tests/test_47_install_script_extraction.py`.

### Security

- **The minimum Go version rises from 1.26.5 to 1.26.6, remediating four reachable
  standard-library advisories.** `govulncheck ./...` reported four Go standard
  library vulnerabilities whose vulnerable functions are **called** by Groadmap's
  own code, not merely present in the module graph:

  | Advisory | Package | Defect | Reached via |
  |----------|---------|--------|-------------|
  | GO-2026-6091 | `html/template` | JavaScript regexp context tracking | `internal/web/pages.go` → `template.Template.ExecuteTemplate` |
  | GO-2026-6090 | `crypto/tls` | Post-handshake messages accepted without limit | `internal/web/server.go` → `http.Server.Serve` |
  | GO-2026-6089 | `net/http` | `ReadHeaderTimeout` not applied to the unencrypted HTTP/2 check | `internal/web/server.go` → `http.Server.Serve` |
  | GO-2026-5972 | `encoding/asn1` | Maximum recursion depth not enforced | `internal/aihelp/hint.go` → `asn1.Unmarshal` |

  **Two of the four — `html/template` and `net/http` — sit on the `rmp web` request
  path**, which serves HTML over HTTP, so they are reachable by whoever can reach
  the server. These are **toolchain** vulnerabilities rather than module
  vulnerabilities: the toolchain version alone remediates them, and no dependency
  change can. Go 1.26.6 is the release on the 1.26 line that fixes all four, so the
  `go` directive in `go.mod` moves to `go 1.26.6` and
  `SPEC/BUILD.md § Go Toolchain` moves with it. After the change,
  `govulncheck ./...` reports **`No vulnerabilities found`, exit 0** — the four
  reported-but-not-called advisories of the previous toolchain
  (GO-2026-6218, GO-2026-5942, GO-2026-5026, GO-2026-6088) are fixed by the same
  release and are gone too. Because the `go` directive names the patch version, the
  floor enforces itself: under the default `GOTOOLCHAIN=auto` an older machine
  fetches the required toolchain rather than building with the wrong one, and a
  `GOTOOLCHAIN` pinned to an older release fails with an explicit error instead of
  building. No manual installation step is added.
- **`SPEC/BUILD.md § Go Toolchain` now states the rule that moves the floor.**
  Previously the patch floor was a bare fact — `v1.13.2` raised it to `1.26.5` for
  GO-2026-5856 — with nothing saying when it moves again, so each occurrence was
  re-argued from scratch. The rule is now written down: **a standard-library
  advisory reachable from Groadmap's own code raises the floor to the release that
  fixes it; one that is reported but not called does not.** That distinction is what
  keeps the rule workable — without it, every advisory anywhere in the module graph
  would move the floor. `govulncheck` is what draws the distinction, and the
  specification states plainly that it is a diagnostic, **not** one of the six
  gates.
- **A pre-release vulnerability check is now a required release step.**
  `SPEC/VERSION.md § Release Process` gains a new **step 1, Pre-Release
  Vulnerability Check**: `govulncheck ./...` MUST be run against the exact tree
  being released, before the version bump, and its result acted on. It is
  deliberately step 1 because a finding changes `go.mod` and `SPEC/BUILD.md`, and
  those changes belong in the release commit rather than in a follow-up. An outcome
  table tells the release engineer what to do with each kind of result: a called
  standard-library vulnerability stops the release until the floor is raised; a
  called vulnerability outside the standard library is referred to the project
  owner, because the pins are governed by `SPEC/BUILD.md § External Dependencies`;
  a reported-but-not-called vulnerability does not block, but MUST be recorded in
  the release notes so the judgement is visible. The remaining steps are renumbered,
  and `SPEC/DEPLOY.md § Release Checklist` gains the matching items.

  **It is deliberately not a seventh gate.** Making it one would turn a pipeline red
  because an advisory was published between two commits, with nothing in the
  repository having changed; the specification therefore forbids adding it to
  `make check`, `ci.yml`, or `release.yml`, and the gate set stays at six. For the
  same reason `govulncheck` is **not pinned** to a version, unlike `golangci-lint`
  and `gosec`: those are pinned so a gate returns the same verdict everywhere, while
  this check exists precisely to reflect the vulnerability database as it stands at
  release time. This step exists because of this release: it passed all six gates
  and the full end-to-end suite, and would have shipped binaries carrying four
  reachable advisories. Every gate was green, because no gate inspects published
  advisories, and nothing in the procedure required anyone to look.
- **Every published archive now carries the licence.**
  `SPEC/BUILD.md § Artifact Structure` has always specified three entries per
  archive — the binary, `LICENSE`, and `README.md` — while `release.yml` packed the
  binary alone. **Every published archive of every target therefore shipped without
  the project's licence file.** Both branches now ship all three (`tar.gz` with
  `rmp`, `zip` with `rmp.exe`), and the rolling `dev` pre-release built by `ci.yml`
  does the same. Verified by execution rather than by reading the YAML: `tar -tzf`
  and `unzip -Z1` list exactly those entries, both shipped files are byte-identical
  to the repository copies, the extracted binary runs, and the `install.sh`
  extraction path still finds the binary in the enlarged archive. Two specification
  gaps were closed first: the `zip`'s contents were never specified — the string
  `.exe` appeared nowhere in `SPEC/` — and the `dev` pre-release sat outside the
  block's scope by accident.
- **One validation gate set, enforced locally, in CI, and at release.**
  `release.yml` ran `go fmt`, `go vet`, and the tests, and nothing else; `ci.yml`
  ran `golangci-lint` but never `gosec`. Only the local `make check` ran all six
  gates. **A `v*` tag could therefore be pushed and binaries published with neither
  the linter nor the security scan having run anywhere in the pipeline**, resting
  entirely on the release engineer having run `make check` on their own machine.
  Ten release-notes files between `v1.6.0` and `v1.13.0` record the security gate
  as skipped because `gosec` was not installed on the release host, nine of them
  citing "per project policy" — **no such policy was ever specified**.
  `SPEC/BUILD.md` now promotes Validation Gates to a top-level section as the
  single authoritative definition, states that a missing tool is a failure and
  never a skip (probing for a tool and continuing without it, reporting a gate as
  waived, and `continue-on-error` are each forbidden, and no release may report a
  gate as skipped), and enumerates the only three permitted differences between the
  three pipelines. `golangci-lint` is pinned to **v2.12.2** and `gosec` to
  **v2.28.0**, and the pins bind local installations too, because `make lint` and
  `make security` run whatever is on `PATH`. `ci.yml` also moves to least
  privilege: `contents: read` at workflow level, with `contents: write` raised only
  on the one job that writes to the repository. Each of the five gates was made to
  fail on an injected violation, one at a time, running the exact commands the
  steps run. Guarded by `cmd/rmp/workflow_gates_test.go`, which parses every
  expected value out of `SPEC/BUILD.md` rather than restating it, so raising a pin
  in the specification alone fails the test.

### Changed

- **Dependency refresh.**

  | Module | From | To | Kind |
  |--------|------|----|------|
  | `github.com/FlavioCFOliveira/GoGraph` | `v0.8.1` | `v0.11.0` | Direct |
  | `modernc.org/sqlite` | `v1.53.0` | `v1.56.0` | Direct |
  | `golang.org/x/sys` | `v0.47.0` (indirect) | `v0.47.0` (direct) | Promoted |
  | `github.com/RoaringBitmap/roaring/v2` | `v2.21.0` | `v2.24.0` | Indirect |
  | `github.com/bits-and-blooms/bitset` | `v1.24.6` | `v1.25.0` | Indirect |
  | `github.com/mattn/go-isatty` | `v0.0.22` | `v0.0.24` | Indirect |
  | `golang.org/x/exp` | `20260709` snapshot | `20260813` snapshot | Indirect |
  | `modernc.org/libc` | `v1.74.1` | `v1.74.4` | Indirect (pinned) |

  The `go` directive moves from `1.26.5` to `1.26.6` for the security reason given
  under Security above; **no `toolchain` directive is introduced**, so the `go`
  directive remains the single place any pipeline reads the version from — the CI
  and release workflows obtain it via `go-version-file: go.mod`.
  `golang.org/x/sys` is promoted to direct because the Windows lock primitives call
  it.

  **GoGraph `v0.8.1` → `v0.11.0`.** No Go source file changed; the upgrade is
  absorbed entirely by the existing integration layer. Across the eight consumed
  packages, 12 exported symbols moved — `Graph.View`, `SetActiveConstraintCount`,
  and `SetActiveIndexCount` were removed, while the six `snapshot.Write*`
  functions, `txn.Tx.CommitWALOnly`, and `wal.Writer.SyncGroup` were re-signed —
  and **Groadmap calls none of the twelve**. Of the 53 symbols it does consume, all
  are present and call-compatible. The release's semantic changes are likewise
  unreachable from the CLI, which calls neither `BeginReadTx`, `BeginTx`,
  `MVCCStats`, nor `AllocateCommitTS`, and issues no `MERGE` of its own.

  **The graph store's `labels.bin` migrates one-way.** On-disk compatibility was
  demonstrated, not assumed: against a replica of the project's own graph directory
  written under `v0.8.1`, the new binary read back 293 nodes and 802 relationships
  with an unchanged relationship-type distribution; a write then succeeded and the
  synchronous checkpoint **rewrote `labels.bin` from snapshot format version 1 to
  version 2, in place**, after which the same counts and distribution still read
  back. Reading version 1 is the retained upgrade path, and **the rewrite is
  one-way** — once a `v1.14.0` binary has written to a graph store, an older
  Groadmap cannot be expected to read it. This is not the SQLite schema, which is
  unchanged at `1.8.0`. `SPEC/GRAPH.md § Dependency Maturity Risk` records the
  format change under residual risk 2, with a new mitigation 4 requiring an
  existing graph directory to be proven readable across a GoGraph upgrade
  empirically, before release.

  **The single-writer semaphore is retired.** `v0.11.0` removes the engine-level
  semaphore that `SPEC/GRAPH.md`, `SPEC/IMPLEMENTATION.md`, and the `README.md`
  index cited as the reason two concurrent writers serialise. Every promised
  behaviour still holds, including failing fast with `utils.ErrDatabase` rather
  than hanging or corrupting the store, but the reason is corrected to the real
  mechanism: Groadmap's own exclusive non-blocking `flock` on `write.lock`, taken
  before the store is opened and held across the whole open, commit, checkpoint,
  and WAL-truncate sequence — a span wider than a transaction, which an
  engine-level writer exclusion would never have covered.

  **`modernc.org/sqlite` `v1.56.0`** patches the transpiled amalgamation for an
  upstream SQLite 3.53.3 **data-corruption bug in journal rollback**: a crash while
  committing a multi-database `ATTACH` transaction can leave the super-journal name
  zeroed while its length and trailing magic survive; the checksum is a plain byte
  sum, so an all-zero name still validates, and `pager_playback` then deletes the
  hot journal without replaying it. Groadmap issues no `ATTACH`, so the exposure
  was low. Caught and fixed while upgrading: `go get -u ./...` floated
  `modernc.org/libc` to `v1.75.3` and `modernc.org/memory` to `v1.12.0`, silently
  breaking the standing upstream requirement that downstream modules pin the exact
  `libc` version the driver itself pins. `libc` is the transpiled C runtime the
  SQLite amalgamation executes inside, so a mismatch is a runtime risk in the
  storage engine rather than a compile error. The violation **passed every gate**
  and surfaced only from the driver's CHANGELOG. `SPEC/BUILD.md § External
  Dependencies` now governs the driver with its own rules, including the explicit
  statement that no gate run by `make check` detects a violation, so a green build
  is not evidence.

- **The inert version `ldflag` is removed from both workflows.** Both built with
  `-X main.version=...`, which **the linker silently ignores**: `cmd/rmp/main.go`
  declares `version` inside a `const` block, and `-X` writes only to a
  package-level `var`. Measured rather than reasoned — a build with
  `-X main.version=9.9.9-PROOF` still reported `1.13.3`. The constant in
  `cmd/rmp/main.go` has always been the real source of the version, and still is,
  which is what `SPEC/VERSION.md` specifies. No binary changes behaviour, because
  the flag was already inert; what is gone is a promise in the YAML that the next
  reader would have trusted. The regression gate parses `main.go` with `go/ast`,
  collects the package-level `const` names, and fails any `-X` naming one — first
  asserting that `version` *is* a `const`, so flipping it to a `var` fails loudly
  instead of quietly re-enabling the flag.
- **Documented `golangci-lint` install command corrected.** It used the v1 module
  path, which installs `v1.64.8` and cannot read this project's `version: "2"`
  configuration, so anyone following the specification got a linter unable to lint
  the repository. The path now carries the `/v2` suffix and the pinned version.
- **Release artefact suffix notation corrected.** `SPEC/BUILD.md` wrote it as
  `{goarch}{goarm}`, naming the ARM targets `linux-arm6` and `linux-arm7`, while
  the workflow produces `linux-armv6` and `linux-armv7` — which is also what
  `install.sh` asks for.

### Internal

- **The engine's Cypher clause surface is pinned per subcommand.** The
  upgrade-validation method the project uses — a symbol diff plus a re-run of the
  `GRAPH.md` acceptance criteria — is **structurally blind to a clause family being
  added**: no symbol disappears, and no existing criterion names a clause that did
  not previously exist. `SHOW` and `FOREACH` both entered that way.
  `SPEC/GRAPH.md` gains residual risk 3 and mitigation 5, requiring the clause
  surface to be re-verified and every named class pinned by a regression test
  before an upgrade ships. New coverage: 24 cases across `TestClassify` and
  `TestIsReadOnly`; 30 subtests in
  `internal/commands/graph_clause_surface_test.go` pinning each subcommand's exact
  guard-rail message; and 17 end-to-end tests in
  `tests/test_48_graph_clause_surface.py` that assert outcomes rather than exit
  codes — that a projection tail really projects, that a rejected `FOREACH` wrote
  nothing, that an accepted `FOREACH` body ran on every matched row, and that a
  rejected `CREATE INDEX` left the schema empty.
- **A matcher bug caught before it shipped.** The first draft wrote `INDEXES?`,
  which parses as `INDEXE` plus an optional `S` — matching `INDEXE` and `INDEXES`
  but not the singular `SHOW INDEX`. It is now `INDEX(?:ES)?`.
- **A stale rationale corrected.** The comment justifying the Groadmap-local DDL
  regex claimed `cypher/ir.IsDDL` is "case- and whitespace-sensitive". The upgrade
  falsified half of it: `IsDDL` now folds ASCII case and skips leading comments.
  Only the whitespace claim survives, and every claim in the rewritten rationale
  was verified against the pinned engine rather than read from release notes.
- **Two specification gaps closed.** `gosec` was mandatory under `CLAUDE.md`
  Rule 2 but documented nowhere, so the specification of the build system omitted
  one of its own required gates; and the target count contradicted itself, with
  `BUILD.md` listing nine Primary Platforms including `freebsd/amd64` while
  `DEPLOY.md` listed eight and stated "8 total". `BUILD.md` matched reality — the
  release workflow had been shipping `freebsd/amd64` all along — so `DEPLOY.md`
  changed. `SPEC/DEPLOY.md` also gained a Diagnostic Output section tabulating the
  five output helpers and ruling that no error path may bypass the error helper.
- **`internal/cypherguard` keeps its leaf-dependency property**: standard library
  plus the GoGraph `cypher` package only, so the CLI guard rail and the read-only
  web endpoint cannot drift apart.

### Known Issues

Every item below was verified against the code at this tag by running it, not by
carrying forward what a previous release recorded. Items that earlier entries
listed and that are no longer true have been dropped rather than repeated; the
historical entries themselves are left untouched, because they are the record of
what was known at the time. In particular, the two SPEC-versus-code divergences
recorded under `[1.3.0]` — the `ErrInvalidInput` exit-code mapping and the
`audit stats` JSON keys — **are both resolved and are not carried forward**:
`cmd/rmp/main.go` now maps `ErrInvalidInput` and `ErrRequired` to `ExitMisuse` (2)
and `ErrValidation` and `ErrFieldTooLarge` to `ExitInvalidData` (6), matching
`SPEC/ARCHITECTURE.md § Sentinel Error Catalogue`, and `SPEC/COMMANDS.md`
documents exactly the five `audit stats` keys the binary emits.

- **A stranded `snapshot.bak` in the graph directory stops every later checkpoint,
  and the write still exits 0.** This is upstream GoGraph behaviour and the one
  item here that can affect a user. The snapshot publish is a crash-atomic
  three-step swap: archive the live snapshot to `snapshot.bak`, rename the staging
  directory into place, then drop the backup. The pre-swap cleanup of a stale
  backup is best-effort (`_ = fsys.RemoveAll(bak)`), so if the residue cannot be
  removed — for example because of directory permissions — the archive rename then
  fails against the non-empty `snapshot.bak` and the checkpoint returns an error.
  Groadmap surfaces that error as `Warning: graph checkpoint failed: ...` on
  **stderr** and returns exit code 0, which is required by
  `SPEC/GRAPH.md` FR7: the commit is already durable, so a checkpoint failure MUST
  NOT fail the write. The consequences are that automation checking only the exit
  code or only stdout will not notice, and that the WAL is truncated only by a
  successful checkpoint, so **it grows without bound** while the condition lasts.
  No data is lost: the WAL is intact and recovery still works. It **self-heals** as
  soon as the residue is cleared — remove `snapshot.bak` from
  `~/.roadmaps/<roadmap>/graph/` and the next write checkpoints and truncates
  normally. Watch stderr on `rmp graph create`, `update`, and `delete`.
- **The graph read path builds an in-memory engine where `SPEC/GRAPH.md` specifies
  a store-backed one.** `SPEC/GRAPH.md § Engine Construction and Lifecycle`
  requires a persistent engine via `cypher.NewEngineWithStore`, stating that the
  in-memory `NewEngine`, `NewEngineWithOptions`, and `NewEngineWithRegistry`
  constructors are not used for persisted graphs. The write path
  (`internal/commands/graph.go:840`) complies; the two read paths —
  `internal/commands/graph.go:693` and `internal/web/data.go:652` — call
  `cypher.NewEngine(res.Graph)`. **No user-visible difference has been
  demonstrated**, and none is expected on the evidence available: both read paths
  build the engine over a graph that `recovery.Open` has already loaded from the
  on-disk snapshot and WAL, so a read still observes committed state, which the
  end-to-end graph suites exercise across process exits. It is recorded as a
  specification-conformance divergence, not as a data-correctness defect, and the
  claim is deliberately limited to what the code supports. Tracked as `rmp` task
  #149.
- **The sprints web page renders plain count badges where `SPEC/WEB.md` requires
  semantic ones.** The page's tab badges show counts without the status-derived
  Tabler colour variant that `SPEC/WEB.md § Status, Priority, and Severity Badge
  Colours` makes the single authoritative mapping. Presentation only: the counts
  themselves are correct, and no data or `rmp` command output is affected. Tracked
  as `rmp` task #127.
- **`.gosec.yaml` documents three accepted finding classes while the code carries
  six.** The file records G104, G201, and G304 with locations and justifications;
  the sources also carry `#nosec` suppressions for **G204, G302, and G703**, which
  are undocumented. The `security` gate is green and every suppression was
  individually verified as safe when written, so this is a hygiene and auditability
  gap rather than an unreviewed suppression: the record of *why* three classes are
  accepted is missing, and nothing detects the drift. Internal; no user-facing
  behaviour depends on it. Tracked as `rmp` task #141.
- **Two knowledge-graph nodes share the key `README.md`.** `knowledge-model.md`
  states that every node's `key` is globally unique across the graph, so that
  `MATCH (n {key:'...'})` without a label is unambiguous. A `Doc` node and a `Spec`
  node both carry the key `README.md`, so that query is ambiguous for this one
  value. The model contradicts itself rather than merely being violated by the
  data: it keys `Spec` nodes by bare file name and `Doc` nodes by repository-
  relative path, and for `README.md` those two rules produce the same string. This
  affects the project's own internal knowledge graph, not any user's roadmap data
  and no `rmp` command output. Tracked as `rmp` task #155.

## [1.13.3] - 2026-07-14

A correctness release. The embedded GoGraph knowledge-graph engine moves from
`v0.7.0` through `v0.8.0` to `v0.8.1`, which fixes a Cypher pattern-evaluator bug
that made relationship-type matching unreliable over **parallel edges** — two or
more relationships of different types between the same ordered pair of nodes.
That bug silently corrupted the results of the canonical "find the gaps" query
shape, `WHERE NOT (n)-[:TYPE]->()`, so completeness and coverage audits run
through `rmp graph query`, `rmp graph search`, and the `rmp web` query bar could
report relationships as missing when they were present. This release also
corrects a SQLite error-classification bug that could report a non-uniqueness
constraint failure as an "already in use" collision, and it restores the
integrity of two test suites that were not testing what they claimed to test.

Under Semantic Versioning 2.0.0 this is a **PATCH** release: it contains
backward-compatible bug fixes, test-integrity work, and documentation only. No
`rmp` command, flag, or JSON success schema is added, removed, or renamed. No
exit code changes meaning. The GoGraph upgrade is API-additive and confined to
the read path — no `rmp` call site changed, no write, commit, or recovery path is
touched, and there is **no on-disk graph store migration**. The database schema
version remains `1.8.0`, so there is no SQLite migration either.

### Fixed

- **Graph — relationship-type matching over parallel edges.** Delivered by the
  GoGraph `v0.8.1` upgrade. Up to `v0.8.0`, pattern-predicate and
  pattern-comprehension relationship-type matching inspected only the **first**
  stored relationship type between an ordered pair of nodes. Over parallel edges,
  every non-first type was therefore reported as absent, and a bound relationship
  variable's `type(r)` could report the wrong type. Concretely, over
  `(a)-[:FIRST]->(b)` and `(a)-[:SECOND]->(b)`, the predicate
  `WHERE NOT (a)-[:SECOND]->()` wrongly returned `a` — claiming an edge that
  exists is missing — while the positive form `WHERE (a)-[:SECOND]->()` wrongly
  returned nothing. The first-stored type always answered correctly, which is
  precisely why the defect stayed hidden. The engine now tests **every**
  relationship type of the endpoint pair, across the outgoing, incoming,
  undirected, variable-length, and comprehension paths. This reaches users
  through `rmp graph query`, `rmp graph search`, and the `rmp web`
  knowledge-graph query bar, which all run the same engine. Guarded by the new
  end-to-end suite `tests/test_46_graph_parallel_edge_predicates.py`.
- **Database — only genuine uniqueness violations are reported as collisions.**
  `IsUniqueConstraintErr` masked the SQLite result code down to the **primary**
  code `SQLITE_CONSTRAINT` (19), which is shared by every constraint kind. A
  `CHECK`, `NOT NULL`, or `FOREIGN KEY` violation was therefore indistinguishable
  from a uniqueness collision, and on the sprint insert and update paths it was
  reported to the user as `sprint order N is already in use` with exit code 5
  (`EXIT_EXISTS`). The check is now made on the **extended** result codes —
  `SQLITE_CONSTRAINT_UNIQUE` (2067) and `SQLITE_CONSTRAINT_PRIMARYKEY` (1555) —
  so a non-uniqueness constraint failure now surfaces as the failure it actually
  is. Exit code 5 keeps its meaning; it is simply no longer emitted for failures
  that are not collisions. Guarded by
  `TestIsUniqueConstraintErr_OnlyUniquenessViolations`.

### Changed

- **Dependency refresh.**

  | Module | From | To | Kind |
  |--------|------|----|------|
  | `github.com/FlavioCFOliveira/GoGraph` | `v0.7.0` | `v0.8.1` | Direct |

  No other module changed. Beyond the parallel-edge fix, GoGraph `v0.8.0` widened
  the Cypher DDL surface, accepting the modern
  `CREATE CONSTRAINT ... FOR ... REQUIRE ...` grammar alongside the legacy
  `ON ... ASSERT` form. Groadmap continues to **reject all DDL** in every
  `rmp graph` subcommand; the guard-rail contract is now pinned by regression
  tests in `internal/cypherguard` covering both grammars.

### Internal

- **Database index tests now verify the real schema and the real queries.** The
  index tests built their own local schema and their own lookalike SQL, so they
  could pass while the production schema or the production query drifted away
  from the index they claimed to exercise. Query assembly is now separated from
  query execution (`buildListTasksQuery`, `buildAuditEntriesQuery`, and the named
  `sprintTasksLookupQuery` constant), so the tests take the query plan of the
  exact SQL production runs, against the real schema. This is a
  behaviour-preserving refactor. See `SPEC/DATABASE.md`, "Performance
  Optimization".
- **Model memory layout is asserted, not logged.** The struct-size benchmark
  logged the layout with `b.Logf` and asserted nothing, so a regression in the
  memory layout pinned by `SPEC/MODELS.md` could not fail the build. It is now a
  real test (`TestSpecifiedStructSizes`) that asserts the specified sizes, scoped
  to 64-bit targets as the specification states.
- **Knowledge-graph model documented.** `knowledge-model.md` is added as the
  authoritative description of the project knowledge graph's shape: the
  normalized node schema, the structural edges re-derived from the code, and the
  traceability and provenance contract.

## [1.13.2] - 2026-07-13

A maintenance release that refreshes every module dependency, raises the Go
floor to **1.26.5** to remediate a toolchain security advisory, and specifies the
sprint `description` field as the sprint's macro goal. The headline dependency
change is the embedded GoGraph knowledge-graph engine, which moves from `v0.6.0`
to `v0.7.0` and brings two write-correctness fixes to the `rmp graph` command
family, along with a broad denial-of-service hardening pass across the graph
store. No `rmp` source behaviour changes in this release.

Under Semantic Versioning 2.0.0 this is a **PATCH** release: it contains
backward-compatible fixes, dependency maintenance, and documentation only. No
`rmp` command, flag, or JSON success schema is added, removed, or renamed; no
exit code changes; the GoGraph upgrade is additive with no exported API break and
no on-disk store migration; and the database schema version remains `1.8.0`. The
Go floor moves only in its *patch* component (1.26.4 to 1.26.5) within the Go
1.26 minor floor that has been required since v1.7.0, so it changes no language
version and breaks no consumer: Groadmap exposes no importable Go API (every
package other than `cmd/rmp` lives under `internal/`), and released binaries are
distributed prebuilt.

### Security

- **Go floor raised to 1.26.5 (GO-2026-5856).** The Go standard library's
  `crypto/tls` is affected by GO-2026-5856, an Encrypted Client Hello privacy
  leak, in Go 1.26.4 and earlier; the fix ships in Go 1.26.5. This is a
  *toolchain* vulnerability, not a module vulnerability: it is remediated by the
  toolchain version alone, and no dependency change can remediate it. The `go`
  directive in `go.mod` now declares `go 1.26.5`, and Groadmap MUST NOT be built
  or released with an older toolchain. `govulncheck ./...` reports no
  vulnerabilities. See `SPEC/BUILD.md`, "Go Toolchain".

### Fixed

- **Graph — `MERGE` now applies whole-pattern match-or-create semantics.**
  Delivered by the GoGraph `v0.7.0` upgrade. A `MERGE` of a pattern with a fresh
  endpoint was previously silently incomplete; the most common Cypher
  graph-building idiom now either fully applies or is rejected with a typed
  error. This affects every `rmp graph update` and `rmp graph create` query that
  uses `MERGE`.
- **Graph — parallel edges are rejected instead of silently dropped.** Delivered
  by the GoGraph `v0.7.0` upgrade. On a non-multigraph engine (the documented
  default), writing a parallel edge previously discarded the write silently; it
  is now rejected with a typed error, closing a write-loss gap.
- **AI Agent Contract — `sprint update` summary now lists `--order`.** The
  machine-readable contract (`rmp --ai-help`) described `sprint update` as
  editing "title, description or capacity cap", omitting the execution-order
  field that the subcommand has accepted since v1.10.0. The summary and
  description now state all four editable fields.

### Changed

- **Sprint `description` is specified as the sprint's macro goal.** The
  `description` field of a sprint is now specified, on every surface that states
  it, as the high-level (macro) goal of the development effort the sprint
  delivers: a new development, a fix, a refactoring, or another kind of change.
  Together with the title, it must give a human reader or an AI agent a clear
  macro idea of what the sprint's tasks are aimed at. The field states the macro
  goal only: detailed scope, technical detail, and acceptance conditions belong
  to the sprint's tasks, which carry them in their functional requirements,
  technical requirements, and acceptance criteria. A label such as `"Sprint 3"`
  no longer satisfies the documented contract. The semantics are stated in the
  plain-text help for `sprint create` and `sprint update`, in the AI Agent
  Contract, in `SPEC/MODELS.md`, `SPEC/COMMANDS.md`, `SPEC/HELP.md`, and in the
  command documentation and README examples. This is a documentation and
  specification change: the field was already mandatory on `sprint create`, and
  no validation behaviour changes.
- **Dependencies — GoGraph upgraded to `v0.7.0`.** The embedded GoGraph
  knowledge-graph engine moves from `v0.6.0` to `v0.7.0`. Beyond the two write
  fixes above, the upgrade lands a security and denial-of-service hardening pass
  across the graph store: a size-bounded manifest, symlink rejection on every
  file the engine opens by name (including the write-ahead log and snapshots),
  bounded allocation of frame payloads, and memory ceilings in the Cypher engine.
  It also adds eight openCypher builtin functions (`elementId`, `timestamp`,
  `randomUUID`, `isNaN`, and the `toStringList` / `toIntegerList` / `toFloatList`
  / `toBooleanList` family), which become available to `rmp graph query`. The
  upgrade is a pre-1.0 additive change: no exported Go API is broken and the
  on-disk graph store requires no migration.
- **Dependencies — transitive modules refreshed.** `github.com/RoaringBitmap/roaring/v2`
  moves from `v2.18.2` to `v2.21.0`, `github.com/bits-and-blooms/bitset` from
  `v1.24.5` to `v1.24.6`, `golang.org/x/sys` from `v0.46.0` to `v0.47.0`,
  `golang.org/x/exp` to its `2026-07-09` snapshot, and `modernc.org/libc` from
  `v1.73.5` to `v1.74.1`. `modernc.org/sqlite` remains at `v1.53.0`.
- **Specification — version state removed from `SPEC/VERSION.md`.** The
  `Current Version` table and the Version History it implied are removed, and the
  documented release process is aligned with the process the project actually
  follows. Git tags and `git log` are now the single source of truth for the
  history of the specification, in line with the project's versioning policy.
  `SPEC/BUILD.md` becomes the authoritative statement of the required Go version,
  and the other specification files point to it rather than restate it.

### Internal

- **Help-content unit tests.** New unit tests cover the AI Agent Contract
  generator (`internal/aihelp`) and the command help content
  (`internal/commands`), pinning the sprint `description` semantics in both the
  generated contract and the plain-text help.
- **End-to-end contract coverage extended.** The help and exit-code contract
  suite gains two cases asserting that the sprint `description` macro-goal
  semantics are stated in the plain-text help and in `rmp --ai-help`.

## [1.13.1] - 2026-06-29

A maintenance release that refreshes third-party dependencies and remediates
every finding from the 2026-06-29 release-readiness audit. The headline fix
restores correct parsing of Cypher queries supplied through the `--query` flag
when the value begins with a negative numeric literal (for example `-1` or
`-0.5`), which were previously rejected as a missing flag value. The release also
upgrades the embedded GoGraph engine and the SQLite driver, and reconciles the
GoGraph pin across the specification. Internal hardening completes the cycle: the
`gosec` security gate is now green, the `internal/cypherguard` package reaches
full unit-test coverage, and a new end-to-end test pins the `rmp audit stats`
JSON key set against regressions.

Under Semantic Versioning 2.0.0 this is a **PATCH** release: it contains a
backward-compatible bug fix and dependency maintenance only. No `rmp` command,
flag, or JSON success schema is added, removed, or renamed; the GoGraph upgrade
is additive with no exported API break and no on-disk store migration; and the
database schema version remains `1.8.0`.

### Changed

- **Dependencies — GoGraph upgraded to `v0.6.0`.** The embedded GoGraph
  knowledge-graph engine moves from `v0.4.0` to `v0.6.0`. The upgrade is a
  pre-1.0 additive change: no exported Go API is broken and the on-disk graph
  store requires no migration.
- **Dependencies — SQLite driver refreshed.** `modernc.org/sqlite` moves from
  `v1.52.0` to `v1.53.0` and its `modernc.org/libc` runtime from `v1.73.4` to
  `v1.73.5`.
- **Specification — GoGraph pin reconciled.** The GoGraph version pin recorded in
  `SPEC/BUILD.md`, `SPEC/GRAPH.md`, and `SPEC/ARCHITECTURE.md` is reconciled from
  `v0.3.2` to `v0.6.0`, so the specification matches the module the project
  actually builds against.

### Fixed

- **Graph — `--query` values beginning with a negative number are accepted.**
  The `rmp graph query` / `search` family of commands now accepts a `--query`
  value that starts with a negative numeric literal (for example `-1` or
  `-0.5`). Such values were previously misclassified as a missing flag value and
  rejected; only genuine flag forms (`--x`, `-<letter>`) are treated as flags.
  The refined contract is documented in `SPEC/GRAPH.md`, "Cypher Input Source and
  Precedence", rule 4.

### Internal

- **Security gate green.** The `gosec` security scan now reports zero issues; the
  eight verified-safe findings raised during the audit are annotated with
  `#nosec` and justified in place. `make check` runs the security gate as part of
  the standard validation battery.
- **`internal/cypherguard` fully covered.** New unit tests raise the package from
  0 % to 100 % statement coverage.
- **Audit-stats key regression test.** A new end-to-end test pins the JSON key
  set returned by `rmp audit stats`, guarding the command's output contract
  against accidental change.

## [1.13.0] - 2026-06-19

A web-focused release that adds a read-only Roadmap Audit Log page to the
`rmp web` interface and completes a Tabler-fidelity pass across all served
templates. The new Audit Log page exposes the roadmap's audit trail in the
browser with numbered Tabler pagination, while the fidelity pass aligns the web
UI with the Tabler design system: semantic colour-coded badges for status,
priority, and severity; sprint tabs migrated to the Tabler `card-header-tabs`
pattern; all inline styles removed in favour of Tabler and project CSS; and a
set of minor markup corrections (grid gaps, heading hierarchy, footer). The web
specification (`SPEC/WEB.md`) is extended with explicit Tabler-fidelity rules
for templates.

Under Semantic Versioning 2.0.0 this is a **MINOR** release: it adds
backward-compatible functionality (a new read-only page) and refines the
existing read-only presentation. No `rmp` command, flag, or JSON success schema
is removed or renamed, the on-disk graph format is unchanged, and the database
schema version remains `1.8.0`.

### Added

- **Web — read-only Roadmap Audit Log page.** The `rmp web` interface gains a
  new read-only page that surfaces the roadmap's audit trail in the browser. The
  page is served from the embedded templates and reads through the same strictly
  read-only data path as the rest of the web UI. Specified in `SPEC/WEB.md`.
- **Web — numbered Tabler pagination on the Audit Log page.** The Audit Log page
  paginates its entries with a numbered Tabler pagination control, so large
  audit trails are navigable page by page.

### Changed

- **Web — semantic Tabler badge colours for status, priority, and severity.**
  Status, priority, and severity values are now rendered as semantically
  colour-coded Tabler badges, making state and importance visually
  distinguishable across the served pages.
- **Web — sprint tabs migrated to the Tabler `card-header-tabs` pattern.** The
  sprint tabs now use Tabler's `card-header-tabs` markup, aligning the sprint
  views with the Tabler design system.
- **Web — inline styles removed from templates.** All inline `style` attributes
  were removed from the templates; presentation is now driven exclusively by
  Tabler and the project's `style.css`.
- **Web — minor Tabler markup fidelity.** Several small markup corrections bring
  the templates closer to Tabler conventions, including grid gap utilities
  (`g-2`), an `h1` brand heading, and footer markup.
- **SPEC — Tabler-fidelity rules for web templates.** `SPEC/WEB.md` is extended
  with explicit rules governing Tabler fidelity for the web templates, and the
  web documentation notes the semantic colour-coded status/priority/severity
  badges.

### Internal

- New web unit suites covering the Audit Log page (`internal/web/audit_test.go`),
  semantic badges (`internal/web/badge_test.go`), pagination
  (`internal/web/pagination_test.go`), the no-inline-style invariant
  (`internal/web/inline_style_test.go`), Tabler-fidelity markup
  (`internal/web/tabler_fidelity_test.go`), and sprint rendering
  (`internal/web/sprint_test.go`).
- New audit-log query support in `internal/db/queries.go` with accompanying
  unit tests (`internal/db/queries_test.go`).
- Extended web end-to-end coverage in `tests/test_35_web_interface.py`.

## [1.12.0] - 2026-06-17

A combined release that pairs read-only `rmp web` interface enhancements with a
full review of the command-line help surface and the machine-readable AI Agent
Contract. The web interface gains a graph query bar, a clickable labels sidebar,
neighbour focus, unified sprint cards, and now surfaces each sprint's title and
execution order. In parallel, every plain-text help printer was revised for
correctness and completeness, the `rmp --ai-help` contract was normalised, and a
set of documented-but-divergent exit codes was corrected so that the runtime now
matches the published contract. The `GoGraph` dependency is bumped to `v0.4.0`.

Under Semantic Versioning 2.0.0 this is a **MINOR** release: it adds
backward-compatible functionality (web features, richer help, contract
completeness) and corrects exit codes to match the already-documented contract.
No JSON success schema is removed or renamed, and the database schema version is
unchanged. The corrected exit codes are aligned to the values the contract and
help already promised, so they restore — rather than break — the documented
behaviour.

### Added

- **Web — graph query bar, labels sidebar, neighbour focus.** The read-only
  `rmp web` graph view gains an interactive query bar, a labels sidebar with
  click-to-highlight, and neighbour-focus navigation, plus unified sprint cards
  for a consistent layout. Specified in `SPEC/WEB.md`.
- **Web — sprint title and execution order surfaced.** The read-only UI now
  displays each sprint's title and its execution order, so the served pages
  reflect the same ordering the CLI uses.
- **`sprint tasks` — `-s` short alias for `--status`.** The `sprint tasks`
  command now accepts `-s` as a short alias for `--status`, matching the
  documented contract.

### Changed

- **Plain-text help revised across all commands.** Every plain-text help printer
  was reviewed and corrected for accuracy, formatting, and completeness, so the
  on-screen help now faithfully describes the runtime behaviour.
- **AI Agent Contract normalised and completed.** `rmp --ai-help` was reworked
  for internal consistency: nested single-action commands are represented
  uniformly; empty arrays are emitted as `[]` rather than `null`; min-only ranges
  no longer carry a misleading `max: 0`; `--max-tasks` advertises its `1-10000`
  range; the `roadmap_flag` web exemption is documented; `sprint tasks` exposes
  `-s`/`--status`; and failure examples are included for commands with non-zero
  exit codes.
- **SPEC reconciled with verified runtime behaviour.** The help-related
  specifications (`SPEC/HELP.md`, `SPEC/COMMANDS.md`, and related files) were
  reconciled with the behaviour confirmed empirically against the binary.

### Fixed

- **Invalid `--type` on list commands now exits 6.** Passing an invalid
  `--type` to `backlog list` and `task list` now exits with code 6 (invalid
  data) instead of 1, matching the documented exit-code contract.
- **Invalid `--status` on list commands now exits 6.** Passing an invalid
  `--status` to `task list`, `sprint list`, `sprint tasks`, and `task stat` now
  exits with code 6 instead of 1.
- **`audit stats` emits `null` for empty-set timestamps.** On an empty result
  set, the first/last timestamps are now emitted as JSON `null` rather than an
  empty string `""`.
- **`sprint bottom` on a missing sprint now exits 4.** Targeting a non-existent
  sprint with `sprint bottom` now exits with code 4 (not found) instead of 6.

### Dependencies

- **`GoGraph` bumped to `v0.4.0`** and module dependencies refreshed
  (`go.mod`, `go.sum`).

### Internal

- **New and extended test coverage.** Adds the help-content unit suite
  (`internal/commands/help_content_test.go`) and the help/exit-code end-to-end
  contract suite (`tests/test_44_help_and_exitcode_contract.py`), and extends the
  AI-contract E2E suite (`tests/test_30_aihelp_contract.py`) to lock in the
  revised help text and contract invariants.

[1.23.0]: https://github.com/FlavioCFOliveira/Groadmap/compare/v1.22.0...v1.23.0
[1.22.0]: https://github.com/FlavioCFOliveira/Groadmap/compare/v1.21.0...v1.22.0
[1.21.0]: https://github.com/FlavioCFOliveira/Groadmap/compare/v1.20.0...v1.21.0
[1.20.0]: https://github.com/FlavioCFOliveira/Groadmap/compare/v1.19.0...v1.20.0
[1.19.0]: https://github.com/FlavioCFOliveira/Groadmap/compare/v1.18.0...v1.19.0
[1.18.0]: https://github.com/FlavioCFOliveira/Groadmap/compare/v1.17.3...v1.18.0
[1.17.3]: https://github.com/FlavioCFOliveira/Groadmap/compare/v1.17.2...v1.17.3
[1.17.2]: https://github.com/FlavioCFOliveira/Groadmap/compare/v1.17.1...v1.17.2
[1.17.1]: https://github.com/FlavioCFOliveira/Groadmap/compare/v1.17.0...v1.17.1
[1.17.0]: https://github.com/FlavioCFOliveira/Groadmap/compare/v1.16.0...v1.17.0
[1.16.0]: https://github.com/FlavioCFOliveira/Groadmap/compare/v1.15.2...v1.16.0
[1.15.2]: https://github.com/FlavioCFOliveira/Groadmap/compare/v1.15.1...v1.15.2
[1.15.1]: https://github.com/FlavioCFOliveira/Groadmap/compare/v1.15.0...v1.15.1
[1.15.0]: https://github.com/FlavioCFOliveira/Groadmap/compare/v1.14.0...v1.15.0
[1.14.0]: https://github.com/FlavioCFOliveira/Groadmap/compare/v1.13.3...v1.14.0
[1.13.3]: https://github.com/FlavioCFOliveira/Groadmap/compare/v1.13.2...v1.13.3
[1.13.2]: https://github.com/FlavioCFOliveira/Groadmap/compare/v1.13.1...v1.13.2
[1.13.1]: https://github.com/FlavioCFOliveira/Groadmap/compare/v1.13.0...v1.13.1
[1.13.0]: https://github.com/FlavioCFOliveira/Groadmap/compare/v1.12.0...v1.13.0
[1.12.0]: https://github.com/FlavioCFOliveira/Groadmap/compare/v1.11.0...v1.12.0

## [1.11.0] - 2026-06-16

A reliability release for the read-only `rmp web` server. It makes `rmp web`
**auto-migrate every served roadmap's SQLite schema once at startup**, before the
HTTP listener binds, so that the web interface can no longer return HTTP 500 when
it is the first command run against a roadmap whose on-disk schema predates a
binary schema bump. The migration runs through the writable `db.Open` path
(idempotent `RunMigrations`, a no-op when the schema is already current) and never
touches the per-request data path, which remains strictly read-only
(`OpenReadOnly` with `query_only`), preserving the read-only invariant (finding
#43). Under Semantic Versioning 2.0.0 this is a **MINOR** release: the change is
additive and fully backward compatible with `v1.10.0`. No `rmp` command, flag,
JSON output, exit code, or on-disk format is altered. The database schema version
is unchanged at `1.8.0`; this release adds no migration of its own and only
applies the already-defined migrations earlier in the `rmp web` lifecycle.

### Added

- **Startup schema migration for `rmp web`** — `serve()` now runs a new
  `migrateRoadmapsAtStartup()` step after `EnsureDataDir` and before the listener
  binds. It enumerates every roadmap via `utils.ListRoadmaps()`, opens each one
  through the writable `db.Open` path (which runs the idempotent
  `RunMigrations`, a no-op when the schema is already current), then closes it.
  A per-roadmap list, open, or migration failure is logged to stderr and is
  **non-fatal**: the server still starts and serves the remaining roadmaps.
  Specified in `SPEC/WEB.md` (§ Startup Schema Migration, Server Lifecycle step 2,
  Acceptance Criteria 41/42) and `SPEC/ARCHITECTURE.md` (§ internal/web).

### Fixed

- **`rmp web` sprints page returned HTTP 500 on a stale schema** — when `rmp web`
  was the first command run after a binary schema bump on a roadmap whose
  `project.db` predated schema `1.7.0`/`1.8.0`, the sprints page
  (`GET /roadmaps/{name}`) failed with HTTP 500 because the read-only query
  referenced columns absent from the stale file (`sprints.title`,
  `sprints.order_index`). The per-request loaders open the database read-only
  (`OpenReadOnly`, `query_only`) and therefore cannot migrate it. Migrating once
  at startup, before any read-only connection is opened, closes this gap and makes
  migration automatic and input-free while keeping every per-request connection
  strictly read-only — no write, no audit row, and no schema change occurs on a
  read (finding #43 preserved).

### Tests

- New regression suite `internal/web/startup_migration_test.go` (6 tests) covering:
  stale-to-current schema migration at startup, the sprints page recovering from
  HTTP 500 to 200, the non-fatal behaviour when one roadmap is broken,
  multi-roadmap migration, idempotency against an already-current schema, and the
  read-only invariant (no audit row and no `schema_version` change across `GET`
  requests).
- The full battery is green this release cycle: `go test -count=1 ./...`
  (7 packages PASS), `gofmt -l .` clean, `go vet ./...` 0 issues,
  `golangci-lint run ./...` 0 issues, `go build` succeeds (`rmp --version` reports
  `1.11.0`), and `python3 tests/run_tests.py` reports **42/42** (100 %).

### Known Issues

One SPEC-vs-code divergence remains open and is unaffected by this release. It does
not affect runtime behaviour and is tracked as a `spec` / `tech-debt` follow-up for
a future `specification-manager` pass:

- `SPEC/COMMANDS.md` documents the `audit stats` JSON keys `operations_count`,
  `entity_type_count`, `first_entry`, `last_entry` and a `period.{since,until}`
  block; the implementation emits `by_operation`, `by_entity_type`,
  `first_entry_at`, `last_entry_at`, `total_entries` with no `period` object.

[1.11.0]: https://github.com/FlavioCFOliveira/Groadmap/compare/v1.10.0...v1.11.0

## [1.10.0] - 2026-06-16

A feature and reliability release. It introduces a required, human-readable
**sprint title** and a unique **sprint execution-order** field; sharpens the
read-only `rmp web` interface (never-stale responses, a shared sprint
presentation, preserved free-text line breaks, and a hardened HTTP server);
surfaces GoGraph query notifications as diagnostics; and lands a 32-finding
reliability/spec-conformance audit and a 23-finding security audit, each with a
permanent regression gate. The knowledge-graph engine GoGraph is upgraded
`v0.2.0` → `v0.3.2`. Under Semantic Versioning 2.0.0 this is a **MINOR** release:
all changes are additive or corrective and remain backward compatible with
`v1.9.1`, with the single migration-bearing exception that `sprint create` now
requires `--title` (see Changed and Upgrade Notes). The database schema advances
to `1.8.0` through two automatic, idempotent migrations; existing installations
upgrade transparently on first run.

### Added

- **Required sprint title** — sprints now carry a human-readable title in
  addition to their description, so a sprint is identifiable at a glance in
  listings and stand-ups. `sprint create` requires `-t/--title` (max 255
  characters); `sprint update` accepts an optional `-t/--title`. The schema adds
  a `title TEXT NOT NULL CHECK(length(title) <= 255)` column (migration to schema
  `1.7.0`, backfilling existing sprints as `Sprint <id>`). `sprint show` output
  gains a `sprint_title` field. Specified across `SPEC/MODELS.md`,
  `SPEC/DATABASE.md`, `SPEC/COMMANDS.md`, `SPEC/DATA_FORMATS.md`, and
  `SPEC/VERSION.md`.
- **Unique sprint execution-order field** — every sprint carries a unique,
  positive execution order. `sprint create` accepts an optional `--order` (auto-
  assigned to `MAX+1` when omitted); `sprint update` may edit it while the sprint
  is `PENDING` or `OPEN` and rejects edits on a `CLOSED` sprint (exit 6). The
  schema adds `order_index INTEGER NOT NULL CHECK(order_index > 0)` plus a unique
  index (migration to schema `1.8.0`, deterministically backfilling `1..N` by
  creation order). Order collisions map to exit 5. `sprint get`/`list` expose the
  `order` field. Specified across `SPEC/MODELS.md`, `SPEC/DATABASE.md`,
  `SPEC/STATE_MACHINE.md`, `SPEC/COMMANDS.md`, `SPEC/HELP.md`,
  `SPEC/DATA_FORMATS.md`, `SPEC/WEB.md`, and `SPEC/VERSION.md`.
- **Graph query notifications as diagnostics** — `rmp graph query`/`search` now
  print each GoGraph query notification (for example the Neo4j-compatible
  `CartesianProductWarning` for a disconnected multi-pattern `MATCH`) as a
  plain-text line to stderr in the form `<Severity> <Code>: <Description>`. The
  stdout success JSON and exit codes are unchanged, so JSON-parsing consumers are
  unaffected. Specified in `SPEC/GRAPH.md`.

### Changed

- **`sprint create` now requires `--title`** — a previously non-existent flag is
  now mandatory on `sprint create`. Scripts that create sprints must pass
  `-t/--title`; calls without it fail with exit 6
  (`required parameter missing: --title`). This is the only backward-incompatible
  command-line change in the release; see Upgrade Notes.
- **Unified sprint presentation in `rmp web`** — a shared `{{sprintDetail}}`
  sub-template renders the full sprint block (completion summary, metadata
  datagrid, and member-task table) identically on the sprint page and the Actual
  tab of the sprints page, so the two views can no longer diverge. The CLI
  `sprint show` report and the web summary now share
  `CategorizeTaskStatus`/`CalculateSprintSummary`/`CompletionPercentage`, so their
  figures are guaranteed consistent. Specified in `SPEC/WEB.md`.
- **GoGraph upgraded `v0.2.0` → `v0.3.2`** — the engine behind `rmp graph` and the
  read-only graph page of `rmp web` adopts upstream robustness, security, Cypher,
  and durability hardening. The release line is API-additive over `v0.2.0`; no
  consumed exported identifier was removed or renamed. v0.3.2 specifically fixes a
  recovery panic present in v0.3.0/v0.3.1 when reopening a `v0.2.0`-written store,
  which is why the pin targets v0.3.2. The indirect `golang.org/x/sys` hash is
  refreshed and the toolchain directive is `go1.26.4`. Specified across
  `SPEC/BUILD.md`, `SPEC/GRAPH.md`, and `SPEC/ARCHITECTURE.md`.

### Fixed

#### Reliability and SPEC conformance (audit findings #39–#63)

- **Concurrent graph-write data loss (#39, CRITICAL)** — `rmp graph` writes now
  take an exclusive, non-blocking file lock for the whole write (open → commit →
  checkpoint → WAL-truncate). Two concurrent writers could otherwise interleave so
  one writer's snapshot checkpoint overwrote the other's committed-but-unseen
  write and then truncated the WAL that still held it, silently losing an
  acknowledged write. Contention now surfaces as exit 1.
- **Per-connection PRAGMAs (#41) and version comparison (#42)** — `foreign_keys`
  and `busy_timeout` are now carried in the SQLite DSN so every pooled connection
  applies them (a one-shot `Exec` had left the second pooled connection with
  `foreign_keys=OFF`, silently disabling `ON DELETE CASCADE`). Migration gating now
  compares versions numerically, so `1.9.0` versus `1.10.0` orders correctly and
  migrations are no longer skipped once a component reaches two digits.
- **Read-only web database access (#43)** — `rmp web` opens roadmap databases with
  `query_only` and without running migrations, so a mere page view can never
  rewrite a stale-schema `project.db`.
- **Task-command correctness (#44–#46, #48)** — `task get`, `task priority`, and
  `task severity` fail fast with exit 4 on unknown IDs (no phantom audit rows,
  no partial mutation in a mixed batch); out-of-range priority/severity returns
  exit 6; a no-field `task edit` is a successful no-op.
- **Sprint task management (#40, #47, #49, #50)** — `sprint remove-tasks` is scoped
  to the named sprint (membership-checked, exit 6 otherwise), resets reverted tasks
  to `BACKLOG` clearing their lifecycle timestamps and completion summary, and
  compacts remaining positions to a contiguous sequence; `move-to` clamps an
  out-of-range position to the end.
- **State-machine and empty-list contracts (#53, #55)** — the `DOING → SPRINT`
  manual transition is forbidden (SPRINT is set exclusively by
  `sprint add-tasks`); empty sprint and audit lists marshal to `[]`, never `null`.
- **SPEC-verbatim messages and exit codes (#54, #58, #59, #60)** — required-
  parameter and roadmap-name error messages match the SPEC canonical text exactly;
  an int64-overflowing all-digit ID is a range failure (exit 6); the data
  directory's `0700` permission is re-applied and verified on every layout
  migration.
- **Global help generated from the registry (#51)** — `rmp --help` builds its
  command list from the single command registry instead of a hardcoded block that
  had silently dropped the `web` command.
- **Atomic sprint add/move-task audit (#65–#67)** — `AddTasksToSprint` and
  `MoveTasksBetweenSprints` write their audit rows inside the same transaction as
  the membership change; sprint capacity is enforced inside the transaction,
  closing a TOCTOU window. `DeleteSprint` and `RemoveTasksFromSprint` run their
  multi-statement mutations in a single transaction so task status and membership
  can never diverge.
- **Idempotent migrations (#68)** — `ALTER TABLE ADD COLUMN` migrations are guarded
  by a `pragma_table_info` column-existence check.
- **Audit catalogue and help cleanup** — the unused `TASK_TYPE_CHANGE` audit
  operation is removed (a task type change is recorded as `TASK_UPDATE`); the
  `audit list --operation` help, SPEC, and code now agree.

### Security (audit findings #64–#87)

- **`rmp web` server hardening (#69–#71, #73, #76)** — added `WriteTimeout` (30 s)
  and `IdleTimeout` (120 s) to mitigate slowloris-style denial of service; `/static/`
  directory requests return 404 (no embedded-tree disclosure); a strict security-
  header set (Content-Security-Policy, `X-Content-Type-Options: nosniff`,
  `X-Frame-Options: DENY`, `Referrer-Policy: same-origin`) is applied to every
  response; `/graph/data` emits HTML-safe JSON; the default bind host is now
  `127.0.0.1`, and a non-loopback bind prints a network-exposure warning to stderr.
- **Never serve stale data** — `Cache-Control: no-store` is set on every data-
  derived response (all dynamic pages, the `/graph/data` endpoint, and data-state-
  dependent error responses) at the single outermost middleware choke point, so no
  client or intermediary cache can re-present a database/store state that has since
  changed. Immutable `/static/` assets stay cacheable.
- **Symlink following refused (#72, #74, #75)** — the data directory, roadmap
  directories, and the legacy-layout migration are guarded by an `Lstat` symlink
  check, so a pre-placed symlink can no longer redirect a `project.db` write or a
  `0700` `chmod` outside `~/.roadmaps`.
- **Bounded results and secure file permissions (#64, #77, #78)** — `GetAuditEntries`
  hard-caps its result set; a new `project.db` is created with
  `O_CREATE|O_EXCL` mode `0600` before `sql.Open`, eliminating the umask-derived
  world-readable window, and the `-wal`/`-shm` sidecars are `chmod`-ed to `0600`.
- **Input validation hardening (#82–#87)** — CLI free-text inputs reject ASCII
  control characters (except TAB/LF/CR), DEL, and Unicode bidirectional/format code
  points, blocking terminal-escape injection and Trojan Source (CVE-2021-42574);
  specialist names containing the list-separator comma are rejected; audit IDs,
  `--entity-id`, `--limit`, sprint `--max-tasks`, and sprint `move-to` positions are
  bounded.
- **Read-only graph guard-rail rejects DDL (#79, #80)** — the `query`/`search`
  guard-rail rejects `CREATE`/`DROP INDEX|CONSTRAINT` using a case- and whitespace-
  insensitive matcher on the literal-masked query string (GoGraph's own check was
  case/whitespace-sensitive and bypassable). DDL keywords inside string literals are
  not misclassified, so legitimate read queries and the knowledge-graph memory store
  still pass.

### Documentation

- `CLAUDE.md` gained "Separation of Responsibilities", prioritization, and
  "Knowledge Graph as Memory" working principles (internal, contributor-facing).
- `SPEC/IMPLEMENTATION.md` removed an unimplemented "Connection Caching" section
  so the specification reflects the real code (#63); four further SPEC-vs-code
  contradictions were reconciled (#56, #61, #62).
- `DOCS/commands/sprint.md` and `DOCS/commands/audit.md` synced with the new
  `--title`/`--order` flags and the trimmed audit-operation catalogue.

### Tests

- New E2E suites: `tests/test_40_graph_notifications.py`,
  `tests/test_41_graph_concurrency_input.py`,
  `tests/test_42_security_audit.py` (8 standing defense assertions plus 15 finding
  regression probes for #64–#87), and `tests/test_43_sprint_order_field.py`.
- The full battery is green: `go test -count=1 ./...` (7 packages PASS),
  `gofmt -l .` clean, `go vet ./...` 0 issues, `golangci-lint run ./...` 0 issues,
  `go build` succeeds, and `python3 tests/run_tests.py` reports **42/42** (100 %).

### Known Issues

One SPEC-vs-code divergence remains open and is unaffected by this release. It does
not affect runtime behaviour and is tracked as a `spec` / `tech-debt` follow-up for
a future `specification-manager` pass:

- `SPEC/COMMANDS.md` documents the `audit stats` JSON keys `operations_count`,
  `entity_type_count`, `first_entry`, `last_entry` and a `period.{since,until}`
  block; the implementation emits `by_operation`, `by_entity_type`,
  `first_entry_at`, `last_entry_at`, `total_entries` with no `period` object.

[1.10.0]: https://github.com/FlavioCFOliveira/Groadmap/compare/v1.9.1...v1.10.0

## [1.9.1] - 2026-06-05

Hardens the `rmp graph` knowledge-graph store by upgrading its backing engine,
GoGraph, from `v0.1.0` to `v0.2.0`. The upgrade is a drop-in dependency change:
no `rmp` command, flag, JSON output, exit code, on-disk graph format, or database
schema is altered, and no `rmp` source change is required. A v0.2.0 usage
evaluation confirmed that the existing consumers (`internal/commands/graph.go`
and `internal/web/data.go`) are source-compatible, and the only behavioural
change that reaches Groadmap strengthens existing error handling. Under Semantic
Versioning 2.0.0 this is a **PATCH** release, fully backward compatible with
`v1.9.0`. The database schema version is unchanged at `1.6.0`, so existing
installations require no migration.

### Changed

- **`rmp graph` store hardened via GoGraph `v0.1.0` → `v0.2.0`** — the
  knowledge-graph store that backs the `graph` command family is upgraded to
  GoGraph `v0.2.0`, a reliability, ACID, and durability hardening release. The
  consumed surface (`store/recovery`, `store/wal`, `store/txn`, `store/snapshot`,
  `cypher`, `graph/lpg`, `graph/csr`) is unchanged at the API level; the
  exact-tag pin in `go.mod` moves to `v0.2.0` and the indirect
  `golang.org/x/exp` hash is refreshed. Specified across `SPEC/BUILD.md`,
  `SPEC/GRAPH.md`, and `SPEC/ARCHITECTURE.md`, all reconciled to the `v0.2.0`
  pin.

### Fixed

- **Fail-stop on genuine graph-store corruption** — `recovery.Open`, used by
  both `rmp graph` and the read-only `rmp web` graph page, now returns a clean
  error on genuine write-ahead-log corruption (CRC mismatch or unsupported
  record version) instead of the `v0.1.0` behaviour of swallowing it and risking
  further appends onto a damaged store. A benign crash-truncated WAL tail still
  recovers cleanly, so the change only tightens the corruption path and leaves
  the normal open path unaffected. Inherited crash-durability ordering fixes from
  GoGraph also apply: the snapshot writer `fsync`s its staging directory before
  the publish rename, autocommit writes are made durable before they become
  visible, and the snapshot manifest now records the directed/multigraph shape so
  a simple graph cannot silently become a multigraph after a reopen.

### Security

- **Two Go standard-library vulnerabilities resolved** — the GoGraph `v0.2.0`
  upgrade pulls in the `go1.26.4` toolchain, which resolves **GO-2026-5039**
  (`net/textproto`) and **GO-2026-5037** (`crypto/x509`), both reachable through
  the dependency. `govulncheck ./...` was run against the upgraded module and
  reports **"No vulnerabilities found."**

### Documentation

- **Regression Prevention principle** — `CLAUDE.md` gains a "Regression
  Prevention" working principle. This is an internal, contributor-facing
  governance change only, with no code, CLI, or runtime impact.

### Known Issues

One SPEC-vs-code divergence remains open and is unaffected by this release. It
does not affect runtime behaviour and is tracked as a `spec` / `tech-debt`
follow-up for a future `specification-manager` pass:

- `SPEC/COMMANDS.md` documents the `audit stats` JSON keys `operations_count`,
  `entity_type_count`, `first_entry`, `last_entry` and a `period.{since,until}`
  block; the implementation emits `by_operation`, `by_entity_type`,
  `first_entry_at`, `last_entry_at`, `total_entries` with no `period` object.

[1.9.1]: https://github.com/FlavioCFOliveira/Groadmap/compare/v1.9.0...v1.9.1

## [1.9.0] - 2026-06-03

Redesigns the read-only `rmp web` interface and restructures its navigation. The
web UI is rebuilt on a shared Tabler-based layout with a D3.js knowledge-graph
viewer (replacing the previous Cytoscape.js renderer), and the roadmap view is
split into a dedicated Sprints landing page and a separate Tasks page served from
a new `/roadmaps/{name}/tasks` endpoint. Authored line breaks in sprint and task
free-text are now preserved verbatim. Every change is additive or
presentation-only: the `rmp` CLI remains the sole write path, the read-only
contract is unchanged, and there are no CLI, JSON output, exit-code, or database
schema changes. Under Semantic Versioning 2.0.0 this is a **MINOR** release, fully
backward compatible with `v1.8.2`. The database schema version is unchanged at
`1.6.0`.

### Added

- **Dedicated sprint page** — a new read-only page at
  `/roadmaps/{name}/sprints/{id}` presents a single sprint and its member tasks.
  The id is validated in the handler; an unknown or non-integer id returns HTTP
  `404`. Specified in `SPEC/WEB.md` (Routes and Pages).
- **Separate Tasks endpoint** — the roadmap view is split into two pages. The
  landing page (`/roadmaps/{name}`) is now the Sprints page (three sprint tabs,
  the current/`OPEN` sprint expanded by default), and a new
  `/roadmaps/{name}/tasks` endpoint serves the full task list with a per-row
  read-only detail modal. The sidebar links Sprints to `/roadmaps/{name}` and
  Tasks to `/roadmaps/{name}/tasks`. Both endpoints answer `GET`/`HEAD` only and
  keep the existing roadmap-name 404 path guard.

### Changed

- **Read-only web UI redesigned on a shared Tabler layout** — `index`, the
  roadmap pages, and the graph page now extend a single shared base layout
  (HTML skeleton, Tabler-based navbar and shell, favicon, vendored CSS and
  fonts), removing the per-page duplicated boilerplate. The vendored asset set is
  updated accordingly: the Cytoscape.js bundle is removed and a new vendor bundle
  (D3 with d3-sankey, the Inter web font, the Tabler UI framework and Tabler
  Icons, and the favicon) is embedded with `go:embed`, each bundle's licence
  recorded in `vendor/LICENSES.md`. The interface remains fully self-contained
  and renders offline; the server makes no outbound request.
- **Knowledge-graph viewer rebuilt on D3.js** — the graph renderer is
  reimplemented in D3.js, replacing Cytoscape.js. A force-directed layout is the
  default, with the D3 "Networks" gallery layouts (including the d3-sankey flow
  layout) selectable from a dropdown. Graph data is fetched once and re-rendered
  in memory on layout change, with no re-fetch (`SPEC/WEB.md` FR7, AC10).
- **Authored line breaks preserved in sprint and task free-text** — sprint
  descriptions and task long-text now retain their authored newlines instead of
  collapsing them under HTML's default whitespace handling. A shared `pre-wrap`
  stylesheet rule (`white-space: pre-wrap; word-break: break-word;
  overflow-wrap: anywhere`) covers both the task detail modal and sprint
  descriptions across the Sprints page and the sprint detail page. Output remains
  `html/template`-escaped; no raw HTML is introduced.
- **Project governance** — `CLAUDE.md` gains a "Core Working Principles" section
  (Ask-Never-Assume, Never-Guess, Measure-to-Decide, Production-Grade-by-Default,
  Self-Contained Development, and the Specify -> Implement -> Test -> Document
  workflow), reinforced across the Decision Matrix and Anti-Patterns sections.
  Documentation and process only; no code or SPEC impact.

### Tests

- Web E2E suite extended for the redesigned UI: the shared layout chrome, the new
  sprint page (valid id and 404 paths), the D3 graph assets, the Sprints/Tasks
  split, the Tasks page with HTML escaping, the new sidebar links, and the
  verbatim survival of multi-line sprint and task free-text in the served HTML.
- New Go unit tests cover the shared layout rendering and the sprint page
  (`internal/web/layout_test.go`, `internal/web/sprint_test.go`); `web_test.go`
  is updated for the D3 asset set and the new routes.
- All validation gates pass against the freshly built binary (fmt / vet / test
  under the race detector / build / lint clean).

[1.9.0]: https://github.com/FlavioCFOliveira/Groadmap/compare/v1.8.2...v1.9.0

## [1.8.2] - 2026-06-03

Corrects a silent result-truncation defect in large multi-task fetches and
activates a query-caching optimisation that was specified but dormant. Both
changes are backward-compatible bug fixes: existing commands now return the
complete data they were always meant to return, and a mandated internal
optimisation finally runs. No new commands, flags, JSON output fields, exit
codes, or database schema changes, so this is a **PATCH** release fully
compatible with `v1.8.1`. The database schema version is unchanged at `1.6.0`.

### Fixed

- **Large task fetches and batch updates no longer truncate to the first 1000
  ids** — multi-id task operations built a single `WHERE id IN (...)` clause and
  passed the id count through `normalizeSize`, which caps at 1000. Result sets
  with more than 1000 matching tasks (for example `task list` over a large
  roadmap) were silently truncated to the first 1000 rows, and batch status,
  priority, and sprint-membership updates could miss tasks beyond the cap. Every
  multi-id path now sorts a copy of the id set and chunks it through the
  `BatchProcessor` (`ProcessChunks` / `ProcessChunksWithResult`), so results are
  complete and each generated statement stays within SQLite's per-statement
  variable limit. The caller's slice is never mutated, and chunks are processed
  in deterministic id order.
- **Query cache reconciled with the real schema and activated** — the
  `QueryCache` templates referenced a fictional schema (columns that never
  existed in the `tasks` table), so the cached query plans could not be used and
  the optimisation mandated by `SPEC/IMPLEMENTATION.md` (§ Query Caching) was
  effectively dead. The templates are now generated from a single
  `buildTemplates` source of truth shared by the pre-generation and on-demand
  paths, byte-identical in semantics to the real production queries (full task
  projection with dependency columns, subtask count, and the `ORDER BY t.id`
  tail). The cache and batch path are now genuinely active, so repeated batch
  operations reuse prepared query plans instead of rebuilding them.

### Performance

- **Repeated batch task operations reuse cached query plans** — with the query
  cache reconciled and activated (see Fixed), `GetTasks` and the batch
  status/priority/sprint-membership updates now fetch a cached, chunk-sized
  template per operation instead of formatting a fresh SQL string on every call.
  The optimisation is internal and changes no observable output; it reduces
  per-call query construction on hot batch paths.

### Removed

- **Dead code in `internal/db` and `internal/commands`** — removed ten unused
  `internal/db` functions (parent/subtask, task-dependency, and max-position
  helpers superseded by current code paths) and the unused `HandleBacklog` and
  `HandleGraph` command wrappers (command dispatch already routes through the
  central registry). No behaviour change; these paths were unreachable.

### Tests

- **Nine dormant E2E suites revived and a dormancy guard added** — nine
  `tests/test_*.py` files existed on disk but were never registered in
  `tests/run_tests.py`, so they never ran and gave a false sense of coverage.
  All nine are now registered, and a new `assert_no_dormant_modules()` guard
  fails the run fast if any `tests/test_*.py` is left unregistered, preventing
  the gap from silently returning. The registered E2E suite grows from 27 to 37
  modules; all 37 pass (100 %) against the freshly built binary.
- **New `task list --created-since` / `--until` coverage** — added
  `tests/test_38_task_list_date_filters.py` exercising the date-range filters on
  `task list`. Two stale tests targeting non-existent features were removed.
- **Web-server coverage is now measurable** — the web server now tears down
  gracefully on `SIGTERM`, so coverage counters flush on shutdown. New
  `internal/web` unit tests (`data_test.go`, `handlers_test.go`,
  `server_test.go`) and new `internal/db` tests (`batch_test.go`,
  `query_cache_test.go`) accompany the fixes above.

### Tooling

- **New coverage targets** — `make cover` reports unit-test coverage, and
  `make cover-full` builds an instrumented binary, drives it through the E2E
  suite, and merges the result with unit coverage to report the real exercised
  command surface. Merged coverage for this release is **83.9 %**.

[1.8.2]: https://github.com/FlavioCFOliveira/Groadmap/compare/v1.8.1...v1.8.2

## [1.8.1] - 2026-06-03

Fixes a rendering defect in the `rmp web` knowledge-graph page introduced with
the web interface in `v1.8.0`. The page rendered the empty-state overlay on top
of a populated knowledge graph, hiding the graph from view. This is a
backward-compatible bug fix that restores the behaviour already specified in
`SPEC/WEB.md` (§ Empty graph). No new features, and no API, exit-code, or schema
changes, so this is a PATCH release fully compatible with `v1.8.0`.

### Fixed

- **`rmp web` graph page now renders the knowledge graph** — the
  `/roadmaps/{name}/graph` page no longer paints the empty-state overlay over a
  populated graph. Root cause: the `.graph-empty { display: flex }` class rule
  outranked the user-agent `[hidden] { display: none }` rule on specificity, so
  the `hidden` empty-state overlay (`position: absolute; inset: 0;` with an
  opaque background) was always painted on top of the Cytoscape canvas, hiding
  the graph that had in fact initialised correctly underneath. The fix adds a
  global `[hidden] { display: none !important; }` reset to
  `internal/web/static/style.css`, so the `hidden` attribute always wins over
  component `display` rules. The empty-graph state now appears only when the
  graph is genuinely empty, as specified in `SPEC/WEB.md` (§ Empty graph).

### Tests

- Added the regression test `TestEmbeddedCSS_HiddenAttributeWins` in
  `internal/web/web_test.go`, which asserts the embedded `style.css` carries the
  global `[hidden] { display: none !important }` rule so the defect cannot
  silently return (no browser required).
- E2E: 24/24 pass (100 % success rate) against the freshly built binary.

[1.8.1]: https://github.com/FlavioCFOliveira/Groadmap/compare/v1.8.0...v1.8.1

## [1.8.0] - 2026-06-03

Adds the read-only `rmp web` interface and aligns the CLI exit-code mapping with
the canonical `SPEC/ARCHITECTURE.md` contract. Both changes are additive or
corrective: the web interface is a new command and the exit-code change only
affects error paths the SPEC already defined. No existing JSON output schema
changes, so this remains backward compatible with `v1.7.0`.

### Added

- **`rmp web` command** — a read-only, self-contained, mobile-first web
  interface for browsing every roadmap under `~/.roadmaps/`, its tasks and
  sprints, and an interactive knowledge-graph visualisation. Specified in
  `SPEC/WEB.md`.
  - Serves server-rendered HTML and a JSON graph-data endpoint over the Go
    standard-library `net/http`; routes answer `GET`/`HEAD` only (any other
    method returns HTTP `405`).
  - Routes: roadmap index (`/`), roadmap detail (`/roadmaps/{name}`),
    knowledge-graph page (`/roadmaps/{name}/graph`), graph data
    (`/roadmaps/{name}/graph/data`), and embedded static assets (`/static/...`).
    Roadmap names from the URL are validated before any path is built; an
    invalid or unknown name returns HTTP `404`.
  - **Self-contained** — every asset (HTML templates, stylesheet, all client
    JavaScript including the vendored Cytoscape.js graph library, favicon) is
    embedded with `go:embed`; the interface renders fully offline and the
    server makes no outbound request.
  - **Read-only** — exposes no route that creates, edits, or deletes data; the
    graph store is opened read-only and a web read never triggers a checkpoint
    or write-ahead-log truncation. The `rmp` CLI remains the sole write path.
  - **Loopback by default** — binds `127.0.0.1:8787`; a non-loopback bind
    (`--host 0.0.0.0`) is an explicit opt-in. When `--port` is omitted and the
    default port is in use, the server falls back to an OS-chosen ephemeral
    port so it still starts.
  - Flags: `--host`, `--port`, `--no-open`, and `-h`/`--help`. The process is
    long-lived: `SIGINT`/`SIGTERM` shut it down gracefully (exit 0). It is the
    one command exempt from the always-required-roadmap rule and accepts no
    `-r`/`--roadmap` flag and no subcommands.

### Fixed

- **CLI exit-code mapping aligned with `SPEC/ARCHITECTURE.md`** —
  `ErrInvalidInput` now maps to exit `2` (misuse: unknown flags and
  subcommands, malformed or non-numeric IDs), while value, range, enum, date,
  state-transition and business-rule validations are reclassified to
  `ErrValidation` so they remain exit `6` (invalid data). This resolves the
  first item under the `v1.7.0` "Known Issues" (the `ErrInvalidInput`
  exit-code divergence).

### Tests

- E2E: 24/24 pass (100 % success rate) against the freshly built binary,
  including the new `tests/test_35_web_interface.py` suite covering the server,
  every route and method, the read-only guarantee, path-traversal validation,
  and graceful shutdown.
- Go unit tests green across all packages (fmt / vet / test / build / lint
  clean), including the new `internal/web` package tests.

[1.8.0]: https://github.com/FlavioCFOliveira/Groadmap/compare/v1.7.0...v1.8.0

## [1.7.0] - 2026-06-02

Feature release. Introduces the `rmp graph` command family: a per-roadmap
knowledge graph backed by the external GoGraph engine, accessed through Cypher
and exposed via five guard-railed subcommands (`create`, `query`, `update`,
`delete`, `search`). Each write is made durable through a synchronous
checkpoint that snapshots the committed state and truncates the write-ahead log
before the process exits. The graph is an additive capability: the existing CLI
surface, exit codes, and all JSON output schemas remain fully backward
compatible with `v1.6.0`, so this is a MINOR release under SemVer.

### Added

- **`rmp graph` command family** — a per-roadmap knowledge graph for recording
  and querying the project's elements and their relationships. Specified in
  `SPEC/GRAPH.md`. Five subcommands, each accepting Cypher via `--query` or
  standard input:
  - `graph create` — execute write Cypher that adds nodes and edges.
  - `graph query` — execute read Cypher and return `columns`/`rows` as JSON.
  - `graph update` — execute write Cypher that modifies existing elements.
  - `graph delete` — execute write Cypher that removes elements; deletions are
    durable tombstones that survive store reopen.
  - `graph search` — execute read Cypher tailored to lookup/traversal queries.
- **Guard-rail validation** — every subcommand validates that the supplied
  Cypher matches its operation class (read vs. write) before execution, so a
  read subcommand cannot mutate the graph and a write subcommand cannot be used
  to bypass the intended access pattern.
- **Cypher input precedence** — each subcommand reads its query from the
  `--query` flag when present, otherwise from standard input, enabling both
  inline invocation and piped/heredoc usage.
- **Synchronous checkpoint on write** — after a write subcommand commits its
  transaction durably, and before the process exits, the implementation
  produces a self-sufficient on-disk snapshot of the committed graph state and
  truncates the write-ahead log within the same invocation. This bounds WAL
  growth and keeps recovery cost proportional to the live graph size rather
  than to the total history of writes. Read subcommands never checkpoint.
- **Per-roadmap graph store** — each roadmap owns one graph, persisted under
  `~/.roadmaps/<name>/graph/`, independent of the roadmap's `project.db`. Graph
  operations never read or write the SQLite database.
- **Multigraph support** — parallel edges between the same pair of nodes are
  supported, allowing multiple distinct relationships to coexist.

### Changed

- **Go toolchain directive**: `go.mod` raised from `go 1.26.2` to `go 1.26.4`.
  CI and release workflows derive the Go version from `go.mod` via
  `go-version-file`, so no workflow edit was required.
- **`SPEC/VERSION.md` `Current Version` table**: corrected the stale
  Application entry (was `v1.2.1`) to reflect the real state
  (Application `v1.7.0`, Database Schema `v1.6.0`), and updated the illustrative
  `const version` snippet to match.

### Dependencies

- **GoGraph** added as a direct dependency, pinned at the exact tag `v0.1.0`
  (a pre-1.0 release consumed directly via `go get`, with no pseudo-version).
  GoGraph provides the labelled property graph, the Cypher engine, the durable
  on-disk store, durable node tombstones (deletes survive reopen), and
  multigraph parallel edges that back the `rmp graph` command.

### Tests

- Go unit tests: 6 packages, all green (fmt / vet / test / build / lint clean).
- E2E: 23/23 pass (100 % success rate) against the freshly built `v1.7.0`
  binary on the Go 1.26.4 toolchain.
- Two new E2E suites added for the graph command:
  - `tests/test_33_graph_checkpoint.py` — verifies the synchronous
    snapshot-and-WAL-truncate checkpoint contract on every write.
  - `tests/test_34_graph_realistic_usage.py` — exercises 219 graph calls in a
    realistic modelling scenario, including multigraph parallel edges.

### Known Issues

The two SPEC-vs-code divergences carried forward from prior releases remain
open and are unaffected by this release:

1. **Exit-code mapping for `ErrInvalidInput`** — `SPEC/ARCHITECTURE.md`
   documents exit code `2`; the implementation uses `ExitInvalidData = 6`.
2. **`audit stats` JSON keys** — `SPEC/COMMANDS.md` documents one set of keys;
   the implementation emits a different (stable) set.

Both are tracked as `spec` / `tech-debt` GitHub issues and will be resolved by
a `specification-manager` pass in a future release.

[1.7.0]: https://github.com/FlavioCFOliveira/Groadmap/compare/v1.6.0...v1.7.0

## [1.6.0] - 2026-06-01

Maintenance release. Updates the Go toolchain directive to `1.26.2`, upgrades
all GitHub Actions to their latest patch releases, and bumps transitive Go
module dependencies. Removes the stale Windows binary references from the
release workflow body (Windows builds were dropped in v1.5.0 when GoGraph's
`syscall.Kill` dependency made cross-compilation to Windows infeasible). No
new features, no breaking changes; the public CLI surface, exit codes, and
all JSON output schemas remain fully backward compatible with `v1.5.0`.

### Changed

- **Go toolchain directive**: `go.mod` raised from `go 1.26` to `go 1.26.2`.
- **GitHub Actions — `actions/checkout`**: v6 → v6.0.2.
- **GitHub Actions — `actions/setup-go`**: v6.3.0 → v6.4.0.
- **GitHub Actions — `actions/upload-artifact`**: v7 → v7.0.1.
- **GitHub Actions — `actions/download-artifact`**: v7/v8 → v8.0.1
  (unified to a single version across `ci.yml` and `release.yml`).
- **GitHub Actions — `golangci/golangci-lint-action`**: v8 → v9.2.1.
- **GitHub Actions — `codecov/codecov-action`**: v5.5.3 → v6.0.1.
- **GitHub Actions — `softprops/action-gh-release`**: v2.6.1 → v3.0.0.
- **Go module `google/go-cmp`**: v0.6.0 → v0.7.0 (indirect).
- **Go module `golang.org/x/text`**: v0.22.0 → v0.37.0 (indirect).
- **Go module `modernc.org/cc/v4`**: v4.28.2 → v4.28.4 (indirect).
- **Go module `modernc.org/ccgo/v4`**: v4.34.2 → v4.34.4 (indirect).
- **Release workflow body**: stale Windows binary download links removed
  from the `dev-release` step; Windows targets were already dropped in
  a prior commit due to GoGraph's `syscall.Kill` dependency.

### Tests

- Go unit tests: 6 packages, all green (fmt / vet / test / build / lint clean).
- E2E: 21/21 pass (100 % success rate).
- `gosec` not installed on the release host; security gate skipped and noted
  per project policy. No security-relevant code changes in this release.

### Known Issues

The two SPEC-vs-code divergences flagged in earlier releases remain open and
are unchanged by this release:

- `SPEC/ARCHITECTURE.md` documents `ErrInvalidInput` mapping to exit code `2`;
  the implementation maps `ErrInvalidInput`, `ErrValidation` and
  `ErrFieldTooLarge` to `ExitInvalidData = 6`.
- `SPEC/COMMANDS.md` `audit stats` JSON keys differ from the implementation
  (`by_operation` / `by_entity_type` / `first_entry_at` / `last_entry_at` /
  `total_entries`, no `period` object). Implementation behaviour is stable.

No E2E tests cover `rmp graph` subcommands. Coverage will be added in a
follow-up release.

[1.6.0]: https://github.com/FlavioCFOliveira/Groadmap/compare/v1.5.0...v1.6.0

## [1.5.0] - 2026-06-01

Minor release. Introduces the **`rmp graph` command**: a Cypher-queryable
knowledge graph per roadmap, backed by the GoGraph engine and persisted under
`~/.roadmaps/<name>/graph/`. Adds the **per-roadmap directory layout** with
automatic legacy migration, moving each roadmap's SQLite database from a flat
`~/.roadmaps/<name>.db` file to `~/.roadmaps/<name>/project.db` inside its own
home directory. The AI Agent Contract gains two new registry fields
(`stdin_fallback`, `reads_stdin`), a new `build_knowledge_graph` workflow, and
two new pitfall entries. No breaking changes; the public CLI surface, exit codes
and existing JSON output schemas remain backward compatible with `v1.4.0`.

### Added

- **`rmp graph` command** (`internal/commands/graph.go`,
  `internal/commands/registry_graph.go`): five subcommands backed by the
  GoGraph Cypher engine:
  - `graph create` — executes `CREATE`/`MERGE` queries to add nodes or edges.
  - `graph query` — executes read-only `MATCH ... RETURN` queries.
  - `graph update` — executes `SET`/`REMOVE` queries to mutate existing elements.
  - `graph delete` — executes `DELETE`/`DETACH DELETE` queries to remove elements.
  - `graph search` — executes read-only traversal queries (variable-length paths).
  Each subcommand is a guard rail: it rejects a Cypher query whose operation class
  does not match the subcommand, exiting with code `6` before touching the graph.
  The `--query` flag falls back to reading from standard input when absent.
  The graph store is rooted at `~/.roadmaps/<name>/graph/` (mode `0700`),
  created on first use, and is durable via GoGraph's WAL.
- **Per-roadmap directory layout** (`internal/utils/path.go`): each roadmap is
  now stored under `~/.roadmaps/<name>/` (mode `0700`) with the SQLite database
  at `~/.roadmaps/<name>/project.db` (mode `0600`).
- **Automatic legacy migration** (`internal/utils/migrate.go`):
  `MigrateLegacyLayout` runs at startup and atomically renames any flat
  `~/.roadmaps/<name>.db` file into `~/.roadmaps/<name>/project.db`. The
  migration is idempotent, skips symbolic links and invalid names, and handles
  WAL/SHM sidecars best-effort. An existing `project.db` is never overwritten.
- E2E test `test_32_layout_migration.py`: end-to-end coverage of the migration
  (data preservation, permissions, idempotent re-run, conflict resolution,
  symlink security guard).
- Go unit tests in `internal/utils/migrate_test.go`: happy-path, idempotent
  no-op, conflict, empty home directory recovery, invalid-name skip, and symlink
  guard scenarios.
- AI contract field `stdin_fallback` on `FlagEntry`: projected from registry's
  `Flag.StdinFallback`; omitted when false.
- AI contract field `reads_stdin` on `SubcommandEntry`: projected from registry's
  `Subcommand.ReadsStdin`; omitted when false.
- AI contract workflow `build_knowledge_graph`: a four-step guide for populating
  and querying a roadmap's knowledge graph with Cypher.
- AI contract pitfall `graph_guard_rail_mismatch`: documents the exit-6 guard
  rail and shows the correct subcommand for each operation class.
- AI contract pitfall `graph_missing_query`: documents the stdin-fallback
  behaviour and the failure mode when neither `--query` nor stdin is supplied.
- `SPEC/GRAPH.md` (new): complete specification for the graph command —
  persistence layout, guard-rail rules, Cypher input source precedence, output
  schemas, exit codes, and security model.

### Changed

- Storage layout: roadmap databases moved from `~/.roadmaps/<name>.db` to
  `~/.roadmaps/<name>/project.db`. Existing databases are migrated automatically
  on the first run of any command (other than `--help`, `--version`,
  `--ai-help`). No manual action is required.
- `go.mod`: GoGraph (`github.com/FlavioCFOliveira/GoGraph`) promoted from
  indirect to direct dependency at `v0.0.0-20260601121207-03162239610a`; `go`
  directive raised to `1.26`.
- AI contract tool description updated to mention the Cypher-queryable knowledge
  graph capability (`cmd/rmp/aihelp_wiring.go`).
- `internal/commands/registry.go`: `Flag` gains `StdinFallback bool`;
  `Subcommand` gains `ReadsStdin bool`.
- `internal/commands/registry_data.go`: `graph` family registered in the
  declarative command registry.
- `internal/commands/roadmap.go`: `list` output now reports
  `<name>/project.db` paths; `remove` deletes the whole `<name>/` home
  directory.
- `internal/db/connection.go`: `Open` ensures the roadmap home directory before
  opening `project.db`.
- SPEC updated: `ARCHITECTURE.md`, `COMMANDS.md`, `DATA_FORMATS.md`, `BUILD.md`,
  `HELP.md`, `IMPLEMENTATION.md`, `README.md`, `DATABASE.md`, `DEPLOY.md`,
  `VERSION.md`.

### Tests

- E2E: 21/21 pass (`test_32_layout_migration.py` added; no E2E coverage for
  `rmp graph` subcommands yet — tracked as a follow-up).
- Go unit tests: 6 packages, all green (fmt/vet/test/build/lint clean).

### Known Issues

The two SPEC-vs-code divergences flagged in earlier releases remain open and are
unchanged by this release:

- `SPEC/ARCHITECTURE.md` documents `ErrInvalidInput` mapping to exit code `2`;
  the implementation maps `ErrInvalidInput`, `ErrValidation` and
  `ErrFieldTooLarge` to `ExitInvalidData = 6`.
- `SPEC/COMMANDS.md` `audit stats` JSON keys differ from the implementation
  (`by_operation` / `by_entity_type` / `first_entry_at` / `last_entry_at` /
  `total_entries`, no `period` object). Implementation behaviour is stable.

No E2E tests cover `rmp graph` subcommands in this release. Coverage will be
added in a follow-up release.

[1.5.0]: https://github.com/FlavioCFOliveira/Groadmap/compare/v1.4.0...v1.5.0

## [1.4.0] - 2026-05-25

Minor release. Introduces the **AI Agent Contract**: a machine-readable JSON
description of every command, flag, exit code, JSON output shape, common
workflow and known pitfall, exposed via `rmp --ai-help` and `rmp ai-help`.
The release adds proactive discovery hints (a banner on every `--help` page,
a stderr hint on every error, and an opt-in `AI_AGENT=1` environment-variable
hint) so that AI agents that invoke `rmp` always find the contract entry
point. Internally, command dispatch is now driven by a declarative command
registry, eliminating the long-standing handcrafted switch chains. The
`sprint` description length cap is raised from 500 to 2048 characters. No
breaking changes; the public CLI surface, exit codes and existing JSON
output schemas remain backward compatible with `v1.3.0`.

### Added

- **AI Agent Contract** (`internal/aihelp`): a complete machine-readable
  contract describing every command family, subcommand, flag, alias,
  enum, exit code, JSON output shape, plus canonical `common_workflows`
  and `pitfalls`. The contract is generated from the same registry that
  drives runtime dispatch, so it cannot drift from the binary.
- `rmp --ai-help` global flag and `rmp ai-help` command emit the contract
  to stdout. The flag takes precedence over `--help`, `--version`, `-r`
  and every action flag. Scoping is supported: `rmp task --ai-help`,
  `rmp sprint create --ai-help` and equivalents return the relevant
  contract slice.
- AI-agent discovery banner prepended to every `--help` page (main help
  and every family/subcommand help), pointing agents at `rmp --ai-help`.
- AI-agent stderr hint emitted on the error path
  (`Error: ...` followed by a hint pointing at `rmp --ai-help`).
- Opt-in `AI_AGENT=1` environment-variable mode: when active, the
  discovery hint is the first line written to stderr for the entire
  invocation, with a `sync.Once`-guarded dedup so it appears exactly
  once even when both the env-var path and the error path are involved.
  The hint is intentionally suppressed when the invocation itself is
  serving the contract.
- Declarative **command registry** (`internal/commands/registry*.go`):
  command families, subcommands, aliases, and handlers are now declared
  as data. `cmd/rmp/main.go` dispatches through the registry and the
  AI Agent Contract is generated from the same source.
- E2E test `test_30_aihelp_contract.py`: exhaustive coverage of the
  contract surface (579 lines) including precedence, scoping,
  exit codes, JSON schema invariants and discoverability.
- E2E test `test_31_sprint_description_limit.py`: exhaustive coverage
  of the new sprint description length boundary (178 lines).
- Go unit-test suites for the AI Agent Contract generator, registry,
  banner, hint emission and the `--ai-help` wiring layer.
- `DOCS/commands/ai-help.md`: complete reference page for the AI Agent
  Contract feature.
- README section surfacing `--ai-help` for human discovery.

### Changed

- `sprint` description maximum length raised from **500** to **2048**
  characters (`internal/models/consts.go`, SPEC/DATABASE.md,
  SPEC/MODELS.md). Existing rows are unaffected; only the validator
  upper bound changes. No schema migration required.
- Command family dispatch (`task`, `sprint`, `roadmap`, `audit`,
  `backlog`) now flows through the declarative registry rather than
  per-family switch statements. Public CLI behaviour is unchanged.
- The AI-agent stderr hint replaces the previous silent error path: every
  error message is now followed by `AI agents: run `+"`rmp --ai-help`"+`
  for a machine-readable command contract.` (suppressed when the
  contract itself is being emitted).

### Documentation

- New SPEC pages: SPEC/COMMANDS.md (AI Help section), SPEC/HELP.md
  (banner, error hint, AI_AGENT env var), SPEC/ARCHITECTURE.md
  (contract subsystem), SPEC/DATA_FORMATS.md (contract JSON schema).
- README and `DOCS/commands/` updated to surface the new feature.

### Known Issues

The two SPEC-vs-code divergences flagged in v1.3.0 remain open and are
unchanged by this release:

- `SPEC/ARCHITECTURE.md` documents `ErrInvalidInput` mapping to exit
  code `2`; the implementation maps `ErrInvalidInput`, `ErrValidation`
  and `ErrFieldTooLarge` to `ExitInvalidData = 6`.
- `SPEC/COMMANDS.md` `audit stats` JSON keys differ from the
  implementation (`by_operation` / `by_entity_type` /
  `first_entry_at` / `last_entry_at` / `total_entries`, no `period`
  object). Implementation behaviour is stable and adopted by tooling.

[1.4.0]: https://github.com/FlavioCFOliveira/Groadmap/compare/v1.3.0...v1.4.0

## [1.3.0] - 2026-05-13

Minor release. Adds GNU-style `--flag=value` parsing across every command and
introduces per-subcommand `--help` for the `roadmap`, `task`, `sprint`, `audit`
and `backlog` families. Several internal performance and refactoring passes
reduce SQL round-trips and standardise data-access patterns. Test coverage
grows substantially (E2E and Go unit tests) and the SPEC has been reorganised
for single-responsibility files. No breaking changes; the public CLI surface,
exit codes and JSON output schemas remain backward compatible with `v1.2.1`.

### Added

- GNU-style `--flag=value` syntax is now accepted across all commands, in
  addition to the existing space-separated form.
- Per-subcommand `--help` for every command in the `roadmap`, `task`,
  `sprint`, `audit` and `backlog` families, backed by a shared `hasHelpFlag`
  helper.
- Family help texts now enumerate valid enum values (status, priority, type),
  document previously-omitted flags, distinguish similar listing commands,
  describe their JSON outputs, document conditional flags and workflow rules,
  and list exit codes per command family.
- Go unit tests for `sprint open-tasks`.
- E2E coverage for backlog `list` and `show-next`, task dependency workflows,
  subtask and dependency completion guards, command-alias surface, the
  `4096`-byte field-length boundary, exit codes `127` (unknown command) and
  `130` (SIGINT), `reopen` lifecycle-field clearing, subprocess-level
  parallel `rmp` invocations, JSON schema shape assertions, and
  timing-realistic burndown and velocity scenarios.

### Changed

- The Go source uses the `any` alias instead of `interface{}` across the
  whole project for readability.
- `GetAuditEntries` now accepts an `AuditFilter` struct rather than a long
  positional argument list.
- Position and swap mutations are now executed through `WithTransaction`,
  unifying transactional boundaries for ordering operations.
- Inline status string literals in SQL fragments have been replaced with
  model-backed constants.
- Audit-row inserts have been consolidated into a single `LogAuditTx` helper.
- The `release-notes/` directory and this `CHANGELOG.md` are introduced for
  the first time; future releases will follow the same layout.

### Fixed

- Help texts no longer contain factual errors; wording is standardised across
  families and aligned with the actual runtime behaviour (exit codes,
  required vs optional flags, conditional flags).
- `isLockedError` now uses a structured `errors.As` check instead of
  string matching.
- Update statements emit fields in a deterministic sorted order to make
  generated SQL stable.
- Roadmap-name validation errors are now wrapped in `ErrValidation`.
- Code and SPEC are aligned across the twelve audit findings raised during
  the SPEC v2.0.0 consolidation.
- Lint: replaced the deprecated `reflect.Ptr` with `reflect.Pointer` in
  `flags.go`.

### Performance

- `GetAuditStats` collapsed into a single `GROUP BY` query.
- `GetAuditEntries` query construction uses `strings.Builder` to avoid
  intermediate string allocations.
- Task dependencies are now resolved with `group_concat` to eliminate the
  per-task N+1 query.
- `hasTransitiveDependency` uses a recursive Common Table Expression instead
  of an application-side breadth-first search.
- Subtask and dependency completion guards run as bulk queries inside
  `task_mutate`.
- `AddTasksToSprint` uses a single multi-row `INSERT`.
- `roadmapList` uses `entry.Info()` to skip a per-file `stat` syscall.
- `ValidateIDString` uses `strconv.Atoi` for ID parsing.

### Refactored

- `db.ConnectionCache` and the related `atexit` hooks were removed; nothing
  consumed them and the lifecycle was a source of confusion.
- The retry wrapper around `sql.Open` was dropped (the driver already
  retries lazy connections on first use).
- `ValidateNumericRange` helper added in `internal/utils` for bounded
  integer parsing.
- `ParseCommaSeparatedIDs` helper extracted in `internal/utils`.
- The unused string-match fallback in `handleError` was removed.
- `task_mutate` now reuses the cached `db.Placeholders` lookup.

### Tests

- E2E weak assertions of the form `!= 0` have been replaced with explicit
  exit-code and error-message checks (ten call-sites).
- Python test artefacts (`__pycache__`, `*.pyc`) are now git-ignored.
- New `perfsprint` lint compliance for the `sprint open-tasks` Go tests.

### Documentation

- The `SPEC/` directory has been reorganised into single-responsibility
  files optimised for LLM navigation, with versioning and change-history
  removed in favour of git as the source of truth.
- `SPEC/HELP.md` was refreshed to match the new per-subcommand help
  structure.
- The `.claude/` agent and skill references were updated after the
  project-local skill cleanup.

### Known Issues

Two SPEC-vs-code divergences remain open and are tracked as follow-up
issues so a future `specification-manager` pass can decide how to reconcile
them. Neither divergence affects runtime behaviour:

- `SPEC/ARCHITECTURE.md` documents `ErrInvalidInput` mapping to exit code
  `2`; the implementation in `cmd/rmp/main.go` maps `ErrInvalidInput`,
  `ErrValidation` and `ErrFieldTooLarge` to `ExitInvalidData = 6` and the
  help texts reflect the implementation.
- `SPEC/COMMANDS.md` documents the `audit stats` JSON keys
  `operations_count`, `entity_type_count`, `first_entry`, `last_entry`
  and a `period.{since,until}` block; the implementation emits
  `by_operation`, `by_entity_type`, `first_entry_at`, `last_entry_at`,
  `total_entries` with no `period` object.

[1.3.0]: https://github.com/FlavioCFOliveira/Groadmap/compare/v1.2.1...v1.3.0
