# Groadmap

**A local roadmap manager for developers and AI agents.** Plan tasks and
sprints, keep a log of what you learn, and map your project's knowledge, all
from one command-line tool.

[![CI](https://github.com/FlavioCFOliveira/Groadmap/actions/workflows/ci.yml/badge.svg)](https://github.com/FlavioCFOliveira/Groadmap/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/FlavioCFOliveira/Groadmap)](https://github.com/FlavioCFOliveira/Groadmap/releases/latest)
[![Go Version](https://img.shields.io/github/go-mod/go-version/FlavioCFOliveira/Groadmap)](go.mod)
[![Go Report Card](https://goreportcard.com/badge/github.com/FlavioCFOliveira/Groadmap)](https://goreportcard.com/report/github.com/FlavioCFOliveira/Groadmap)
[![Go Reference](https://pkg.go.dev/badge/github.com/FlavioCFOliveira/Groadmap.svg)](https://pkg.go.dev/github.com/FlavioCFOliveira/Groadmap)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

Groadmap installs a single program, `rmp`. Each roadmap is a SQLite file on
your own machine: no server, no account, no cloud. Every command returns JSON,
so scripts and AI agents can use it as easily as people can.

## Features

- **Tasks and sprints.** Create tasks, group them into sprints, set their
  order, and move them through a fixed workflow:
  `BACKLOG` → `SPRINT` → `DOING` → `TESTING` → `COMPLETED`.
- **Work log.** Add typed comments to tasks and sprints (`FINDING`,
  `DECISION`, `TEST`, `PROGRESS`, and more) to record what was found and why
  it was decided.
- **Full history.** Every change is recorded automatically. Sprint reports,
  velocity, and burndown show how the work is going.
- **Dependencies and subtasks.** Block one task on another (cycles are
  rejected) and split large tasks into smaller ones.
- **Knowledge graph.** Store specs, code, decisions, and the links between
  them in a graph per roadmap, and query it with Cypher.
- **Web interface.** `rmp web` opens every roadmap in your browser: sprints,
  tasks, history, and an interactive view of the graph.
- **Built for AI agents.** `rmp --ai-help` describes the whole CLI in one JSON
  document, and two ready-made Claude Code skills let an agent manage the
  roadmap for you.
- **One static binary.** Linux, macOS, and Windows (`amd64`, `arm64`),
  FreeBSD (`amd64`), and OpenBSD (`amd64`, `arm64`).

## Installation

### Quick install

```bash
curl -fsSL https://raw.githubusercontent.com/FlavioCFOliveira/Groadmap/main/install.sh | bash
```

The script finds your platform, downloads the latest release, checks its
SHA-256 checksum, and installs `rmp`. Run it again to update. Details are in
the [Guide](DOCS/guide.md#quick-install).

### Agent skills (optional)

```bash
curl -fsSL https://raw.githubusercontent.com/FlavioCFOliveira/Groadmap/main/install-skills.sh | bash
```

This installs the `roadmap-manager` and `knowledge-authority` skills for
Claude Code. If `rmp` is already installed, `rmp skills install` does the
same. See the [Guide](DOCS/guide.md#agent-skills).

### From source

```bash
git clone https://github.com/FlavioCFOliveira/Groadmap.git
cd Groadmap
go build -o ./bin/ ./cmd/rmp
```

Then copy `./bin/rmp` to a directory on your `PATH`.

## Quick Start

```bash
# 1. Create a roadmap
rmp roadmap create webshop

# 2. Add a task
rmp task create -r webshop -t "Add password reset" \
  -fr "Users can reset a forgotten password" \
  -tr "Signed, expiring reset token sent by email" \
  -ac "A reset link changes the password once"

# 3. Plan a sprint and start it
rmp sprint create -r webshop -t "Account security" -d "Deliver self-service password recovery."
rmp sprint add-tasks -r webshop 1 1
rmp sprint start -r webshop 1

# 4. Work on the next task and log a decision
rmp task next -r webshop
rmp task stat -r webshop 1 DOING --commit-open $(git rev-parse HEAD)
rmp task comment-add -r webshop 1 --type DECISION --body "Reset tokens expire after 30 minutes."

# 5. Check progress, in the terminal or in the browser
rmp sprint show -r webshop 1
rmp web
```

Every command that works inside a roadmap needs `-r <roadmap>`; there is no
default roadmap. Run `rmp --help` or `rmp <command> --help` to see all
commands and flags.

### Knowledge graph

Start the graph server in one terminal, then send it Cypher from another:

```bash
rmp graph serve -r webshop

rmp graph client -r webshop \
  --query "MERGE (s:Spec {key:'password-reset'}) MERGE (c:Code {path:'internal/auth/reset.go'}) MERGE (s)-[:IMPLEMENTED_BY]->(c)"
rmp graph client -r webshop \
  --query "MATCH (s:Spec)-[:IMPLEMENTED_BY]->(c:Code) RETURN s.key, c.path"
```

## Documentation

| Document | What it covers |
|----------|----------------|
| [Guide](DOCS/guide.md) | Installation details, commands, conventions, exit codes |
| [FAQ](DOCS/faq.md) | Planning, sprints, the knowledge graph, the web interface, AI agents |
| [Command reference](DOCS/commands/) | One page per command: [roadmap](DOCS/commands/roadmap.md), [task](DOCS/commands/task.md), [sprint](DOCS/commands/sprint.md), [backlog](DOCS/commands/backlog.md), [stats](DOCS/commands/stats.md), [audit](DOCS/commands/audit.md), [graph](DOCS/commands/graph.md), [web](DOCS/commands/web.md), [skills](DOCS/commands/skills.md), [ai-help](DOCS/commands/ai-help.md) |
| [SPEC/](SPEC/) | The technical specification |
| [CHANGELOG](CHANGELOG.md) | Release history |

## Contributing

Contributions are welcome. Before you open a pull request, run the checks and
the end-to-end tests:

```bash
make check                    # format, vet, test, build, lint, security scan
python3 tests/run_tests.py    # end-to-end tests against ./bin/rmp
```

`make check` needs `golangci-lint` and `gosec` at the versions pinned in the
[Makefile](Makefile); [SPEC/BUILD.md](SPEC/BUILD.md) explains how to install
them.

## License

Groadmap is released under the [MIT License](LICENSE).
