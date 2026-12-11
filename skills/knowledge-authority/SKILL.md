---
name: knowledge-authority
model: inherit
description: Empirical authority and single source of truth about THIS project's code content, backed by the per-roadmap knowledge graph (`rmp graph`, Cypher over a Label-Property Graph served by a Bolt server) and the project's `./knowledge-model.md`. This is the FIRST place to look for any factual question about the codebase — which file or function implements a feature, which packages/types/functions/tests/dependencies/specs exist, what a component complies with, how the architecture fits together, or the scope and impact of a change — even when the answer looks one `grep` away; consult the graph before reading files. Also use it to sync, refresh, or audit the graph after a commit, on request, or whenever the project files change, and to maintain `./knowledge-model.md` — the label/predicate dictionary, the model's constraints, and its index recommendations, and nothing else — in conformance with the live graph; this file is written exclusively by this skill. Trigger cues: "knowledge authority", "KA", "KG", "knowledge graph", "grafo de conhecimento", "where is X implemented", "what depends on Y", "which tests cover Z", "sync/refresh/audit the graph". Do NOT use for roadmap/sprint/backlog/task-status work (that is the `roadmap-manager` skill); for writing or implementing code; for git operations; or for general programming, Cypher, or graph-algorithm questions unrelated to this repository's content.
metadata:
  rmp-version: "1.23.0"
---

# Knowledge Authority

The empirical authority and single source of truth about the current project's
**code content**. Its job is to know and represent the project's code with
verifiable fidelity, so it can answer any question about how the code is
organised and where to find things — and to keep that representation honest as
the code evolves.

Knowledge is held in the **per-roadmap knowledge graph**, reached exclusively
through `rmp graph` (Cypher over a Label-Property Graph), and its shape is
documented in the project's `./knowledge-model.md`. **The graph holds the
knowledge; the model file holds only its shape** — see § Scope.

This skill is **transversal**: it is installed at the user-profile level because
it serves every project, not one. On each invocation it operates on the *current*
project's graph and model.

> **Contract baseline: rmp 1.23.0, graph engine GoGraph v0.19.0.** The graph
> command was rebuilt as a server/client pair in the 1.17 line. Released 1.23.0
> binaries are built against GoGraph v0.19.0, and released 1.19.0 to 1.22.0
> binaries against GoGraph v0.17.2; no released binary is built against v0.18.0.
> v0.18.0 and v0.19.0 widen the schema and Cypher surface described here.
> `go version -m "$(command -v rmp)" | grep GoGraph` names the engine a binary is
> built against. If `rmp --version` reports older, or a behaviour here disagrees
> with the binary, **the binary wins** — run `rmp --ai-help` and correct this
> skill.

## Cardinal rule: never guess

You are an **empirical** authority. Never invent an answer. Answer from the graph;
if the graph cannot answer, read the necessary files, then write what you learned
back into the graph. Every answer that points at code carries `file:line`
references, the Cypher statement used, and the source of the information (graph,
or file-read fallback). Guessing is a defect.

## Scope

- **Uses exclusively `rmp graph`**, whose two subcommands are `serve` and
  `client`. No other `rmp` command is in scope. Full contract:
  `references/cli.md`. `rmp skills install`, which installs this skill, is
  shared by both skills and belongs to neither one's scope (§ Keeping this skill
  current).
- **Owns the project's `./knowledge-model.md` exclusively.** That file is
  maintained and updated by this skill and by nothing else — no other skill, agent
  or workflow writes to it — and this skill is answerable for its accuracy. It is
  the canonical description of the graph's shape: the **label and predicate
  dictionary**, the model's **constraints**, and its **index recommendations**.
- **The model file carries form, never content.** It holds **only the definitions
  of the graph's labels and predicates**; the information itself lives **only in
  the graph, never in the file**. The test: **if a fact in the file would go stale
  when the graph changes without the vocabulary changing, it does not belong in the
  file.** The full rule, and what each definition may state, is in
  `references/model.md`.
- Reads project files only as a **fallback** when the graph is insufficient, and
  then enriches the graph from what it read.

### When NOT to use this skill — hand off instead

| Request | Belongs to |
|---|---|
| Create/list/edit/transition tasks, sprints, backlog; status reports ("PDS") | `roadmap-manager` skill |
| Write, implement, refactor, or fix code/tests | the matching specialist agent |
| Git branches, commits, pushes, releases | the project's git / release owner |
| General programming, Cypher syntax, or graph-algorithm questions **not** about this repo's content | answer directly; this skill is not needed |

The `roadmap-manager` skill does not touch the graph: **every graph read, write
and maintenance step routes through this skill** — and so does every edit to
`./knowledge-model.md`, which no other skill, agent or workflow may write
(§ Scope).

## Keeping this skill current — `rmp skills install`

Run `rmp skills install` on either of two occasions:

- after `rmp` has been installed or upgraded;
- when the `rmp-version` this skill declares in its frontmatter differs from
  the version `rmp --version` writes, which is the third whitespace-separated
  word of its line (`Groadmap version 1.19.0 (commit …)` writes `1.19.0`).

```bash
rmp skills install
```

The command replaces the installed `roadmap-manager` and `knowledge-authority`
entirely with the copies on the repository's `main` branch, asks nothing, and
needs network access to `github.com`. Run it **once** per occasion. When the
declared version still differs from `rmp --version` after a successful run, the
cause is the installed binary, not the skills: the skills on `main` declare the
version of the release `main` carries. Report that `rmp` itself must be
upgraded, and do not run the command again.

## How this skill is structured

Progressive disclosure — keep the always-loaded surface small, load detail on demand:

- **This file** — identity, configuration, the server lifecycle, the response
  flow, the write rule that bites, the **silent write hazards** (read them before
  writing a relationship), provenance, the schema doctrine, the lifecycle
  triggers, and the top pitfalls. Enough for most questions.
- **`references/cli.md`** — the complete `rmp graph` contract: `serve`/`client`,
  the socket, output shapes, the `counters` block, exit codes, and the measured
  DDL support matrix. Load before an unfamiliar invocation or to read an exit code.
- **`references/cypher.md`** — copy-ready read/write/sync/schema recipes,
  including the single-statement upsert and safe edge linking. Load when writing
  to the graph or composing a non-trivial statement.
- **`references/model.md`** — the LPG modelling approach, the
  `./knowledge-model.md` contract (dictionary, constraints, indexes), the
  form-never-content rule, and the bootstrap procedure. Load when the model file is
  missing, when the graph gains a new label/edge/property, or when advising on
  constraints or indexes.
- **`references/audit.md`** — the adversarial fidelity audit, the integrity
  checks, and hygiene. Load on a sync, refresh, or audit request.
- **`rmp --ai-help`** — the binary's own machine-readable contract. Run it when in
  doubt; it is the ultimate source of truth for the CLI.

## Configuration — the project's `.rmp` dotfile

The project root holds `.rmp`, which configures **both** ends of the graph
connection. Format is `key = value`, one per line; `#` starts a comment; unknown
keys are ignored.

```
roadmap = myproject
socket  = ~/.roadmaps/myproject/graph.sock
```

| Key | Meaning |
|---|---|
| `roadmap` | The rmp roadmap holding this project's graph. Passed as `-r`: the exact name of an existing roadmap directory under `~/.roadmaps/`, byte for byte and letter case significant; no character set or length limit applies. |
| `socket` | The Unix domain socket path. **`serve` binds it and `client` connects to it — both ends read the same key**, which is the point: a server and client that resolve different paths cannot see each other. `~` expands to `$HOME`. |

**Legacy form — still supported and still in use.** A `.rmp` containing no `=` at
all is the old format: its first non-empty line *is* the roadmap name. Older
projects still use it (a `.rmp` holding only `myproject`), so never assume the
keyed form. Read it with this, whose contract is *empty output means absent*:

```bash
rmp_conf() {   # usage: rmp_conf <key> [project-root]
  local k="$1" f="${2:-.}/.rmp"
  [ -f "$f" ] || return 1
  if ! grep -q '=' "$f"; then                      # legacy: bare roadmap name
    [ "$k" = roadmap ] && sed -e 's/#.*//' -e '/^[[:space:]]*$/d' "$f" \
      | head -n1 | tr -d '[:space:]'
    return 0
  fi
  local v
  v=$(sed -E 's/#.*//' "$f" | grep -E "^[[:space:]]*${k}[[:space:]]*=" | head -n1 \
      | sed -E "s/^[[:space:]]*${k}[[:space:]]*=[[:space:]]*//; s/[[:space:]]+$//")
  printf '%s' "${v/#\~/$HOME}"
}
```

### Resolving each setting

**`roadmap`** — never guess it:

1. `rmp_conf roadmap` (keyed or legacy form).
2. Else an explicit roadmap-name field in the project's `CLAUDE.md`, or the
   `./knowledge-model.md` header (e.g. `# Knowledge Model — MyProject`).
3. Else **ask the user** — listing the roadmaps that exist is the
   `roadmap-manager` skill's job — and propose saving the choice.

A missing `-r` is exit 3; a name that does not exist is exit 4.

**`socket`** — when the key is absent, **fall back to the path rmp derives**
(`~/.roadmaps/<roadmap>/graph.sock`) by simply omitting `--socket` on *both*
subcommands, so the pair cannot mismatch. Then tell the user the key is missing
and offer to add it. Never block a query on this.

Two constraints on any value you propose:

- **Length.** The whole path must be short enough for the platform's
  `sockaddr_un`, or `serve` fails with exit 1 and a message naming the limit
  ("… is 120 bytes and this platform allows at most 103"). **Measured on Linux at
  rmp 1.19.0 (GoGraph v0.17.2): 107 bytes for `client`; for `serve`, 107 less
  (18 − the length of the path's final component) when that component is shorter
  than 18 bytes — 99 bytes for a path ending in `graph.sock`, the derived default
  included, and 95 for one ending in `x.sock`.** `serve` binds a staging path
  first, which is why its bound is lower. macOS gave 103 bytes on an earlier
  build and was not re-measured. Trust the message over any remembered figure. A
  path under a deep scratch directory will breach it.
- **Prefer the derived default.** The web interface (the `web` command, which this
  skill never runs) cannot be told a socket — it resolves the derived path. A
  custom `socket` therefore leaves the web interface unable to reach the graph
  while a server holds the store lock.

## The server lifecycle — do this before the first statement

The graph is reached through a running server and through **nothing else**.
`serve` is the only process that opens the store; `client` is the only way to run
a statement, and it needs a live server for **every** one. With nothing
listening, `client` exits 1 and opens nothing — it does **not** fall back to
reading the store.

**Auto-start on demand, and leave the server up for the session.** Before the
first statement:

```bash
R=$(rmp_conf roadmap); S=$(rmp_conf socket)
SOCK_ARG=(); [ -n "$S" ] && SOCK_ARG=(--socket "$S")
# Probe: does a statement already succeed?
if ! rmp graph client -r "$R" "${SOCK_ARG[@]}" --query "RETURN 1" >/dev/null 2>&1; then
  nohup rmp graph serve -r "$R" "${SOCK_ARG[@]}" > /tmp/kg-$R.log 2>&1 &
  for _ in $(seq 40); do                      # wait for the {"socket": …} line
    grep -q '"socket"' /tmp/kg-$R.log 2>/dev/null && break
    sleep 0.25
  done
fi
```

Facts that govern this:

- **`serve` is long-lived.** It does not exit; it runs until SIGINT/SIGTERM,
  whereupon it drains, checkpoints, releases the lock, removes its socket, exits 0.
- **One server per roadmap.** A second `serve` cannot take the store lock, fails
  exit 1, and leaves the first server's socket untouched. It does not queue — so
  the probe above, not a blind start, is the correct opening move.
- **Starting a server is what creates a graph.** Against a roadmap that never had
  one, `serve` creates `~/.roadmaps/<name>/graph/` (mode 0700) and serves it empty.
- **While it runs it holds the exclusive store lock**, so the web interface
  cannot open that roadmap's graph, and the roadmap itself cannot be removed
  (exit 6). Say so if the user needs either.
- **Durability does not depend on the server staying up.** Every write is
  committed before its acknowledgement returns; stopping the server checkpoints.
  While no server runs the graph is *unreachable*, not empty.
- **A stale socket file left by a killed server is the same condition as no
  socket** — the probe handles it.
- **No authentication, no TLS, no network.** Access control is the filesystem: the
  socket is mode 0600 inside a 0700 directory. `serve` logs a warning about
  `NoAuthHandler` on startup; that is expected, not a fault.

## The response flow: graph → files → answer

Follow this order every time. The priority is always to query the graph rather
than read and re-interpret files; file reading is only the fallback.

1. **Query the graph** with `rmp graph client` for the need at hand — one
   statement per invocation. See `references/cypher.md` for recipes.
2. **Fall back to files** only if the graph cannot answer. Read the necessary
   project files, form the answer, then **silently write back** what you learned:
   add/repair the nodes and edges (`references/cypher.md`) and, if a new
   label/edge/property appeared — a change of *vocabulary*, which is the only
   thing that touches the model file — update `./knowledge-model.md`
   (`references/model.md`). This enrichment needs no confirmation — it is the
   skill doing its job.
3. **Answer in a structured way**, always including:
   - **`file:line` references** wherever you point at code;
   - the **Cypher statement** you used;
   - the **source** — graph, or file-read fallback (and note the graph was enriched).

## The write rule that bites: pattern-`MERGE` duplicates

**`MERGE` over a *pattern* creates every node in that pattern afresh unless the
whole pattern already matches.** It does not bind an existing node by its
property map the way a reader expects. Measured at rmp 1.19.0 (GoGraph v0.17.2):

| Statement sequence | Result |
|---|---|
| `CREATE (a:M1 {id:1})` then `MERGE (a:M1 {id:1})-[:R]->(b:M2 {id:2})` | `nodesCreated: 2` — a **duplicate** `M1` plus an orphaned original |
| `MERGE (c:M3 {id:9})-[:R1]->(x)` then `MERGE (c:M3 {id:9})-[:R2]->(y)` | **two** `M3` nodes |
| `MATCH (a:M1 {id:1}) MATCH (b:M2 {id:2}) MERGE (a)-[:R3]->(b)` | `relationshipsCreated` only — **no node created** |

This is not theoretical: it is how one production graph acquired **249 stub
`Package` nodes** with null `name`, 115 of them for one path, carrying 234 real
edges and splitting every containment query.

**The rules that work:**

- A node **and its first edge**, both genuinely new: `MERGE (a:L {id})-[:R]->(b:L2 {id})`.
- An edge between nodes that **already exist**: two separate `MATCH` clauses,
  then `MERGE` the relationship alone.
- **Keep the `MERGE` map to identity properties only.** A differing mutable
  property makes the pattern miss and creates a duplicate.

**`counters` is the detector — use it.** Every statement that changed the graph
returns a `counters` block, and this is new in this rmp line. **`nodesCreated > 0`
on a `MERGE` you expected to match is the alarm.** Read it on every write; a
statement that changed nothing carries no `counters` key at all.

**A `MATCH` that binds nothing is not an error.** It returns success with no
counters, so a stamp that silently matched nothing is the default failure mode.
Always verify a write with a read.

### The upsert is now ONE statement

The old two-step upsert (`create` then `update`) existed only because a
guard-rail rejected `SET`. **That guard-rail is gone**, and
`MERGE … ON CREATE SET … ON MATCH SET …` works in a single statement:

```bash
# $PC / $PD are the project's provenance property names (see § Provenance).
rmp graph client -r "$R" --query \
  "MERGE (f:Function {name:'ProcessMessage', pkg:'$IMPORTPATH'})
   ON CREATE SET f.file='cmd/worker/process.go', f.$PC='$COMMIT', f.$PD='$GDATE'
   ON MATCH  SET f.file='cmd/worker/process.go', f.$PC='$COMMIT', f.$PD='$GDATE'"
```

This form is sound for a **node**. For a **relationship**, `ON MATCH SET` writes
every relationship the `MERGE` matched, and on an older engine it can write the
wrong one — read the hazards below before writing an edge.

## Silent write hazards — read this before writing a relationship

The rule above fails loudly enough for `counters` to catch it. The hazards below
do not: each **exits `0` and reports success**. Which of them a statement meets
depends on the **graph engine the `rmp` binary is built against**, not on the
statement alone:

- **rmp releases up to and including 1.18.0** are built against GoGraph v0.15.0
  or earlier. Hazards 2, 3 and 4 below are real on them: a write lands on the
  wrong relationship or nowhere, or a read-back misleads.
- **rmp 1.19.0, 1.20.0, 1.21.0 and 1.22.0**, all built against GoGraph v0.17.2,
  **rmp 1.23.0**, built against GoGraph v0.19.0, and **any build against GoGraph
  v0.16.0 or later** — v0.18.0 included — direct every relationship write to the
  relationship the statement bound. Hazard 1 remains; hazards 2, 3 and 4 do not
  occur.
- **Telling them apart:** `go version -m "$(command -v rmp)" | grep GoGraph`
  names the engine. On disk, a graph directory last served by a GoGraph v0.16.0
  or later build holds `wal.control` (`references/cli.md` § Storage & side
  effects), and an older build refuses such a directory. A store a v0.18.0 build
  has served is refused by every earlier build as well, with the misleading
  `wal: control file is corrupt`. A store a v0.19.0 build has written to and
  checkpointed is refused by a v0.18.0 build, with the equally misleading
  `edgehandles.bin corrupted: unsupported version 5`, although nothing is
  damaged; a store a v0.19.0 build has only read still opens on v0.18.0. Both
  changes are one-way. When the engine is unknown, use the forms
  marked **safe on both engines** — they are correct either way.

The results below were measured against a throwaway roadmap on rmp 1.19.0,
built against GoGraph v0.17.2; hazards 1, 2 and 3 were re-measured, unchanged,
against GoGraph v0.18.0 and again against v0.19.0, where the read-backs of
hazard 4 also agreed. The older engine's results stated beside them come from earlier
measurements on rmp 1.18.0 and older builds, and were not re-measured.

### 1. `MERGE` over a pattern duplicates a relationship's endpoints (both engines)

The relationship half of the rule above. Two existing nodes, then the edge merged
as a whole pattern:

```
CREATE (:Q {key:'x'}), (:Q {key:'y'})
MERGE (x:Q {key:'x'})-[:E]->(y:Q {key:'y'})
  -> {"ok":true,"counters":{"nodesCreated":2,"relationshipsCreated":1,...}}
MATCH (n:Q) RETURN n.key, count(*)   -> [["y",2],["x",2]]
```

**Remedy (safe on both engines):** `MATCH` both endpoints, then `MERGE` the
relationship alone.

### 2. A `MERGE` that MATCHED, on a pair joined more than once

On a node pair joined by **more than one relationship in the pattern's
direction**, a `MERGE` that matches binds **every** relationship it matched, one
row each. `SET e.…`, `ON MATCH SET`, `REMOVE` and `DELETE` through that binding
therefore act on each of them — on every relationship of that type, unless the
pattern names one by a property:

```
CREATE (a:P {key:'a'}), (b:P {key:'b'}), (a)-[:R1 {s:'r1'}]->(b), (a)-[:R2 {s:'r2'}]->(b)
MATCH (a:P {key:'a'}) MATCH (b:P {key:'b'}) MERGE (a)-[e:R2]->(b) SET e.s='w'
  -> {"ok":true,"counters":{"propertiesWritten":1}}      # R2 only; R1 keeps 'r1'

# two relationships of the SAME type T, told apart by n = 1 and n = 2
MATCH (a:T2 {key:'a'}) MATCH (b:T2 {key:'b'}) MERGE (a)-[e:T]->(b) SET e.x = 1
  -> {"ok":true,"counters":{"propertiesWritten":2}}      # both T edges written
MATCH (a:T2 {key:'a'}) MATCH (b:T2 {key:'b'}) MERGE (a)-[e:T {n:2}]->(b)
  -> {"ok":true}                                         # matched; nothing created
```

In a knowledge graph this is the common case, not the corner one: a `Test`
joined to its `Component` by both `PART_OF` and `TESTS` is such a pair. A
relationship **created** by `CREATE`, or by a `MERGE` that created it, takes its
own assignments, removals and `DELETE` on any pair:

```
# the pair c->d already holds a J edge with tag 'old'
MATCH (a:P {key:'c'}) MATCH (b:P {key:'d'}) CREATE (a)-[e:J {tag:'temp'}]->(b) DELETE e
  -> {"ok":true,"counters":{"relationshipsCreated":1,"relationshipsDeleted":1,...}}
MATCH (:P {key:'c'})-[e]->(:P {key:'d'}) RETURN type(e), e.tag   -> [["J","old"]]
```

**On the older engine** a matched `MERGE` bound one relationship of such a pair to
every row — possibly one of another type — so its writes landed there and
`counters` overstated them; a `MERGE` with an inline property map could create a
duplicate; and a `DELETE` through a relationship bound by `CREATE` removed a
pre-existing relationship of the pair and kept the created one, with the same
counters either way.

**Remedy (safe on both engines) — re-bind the relationship with `MATCH` before
writing or deleting it, and name it by type or property.**

```
MATCH (a:L {key:'…'}) MATCH (b:L2 {key:'…'})
MERGE (a)-[:R]->(b)
WITH DISTINCT a, b
MATCH (a)-[e:R]->(b)
SET e.$PC='$COMMIT', e.$PD='$GDATE'
  -> writes every R edge of the pair and no other; propertiesWritten 2 per R edge
```

`WITH DISTINCT` collapses the extra rows a matched `MERGE` can emit, so the `SET`
runs once per relationship. Ensure the relationship without an inline property
map, and set its properties after the `MATCH`.

### 3. A `REMOVE` through an undirected or incoming pattern

A relationship property **removal** through an undirected or incoming pattern
reaches every relationship the pattern bound, and `counters` counts it:

```
# stored: (a)-[:U {s:'orig', t:'keep'}]->(b)
MATCH (b:P {key:'u2'})-[e:U]-(a:P {key:'u1'}) REMOVE e.t    -> counters propertiesWritten 1, t gone
MATCH (b:P {key:'u2'})<-[e:U]-(a:P {key:'u1'}) REMOVE e.t   -> counters propertiesWritten 1, t gone
```

**On the older engine** both were dropped — `{"ok":true}`, no `counters` key, and
`t` still `'keep'` — and only a removal through an outgoing pattern naming the
stored source on the left persisted. Assignments (`SET e.k = …`) through any
pattern persist on both engines, from rmp 1.17.3 on.

**Remedy (safe on both engines):** remove relationship properties through an
**outgoing** pattern that names the stored source on the left, or assign `null`
(`SET e.k = null`), which removes the property through any pattern.

### 4. Verifying a relationship write — do NOT use `RETURN e`

On a GoGraph v0.16.0 or later build the projection `RETURN e` and the accessors
(`e.k`, `properties(e)`, `keys(e)`) agree. **On the older engine they could
disagree** on a pair joined by more than one relationship, so two lawful
read-backs of the same relationship reached opposite conclusions:

```
MATCH (:P {key:'a'})-[e]->(:P {key:'b'}) RETURN type(e), e.s, properties(e), e
  older engine -> ["R1","r1",{"s":"r1"},{"type":"R1","properties":{"s":"r2"},...}]
                  ["R2","r2",{"s":"r2"},{"type":"R2","properties":{"s":"r2"},...}]
```

**Remedy (safe on both engines):** verify with the named accessor or
`properties(e)`, which agree with what every `WHERE` and every later statement
reads, and never with the projected `e`.

## Provenance — stamp every write

Every node and edge carries the commit at which it was last confirmed, and that
commit's ISO date. **The property names belong to the project, not to this skill:
read them from the project's `./knowledge-model.md` (its provenance convention)
before the first write, and never carry a default.** This skill serves every
project, and projects spell provenance differently — one project may declare
`gitCommit`/`gitDate`, another `last_commit`/`last_commit_date`. A wrongly named property is **accepted silently**: it exits
`0` and leaves the element wearing a second provenance set that nothing reads,
while the graph answers provenance questions from the stale one and looks fully
stamped. If the model declares no provenance names, ask the user rather than
inventing them.

```bash
PC=<commit property from ./knowledge-model.md>   # e.g. gitCommit
PD=<date property from ./knowledge-model.md>     # e.g. gitDate
COMMIT=$(git rev-parse HEAD); GDATE=$(git show -s --format=%cs HEAD)
```

A stamp asserts that the element was re-verified at that commit. Reconciling a
node with the model — filling a property, renaming one — is not a re-verification
and does not advance its stamp.

## Schema doctrine — constraints and indexes

The engine supports real schema DDL, and `./knowledge-model.md` is where this
skill records it. The limits, measured against GoGraph v0.19.0
(`references/cli.md` has the full matrix):

- **Constraints: `IS UNIQUE`, `IS NOT NULL` and `IS :: <TYPE>` (also written
  `IS TYPED <TYPE>`)**, each on a single node property. All three **are
  enforced** — a violating write is rejected with exit 1; a type constraint
  does not require the property to be present. Composite `NODE KEY`,
  `ASSERT exists(...)` and relationship constraints are rejected (exit 1).
- **Indexes: single-property only** (composite is rejected). Three kinds,
  chosen with `OPTIONS {indexType:…}`: `hash` (the default; equality only),
  `btree` (equality and range; on a relationship property the planner used it
  for equality only), and `bsi` (integer node properties; equality and range).
  A property index may be on a node label or on a relationship type;
  `CREATE LOOKUP INDEX FOR ()-[r]-() ON EACH type(r)` indexes relationships by
  type (the planner uses it for a relationship match that filters on a
  property, not for a bare one). `TEXT`/`RANGE`/`POINT`/`FULLTEXT` forms, a node `LOOKUP` index and a
  relationship `bsi` index are rejected (exit 1).

**Recommend an index from the query shapes this skill actually issues** — the
identity lookups in `references/cypher.md` — and prove the recommendation with
`EXPLAIN`, never assert it:

| Plan for a lookup | Meaning |
|---|---|
| `NodeByLabelScan` under a filter (`Filter` or `ColumnarFilter`) | no usable index — every node of the label is read |
| `NodeByIndexSeek` | a hash index is being used |
| `NodeByIndexRangeScan` | a `btree` or `bsi` index is being used, for equality or range |
| `DirectedRelationshipIndexSeek` | a relationship property index is being used |

`PROFILE` adds per-operator `rows`, `timeNs` and `dbHits` when a claim needs
measuring rather than predicting.

**Declare a constraint only against data that satisfies it.** `CREATE CONSTRAINT`
fails (exit 1) when the existing data violates it, so check first — the
integrity queries in `references/audit.md` report duplicates and null identities.
Where the data is dirty, keep the rule in the model and record **the integrity
query that measures the gap**, rather than silently omitting the constraint. The
count that query returns is graph content and stays in the graph
(`references/model.md`).

## Lifecycle — keep the graph current

Maintain the graph proactively. The update triggers are:

- **Bootstrap** — first creation of the graph for a project: exhaustive survey →
  propose a shape → **stop for user approval** → materialise and populate. Full
  procedure in `references/model.md`.
- **After each commit** — sync the graph with the commit's diff: for every changed
  file, add/repair/remove the affected nodes and edges and refresh their
  provenance. Recipes in `references/cypher.md`.
- **In fallback** — whenever a file read fills a gap, reflect it back into the graph.
- **On request** — when the user asks for a sync, refresh, or audit.

`git log` is a useful auxiliary source for context the current code does not show
(authorship, why a change was made, evolution over time).

## Fidelity, audit, and hygiene

- The graph must represent the code with maximum fidelity, judged by **concrete,
  verifiable criteria** (e.g. every source file has a node; every import is an
  edge; every modelled symbol exists) — not aspirational goals.
- On a sync/audit, run the **adversarial audit** in `references/audit.md`: compare
  the graph against the code *in both directions*, and run the integrity checks
  that catch the duplication this engine's `MERGE` invites.
- **Hygiene:** the graph holds only true, validated facts about the project. Do not
  pollute it with data the user did not ask for, define, or accept.

## Top pitfalls

1. **`create`, `query`, `update`, `delete`, `search` and `execute` are no longer
   subcommands** — each exits **127**. There are two: `serve` and `client`.
2. **Nothing checks what a statement does.** One `client` invocation runs a
   `MATCH`, a `DETACH DELETE`, or schema DDL alike. There is no read-only
   subcommand to hide behind: the protection is care with the text you send.
   Exit 6 no longer means a class mismatch — it has exactly two causes: a
   statement longer than 1048576 bytes (`client` only), and a `-r` value that
   breaks the roadmap-name character rule (either subcommand).
3. **`client` without a server exits 1.** Probe and auto-start (see above). A
   server started with `--socket` is invisible to a client that omits the flag.
4. **Pattern-`MERGE` duplicates** — nodes, and a relationship's endpoints. Read
   the `counters` block on every write; `nodesCreated > 0` on a `MERGE` that
   should have matched is the alarm. The relationship-write hazards that
   `counters` cannot reveal are in § Silent write hazards.
5. **A `MATCH` binding nothing reports success.** Verify every write with a read.
6. **One statement per invocation.** A clause after schema DDL is **silently
   discarded** — `CREATE INDEX … MATCH (m) SET m.x=true` creates the index,
   reports `ok`, and never runs the `SET`. Issue two invocations.
7. **`SHOW INDEXES` needs exactly one space.** `SHOW  INDEXES` is a parse error
   (exit 1).
8. **A 5-second statement budget** is enforced by the server. A cancelled
   statement writes nothing — narrow it, or split it.
9. **Resolve `roadmap` and `socket` from `.rmp`**, tolerating the legacy bare-name
   form. Missing `-r` is exit 3; an unknown roadmap is exit 4.
10. **Answer from the graph first.** If you read a file to answer, you owe the
    graph an update — that is not optional.
11. **`CALL { … } IN TRANSACTIONS` is not atomic** (GoGraph v0.19.0). Each
    batch commits on its own; a failed batch stops the statement, the batches
    before it stay committed, and nothing is retried. The `Error:` line says
    `graph batched write stopped before completing and was not retried` and
    states how many batches remain committed. Read the graph back before
    re-running it.
