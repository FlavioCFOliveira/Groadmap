package web

import (
	"bytes"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/FlavioCFOliveira/Groadmap/internal/db"
	"github.com/FlavioCFOliveira/Groadmap/internal/utils"
)

// The gates of SPEC/WEB.md Acceptance Criteria 325 to 330: the web interface
// selects and enumerates roadmaps by the open rule (SPEC/COMMANDS.md § Existing
// Roadmap Name Resolution), judges the percent-decoded {name} segment, and
// writes every roadmap name into a URL percent-encoded as one path segment
// (SPEC/WEB.md § Routes and Pages, path-parameter rules 1, 2 and 6).

// plantWebRoadmap seeds a complete roadmap under a creation-valid name and
// renames its home directory to name, which is how a roadmap directory made
// outside the CLI appears to the server. It returns the data directory.
func plantWebRoadmap(t *testing.T, name string) string {
	t.Helper()
	const source = "planted-web-source"
	seedRoadmap(t, source)
	dataDir, err := utils.GetDataDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(dataDir, source), filepath.Join(dataDir, name)); err != nil {
		t.Fatalf("renaming the roadmap home to %q: %v", name, err)
	}
	return dataDir
}

// treeSnapshot returns every path under root, relative to it, with its size, so
// a test can prove a request created, removed, or grew nothing — no SQLite
// sidecar included.
func treeSnapshot(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	err := filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		if info.IsDir() {
			out = append(out, rel+"/")
		} else {
			out = append(out, rel+" "+strconv.FormatInt(info.Size(), 10))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// get serves one GET through the production handler chain.
func get(t *testing.T, h http.Handler, target string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

// hrefRE matches every href attribute value of a page.
var hrefRE = regexp.MustCompile(`href="([^"]*)"`)

// TestCriterion325_ACreationRefusedNameIsServed: kgA634 is listed, switched to,
// and served on every roadmap page, and no directory is renamed.
func TestCriterion325_ACreationRefusedNameIsServed(t *testing.T) {
	t.Setenv("HOME", shortHome(t))
	seedRoadmapWithAudit(t, "payments", 3)
	dataDir := plantWebRoadmap(t, "kgA634")
	h := handler()

	index := get(t, h, "/")
	if index.Code != http.StatusOK || !strings.Contains(index.Body.String(), `href="/roadmaps/kgA634"`) {
		t.Fatalf("GET / = %d and carries no link to /roadmaps/kgA634", index.Code)
	}
	for _, page := range []string{"/", "/roadmaps/payments", "/roadmaps/payments/sprints", "/roadmaps/payments/tasks", "/roadmaps/payments/audit", "/roadmaps/payments/graph"} {
		rec := get(t, h, page)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d, want 200", page, rec.Code)
		}
		var texts []string
		for _, l := range switcherLinks(t, page, switcherMenu(t, page, rec.Body.String())) {
			texts = append(texts, l.text)
		}
		if !slices.Contains(texts, "kgA634") {
			t.Errorf("the switcher of %s lists %q, without kgA634", page, texts)
		}
	}
	for _, page := range []string{"/roadmaps/kgA634", "/roadmaps/kgA634/sprints", "/roadmaps/kgA634/tasks", "/roadmaps/kgA634/audit"} {
		rec := get(t, h, page)
		if rec.Code != http.StatusOK {
			t.Errorf("GET %s = %d, want 200", page, rec.Code)
			continue
		}
		toggle := switcherToggle(t, page, rec.Body.String())
		if !strings.Contains(toggle, `Current roadmap: </span><span class="text-truncate" data-role="active-roadmap">kgA634</span>`) {
			t.Errorf("GET %s: the switcher's button does not read Current roadmap: kgA634; toggle=%q", page, toggle)
		}
	}
	if rec := get(t, h, "/roadmaps/kgA634/tasks"); !strings.Contains(rec.Body.String(), "Wire read-only web server to SQLite") {
		t.Errorf("GET /roadmaps/kgA634/tasks does not render the roadmap's task")
	}
	if rec := get(t, h, "/roadmaps/kgA634/graph/data"); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("GET /roadmaps/kgA634/graph/data = %d, want 503 with no graph server", rec.Code)
	}
	if names := dataDirEntries(t, dataDir); !slices.Equal(names, []string{"kgA634", "payments"}) {
		t.Errorf("the data directory holds %q; a directory was renamed or created", names)
	}
}

// dataDirEntries returns the names the data directory holds.
func dataDirEntries(t *testing.T, dataDir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name()
	}
	return names
}

// TestCriterion326_LetterCaseIsSignificant: kga634 and KGA634 are not found,
// open no database, and write no log record.
func TestCriterion326_LetterCaseIsSignificant(t *testing.T) {
	t.Setenv("HOME", shortHome(t))
	dataDir := plantWebRoadmap(t, "kgA634")
	before := treeSnapshot(t, dataDir)
	h := handler()
	unknown := get(t, h, "/roadmaps/no-such-roadmap")

	for _, target := range []string{"/roadmaps/kga634", "/roadmaps/KGA634/tasks"} {
		buf := captureLog(t)
		rec := get(t, h, target)
		if rec.Code != http.StatusNotFound || rec.Body.String() != unknown.Body.String() {
			t.Errorf("GET %s = %d %q, want 404 with the unknown-roadmap body", target, rec.Code, rec.Body.String())
		}
		if lines := logLines(buf); len(lines) != 0 {
			t.Errorf("GET %s wrote %d log record(s), want none", target, len(lines))
		}
	}
	if after := treeSnapshot(t, dataDir); !slices.Equal(after, before) {
		t.Errorf("a not-found request changed the data directory:\nbefore %q\n after %q", before, after)
	}
}

// TestCriterion327_ADirectoryWithoutProjectDBIsNotARoadmap.
func TestCriterion327_ADirectoryWithoutProjectDBIsNotARoadmap(t *testing.T) {
	t.Setenv("HOME", shortHome(t))
	dataDir := plantWebRoadmap(t, "payments")
	if err := os.Mkdir(filepath.Join(dataDir, "drafts"), 0o700); err != nil {
		t.Fatal(err)
	}
	h := handler()
	for _, page := range []string{"/", "/roadmaps/payments"} {
		rec := get(t, h, page)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d, want 200", page, rec.Code)
		}
		if strings.Contains(rec.Body.String(), "drafts") {
			t.Errorf("GET %s names drafts, which holds no project.db", page)
		}
	}
	if rec := get(t, h, "/roadmaps/drafts"); rec.Code != http.StatusNotFound {
		t.Errorf("GET /roadmaps/drafts = %d, want 404", rec.Code)
	}
}

// TestCriterion328_NamesArePercentEncodedInEveryLink.
func TestCriterion328_NamesArePercentEncodedInEveryLink(t *testing.T) {
	t.Setenv("HOME", shortHome(t))
	plantWebRoadmap(t, "Q4 Planning")
	plantWebRoadmap(t, "notes%2026")
	h := handler()

	index := get(t, h, "/")
	if index.Code != http.StatusOK {
		t.Fatalf("GET / = %d", index.Code)
	}
	body := index.Body.String()
	for _, want := range []string{
		`href="/roadmaps/Q4%20Planning"`, `href="/roadmaps/notes%252026"`,
		`href="/roadmaps/Q4%20Planning/graph"`, `href="/roadmaps/notes%252026/graph"`,
		`>Q4 Planning</h3>`, `>notes%2026</h3>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("GET / carries no %s", want)
		}
	}
	links := switcherLinks(t, "/", switcherMenu(t, "/", body))
	got := make([]string, 0, len(links))
	for _, l := range links {
		got = append(got, l.text+" -> "+l.href)
	}
	if want := []string{"Q4 Planning -> /roadmaps/Q4%20Planning", "notes%2026 -> /roadmaps/notes%252026"}; !slices.Equal(got, want) {
		t.Errorf("the switcher on / holds %q, want %q", got, want)
	}

	tasks := get(t, h, "/roadmaps/Q4%20Planning/tasks")
	if tasks.Code != http.StatusOK {
		t.Fatalf("GET /roadmaps/Q4%%20Planning/tasks = %d, want 200", tasks.Code)
	}
	page := tasks.Body.String()
	// The hostname segment follows when the machine has a name; the test
	// process may have none, in which case the title ends after Tasks.
	if !regexp.MustCompile(`<title>Q4 Planning - Tasks( - [^<]+)?</title>`).MatchString(page) {
		t.Errorf("the document title does not begin %q", "Q4 Planning - Tasks")
	}
	for _, view := range []string{"", "/sprints", "/tasks", "/audit", "/graph"} {
		if !strings.Contains(page, `class="nav-link" href="/roadmaps/Q4%20Planning`+view+`"`) {
			t.Errorf("the sidebar carries no link to /roadmaps/Q4%%20Planning%s", view)
		}
	}
	for _, l := range switcherLinks(t, "/roadmaps/Q4%20Planning/tasks", switcherMenu(t, "/roadmaps/Q4%20Planning/tasks", page)) {
		if l.text == "Q4 Planning" && l.href != "/roadmaps/Q4%20Planning/tasks" {
			t.Errorf("the switcher item for Q4 Planning leads to %q", l.href)
		}
	}
	for _, m := range hrefRE.FindAllStringSubmatch(page, -1) {
		if strings.Contains(m[1], " ") {
			t.Errorf("an href holds a literal space: %q", m[1])
		}
	}
	// The task link of the list and the graph data URL of the graph page.
	if !strings.Contains(page, `href="/roadmaps/Q4%20Planning/tasks/1"`) {
		t.Errorf("the task list carries no percent-encoded link to task 1")
	}
	graph := get(t, h, "/roadmaps/Q4%20Planning/graph")
	if !strings.Contains(graph.Body.String(), `data-graph-url="/roadmaps/Q4%20Planning/graph/data"`) {
		t.Errorf("the graph page does not give its script the percent-encoded data URL")
	}

	if rec := get(t, h, "/roadmaps/notes%252026"); rec.Code != http.StatusOK {
		t.Errorf("GET /roadmaps/notes%%252026 = %d, want 200", rec.Code)
	}
	if rec := get(t, h, "/roadmaps/notes%2026"); rec.Code != http.StatusNotFound {
		t.Errorf("GET /roadmaps/notes%%2026 = %d, want 404 (the router decodes it to %q)", rec.Code, "notes 26")
	}
}

// TestRoadmapPathSegment pins path-parameter rule 6 on the encoder itself and its
// round trip through the router's decoding.
func TestRoadmapPathSegment(t *testing.T) {
	for name, want := range map[string]string{
		"kgA634":        "kgA634",
		"Q4 Planning":   "Q4%20Planning",
		"notes%2026":    "notes%252026",
		"plan?v=2#top":  "plan%3Fv=2%23top",
		"Planeamento ç": "Planeamento%20%C3%A7",
		"a-b.c_d~e":     "a-b.c_d~e",
	} {
		if got := roadmapPathSegment(name); got != want {
			t.Errorf("roadmapPathSegment(%q) = %q, want %q", name, got, want)
		}
		items := switcherItems([]string{name}, "", "tasks")
		if items[0].Href != "/roadmaps/"+want+"/tasks" {
			t.Errorf("switcherItems(%q) leads to %q", name, items[0].Href)
		}
		if got := taskListPath(name); got != "/roadmaps/"+want+"/tasks" {
			t.Errorf("taskListPath(%q) = %q", name, got)
		}
	}
}

// TestCriterion329_EachRefusedFormIsNotFoundAndTouchesNothing.
func TestCriterion329_EachRefusedFormIsNotFoundAndTouchesNothing(t *testing.T) {
	home := shortHome(t)
	t.Setenv("HOME", home)
	plantWebRoadmap(t, "payments")
	plantWebRoadmap(t, ".archive")
	before := treeSnapshot(t, home)
	h := handler()
	unknown := get(t, h, "/roadmaps/no-such-roadmap")

	for _, target := range []string{
		"/roadmaps/.archive", "/roadmaps/%2E%2E/tasks", "/roadmaps/a%2Fb", "/roadmaps/a%5Cb",
		"/roadmaps/a%00b", "/roadmaps/a%07b", "/roadmaps/a%7Fb", "/roadmaps/a%FFb",
		"/roadmaps/.archive/tasks", "/roadmaps/%2Earchive/graph/data",
	} {
		buf := captureLog(t)
		rec := get(t, h, target)
		if rec.Code != http.StatusNotFound || rec.Body.String() != unknown.Body.String() {
			t.Errorf("GET %s = %d %q, want 404 with the unknown-roadmap body", target, rec.Code, rec.Body.String())
		}
		if lines := logLines(buf); len(lines) != 0 {
			t.Errorf("GET %s wrote %d log record(s), want none", target, len(lines))
		}
	}
	for _, page := range []string{"/", "/roadmaps/payments"} {
		if rec := get(t, h, page); rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), ".archive") {
			t.Errorf("GET %s = %d and names .archive", page, rec.Code)
		}
	}
	if after := treeSnapshot(t, home); !slices.Equal(after, before) {
		t.Errorf("a refused request changed the home directory:\nbefore %q\n after %q", before, after)
	}
}

// TestCriterion330_StartupMigrationFollowsTheOpenRule.
func TestCriterion330_StartupMigrationFollowsTheOpenRule(t *testing.T) {
	t.Setenv("HOME", shortHome(t))
	buildStaleSchemaDB(t, "kgA634")
	buildStaleSchemaDB(t, "Q4 Planning")
	buildStaleSchemaDB(t, "archive-source")
	dataDir, err := utils.GetDataDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(dataDir, "archive-source"), filepath.Join(dataDir, ".archive")); err != nil {
		t.Fatal(err)
	}
	hiddenDB := filepath.Join(dataDir, ".archive", utils.DBFileName)
	hiddenBefore, err := os.ReadFile(filepath.Clean(hiddenDB))
	if err != nil {
		t.Fatal(err)
	}
	hiddenTree := treeSnapshot(t, filepath.Join(dataDir, ".archive"))

	migrateRoadmapsAtStartup()

	for _, name := range []string{"kgA634", "Q4 Planning"} {
		if got := rawSchemaVersion(t, filepath.Join(dataDir, name, utils.DBFileName)); got != db.SchemaVersion {
			t.Errorf("%s: schema_version = %q after the startup migration, want %q", name, got, db.SchemaVersion)
		}
	}
	hiddenAfter, err := os.ReadFile(filepath.Clean(hiddenDB))
	if err != nil || !bytes.Equal(hiddenAfter, hiddenBefore) {
		t.Errorf("the database of .archive was changed (%v)", err)
	}
	if after := treeSnapshot(t, filepath.Join(dataDir, ".archive")); !slices.Equal(after, hiddenTree) {
		t.Errorf(".archive was opened: before %q, after %q", hiddenTree, after)
	}
}

// rawSchemaVersion reads the schema_version a database file records, without
// going through the db package.
func rawSchemaVersion(t *testing.T, path string) string {
	t.Helper()
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close() //nolint:errcheck // test cleanup
	var v string
	if err := raw.QueryRow("SELECT value FROM _metadata WHERE key = 'schema_version'").Scan(&v); err != nil {
		t.Fatalf("reading schema_version of %s: %v", path, err)
	}
	return v
}
