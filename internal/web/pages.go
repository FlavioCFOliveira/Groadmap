package web

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"

	"github.com/FlavioCFOliveira/Groadmap/internal/utils"
)

// contentTypeHTML and contentTypeJSON are the response content types for
// page routes and the graph data endpoint respectively (SPEC/WEB.md
// § Routes and Pages).
const (
	contentTypeHTML = "text/html; charset=utf-8"
	contentTypeJSON = "application/json"
)

// chrome carries the data the shared Tabler admin-shell partials need
// (head, sidebar, top navbar, page header): the page <title> (built by
// documentTitle), the active roadmap (empty on the index, set on a roadmap's
// pages so the sidebar lists that roadmap's Tasks/Sprints/Graph links), the
// active nav section so the sidebar can highlight the current view, and the
// page header's title column.
// It is embedded on every page view model under the field name Chrome, which
// the layout.html partials reference (SPEC/WEB.md § UI Framework).
//
// Markdown is set on exactly the pages that can render a Markdown field — the
// roadmap sprints page, the roadmap sprint page, and the roadmap task page — and
// makes the head partial link the syntax-highlighting stylesheet
// /static/highlight.css; the roadmap tasks page renders none and does not link it
// (SPEC/WEB.md § Markdown Rendering, rule 7; Acceptance Criterion 182).
//
// Charts is set on exactly the two pages that draw charts — the dashboard page
// and the roadmap sprint page — and makes the head partial link the vendored
// Tabler vendors stylesheet, which carries Tabler's ApexCharts styling, after the
// Tabler stylesheet (SPEC/WEB.md § Dashboard Chart Library, rules 2 and 3).
//
// Switcher is the menu of the top navbar's roadmap switcher: one item per
// roadmap, in the roadmap index order, built by switcherItems from the roadmap
// list the page read for this request (SPEC/WEB.md § UI Framework, rule 19).
type chrome struct {
	Title    string
	Roadmap  string
	Active   string
	Heading  pageHeading
	Switcher []switcherItem
	Markdown bool
	Charts   bool
}

// switcherItem is one roadmap in the menu of the top navbar's roadmap switcher.
// Name is the roadmap's name, Href the switch target switcherItems computed for
// it, and Active marks the roadmap whose data the page shows; on the roadmap
// index page no item is active. Name and Href are rendered through
// html/template, Name as text and Href as a URL attribute value (SPEC/WEB.md
// § UI Framework, rule 19).
type switcherItem struct {
	Name   string
	Href   string
	Active bool
}

// switcherItems builds the roadmap switcher's menu for a page: one item per
// name, in the order given, which is the order the roadmap index lists the
// roadmaps. selected is the roadmap the page belongs to, empty on the roadmap
// index page, and its item alone is marked active. section is the page's chrome
// Active value, and it alone decides every item's href (SPEC/WEB.md § UI
// Framework, rule 19, Switch target):
//
//   - the roadmap index ("roadmaps") and the dashboard ("dashboard") lead to
//     /roadmaps/{target};
//   - the sprints, tasks, audit, and graph views lead to the same view of
//     {target}, /roadmaps/{target}/{view}.
//
// A sprint's own page and a task's own page carry the Active value of their
// parent list ("sprints" and "tasks"), so they lead to that list: a record
// identifier belongs to its own roadmap and names nothing in another. The href
// is built from the path alone, so it never carries the current request's query
// string or fragment. The names are the roadmap names discovery returns, which
// may hold any character the open rule does not refuse — a space, `%`, `?`, `#`,
// or a non-ASCII letter among them (SPEC/COMMANDS.md § Existing Roadmap Name
// Resolution) — so each is percent-encoded as one path segment by
// roadmapPathSegment (SPEC/WEB.md § Routes and Pages, path-parameter rule 6).
func switcherItems(names []string, selected, section string) []switcherItem {
	suffix := switchTargetSuffix(section)
	items := make([]switcherItem, len(names))
	for i, name := range names {
		items[i] = switcherItem{
			Name:   name,
			Href:   "/roadmaps/" + roadmapPathSegment(name) + suffix,
			Active: selected != "" && name == selected,
		}
	}
	return items
}

// roadmapPathSegment percent-encodes a roadmap name as one URL path segment
// (RFC 3986, Section 3.3), the form every URL the server writes carries it in
// (SPEC/WEB.md § Routes and Pages, path-parameter rule 6). url.PathEscape
// encodes `/`, `?`, `#`, `%`, a space, every control character, and every octet
// of a non-ASCII character, and never an unreserved character, so `kgA634` is
// written unchanged, `Q4 Planning` as `Q4%20Planning`, and `notes%2026` as
// `notes%252026`; the router's decoding of the segment yields the name back
// exactly. It is also the page templates' roadmapSegment function. html/template
// leaves a %XX sequence in a URL attribute as it is, so the value is not encoded
// twice.
func roadmapPathSegment(name string) string {
	return url.PathEscape(name)
}

// switchTargetSuffix returns the path segment that follows /roadmaps/{target}
// in the switch target of a page whose chrome Active value is section. The
// dashboard and the roadmap index lead to the roadmap's landing page, which has
// no suffix; so does any other value, the landing page being the one view every
// roadmap is guaranteed to have (SPEC/WEB.md § UI Framework, rule 19).
func switchTargetSuffix(section string) string {
	switch section {
	case "sprints", "tasks", "audit", "graph":
		return "/" + section
	default:
		return ""
	}
}

// readSwitcher reads the roadmap list for the roadmap switcher of a page
// belonging to the roadmap selected, and builds its menu. The list is read
// afresh on every call, so a roadmap created or removed while the server runs
// shows on the next page load. When the list cannot be read the request is
// answered as the roadmap index answers the same failure — HTTP 500 with the
// opaque body and one ERROR record — and ok is false: the page is never
// rendered with an empty or partial switcher (SPEC/WEB.md § UI Framework,
// rule 19; § What Is Logged).
func readSwitcher(w http.ResponseWriter, r *http.Request, selected, section string) (items []switcherItem, ok bool) {
	names, err := loadRoadmapNames()
	if err != nil {
		failServer(w, r, "roadmap list read failed", err, slog.String("roadmap", selected))
		return nil, false
	}
	return switcherItems(names, selected, section), true
}

// titleSeparator joins the segments of a page's document title: one space,
// one ASCII hyphen-minus, one space (SPEC/WEB.md § Document Title, rule 1).
const titleSeparator = " - "

// serverHostname is the serving machine's hostname as os.Hostname reported it,
// read once by serve at startup before any request is served, and used by every
// page's document title for the whole session. It is empty when the lookup
// failed or returned an empty string, which drops the hostname segment from
// every title (SPEC/WEB.md § Document Title, rules 4 and 5). The request never
// sets it: the Host header plays no part in the title. Tests assign it directly;
// the package runs no test with t.Parallel, so the swap is unsynchronised.
var serverHostname string

// readHostname returns the hostname lookup reports, or the empty string when
// lookup fails. An unavailable hostname is not an error: the caller serves
// normally and the titles omit the hostname segment (SPEC/WEB.md § Document
// Title, rule 5). lookup is os.Hostname in production.
func readHostname(lookup func() (string, error)) string {
	name, err := lookup()
	if err != nil {
		return ""
	}
	return name
}

// documentTitle builds the text of a page's <title> element: the roadmap, the
// area, and the hostname, joined by titleSeparator. An empty roadmap (the
// roadmap index, which belongs to no roadmap) or an empty hostname drops that
// segment together with its separator, so a title never starts or ends in a
// separator. The title carries no product name. It is rendered as escaped text
// by html/template (SPEC/WEB.md § Document Title).
func documentTitle(roadmap, area, hostname string) string {
	title := area
	if roadmap != "" {
		title = roadmap + titleSeparator + title
	}
	if hostname != "" {
		title += titleSeparator + hostname
	}
	return title
}

// taskDocumentTitle builds the task page's <title>: the task segment first — the
// reference #<id>, one space, and the task's title as stored and whole — then the
// roadmap and the hostname, as on every other page. The title is neither
// truncated nor normalised: a browser collapses the whitespace of a document
// title itself, and a title that contains the separator is written as stored
// (SPEC/WEB.md § Document Title, rule 7). It is rendered as escaped text.
func taskDocumentTitle(id int, title, roadmap, hostname string) string {
	return documentTitle("", "#"+strconv.Itoa(id)+" "+title+titleSeparator+roadmap, hostname)
}

// pageHeading is the content of the page header's title column, rendered by
// the single shared pageTitle partial so the pages cannot drift into one
// convention each (SPEC/WEB.md § Shared Page-Header Partial).
//
// Title names the VIEW, never the roadmap: the shell already states the
// roadmap in the sidebar's section label and in the top navbar, so a third
// statement in the page title would say the same thing again while leaving the
// view unnamed. Pretitle is set only by the sprint page and the task page, the
// two pages that present an individual record rather than a view of the
// roadmap; Badge is that record's status, rendered inside the pretitle right
// after its text and never in the title, and BadgeClass the colour variant the
// badge mapping gives it. A Badge without a Pretitle is not rendered. Lead and LeadCode are the
// roadmap index's lead line, whose trailing path renders inside a <code>
// element; every other page leaves them empty.
//
// Every field is rendered as text through html/template.
type pageHeading struct {
	Pretitle   string
	Title      string
	Badge      string
	BadgeClass string
	Lead       string
	LeadCode   string
}

// indexView is the view model for the roadmap index page. Roadmaps is the
// discovered roadmap list (empty renders the Tabler empty state).
type indexView struct {
	Roadmaps []string
	Chrome   chrome
}

// graphPageView is the view model for the knowledge-graph page shell. Name
// is the roadmap whose graph the page visualises; it is reused to build the
// /static/-free, same-origin data-endpoint URL the client script fetches.
type graphPageView struct {
	Name   string
	Chrome chrome
}

// handleIndex renders the roadmap index page: every roadmap discovered
// under ~/.roadmaps/, each linking to its detail and graph pages. With no
// roadmaps it renders an empty state (still HTTP 200) — the absence of
// roadmaps is not an error (SPEC/WEB.md § Roadmap Index Page).
func handleIndex(w http.ResponseWriter, r *http.Request) {
	names, err := loadRoadmapNames()
	if err != nil {
		failServer(w, r, "roadmap list read failed", err)
		return
	}
	// The one roadmap list read feeds both the page's own list and the roadmap
	// switcher, which on this page belongs to no roadmap and marks none.
	renderHTML(w, r, "index.html", indexView{
		Chrome: chrome{
			Title:  documentTitle("", "Roadmaps", serverHostname),
			Active: "roadmaps",
			Heading: pageHeading{
				Title:    "Roadmaps",
				Lead:     "Read-only view of the roadmaps under",
				LeadCode: "~/.roadmaps/",
			},
			Switcher: switcherItems(names, "", "roadmaps"),
		},
		Roadmaps: names,
	})
}

// handleDashboard renders a roadmap's dashboard, the roadmap's landing page: the
// four key figures, the current sprint card, the four charts, and the four
// card-tables, all from one consistent read of the roadmap database (SPEC/WEB.md
// § Roadmap Dashboard Page). The {name} is validated and confirmed to exist
// before any data read; an invalid or unknown name yields 404 (handled by
// resolveRoadmap), an internal read error yields 500.
//
// The request instant is read once here, and every figure that depends on the
// current time uses that one value (SPEC/WEB.md § Roadmap Dashboard Page,
// definition 4).
func handleDashboard(w http.ResponseWriter, r *http.Request) {
	name, ok := resolveRoadmap(w, r)
	if !ok {
		return
	}

	data, err := loadDashboard(r.Context(), name, dashboardNow())
	if err != nil {
		failServer(w, r, "dashboard load failed", err, slog.String("roadmap", name))
		return
	}
	switcher, ok := readSwitcher(w, r, name, "dashboard")
	if !ok {
		return
	}
	data.Chrome = chrome{
		Title:    documentTitle(name, "Dashboard", serverHostname),
		Roadmap:  name,
		Active:   "dashboard",
		Heading:  pageHeading{Title: "Dashboard"},
		Charts:   true,
		Switcher: switcher,
	}
	renderHTML(w, r, "dashboard.html", data)
}

// handleSprints renders a roadmap's sprints page: the roadmap's
// sprints grouped into the three tabs (Próximos / Actual / Concluídos), with
// the Actual tab active by default. Every sprint, the OPEN one included, is
// rendered through the shared sprintCard partial as a card with NO member tasks
// on it; the full sprint detail block, with the member-tasks board, lives only
// on the single Roadmap Sprint Page. It does NOT render the full tasks table
// either (SPEC/WEB.md § Roadmap Sprints Page; § Shared Sprint-Card Partial).
// The {name} is validated and confirmed to exist before any
// data read; an invalid or unknown name yields 404 (handled by
// resolveRoadmap), an internal read error yields 500.
func handleSprints(w http.ResponseWriter, r *http.Request) {
	name, ok := resolveRoadmap(w, r)
	if !ok {
		return
	}

	data, err := loadSprints(r.Context(), name)
	if err != nil {
		failServer(w, r, "sprints page load failed", err, slog.String("roadmap", name))
		return
	}
	switcher, ok := readSwitcher(w, r, name, "sprints")
	if !ok {
		return
	}
	data.Chrome = chrome{
		Title:    documentTitle(name, "Sprints", serverHostname),
		Roadmap:  name,
		Active:   "sprints",
		Heading:  pageHeading{Title: "Sprints"},
		Markdown: true,
		Switcher: switcher,
	}
	renderHTML(w, r, "sprints.html", data)
}

// handleTasks renders a roadmap's tasks page: the roadmap's tasks, of any status,
// as one paginated list in a Tabler card, filtered by the page's query parameters
// on the server, each row linking to that task's own page (SPEC/WEB.md § Roadmap
// Tasks Page).
//
// No query parameter and no cookie content can change this route's status codes:
// every value maps to a list, an unacceptable one being ignored as though absent.
// The {name} is validated and confirmed to exist before any data read; an invalid
// or unknown name yields 404 (handled by resolveRoadmap), an internal read error
// yields 500.
//
// The response depends on the request's Cookie header as well as on its URL, so
// every response of the route, whatever its status, carries Vary: Cookie beside
// the Cache-Control: no-store the security-header middleware sets; the route
// emits no validator and evaluates no conditional header, so it never answers 304
// (SPEC/WEB.md § Cache Policy, rule 5). Only an HTTP 200 response to an explicit
// request sets the filter-state cookie; a HEAD request runs this same handler,
// so its response carries the same headers, Set-Cookie included (SPEC/WEB.md
// § Roadmap Tasks Page, Filter persistence).
func handleTasks(w http.ResponseWriter, r *http.Request) {
	w.Header().Add("Vary", "Cookie")

	name, ok := resolveRoadmap(w, r)
	if !ok {
		return
	}

	req := newTasksRequest(r)
	data, err := loadTasks(r.Context(), name, &req)
	if err != nil {
		failServer(w, r, "task list load failed", err, slog.String("roadmap", name))
		return
	}
	switcher, ok := readSwitcher(w, r, name, "tasks")
	if !ok {
		return
	}
	data.Chrome = chrome{
		Title:    documentTitle(name, "Tasks", serverHostname),
		Roadmap:  name,
		Active:   "tasks",
		Heading:  pageHeading{Title: "Tasks"},
		Switcher: switcher,
	}
	if req.explicit {
		if cookie := filterCookie(data.query.cookieValue()); cookie != nil {
			http.SetCookie(w, cookie)
		}
	}
	renderHTML(w, r, "tasks.html", data)
}

// handleTask renders the Roadmap Task Page: every field of one task, the task's
// comments, and the context of the sprint it belongs to, all rendered on the
// server (SPEC/WEB.md § Roadmap Task Page).
//
// The {name} is validated and confirmed to exist before any data read
// (resolveRoadmap), and {id} is parsed before any read: an invalid or unknown
// name, a non-integer id, and an id that is not a task of THIS roadmap all yield
// 404 — the last one because the read is scoped to this roadmap's own database,
// so another roadmap's task is not reachable here. Any other read failure yields
// 500 and is logged once, at ERROR (SPEC/WEB.md § What Is Logged).
//
// The response is data-derived, so the security-header middleware already gives
// it, its 404 included, Cache-Control: no-store; nothing is set here
// (SPEC/WEB.md § Cache Policy).
func handleTask(w http.ResponseWriter, r *http.Request) {
	name, ok := resolveRoadmap(w, r)
	if !ok {
		return
	}

	// A non-integer {id} is a 404, exactly like an unknown roadmap: it is not a
	// task of the roadmap. No database read happens for an invalid id.
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}

	data, err := loadTask(r.Context(), name, id)
	if err != nil {
		if errors.Is(err, utils.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		failServer(w, r, "task page load failed", err,
			slog.String("roadmap", name), slog.Int("task", id))
		return
	}

	switcher, ok := readSwitcher(w, r, name, "tasks")
	if !ok {
		return
	}
	// The second hierarchical page header: the page presents an individual
	// record, so its pretitle is the task's id followed by the task's status
	// badge, and its title is the task's title alone. The page belongs to the
	// roadmap's Tasks view, so the sidebar highlights Tasks (SPEC/WEB.md § Shared
	// Page-Header Partial, rule 2; § Roadmap Task Page, Active view).
	data.Chrome = chrome{
		Title:   taskDocumentTitle(id, data.Task.Title, name, serverHostname),
		Roadmap: name,
		Active:  "tasks",
		Heading: pageHeading{
			Pretitle:   "Task #" + strconv.Itoa(id),
			Title:      data.Task.Title,
			Badge:      string(data.Task.Status),
			BadgeClass: taskStatusBadge(data.Task.Status),
		},
		Markdown: true,
		Switcher: switcher,
	}
	renderHTML(w, r, "task.html", data)
}

// handleAudit renders a roadmap's audit log page: one page of the full audit
// log (every operation and entity type) as a read-only table ordered by
// performed_at DESC, with a Previous/Next pagination footer (SPEC/WEB.md
// § Roadmap Audit Log Page). The {name} is validated and confirmed to exist
// before any data read (resolveRoadmap); an invalid or unknown name yields 404,
// an internal read error yields 500.
//
// The page query parameter is parsed defensively and never errors: an absent,
// empty, non-integer, or garbage value resolves to page 1, and any out-of-range
// value is clamped to the nearest valid page inside loadAudit (page < 1 -> 1,
// page > last -> last). The audit page therefore never returns 404 for an
// out-of-range or unparseable page; it renders 200 with the clamped page
// (SPEC/WEB.md § Routes and Pages, audit page status mapping).
func handleAudit(w http.ResponseWriter, r *http.Request) {
	name, ok := resolveRoadmap(w, r)
	if !ok {
		return
	}

	// Parse the page parameter defensively. strconv.Atoi rejects empty,
	// non-integer, and out-of-range text; on any failure we fall back to page 1,
	// which loadAudit then clamps against the real total. An absent parameter is
	// the empty string and also falls back to 1. No error path here ever yields
	// a non-200 status (SPEC/WEB.md § Roadmap Audit Log Page).
	requestedPage, err := strconv.Atoi(r.URL.Query().Get("page"))
	if err != nil {
		requestedPage = 1
	}

	data, err := loadAudit(r.Context(), name, requestedPage)
	if err != nil {
		failServer(w, r, "audit page load failed", err,
			slog.String("roadmap", name), slog.Int("page", requestedPage))
		return
	}
	switcher, ok := readSwitcher(w, r, name, "audit")
	if !ok {
		return
	}
	data.Chrome = chrome{
		Title:    documentTitle(name, "Audit", serverHostname),
		Roadmap:  name,
		Active:   "audit",
		Heading:  pageHeading{Title: "Audit"},
		Switcher: switcher,
	}
	renderHTML(w, r, "audit.html", data)
}

// handleSprint renders a single sprint's page: all of its fields and its task
// list in planned in-sprint execution order. The {name} is validated and
// confirmed to exist before any data read (resolveRoadmap). The {id} path
// value MUST be a valid integer; a non-integer id yields 404 without any data
// read, and an integer id that is not a sprint of the roadmap yields 404 from
// loadSprint (db.GetSprint returns utils.ErrNotFound). Any other read error is
// an internal 500 (SPEC/WEB.md § Roadmap Sprint Page; Routes and Pages,
// path-parameter rule 3, and the HTTP status mapping).
func handleSprint(w http.ResponseWriter, r *http.Request) {
	name, ok := resolveRoadmap(w, r)
	if !ok {
		return
	}

	// A non-integer {id} is a 404, exactly like an unknown roadmap: it is not
	// a sprint of the roadmap. strconv.Atoi also rejects out-of-int64 range
	// and any non-numeric text. No filesystem or database read happens for an
	// invalid id.
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}

	data, err := loadSprint(r.Context(), name, id)
	if err != nil {
		// No sprint with this id belongs to the roadmap -> 404. Any other
		// read failure (I/O, corrupt store) is an internal 500.
		if errors.Is(err, utils.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		failServer(w, r, "sprint page load failed", err,
			slog.String("roadmap", name), slog.Int("sprint", id))
		return
	}

	switcher, ok := readSwitcher(w, r, name, "sprints")
	if !ok {
		return
	}
	// The one hierarchical page header: it presents an individual record, not a
	// view of the roadmap, so it alone carries a pretitle, and that pretitle is
	// the sprint's id followed by the sprint's status badge; the title is the
	// sprint's title alone. The roadmap name is not repeated there, the shell
	// states it twice already (SPEC/WEB.md § Shared Page-Header Partial, rule 2).
	data.Chrome = chrome{
		Title:   documentTitle(name, "Sprint #"+strconv.Itoa(id), serverHostname),
		Roadmap: name,
		Active:  "sprints",
		Heading: pageHeading{
			Pretitle:   "Sprint #" + strconv.Itoa(id),
			Title:      data.Sprint.Title,
			Badge:      string(data.Sprint.Status),
			BadgeClass: sprintStatusBadge(data.Sprint.Status),
		},
		Markdown: true,
		// The Sprint progress card's gauge is drawn with ApexCharts, styled by
		// the Tabler vendors stylesheet (SPEC/WEB.md § Sprint Detail
		// Sub-Template, rule 7, Page script).
		Charts:   true,
		Switcher: switcher,
	}
	renderHTML(w, r, "sprint.html", data)
}

// handleGraphPage renders the knowledge-graph page shell. The page loads the
// vendored D3.js (and the d3-sankey plugin) and the local graph.js from
// /static/, then fetches the graph data endpoint to render the node-link
// visualisation in the layout chosen on the page. The {name} is validated and
// confirmed to exist before rendering.
func handleGraphPage(w http.ResponseWriter, r *http.Request) {
	name, ok := resolveRoadmap(w, r)
	if !ok {
		return
	}
	switcher, ok := readSwitcher(w, r, name, "graph")
	if !ok {
		return
	}
	renderHTML(w, r, "graph.html", graphPageView{
		Chrome: chrome{
			Title:    documentTitle(name, "Knowledge graph", serverHostname),
			Roadmap:  name,
			Active:   "graph",
			Heading:  pageHeading{Title: "Knowledge graph"},
			Switcher: switcher,
		},
		Name: name,
	})
}

// handleGraphData serves the roadmap's graph as JSON in the Graph View Data
// shape (SPEC/DATA_FORMATS.md § Graph View Data). The {name} is validated and
// confirmed to exist before any read.
//
// The endpoint accepts two optional URL query parameters the page's query bar
// sends: q (the Cypher statement to run; the default full-graph query when
// absent) and limit (the node limit; default 100 when absent). It stays GET/HEAD
// only; there is no POST and no request body (SPEC/WEB.md § Graph Data Endpoint;
// § Graph Query Bar). What the statement does is not examined, and it may write,
// in the graph server that runs it. The one statement not sent is one the
// engine's parser reports as carrying an EXPLAIN or PROFILE prefix, which is
// refused before any graph server is resolved (SPEC/WEB.md § Query-Bar Error
// Handling, rule 12).
//
// # Four answers to a failure, and the two 5xx are deliberately not one
//
//   - **A request its client abandoned is HTTP 499 at INFO**, decided before
//     any of the three below and by the request's context alone, so a caller
//     that left is never reported as a failed statement or a missing server
//     (SPEC/WEB.md § Requests Abandoned by the Client).
//   - **A classified query-bar failure is HTTP 400 at WARN.** It is a
//     client-visible, non-fatal condition returned as a structured JSON error so
//     the page can show the distinct in-place message. It is the caller's request
//     that failed and not this server, so the record carries the same kind the
//     response body does. The failure classes are enumerated in one place only —
//     SPEC/WEB.md § Query-Bar Error Handling, rule 4 — which this comment names
//     rather than repeats.
//   - **No graph server reachable is HTTP 503 at WARN.** The graph is a
//     dependency the operator starts with `rmp graph serve`, and starting it
//     clears the condition; this server is working correctly and goes on serving
//     every other route. The body is the opaque `internal server error` and
//     carries no path; the line naming the socket goes to the log, where the
//     operator reads it (§ Knowledge Graph from the GoGraph Store, rules 1 and 2;
//     Acceptance Criteria 149 and 164).
//   - **Anything else is HTTP 500 at ERROR**, including the one graph failure
//     that is not transitory: a derived socket path over the platform's bound, on
//     which no server can EVER listen.
//
// **The levels are not decoration.** Acceptance Criterion 165 drives both 5xx
// against one server and requires the 503 to produce exactly one WARN and ZERO
// ERROR records. Recording the 503 at ERROR would put an ERROR on every page load
// of a roadmap whose server is not running, which trains an operator to ignore
// the level that means something is broken — and it would break Acceptance
// Criterion 141's count of one ERROR per 500 in the same stroke.
func handleGraphData(w http.ResponseWriter, r *http.Request) {
	name, ok := resolveRoadmap(w, r)
	if !ok {
		return
	}

	view, err := loadGraphView(r.Context(), name, r.URL.Query().Get("q"), r.URL.Query().Get("limit"))
	if err != nil {
		// Abandonment is decided first and by the request's context alone: a
		// probe the cancellation stopped would otherwise read as a missing graph
		// server (503), and a statement it cut as a lost connection (400
		// execution). Neither is true of a caller that simply left
		// (SPEC/WEB.md § Requests Abandoned by the Client, rules 1 and 4;
		// § Query-Bar Error Handling, rule 8).
		if answerIfAbandoned(w, r, err, slog.String("roadmap", name)) {
			return
		}
		if qe, isQE := asGraphQueryError(err); isQE {
			logClientWarn(r, "graph query bar request failed", http.StatusBadRequest, qe,
				slog.String("roadmap", name), slog.String("kind", qe.Kind))
			renderJSONStatus(w, r, http.StatusBadRequest, map[string]any{"error": qe.Reason, "kind": qe.Kind})
			return
		}
		if ue, isUE := asGraphUnavailable(err); isUE {
			// No kind: the query-bar error shape belongs to the 400s and names a
			// fault in what the caller submitted. Nothing the caller submitted is
			// at fault when no server is running, and the request never reached a
			// statement (SPEC/WEB.md § Query-Bar Error Handling, rule 6).
			logClientWarn(r, "graph server unavailable", http.StatusServiceUnavailable, ue,
				slog.String("roadmap", name))
			http.Error(w, "internal server error", http.StatusServiceUnavailable)
			return
		}
		failServer(w, r, "graph view load failed", err, slog.String("roadmap", name))
		return
	}
	renderJSON(w, r, view)
}

// renderHTML executes the named template into a buffer first, so a template
// error produces a clean 500 rather than a half-written 200 response, then
// writes the buffered HTML with the HTML content type. html/template's
// contextual auto-escaping is the defence against injecting roadmap-derived
// text into the page (SPEC/WEB.md § Frontend Rules, rule 1).
func renderHTML(w http.ResponseWriter, r *http.Request, name string, data any) {
	var buf bytes.Buffer
	if err := pageTemplates.ExecuteTemplate(&buf, name, data); err != nil {
		// The failure is detected and answered here, so it is logged here and
		// names its own subject: the template that would not execute
		// (SPEC/WEB.md § What Is Logged). The handler that called us has
		// nothing further to log on the way out.
		//
		// A 500 sets no cookie, and neither does the 499 of an abandoned
		// request, so a Set-Cookie the handler staged for the 200 it expected
		// is withdrawn before either is written (SPEC/WEB.md § Roadmap Tasks
		// Page, Filter persistence, Which responses set it).
		w.Header().Del("Set-Cookie")
		failServer(w, r, "page template execution failed", err, slog.String("template", name))
		return
	}
	w.Header().Set("Content-Type", contentTypeHTML)
	_, _ = buf.WriteTo(w)
}

// renderJSON writes v as pretty-printed JSON with two-space indentation and
// a trailing newline, consistent with all other Groadmap JSON output
// (SPEC/DATA_FORMATS.md § Implementation Notes). HTML escaping is kept ON
// (the encoder's default) as defence-in-depth: <, >, and & in roadmap-derived
// strings are emitted as <, >, and &, so the JSON can never be
// mistaken for or broken out into executable HTML if it is ever read as a
// document. graph.js consumes the payload via fetch()+JSON.parse and renders
// strings with D3 .text()/textContent, where the unicode escapes are decoded
// back to the identical characters — the visualisation is unchanged
// (SPEC/WEB.md § Graph Data Endpoint).
func renderJSON(w http.ResponseWriter, r *http.Request, v any) {
	renderJSONStatus(w, r, http.StatusOK, v)
}

// renderJSONStatus is renderJSON with an explicit HTTP status, used for the
// structured, read-only query-bar error responses (HTTP 400) the graph data
// endpoint returns (SPEC/WEB.md § Query-Bar Error Handling). The body is
// buffered and encoded first, so a Content-Type header and the status line are
// written together and never after the body, and an encode failure still yields
// a clean 500 rather than a half-written response. HTML escaping stays ON, as in
// renderJSON.
func renderJSONStatus(w http.ResponseWriter, r *http.Request, status int, v any) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		// As in renderHTML: answered here, so logged here. The status the
		// caller intended is recorded alongside the 500 actually sent, because
		// an encode failure on a 400 body and one on a 200 body are different
		// defects (SPEC/WEB.md § What Is Logged).
		failServer(w, r, "response body encoding failed", err, slog.Int("intended_status", status))
		return
	}
	w.Header().Set("Content-Type", contentTypeJSON)
	w.WriteHeader(status)
	_, _ = buf.WriteTo(w)
}
