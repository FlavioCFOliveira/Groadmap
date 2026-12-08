package web

import (
	"io/fs"
	"log/slog"
	"net/http"
	"strings"

	"github.com/FlavioCFOliveira/Groadmap/internal/utils"
)

// contentSecurityPolicy restricts every resource type to the server's own
// origin, consistent with the self-contained, no-remote-origin asset model.
// It allows inline styles (the vendored Tabler framework and D3 use them) and
// data: image sources, but forbids inline and remote scripts (every script is
// served from /static/), forbids framing, and pins <base> to the same origin
// (SPEC/WEB.md § Security Headers).
const contentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'"

// noDirFS wraps an fs.FS so that opening a directory fails with fs.ErrNotExist.
// Mounting http.FileServer over it suppresses the auto-generated browseable
// directory listings (GET /static/ and GET /static/vendor/ return 404) while
// individual files still resolve normally (SPEC/WEB.md § Static Assets).
type noDirFS struct{ fs.FS }

// Open opens name, but returns fs.ErrNotExist (a 404 through http.FileServer)
// when name is a directory, so no directory listing is ever served.
func (f noDirFS) Open(name string) (fs.File, error) {
	file, err := f.FS.Open(name)
	if err != nil {
		return nil, err
	}
	s, err := file.Stat()
	if err != nil {
		file.Close() // #nosec G104 -- best-effort close on an error path; the Stat error is returned to the caller
		return nil, err
	}
	if s.IsDir() {
		file.Close() // #nosec G104 -- best-effort close before rejecting a directory; fs.ErrNotExist is returned to the caller
		return nil, fs.ErrNotExist
	}
	return file, nil
}

// securityHeaders is the outermost middleware: it sets the hardening response
// headers on every response — including the 404/405 produced by the fallback
// handler and the static file server — before delegating to next
// (SPEC/WEB.md § Security Headers).
//
// It is also the single authoritative location for the cache policy: every
// data-derived response carries Cache-Control: no-store, while embedded static
// assets under /static/... are excluded and remain cacheable (SPEC/WEB.md
// § Cache Policy). Setting it here — the outermost layer that runs on every
// response, including the fallback handler's data-state-dependent 404/405/500 —
// covers all dynamic pages, the graph data endpoint, and those error responses
// in one place. It is deliberately NOT duplicated in renderHTML/renderJSON, so
// the no-store guarantee has exactly one source of truth and cannot diverge.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		// Embedded static assets are immutable and stay cacheable; every other
		// response is data-derived (computed from the SQLite DB or the GoGraph
		// store, including the data-state-dependent 404/405/500) and must never
		// be re-presented from a stale cache (SPEC/WEB.md § Cache Policy).
		if !strings.HasPrefix(r.URL.Path, "/static/") {
			h.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

// newHandler builds the fully wired HTTP handler for a listener bound as policy
// describes: the route mux behind the request guard, both wrapped by the
// security-header middleware.
//
// The security-header middleware is the outermost layer, so every response —
// a refusal included — carries the hardening headers. The request guard sits
// directly inside it and ahead of the mux, so a request with a host this
// listener does not serve, or one a browser made on behalf of another site, is
// refused before any route is matched, any method examined, or any roadmap,
// database, or socket touched (SPEC/WEB.md § Security and Constraints, rules 13
// to 15).
func newHandler(policy hostPolicy) http.Handler {
	return securityHeaders(guardRequests(policy, buildMux()))
}

// buildMux wires the read-only routes onto an http.ServeMux. Go 1.22+
// method+wildcard patterns register GET and HEAD explicitly for every
// route, so any other method on a matched path falls through to a 405
// (SPEC/WEB.md § Routes and Pages). The {name} path segment is validated
// against the roadmap-name rules inside each handler before it is used to
// build any filesystem path.
func buildMux() *http.ServeMux {
	mux := http.NewServeMux()

	// Static assets served only from the embedded set. http.FileServer over
	// the embedded sub-FS returns 404 for any path not embedded and never
	// maps to a host filesystem path. The noDirFS wrapper additionally turns
	// directory requests into 404s, suppressing browseable directory listings
	// (SPEC/WEB.md § Static Assets).
	staticHandler := http.StripPrefix("/static/", http.FileServer(http.FS(noDirFS{staticSubFS})))
	mux.Handle("GET /static/", staticHandler)
	mux.Handle("HEAD /static/", staticHandler)

	// Index page.
	mux.HandleFunc("GET /{$}", handleIndex)
	mux.HandleFunc("HEAD /{$}", handleIndex)

	// Roadmap dashboard page (landing): the roadmap's key figures, current
	// sprint, charts, and lists (SPEC/WEB.md § Roadmap Dashboard Page).
	mux.HandleFunc("GET /roadmaps/{name}", handleDashboard)
	mux.HandleFunc("HEAD /roadmaps/{name}", handleDashboard)

	// Roadmap sprints page: the roadmap's sprints as three tabs. The literal
	// "sprints" segment routes here, and sprints/{id} to the sprint page, without
	// conflict (SPEC/WEB.md § Roadmap Sprints Page).
	mux.HandleFunc("GET /roadmaps/{name}/sprints", handleSprints)
	mux.HandleFunc("HEAD /roadmaps/{name}/sprints", handleSprints)

	// Roadmap tasks page: the full task table. A distinct, more specific
	// pattern than /roadmaps/{name}; Go 1.22+ ServeMux routes the literal
	// "tasks" segment here and {name} alone to handleDashboard without conflict,
	// exactly as the sprints/{id} and graph patterns already coexist.
	mux.HandleFunc("GET /roadmaps/{name}/tasks", handleTasks)
	mux.HandleFunc("HEAD /roadmaps/{name}/tasks", handleTasks)

	// Roadmap task page: one task's fields, its comments, and its sprint context,
	// rendered on the server. {id} is parsed and validated inside the handler; a
	// non-integer id, or an id that is not a task of the roadmap, is a 404. No
	// route lies below this path: /roadmaps/{name}/tasks/{id}/data and every
	// other longer path match no pattern and fall through to the 404 handler
	// (SPEC/WEB.md § Roadmap Task Page; § Routes and Pages, path-parameter rules
	// 4 and 5).
	mux.HandleFunc("GET /roadmaps/{name}/tasks/{id}", handleTask)
	mux.HandleFunc("HEAD /roadmaps/{name}/tasks/{id}", handleTask)

	// Roadmap audit log page: the full audit log, paginated. A distinct, more
	// specific pattern than /roadmaps/{name}; Go 1.22+ ServeMux routes the
	// literal "audit" segment here and {name} alone to handleDashboard without
	// conflict, exactly as the tasks, sprints/{id}, and graph patterns do. The
	// optional page query parameter is parsed and clamped inside the handler;
	// an out-of-range or garbage page renders 200 (clamped), never 404
	// (SPEC/WEB.md § Roadmap Audit Log Page).
	mux.HandleFunc("GET /roadmaps/{name}/audit", handleAudit)
	mux.HandleFunc("HEAD /roadmaps/{name}/audit", handleAudit)

	// Roadmap sprint page. {id} is parsed and validated inside the handler;
	// a non-integer id, or an id that is not a sprint of the roadmap, is a 404
	// (SPEC/WEB.md § Routes and Pages, path-parameter rule 3).
	mux.HandleFunc("GET /roadmaps/{name}/sprints/{id}", handleSprint)
	mux.HandleFunc("HEAD /roadmaps/{name}/sprints/{id}", handleSprint)

	// Knowledge-graph page and its data endpoint.
	mux.HandleFunc("GET /roadmaps/{name}/graph", handleGraphPage)
	mux.HandleFunc("HEAD /roadmaps/{name}/graph", handleGraphPage)
	mux.HandleFunc("GET /roadmaps/{name}/graph/data", handleGraphData)
	mux.HandleFunc("HEAD /roadmaps/{name}/graph/data", handleGraphData)

	// Catch-all: any request whose method+path did not match a GET/HEAD
	// pattern above. A non-read method on a known path lands here (405); an
	// unknown read path lands here (404). The split is decided by whether the
	// method is GET/HEAD.
	mux.HandleFunc("/", handleFallback)

	return mux
}

// handleFallback answers requests that matched no read route. A GET/HEAD on
// an unknown path is a 404; any other method is a 405. The more specific
// GET/HEAD patterns registered in buildMux take precedence over this
// handler, so a GET to a registered path never reaches here — only a
// non-read method on one of those paths (405) or a read of an unmapped path
// (404) does.
func handleFallback(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		http.NotFound(w, r)
		return
	}
	http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
}

// resolveRoadmap judges the {name} path parameter by the open rule and confirms
// the roadmap exists, WITHOUT touching the filesystem for a refused name. It
// returns the name and true on success. On failure it has already written a 404
// response and returns false: a refused form (the path-traversal guard) and a
// name that matches no roadmap in the listing of ~/.roadmaps/ both map to 404
// (SPEC/WEB.md § Routes and Pages, path-parameter rules 1 and 2;
// SPEC/COMMANDS.md § Existing Roadmap Name Resolution).
//
// The router hands the segment over percent-decoded: the mux matches the
// escaped path segment by segment and PathValue unescapes the matched segment,
// so /roadmaps/Q4%20Planning yields `Q4 Planning`, and %2F, %2E%2E, %00 or %FF
// yield a name holding `/`, the name `..`, NUL, or invalid UTF-8 — each of
// which the open rule refuses here.
func resolveRoadmap(w http.ResponseWriter, r *http.Request) (string, bool) {
	name := r.PathValue("name")

	// Judge BEFORE building any filesystem path. A crafted name (e.g. "..",
	// "a/b") is refused without a filesystem touch.
	if err := utils.ValidateExistingRoadmapName(name); err != nil {
		http.NotFound(w, r)
		return "", false
	}

	exists, err := utils.RoadmapExists(name)
	if err != nil {
		// An I/O error while listing the data directory or stat-ing the
		// roadmap's project.db, or a roadmap home that is a symbolic link, is an
		// internal read error, not a not-found. It is the one case in which a
		// roadmap that cannot be resolved is logged: the 404 branches below are
		// ordinary navigation outcomes and stay silent
		// (SPEC/WEB.md § What Is Not Logged, rule 1).
		failServer(w, r, "roadmap existence check failed", err, slog.String("roadmap", name))
		return "", false
	}
	if !exists {
		http.NotFound(w, r)
		return "", false
	}

	return name, true
}
