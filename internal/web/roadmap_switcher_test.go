package web

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/FlavioCFOliveira/Groadmap/internal/utils"
)

// The roadmap switcher of the top navbar (SPEC/WEB.md § UI Framework, rules 13,
// 14, 19, and 21; Acceptance Criteria 312 to 324).

// switcherRoadmaps are the three roadmaps of Acceptance Criterion 314, in the
// order the roadmap index lists them.
var switcherRoadmaps = []string{"checkout-platform", "groadmap", "payments"}

// switcherSelected is the roadmap whose pages the criteria drive.
const switcherSelected = "payments"

// seedSwitcherRoadmaps builds the fixture of Acceptance Criterion 314: the three
// roadmaps, a directory holding no project.db, and a directory `.archive` holding
// one, whose name the open rule refuses as hidden (SPEC/COMMANDS.md § Existing
// Roadmap Name Resolution). The selected roadmap carries sprint 1,
// task 1, and audit entries, so all eight pages render.
func seedSwitcherRoadmaps(t *testing.T) {
	t.Helper()
	home := shortHome(t)
	t.Setenv("HOME", home)
	for _, name := range switcherRoadmaps {
		seedRoadmap(t, name)
	}
	seedRoadmapWithAudit(t, switcherSelected, 3)

	dataDir := filepath.Join(home, utils.DataDirName)
	if err := os.Mkdir(filepath.Join(dataDir, "archive"), 0o700); err != nil {
		t.Fatalf("creating the archive directory: %v", err)
	}
	hidden := filepath.Join(dataDir, ".archive")
	if err := os.Mkdir(hidden, 0o700); err != nil {
		t.Fatalf("creating the hidden directory: %v", err)
	}
	if err := os.WriteFile(filepath.Join(hidden, utils.DBFileName), nil, 0o600); err != nil {
		t.Fatalf("creating the hidden directory's project.db: %v", err)
	}

	listed, err := utils.ListRoadmaps()
	if err != nil {
		t.Fatalf("listing the fixture's roadmaps: %v", err)
	}
	if !slices.Equal(listed, switcherRoadmaps) {
		t.Fatalf("the roadmap index order is %q, want %q; the fixture does not build criterion 314", listed, switcherRoadmaps)
	}
}

// switcherLink is one <a> item of the switcher's menu, as served.
type switcherLink struct {
	class, href, text string
	current           bool
}

// switcherLinkRE matches one menu item; the template writes each on its own,
// with no attribute beyond class, href, and the optional aria-current.
var switcherLinkRE = regexp.MustCompile(`<a class="([^"]*)" href="([^"]*)"( aria-current="true")?>([^<]*)</a>`)

// innerRegion returns the markup between the first occurrence of start and the
// first occurrence of end after it, both excluded, failing the test when either
// is absent.
func innerRegion(t *testing.T, body, start, end string) string {
	t.Helper()
	at := strings.Index(body, start)
	if at < 0 {
		t.Fatalf("the markup carries no %q", start)
	}
	rest := body[at+len(start):]
	stop := strings.Index(rest, end)
	if stop < 0 {
		t.Fatalf("the markup carries no %q after %q", end, start)
	}
	return rest[:stop]
}

// switcherToggle returns the content of the switcher's toggle button.
func switcherToggle(t *testing.T, path, body string) string {
	t.Helper()
	nav := topNavbarRegion(t, path, body)
	return innerRegion(t, nav, `data-role="roadmap-switcher">`, "</button>")
}

// switcherMenu returns the content of the switcher's dropdown menu.
func switcherMenu(t *testing.T, path, body string) string {
	t.Helper()
	nav := topNavbarRegion(t, path, body)
	return innerRegion(t, nav, `<div class="dropdown-menu dropdown-menu-end dropdown-menu-scrollable">`, "</div>")
}

// switcherLinks parses the menu's <a> items, failing when the menu carries an
// <a> the pattern does not account for, so no item escapes the assertions.
func switcherLinks(t *testing.T, path, menu string) []switcherLink {
	t.Helper()
	matches := switcherLinkRE.FindAllStringSubmatch(menu, -1)
	links := make([]switcherLink, 0, len(matches))
	for _, m := range matches {
		links = append(links, switcherLink{class: m[1], href: m[2], current: m[3] != "", text: m[4]})
	}
	if got := strings.Count(menu, "<a "); got != len(links) {
		t.Fatalf("page %s: the menu carries %d <a> elements but %d parse as items; menu=%q", path, got, len(links), menu)
	}
	return links
}

// switcherPages maps each of the eight pages of Acceptance Criterion 312 to the
// path that follows /roadmaps/{target} in its switch target (SPEC/WEB.md § UI
// Framework, rule 19, Switch target).
func switcherPages() map[string]string {
	base := "/roadmaps/" + switcherSelected
	return map[string]string{
		"/":                    "",
		base:                   "",
		base + "/sprints":      "/sprints",
		base + "/sprints/1":    "/sprints",
		base + "/tasks":        "/tasks",
		base + "/tasks/1":      "/tasks",
		base + "/audit":        "/audit",
		base + "/graph":        "/graph",
		base + "/tasks?q=wire": "/tasks",
	}
}

// TestSwitcherItems_SwitchTargetTable drives the one helper that owns the switch
// target against every row of the table of rule 19, through the chrome Active
// value each page handler passes, and pins the order, the active marking, and
// the absence of a query string or a fragment.
func TestSwitcherItems_SwitchTargetTable(t *testing.T) {
	names := []string{"checkout-platform", "groadmap", "payments"}
	for _, tc := range []struct {
		page, section, selected, suffix string
	}{
		{"roadmap index", "roadmaps", "", ""},
		{"dashboard", "dashboard", "payments", ""},
		{"sprints", "sprints", "payments", "/sprints"},
		{"sprint record (parent list)", "sprints", "payments", "/sprints"},
		{"tasks", "tasks", "payments", "/tasks"},
		{"task record (parent list)", "tasks", "payments", "/tasks"},
		{"audit", "audit", "payments", "/audit"},
		{"graph", "graph", "payments", "/graph"},
	} {
		items := switcherItems(names, tc.selected, tc.section)
		if len(items) != len(names) {
			t.Fatalf("%s: %d items, want %d", tc.page, len(items), len(names))
		}
		for i, item := range items {
			if item.Name != names[i] {
				t.Errorf("%s: item %d is %q, want %q (the roadmap index order)", tc.page, i, item.Name, names[i])
			}
			if want := "/roadmaps/" + names[i] + tc.suffix; item.Href != want {
				t.Errorf("%s: item %q leads to %q, want %q", tc.page, item.Name, item.Href, want)
			}
			if strings.ContainsAny(item.Href, "?#") {
				t.Errorf("%s: item %q carries a query string or a fragment: %q", tc.page, item.Name, item.Href)
			}
			if want := tc.selected != "" && item.Name == tc.selected; item.Active != want {
				t.Errorf("%s: item %q active = %v, want %v", tc.page, item.Name, item.Active, want)
			}
		}
	}
	if items := switcherItems(nil, "", "roadmaps"); len(items) != 0 {
		t.Errorf("no roadmap gives %d items, want 0", len(items))
	}
}

// TestRoadmapSwitcher_Markup pins Acceptance Criterion 313 on all eight pages.
func TestRoadmapSwitcher_Markup(t *testing.T) {
	seedSwitcherRoadmaps(t)
	mux := buildMux()

	for _, path := range allPagePaths(switcherSelected) {
		body := servePage(t, mux, path)
		nav := topNavbarRegion(t, path, body)

		container := strings.TrimSpace(nav[strings.Index(nav, `<div class="container-xl">`)+len(`<div class="container-xl">`):])
		const outer = `<div class="ms-auto min-w-0">`
		if !strings.HasPrefix(container, outer) {
			t.Errorf("page %s: the container-xl's child is not %s; container=%q", path, outer, container)
		}
		// The switcher is the container's last child: after its own closing tag
		// only the container's closing tag remains.
		if !strings.HasSuffix(container, "</div>\n      </div>\n    </div>") {
			t.Errorf("page %s: the switcher is not the container-xl's last child; container=%q", path, container)
		}
		if got := strings.Count(nav, `<div class="dropdown">`); got != 1 {
			t.Errorf("page %s: %d switcher dropdowns, want 1", path, got)
		}
		const button = `<button type="button" class="btn dropdown-toggle mw-100" data-bs-toggle="dropdown" data-role="roadmap-switcher">`
		const menu = `<div class="dropdown-menu dropdown-menu-end dropdown-menu-scrollable">`
		bi, mi := strings.Index(nav, button), strings.Index(nav, menu)
		if bi < 0 || mi < 0 || bi > mi {
			t.Errorf("page %s: the switcher does not hold the toggle button and then the menu; navbar=%q", path, nav)
		}
		if first := strings.TrimSpace(switcherMenu(t, path, body)); !strings.HasPrefix(first, `<span class="dropdown-header">Roadmaps</span>`) {
			t.Errorf("page %s: the menu's first child is not the Roadmaps header; menu=%q", path, first)
		}
		// Bootstrap sets aria-expanded itself, the placement is Tabler's default,
		// and the switcher is a Tabler dropdown, not a navbar-nav item (SPEC/WEB.md
		// § UI Framework, rule 19; Acceptance Criterion 313).
		for _, gone := range []string{
			"dropdown-menu-arrow", "overflow-hidden", "navbar-expand", "aria-expanded",
			"data-bs-offset", "data-bs-reference", "data-bs-display", "navbar-nav", "nav-item", "nav-link",
		} {
			if strings.Contains(nav, gone) {
				t.Errorf("page %s: the top navbar carries %q; navbar=%q", path, gone, nav)
			}
		}
		toggle := switcherToggle(t, path, body)
		if strings.Contains(toggle, "<svg") || regexp.MustCompile(`class="[^"]*\bh[0-9]`).MatchString(toggle) {
			t.Errorf("page %s: the toggle carries a glyph or a type utility; toggle=%q", path, toggle)
		}
		if strings.Contains(nav, "style=") || strings.Contains(nav, "<script") {
			t.Errorf("page %s: the switcher carries a style attribute or a script; navbar=%q", path, nav)
		}
	}
}

// TestRoadmapSwitcher_ListsEveryRoadmapAndMarksTheSelected pins Acceptance
// Criteria 314, 315, and 316: every page lists the three roadmaps in the index
// order and names neither skipped directory; a roadmap-scoped page marks its
// own roadmap alone, and the index marks none.
func TestRoadmapSwitcher_ListsEveryRoadmapAndMarksTheSelected(t *testing.T) {
	seedSwitcherRoadmaps(t)
	mux := buildMux()

	for _, path := range allPagePaths(switcherSelected) {
		body := servePage(t, mux, path)
		menu := switcherMenu(t, path, body)
		links := switcherLinks(t, path, menu)

		var texts []string
		for _, l := range links {
			texts = append(texts, l.text)
			want := "dropdown-item text-wrap text-break"
			if path != "/" && l.text == switcherSelected {
				want += " active"
			}
			if l.class != want {
				t.Errorf("page %s: item %q has class %q, want %q", path, l.text, l.class, want)
			}
			if wantCurrent := path != "/" && l.text == switcherSelected; l.current != wantCurrent {
				t.Errorf("page %s: item %q aria-current=\"true\" is %v, want %v", path, l.text, l.current, wantCurrent)
			}
		}
		if !slices.Equal(texts, switcherRoadmaps) {
			t.Errorf("page %s: the menu lists %q, want %q", path, texts, switcherRoadmaps)
		}
		for _, skipped := range []string{"archive"} { // ".archive" contains "archive"
			if strings.Contains(menu, skipped) {
				t.Errorf("page %s: the menu names the skipped directory %q", path, skipped)
			}
		}
		if path == "/" && strings.Contains(menu, "aria-current") {
			t.Errorf("the roadmap index page's menu carries an aria-current attribute; menu=%q", menu)
		}
	}
}

// TestRoadmapSwitcher_SwitchTargets pins Acceptance Criteria 317 to 320 on the
// served pages: each item's href is the table's target for its own roadmap, a
// record page leads to the parent list, the index leads to the dashboard, and no
// href carries the request's query string, a fragment, or a record identifier.
func TestRoadmapSwitcher_SwitchTargets(t *testing.T) {
	seedSwitcherRoadmaps(t)
	mux := buildMux()

	pages := switcherPages()
	base := "/roadmaps/" + switcherSelected
	pages[base+"/tasks?q=signing&status=DOING&type=BUG&page=2&size=50"] = "/tasks"
	pages[base+"/audit?page=3"] = "/audit"
	for path, suffix := range pages {
		body := servePage(t, mux, path)
		links := switcherLinks(t, path, switcherMenu(t, path, body))
		if len(links) != len(switcherRoadmaps) {
			t.Fatalf("page %s: %d items, want %d", path, len(links), len(switcherRoadmaps))
		}
		for _, l := range links {
			if want := "/roadmaps/" + l.text + suffix; l.href != want {
				t.Errorf("page %s: item %q leads to %q, want %q", path, l.text, l.href, want)
			}
			if strings.ContainsAny(l.href, "?#") || strings.Contains(l.href, "/sprints/1") || strings.Contains(l.href, "/tasks/1") {
				t.Errorf("page %s: item %q carries a query, a fragment, or a record id: %q", path, l.text, l.href)
			}
		}
	}
}

// TestRoadmapSwitcher_NoRoadmaps pins Acceptance Criterion 321.
func TestRoadmapSwitcher_NoRoadmaps(t *testing.T) {
	t.Setenv("HOME", shortHome(t))
	mux := buildMux()

	body := servePage(t, mux, "/")
	toggle := strings.TrimSpace(switcherToggle(t, "/", body))
	if want := `<span class="text-truncate" data-role="active-roadmap">Select roadmap</span>`; toggle != want {
		t.Errorf("the toggle holds %q, want %q", toggle, want)
	}
	menu := strings.Join(strings.Fields(switcherMenu(t, "/", body)), " ")
	if want := `<span class="dropdown-header">Roadmaps</span> <span class="dropdown-item disabled">No roadmaps</span>`; menu != want {
		t.Errorf("the empty menu is %q, want %q", menu, want)
	}
}

// TestRoadmapSwitcher_ListReadOnEveryPageLoad pins the first half of Acceptance
// Criterion 322: a roadmap created or removed while the server runs appears in,
// or disappears from, the next page's switcher.
func TestRoadmapSwitcher_ListReadOnEveryPageLoad(t *testing.T) {
	seedSwitcherRoadmaps(t)
	mux := buildMux()
	path := "/roadmaps/" + switcherSelected + "/tasks"

	names := func() []string {
		links := switcherLinks(t, path, switcherMenu(t, path, servePage(t, mux, path)))
		texts := make([]string, 0, len(links))
		for _, l := range links {
			texts = append(texts, l.text)
		}
		return texts
	}
	if got := names(); slices.Contains(got, "billing") {
		t.Fatalf("billing is listed before it exists: %q", got)
	}
	seedRoadmap(t, "billing")
	if got, want := names(), []string{"billing", "checkout-platform", "groadmap", "payments"}; !slices.Equal(got, want) {
		t.Errorf("after creating billing the switcher lists %q, want %q", got, want)
	}
	home, err := utils.GetRoadmapDir("billing")
	if err != nil {
		t.Fatalf("resolving billing's home: %v", err)
	}
	if err := os.RemoveAll(home); err != nil {
		t.Fatalf("removing billing: %v", err)
	}
	if got := names(); !slices.Equal(got, switcherRoadmaps) {
		t.Errorf("after removing billing the switcher lists %q, want %q", got, switcherRoadmaps)
	}
}

// TestRoadmapSwitcher_ListReadFailureIsAServerError pins the second half of
// Acceptance Criterion 322 on the seven roadmap-scoped pages: a roadmap list
// that cannot be read is answered HTTP 500 with the opaque body and exactly one
// ERROR record, and the page is not rendered. The read is made to fail through
// listRoadmaps, because the roadmap's existence check must still succeed; the
// roadmap index's own failure is TestHandleIndex_ListError's.
func TestRoadmapSwitcher_ListReadFailureIsAServerError(t *testing.T) {
	seedSwitcherRoadmaps(t)
	mux := buildMux()
	saved := listRoadmaps
	t.Cleanup(func() { listRoadmaps = saved })
	listRoadmaps = func() ([]string, error) {
		return nil, errors.New("reading data directory: permission denied")
	}

	for _, path := range append(allPagePaths(switcherSelected)[1:], "/") {
		buf := captureLog(t)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusInternalServerError {
			t.Errorf("GET %s: status = %d, want 500", path, rec.Code)
		}
		if got := rec.Body.String(); got != "internal server error\n" {
			t.Errorf("GET %s: body = %q, want the opaque internal server error body", path, got)
		}
		record := oneRecord(t, buf)
		mustContainAll(t, record, "level=ERROR", "status=500", "permission denied")
		if rec.Header().Get("Set-Cookie") != "" {
			t.Errorf("GET %s: the 500 sets a cookie", path)
		}
	}
}

// TestRoadmapSwitcher_SidebarListsNoRoadmaps pins Acceptance Criterion 312: no
// page's sidebar lists the roadmaps or links to / other than through its brand,
// and a roadmap-scoped page's list opens with the section label followed by the
// five views.
func TestRoadmapSwitcher_SidebarListsNoRoadmaps(t *testing.T) {
	seedSwitcherRoadmaps(t)
	mux := buildMux()

	for _, path := range allPagePaths(switcherSelected) {
		aside := regionBetween(t, servePage(t, mux, path), "<aside", "</aside>")
		if got := strings.Count(aside, `href="/"`); got != 1 {
			t.Errorf("page %s: the sidebar carries %d links to /, want the brand's alone", path, got)
		}
		if strings.Contains(aside, ">Roadmaps<") {
			t.Errorf("page %s: the sidebar carries a Roadmaps entry", path)
		}
		if path == "/" {
			continue
		}
		list := strings.TrimSpace(innerRegion(t, aside, `<ul class="navbar-nav pt-lg-3">`, "</ul>"))
		if label := `<li class="nav-section-title">` + switcherSelected + `</li>`; !strings.HasPrefix(list, label) {
			t.Errorf("page %s: the sidebar list does not open with %s; list=%q", path, label, list)
		}
		if got := strings.Count(list, `<li class="nav-item`); got != 5 {
			t.Errorf("page %s: %d sidebar nav-items, want 5", path, got)
		}
		assertOrdered(t, path+" sidebar views", list, []string{">Dashboard<", ">Sprints<", ">Tasks<", ">Audit<", ">Graph<"})
	}
}

// TestRoadmapSwitcher_IndexSidebarHoldsTheBrandAlone pins Acceptance Criterion
// 324: the roadmap index page's sidebar holds the brand and nothing else, while
// every roadmap-scoped page keeps the single toggler and the labelled collapse.
func TestRoadmapSwitcher_IndexSidebarHoldsTheBrandAlone(t *testing.T) {
	seedSwitcherRoadmaps(t)
	mux := buildMux()

	aside := regionBetween(t, servePage(t, mux, "/"), "<aside", "</aside>")
	if got := strings.Count(aside, `class="navbar-brand`); got != 1 {
		t.Errorf("the index sidebar carries %d navbar-brand elements, want 1", got)
	}
	if !strings.Contains(aside, `<a href="/" class="text-decoration-none d-flex align-items-center">`) {
		t.Errorf("the index sidebar's brand does not link to /; aside=%q", aside)
	}
	for _, gone := range []string{"navbar-toggler", `id="sidebar-menu"`, "navbar-collapse", "<nav", `<ul class="navbar-nav`, "<button"} {
		if strings.Contains(aside, gone) {
			t.Errorf("the index sidebar carries %q; it holds the brand alone; aside=%q", gone, aside)
		}
	}

	for _, path := range allPagePaths(switcherSelected)[1:] {
		body := servePage(t, mux, path)
		aside := regionBetween(t, body, "<aside", "</aside>")
		if got := strings.Count(body, `data-bs-target="#sidebar-menu"`); got != 1 || !strings.Contains(aside, `data-bs-target="#sidebar-menu"`) {
			t.Errorf("page %s: %d togglers target #sidebar-menu, want exactly one inside the <aside>", path, got)
		}
		if !strings.Contains(aside, `<nav class="collapse navbar-collapse" id="sidebar-menu" aria-label="Sidebar">`) {
			t.Errorf("page %s: the sidebar lost its labelled collapse", path)
		}
	}
}
