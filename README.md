# Groadmap

Local Roadmap Manager CLI for agentic workflows. Groadmap is a CLI tool in Go for managing technical roadmaps, using SQLite as backend.

## Quick Install

```bash
curl -fsSL https://raw.githubusercontent.com/FlavioCFOliveira/Groadmap/main/install.sh | bash
```

This will detect your OS and architecture, download the latest release from GitHub, and install the `rmp` binary. Piped into `bash` as shown, it installs system-wide to `/usr/local/bin` (falling back to `/usr/bin` where that directory does not exist), asking for `sudo` when the directory is not writable; run the script from a terminal instead and it offers a user-scope install into `~/.local/bin`. If `rmp` is already installed, it will be updated to the latest version.

**Every released binary is 64-bit.** The supported targets are Linux, macOS and Windows on `amd64` and `arm64`, FreeBSD on `amd64`, and OpenBSD on `amd64` and `arm64` — nine in total, listed in `SPEC/BUILD.md § Supported Build Targets`. There is no 32-bit build: on a 32-bit host (`i686`, `armv6l`, `armv7l`) the script refuses at detection, before it downloads anything. A Raspberry Pi running a 64-bit operating system installs through the `arm64` path, which covers the Pi 3, 4, 5 and Zero 2 W.

Before extracting anything, the script verifies the downloaded archive against the SHA-256 checksum published beside it in the same release, and refuses to install if the two differ, if the checksum is missing, or if the host has no SHA-256 tool. This detects a corrupted or truncated download and an archive replaced without its checksum; it is not a signature, so it cannot detect a release replaced at its source. `SPEC/DEPLOY.md` states the boundary in full.

### Agent Skills

```bash
curl -fsSL https://raw.githubusercontent.com/FlavioCFOliveira/Groadmap/main/install-skills.sh | bash
```

This installs the two Claude Code skills that drive `rmp` for AI agents: `roadmap-manager` (tasks, sprints and their comment logs) and `knowledge-authority` (the knowledge graph, through `rmp graph serve` and `rmp graph client`). They are installed for the current user, for every project, into `$CLAUDE_CONFIG_DIR/skills` when that variable is set and `~/.claude/skills` otherwise; no `sudo` is used. The script downloads the skills archive of the latest release and verifies it against its published SHA-256 checksum before installing. Every run replaces both skills entirely with that release's version, so no file of a previous install remains; other skills in the directory are not touched. `SPEC/SKILLS.md` states the full behaviour.

Once `rmp` is installed, the binary installs the skills itself, from the repository's `main` branch:

```bash
rmp skills install
```

Run it after `rmp` has been installed or upgraded, and whenever the `rmp-version` a skill declares in its frontmatter differs from the version `rmp --version` writes. Run it once per such occasion: when the two still differ after a successful run, the installed `rmp` is older than the skills on `main`, so upgrade `rmp` itself rather than running the command again. It is non-interactive and asks for no confirmation; every run replaces both skills entirely and leaves other skills untouched. It installs into the first of three skills directories that accepts them — the machine-wide managed settings directory's `.claude/skills` (`/etc/claude-code/.claude/skills` on Linux), then `$CLAUDE_CONFIG_DIR/skills` or `~/.claude/skills`, then `.claude/skills` in the current directory — reporting each one it could not use with a warning, and it never asks for `sudo`. It needs network access to `github.com`; no checksum exists for a branch archive, so it relies on HTTPS and on validating the archive's structure. See [DOCS/commands/skills.md](DOCS/commands/skills.md).

## Features

- **Roadmap Management**: Create, list, and remove roadmaps
- **Task Management**: Create, edit, list, and get tasks with status, priority, and severity tracking
- **Task Prioritization**: Get next tasks from the open sprint, ordered by sprint task order
- **Sub-tasks and Dependencies**: Decompose tasks into sub-tasks and declare blocking dependencies between tasks
- **Comments**: Durable, typed, timestamped comment logs on tasks and sprints recording findings, hypotheses, tests, decisions, and progress
- **Sprint Management**: Organize tasks into sprints with a complete lifecycle (PENDING, OPEN, CLOSED) and a unique execution order
- **Sprint Reporting**: Comprehensive sprint reports with progress and distribution metrics
- **Task Ordering**: Reorder, move-to-position, swap, top, and bottom commands for sprint task management
- **Backlog and Statistics**: Backlog planning views and roadmap-wide statistics with velocity
- **Audit Trail**: Automatic, append-only logging of every change to a task or a sprint, across a catalogue of 44 operations. Each entry names the operation, the entity it belongs to and when it happened, and, where the operation has one, the counterpart entity involved and the git commit that bracketed the work
- **State Machine**: Validated task and sprint status transitions with automatic date tracking
- **Bulk Operations**: Support for multiple task IDs in single commands
- **Knowledge Graph**: Per-roadmap queryable graph (nodes, edges, Cypher) for capturing project elements and their relationships, held open by a dedicated server (`rmp graph serve`) that answers Cypher over a Unix domain socket and reached with `rmp graph client`
- **Web Interface**: Self-contained, mobile-first browser view of all roadmaps, their sprints, their tasks in a searchable, filterable and paginated list, and an interactive knowledge-graph visualisation, built on the Tabler admin-shell UI in a dark theme (`rmp web`)

## Roadmap Selection (Always Required)

Every command operates on a single roadmap, selected with the `-r`/`--roadmap` flag. **There is no default or active roadmap.** Omitting the flag on a command that needs it fails with exit code 3 (`Error: no roadmap selected: use -r <name> or --roadmap <name>`).

The only commands that do **not** take `-r` are:

- `rmp roadmap list`, `rmp roadmap create`, `rmp roadmap remove` (they operate on the roadmap set itself)
- `rmp web` (it lists every roadmap and you pick one in the browser)
- `rmp skills install` (it installs the agent skills and opens no roadmap)
- `rmp ai-help` / `rmp --ai-help`, `rmp --help`, `rmp --version`

## Available Commands

| Command | Description | Documentation |
|---------|-------------|---------------|
| `roadmap` | Roadmap management (create, list, remove) | [DOCS/commands/roadmap.md](DOCS/commands/roadmap.md) |
| `task` | Task management (create, edit, list, get, next, status, priority, severity, dependencies, comments) | [DOCS/commands/task.md](DOCS/commands/task.md) |
| `sprint` | Sprint management with lifecycle control, reporting, task ordering, and comments | [DOCS/commands/sprint.md](DOCS/commands/sprint.md) |
| `backlog` | Backlog planning views (list and show-next) | [DOCS/commands/backlog.md](DOCS/commands/backlog.md) |
| `stats` | Roadmap-wide statistics and velocity | [DOCS/commands/stats.md](DOCS/commands/stats.md) |
| `audit` | Audit log and entity history | [DOCS/commands/audit.md](DOCS/commands/audit.md) |
| `graph` | Knowledge graph: hold a roadmap's graph open over a Unix domain socket (`serve`) and send Cypher statements to that server (`client`) | [DOCS/commands/graph.md](DOCS/commands/graph.md) |
| `web` | Self-contained web interface for all roadmaps and their knowledge graphs; read-only except the graph query bar, which executes the statement it is given | [DOCS/commands/web.md](DOCS/commands/web.md) |
| `skills` | Install the agent skills `roadmap-manager` and `knowledge-authority` from the repository's `main` branch (`install`) | [DOCS/commands/skills.md](DOCS/commands/skills.md) |
| `ai-help` | Emit the AI Agent Contract (machine-readable JSON for automated callers) | [DOCS/commands/ai-help.md](DOCS/commands/ai-help.md) |

## Installation

### Build from Source

```bash
# Clone the repository
git clone https://github.com/FlavioCFOliveira/Groadmap.git
cd Groadmap

# Build
go build -o ./bin/ ./cmd/rmp

# Add to PATH (optional)
cp ./bin/rmp /usr/local/bin/
```

### Claude Code Skill

Agentic workflows drive Groadmap through the `roadmap-manager` skill, which plans and audits roadmaps, sprints, and tasks entirely through the `rmp` CLI (its SQLite database is the single source of truth). This skill is provided by your global Claude Code configuration; it is not bundled inside this repository, so there is nothing to copy from here. When the skill is available, refer to the project's roadmap simply by asking about tasks, sprints, the backlog, or what to work on next, and the skill issues the appropriate `rmp` commands.

## Quick Start

```bash
# Create a new roadmap
rmp roadmap create myproject

# List roadmaps
rmp roadmap list

# Create a task (every task/sprint command requires -r <roadmap>)
rmp task create -r myproject \
  -t "Implement feature X" \
  -fr "User can perform X action" \
  -tr "Develop code using Go" \
  -ac "Feature working in production"

# List tasks
rmp task list -r myproject

# Get specific task(s)
rmp task get -r myproject 1
rmp task get -r myproject 1,2,3

# Get next task from the open sprint (ordered by sprint task order)
rmp task next -r myproject

# Create a sprint (-d states the sprint's high-level goal)
rmp sprint create -r myproject -t "Auth hardening" -d "Deliver session-based authentication for every write command."

# Add tasks to the sprint
rmp sprint add-tasks -r myproject 1 1,2,3

# Start the sprint
rmp sprint start -r myproject 1

# Reorder tasks in the sprint
rmp sprint reorder -r myproject 1 3,1,2

# Show the sprint report
rmp sprint show -r myproject 1

# Start the roadmap's graph server. It holds the graph open until Ctrl+C, and
# starting it is also what creates the graph the first time. Run it in another
# terminal, or in the background: every statement below needs it.
rmp graph serve -r myproject

# Record project knowledge in the roadmap's graph
rmp graph client -r myproject \
  --query "MERGE (s:Spec {key:'user-authentication'}) MERGE (c:Code {path:'internal/auth/jwt.go'}) MERGE (s)-[:IMPLEMENTED_BY]->(c)"

# Read the graph
rmp graph client -r myproject \
  --query "MATCH (s:Spec)-[:IMPLEMENTED_BY]->(c:Code) RETURN s.key, c.path"
```

## Project Structure

```
.
├── cmd/rmp/main.go          # CLI entry point
├── internal/
│   ├── commands/            # Subcommands (roadmap, task, sprint, backlog, audit,
│   │                        #   graph, stats, web, ai-help)
│   ├── db/                  # SQLite, schema, parameterized queries
│   ├── models/              # Structs and enums
│   ├── web/                 # Embedded web interface (read-only except the graph
│   │                        #   query bar)
│   ├── graphserve/          # The rmp graph serve Bolt server
│   ├── graphclient/         # Socket resolution and the shared Bolt client
│   ├── graphstore/          # Graph store lifecycle (open, checkpoint, close)
│   ├── graphlock/           # The graph store's advisory lock
│   ├── graphjson/           # Graph value and query-plan JSON rendering
│   ├── aihelp/              # The AI Agent Contract (rmp --ai-help)
│   └── utils/               # JSON, ISO 8601 dates, paths, error sentinels
├── bin/                     # Build output
├── tests/                   # End-to-end test suite (Python, against ./bin/rmp)
├── SPEC/                    # Technical specifications
└── DOCS/                    # Command documentation
```

The `internal/` entries above are the principal packages, not the complete set.

## Conventions

- **Roadmap selection**: every command (except `roadmap list/create/remove`, `web`, and `ai-help`) requires `-r <roadmap>`; there is no default roadmap
- **Success output**: JSON to stdout
- **Error output**: Plain text to stderr
- **Dates**: ISO 8601 UTC (with milliseconds, suffix `Z`)
- **List arguments**: comma-separated, no spaces (e.g. `1,2,3`)
- **Roadmaps**: Each roadmap is a directory `~/.roadmaps/<name>/` (permissions `0700`) holding its SQLite database `project.db` (permissions `0600`)
- **Knowledge graph**: Each roadmap may hold a graph store under `~/.roadmaps/<name>/graph/` (a directory, permissions `0700`), created by `rmp graph serve` and by nothing else: a server started against a roadmap that has no graph creates it and serves it empty. While that server runs, its socket sits beside the store at `~/.roadmaps/<name>/graph.sock` (permissions `0600`) and is removed when the server stops

## Exit Codes

| Code | Meaning | Description |
|------|---------|-------------|
| 0 | Success | Command completed successfully |
| 1 | General error | A subsystem failed. Five sentinels share this code and the message names which one: `database error:` (SQLite), `graph engine error:` (Cypher parse or execution), `graph store error:` (the graph store, its directory or its lock), `graph server error:` (a graph server, its socket or the connection to it), and `I/O error:` (a stream, file or directory the CLI reads or writes). A knowledge-graph failure never carries `database error:` |
| 2 | Invalid usage | Wrong arguments, syntax error |
| 3 | No roadmap | No roadmap provided via `-r` for a command that requires it |
| 4 | Not found | Roadmap/task/sprint/comment doesn't exist |
| 5 | Already exists | Duplicate name or duplicate sprint order |
| 6 | Invalid data | Validation failed (dates, ranges) |
| 126 | Not executable | Filesystem permission issue prevented execution |
| 127 | Unknown command | Unknown command or subcommand |
| 130 | Interrupted | Interrupted by SIGINT (Ctrl+C) |

## Technical Documentation

See the `SPEC/` folder for detailed technical documentation:
- `SPEC/ARCHITECTURE.md` - System design and architecture
- `SPEC/BUILD.md` - Build system, CI/CD workflows, and cross-compilation
- `SPEC/COMMANDS.md` - CLI hierarchy and aliases
- `SPEC/DATABASE.md` - SQLite schema and migrations
- `SPEC/DATA_FORMATS.md` - JSON output schema and the AI Agent Contract
- `SPEC/DEPLOY.md` - Installation, deployment, and platform detection
- `SPEC/GRAPH.md` - Knowledge graph feature: GoGraph integration, persistence, concurrency, the dedicated graph server and its client
- `SPEC/HELP.md` - Help skeleton and error message format
- `SPEC/IMPLEMENTATION.md` - Concurrency, caching, and performance strategies
- `SPEC/MODELS.md` - Model definitions
- `SPEC/STATE_MACHINE.md` - State machines
- `SPEC/VERSION.md` - Version management strategy
- `SPEC/WEB.md` - Web interface and knowledge-graph visualisation

## FAQ

### Planning and Structure

**What roadmaps exist?**
```bash
rmp roadmap list               # List all roadmaps
```

**How do I create and remove roadmaps?**
```bash
rmp roadmap create <name>      # Create a new roadmap
rmp roadmap remove <name>      # Permanently delete a roadmap and its entire home directory
```

**How do I target a roadmap?**

Pass `-r <name>` (or `--roadmap <name>`) to every command that operates on tasks, sprints, the backlog, the audit log, statistics, or the graph. There is no default or active roadmap to set.

**What is the overall state of the roadmap?**
```bash
rmp stats -r <name>            # Sprint counts, task distribution by status, average velocity
```

**What is in the backlog?**
```bash
rmp backlog list -r <name>               # All backlog tasks, sorted by priority
rmp backlog show-next -r <name> 10       # Top 10 backlog tasks for sprint planning
rmp backlog list -r <name> --type BUG    # Filter by type
rmp backlog list -r <name> --priority 7  # Filter by minimum priority
```

**What sprints exist?**
```bash
rmp sprint list -r <name>
rmp sprint list -r <name> --status OPEN
rmp sprint list -r <name> --status CLOSED
```

---

### Task Management

**How do I create a well-defined task?**
```bash
rmp task create -r <name> \
  -t "Title" \
  -fr "Functional requirements - Why build it?" \
  -tr "Technical requirements - How to build it?" \
  -ac "Acceptance criteria - How to verify it?" \
  --type USER_STORY --priority 7 --severity 3
```

**What task types are available?**
- `USER_STORY` - New feature from the user's perspective
- `TASK` - Internal work unit (setup, configuration); the default
- `BUG` - Something not working as expected
- `SUB_TASK` - Decomposition of a story or task
- `EPIC` - Large body of work spanning multiple sprints
- `REFACTOR` - Structural improvement without behaviour change
- `CHORE` - Maintenance (update dependencies, cleanup)
- `SPIKE` - Research or prototype to reduce uncertainty
- `DESIGN_UX` - Wireframes, prototypes, interface flows
- `IMPROVEMENT` - Refinement of an existing working feature

**How do I get a task or multiple tasks?**
```bash
rmp task get -r <name> 5
rmp task get -r <name> 1,2,3             # Bulk fetch
```

**How do I filter and search tasks?**
```bash
rmp task list -r <name> --status BACKLOG
rmp task list -r <name> --status DOING
rmp task list -r <name> --type BUG --severity 8
rmp task list -r <name> --priority 7 --status SPRINT
rmp task list -r <name> --created-since 2026-03-01
rmp task list -r <name> --sort created --limit 50
```

**What is the next task to work on?**
```bash
rmp task next -r <name>                  # Next task from the open sprint (by sprint order)
rmp task next -r <name> 5                # Next 5 tasks
```

**How do I edit a task?**
```bash
rmp task edit -r <name> <id> -t "New title" --priority 9 --type BUG
```

**How do I delete a task?**
```bash
rmp task remove -r <name> <id>
rmp task rm -r <name> 1,2,3              # Bulk delete (tasks must be in BACKLOG)
```
- A task must be in `BACKLOG` status and have no sub-tasks. A task in a sprint is
  first taken out of it with `rmp sprint remove-tasks`, which returns it to
  `BACKLOG`; a `COMPLETED` task stays in its sprint, so it is first returned to
  `SPRINT` with `rmp task reopen`.

---

### Sub-task Hierarchy

**How do I break a task into sub-tasks?**
```bash
rmp task create -r <name> -t "Write unit tests" \
  -fr "..." -tr "..." -ac "..." \
  --type SUB_TASK --parent 42
```
- The parent task's `subtask_count` is updated automatically.

**How do I list the sub-tasks of a task?**
```bash
rmp task subtasks -r <name> 42           # Direct sub-tasks of task 42, ordered by priority
```

---

### Task Dependencies

**How do I declare that a task depends on another?**
```bash
rmp task add-dep -r <name> 10 5          # Task 10 depends on task 5 (task 5 must complete first)
rmp task remove-dep -r <name> 10 5       # Remove that dependency
```
- Circular dependencies are rejected.

**How do I see what is blocking a task?**
```bash
rmp task blockers -r <name> 10           # Tasks that task 10 depends on and are not yet COMPLETED
```

**How do I see what a task is blocking?**
```bash
rmp task blocking -r <name> 5            # Tasks that depend on task 5 and are waiting for it
```

---

### Sprint Lifecycle

**How do I create a sprint?**
```bash
rmp sprint create -r <name> -t "Auth module" -d "Deliver session-based authentication for every write command."
rmp sprint create -r <name> -t "Auth module" -d "Deliver session-based authentication for every write command." --max-tasks 8   # Cap at 8 active tasks
rmp sprint create -r <name> -t "Auth module" -d "Deliver session-based authentication for every write command." --order 5        # Set the execution order
```
- `-d, --description` must state the sprint's high-level (macro) goal - the development effort it delivers (a new development, a fix, a refactoring, or another kind of change). Together with the title, it must tell a human or an AI agent what the sprint's tasks are aimed at. Detail belongs in the tasks, not here; `"Sprint 5"` is not a description.
- `--order` is a positive integer, unique across the roadmap; the sprint with the lowest order executes first. When omitted, the next available value is auto-assigned.

**How do I update a sprint?**
```bash
rmp sprint update -r <name> <id> -t "Auth and tracing"
rmp sprint update -r <name> <id> -d "Deliver authentication and request tracing for every write command."
rmp sprint update -r <name> <id> --max-tasks 10        # Update the capacity limit
rmp sprint update -r <name> <id> --order 2             # Change the execution order (PENDING/OPEN only)
rmp sprint upd -r <name> <id> -t "Storage refactor" -d "Refactor persistence onto a single write path." --max-tasks 10
```

**How do I add tasks to a sprint?**
```bash
rmp sprint add-tasks -r <name> 1 5,8,12,15
```
- A `BACKLOG` task joins the sprint and becomes `SPRINT` automatically.
- A `SPRINT`, `DOING` or `TESTING` task that belongs to another sprint is moved
  into this one and keeps its status.
- A `COMPLETED` task is refused (exit 6): it stays in the sprint it was completed in.
- Rejected if the tasks that would become active in the sprint take it past its
  `max_tasks` cap. The cap counts `SPRINT`, `DOING` and `TESTING` members only, and
  a named task that is already a member is not counted again.

**How do sprint membership and task status relate?**
- A task in `BACKLOG` belongs to no sprint, and a sprint member is never in
  `BACKLOG`. A task in `SPRINT`, `DOING` or `TESTING` always belongs to a sprint.
- A task leaves the backlog only by joining a sprint (`sprint add-tasks`), and
  returns to it only by leaving one (`sprint remove-tasks`, or `sprint remove`).
  `rmp task stat <id> BACKLOG` is refused for every sprint member.
- A `COMPLETED` task stays in the sprint it was completed in: `sprint add-tasks`,
  `sprint move-tasks` and `sprint remove-tasks` refuse it, and `sprint remove`
  refuses a sprint that holds one. `rmp task reopen` returns it to `SPRINT` in the
  same sprint.
- Application code enforces these rules on every write; the database uses no
  triggers. Upgrading to schema 1.16.0 repairs a roadmap written before them, and
  records each repair in the audit log.

**How do I define the execution order of tasks within a sprint?**
```bash
rmp sprint reorder -r <name> 1 3,1,2        # Task 3 first, then 1, then 2
rmp sprint move-to -r <name> 1 8 0          # Move task 8 to position 0 (top)
rmp sprint top -r <name> 1 8                # Same as above, shorthand
rmp sprint bottom -r <name> 1 8             # Move task 8 to the last position
rmp sprint swap -r <name> 1 3 7             # Swap the positions of tasks 3 and 7
```

**How do I start a sprint?**
```bash
rmp sprint start -r <name> <id>
```
- Only one sprint can be `OPEN` at a time.

**How do I move tasks between sprints?**
```bash
rmp sprint move-tasks -r <name> 1 2 5,6,7   # Move tasks 5, 6, 7 from sprint 1 to sprint 2
```
- Each task keeps its status: a `DOING` task is still `DOING` in sprint 2.
- A `COMPLETED` task is refused, and so is a `CLOSED` source or destination sprint.

**How do I remove tasks from a sprint?**
```bash
rmp sprint remove-tasks -r <name> 1 5,6     # Tasks return to BACKLOG
```
- A `COMPLETED` task is refused (exit 6): it stays in its sprint.

**How do I close a sprint?**
```bash
rmp sprint close -r <name> <id>
rmp sprint close -r <name> <id> --force     # Bypass the active-task check
```

**How do I carry unfinished work over from a closed sprint?**
```bash
rmp sprint add-tasks -r <name> 2 5,6        # Re-parent tasks 5 and 6 into sprint 2
```
- `close --force` leaves the sprint's `SPRINT`, `DOING` and `TESTING` tasks in it.
  `add-tasks` moves them to another sprint and keeps their status. `move-tasks`
  cannot, because it refuses a `CLOSED` source sprint. `COMPLETED` tasks stay in
  the closed sprint.

**How do I reopen a closed sprint?**
```bash
rmp sprint reopen -r <name> <id>
```

**How do I remove a sprint?**
```bash
rmp sprint remove -r <name> <id>
rmp sprint rm -r <name> <id>
```
- A sprint is removable in **any** status. `PENDING`, `OPEN` and `CLOSED` are all
  accepted, so removing does not first require closing, and an `OPEN` sprint is not
  protected from it.
- Every `SPRINT`, `DOING` or `TESTING` member task returns to `BACKLOG`, and the
  sprint record is deleted.
- A sprint that holds a `COMPLETED` task is not removed (exit 6), and nothing
  changes: a completed task stays in the sprint it was completed in.

**Can I have multiple open sprints?**
No. Only one sprint can be `OPEN` at a time. Close the current sprint before starting another.

---

### Work Execution

**How do I start working on a task?**
```bash
rmp task stat -r <name> <id> DOING --commit-open $(git rev-parse HEAD)
```
- `--commit-open` (short `-co`) is **mandatory** on every transition into `DOING`.
  It records the git commit the work starts from, so the task is tied to a point
  in the code history. Without it the command is rejected with exit code 6 and
  nothing changes.
- You supply the hash. `rmp` runs no git command and reads no repository: it
  validates the format and never checks that the commit exists anywhere.
- A hash is 7 to 64 hexadecimal characters — an abbreviated hash, a full SHA-1,
  or a full SHA-256 — accepted in any letter case and stored lowercase.
- `started_at` is set automatically.

**How do I mark a task as ready for testing?**
```bash
rmp task stat -r <name> <id> TESTING        # Sets tested_at automatically
```

**What do I do if a task fails testing?**
```bash
rmp task stat -r <name> <id> DOING --commit-open $(git rev-parse HEAD)
```
- Returning to `DOING` is a transition into `DOING` like any other, so
  `--commit-open` is required again. The new hash **replaces** the previous one:
  the task now starts from where the rework starts.

**How do I complete a task?**
```bash
rmp task stat -r <name> <id> COMPLETED --commit-close $(git rev-parse HEAD)
rmp task stat -r <name> <id> COMPLETED -cc 2578d18 --summary "Implemented OAuth2 with PKCE flow"
```
- `--commit-close` (short `-cc`) is **mandatory** on the transition into
  `COMPLETED`, and records the commit the work is concluded at. Same format
  rules as `--commit-open`.
- `--summary` is optional (max 4096 chars) and only valid on the `TESTING → COMPLETED` transition.
- `closed_at` is set automatically.
- Each commit flag is rejected (exit 6) on any target status other than its own:
  `--commit-open` only on `DOING`, `--commit-close` only on `COMPLETED`.

**How do I bulk-change task status?**
```bash
rmp task stat -r <name> 1,2,3 TESTING
rmp task stat -r <name> 1,2,3 DOING --commit-open 5f93b51   # one hash, every task
```
- A single hash applies to every id in the batch. Batches are fail-fast: if any
  id or any flag is rejected, **no** task in the batch changes.
- A refusal names the ids it is about: `task 99 not found` for one, and
  `tasks 98, 99 not found` for several, in the order you supplied them. A
  repeated id is accepted rather than refused — `1,1` is the same batch as `1`.

**How do I reopen a completed task?**
```bash
rmp task reopen -r <name> <id>              # Returns to SPRINT in its sprint, clears the lifecycle timestamps
rmp task reopen -r <name> 1,2,3             # Bulk reopen
```
- `task reopen` returns a `DOING`, `TESTING` or `COMPLETED` task to `SPRINT` and
  keeps it in its sprint, at the same position.
- It is refused (exit 6) while that sprint is `CLOSED`: run `rmp sprint reopen`
  first.
- Reopening clears `started_at`, `tested_at`, `closed_at`, `completion_summary`
  and `commit_close` — but **preserves `commit_open`**. Reopening withdraws the
  claim that the task was concluded at a given commit; it does not make the work
  stop having started where it started. No command ever clears `commit_open`; the
  next transition into `DOING` replaces it.

**How do I change priority or severity?**
```bash
rmp task prio -r <name> <id> 9              # Priority 0-9
rmp task sev -r <name> <id> 8               # Severity 0-9
rmp task prio -r <name> 1,2,3 7             # Bulk update
```

**How do I record what I found while doing the work?**

Comments are the work log. They are typed and timestamped, and a task or a sprint holds as many as the work needs.
```bash
rmp task comment-add -r <name> <id> --type FINDING --body "The parser accepts the boundary second exactly; no rounding occurs."
rmp task comment-add -r <name> <id> --type DECISION < decision.txt   # body from standard input
rmp task comment-list -r <name> <id>                                 # the whole log, oldest first
rmp task comment-list -r <name> <id> --type DECISION                 # filter by type
rmp task comment-edit -r <name> <comment-id> --type NOTE             # takes the COMMENT's id
rmp task comment-remove -r <name> <comment-id>
```
- A task comment accepts `FINDING`, `HYPOTHESIS`, `TEST`, `DECISION`, `PROGRESS`, `UPDATE`, `NOTE`.
- A sprint comment (`rmp sprint comment-add ...`, same four subcommands) accepts only `FINDING`, `DECISION`, `PROGRESS`, `UPDATE`; the task-only values are rejected with exit code 6, because a sprint records how the sprint went and not the diary of its individual tasks.
- `comment-add` and `comment-list` take the task's or sprint's id; `comment-edit` and `comment-remove` take the comment's own id. Task and sprint comment ids are separate sequences.
- Comments are accepted in every status, including `COMPLETED` and `CLOSED`, and no comment gates a transition.
- The body may be given with `--body` or piped in on standard input, which is how a multi-line entry is written without shell quoting.

---

### Visibility and Reporting

**How is the sprint going? (comprehensive view)**
```bash
rmp sprint show -r <name> <id>
```
Returns: status, task summary (pending/in-progress/completed), progress percentages, severity distribution, criticality distribution, task order, current load, and capacity percentage.

**How many tasks are in each status? (metrics and velocity)**
```bash
rmp sprint stats -r <name> <id>
```
Returns: total tasks, completed tasks, progress percentage, status distribution, task order, velocity (tasks/day, CLOSED sprints only), days elapsed, and burndown series. The JSON also carries `days_remaining`, which is **always null**: a sprint has no end date, so there is nothing to count down to.

**What tasks are still open in the sprint?**
```bash
rmp sprint open-tasks -r <name> <id>                    # SPRINT + DOING + TESTING only
rmp sprint open-tasks -r <name> <id> --order-by-priority
```

**How do I list all tasks in a sprint?**
```bash
rmp sprint tasks -r <name> <id>
rmp sprint tasks -r <name> <id> --order-by-priority
```

**How do I see a task's full audit history?**
```bash
rmp audit history -r <name> TASK <id>
```

**What happened recently?**
```bash
rmp audit list -r <name> --limit 20
rmp audit list -r <name> --since 2026-03-20
rmp audit list -r <name> --since 2026-03-01 --until 2026-03-31
rmp audit list -r <name> --entity-type SPRINT
```

**How do I see audit statistics?**
```bash
rmp audit stats -r <name>
rmp audit stats -r <name> --since 2026-03-01 --until 2026-03-31
```

**What does an audit entry contain?**

Seven fields: `id`, `operation`, `entity_type`, `entity_id`, `performed_at`, and
two that are filled in only where the operation has something to put in them:

- `commit_hash` - the git commit that brackets a task's development work. Written
  on exactly two operations: `TASK_STATUS_DOING` records the `--commit-open` value
  and `TASK_STATUS_COMPLETED` records the `--commit-close` value. Entries are never
  rewritten, so the audit log keeps the commit that concluded a task even after
  `task reopen` clears it from the task itself.
- `related_entity_id` - the counterpart entity of the operation, when it has one.
  Adding a task to a sprint writes two mirrored entries, one against the sprint
  naming the task and one against the task naming the sprint, so each side of the
  operation is complete on its own. Removing a task from a sprint, moving one
  between sprints, and adding or removing a dependency behave the same way.

Four values in the catalogue are marked legacy: no command writes them any more,
but `--operation` still accepts them so entries recorded before schema 1.12.0 stay
reachable by name. [DOCS/commands/audit.md](DOCS/commands/audit.md) describes the
whole catalogue, both fields, the legacy values, and the 1.11.0 to 1.12.0 migration
that introduced the two columns.

---

### Knowledge Graph

**What is the knowledge graph?**

Each roadmap owns one free-form, queryable graph backed by GoGraph. It captures the project's elements (specs, code, decisions, dependencies) and the relationships between them, so an AI agent can answer questions about the project without re-reading every source file. The graph is independent of the SQLite tasks/sprints data and is accessed through Cypher.

**How do I start using it?**

Start the roadmap's graph server and leave it running. It is the only process that opens the graph, and starting one against a roadmap that has never had a graph is what creates it:

```bash
rmp graph serve -r myproject
```

It is long-lived and prints the socket it bound, so run it in another terminal or in the background and wait for that line before sending anything. Every statement then goes through `rmp graph client`, which needs that server for every statement and opens nothing itself.

**How do I record knowledge in the graph?**
```bash
rmp graph client -r myproject \
  --query "MERGE (s:Spec {key:'user-authentication'}) MERGE (c:Code {path:'internal/auth/jwt.go'}) MERGE (s)-[:IMPLEMENTED_BY]->(c)"
```

**How do I read or traverse the graph?**
```bash
rmp graph client -r myproject \
  --query "MATCH (s:Spec)-[:IMPLEMENTED_BY]->(c:Code) RETURN s.key, c.path"
rmp graph client -r myproject \
  --query "MATCH path = (s:Spec {key:'user-authentication'})-[:DEPENDS_ON*1..3]->(d:Dependency) RETURN path"
```

**How do I update or delete graph elements?**
```bash
rmp graph client -r myproject \
  --query "MATCH (s:Spec {key:'user-authentication'}) SET s.status = 'implemented'"
rmp graph client -r myproject \
  --query "MATCH (d:Decision {key:'use-sessions'}) DETACH DELETE d"
```

**How do I tell what a statement actually changed?**

A statement that changes the graph publishes a `counters` object beside its result,
naming the effects it applied — nodes and relationships created and deleted, properties
written, labels added and removed, indexes and constraints added and dropped.

```bash
rmp graph client -r myproject \
  --query "CREATE (:Spec {key:'rate-limiting', status:'draft'})"
```
```json
{
  "ok": true,
  "counters": {
    "nodesCreated": 1,
    "propertiesWritten": 2,
    "labelsAdded": 1
  }
}
```

A counter that is zero is left out, and a statement that changed **nothing** carries no
`counters` key at all — every read, a `MERGE` that matched an existing element, a
`DELETE` whose pattern matched no row — so it produces exactly the bytes it produced
before the member existed and no existing script needs a change. The figures are a
property of the statement and the graph, so they do not move between runs; they are
published on the command line and nowhere else, because the web interface's graph page
renders a `{nodes, edges}` document that carries no `counters` member.

One member, `propertiesWritten`, carries property assignments and property removals as a
single figure. The Bolt protocol every result crosses has one property counter and no
counterpart for a removal, so the split does not survive the trip; the key is named for
what it carries. So a `REMOVE` that reports `propertiesWritten` is correct, not a defect.
See
[DOCS/commands/graph.md](DOCS/commands/graph.md#what-a-statement-changed-the-counters-member).

**How many graph subcommands are there?**

Two: `serve` and `client`. `serve` runs no statement of its own — it opens the roadmap's graph, holds it, and answers over a Unix domain socket. `client` runs any Cypher statement the engine accepts — a read, a write, a deletion, index and constraint DDL, and the `SHOW INDEXES` / `SHOW CONSTRAINTS` listings — by sending it to that server.

`execute`, `create`, `query`, `update`, `delete` and `search` were subcommands of `rmp graph` and are not any more: each is now an unresolved subcommand name and exits 127. Five of them existed to enforce an operation class, and once that enforcement was withdrawn nothing distinguished them. `execute` went for a different reason: it opened the store for a single statement, which cannot coexist with a server that holds that store for its whole lifetime. There is no one-shot form and none is planned.

Because nothing is checked, the effect of a statement is decided by its Cypher alone. There is no subcommand whose contract is "this cannot delete", so the guarantee you need about a statement is a guarantee about the text you supply.

**How do I see what a statement will do before running it?**

Prefix it with `EXPLAIN` to have it planned and **not executed**, or with `PROFILE` to
run it and measure every operator.

```bash
# Plan only: declared columns, no rows, and the plan under "plan"
rmp graph client -r myproject --query "EXPLAIN MATCH (s:Spec) RETURN s.key"

# Run and measure: real rows, and the cost of each operator under "profile"
rmp graph client -r myproject --query "PROFILE MATCH (s:Spec) RETURN s.key"
```

The two members are never both present, so an estimate can never be read as a
measurement: `EXPLAIN` carries the planner's `estimatedRows`, `PROFILE` carries the
measured `rows`, `timeNs` and `dbHits`. An `EXPLAIN` executes nothing, so it never
carries the `counters` a real write reports. A `PROFILE` of a **writing** statement
performs the write, once, and carries its `counters` after the `profile`, so `PROFILE`
is not a way to inspect a write safely — use `EXPLAIN` for that. Neither prefix is
accepted on a schema statement.

Two presence rules decide what a `profile` figure means, and both are read wrongly at
first sight: an **absent** `dbHits` means nobody counted that operator's storage
accesses rather than that there were none, and a `rowsRemovedByFilter` of `0` is a
genuine finding while its **absence** means the operator has no rejection mechanism at
all. `timeNs` is inclusive of an operator's children, so summing a tree double-counts
every level. See [DOCS/commands/graph.md](DOCS/commands/graph.md#query-plans-explain-and-profile).

**Is there a limit on how long a graph field can be?**

Yes — a field goes into two durable formats and they do not bound it alike. Both bounds
are the engine's rather than Groadmap's, which checks no field length and cannot, because
a statement's fields are the values its expressions produce. A committed write goes into
a write-ahead log; a later checkpoint folds the committed state into a snapshot. The log
bounds a label or a property key at 65535 bytes and a property value at 4294967295
bytes; the snapshot bounds a label or a key at 1 MiB and a property value at 1 GiB. **For a property value the snapshot binds at a quarter of the
log's figure, and 1 GiB is the number to write under.**

The two bounds fail differently, and that is the part worth knowing:

- **Too long for the log** and the statement is refused. Nothing is written, the store
  stays usable, and the invocation exits 1 with a line of its own, so that "shorten a
  value" can be told from "correct your syntax":
  `Error: graph engine error: graph field too long; nothing was written. Shorten the field the engine names: <engine diagnostic>`.
  The engine's diagnostic at the end names the field kind and both figures.
- **Short enough to commit and too long to fold** — a property value between 1 GiB and
  4 GiB — and the write succeeds and exits 0, and then **every checkpoint of that graph
  fails from that moment on**, at every due instant of the server's cadence and at
  shutdown. Unlike every other checkpoint failure this one cannot
  heal, because the offending field is committed graph state: the write-ahead log is
  never folded again and never reclaimed, so it grows and every open replays more of it.
  The report is on the server's stderr, repeated at every attempt, until a statement
  shortens or removes the field.

See [DOCS/commands/graph.md](DOCS/commands/graph.md#how-long-a-field-may-be).

**What does `rmp graph serve` do, and do I need it?**

You do need it. `rmp graph serve` opens a roadmap's graph once and answers Cypher over a Unix domain socket until you stop it, and it is the only process that opens that store — so a caller pays one store open for a whole working session instead of one per statement, and statements that would otherwise serialise on the store's exclusive lock run concurrently under the store's MVCC instead. While no server runs for a roadmap, that roadmap's graph is unreachable rather than empty: `rmp graph client` fails with exit code 1, and the graph page is unavailable. The data is untouched throughout.

```bash
# Hold the graph open until Ctrl+C; it prints the socket it bound
rmp graph serve -r myproject

# Send a statement to that server
rmp graph client -r myproject --query "MATCH (n:Spec) RETURN n.key"
```

Starting a server is also what **creates** a roadmap's graph: against a roadmap that has never had one, `serve` creates `~/.roadmaps/<name>/graph/` and serves it empty. A `serve` that is refused creates nothing.

**A store in the earlier on-disk format is backed up before it is converted.** The graph engine converts a store whose write-ahead log is still in the single-file format one way, the first time it opens it. `serve` copies such a store to `~/.roadmaps/<name>/graph-backup-<T>/` (`<T>` the UTC instant, `YYYYMMDDTHHMMSSZ`) before opening it, and removes the copy once the conversion has succeeded, reporting both on stderr. A backup that cannot be completed stops the start with exit code 1 and leaves the store unconverted. A build pinned to an earlier engine cannot open a converted store, and after a successful conversion there is no way back. See [DOCS/commands/graph.md](DOCS/commands/graph.md#a-store-in-the-earlier-format-is-backed-up-before-it-is-converted).

**One server per roadmap.** The store's lock is the interlock: a second `rmp graph serve` for the same roadmap cannot take it, exits 1, and leaves the first server's socket untouched. Stopping a server with `Ctrl+C` drains the work in flight, checkpoints if the log has grown, releases the lock and removes the socket, and exits 0. While it runs, the server folds the write-ahead log on a cadence, but only when the log has grown since the last fold, so an idle server writes nothing to the store; records a killed server left unfolded are folded at the first due instant. A failed fold fails no write: it is reported on the server's stderr and retried at the next due instant.

**Access control is the filesystem and nothing else.** The socket is mode `0600` inside a roadmap home that is `0700`, and `serve` re-establishes `0700` on `~/.roadmaps/` and the roadmap home each time it starts (a directory it cannot fix fails the start with exit code 1). On Linux, macOS, FreeBSD and OpenBSD the socket is never connectable under a wider mode at any instant, whatever the umask: it is bound in a private staging directory and then linked into place. On Windows the mode only toggles read-only, and access is the directory's access-control list. There is no authentication and no transport security (the server prints a warning for each at startup), and any caller that can open the socket can read, write, delete and change the schema of that roadmap's graph.

**`--socket` is accepted by both subcommands** and both default it to `~/.roadmaps/<name>/graph.sock`. It names *which socket is bound and which socket is connected to*, and nothing else — there is nothing else for it to select. Write it on `client` when the server was started with the same flag.

**The socket path has a length limit, and the default path can cross it.** The operating system bounds how long a Unix domain socket path may be — 107 bytes on Linux and Windows, 103 on macOS, FreeBSD and OpenBSD, counted in bytes rather than characters. A resolved path over that bound names a socket no process can create, so `serve` and `client` both refuse the invocation with exit code 1 and the web interface's graph data endpoint answers HTTP 500. This is not only a `--socket` concern: `~/.roadmaps/<name>/graph.sock` crosses the bound on its own under a deep enough home directory, with no unusual roadmap name. For `serve` on Linux, macOS, FreeBSD and OpenBSD the limit is 8 bytes lower for the default `graph.sock`, because the server first binds at a slightly longer transient path; the refusal line reports the limit in force. On the command line the way back is `--socket` naming a path within the reported limit, given to both ends of the pair: the server binds it and the client reaches it, and that roadmap works normally. The web page has no such flag, so its only remedy is a shorter home directory or a shorter roadmap name. See [DOCS/commands/graph.md](DOCS/commands/graph.md#the-socket-path-has-a-length-limit).

**One caution.** `--socket` moves the socket off the default path, and the web interface cannot follow it: it is an HTTP handler with no command line, and no request parameter carries a socket path, so a server started with `--socket` leaves that roadmap's graph page unavailable — HTTP 503, the same answer it gives for a roadmap nobody is serving — for as long as it runs. Start a server without the flag whenever the same roadmap is also browsed. See [DOCS/commands/graph.md](DOCS/commands/graph.md#running-a-graph-server).

**Can I pipe a statement instead of using `--query`?**
```bash
echo "MATCH (n) RETURN count(n)" | rmp graph client -r myproject
cat query.cypher | rmp graph client -r myproject
```
When `--query` is absent, the statement is read from standard input under a bound. See [DOCS/commands/graph.md](DOCS/commands/graph.md) for full details.

**Where is the graph stored?**

Under the roadmap's home directory at `~/.roadmaps/<name>/graph/` (a directory, permissions `0700`), created by `rmp graph serve`. On a platform with POSIX file modes every directory below it is `0700` and every file `0600` from the moment it is created, because `rmp graph serve` runs under a umask of `0077`, and an entry already wider when the server starts is brought to its mode before the store is opened. Removing the roadmap deletes its graph along with the rest of the home directory.

---

### Web Interface

**What is `rmp web`?**

A browser-based view of everything the CLI manages. It starts an HTTP server embedded in the `rmp` binary that lists every roadmap under `~/.roadmaps/`. Selecting a roadmap lands you on its sprints page with the current sprint selected; from there a separate page lists every task of the roadmap, another shows the roadmap's full audit log (paginated, most recent first), and another shows an interactive visualisation of its knowledge graph.

Every page is read-only and the CLI remains the sole write path for roadmaps, tasks, sprints, comments and the audit log. **The knowledge-graph page's query bar is the one exception**: it submits a Cypher statement that the server executes as written, so a statement that creates, changes or deletes graph data does so, over a `GET` that nothing authenticates.

```bash
# Start on the default host (loopback) and port and open the browser
rmp web

# Start without launching a browser; just print the served URL
rmp web --no-open

# Choose a port, or expose the interface on the network (explicit opt-in)
rmp web --port 9000
rmp web --host 0.0.0.0 --port 9000
```

On startup the served URL is printed as JSON (`{"url": "http://127.0.0.1:8787"}`); the `url` reflects the actual bound host and port. When `--port` is omitted and `8787` is in use, the server falls back to an OS-chosen ephemeral port so it still starts.

**What makes it different from every other command?**

- **Read-only, with one exception.** No route creates, edits or deletes a roadmap, task, sprint, comment or audit entry, and serving a page writes no rows and no audit-log entry. Only `GET`/`HEAD` are accepted (any other method returns HTTP 405). The exception is the graph data endpoint: it sends the statement the query bar gives it to the roadmap's graph server, so a statement that writes is committed there. The endpoint opens no store and takes no lock of its own, and a page load that runs no write leaves the graph store byte for byte as it found it.
- **No `-r` flag.** It is the one command exempt from the always-required-roadmap rule; it lists all roadmaps and you pick one in the browser.
- **Long-lived.** It keeps serving until interrupted; `Ctrl+C` (`SIGINT`) or `SIGTERM` shuts it down gracefully (exit 0).
- **It tells you what went wrong.** Because a per-request failure never stops the server, the browser is given a deliberately opaque `internal server error` and the detail goes to the console instead: one structured `log/slog` line on stderr per failure, naming the request, the status, and the underlying error, with UTC timestamps. A rejected query-bar query is a `WARN`, and so is a request refused with HTTP 403 by the host or site checks, and a graph server that is not running — the page reports HTTP 503 for it, because starting the server clears the condition and nothing in this server is at fault. A server failure is an `ERROR`. A request abandoned by its client before it was answered is answered HTTP 499 and recorded once at `INFO` as `request abandoned by client`, never as an error; a browser disconnect stops a running graph statement, which then writes nothing unless it had already committed. Successful requests, 404s and 405s stay silent, and stdout still carries only the URL object. See [DOCS/commands/web.md](DOCS/commands/web.md#console-log).
- **A tasks list.** The Tasks page lists the roadmap's tasks, of any status, in one table: ID, title, type, status, severity, priority and created date, with the title linking to that task's own page. Its footer states `Showing a to b of n entries`, offers 10, 25, 50 or 100 rows per page (25 by default), and paginates the list.
- **Server-side filters in the URL, remembered in a cookie.** The list card's header carries a filter bar: a search box matching the task title and the `#id` reference, a dropdown for sprint (including "no sprint"), and multi-select dropdowns of checkboxes for status and type, applied with an Apply button. Several statuses, or several types, combine by OR; the criteria of different dimensions combine by AND. Filtering and pagination are carried by the query parameters `q`, `sprint`, `status`, `type`, `page` and `size` (`status` and `type` repeatable), so a filtered page is a link you can bookmark or share. The filter state (never the page) is also stored in the server-set cookie `rmp_tasks_filters`, shared by every roadmap: a request with none of those parameters, such as the sidebar's Tasks link, restores it, and with no cookie the page shows every status except `COMPLETED`. The status and type dropdowns open through the vendored Tabler script; the page loads no script of its own. An invalid value is ignored rather than reported as an error.
- **A graph query bar with a time budget.** The knowledge-graph page is driven by an editable Cypher statement with a node-limit dropdown. The statement is executed as written — the endpoint does not examine it, so a `CREATE`, a `SET` or a `DETACH DELETE` typed into the box is executed and committed against the roadmap's knowledge graph. Each statement runs under a 5-second budget: the budget bounds the **work** the statement causes, while the node limit bounds only the **result** it returns, so a query that scans a Cartesian product is stopped even though its response would be tiny. A cancelled or failed statement is reported in place and the page keeps working. The statement is sent to the roadmap's graph server, on the socket path derived from the roadmap name; with no server running there the page reports HTTP 503, which starting one clears. A server started with `--socket` cannot be reached from here at all, because the endpoint has no way to receive a path, and it leaves the page unavailable for as long as it runs.
- **Tabler dark-theme UI.** The interface is built on the vendored Tabler admin-dashboard framework in its dark theme: a navigation sidebar (which collapses to a hamburger menu on small viewports), a top navbar naming the selected roadmap, page headers whose title names the view you are on (Sprints, Tasks, Audit, Knowledge graph), and Tabler cards, tables, and badges. In the dark theme, badge text and the keyboard focus outline meet WCAG 2.2 AA contrast. On the Sprints page each of the three tabs carries a count badge in the colour of the sprint status that tab groups.
- **Self-contained and offline.** Every asset (HTML, CSS, JavaScript, the vendored Tabler framework and D3.js graph library with the d3-sankey plugin, the Inter font, and the Tabler Icons SVG icons, which pages render inline) is embedded in the binary via `go:embed`, and every file asset is served only from `/static/`; no page references a CDN, a remote font host, or any other remote origin, and the server makes no outbound request.
- **Loopback by default, with a port check, an optional host allowlist and a cross-site refusal.** It binds the loopback interface (`127.0.0.1`), so no other machine can connect to it. The bind does not decide which requests are served, because a local browser connects on behalf of any page it loads: every request must name the bound port, and a request whose `Sec-Fetch-Site` is other than `same-origin` or `none`, or whose `Origin` is foreign or `null`, is refused on every method, links from other sites included. A refusal is HTTP 403 with the plain-text line `host not allowed` or `origin not allowed`. Any host name is accepted by default, so the machine's own names and VPN names such as Tailscale MagicDNS reach it; this does not stop DNS rebinding, and `--allow-host name[,name...]` restricts the accepted names to `localhost`, the bind's base names, the machine's own names and those listed. A command-line client that sends neither header, such as `curl`, is served. Exposing it on the network is the explicit opt-in via `--host 0.0.0.0` (or any other non-loopback address), which also prints a network-exposure warning to stderr. Because the graph data endpoint executes the statement it is given, that opt-in is a **write** grant over every roadmap's knowledge graph and not a read grant: the server has no login, no token and no session. Roadmap names from the URL are validated before any filesystem path is built (path-traversal guard).
- **Responsive, mobile-first.** Every page, including the graph visualisation, adapts to small touch viewports.
- **A page per task.** Each task has its own read-only page at `/roadmaps/{name}/tasks/{id}`, with every task field, a small context of the sprint it belongs to (its position in the sprint and the sprint's progress), and links to its parent, dependencies and the tasks it blocks.
- **Comments are visible.** A task's page carries a Comments card with the task's comments as a chronological timeline, and a sprint's own page carries a Comments card with the sprint's log. Both are oldest first and read-only: comments are displayed, never written, from the browser.

See [DOCS/commands/web.md](DOCS/commands/web.md) for the full route list, the tasks page in detail, the graph query bar, and the exit codes.

---

### Important Distinctions

**What is the difference between Priority and Severity?**

- **Priority (0-9)**: business urgency, set by the Product Owner.
  - `rmp task prio -r <name> <id> 9` / filter: `--priority 8` (threshold: 8 and above)
- **Severity (0-9)**: technical impact, set by the engineering team.
  - `rmp task sev -r <name> <id> 8` / filter: `--severity 8` (threshold: 8 and above)

Both scales run 0 (lowest) to 9 (highest). Use them independently.

**What is the difference between `sprint show` and `sprint stats`?**

- `sprint show` — operational view: task composition, severity/criticality distributions, capacity load.
- `sprint stats` — metric view: velocity, burndown, days elapsed, progress percentage.

**What is the difference between sprint order and task priority?**

**Sprint task order** controls the execution sequence within a sprint — the order `rmp task next` returns tasks:
```bash
rmp sprint reorder -r <name> 1 5,3,1,2
rmp task next -r <name>                   # Returns task 5 first
```

**Priority** is a planning attribute for filtering and backlog grooming:
```bash
rmp backlog show-next -r <name> 5         # Top 5 by priority for sprint planning
rmp task list -r <name> --priority 8      # Priority 8 and above
```

(Distinct from both is a sprint's own `--order`, which sequences the sprints themselves across the roadmap.)

**Where is the data stored?**

In `~/.roadmaps/` with permissions `0700`. Each roadmap is an independent directory `~/.roadmaps/<name>/` holding its own SQLite database at `project.db`. Legacy single-file roadmaps are migrated automatically on first use. No external services or cloud required.

**How do I get help on any command?**
```bash
rmp --help
rmp task --help
rmp task create --help
rmp sprint --help
rmp sprint show --help
```

---

### For AI Agents

Groadmap exposes a machine-readable contract that fully describes the CLI surface in a single JSON document. AI agents and automated callers should fetch this contract once and use it as the canonical reference instead of scraping `--help` output.

**Fetch the whole contract:**
```bash
rmp --ai-help        # global flag form
rmp ai-help          # equivalent top-level command
```

**Scope to one command or subcommand:**
```bash
rmp task --ai-help              # one command and all its subcommands
rmp task create --ai-help       # a single subcommand
```

The contract is pretty-printed JSON on stdout (2-space indent, trailing newline, UTF-8) with `schema_version`, `tool`, `conventions`, `exit_codes`, `enums`, `global_flags`, `commands`, `common_workflows`, and `pitfalls`. The JSON shape is specified in `SPEC/DATA_FORMATS.md § AI Agent Contract`. `--ai-help` wins over any other action flag: combining it with `task create` flags emits the contract and persists nothing.

**Discoverability surfaces for agents that did not start at the contract:**

- Every `--help` output carries `AI agents usage: run \`rmp --ai-help\` for a machine-readable command contract.` on the line immediately after its `Usage:` line. The global help (`rmp --help`, `rmp -h`, `rmp help`, and bare `rmp`) opens with the title `Groadmap v<version> - A CLI tool for managing technical roadmaps`, where `<version>` is the version `rmp --version` reports.
- Every `Error: ...` line on stderr is followed by the same hint after a blank line.
- Setting `AI_AGENT=1` in the environment prepends the same hint as the first line of stderr on every invocation. Only the literal string `1` enables this; other values (including `true`, `yes`, `0`) are silent. When `AI_AGENT=1` is active and an error occurs, the hint is emitted exactly once at the top.

**The `.rmp` file: how an agent learns which roadmap and which socket to use.**

A project may carry a `.rmp` file at its root. It is a small key-value file: one `key = value` per line, `#` starting a comment, blank lines ignored. Two keys are defined:

| Key | Value |
|-----|-------|
| `roadmap` | The roadmap name to pass as `-r` |
| `socket` | The Unix domain socket to pass as `--socket`, to `rmp graph serve` and `rmp graph client` alike |

```ini
# the roadmap this repository plans against
roadmap = groadmap

# the socket both ends of the graph pair bind and connect to
socket = /run/user/1000/groadmap-graph.sock
```

A file whose entire content is a bare name on one line is still read as the roadmap name, so a `.rmp` written before the keys existed keeps working unchanged.

**The `rmp` binary does not read this file.** No command looks for it, no flag defaults from it, and nothing in the binary would behave differently if it were deleted; there is no reference to `.rmp` anywhere in the source. The convention belongs to the agent-side skill that drives the CLI: the skill reads the file and puts what it finds on the command line, passing a declared `socket` as `--socket` to `rmp graph serve` and to `rmp graph client` alike, so that the server and the client of one project agree on a socket without either being told a path by hand. Documenting it as a CLI feature would be false, which is why it is documented here as what it is — a convention between a project and the agent working on it, honoured by the agent and not by the tool.

**What are the shorthand aliases?**
- `rmp t` = `rmp task`
- `rmp s` = `rmp sprint`
- `rmp road` = `rmp roadmap`
- `rmp bl` = `rmp backlog`
- `rmp aud` = `rmp audit`
- `rmp new` = `rmp create` (subcommand alias, e.g. `rmp task new`)
- `rmp ls` = `rmp list` (subcommand alias, e.g. `rmp task ls`)
- `rmp rm` = `rmp remove` (subcommand alias, e.g. `rmp task rm`)
- `rmp upd` = `rmp update` (subcommand alias, e.g. `rmp sprint upd`)

**What if I get the "No roadmap selected" error?**
```bash
rmp roadmap list               # See which roadmaps exist
rmp <command> -r <name> ...    # Pass -r explicitly; there is no default roadmap
```

**How are timestamps tracked automatically?**
- `started_at` — set when a task moves to `DOING`
- `tested_at` — set when a task moves to `TESTING`
- `closed_at` — set when a task moves to `COMPLETED`
- All three are cleared when a task is reopened to `SPRINT`, and when it leaves
  its sprint and returns to `BACKLOG`

**How are commit hashes tracked?**
- `commit_open` — the commit the work starts from, supplied with `--commit-open`
  on every transition into `DOING`
- `commit_close` — the commit the work is concluded at, supplied with
  `--commit-close` on the transition into `COMPLETED`
- Neither is derived: `rmp` runs no git command and reads no repository
- Reopening (`task reopen`) and returning to `BACKLOG` (`sprint remove-tasks` or
  `sprint remove`) clear `commit_close` and preserve `commit_open`. This is deliberately asymmetric with the timestamps above,
  which are all cleared.

## License

MIT License - see [LICENSE](LICENSE) for details.
