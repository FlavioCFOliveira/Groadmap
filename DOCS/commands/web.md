# web

## Description

Start a browser-based view of the data the CLI manages. `rmp web` runs an HTTP server embedded in the `rmp` binary (Go standard-library `net/http`) that serves server-rendered HTML and embedded static assets, reading the same roadmap databases under `~/.roadmaps/` that the CLI reads. A roadmap's knowledge graph is the one thing it does not read from disk: it reaches that through the roadmap's running graph server, over the same Unix domain socket `rmp graph client` uses (see [How this endpoint reaches the graph](#how-this-endpoint-reaches-the-graph)).

Every page is read-only and the CLI remains the sole write path for roadmaps, tasks, sprints, comments and the audit log. **One endpoint is not read-only**: the knowledge-graph page's query bar submits an editable Cypher statement to `GET /roadmaps/{name}/graph/data`, which sends it to the roadmap's graph server as written — a statement that creates, changes or deletes graph data does so, over an unauthenticated `GET`. See [Security](#read-only-pages-one-writable-endpoint-and-security).

The deliverable is fully self-contained: every asset required to render and operate the interface (HTML templates, the stylesheet, all client JavaScript including the vendored D3.js knowledge-graph library and the d3-sankey plugin, and the favicon) is embedded into the binary with `go:embed`. The interface renders and functions fully offline, references no content delivery network or any other remote origin, and the running server makes no outbound network request. The interface is responsive and mobile-first.

`rmp web` operates across all roadmaps: it lists every roadmap found under `~/.roadmaps/` and you drill into one from the browser. It is the one command that is exempt from the always-required-roadmap rule, so it does **not** accept the `-r` / `--roadmap` flag. It has no subcommands.

By default the server binds the loopback interface (`127.0.0.1`), so no other machine can connect to it. The bind limits which connections reach the server, not which requests it serves: a browser on the local machine connects on behalf of any page it loads, so which requests are served is decided by the host check and the cross-site refusal (see [Security](#read-only-pages-one-writable-endpoint-and-security)). By default any host name is accepted, so the interface can be reached by the machine's own names, VPN names such as Tailscale MagicDNS, and any other name that routes to it; `--allow-host` restricts it to an allowlist. Exposing the interface on the network is the explicit opt-in `--host 0.0.0.0` (all interfaces), which also writes a network-exposure warning to stderr at startup (see [Console Log](#console-log)).

**The browser launch is the only child process `rmp web` creates.** Unless `--no-open` is given, startup hands the served URL to the platform's conventional launcher — `xdg-open`, `open`, or `rundll32 url.dll,FileProtocolHandler` — as a single argument, started detached and never through a shell, and a failure to launch is ignored because the URL has already been printed. Nothing else spawns a process: serving a page does not, and neither does reaching a roadmap's graph, which is a socket connection made inside this process rather than a call out to the CLI.

Unlike every other command except `rmp graph serve`, `rmp web` is long-lived: it keeps serving until interrupted. Sending `SIGINT` (`Ctrl+C`) or `SIGTERM` shuts the server down gracefully and the process exits 0.

## Synopsis

```
rmp web [options]
```

## Options

| Short Flag | Long Flag | Type | Default | Description |
|------------|-----------|------|---------|-------------|
| - | `--host` | string | `127.0.0.1` | Bind host. The default binds loopback only, so no other machine can connect; which requests are served is decided by the host check and the cross-site refusal (see [Security](#read-only-pages-one-writable-endpoint-and-security)). With `--allow-host`, the bind host also sets which host names the allowlist admits. Exposing the interface on the network is the explicit opt-in `--host 0.0.0.0` (all interfaces), which also prints a network-exposure warning to stderr |
| - | `--port` | integer | `8787` | Bind port (0-65535). When `--port` is omitted and `8787` is in use, the server falls back to an OS-chosen ephemeral port so it still starts. With an explicit `--port` there is no fallback. `--port 0` requests an ephemeral port |
| - | `--allow-host` | string (comma-separated list) | none | Restrict the accepted host names to `localhost`, the bind's base names, the machine's own names, and the names listed, for example `--allow-host intranet.example,wiki.example`. Without it any host name is accepted. Each element must be a DNS host name with no port; IP literals, empty elements and a second occurrence of the flag are refused with exit code 2. See [Security](#read-only-pages-one-writable-endpoint-and-security) |
| - | `--no-open` | bool | false | Do not launch a browser; still start the server and print the served URL |
| `-h` | `--help` | bool | false | Show command help |

`rmp web` accepts no positional arguments. An unknown flag or an unexpected positional argument is an input error (exit code 2).

## Output

On successful startup the served URL is printed to stdout as a single JSON object, so the address is machine-readable even when no browser is opened:

```json
{
  "url": "http://127.0.0.1:8787"
}
```

The `url` reflects the actual bound host and port, including an ephemeral port chosen by the fallback. While running, the server serves HTML pages and a JSON graph-data endpoint; those are HTTP responses, not stdout output of the command. Nothing else is ever written to stdout: diagnostics go to stderr, as described under [Console Log](#console-log).

## Console Log

`rmp web` is long-lived, and a per-request failure never stops it: the server absorbs the failure into an HTTP status and keeps serving. The response body a browser receives is deliberately opaque — `internal server error` — so no internal detail is disclosed to the client. The console is where that detail goes instead.

The server writes a structured diagnostic log to **stderr** through Go's `log/slog`, one `key=value` line per record:

```
time=2026-08-20T19:53:00.918Z level=ERROR msg="sprints page load failed" method=GET path=/roadmaps/platform roadmap=platform status=500 err="file is not a database"
time=2026-08-20T19:53:04.226Z level=WARN msg="graph query bar request failed" method=GET path=/roadmaps/platform/graph/data roadmap=platform kind=execution status=400 err="query failed to execute: cypher: parse: unexpected \"RETURN\""
```

Stdout is untouched by the log: it carries only the startup URL object, so a script that reads stdout for the served address is never disturbed by a record.

### What each level means

| Level | Meaning |
|-------|---------|
| `ERROR` | The server failed. The request was answered `500` and the fault is the server's or the environment's — a roadmap database that cannot be read, a template that will not execute, a response body that will not encode, or a roadmap whose derived graph socket path no process could ever bind |
| `WARN` | The server did not fail, but you need to know what happened — a query-bar query rejected or failed, or one whose result exceeded the received result ceiling or had a single row larger than the client accepts in one message (`400`), a request refused for the host it names or for the site it comes from (`403`), a graph server that is not running so the graph could not be reached (`503`), a roadmap skipped by the startup schema migration, or the interface bound to a non-loopback address |
| `INFO` | Nothing failed and nothing calls for action, but the record states how a request ended — a request abandoned by its client before the server answered it (`499`; see [Requests abandoned by the client](#requests-abandoned-by-the-client)). A successful request and a successful startup write no record |

### What is recorded

Every record carries `time`, `level`, and `msg`. `msg` is a fixed phrase naming the condition, never an interpolated string, so all records of one condition group together. A per-request record adds `method`, `path`, `status`, and `err` — the underlying error text, which is exactly what the HTTP response withholds — plus `roadmap` once the roadmap is known, and the route's own subject where there is one (`task`, `sprint`, `page`, `template`, or the query-bar `kind`).

A `403` refusal is decided before any route is matched, so it carries no `roadmap` and no route subject. Its `msg` is `request refused: host not allowed` or `request refused: origin not allowed`, its `err` is the body line the response carries, and it adds the three values the checks examined as received: `host`, `origin` and `sec_fetch_site`, each empty when the field is absent.

### What is not recorded

- **`404` and `405` are not logged.** An unknown roadmap, a non-integer id, an id that belongs to no record, an unmapped path, or a non-read method on a known path is ordinary navigation, not a failure. Logging them would bury the real failures under every mistyped URL and every browser probe for an asset the server does not serve. A roadmap home that is a regular file, or any other entry that is neither a directory nor a symbolic link, is an unknown roadmap: `404`, not logged. The one exception: a roadmap whose existence check fails with an I/O error — for example a roadmap home whose permissions deny the server the search of it — is answered `500`, not `404`, and is logged. A `403` refusal is not ordinary navigation and is logged, as above.
- **There is no access log.** A successful request writes nothing.
- **The client address is not recorded.** It would add a personal datum to the console without adding diagnostic value.
- **Nothing is redacted.** An error text may name a path under `~/.roadmaps/`. That is the diagnostic value of the record; it stays on your console and never reaches the HTTP response.

### Requests abandoned by the client

A client can go away before the server has answered: a browser tab is closed, the user navigates elsewhere while a page is loading, or a command-line client is interrupted. The work the request started then fails because of that cancellation, and none of it is a fault of the server, of a graph server, or of the statement. The server decides by the request's own context, not by the failure's text:

- **It is answered `499`, with no body.** The status is the one nginx uses for "client closed request"; a client that does read it treats it as a `400`. It normally reaches no one, because the client has gone.
- **It is recorded once, at `INFO`, and never as an error.** The record's `msg` is `request abandoned by client`; it carries `method`, `path`, `status=499`, `roadmap` and the route's subject where known, and `err` naming the failure the cancellation produced. It carries no `kind`. No `ERROR` and no `WARN` record is written for it.
- **It is never a `503` or an `execution` failure.** A graph data request abandoned before a graph server was resolved is not answered `503`, even when no server is listening, and one abandoned while its statement ran is not answered `400` with `kind` `execution`.
- **A browser disconnect stops a running graph statement.** A statement cancelled before its transaction committed writes nothing. One that committed before the disconnect arrived stays committed, and the `INFO` record states that the request was abandoned, not whether its statement committed.
- **A cancellation the server makes itself keeps its classification.** The 5-second query time budget and the endpoint's backstop deadline are both answered `400` with `kind` `execution` and recorded at `WARN` (see [Query time budget: 5 seconds](#query-time-budget-5-seconds)).
- **A request the server already answered is not re-examined**, whether or not its client was still there to read the answer.

`SPEC/WEB.md § Requests Abandoned by the Client` is canonical for the rule.

### Timestamps and integrity

Every timestamp is UTC in the single format Groadmap uses everywhere — `YYYY-MM-DDTHH:mm:ss.sssZ` — whatever time zone the machine is set to, so a log record and a task's `created_at` compare directly and a log means the same instant wherever it is read.

Every record is exactly one line. A request path, a roadmap name, or an error text can carry bytes the server did not choose, so any value containing whitespace, a quotation mark, or a control character is quoted and escaped: a newline appears as `\n` inside its quoted value. A crafted request therefore cannot write what looks like a second, invented record onto your console.

The log has no configuration: there is no logging flag, no environment variable, and no log file. Redirect stderr if you want the records in one.

## Routes and Pages

All routes serve `GET` and `HEAD` only. Any other HTTP method on any route returns HTTP `405`. Before any route is matched, every request passes the host check and the cross-site refusal, and one that fails either is answered `403` (see [Security](#read-only-pages-one-writable-endpoint-and-security)).

| Route | Purpose | Response |
|-------|---------|----------|
| `/` | Roadmap index: every roadmap under `~/.roadmaps/`, with links to each roadmap's sprints landing page and graph page (empty-state message when none) | HTML |
| `/roadmaps/{name}` | Roadmap sprints page and landing page: that roadmap's sprints in three tabs (Próximos / Actual / Concluídos, Actual default), each tab carrying a count badge in the colour of the sprint status it groups; every sprint rendered through the same sprint card and linking to its own page. Selecting a roadmap on the index lands here | HTML |
| `/roadmaps/{name}/tasks` | Roadmap tasks page: the roadmap's tasks, of any status, as one paginated list (ID, title, type, status, severity, priority, created); filtered and paginated on the server through the `q`, `sprint`, `status`, `type`, `page` and `size` query parameters, with the filter state remembered in the `rmp_tasks_filters` cookie; each row links to that task's own page. See [The Tasks Page](#the-tasks-page) | HTML |
| `/roadmaps/{name}/sprints/{id}` | Dedicated sprint page: all sprint details, the sprint's member tasks as a three-column board in planned execution order, and the sprint's own Comments card; each task card links to that task's own page. See [The Sprint Board](#the-sprint-board) | HTML |
| `/roadmaps/{name}/tasks/{id}` | Dedicated task page: every field of the task, a small context of the sprint it belongs to, its four Markdown text fields, and its Comments card. A task id that is not an integer or names no task in that roadmap returns HTTP `404`. No path exists below it, so `/roadmaps/{name}/tasks/{id}/data` also returns `404`. See [The Task Page](#the-task-page) | HTML |
| `/roadmaps/{name}/audit` | Roadmap audit log page: that roadmap's full audit log, showing every field of an audit entry (columns ID, Operation, Entity Type, Entity ID, Related Entity ID, Commit, Performed At, in that order; the two nullable columns are always present and render an em dash where the entry carries no value), ordered by Performed At descending (most recent first), paginated at 100 entries per page via the `page` query parameter (1-based, default 1; out-of-range or non-numeric values are clamped to the nearest valid page) with Previous/Next controls and a "Page X of Y" indicator | HTML |
| `/roadmaps/{name}/graph` | Interactive knowledge-graph visualisation (D3.js; selectable Networks-section layouts via a dropdown, default Mobile patent suits; pan/zoom, touch, tap-to-inspect), driven by the editable Cypher query bar above the graph card. See [The Knowledge-Graph Query Bar and Data Endpoint](#the-knowledge-graph-query-bar-and-data-endpoint) | HTML |
| `/roadmaps/{name}/graph/data` | The graph's nodes and edges for the visualisation, produced by sending the Cypher statement in the `q` parameter (the full-graph default query when absent) to the roadmap's running graph server, under the 5-second statement time budget that server enforces. The statement is executed as written and may write. An invalid limit or a failed statement answers HTTP `400` with an `error`/`kind` JSON body; a roadmap no server is serving is answered HTTP `503`; a roadmap whose derived socket path is longer than the platform allows is answered HTTP `500` before anything is probed | JSON |
| `/static/...` | Embedded static assets (CSS, JS, vendored Tabler framework and D3.js + d3-sankey, fonts) | static file |

`{name}` is percent-decoded and must equal, byte for byte and letter case included, the name of an existing roadmap directory, exactly as the CLI's `-r` does; a hidden name, `.`/`..`, or a name holding a path separator, a control character, or invalid UTF-8 is refused before any filesystem path is built. A refused name, or a roadmap that does not exist, returns HTTP `404`. Every link the interface renders percent-encodes the name as one path segment (`Q4 Planning` becomes `/roadmaps/Q4%20Planning`). A roadmap exists exactly when the CLI says it does: `~/.roadmaps/{name}/` is a directory that holds `project.db`. No entry of that name, a directory without `project.db`, and a regular file at that path each return the same `404`, and the roadmap index lists none of them. A request for a `/static/...` asset that is not embedded returns HTTP `404`. These HTTP statuses are distinct from the process exit codes below.

## The Tasks Page

`/roadmaps/{name}/tasks` presents the roadmap's tasks, of any status, as **one list**: a single Tabler card holding one table, with one row per task. The list is not divided by status or by any other attribute; a task's status is a column of its row. The card's header carries the filter bar that narrows the list, and its footer paginates it. The page renders no board, no column per status, and no card per task.

### The list card

- **Header.** The card title `Task list` at the leading edge and the filter bar at the trailing edge. Where the viewport is too narrow for both on one line, the filter bar moves to a line of its own below the title, still aligned to the trailing edge, and its controls wrap rather than overflowing the card.
- **Table.** One row per task, in these columns:

  | Column | Content |
  |--------|---------|
  | `ID` | The id badge, `#<id>` in white on black |
  | `Title` | The task `title`, as a link to the task's own page |
  | `Type` | The type badge, coloured by task type |
  | `Status` | The status badge, coloured by task status |
  | `Severity` | The severity badge, `S<n>`, coloured by severity band |
  | `Priority` | The priority badge, `P<n>`, coloured by priority band |
  | `Created` | The task's `created_at`, muted, after a calendar icon |

  The badges are the same badges, with the same colours and the same `S` and `P` prefixes, as those of the sprint board's cards. A long title wraps at word boundaries and is never broken mid-word; when the table is wider than the card it scrolls horizontally inside the card, never the page.
- **Footer.** The range text `Showing <a> to <b> of <n> entries`, where `<n>` is the number of tasks the filters admit; a rows-per-page selector offering `10`, `25`, `50` and `100`, with `25` the default and the active size drawn with a solid fill; and a numbered pagination bar with Previous and Next controls, the same bar the audit log page uses.

Each row carries exactly one link, the title, which leads to the task's page, `/roadmaps/{name}/tasks/{id}` (see [The Task Page](#the-task-page)). The row itself is not a link.

Rows appear in descending `priority`, then ascending `created_at`, then ascending `id`. The first two keys are the default order of `rmp task list`; the third makes the order total, so a task lands on the same page on every request. Filtering removes rows from that order and never reorders the rows that remain.

### Filter bar

The filter bar is an ordinary HTML form submitted by `GET` to the page itself. It carries five controls, and no others:

| Control | Parameter | Values | Filters by |
|---------|-----------|--------|------------|
| Search box | `q` | Any text | The task `title` or its `#<id>` reference contains the text |
| Sprint | `sprint` | `Any sprint`, `No sprint` (`none`), or one option per sprint of the roadmap, shown as `Sprint #<id> <title>` in the planned sprint order | Membership: tasks in no sprint, or tasks of that sprint |
| Status | `status` | A dropdown of checkboxes: `BACKLOG`, `SPRINT`, `DOING`, `TESTING`, `COMPLETED` | The task's `status` equals any checked value |
| Type | `type` | A dropdown of checkboxes: the ten task types | The task's `type` equals any checked value |
| Apply | - | - | Submits the form |

Choosing values and activating Apply, or pressing Enter in the search box, submits the form and the server renders the filtered list; choosing a sprint or checking a box does not submit by itself. A dropdown with no box checked does not filter its dimension; its toggle reads `Any status` or `Any type`, the value itself when one box is checked, or `<n> selected` when several are. Applying the filters always returns to page 1 and keeps the current page size. There is no priority filter, no severity filter and no reset button: priority and severity remain visible in every row. The filters are removed by choosing `Any sprint`, unchecking every box and emptying the search box, then applying; the `Reset` link shown when nothing matches restores the default filter state (see [Filter persistence](#filter-persistence)).

- **OR within a dimension, AND across dimensions.** Several checked statuses admit a task whose status is any one of them, and likewise for types. A task is listed when it satisfies every active criterion, and a request with no active criterion lists every task. `?q=cache&status=DOING&status=TESTING&type=BUG` lists the tasks of type `BUG` whose status is `DOING` or `TESTING` and whose title or `#<id>` reference contains `cache`, and no other task.
- **What the search matches.** Only the `title` and the reference written with its leading `#`, so both `42` and `#42` find task 42. Matching is case-insensitive substring matching after trimming surrounding whitespace from the term and applying Unicode normalisation (NFC), so a title typed with a precomposed `é` and one typed with `e` plus a combining accent are found by either spelling. Accents are not ignored: `cafe` does not find `Café`. Every other task field is excluded.
- **Every control has an accessible name.** Each control carries a programmatic label, and each is reachable and operable from the keyboard.

### Query parameters and pagination

Filtering and pagination are performed **on the server**, and the state of the list travels in the URL, so a filtered page survives a reload, can be bookmarked or shared, and is restored by the browser's Back navigation. The page accepts exactly six parameters:

| Parameter | Accepted value |
|-----------|----------------|
| `q` | Any string |
| `sprint` | `none`, or the `id` of a sprint of this roadmap |
| `status` | Repeatable; each occurrence one of the five task statuses, spelled exactly as the enum spells it |
| `type` | Repeatable; each occurrence one of the ten task types, spelled exactly as the enum spells it |
| `page` | An integer of at least `1` (1-based page number) |
| `size` | `10`, `25`, `50` or `100` (rows per page; default `25`) |

Every pagination link and rows-per-page link keeps the active filters. Changing the page size returns to page 1.

**An invalid value is ignored, never an error.** A `sprint`, `status` or `type` value that is not accepted — a wrong case (`bug` for `BUG`), a sign, surrounding spaces, a leading zero, the `id` of another roadmap's sprint, or an empty value — lists exactly what the request would list without that value, and the control shows its *any* state. Each occurrence of `status` and `type` is validated on its own, so `?status=DOING&status=doing` filters by `DOING` alone, and a value repeated counts once. An unusable `page` falls back to `1`, and a `page` beyond the last page renders the last page. An unusable `size` falls back to `25`. A parameter the server cannot decode is treated as absent, a repeated `q`, `sprint`, `page` or `size` is read from its first occurrence, and any other parameter — `priority` and `severity` included — is ignored. The parameters are independent: an ignored one leaves the others applied. Whatever the parameters carry, the page answers HTTP `200`.

The page loads no script of its own. Its one script is the vendored Tabler script, which opens the Status and Type dropdowns; filtering still submits through Apply, and the list and every control are rendered by the server. With scripting disabled the dropdowns do not open, so the checked statuses and types cannot be changed, while the search, the sprint select, Apply, pagination and the page-size selector still work.

### Filter persistence

The filter state — `q`, `sprint`, `status`, `type` and `size`, never `page` — is remembered across visits in one cookie, `rmp_tasks_filters`, which the server sets and reads; no script touches it and the page uses no browser storage. The cookie is shared by every roadmap and set with `Path=/`, `Max-Age=31536000` (one year), `HttpOnly` and `SameSite=Lax`.

- **A request carrying any of the six parameters** takes its state from the URL alone and its HTTP 200 response sets the cookie to the accepted state. A value longer than 4000 bytes, which only a long search term can produce, is not written, and the cookie already held stays as it was.
- **A request carrying none of them** — such as the sidebar's Tasks link or a task page's `Back to tasks` link — renders page 1 from the cookie, and never rewrites it. Every cookie part is validated as a URL parameter would be, for the roadmap being viewed, so a sprint of another roadmap is ignored.
- **With no cookie**, the defaults apply: every status except `COMPLETED`, every type, every sprint, no search, 25 rows per page.

The cookie holds a presentation choice only: it is not a session and grants nothing, and it is never written to a roadmap database or graph store. The page's responses carry `Vary: Cookie` besides `Cache-Control: no-store`, and never answer `304`.

### Empty states

When no task satisfies the request, the card keeps its header and filter bar, so the filters can be changed in place, and shows an empty state in place of the table and footer:

- A roadmap with no task shows `No tasks yet` and points to `rmp task create`, whatever the filters, and offers no `Reset` link.
- A roadmap holding tasks, none of which satisfies the active filters — including one whose tasks are all `COMPLETED`, under the defaults — shows `No task matches the filters` with a `Reset` link. The link restores the default filter state (`?status=BACKLOG&status=SPRINT&status=DOING&status=TESTING`), keeps the page size, and, being an explicit request, stores that state in the cookie.

### Read-only and read cost

The page is read-only: it offers no control that creates, edits, moves or reorders a task, no selection and no modal. The filter form only narrows what the page shows, and the `rmp` CLI remains the sole write path.

Rendering the page performs two reads: one read of the roadmap's sprints (for the sprint options and to validate `sprint`), and one read of the roadmap's tasks carrying the accepted `sprint`, `status` and `type` values as bound SQL parameters. A third read, a count of the roadmap's tasks, is issued only when that filtered read is empty and carried a sprint, status or type predicate, to choose between the two empty states. The page resolves no task's sprint, because no row shows one. The search, the total and the page are computed in memory over the rows already read. The `-l, --limit` default of `rmp task list` is not applied, so the total in the footer is the true number of matching tasks. The number of queries — two, or three for an empty filtered list — does not grow with the number of tasks, the page size, or the number of active filters.

## The Sprint Board

`/roadmaps/{name}/sprints/{id}` presents the sprint's member tasks as a read-only **three-column board**, placed between the sprint's details card and its Comments card. It follows the GitLab issue board model in structure and departs from it in interaction: the board moves nothing and edits nothing. The page renders no task table.

### Three columns, grouped by what the work is doing

The board has exactly three columns, presented left to right:

| Column | Holds the sprint's tasks whose status is |
|--------|------------------------------------------|
| `WAITING` | `BACKLOG` or `SPRINT` |
| `DOING` | `DOING` or `TESTING` |
| `CLOSED` | `COMPLETED` |

This is the same grouping the sprint status summary line at the top of the page already uses — pending, open, completed — rather than a second categorisation invented for the board. That is what makes the two agree by construction: the `WAITING` count is the summary line's `P`, the `DOING` count is its `A`, the `CLOSED` count is its `C`, and the three sum to its `T`. A task status enum with five closed values and three columns claiming all five means no member task can fall outside the board, so there is no fourth column and no "other" column.

A sprint member is never in `BACKLOG` status: a task returns to `BACKLOG` only by leaving its sprint, and `rmp task stat <id> BACKLOG` is refused for every sprint member. In practice `WAITING` therefore holds `SPRINT` tasks. The column still claims `BACKLOG`, so that the three columns claim all five statuses and no member task can fall outside the board.

Each column header carries a Tabler badge with that column's task count, coloured by the canonical status of the group it holds: `WAITING` takes the colour of `SPRINT`, `DOING` that of `DOING`, and `CLOSED` that of `COMPLETED`. The canonical status is the one a task is in at that stage — a task waiting in a sprint is `SPRINT`.

All three columns are always present, in that order, whatever the sprint holds. A column with no task keeps its heading and its `0` count badge and shows its own in-column empty state, so a sprint with no member tasks renders an empty board rather than no board.

### Order within a column

Each column is ordered by the question that column answers:

| Column | Order | What you read at the top |
|--------|-------|--------------------------|
| `WAITING` | Planned in-sprint execution order (`position` ascending) | The next task to develop |
| `DOING` | `started_at` descending | The task that entered `DOING` most recently |
| `CLOSED` | `closed_at` descending | The task closed most recently |

`WAITING` is a queue of work not yet started, so the plan is what you want from it: it is the order `rmp sprint tasks` returns and `rmp sprint reorder` sets, and reordering the sprint through the CLI reorders that column. `DOING` and `CLOSED` are not queues but records of what has happened, so they lead with the most recent and a CLI reorder does not touch them. The board therefore holds more than one notion of order, deliberately: each column is ordered by the one thing that column is about.

A task in `TESTING` sits in the `DOING` column and is ordered by `started_at` as well — when it entered `DOING`, not when it entered `TESTING` — so one key orders the whole column.

Where two cards carry the same ordering timestamp, which is ordinary because a bulk `rmp task stat` stamps a batch alike, they fall back to the planned order; a card with no ordering timestamp sorts last in its column. The fallback is the plan because that is the only other order the sprint defines.

### Cards

Each card presents one member task on three lines:

1. The task **`title`**, leading the card.
2. The task **reference** `#<id>` on its own line, in muted text.
3. One line carrying both remaining groups: the **`priority` badge** and the **`severity` badge** at the leading edge, prefixed `P` and `S` and coloured by band exactly as in the tasks page's list, and the two **counters** at the trailing edge — the number of comments first, then the number of subtasks, each an icon followed by its number.

The badges and the counters share a line because they hold one kind of information — what the task is, and how much is attached to it — and because height is the scarce dimension in a column that is bounded and scrolls. Where the card is too narrow to hold both groups, the line wraps inside the card rather than overflowing it, so the card, its column and the page never scroll horizontally.

Both counters are always rendered, including when either or both are `0`, so a zero is a statement rather than a silence. The card shows no status badge, because the column it sits in already states the status, and it shows no type and no dependency counts: those are on the task page the card links to.

The whole card is a link to that task's page, so a pointer click, a touch tap, and the Enter key open it (see [The Task Page](#the-task-page)).

### Layout and read cost

The board takes a bounded height of `60vh`, never falling below the floor the interface uses for its full-height regions, and each column scrolls vertically and independently within it. It is deliberately not sized to the space the page body leaves: the page carries the sprint's details above the board and its Comments card below, and a board that grew with the sprint's task count would push those comments further away with every task added. When the three columns do not fit the viewport, the column strip scrolls horizontally inside its own container and the page itself never scrolls horizontally.

The three columns divide the width of the board equally and grow with the viewport, down to a floor of `17rem` below which the strip scrolls horizontally. The columns are separated by a `0.75rem` gap, and a card's body carries `0.75rem` of padding on all four sides instead of the `1rem` the UI framework gives a small card. Both lengths are expressed in `rem` and therefore follow the reader's own text size.

The page performs two comment reads whatever the number of member tasks: the sprint's own comment log, which the Comments card renders in full, and one grouped query for the comment count of every rendered card. Neither grows with the number of member tasks, and the board issues no query per column and none per card. The subtask counter costs no read of its own, because the sprint's member-task read already carries it.

## The Task Page

`/roadmaps/{name}/tasks/{id}` shows one task on its own read-only page. It is the page every row of the tasks page's list and every card of the sprint board links to.

- **Header.** The pretitle carries `Task #<id>` and the task's status badge; the task `title` is the page title. A `Back to tasks` action returns to the roadmap's tasks page. On viewports narrower than 576px the action sits on its own row below the title. The sidebar highlights the Tasks view.
- **Browser tab title.** `#<id> <title> - <roadmap> - <hostname>`, so several open task pages can be told apart.
- **Sprint context.** A small card names the sprint the task belongs to, `Sprint #<id>` and its title, as a link to the sprint page, with the sprint's status badge, the task's place in the sprint's planned execution order (`Position n of m`), and the sprint's progress (`c of m tasks completed`, with a progress bar). A task in no sprint shows `In the backlog: this task belongs to no sprint.` instead.
- **Details.** Every remaining field of the task, Severity before Priority. The parent, depends-on and blocks references are links to those tasks' pages. Commit hashes are shown in full and wrap rather than being cut off.
- **Text fields.** The four Markdown fields (functional requirements, technical requirements, acceptance criteria, completion summary) each in its own card, rendered as rich text across the full width of the card.
- **Comments.** The task's Comments card, oldest first (see [Comment Surfaces](#comment-surfaces)).
- **Layout.** On wide viewports the sprint context and details sit in a narrow side column to the right of the text and comments; on narrow viewports the page is one stacked column and the details list uses two columns. The page never scrolls horizontally.

A task id that is not an integer, or that names no task in that roadmap, returns HTTP `404`.

## The Knowledge-Graph Query Bar and Data Endpoint

The knowledge-graph page renders its visualisation from a single editable Cypher query. Above the graph card sit three controls, left to right: a multi-line **query box** pre-filled on load with the default query `MATCH (n) OPTIONAL MATCH (n)-[r]->(m) RETURN n, r, m`, a **Search** button that re-runs the query in the box (Ctrl+Enter in the query box does the same), and a **node-limit dropdown** offering exactly `50`, `100`, `250`, `500`, `1000` and `3000`, with `100` selected by default.

Searching re-fetches `GET /roadmaps/{name}/graph/data` with the query box text as `q` and the dropdown value as `limit`, then re-renders the graph in the currently selected layout.

**The statement is executed as written, and it may write.** The endpoint does not examine the statement and refuses nothing for what it does, so a `CREATE`, a `SET`, a `DETACH DELETE` or a schema `CREATE INDEX` typed into the query box is sent to the roadmap's graph server and committed there, exactly as the same statement would be under `rmp graph client`. The page shows no confirmation and asks for no credential before running one, and **nothing authenticates the request**: the only access controls are the bind address, the host check and the cross-site refusal. See [Security](#read-only-pages-one-writable-endpoint-and-security).

A statement that returns no node and no edge — one that matched nothing, one that returned a number, a `SHOW INDEXES` that returned tabular rows, and a `CREATE` that returned no columns at all — is answered HTTP `200` with `{"nodes": [], "edges": []}`. The four are indistinguishable in the response, because none of them failed: each ran, and none produced an element the response shape can carry. A schema listing is read from `rmp graph client`, which returns the rows; this endpoint's document has nowhere to put them.

### How this endpoint reaches the graph

`rmp graph serve` holds a roadmap's graph open and answers Cypher over a Unix domain socket, and it is the only process that opens that store (see [DOCS/commands/graph.md](graph.md#running-a-graph-server)). **This endpoint reaches the graph the way `rmp graph client` reaches it, and by no other means.**

- **It is a client, and it is one in this process.** The endpoint uses the same client mechanism the CLI uses — `internal/graphclient`, linked into the `rmp` binary — to connect to `~/.roadmaps/{name}/graph.sock`, complete the protocol handshake, send the statement and read the result back. It opens no graph store, takes no advisory lock, runs no recovery, creates no `graph/` directory, and checkpoints nothing: a statement that wrote committed inside the server, which checkpoints on its own cadence and at its own shutdown. It also **spawns no subprocess for this**. It does not shell out to `rmp graph client`; the browser launch at startup is the only child process `rmp web` ever creates, and the only one it is allowed to create.
- **What it shares with the CLI is the value mapping, not the document.** Node and relationship values cross one shared mapping, so what the engine said is what both surfaces carry. The documents differ and are meant to: `rmp graph client` publishes the engine's columns and rows, while this endpoint publishes a `{nodes, edges}` view for the visualisation and carries no `columns`, no `rows`, no `counters` and no query plan. A statement whose counters or plan you need is one to run from the command line.
- **Nothing configures this.** There is no flag, no query parameter and no environment variable. The socket is the one derived from the roadmap name, and nothing can point it elsewhere. A server started for a roadmap is used for that roadmap's graph page from the next request onward, and stopping it takes the page back to unreachable just as silently: resolution runs once per request and its outcome is never cached.
- **A statement sent to a server is executed as written**, writes included, and the security consequence below is unchanged by that. The server authenticates nobody either.
- **A lost connection is not retried.** A serialisation conflict inside the server is re-sent under the retry policy, like any other client's; a connection lost or unanswered *after* the statement was sent is not, and is reported as what it is — the outcome is genuinely unknown, because a commit is durable before it is acknowledged. Re-running it could apply it twice, and this process has no store to re-run it against in any case.

### Unreachable, unavailable, and the two answers that must not be confused

**No server reachable is HTTP `503`, recorded at `WARN`.** It covers a socket that does not exist, a socket file a killed server left behind, and a socket that answers without yielding a server. In every one of them this web server is working correctly: the roadmap and its database are readable, every other route is served, and the one thing missing is a process the operator starts with `rmp graph serve -r <name>`. Starting it clears the condition with no change to this server and none to the request, which is exactly what `503` states. `500` is refused for it, because `500` asserts that *this* server failed and would send an operator hunting a fault that is not there. No `Retry-After` is sent: nothing in the product knows when an operator will start a server, so a header carrying a guess would be worse than its absence.

**A derived socket path longer than the platform allows is HTTP `500`, recorded at `ERROR`, and it is settled before anything is probed.** No process can bind such a path, so probing it could tell the handler nothing it does not already know — and what it knows is not "no server happens to be listening" but "none can ever listen here". No delay alleviates that and no operator action short of moving or renaming the roadmap changes it, so announcing a service that will come back would be false. The bound is the platform's — 107 bytes on Linux and Windows, 103 on macOS, FreeBSD and OpenBSD, counted in bytes rather than characters — and `~/.roadmaps/{name}/graph.sock` crosses it under a deep enough home directory, with no unusual roadmap name. See [DOCS/commands/graph.md](graph.md#the-socket-path-has-a-length-limit).

**Keeping the two apart is the point.** They look alike from the browser — both answer the opaque `internal server error` body, and neither carries a `kind`, because neither request ever reached a statement — and they are opposite conditions on the console, which is where an operator reads them. One says *start a server*; the other says *this roadmap's graph can never be served from where it sits*. Recording the transient one at `ERROR` would put an `ERROR` on every page load of a roadmap whose server is simply not running, which trains an operator to ignore the level that means something is broken.

**The page says which state it is in, and never calls an unreachable graph an empty one.** The knowledge-graph page renders in every case — a roadmap with no server still has its page, its query bar and its layout dropdown — and it is the data fetch that fails, not the route. On a `503` the page clears whatever it was showing and displays *This graph cannot be reached*, with `rmp graph serve -r <name>` as the remedy. A graph that a server **is** serving and that simply holds nothing displays *This graph is empty* instead, with a `rmp graph client` example for putting the first node in it. The two states are visually distinct because their remedies have nothing in common, and an interface that showed "no data" for both would tell an operator whose server is stopped that their graph had been emptied.

**A server started on a non-default socket is invisible here, and there is no way around it.** `rmp graph serve --socket <path>` is followed by `rmp graph client`, which publishes the same flag. This endpoint publishes none and can receive none: it is an HTTP handler, `rmp web` serves every roadmap at once rather than one, and no request parameter carries a socket path. It therefore resolves the derived path, learns inside the probe deadline that nothing is listening there, and answers `503` — the same answer it gives for a roadmap nobody is serving, because from where it stands that is the same fact. That happens on every request for that roadmap's graph, deterministically, for as long as that server runs, and the console record names the derived socket rather than the one the server actually bound, because nothing in the product knows that a server is running elsewhere. **Start a server without `--socket` whenever the same roadmap is also browsed.**

**The same absence of a flag is why an over-long derived socket path cannot be worked around from this surface.** On the command line the remedy is real and complete: `--socket` naming a shorter path passes the length check on `rmp graph serve` and on `rmp graph client` alike, so the pair meets there and that roadmap works normally. This endpoint publishes no such flag and can receive no path, so the only thing that brings its graph data back is a shorter derived path — a shorter home directory, or a shorter roadmap name.

### Query time budget: 5 seconds

This web server's own connection timeouts bound the connection, not the work a handler does. A client that sends its headers promptly, stays connected and reads the response as soon as it arrives satisfies all of them however long the handler takes. This endpoint is the one route whose work a caller drives, because the caller writes the query, so the work is bounded by an explicit budget:

- **The statement runs under a budget of 5 seconds, and the graph server is the end that enforces it.** That server takes the value as its maximum statement timeout and sets no default beside it: the maximum is clamped onto a client that asks for longer and applied unconditionally to one that asks for nothing, so a statement submitted here can neither raise its own nor escape the budget by naming none, and one that would run for longer is cancelled there. It is the same budget the CLI's statements run under, read from one declaration, so the two surfaces can never report different figures for it.
- **The request keeps a later deadline of its own**, the wait budget of 7.5 seconds rather than the statement budget itself, purely as a backstop against a server that answers nothing. It is deliberately later than the budget so that a statement which committed just before the budget expired is never reported as one that wrote nothing.
- **The request's own context still cancels**, so the two sources compose: a client that disconnects cancels the statement immediately. That request is not a query-bar failure and is not blamed on the budget: it is answered `499` and recorded at `INFO` (see [Requests abandoned by the client](#requests-abandoned-by-the-client)).
- **The budget bounds the work; the node limit bounds only the result.** These are two different bounds, and neither substitutes for the other. The injected `LIMIT` clause bounds how many rows the query returns, and therefore how large the response is — it does not bound the work the engine performs to produce those rows. A query that aggregates over a Cartesian product, for instance, scans the whole product before any limit applies: its cost grows with the size of the store while its response stays a few bytes long. The time budget is the only bound on that work.
- **Exhausting the budget is a query execution failure**, surfaced with the page's existing "query failed to execute" message, in place. The page does not crash, the failure triggers no write and no navigation, the graph already shown is left as it is, and the user can edit the query, lower the node limit and search again.
- **No new status and no new error class.** A request whose query exceeded the budget is answered exactly as any other execution failure — HTTP `400` with `kind` `execution`. Exhausting the budget never terminates the process; the server keeps serving.
- **The budget is per request**, and cancelling a statement changes no data: a cancelled statement's transaction rolls back whole in the server, so it leaves every node, relationship, property, label, index and constraint as it found them, including a statement that had created a relationship between two nodes already joined in that direction. What a cancelled statement that had created nodes can leave in the write-ahead log is the engine's reservations of node identifiers for them, which describe no element of the graph (see [DOCS/commands/graph.md](graph.md#known-limitations)). Nothing is checkpointed by this process — this endpoint opens no store and folds no snapshot, and what a cut statement costs the server is described under [DOCS/commands/graph.md](graph.md#durability-checkpoints-and-shutdown). A statement that completes within the budget is served exactly as it was before the budget existed, with nothing truncated and no latency added.
- **What a request may receive is bounded separately, by the received result ceiling.** The client this endpoint shares with `rmp graph client` pulls a result in batches of 1000 rows and receives at most 256 MiB of record bytes for one statement. A result over that ceiling is not rendered in part: the request fails as an `execution` failure (see [Failure responses](#failure-responses)). The ceiling applies whether or not the endpoint injected its node `LIMIT`, so a statement that carries its own `LIMIT`, or that admits none, is still bounded by it, and the memory a read's result costs this process is proportional to the ceiling rather than to the rows the budget would have let it receive. It bounds each request, not the number of requests served at once: **known limit** — this interface applies no process-wide limit on how many graph data requests it serves at once, so serving several at once it can hold the ceiling's worth for each. The ceiling is fixed: no flag, environment variable or request parameter changes it.

### Statement forms that admit no `LIMIT`

The endpoint applies the resolved limit by appending a top-level `LIMIT <n>` clause on a **new line** (never after a space, which a trailing line comment would swallow). Injection is suppressed in exactly two cases:

1. **The query already carries a top-level `LIMIT`.** The user's own clause takes precedence and the dropdown value is not applied.
2. **The statement is a form that admits no `LIMIT` clause.** Appending one to such a statement bounds nothing — it makes the statement fail in the **parser** — so a statement that `rmp graph client` runs would be unusable through this endpoint. Two forms are affected, and each runs exactly as the caller wrote it:
   - **A statement with no top-level `RETURN`.** A `LIMIT` attaches only to a projection, so a statement that does not end in one admits none. This covers the standalone procedure call — a statement whose first clause is `CALL` and that has no top-level `RETURN` — and it covers every write with no projection: a `CREATE`, a `SET`, a `DETACH DELETE`, a schema `CREATE INDEX`. A `CALL ... YIELD ... RETURN ...` **is** projected and is an ordinary reading query for this rule, so the resolved limit is injected into it exactly as into a `MATCH ... RETURN`, and so is `MATCH ... SET ... RETURN ...`.
   - **A schema-introspection command** — `SHOW INDEXES`, `SHOW INDEX`, `SHOW CONSTRAINTS`, `SHOW CONSTRAINT`, tails included. The engine's `SHOW` parser rejects `ORDER BY`, `SKIP` and `LIMIT` on every one of those forms, so a `RETURN` tail does not make a `LIMIT` injectable and the rule above would not catch it.

Suppressing a statement with no projection costs nothing, which is why the rule can be that wide: the node limit bounds the **result**, and a statement that projects nothing returns no row, so it contributes no node and no edge to the response whatever is appended to it. The only effect an injection could have on one is to make it fail in the parser.

Each form is recognised on the masked normalization of the statement and anchored to the start of it, so a keyword appearing only inside a string literal, a comment or a backtick-quoted identifier does not affect the decision. Suppression refuses nothing: it decides only whether a `LIMIT` is appended. A suppressed statement is not capped by the node limit; what still bounds it is the time budget above.

### Failure responses

The endpoint answers every failed query-bar request with HTTP `400 Bad Request` and a JSON body of exactly two string fields, `error` and `kind`. `kind` is the machine-readable class; `error` is the human-readable reason the page shows in place. `SPEC/WEB.md § Query-Bar Error Handling`, rule 4, is the canonical enumeration of the `kind` values: a value is added or removed there first, and every other statement of the set refers to it rather than repeating it.

There are exactly three, and there is nothing else the endpoint can refuse:

| `kind` | Raised when | `error` carries |
|--------|-------------|-----------------|
| `invalid_limit` | The `limit` parameter is not one of the six allowed values. The endpoint rejects it rather than clamping it to the nearest allowed value, and the statement is not executed | The rejected value |
| `plan_prefix` | The statement carries an `EXPLAIN` or `PROFILE` prefix, as the engine's own parser recognises one — in any mixture of case, and after whitespace or a comment. The response carries nodes and edges and has no place for a query plan, so the statement is refused and never sent: it writes nothing, and the answer is the same with no graph server running. A statement in which the word appears other than as its prefix, and text the parser cannot parse, are not refused here. To see the plan, remove the prefix here or run the statement with `rmp graph client` | Always the same line, naming neither the prefix nor the statement: `query not run: the query bar cannot show a query plan; remove the EXPLAIN or PROFILE prefix, or run the statement with rmp graph client` |
| `execution` | The statement failed once it was running — invalid Cypher syntax, for example, or a schema statement the engine refuses; or it was cancelled for exhausting the 5-second budget; or every attempt of the retry policy lost a serialisation conflict against another writer; or every attempt of the retry policy met a revoked snapshot, because concurrent writes outpaced a read-only statement; or a statement that commits in batches (`CALL { ... } IN TRANSACTIONS`) stopped before completing; or the result the statement returned exceeded the 256 MiB received result ceiling; or a single row of that result was larger than the client accepts in one message; or the connection to the server was lost, or went unanswered, after the statement had been sent | The engine's own diagnostic text, so the user reads the same diagnostic the CLI prints for that statement. Six cases carry `rmp`'s own words instead, because the engine's would not tell the user what to do: a retry exhausted on conflicts names the contention, states that nothing was written and asks for the same statement again; a retry exhausted on revoked snapshots names the revoked snapshot in the same way; a batched statement that stopped before completing states how many batches remain committed, or that their number is unknown, asks for the graph to be read back before the statement is run again, and ends with the engine's own diagnostic; a result over the received result ceiling states that nothing was printed and that any change the statement made was committed, and asks for the result to be bounded; a result with a single row larger than the client accepts in one message says the same of what was printed and committed, asks for the row to be narrowed, and ends with the protocol library's own error text; and a lost or unanswered connection says plainly that the statement's outcome is unknown |

Three further values — `not_read_only`, `schema_introspection` and `relationship_read_direction` — were published while the endpoint still classified a statement by what it does before running it. It classifies nothing about what a statement does now, so there is no verdict left for them to carry, and the four-deep precedence rule between them went with them. The `plan_prefix` refusal is not such a verdict: it is decided by the answer a statement asks for, and the same statement without its prefix is sent like any other.

- **One status for all three.** In each case this server can serve the route and refuses the request the caller made, which is what HTTP `400` states; the `kind` field is what distinguishes them. A budget exhaustion is neither a `503` (delay alleviates nothing, since the same statement exhausts the same budget again) nor a `504` (this server is no gateway or proxy). **A write conflict is a `400` too, and the contrast with the `503` above is what settles it**: there, no graph server could be reached at all; here, one was reached, ran the statement, and went on serving every other request while it did. `503` would announce a service that is unavailable, which that server is not, and would invite a `Retry-After` nothing in the product can compute — nothing knows when the contending writer will stop. **A retry exhausted on revoked snapshots is a `400` for the same reason.** A read-only statement that concurrent writes outpace inside the server can have its snapshot revoked; the server reports that under the code it gives a lost conflict, and the client this endpoint shares with the CLI tells the two apart by the message and re-sends the statement under the same retry policy. A request whose retry eventually succeeds is answered `200` like any other. When every attempt meets a revoked snapshot, the request is answered `400` with `kind` `execution` and `error` `query failed to execute: graph read snapshot revoked: concurrent writes outpaced the read and its snapshot was revoked on every attempt within the 2.5s retry budget; nothing was written. The statement is valid — run it again, narrow the read, or run it when writes are quieter.` — the line `rmp graph client` prints for the same condition, not the contention line, whose remedy of spreading writes does not apply to a statement that wrote nothing. When the attempts of one request met both conditions, the `error` is the line of the condition the last attempt met: the contention line if it lost a conflict, the revoked-snapshot line if its snapshot was revoked. The statement is never re-sent outside the retry policy. **A batched statement that stopped before completing is a `400` too.** A statement written with `CALL { ... } IN TRANSACTIONS` commits each batch as a transaction of its own, so when one batch fails, the batches committed before it remain committed. Such a request is answered `400` with `kind` `execution`, and its `error` is the line `rmp graph client` prints for the same condition, in the form the shared client selects: when the engine's diagnostic states how many batches remain committed, `query failed to execute: graph batched write stopped before completing and was not retried; N batch(es) committed before the failure remain committed. Read the graph back before running the statement again: <engine diagnostic>`; when it does not, `query failed to execute: graph batched write stopped before completing and was not retried; some batches may have been committed before the failure, and their number is unknown. Read the graph back before running the statement again: <engine diagnostic>`. `N` is the number of committed batches and `<engine diagnostic>` is the engine's own text. The page's user therefore learns that the graph shown may no longer be the graph stored. This statement is never re-sent, under the retry policy or otherwise: a re-send would apply the committed batches a second time. **A result over the received result ceiling is a `400` too.** The shared client stops receiving a result whose records exceed 256 MiB, so no node and no edge of it is rendered — a partial graph would be presented as the answer to the statement, which it is not — and the request is answered `400` with `kind` `execution` and `error` `query failed to execute: graph result exceeded the 256 MiB received result ceiling; nothing was printed, and any change the statement made was committed. Add a LIMIT, or narrow the RETURN to fewer or smaller values.` — the line `rmp graph client` prints for the same condition, its "nothing was printed" included, so one condition reads the same on both surfaces. It says that any change the statement made was committed because a statement that writes is committed whole before its first row is returned, so the failure is not a write that did not happen. It is not a `413`, which describes request content larger than the server will process; what is too large here is the result, not the request. The statement is never re-sent: the same statement over the same graph returns the same result. **A result with a single row larger than the client accepts in one message is a `400` too.** The shared client reads each message with the protocol library's limit on one message and its decoder's budget for one message, and closes the connection when either refuses one, so no node and no edge of the result is rendered. The request is answered `400` with `kind` `execution` and `error` `query failed to execute: graph result has a single row larger than the client accepts in one message; nothing was printed, and any change the statement made was committed. Narrow the RETURN to fewer or smaller values: <protocol diagnostic>` — the line `rmp graph client` prints for the same condition, where `<protocol diagnostic>` is the library's own error text stating which limit was met and by how much. It is not the lost-connection text: the client closed the connection itself, and the outcome is known. A `LIMIT`, injected or written, does not clear it, because one row is at fault. The default query meets it as any other statement does: a node or relationship whose property value makes its row too large fails the default query too, for as long as the graph holds that value, and the page shows the message in place rather than skipping the element; the graph is corrected through the CLI. The statement is never re-sent.
- **The order.** The `limit` is resolved first and the prefix is examined second, both before any graph server is looked up. A request carrying an invalid `limit` is answered `invalid_limit` whatever its statement is — a prefixed one or an unexecutable one included — and the statement is neither examined for a prefix nor executed. A request whose `limit` was accepted and whose statement carries a prefix is answered `plan_prefix` and the statement is never sent, so that answer stays `400` for a roadmap no server is serving and for one whose socket path is too long to bind, where an unprefixed statement is answered `503` and `500`. That is not a precedence rule so much as a consequence of the order the endpoint does its work in; `execution` is reached only by a request whose `limit` was accepted and whose statement carries no prefix.
- **Keyword spacing is the engine's verdict, not this endpoint's.** `SHOW INDEXES` written with a single space is routed to the engine's schema parser, runs, and is answered HTTP `200` with an empty graph. `SHOW  INDEXES` written with two spaces, a tab or a line break is not routed there: it reaches the general Cypher grammar and fails, so it is answered `400` with `kind` `execution` and the engine's own diagnostic, which names `SHOW` rather than the spacing. This endpoint publishes no `invalid_keyword_spacing` class and prescribes no spacing correction. The CLI answers the same way, for the same reason (see [DOCS/commands/graph.md](graph.md)).
- **The boundary against the two 5xx.** Neither of them carries this body shape, because neither request ever reached a statement: a roadmap no server is serving is `503`, and a derived socket path no process could bind is `500`. What separates both from the `400` of an execution failure is *when* the failure surfaces — once the statement is already running, from the run itself or from the walk over its result, it is an execution failure. The three are also separated on the console: a `400` is a `WARN` (your statement failed), the `503` is a `WARN` (a dependency is not running), and the `500` is an `ERROR` (this server, or its environment, is at fault). See [Console Log](#console-log) and [Unreachable, unavailable, and the two answers that must not be confused](#unreachable-unavailable-and-the-two-answers-that-must-not-be-confused).

- **A checkpoint is not this endpoint's to fail.** A statement that wrote commits durably inside the graph server before it is acknowledged; the checkpoint that folds the committed state into a snapshot belongs to that server, on its own cadence and at its own shutdown, so nothing about it reaches this request or this console. One cause of a refused checkpoint never clears — a committed field longer than the snapshot format accepts is refused by every later checkpoint of that graph, so the write-ahead log is never folded again and every open replays more of it, until a statement shortens or removes the field — and the place that reports it is the server's own stderr. The commit-time half of the same condition, a field too long for the write-ahead log, does reach the caller: it is an ordinary `execution` failure here, carrying whatever diagnostic crossed the connection. See [DOCS/commands/graph.md](graph.md#how-long-a-field-may-be).

In every case the message is shown in place on the page, the page does not crash, and the failure triggers no write and no navigation.

## Comment Surfaces

Comments recorded through `rmp task comment-add` and `rmp sprint comment-add` are surfaced on two read-only places in the interface. Both only display data: neither creates, edits, nor deletes a comment, and the CLI remains the sole write path.

### Task comments: the task page's Comments card

The task page (`/roadmaps/{name}/tasks/{id}`) shows the task's comments as a chronological timeline in a Comments card, rendered last on the page. Its header carries the title `Comments`, a badge with the number of comments, and the text `Oldest first`.

- **Order and completeness.** Oldest first, exactly the order `rmp task comment-list` returns (`created_at` ascending, comment `id` ascending as the tie-breaker). Every comment of the task is rendered: no type filter and no count limit.
- **What each entry shows.** The comment's `type` as a badge, its `created_at` timestamp, an edited marker carrying the `updated_at` timestamp when that value is not null, and the `body`.
- **Type badge colour.** Neutral for every one of the seven task comment types. The semantic colour mapping used for status, priority, and severity is not extended to comment types.
- **Line breaks.** A comment body is multi-line as authored through the CLI, and the timeline preserves the author's line breaks; the text wraps inside the card, so no horizontal scrolling is introduced.
- **Empty state.** A task with no comments shows a plain message in place of the timeline, not an empty list and not a missing section.

### Sprint comments: the Comments card

The dedicated sprint page (`/roadmaps/{name}/sprints/{id}`) shows the sprint's own comments in a Comments card, placed after the member-tasks board and rendered last on the page.

- **Scope.** The card shows the comments of the sprint itself. It does not show, aggregate, or merge in the comments of the sprint's member tasks; those are on each task's own page.
- **Order and completeness.** Oldest first, exactly the order `rmp sprint comment-list` returns. Every comment of the sprint is rendered: no type filter and no count limit.
- **Card header.** The card title `Comments` with a badge showing the number of comments, and the text `Oldest first`.
- **What each entry shows.** The same four elements as the task timeline: the `type` badge, `created_at`, the edited marker when `updated_at` is not null, and the `body`. The badge is neutral for every one of the four sprint comment types.
- **Empty state.** A sprint with no comments shows an empty-state message in place of the timeline. The card itself is always present.

The comments of every task rendered on a page are loaded in a single grouped query over the whole set of rendered task ids, never one query per task, so the number of comment queries per page does not grow with the number of tasks. The surfaces add no server endpoint: no route returns comments on their own, and comments are not embedded in any JSON the CLI emits for a task or a sprint.

## Exit Codes

These are the exit codes of the `rmp web` **process** (distinct from the per-request HTTP statuses above).

| Exit Code | Meaning |
|-----------|---------|
| 0 | Server started and was later stopped by `SIGINT` / `SIGTERM` (graceful shutdown) |
| 1 | Requested host/port could not be bound (explicit `--port` in use, or host not assignable); or the data directory `~/.roadmaps/` exists but could not be read or created; or the listener stopped accepting connections after the server had started, for a reason other than a graceful shutdown |
| 2 | Unknown flag or unexpected positional argument; an `--allow-host` element that is not a host name (`Error: invalid input: invalid value for --allow-host: "X" is not a host name`), or a second `--allow-host` occurrence |
| 6 | `--port` value out of range 0-65535 or not an integer |

## Examples

```bash
# Start on the default host (loopback: no other machine can connect) and port (opens the browser)
rmp web

# Start without launching a browser; just print the served URL
rmp web --no-open

# Start on a specific port
rmp web --port 9000

# Expose the interface on the network (all interfaces; prints a warning; the graph query bar can write)
rmp web --host 0.0.0.0 --port 9000

# Expose it, but serve only localhost, IP addresses, the machine's own names and intranet.example
rmp web --host 0.0.0.0 --port 9000 --allow-host intranet.example
```

## Read-Only Pages, One Writable Endpoint, and Security

- **The pages are read-only.** The server accepts only `GET` and `HEAD`; every other method that passes the host and site checks below returns HTTP `405`. It exposes no route that creates, edits, or deletes a roadmap, task, sprint, comment or audit entry, serving a page writes no rows and no audit-log entry, and the CLI remains the sole write path for all of them.
- **The graph data endpoint is the exception, and it is a write grant.** `GET /roadmaps/{name}/graph/data` sends the Cypher statement its `q` parameter carries to the roadmap's graph server, as written. It does not classify the statement and refuses nothing for what the statement does, so:
  - a `GET` of that endpoint can create, change and delete nodes, relationships, properties and labels, and can create and drop indexes and constraints. `?q=MATCH (n) DETACH DELETE n` empties the roadmap's knowledge graph and commits it, in the graph server that runs it;
  - **no authentication stands in the way.** The server has no login, no token, no session and no per-route authorisation. Any client that can open the bound address can issue that request;
  - **the only access controls are the bind address, the host check and the cross-site refusal.** On the default loopback bind no other machine can connect, but the local browser connects on behalf of any page it loads. The cross-site refusal removes most requests a foreign page causes, but not those of a DNS-rebinding page, which the browser treats as this interface's own origin: by default such a page is served and can read every roadmap and write any roadmap's knowledge graph. `--allow-host` is the defence. Neither check refuses a local process that sends neither `Origin` nor `Sec-Fetch-Site` and names an accepted host, as `curl` does. `--host 0.0.0.0`, or any other non-loopback address, extends the reachable set to everything that can route to the host, and it is a **write** grant over every roadmap's knowledge graph, not a read grant;
  - a `GET` with side effects departs from RFC 9110 § 9.2.1, which defines `GET` as a safe method, so an intermediary, a browser prefetch, a crawler or a repeated history entry may re-execute a destructive statement without the user asking again. The endpoint stays `GET`-only because the query bar's contract is a URL, and the departure is recorded rather than left to be discovered;
  - there is no undo. The graph store has no per-statement history to roll back to, and `rmp` offers no graph restore command.
- **A request touches the store through the graph server and never directly.** This process opens no graph store, so it runs no recovery, takes no advisory lock and folds no snapshot; what a statement changes on disk it changes inside `rmp graph serve`, and a request that runs no write leaves `snapshot/` and every file of the write-ahead log exactly as it found them. The one grant that matters is therefore the one above: reaching the bound address is reaching every graph a server is holding open.
- **Loopback by default.** The server binds the loopback interface (`127.0.0.1`) by default, so no other machine can connect to it. The bind limits which connections reach the server, not which requests it serves: which requests are served is decided by the two checks below. Exposing the interface on the network via `--host 0.0.0.0` (all interfaces, or any other non-loopback address) is the explicit opt-in; doing so prints a network-exposure warning to stderr at startup. Read the graph-endpoint grant above before making that choice.
- **Host check.** Every request, `/static/...` included, is checked before any route is matched. The port in its `Host` field (or its absolute-form target) must be the port the listener is bound to — the one the startup URL reports — and a host with no port is accepted only when that port is `80`.

  **Without `--allow-host`, the host name is not checked:** any name with the bound port is served, on every bind. This is intended: the interface is meant to be reached by any name that routes to the machine — its hostname, its mDNS name, a VPN name such as Tailscale MagicDNS. The consequence is that a DNS-rebinding page is not stopped (see the write grant above).

  **With `--allow-host <name>[,<name>...]`, a strict allowlist applies.** The accepted host parts are the bind's base names, the machine's own names, and the names listed:

  | Bind host | Base host parts |
  |-----------|-----------------|
  | Loopback (`localhost`, or any loopback address, the default `127.0.0.1` and `::1` included) | `127.0.0.1`, `localhost`, `[::1]`, and the bind host itself |
  | Unspecified (`0.0.0.0`, `::`, or an empty host) | `localhost`, and any IP literal |
  | Any other address or name | `localhost`, and the bind host itself |

  The machine's own names are the hostname, its first label, `<first label>.local`, its canonical name, and the reverse-DNS names of every address on an interface that is up, which covers Tailscale MagicDNS names and LAN router names. They are looked up at startup (2 seconds per lookup, concurrently) and refreshed in the background, at most every 30 seconds, when a request names an unknown name; no request waits on a lookup, and without `--allow-host` no lookup is made at all. Names are compared ignoring ASCII case, exactly as written: a trailing dot makes a different name and no wildcard is accepted. The request's own name is never resolved to decide whether to admit it, which is what defeats DNS rebinding.

- **A refused request is answered `403`.** The response is `text/plain; charset=utf-8` with the single line `host not allowed` or `origin not allowed` (the host check runs first), carries `Cache-Control: no-store`, runs no handler, and writes one `WARN` record (see [Console Log](#console-log)). `SPEC/WEB.md § Security and Constraints`, rules 13 to 15, is canonical for both checks.
- **Path-traversal guard.** Roadmap names from the URL are validated before any filesystem path is built, so a crafted name cannot traverse outside `~/.roadmaps/`.
- **Tabler dark-theme UI.** The interface is built on the vendored Tabler admin-dashboard framework in its dark theme (navigation sidebar that collapses to a hamburger menu on small viewports, top navbar, page headers, Tabler cards/tables/badges). The right of the top navbar holds the roadmap switcher, a Tabler dropdown naming the selected roadmap (`Select roadmap` on the roadmap index) and listing every roadmap, the selected one highlighted. Choosing a roadmap keeps the current view - Dashboard, Sprints, Tasks, Audit or Knowledge graph - in the chosen roadmap; a sprint's or a task's own page leads to the chosen roadmap's Sprints or Tasks list, and the roadmap index leads to its Dashboard. The sidebar has no Roadmaps entry: the brand link leads to the roadmap index, whose sidebar holds the brand alone. Each page header is rendered by one shared template and its title names the view rather than the roadmap - Sprints, Tasks, Audit, Knowledge graph - so the roadmap is stated once in the sidebar and once in the navbar, and never a third time. A sprint's own page is the exception: it shows that sprint's title with its status badge, under the pretitle `Sprint #<id>`. A page header carries an actions control only where one acts on the page (the graph page's layout dropdown) or returns to the parent record (the sprint page's back link); it never repeats a link the sidebar already lists. Task and sprint status, priority, and severity render as colour-coded Tabler badges (for example completed work in green, in-progress in blue, high priority or critical severity in red), so state is scannable at a glance. In the dark theme, the text of every badge has a contrast ratio of at least 4.5:1 against its background, and the keyboard focus indicator of every focusable element on the tasks page and the sprint board has a contrast ratio of at least 3:1 against every colour adjacent to it, meeting WCAG 2.2 Level AA.
- **Self-contained.** Every asset (HTML, CSS, JavaScript, the vendored Tabler framework and D3.js with the d3-sankey plugin, the Inter font, and the Tabler Icons SVG icons, which pages render inline) comes from the binary's embedded set, and every file asset is served under `/static/`; no page references a CDN, a remote font host, or any other remote origin. The server makes no outbound request, except the name lookups it makes, only when `--allow-host` is given, to gather the machine's own names.

## See Also

- `SPEC/WEB.md` - full behaviour of the running server (routes, data flow, self-contained delivery, mobile-first design, security)
- `SPEC/COMMANDS.md` (Web Interface) - the command-line contract
- `DOCS/commands/graph.md` - the knowledge graph the graph page visualises
- `DOCS/commands/task.md` and `DOCS/commands/sprint.md` - the comment subcommands that write the logs these pages display
