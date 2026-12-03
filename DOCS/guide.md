# Groadmap Guide

Reference and concepts for Groadmap: installation details, roadmap selection, commands, conventions, exit codes, and project layout. Back to the [README](../README.md); see also the [FAQ](faq.md), which holds the web interface details under [Web Interface](faq.md#web-interface).

## Installation

### Quick Install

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

Run it after `rmp` has been installed or upgraded, and whenever the `rmp-version` a skill declares in its frontmatter differs from the version `rmp --version` writes. Run it once per such occasion: when the two still differ after a successful run, the installed `rmp` is older than the skills on `main`, so upgrade `rmp` itself rather than running the command again. It is non-interactive and asks for no confirmation; every run replaces both skills entirely and leaves other skills untouched. It installs into the first of three skills directories that accepts them — the machine-wide managed settings directory's `.claude/skills` (`/etc/claude-code/.claude/skills` on Linux), then `$CLAUDE_CONFIG_DIR/skills` or `~/.claude/skills`, then `.claude/skills` in the current directory — reporting each one it could not use with a warning, and it never asks for `sudo`. It needs network access to `github.com`; no checksum exists for a branch archive, so it relies on HTTPS and on validating the archive's structure. See [DOCS/commands/skills.md](commands/skills.md).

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

Agentic workflows drive Groadmap through two skills shipped in this repository under `skills/`: `roadmap-manager`, which plans and audits roadmaps, sprints, and tasks and their comment logs entirely through the `rmp` CLI (its SQLite database is the single source of truth), and `knowledge-authority`, which operates the knowledge graph through `rmp graph serve` and `rmp graph client`. Install them with the installer or with `rmp skills install` (see [Agent Skills](#agent-skills)). Once installed, refer to the project's roadmap simply by asking about tasks, sprints, the backlog, or what to work on next, and the skill issues the appropriate `rmp` commands.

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
| `roadmap` | Roadmap management (create, list, remove) | [DOCS/commands/roadmap.md](commands/roadmap.md) |
| `task` | Task management (create, edit, list, get, next, status, priority, severity, dependencies, comments) | [DOCS/commands/task.md](commands/task.md) |
| `sprint` | Sprint management with lifecycle control, reporting, task ordering, and comments | [DOCS/commands/sprint.md](commands/sprint.md) |
| `backlog` | Backlog planning views (list and show-next) | [DOCS/commands/backlog.md](commands/backlog.md) |
| `stats` | Roadmap-wide statistics and velocity | [DOCS/commands/stats.md](commands/stats.md) |
| `audit` | Audit log and entity history | [DOCS/commands/audit.md](commands/audit.md) |
| `graph` | Knowledge graph: hold a roadmap's graph open over a Unix domain socket (`serve`) and send Cypher statements to that server (`client`) | [DOCS/commands/graph.md](commands/graph.md) |
| `web` | Self-contained web interface for all roadmaps and their knowledge graphs; read-only except the graph query bar, which executes the statement it is given | [DOCS/commands/web.md](commands/web.md) |
| `skills` | Install the agent skills `roadmap-manager` and `knowledge-authority` from the repository's `main` branch (`install`) | [DOCS/commands/skills.md](commands/skills.md) |
| `ai-help` | Emit the AI Agent Contract (machine-readable JSON for automated callers) | [DOCS/commands/ai-help.md](commands/ai-help.md) |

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

- **Roadmap selection**: every command (except `roadmap list/create/remove`, `web`, `skills install`, and `ai-help`) requires `-r <roadmap>`; there is no default roadmap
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
