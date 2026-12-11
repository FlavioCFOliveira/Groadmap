# SPEC — Groadmap Technical Specification

This directory contains the authoritative technical specification for Groadmap. The Specification First Policy applies: no implementation without a corresponding SPEC entry. See `CLAUDE.md` (project root) for the policy in full.

The SPEC is unversioned. Git is the source of truth for its evolution — recover any past state via `git log` and `git show`.

---

## 1. Quick-Find Map

| Looking for... | File |
|----------------|------|
| CLI command syntax / flags | `COMMANDS.md` |
| JSON input/output formats | `DATA_FORMATS.md` |
| Help text structure | `HELP.md` |
| Knowledge graph feature (design, persistence, what is and is not checked) | `GRAPH.md` |
| Web interface (`rmp web`, server, pages, graph viz) | `WEB.md` |
| Web roadmap dashboard page / landing (`/roadmaps/{name}`, the four key figures and the type-breakdown donuts of three of them, the current sprint card with its status breakdown, the work-in-progress, highest-severity, recent-activity, and upcoming-sprints card-tables, the empty states, and the one consistent read) | `WEB.md § Roadmap Dashboard Page` |
| Web dashboard chart library (vendored ApexCharts, the Tabler vendors stylesheet, Tabler's chart options, series colours, no toolbar; also the sprint page's progress gauge) | `WEB.md § Dashboard Chart Library` |
| Web dashboard chart data JSON shape (the `dashboard-data` data block) | `DATA_FORMATS.md § Dashboard Chart Data` |
| Web sprint progress chart data JSON shape (the `sprint-progress-data` data block of the sprint page) | `DATA_FORMATS.md § Sprint Progress Chart Data` |
| Web dashboard read statements (the six aggregate and bounded statements, the three reads shared with `rmp stats`, `rmp sprint stats`, and the audit log page, the one read transaction, the fixed statement count) | `DATABASE.md § Dashboard Queries` |
| Web roadmap sprints page (`/roadmaps/{name}/sprints`, sprint tabs Próximos / Actual / Concluídos) | `WEB.md § Roadmap Sprints Page` |
| Web roadmap tasks page (`/roadmaps/{name}/tasks`, one paginated task list in a Tabler card, the card-header filter bar — search, sprint, status and type multi-select dropdowns — the query parameters and their validation, the filter-state cookie and the default filter state, server-side pagination and rows-per-page selector) | `WEB.md § Roadmap Tasks Page` |
| Web tasks-page search text rules (trim by White_Space, Unicode NFC normalisation, simple lowercase fold, applied on the server) | `WEB.md § Roadmap Tasks Page` |
| Web sprint page (`/roadmaps/{name}/sprints/{id}`) | `WEB.md § Roadmap Sprint Page` |
| Web shared sprint-card partial (header, description, task-count footer; used by all three sprints-page tabs) | `WEB.md § Shared Sprint-Card Partial` |
| Web sprint detail sub-template (sprint summary row, metadata datagrid, Sprint progress card and its gauge, member-tasks board; single sprint page only) | `WEB.md § Sprint Detail Sub-Template` |
| Web task page (`/roadmaps/{name}/tasks/{id}`, every task field, the comments timeline, the sprint context card with position and progress, the way back to the tasks page) | `WEB.md § Roadmap Task Page` |
| Web Markdown rendering of the long free-text fields (task requirements, acceptance criteria, completion summary, task and sprint comment bodies, sprint description): the one server-side goldmark renderer, extensions, line breaks, demoted headings, chroma highlighting through the generated, lazily built lexer registry, and its dark stylesheet, link and image rules, raw-HTML omission, the sprint card's non-interactive form, the typography of rendered Markdown (body line height and base block spacing, list markers, heading scale, link colours, the real Inter italic face, the full container width with no maximum line length) | `WEB.md § Markdown Rendering` |
| Date-range filter values (`--created-since`/`--created-until`, `--since`/`--until`): the two accepted forms, the 1970-01-01 through 9999-12-31 range, and the refusal | `DATA_FORMATS.md § Date Filter Values` |
| Web date and time display (the `YYYY-MM-DD HH:mm:ss` form every page shows, in UTC as stored, truncated to the second; the one Go formatter; the `<time datetime>` value; the surfaces it governs and the JSON it leaves in ISO 8601) | `WEB.md § Date and Time Display` |
| Web graph labels sidebar (node-label / edge-type inventory, counts, section totals, highlight, collapse/expand) | `WEB.md § Graph Labels Sidebar` |
| Web graph query bar (editable Cypher query box, Search button, node-limit dropdown) | `WEB.md § Graph Query Bar` |
| Web graph query-bar error handling (the failure classes, the refusal of an `EXPLAIN` or `PROFILE` prefix among them, the order they are decided in, and the boundary against the internal read error) | `WEB.md § Query-Bar Error Handling` |
| Web graph data endpoint `q` / `limit` parameters, limit injection, node/edge extraction | `WEB.md § Graph Data Endpoint` |
| Web graph data endpoint executes writes over HTTP with no authentication (what a `GET` of it can change, and the only access control there is) | `WEB.md § Security and Constraints` |
| Web startup schema migration (automatic, no-input, before serving) | `WEB.md § Startup Schema Migration` |
| `rmp web` command syntax / flags | `COMMANDS.md § Web Interface` |
| Web graph data endpoint JSON shape | `DATA_FORMATS.md § Graph View Data` |
| Self-contained web binary (offline, no CDN, embedded asset categories) | `WEB.md § Self-Contained Deliverable` |
| Responsive / mobile-first web design | `WEB.md § Responsive and Mobile-First Design` |
| Web UI framework (Tabler admin shell, dark theme, inline Tabler Icons SVG icons and the `icon` template helper, Tabler-fidelity rules, card tabs, the record pages' narrow-viewport header actions, constant sidebar-to-content gap, visible keyboard focus on the header back links and sidebar links) | `WEB.md § UI Framework` |
| Web status / priority / severity / task type badge colours (semantic Tabler `bg-*-lt` mapping, including the type badge on the sprint board's cards and in the tasks page's rows, and the count badges of the sprints-page tabs and of the sprint board's columns) | `WEB.md § Status, Priority, and Severity Badge Colours` |
| Web HTTP security headers (CSP, X-Frame-Options, etc.) | `WEB.md § Security Headers` |
| Web HTTP server timeouts (read-header, write, idle) and the graph data endpoint's query time budget | `WEB.md § HTTP Server Timeouts` |
| Vendored web assets / embedded Tabler framework (with its vendors stylesheet), the Tabler Icons SVG files, D3.js (with d3-sankey), and ApexCharts | `BUILD.md § Vendored Web Assets` |
| Free-text control-character constraint (CWE-150 / Trojan Source) | `MODELS.md § Task` (Free-Text Control-Character Constraint) |
| Free-text UTF-8 encoding constraint (only valid UTF-8 is accepted and stored) | `MODELS.md § Task` (Free-Text UTF-8 Encoding Constraint) |
| What Groadmap does not check about a Cypher statement (five silent hazards, each reporting success; the relationship writes and reads the pinned engine is measured to get right; and the list value it refuses) | `GRAPH.md § What Groadmap Does Not Check` |
| Published field name in a validation error message (one name per field, underscored; how it differs from the flag name) | `COMMANDS.md § Published Field Names in Validation Messages` |
| Task commit-hash format (7-64 hexadecimal characters, lowercase on storage, no git invocation) | `MODELS.md § Task` (Commit Hash Constraint) |
| Task commit-hash `CHECK` constraints and why `GLOB` is case-sensitive | `DATABASE.md § Commit Hash Format Constraint` |
| Task commit tracking (`commit_open` / `commit_close`: when each is written, when each is cleared, the asymmetry on reopening) | `STATE_MACHINE.md § Commit Tracking Fields` |
| `task stat` commit flags (`--commit-open` / `--commit-close`), their validation order and errors | `COMMANDS.md § Change Status (stat)` |
| Comment types (the one enum, and the per-entity valid subsets) | `MODELS.md § Comment Type` |
| Task comment / sprint comment models and field constraints | `MODELS.md § Task Comment` and `MODELS.md § Sprint Comment` |
| Comment subcommand syntax / flags (`comment-add`, `comment-list`, `comment-edit`, `comment-remove`) | `COMMANDS.md § Task Comments` and `COMMANDS.md § Sprint Comments` |
| Comment body input via flag or stdin | `COMMANDS.md § Comment Body Input Source and Precedence` |
| Positional argument count of any command, the refusal of an invocation that supplies more than the command declares, and the refusal of an unrecognised flag written between or after the positional arguments | `COMMANDS.md § Positional Arguments` |
| Comment positional argument count, and what the one id identifies on each comment subcommand | `COMMANDS.md § Comment Positional Argument Contract` |
| Comment JSON shape | `DATA_FORMATS.md § Task Comment` and `DATA_FORMATS.md § Sprint Comment` |
| Comment tables, DDL, and cascade rules | `DATABASE.md § task_comments Table` and `DATABASE.md § sprint_comments Table` |
| Web comment presentation (task page Comments card, sprint Comments card) | `WEB.md § Roadmap Task Page` and `WEB.md § Sprint Detail Sub-Template` |
| Sprint `description` semantics (must state the sprint's high-level goal) | `MODELS.md § Sprint Field Constraints` |
| Sprint membership fields (`tasks` as ids, `task_count`, what an empty sprint reports, which reads populate them) | `MODELS.md § Sprint Field Constraints` and `COMMANDS.md § List Sprints` |
| Sprint membership read cost (one grouped read for the whole listing, no query per sprint) | `DATABASE.md § Read the Membership of Many Sprints (Grouped)` |
| Sprint listing order (`sprint list` returns sprints by `order` ascending, the planned execution order) and how the web sprint tabs relate to it | `COMMANDS.md § List Sprints` and `WEB.md § Roadmap Sprints Page` |
| In-sprint task order (`sprint_tasks.position` is unique within a sprint, why the order must be total, and what every write path must do to preserve it) | `DATABASE.md § Position Uniqueness Within a Sprint` |
| In-sprint position density (a sprint holds exactly `0` to `N-1`, why the schema cannot enforce it, every write path that touches `position` and whether it preserves or repairs the run) | `DATABASE.md § Position Density Within a Sprint` |
| Adding a `UNIQUE` index to a populated table (repair before create, why a repair must not read its own writes, the failure surface) | `DATABASE.md § Introducing a Uniqueness Constraint over Existing Rows` |
| Audit result-set cap (`MaxAuditLimit`) | `DATABASE.md § Audit Result Limit` |
| Migration idempotency (ALTER TABLE ADD COLUMN guard) | `DATABASE.md § Migration Idempotency (ALTER TABLE ADD COLUMN)` |
| Migration idempotency (ALTER TABLE DROP COLUMN guard, what a drop preserves and discards) | `DATABASE.md § Migration Idempotency (ALTER TABLE DROP COLUMN)` |
| Changing an existing column's constraint by rebuilding the table (the twelve steps, foreign-key enforcement off on one dedicated connection, the `AUTOINCREMENT` counter carried over, the integrity check before commit) | `DATABASE.md § Table Rebuild Procedure` |
| `graph` command syntax / subcommands (`serve`, `client`), and the names it no longer resolves | `COMMANDS.md § Graph Management` |
| Dedicated graph server (`rmp graph serve`): socket, permissions, startup, drain, server options, and what it guarantees | `GRAPH.md § The Dedicated Graph Server` |
| What `rmp graph serve` writes to stderr (structured records rather than plain text, the timestamp every record carries, the ordering of the two startup warnings against the stdout announcement, and the records dropped when the stream stops being read) | `GRAPH.md § Server Diagnostics on Stderr` |
| The rule every surface follows to reach a roadmap's graph server, its four states, and the exit code or HTTP status each produces | `GRAPH.md § Server Resolution` |
| Bolt client (`rmp graph client`): the shared mechanism the web endpoint uses too, why it must not be spawned as a process, and why it does not fall back to the store | `GRAPH.md § The Bolt Client` |
| Graph client stdout shape, and the requirement that the values it publishes be exactly the engine's | `DATA_FORMATS.md § Graph Client Result` |
| Exit codes of `graph serve` and `graph client` | `ARCHITECTURE.md § Exit Codes of the Graph Server and Client` |
| The exact stderr lines the graph socket failures publish | `COMMANDS.md § Graph Server Socket Error Lines` |
| Graph query result JSON / property-type mapping | `DATA_FORMATS.md § Graph Query Result` |
| Node `key` uniqueness in the knowledge graph (a convention the caller honours, judged on the NFC form, and the two-step audit that detects a violation) | `GRAPH.md § Node Key Uniqueness` |
| Cypher input via flag or stdin | `GRAPH.md § Cypher Input Source and Precedence` |
| Maximum Cypher query length (1 MiB, counted in bytes) and the exit code for exceeding it | `GRAPH.md § Maximum Query Length` |
| A stray positional argument on `graph client` (it accepts none), the exact line it publishes, and where the refusal lands in the subcommand's order | `GRAPH.md § No Positional Query: A Stray Token Is Refused` |
| Bounded standard-input read of a Cypher query, and the refusal of an empty, whitespace-only, or terminal standard input | `GRAPH.md § Bounded Standard-Input Read` and `GRAPH.md § Standard Input That Supplies No Query` |
| Knowledge-graph schema management through `rmp graph client` (which index and constraint statements the engine accepts, how a schema object is named, why changing an index is two invocations, and how a schema failure surfaces) | `GRAPH.md § Schema Management` |
| Which Cypher engine constructor the one path uses, and why `rmp graph serve` is the only surface on it | `GRAPH.md § Engine Constructor by Path` |
| Graph query notifications on stderr (e.g. Cartesian-product warning) | `GRAPH.md § Query Notifications as Diagnostics` |
| Query plans on `rmp graph client` (the `EXPLAIN` and `PROFILE` prefixes, which statements each admits, and the rules under which a figure is omitted rather than published as zero) | `GRAPH.md § Query Plans: The EXPLAIN and PROFILE Prefixes`, with the JSON in `DATA_FORMATS.md § Graph Plan Node` |
| Write counters on `rmp graph client` (what a statement changed, when the block is present at all, why a zero is omitted, and why the two property counters are published as one figure) | `GRAPH.md § Write Counters: What a Statement Changed`, with the JSON in `DATA_FORMATS.md § Graph Query Counters` |
| Graph store concurrency / recovery | `IMPLEMENTATION.md § Graph Store Concurrency` |
| Graph store access lock (held by `rmp graph serve` for its process lifetime, and taken without waiting by `rmp roadmap remove` to refuse removing a roadmap whose server runs), and what happens when a second server meets it | `GRAPH.md § Concurrency and Recovery` and `GRAPH.md § Lock Contention` |
| Statement time budget (that the server enforces it, what a cut statement leaves on disk, and the exit code the caller reports) | `GRAPH.md § Statement Time Budget`, with the value in `WEB.md § Graph Query Time Budget` |
| That a graph server returns a statement's memory to the operating system when the statement ends, on every outcome including a cut | `GRAPH.md § Statement-Scoped Memory Release` |
| What one graph statement costs in resident memory, what that memory is made of, what happens when the cost cannot be served, why no setting bounds the graph server's share of it, and which process bears a read's share | `GRAPH.md § Peak Resident Memory` |
| How the shared graph client pulls a result (batches of 1000 rows), the 256 MiB ceiling on the record bytes it receives for one statement, what is counted, how the reception ends, what a writing statement's failure means, and the failure a single row larger than the client accepts in one message produces | `GRAPH.md § Received Result Ceiling` |
| What a statement that writes nothing does and does not change on disk (the recovery repair performed on open) | `GRAPH.md § What a Statement That Writes Nothing Changes on Disk` |
| Go toolchain / external dependencies | `BUILD.md § Go Toolchain` |
| Dependency pinning rules (the seven direct modules — GoGraph, `github.com/alecthomas/chroma/v2`, `github.com/dlclark/regexp2/v2`, `github.com/yuin/goldmark`, `golang.org/x/sys`, `golang.org/x/text`, `modernc.org/sqlite` — and the exact `modernc.org/libc` / `modernc.org/memory` pins, which are not held to the versions the driver requires); the versions themselves are written only in `go.mod` | `BUILD.md § External Dependencies` |
| AI agent contract (CLI surface) | `COMMANDS.md § AI Help` |
| AI agent contract (JSON schema) | `DATA_FORMATS.md § AI Agent Contract` |
| AI agent contract (generation) | `ARCHITECTURE.md § AI Agent Contract Generation` |
| `AI_AGENT` env-var behaviour | `HELP.md § AI_AGENT environment variable` |
| Domain models (Task, Sprint, etc.) | `MODELS.md` |
| Memory layout / struct ordering | `MODELS.md § Memory Layout Optimization` |
| State transitions (Task) | `STATE_MACHINE.md § Task State Machine` |
| State transitions (Sprint) | `STATE_MACHINE.md § Sprint State Machine` |
| Sprint membership versus task status (the membership invariant: a sprint member is never in `BACKLOG`; a `COMPLETED` task stays in its sprint) | `STATE_MACHINE.md § Sprint Membership and the BACKLOG Status` |
| Enforcement of the sprint membership invariant (the one application guard, the write paths that call it, the report of a violation, the repair of existing rows) | `DATABASE.md § Sprint Membership Invariant Enforcement` |
| Business rules are enforced by application code; the schema uses no triggers | `DATABASE.md § Business Rules Are Enforced by Application Code` |
| System design / modules | `ARCHITECTURE.md` |
| Data directory layout | `ARCHITECTURE.md § Directory Structure` |
| File and directory permissions (`0700`, `0600`, enforcement, failure mode) | `ARCHITECTURE.md § Open-Time Permission Enforcement`; for the graph store's entries, `GRAPH.md § Persistence Layout`, rule 4 |
| Filesystem safety (no symlink following, CWE-59) | `ARCHITECTURE.md § Security Guarantees` |
| Roadmap names: the creation rule `roadmap create` applies, and the open rule that selects and enumerates existing roadmaps whatever their names (refused forms, exact byte-for-byte match against the listing, the lines and exit codes) | `COMMANDS.md § Roadmap Name Validation` and `COMMANDS.md § Existing Roadmap Name Resolution` |
| Filesystem layout migration (per-roadmap directories) | `ARCHITECTURE.md § Filesystem Layout Migration` |
| Knowledge-graph store format migration (detection of an earlier on-disk format — the single-file write-ahead-log format or the earlier relationship-property format — the backup taken before the engine's one-way conversion during the open, the refusal of a converted store by older builds, its location, name, modes and failure, its removal once the conversion succeeds, and the manual restore available only while a backup is kept) | `GRAPH.md § Graph Store Format Migration` |
| Error handling / sentinel errors | `ARCHITECTURE.md § Error Handling` |
| Which SQLite driver failures the CLI classifies, the line each prints instead of the driver's text, and how a write that loses a race is refused | `ARCHITECTURE.md § Classification of Database Driver Failures` |
| A flag supplied more than once in one invocation (exit code `2`, the published line, no flag is repeatable) | `COMMANDS.md § Repeated Flags` |
| Exit codes | `ARCHITECTURE.md § Exit Codes` |
| Error output shape (the parts of stderr and the order they appear in) | `HELP.md § Error message format` |
| Dispatch failure (an unresolved command or subcommand name): exit code `127`, the help written after the error, the excluded `--ai-help` scope case | `HELP.md § Error message format` and `COMMANDS.md § Dispatch Failures (Unresolved Command or Subcommand Names)` |
| Which error classes append help, and which do not | `HELP.md § Recovery help after a dispatch failure` |
| Stdout silence on a failing invocation, and the help invocations that exit `0` | `HELP.md § Stdout silence on failure` and `COMMANDS.md § Failing Invocations Write Nothing to Stdout` |
| Help tokens (`--help`, `-h`, `help`): the positions in which each asks for help, the flag values in which none does, and the refusal of `--help=<value>` | `HELP.md § Help tokens` |
| Which exit codes a subcommand help lists (exactly those of its contract entry), and the end-to-end gate that compares the two | `HELP.md § Agreement with the contract` |
| Database schema (DDL) | `DATABASE.md § DDL - Table Creation` |
| SQL queries | `DATABASE.md § Main SQL Queries` |
| Audit operations catalogue (the canonical list, including the LEGACY values) | `DATABASE.md § audit Table` |
| Audit operation descriptions on `rmp --ai-help` (that each is its catalogue entry verbatim, the two alterations the transcription makes, and what editing a catalogue entry therefore costs) | `DATABASE.md § The Catalogue Entry Is Also the Published Contract Description` and `DATA_FORMATS.md § enums map entry` |
| Audit: how many entries an operation writes and what each says | `DATABASE.md § One Row per Thing That Happened` |
| Audit entry `related_entity_id` (which operations write it, and what the counterpart is) | `DATABASE.md § The Two Entities of a Relational Operation` |
| Audit entry `commit_hash` (which operations write it, and why a reopening does not clear it) | `DATABASE.md § The Commit Hash of an Audit Entry` |
| Audit entry model, enums, and struct layout | `MODELS.md § Audit Entry`, `MODELS.md § Audit Operation`, `MODELS.md § Entity Type` |
| Audit entry JSON shape (seven keys, two nullable) | `DATA_FORMATS.md § Audit Entry` |
| Audit log append-only guarantee | `ARCHITECTURE.md § Security Guarantees` |
| Audit help surfaces (operation list, LEGACY marking, output keys) | `HELP.md § Audit family help specifics` |
| Audit operation entity type (which entity each operation is recorded against, why it is declared rather than read off the operation's name, and the gate that fails on an unclassified operation) | `HELP.md § Audit operation entity-type classification` |
| Audit operation `entity_type` and `legacy` members of the AI Agent Contract enum | `DATA_FORMATS.md § enums map entry` |
| Which enums of the AI Agent Contract carry a reference member (only the two with a state machine), and why `AuditOperation` carries none | `DATA_FORMATS.md § enums map entry` |
| Concurrency (WAL, pool, retry) | `IMPLEMENTATION.md § Concurrency Model` |
| Query caching | `IMPLEMENTATION.md § Query Caching` |
| Performance practices | `IMPLEMENTATION.md § Performance Considerations` |
| Application version | `VERSION.md` |
| Build identification (the commit and the `modified` marker the version line reports, its three shapes, and how a released binary carries its commit) | `VERSION.md § Build Identification`, `COMMANDS.md § Version`, and `DEPLOY.md § How a Released Binary Carries Its Commit` |
| Schema migrations | `VERSION.md § Migrations` |
| Migrating a database from any earlier schema version (sequence, transactions, idempotency, data preservation, end-state checks, and the per-version fixture databases) | `VERSION.md § Migration Chain Guarantee` |
| A database whose schema version is newer than the binary (refused on open for every command, nothing written) | `VERSION.md § Database Schema Newer Than the Binary` |
| What a `project.db` is on open: a zero-byte file initialised, a non-SQLite file refused, the published lines | `DATABASE.md § Opening a Roadmap Database File` |
| Build / CI / lint | `BUILD.md` |
| Validation gates (the six gates, and their enforcement locally, in CI, and at release) | `BUILD.md § Validation Gates` |
| The end-to-end suite as a required CI and release job outside the gate set (the binary it builds, its timeout, its Python version, how a failure names the module) | `BUILD.md § The End-to-End Suite Is a Required Pipeline Job` |
| The ban on benchmarks and performance-measurement tests, and the observables a specified time-bounded behaviour is proven by instead | `BUILD.md § No Benchmarks and No Performance-Measurement Tests` |
| Security scan (`gosec`, accepted findings, scope exclusion) | `BUILD.md § Security Scan: gosec` |
| How `make lint` and `make security` find the pinned `golangci-lint` and `gosec` (the `go install` copy first, then `PATH`), the version check, and the report a mismatch writes | `BUILD.md § Local Tool Resolution` |
| Installation / release | `DEPLOY.md` |
| How `install.sh` reads the installed version, compares it with the latest release, and the messages it writes when the two are equal or differ | `DEPLOY.md § Installed Version Detection` |
| Agent skills shipped in `skills/` (`roadmap-manager`, `knowledge-authority`) | `SKILLS.md` |
| Which CLI commands each agent skill operates, and what counts as an invocation | `SKILLS.md § Scope Partition` and `SKILLS.md § Invocation` |
| The skills alignment invariant against the AI Agent Contract, the version declaration, and the test that enforces it | `SKILLS.md § Alignment Invariant` |
| The skills release archive and its checksum | `SKILLS.md § Packaging` |
| The skills installer `install-skills.sh` (destination, full replacement, failure modes) | `SKILLS.md § Skills Installer` |
| `rmp skills install` command syntax, output JSON, exit codes, error lines, and warning lines | `COMMANDS.md § Skills Management` |
| How `rmp skills install` installs the skills from `main` (fixed source, size and time bounds, staging directory, archive validation, the global, user, and project tiers and their rules and modes, replacement, rollback, interruption, verification) | `SKILLS.md § Skills Install Command` |
| What the `skills` help and its AI Agent Contract entry must state (when an agent runs `rmp skills install`) | `HELP.md § Skills command help specifics` |

---

## 2. Index

| File | Functional Area |
|------|-----------------|
| `COMMANDS.md` | CLI commands, subcommands, flags, aliases |
| `DATA_FORMATS.md` | JSON schemas, input/output formats |
| `HELP.md` | CLI help skeleton and structure |
| `GRAPH.md` | Knowledge graph feature: GoGraph integration, persistence, multi-layer conventions, and the dedicated graph server and its client, which are the only way a statement reaches a graph |
| `WEB.md` | Web interface: `rmp web` server, server-rendered pages, Markdown rendering of long free-text fields, interactive knowledge-graph visualisation, embedded assets |
| `MODELS.md` | Structs, enums, memory layout |
| `STATE_MACHINE.md` | Task and Sprint state transitions |
| `ARCHITECTURE.md` | System design, modules, error handling, exit codes |
| `DATABASE.md` | Schema, queries, constraints, indexes |
| `IMPLEMENTATION.md` | Concurrency, caching, performance strategies |
| `VERSION.md` | Application and schema versioning, migrations |
| `BUILD.md` | Build system, cross-compilation, validation gates, CI/CD |
| `DEPLOY.md` | Installation, distribution, release process |
| `SKILLS.md` | Agent skills shipped in `skills/`: scope partition, alignment invariant, packaging, the `install-skills.sh` installer, and the behaviour of `rmp skills install` |

---

## 3. Canonical Sources

To prevent drift across SPEC files, the following topics have a single authoritative source. Other SPEC files MUST link to the canonical source rather than duplicate its content.

| Topic | Canonical Source |
|-------|------------------|
| Exit codes (numeric values and sentinel names) | `ARCHITECTURE.md § Exit Codes` |
| Timestamp format, and the scope of the UTC rule (which output it binds, including a log record whose message came from a dependency, and the requirement that one realisation of the format serve every surface) | `DATA_FORMATS.md § Dates - ISO 8601 with UTC` |
| Date-range filter values (the two accepted forms, the range, the one acceptance rule for all six filter flags) | `DATA_FORMATS.md § Date Filter Values` |
| Sentinel errors and wrapping rules | `ARCHITECTURE.md § Error Handling` |
| Classification of SQLite driver failures (the classified conditions, their lines, the resolution of a lost race, and what stays `database error: <detail>`) | `ARCHITECTURE.md § Classification of Database Driver Failures` |
| Repeated flags (no flag is repeatable; the refusal, its line, and its place in the order of checks) | `COMMANDS.md § Repeated Flags` |
| Roadmap name rules: the creation rule, and the open rule every selection of an existing roadmap and every enumeration applies (CLI and web alike) | `COMMANDS.md § Roadmap Name Validation` (creation) and `COMMANDS.md § Existing Roadmap Name Resolution` (open) |
| Error output shape (stderr parts and their order, which error classes append help, stdout silence on failure) | `HELP.md § Error message format` |
| Help tokens, token positions, and the flag values that never ask for help | `HELP.md § Help tokens` |
| The exit codes a subcommand help lists, their agreement with the subcommand's contract entry, and the gate that holds it | `HELP.md § Agreement with the contract` |
| Filesystem permission model (`0700` directories, `0600` database, when enforced, failure mode) | `ARCHITECTURE.md § Open-Time Permission Enforcement`; for the graph store's entries (`0700` directories, `0600` files, the server's umask, the repair before the open), `GRAPH.md § Persistence Layout`, rule 4 |
| Enums (`TaskType`, `TaskStatus`, `SprintStatus`, `CommentType`) | `MODELS.md § Enums` |
| Comment type per-entity valid subsets (task: 7 values, sprint: 4 values) | `MODELS.md § Comment Type` |
| Published field names in validation messages (field to published name, and when a message names the flag instead) | `COMMANDS.md § Published Field Names in Validation Messages` |
| Which commands read standard input at all (exactly two flag values, and no other command) | `DATA_FORMATS.md § Input` |
| Comment body input source and precedence (`--body` or stdin) | `COMMANDS.md § Comment Body Input Source and Precedence` |
| Cypher query input source, maximum query length, the bounded standard-input read, and the refusal of a positional argument on `graph client` | `GRAPH.md § Cypher Input Source and Precedence` |
| What Groadmap does not check about a Cypher statement, the outcome of each unchecked hazard, and the relationship behaviours measured correct at the pinned engine | `GRAPH.md § What Groadmap Does Not Check` |
| Knowledge-graph node `key` uniqueness (what the invariant is, which comparison decides that two keys are the same, that the product does not enforce it, and the audit that detects a violation) | `GRAPH.md § Node Key Uniqueness` |
| Knowledge-graph schema management (the index and constraint statements the engine accepts, schema object naming, the non-atomic drop-then-create, and the schema failure classes) | `GRAPH.md § Schema Management` |
| Declared positional arity per command, the refusal of an excess positional argument, and the refusal of an unrecognised flag written between or after the positional arguments (exit code 2, the published line, no side effect) | `COMMANDS.md § Positional Arguments` |
| Comment positional arguments (exactly one id per subcommand, and what that id identifies) | `COMMANDS.md § Comment Positional Argument Contract` |
| Memory layout / struct field ordering | `MODELS.md § Memory Layout Optimization` |
| Task state transitions | `STATE_MACHINE.md § Task State Machine` |
| Task commit-hash format (character set, length bounds, lowercase normalisation) | `MODELS.md § Task` (Commit Hash Constraint) |
| Free-text field encoding (only valid UTF-8 accepted and stored, on the flag path and the standard-input path alike) | `MODELS.md § Task` (Free-Text UTF-8 Encoding Constraint) |
| Task commit tracking field rules (when `commit_open` and `commit_close` are written, preserved, and cleared) | `STATE_MACHINE.md § Commit Tracking Fields` |
| Sprint state transitions | `STATE_MACHINE.md § Sprint State Machine` |
| Sprint membership versus task status (the membership invariant) | `STATE_MACHINE.md § Sprint Membership and the BACKLOG Status` |
| Enforcement of the sprint membership invariant | `DATABASE.md § Sprint Membership Invariant Enforcement` |
| No database triggers; business rules enforced by application code | `DATABASE.md § Business Rules Are Enforced by Application Code` |
| Audit operations catalogue | `DATABASE.md § audit Table` |
| Audit operation description text, on the catalogue and on the `rmp --ai-help` contract alike | `DATABASE.md § audit Table` (the entry itself), with the coupling and its cost stated in `DATABASE.md § The Catalogue Entry Is Also the Published Contract Description` |
| Audit operation entity-type classification and LEGACY marking (the single declaration both published help surfaces render from) | `HELP.md § Audit operation entity-type classification` |
| SQL DDL (table definitions, indexes, constraints) | `DATABASE.md` |
| In-sprint task order and the uniqueness of `sprint_tasks.position` | `DATABASE.md § Position Uniqueness Within a Sprint` |
| In-sprint position density, and the compaction every removal owes | `DATABASE.md § Position Density Within a Sprint` and `DATABASE.md § Compact Sprint Positions` |
| Introducing a uniqueness constraint over rows that already exist | `DATABASE.md § Introducing a Uniqueness Constraint over Existing Rows` |
| Schema migrations | `VERSION.md § Migrations` |
| The migration chain guarantee and its fixture databases | `VERSION.md § Migration Chain Guarantee` |
| Refusal of a database newer than the binary | `VERSION.md § Database Schema Newer Than the Binary` (the published line is in `DATABASE.md § Opening a Roadmap Database File`) |
| Classification of `project.db` on open (zero-byte initialisation, non-SQLite refusal) | `DATABASE.md § Opening a Roadmap Database File` |
| Statement-scoped memory release by the graph server | `GRAPH.md § Statement-Scoped Memory Release` |
| Build identification (which build settings the binary reads, the short commit, and the three displays of the version line) | `VERSION.md § Build Identification` |
| The conditions under which a released binary carries its commit, and the stamp check that fails a workflow build job before it uploads an unstamped binary | `DEPLOY.md § How a Released Binary Carries Its Commit` |
| Installed-version detection by `install.sh` (the reading rule, the comparison with the latest release, and the three outcomes with their messages) | `DEPLOY.md § Installed Version Detection` |
| Concurrency model (WAL, pool, retry) | `IMPLEMENTATION.md § Concurrency Model` |
| Caching strategies (query, connection) | `IMPLEMENTATION.md` |
| Knowledge graph feature, persistence layout, multi-layer conventions | `GRAPH.md` |
| Web interface (server behaviour, routes, pages, security model) | `WEB.md` |
| Graph store directory (`graph/` subdir) and the modes of every entry in it | `GRAPH.md § Persistence Layout` (layout referenced from `ARCHITECTURE.md § Directory Structure`) |
| Graph query result JSON and property-type mapping | `DATA_FORMATS.md § Graph Query Result` |
| Query plan JSON (the recursive plan node, and which of its figures an `EXPLAIN` and a `PROFILE` each publish) | `DATA_FORMATS.md § Graph Plan Node` |
| Write counters JSON (the eleven published keys, the rule that omits a zero, and the rule that omits the whole block for a statement that changed nothing) | `DATA_FORMATS.md § Graph Query Counters` |
| Web graph view-data JSON shape | `DATA_FORMATS.md § Graph View Data` |
| Web dashboard chart data JSON shape | `DATA_FORMATS.md § Dashboard Chart Data` |
| Web sprint progress chart data JSON shape | `DATA_FORMATS.md § Sprint Progress Chart Data` |
| Web dashboard SQL statements | `DATABASE.md § Dashboard Queries` |
| Web roadmap dashboard page (the landing page, its figures and their definitions) | `WEB.md § Roadmap Dashboard Page` |
| Web dashboard chart library (ApexCharts, its options and colours, for the dashboard and the sprint page) | `WEB.md § Dashboard Chart Library` |
| One realisation of the graph value mapping (which surfaces are bound, what each still owns, why the Path rendering is not shared, and what preserves the byte identity) | `DATA_FORMATS.md § One Realisation of the Mapping` |
| Tasks-page search text preparation (the trim, normalisation, and folding rules; the single server implementation of each) | `WEB.md § Roadmap Tasks Page` |
| Web UI framework (Tabler admin shell, dark theme, inline Tabler Icons SVG icons) | `WEB.md § UI Framework` |
| Markdown rendering of the web interface's long free-text fields (the one renderer, its safety boundary, the only HTML inserted unescaped) | `WEB.md § Markdown Rendering` |
| Vendored web assets / embedded Tabler framework (with its vendors stylesheet), the Tabler Icons SVG files, D3.js (with d3-sankey), and ApexCharts | `BUILD.md § Vendored Web Assets` |
| Graph store concurrency / store locking / recovery | `IMPLEMENTATION.md § Graph Store Concurrency` (contract in `GRAPH.md § Concurrency and Recovery`) |
| Graph store lock file (`write.lock`) | `GRAPH.md § Concurrency and Recovery` (layout in `GRAPH.md § Persistence Layout`) |
| Graph server socket (`graph.sock`), its mode, and what a leftover one means | `GRAPH.md § Socket Path and Permissions` (layout in `GRAPH.md § Persistence Layout`) |
| Statement time budget (the single value the server enforces for every surface, and the query shapes it separates) | `WEB.md § Graph Query Time Budget` (its effect on a statement, and what a cut statement leaves behind, in `GRAPH.md § Statement Time Budget`) |
| Received result ceiling (the batch size the shared graph client pulls with, the 256 MiB ceiling on what it receives per statement, and the failure each surface reports) | `GRAPH.md § Received Result Ceiling` (the CLI line in `COMMANDS.md § Client Error Cases`, the web answer in `WEB.md § Query-Bar Error Handling`) |
| Cypher engine constructor (`cypher.NewEngineWithStoreAndRecovery` on the one path, run only by `rmp graph serve`, carrying the recovered schema) | `GRAPH.md § Engine Constructor by Path` |
| Minimum Go version rules (the version itself is the `go` directive of `go.mod`) and external dependencies | `BUILD.md § Go Toolchain` |
| Validation gate set and where it is enforced (local, CI, release) | `BUILD.md § Validation Gates` |
| End-to-end suite as a required pipeline job, outside the gate set | `BUILD.md § The End-to-End Suite Is a Required Pipeline Job` |
| No benchmarks and no performance-measurement tests, and how a specified time-bounded behaviour is proven without a clock | `BUILD.md § No Benchmarks and No Performance-Measurement Tests` |
| Local resolution of the pinned lint and security tools (prefer the `go install` copy, then `PATH`), the version check, and its failure report | `BUILD.md § Local Tool Resolution` |
| Help text canonical | code in `internal/commands/*.go` (structure in `HELP.md`) |
| AI agent contract JSON schema | `DATA_FORMATS.md § AI Agent Contract` |
| AI agent contract generation rules | `ARCHITECTURE.md § AI Agent Contract Generation` |
| The `rmp skills install` command-line contract (no flag, no positional argument, output keys, exit codes, the exact error and warning lines, the tier reasons) | `COMMANDS.md § Skills Management` |
| The behaviour of `rmp skills install` (source, bounds, staging, validation, destination tiers, replacement and rollback, interruption) | `SKILLS.md § Skills Install Command` |
| What the `skills` help and contract entry state, including when an agent runs the command | `HELP.md § Skills command help specifics` |

`DATABASE.md` additionally retains `CHECK` constraints in DDL as a normative reproduction of the enums; the Go-level enum definitions remain in `MODELS.md`.

---

## 4. Global Conventions

### Dates and Timestamps

- All dates and timestamps use ISO 8601 with UTC timezone.
- Format example: `2026-05-12T14:30:00.000Z` — three digits of milliseconds and an explicit `Z`.
- This applies to: database columns, JSON output, audit log entries, version metadata, and the `time` attribute of every log record the two long-lived servers write to stderr.
- Canonical source, including the boundary against knowledge-graph temporal values: `DATA_FORMATS.md § Dates - ISO 8601 with UTC`.
- A date-range filter flag accepts a timestamp with a `Z` or `±hh:mm` zone designator, or a bare `YYYY-MM-DD`, denoting an instant from 1970-01-01 through 9999-12-31: `DATA_FORMATS.md § Date Filter Values`.
- The web interface displays a stored timestamp to a reader as `YYYY-MM-DD HH:mm:ss`, in UTC as stored; that display form is presentation only, and every JSON the interface serves stays in the format above: `WEB.md § Date and Time Display`.

### Process Output

- Successful command output: JSON to stdout.
- Error messages, help text, usage hints: plain text to stderr.
- The two long-lived servers additionally write **structured** `log/slog` records to stderr, which are not the plain-text error form: see `WEB.md § Server Logging` and `GRAPH.md § Server Diagnostics on Stderr`.
- Exit code conveys outcome class (canonical list in `ARCHITECTURE.md`).

### Filesystem

- Roadmap data directory: `~/.roadmaps/` with permissions `0700`.
- Per-roadmap home directory: `~/.roadmaps/<name>/` with permissions `0700`. The directory name is the roadmap name and is the container for all files the application uses for that roadmap. A roadmap directory made outside the CLI under a name `roadmap create` would refuse is still a roadmap, selected by its exact name (`COMMANDS.md § Existing Roadmap Name Resolution`).
- Individual roadmap databases: `~/.roadmaps/<name>/project.db` with permissions `0600`, created with mode `0600` from the outset (no umask-derived window) and re-applied and re-verified every time `rmp` opens the database. A database that cannot be brought to `0600` fails the command. The SQLite sidecars `project.db-wal` and `project.db-shm` live alongside and use the same `0600` permissions, restricted opportunistically rather than as a hard guarantee. See `ARCHITECTURE.md § Open-Time Permission Enforcement`.
- Neither the data directory, nor any roadmap home directory, nor `project.db` or any of its `-wal`, `-shm` and `-journal` companions may be a symbolic link; `rmp` refuses to follow a symlink when creating, opening, or migrating a roadmap directory or database (CWE-59). See `ARCHITECTURE.md § Directory Structure` and `ARCHITECTURE.md § Security Guarantees`.
- Per-roadmap knowledge graph store: `~/.roadmaps/<name>/graph/` (a directory) with permissions `0700`, created by `rmp graph serve` on first use. Every directory below it is `0700` and every file below it `0600`, from creation, under the umask `0077` the server sets, and repaired before the store is opened. See `GRAPH.md § Persistence Layout`, rule 4.
- Per-roadmap graph server socket: `~/.roadmaps/<name>/graph.sock` with permissions `0600`, present only while `rmp graph serve` is running for that roadmap. See `GRAPH.md § Socket Path and Permissions`.
- Roadmaps in the legacy `~/.roadmaps/<name>.db` layout are migrated automatically to the current layout at startup. See `ARCHITECTURE.md § Filesystem Layout Migration`.

### Naming Conventions

- Database columns: `snake_case` (e.g., `created_at`, `functional_requirements`).
- Go structs and fields: `PascalCase` for exported, `camelCase` for unexported.
- CLI commands and flags: lowercase, kebab-case (e.g., `task list`, `--max-tasks`).
- Short flags: single dash, may exceed one character when an unambiguous abbreviation is more readable (e.g., `-fr` for `--functional-requirements`).
