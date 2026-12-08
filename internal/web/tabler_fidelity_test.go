package web

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

// TestTablerFidelity_PageHeaderGutter is the regression guard for SPEC/WEB.md
// § UI Framework rule 11 and Acceptance Criterion 63: every page-header row
// uses Tabler's `row g-2 align-items-center` gutter and alignment classes, as
// the Tabler page-header example does. The pre-rule markup used the gutter-less
// `row align-items-center`; this test fails if any page regresses to it.
//
// The test renders every page route that carries a page-header row — the
// roadmap index, the roadmap sprints landing page, the roadmap tasks page, a
// roadmap sprint detail page, the roadmap audit log page, and the
// knowledge-graph page — and asserts the rendered HTML contains the gutter
// class on the page-header row and that the page header no longer contains the
// gutter-less variant. The absence is checked in the page header alone: the
// dashboard's KPI cards carry `row align-items-center` by specification, the
// row-and-column layout of Tabler's stat cards (SPEC/WEB.md § Roadmap Dashboard
// Page, Block 1).
func TestTablerFidelity_PageHeaderGutter(t *testing.T) {
	t.Setenv("HOME", shortHome(t))
	// seedRoadmap creates sprint 1 (for the /sprints/1 detail page);
	// seedRoadmapWithAudit adds audit entries to the same roadmap (for /audit).
	name := seedRoadmap(t, "platform-core")
	seedRoadmapWithAudit(t, name, 3)
	mux := buildMux()

	paths := []string{
		"/",
		"/roadmaps/" + name,
		"/roadmaps/" + name + "/sprints",
		"/roadmaps/" + name + "/tasks",
		"/roadmaps/" + name + "/sprints/1",
		"/roadmaps/" + name + "/tasks/1",
		"/roadmaps/" + name + "/audit",
		"/roadmaps/" + name + "/graph",
	}
	for _, path := range paths {
		body := servePage(t, mux, path)
		if !strings.Contains(body, `<div class="row g-2 align-items-center">`) {
			t.Errorf("page %s: missing Tabler page-header gutter row "+
				`<div class="row g-2 align-items-center">`, path)
		}
		header := regionBetween(t, body, `<div class="page-header d-print-none">`, `<div class="page-body">`)
		if strings.Contains(header, `<div class="row align-items-center">`) {
			t.Errorf("page %s: page-header row regressed to the gutter-less "+
				`<div class="row align-items-center">`, path)
		}
	}
}

// TestTablerFidelity_SidebarBrandHeading is the regression guard for
// SPEC/WEB.md § UI Framework rule 11 and Acceptance Criterion 63: the sidebar
// brand uses the Tabler `<h1 class="navbar-brand navbar-brand-autodark">`
// element, as the Tabler vertical-navbar example does. The pre-rule markup
// wrapped the brand in a `<div class="navbar-brand navbar-brand-autodark">`;
// this test fails if it regresses to a non-h1 wrapper.
//
// The shared admin-shell layout renders the sidebar on every page, so asserting
// the property on any rendered page covers the brand markup. The brand link,
// favicon image, and "Groadmap" text must remain present and unchanged.
func TestTablerFidelity_SidebarBrandHeading(t *testing.T) {
	t.Setenv("HOME", shortHome(t))
	name := seedRoadmap(t, "platform-core")
	mux := buildMux()

	for _, path := range pagePaths(name) {
		body := servePage(t, mux, path)
		if !strings.Contains(body, `<h1 class="navbar-brand navbar-brand-autodark">`) {
			t.Errorf("page %s: sidebar brand is not the Tabler "+
				`<h1 class="navbar-brand navbar-brand-autodark"> element`, path)
		}
		if strings.Contains(body, `<div class="navbar-brand navbar-brand-autodark">`) {
			t.Errorf("page %s: sidebar brand regressed to a "+
				`<div class="navbar-brand navbar-brand-autodark"> wrapper`, path)
		}
		// The brand content must survive the element change unchanged.
		if !strings.Contains(body, `<span class="fw-bold">Groadmap</span>`) {
			t.Errorf("page %s: sidebar brand lost its \"Groadmap\" text", path)
		}
	}
}

// TestShell_CarriesNoFooterAnywhere is the regression guard that replaces the
// one which asserted the footer's presence and structure. That footer — a full
// band whose entire content was the sentence "Read-only. The rmp CLI remains the
// sole write path." — was removed from every template, so its old guard has no
// subject left. Weakening it into something that still passes would have left
// apparent coverage over nothing; the guard is therefore inverted, and now fails
// if a footer or the notice comes back.
//
// The sweep is over EVERY page route, the knowledge-graph page included: that
// page never carried a footer, and the inverse guard is what keeps the shell
// uniform in both directions.
//
// Both sides are checked. The served pages are checked because that is what a
// user receives, and the embedded template sources are checked because a footer
// added to a template that some future route stops rendering would otherwise slip
// past a behavioural sweep alone.
func TestShell_CarriesNoFooterAnywhere(t *testing.T) {
	t.Setenv("HOME", shortHome(t))
	// seedRoadmap creates sprint 1 (for the /sprints/1 detail page);
	// seedRoadmapWithAudit adds audit entries to the same roadmap (for /audit).
	name := seedRoadmap(t, "platform-core")
	seedRoadmapWithAudit(t, name, 3)
	mux := buildMux()

	const notice = "Read-only. The rmp CLI remains the sole write path."

	for _, path := range allPagePaths(name) {
		body := servePage(t, mux, path)

		// Falsifiability control: a body that came back empty would satisfy every
		// absence below without proving anything. Every page renders the shell.
		if !strings.Contains(body, `<div class="page">`) {
			t.Fatalf("page %s: no admin shell in the response, so the assertions below "+
				"would be vacuous", path)
		}

		// The element, not merely its text: removing the sentence and leaving the
		// band would leave an empty strip at the foot of the page.
		if strings.Contains(body, "<footer") {
			t.Errorf("page %s: renders a <footer> element; the read-only footer was removed "+
				"from every page", path)
		}
		if strings.Contains(body, "</footer>") {
			t.Errorf("page %s: renders a closing </footer> tag", path)
		}
		if strings.Contains(body, notice) {
			t.Errorf("page %s: renders the read-only notice %q, which was removed with the "+
				"footer that carried it", path, notice)
		}
		// The Tabler footer classes go with it: a footer rebuilt under a different
		// element would still be the band that was removed.
		for _, class := range []string{"footer-transparent", `class="footer`} {
			if strings.Contains(body, class) {
				t.Errorf("page %s: renders %q, so the page footer is back under another element",
					path, class)
			}
		}
	}

	// The same, at the source: no template carries a footer element or the notice.
	// card-footer and modal-footer are different components — a Tabler card's own
	// footer and the modal's button row — so the check is for the ELEMENT.
	templates, err := fs.Glob(templatesFS, "templates/*.html")
	if err != nil {
		t.Fatalf("listing the embedded templates: %v", err)
	}
	if len(templates) == 0 {
		t.Fatal("no embedded template found; the source sweep would be vacuous")
	}
	for _, name := range templates {
		content, err := templatesFS.ReadFile(name)
		if err != nil {
			t.Fatalf("reading the embedded template %s: %v", name, err)
		}
		source := string(content)
		if strings.Contains(source, "<footer") || strings.Contains(source, "</footer>") {
			t.Errorf("template %s carries a footer element", name)
		}
		if strings.Contains(source, notice) {
			t.Errorf("template %s carries the read-only notice %q", name, notice)
		}
	}
}

// The tests below are the regression guards for the admin-shell fidelity rules
// in SPEC/WEB.md § UI Framework. Each one is checked against the Tabler sources
// of the vendored release — the version banner in
// static/vendor/tabler/tabler.min.css reads 1.8.0, and the sources cited are
// those of the @tabler/core@1.8.0 tag of the Tabler repository — and each
// asserts both the shape Tabler uses and the absence of the shape it replaced,
// so a divergence cannot come back unnoticed.

// allPagePaths is every route that renders the admin shell: the four of
// pagePaths plus the sprints page, the sprint detail page, the task page, and the
// audit log page. The shell rules hold on all eight, so the fidelity guards below sweep the
// complete set rather than the subset pagePaths covers. The caller must have
// seeded the roadmap with both seedRoadmap (which creates task 1 and sprint 1)
// and seedRoadmapWithAudit.
func allPagePaths(name string) []string {
	return []string{
		"/",
		"/roadmaps/" + name,
		"/roadmaps/" + name + "/sprints",
		"/roadmaps/" + name + "/tasks",
		"/roadmaps/" + name + "/sprints/1",
		"/roadmaps/" + name + "/tasks/1",
		"/roadmaps/" + name + "/audit",
		"/roadmaps/" + name + "/graph",
	}
}

// topNavbarRegion returns the markup between the top navbar's opening <header>
// and its closing </header>, failing the test when the region is absent.
//
// Every assertion about what the navbar carries is made on this region rather
// than on the whole document. A document-wide check would be wrong in both
// directions: the roadmap index page legitimately writes "Read-only view of the
// roadmaps under ~/.roadmaps/" in its page header, and the roadmap name appears
// in the sidebar and the page header of every roadmap-scoped page, so neither
// its presence nor the absence of the word would prove anything about the
// navbar.
func topNavbarRegion(t *testing.T, path, body string) string {
	t.Helper()

	const open = `<header class="navbar d-print-none">`
	start := strings.Index(body, open)
	if start < 0 {
		t.Fatalf("page %s: no top navbar in the response, so any assertion on it would be vacuous", path)
	}
	rest := body[start+len(open):]
	end := strings.Index(rest, "</header>")
	if end < 0 {
		t.Fatalf("page %s: the top navbar is never closed", path)
	}
	return rest[:end]
}

// TestShell_TopNavbarNamesTheSelectedRoadmap is the regression guard for
// SPEC/WEB.md § UI Framework rule 19 and Acceptance Criterion 108: the top
// navbar's roadmap switcher names the roadmap the current page belongs to, at
// the vendored btn size and with no glyph, and no navbar carries a badge, label, or
// icon declaring the interface read-only.
//
// Two roadmaps are seeded, so the assertion proves the toggle names the roadmap
// the page BELONGS TO rather than any fixed string that happens to match the
// only roadmap in the fixture. The menu lists both roadmaps on every page, so
// the toggle is checked on its own, not the whole navbar.
func TestShell_TopNavbarNamesTheSelectedRoadmap(t *testing.T) {
	t.Setenv("HOME", shortHome(t))
	// seedRoadmap creates sprint 1 (for the /sprints/1 detail page);
	// seedRoadmapWithAudit adds audit entries to the same roadmap (for /audit).
	platform := seedRoadmap(t, "platform-core")
	seedRoadmapWithAudit(t, platform, 3)
	billing := seedRoadmap(t, "billing-migration")
	seedRoadmapWithAudit(t, billing, 2)
	mux := buildMux()

	for _, rdm := range []struct{ name, other string }{
		{platform, billing},
		{billing, platform},
	} {
		// allPagePaths[0] is "/", the roadmap index; it belongs to no roadmap
		// and is asserted separately below.
		for _, path := range allPagePaths(rdm.name)[1:] {
			toggle := switcherToggle(t, path, servePage(t, mux, path))

			named := `<span class="visually-hidden">Current roadmap: </span><span class="text-truncate" data-role="active-roadmap">` + rdm.name + `</span>`
			if strings.TrimSpace(toggle) != named {
				t.Errorf("page %s: the switcher toggle holds %q, want exactly %q", path, strings.TrimSpace(toggle), named)
			}
			if strings.Contains(toggle, rdm.other) {
				t.Errorf("page %s: the switcher toggle names the other roadmap %q; toggle=%q", path, rdm.other, toggle)
			}
		}
	}

	// The roadmap index belongs to no roadmap: the toggle reads Select roadmap,
	// with no visually hidden prefix and no roadmap name.
	indexToggle := switcherToggle(t, "/", servePage(t, mux, "/"))
	if want := `<span class="text-truncate" data-role="active-roadmap">Select roadmap</span>`; strings.TrimSpace(indexToggle) != want {
		t.Errorf("the roadmap index page's switcher toggle holds %q, want exactly %q", strings.TrimSpace(indexToggle), want)
	}

	// On every page the toggle carries no glyph and no type utility: the caret
	// of dropdown-toggle is the only mark beside the name.
	for _, rdm := range []string{platform, billing} {
		for _, path := range allPagePaths(rdm) {
			toggle := switcherToggle(t, path, servePage(t, mux, path))
			for _, unwanted := range []string{"<svg", "<i ", "icon-tabler", `class="h`, ` h1`, ` h2`, ` h3`, ` h4`, ` h5`, ` h6`} {
				if strings.Contains(toggle, unwanted) {
					t.Errorf("page %s: the switcher toggle carries %q; the name stands alone at the vendored btn size; toggle=%q", path, unwanted, toggle)
				}
			}
		}
	}

	// No page's navbar restates the read-only guarantee, under the badge that
	// carried it or under any other element.
	for _, rdm := range []string{platform, billing} {
		for _, path := range allPagePaths(rdm) {
			nav := topNavbarRegion(t, path, servePage(t, mux, path))
			for _, gone := range []string{"Read-only", "read-only", "icon-tabler-lock", "badge"} {
				if strings.Contains(nav, gone) {
					t.Errorf("page %s: top navbar carries %q; the read-only indicator was replaced by the selected roadmap's name", path, gone)
				}
			}
		}
	}

	// The same at the source, on the one partial that defines the navbar. The
	// check is scoped to the `{{define "topnavbar"}}` body for two reasons: the
	// badge's lock icon was not exclusive to it — the lock icon was also the board
	// card's former "Blocks" indicator — and the words survive legitimately in the
	// template comment that records why the badge went away, which sits outside
	// the definition and, being a Go template comment, is never served.
	def := topNavbarDefinition(t)
	for _, gone := range []string{`icon "lock"`, `icon "map"`, "<i ", "<svg", "badge", "Read-only"} {
		if strings.Contains(def, gone) {
			t.Errorf("the topnavbar partial carries %q; the read-only indicator was replaced by the selected roadmap's name; definition=%q", gone, def)
		}
	}
	// Falsifiability control: an extraction that came back empty would satisfy
	// every absence above without proving anything.
	if !strings.Contains(def, "Chrome.Roadmap") || !strings.Contains(def, "Chrome.Switcher") {
		t.Fatalf("the extracted topnavbar partial does not read .Chrome.Roadmap, so the assertions above were made on the wrong text; definition=%q", def)
	}
}

// topNavbarDefinition returns the body of the `{{define "topnavbar"}}` partial
// in the embedded layout template: the one place the top navbar's markup is
// written, which every page renders through `{{template "topnavbar" .}}`.
//
// The body ends at the LAST `{{end}}` before the next `{{define ...}}`, because
// the partial contains a nested `{{with .Chrome.Roadmap}}` and a nested
// `{{range .Chrome.Switcher}}` whose own `{{end}}`s come first.
func topNavbarDefinition(t *testing.T) string {
	t.Helper()

	content, err := templatesFS.ReadFile("templates/layout.html")
	if err != nil {
		t.Fatalf("reading the embedded layout template: %v", err)
	}
	source := string(content)

	const define = `{{define "topnavbar"}}`
	start := strings.Index(source, define)
	if start < 0 {
		t.Fatalf("the embedded layout template defines no %q partial", "topnavbar")
	}
	rest := source[start+len(define):]
	if next := strings.Index(rest, "{{define "); next >= 0 {
		rest = rest[:next]
	}
	end := strings.LastIndex(rest, "{{end}}")
	if end < 0 {
		t.Fatalf("the topnavbar partial is never closed")
	}
	return rest[:end]
}

// TestTablerFidelity_TopNavbarIsSiblingOfPageWrapper asserts the admin-shell
// element order: inside div.page, the top header.navbar is a SIBLING of
// div.page-wrapper and precedes it, rather than being nested inside it.
//
// This is the order Tabler ships in both its documented "Sample layout"
// (docs/content/ui/layout/page-layouts.mdx) and its built shell
// (shared/layouts/DefaultLayout.astro), and the vendored stylesheet is written
// for it: `.navbar-expand-lg.navbar-vertical~.navbar` and the matching
// `~.page-wrapper` rule give the header and the wrapper the same inline-start
// offset, the sidebar's width (--tblr-sidebar-width, 16rem), through the sibling
// combinator, which never applies to a nested header.
func TestTablerFidelity_TopNavbarIsSiblingOfPageWrapper(t *testing.T) {
	t.Setenv("HOME", shortHome(t))
	name := seedRoadmap(t, "platform-core")
	seedRoadmapWithAudit(t, name, 3)
	mux := buildMux()

	for _, path := range allPagePaths(name) {
		body := servePage(t, mux, path)

		header := strings.Index(body, `<header class="navbar d-print-none">`)
		closing := strings.Index(body, "</header>")
		wrapper := strings.Index(body, `<div class="page-wrapper">`)
		if header < 0 || closing < 0 || wrapper < 0 {
			t.Errorf("page %s: admin shell incomplete (header=%d, /header=%d, page-wrapper=%d)",
				path, header, closing, wrapper)
			continue
		}
		// The whole header element closes before the wrapper opens, which is
		// only possible when the two are siblings and the header comes first.
		if closing > wrapper {
			t.Errorf("page %s: the top navbar is nested inside .page-wrapper; Tabler places it "+
				"as a sibling of the wrapper, directly inside .page", path)
		}
	}
}

// TestTablerFidelity_SingleTogglerAndSingleBrand asserts each roadmap-scoped
// page renders exactly one navbar-toggler, which controls the sidebar collapse,
// that the roadmap index page renders none, and that every page renders exactly
// one navbar-brand (SPEC/WEB.md § UI Framework, rule 13; Acceptance Criteria 75
// and 324).
//
// The top navbar used to repeat both: a second toggler pointing at the same
// #sidebar-menu and a second `d-md-none` brand. Below the md breakpoint that
// painted two hamburger buttons driving one collapse and the word Groadmap
// twice. In Tabler's vertical layout the sidebar owns the only #sidebar-menu
// toggler (shared/components/navbar/Sidebar.astro) and the header's own toggler
// targets its own #navbar-menu (Navbar.astro), a menu this interface does not
// have.
func TestTablerFidelity_SingleTogglerAndSingleBrand(t *testing.T) {
	t.Setenv("HOME", shortHome(t))
	name := seedRoadmap(t, "platform-core")
	seedRoadmapWithAudit(t, name, 3)
	mux := buildMux()

	for _, path := range allPagePaths(name) {
		body := servePage(t, mux, path)

		// The roadmap index page's sidebar holds the brand alone: its menu
		// would be empty, so it has no toggler to open it.
		wantTogglers := 1
		if path == "/" {
			wantTogglers = 0
		}
		if got := strings.Count(body, `class="navbar-toggler"`); got != wantTogglers {
			t.Errorf("page %s: %d navbar-toggler elements, want exactly %d "+
				"(a second one would drive the same collapse)", path, got, wantTogglers)
		}
		if got := strings.Count(body, `class="navbar-brand`); got != 1 {
			t.Errorf("page %s: %d navbar-brand elements, want exactly 1", path, got)
		}
		if got := strings.Count(body, `data-bs-target="#sidebar-menu"`); got != wantTogglers {
			t.Errorf("page %s: %d controls target #sidebar-menu, want %d", path, got, wantTogglers)
		}
		// The retired duplicate brand must not come back.
		if strings.Contains(body, `class="navbar-brand d-md-none"`) {
			t.Errorf("page %s: the duplicated top-navbar brand is back", path)
		}
	}
}

// TestTablerFidelity_SidebarCollapseIsNavLandmark asserts the sidebar collapse
// is the labelled <nav> element Tabler v1.8.0 renders
// (shared/components/navbar/Sidebar.astro: `<nav class="collapse
// navbar-collapse" id="sidebar-menu" aria-label="Sidebar">`), not a bare div.
func TestTablerFidelity_SidebarCollapseIsNavLandmark(t *testing.T) {
	t.Setenv("HOME", shortHome(t))
	name := seedRoadmap(t, "platform-core")
	seedRoadmapWithAudit(t, name, 3)
	mux := buildMux()

	// The roadmap index page renders no collapse at all (Acceptance Criterion
	// 324, TestRoadmapSwitcher_IndexSidebarHoldsTheBrandAlone).
	for _, path := range allPagePaths(name)[1:] {
		body := servePage(t, mux, path)
		if !strings.Contains(body, `<nav class="collapse navbar-collapse" id="sidebar-menu" aria-label="Sidebar">`) {
			t.Errorf("page %s: the sidebar collapse is not Tabler's labelled <nav> landmark", path)
		}
		if strings.Contains(body, `<div class="collapse navbar-collapse" id="sidebar-menu">`) {
			t.Errorf("page %s: the sidebar collapse regressed to a bare <div>", path)
		}
	}
}

// TestTablerFidelity_ActiveSidebarLinkCarriesAriaCurrent asserts the active
// sidebar link is marked with aria-current="page" and that exactly one link per
// page carries it. Tabler sets the attribute alongside the `active` class on the
// list item (shared/components/navbar/NavbarMenu.astro); the class alone is a
// visual cue that assistive technology cannot read.
func TestTablerFidelity_ActiveSidebarLinkCarriesAriaCurrent(t *testing.T) {
	t.Setenv("HOME", shortHome(t))
	name := seedRoadmap(t, "platform-core")
	seedRoadmapWithAudit(t, name, 3)
	mux := buildMux()

	// Each page's active sidebar view and the href that view links to.
	cases := map[string]string{
		"/roadmaps/" + name:            `href="/roadmaps/` + name + `" aria-current="page"`,
		"/roadmaps/" + name + "/tasks": `href="/roadmaps/` + name + `/tasks" aria-current="page"`,
		"/roadmaps/" + name + "/audit": `href="/roadmaps/` + name + `/audit" aria-current="page"`,
		"/roadmaps/" + name + "/graph": `href="/roadmaps/` + name + `/graph" aria-current="page"`,
		// A task's own page belongs to the Tasks view (SPEC/WEB.md § Roadmap Task
		// Page, Active view).
		"/roadmaps/" + name + "/tasks/1": `href="/roadmaps/` + name + `/tasks" aria-current="page"`,
	}
	for path, want := range cases {
		body := servePage(t, mux, path)
		if !strings.Contains(body, want) {
			t.Errorf("page %s: active sidebar link is not marked with %q", path, want)
		}
		// Count inside the sidebar only. The audit page's pagination legitimately
		// marks its own current page with aria-current="page" as well, which is
		// Bootstrap's idiom for a pagination bar and a different set of links.
		if got := strings.Count(sidebarRegion(t, path, body), `aria-current="page"`); got != 1 {
			t.Errorf("page %s: %d sidebar links carry aria-current=\"page\", want exactly 1", path, got)
		}
	}

	// The roadmap index page's sidebar holds the brand alone, so no sidebar link
	// is marked current there (SPEC/WEB.md § UI Framework, rules 13 and 14).
	index := servePage(t, mux, "/")
	if got := strings.Count(regionBetween(t, index, "<aside", "</aside>"), "aria-current"); got != 0 {
		t.Errorf("the roadmap index page's sidebar carries %d aria-current attributes, want 0", got)
	}
}

// sidebarRegion returns the markup between the sidebar collapse's opening and
// closing tags, so an assertion about navigation links cannot be satisfied — or
// broken — by a link elsewhere on the page.
func sidebarRegion(t *testing.T, path, body string) string {
	t.Helper()
	const open = `<nav class="collapse navbar-collapse" id="sidebar-menu" aria-label="Sidebar">`
	start := strings.Index(body, open)
	if start < 0 {
		t.Fatalf("page %s: sidebar collapse not found", path)
	}
	rest := body[start+len(open):]
	end := strings.Index(rest, "</nav>")
	if end < 0 {
		t.Fatalf("page %s: sidebar collapse is not closed", path)
	}
	return rest[:end]
}

// TestTablerFidelity_PaginationIsANavLandmark asserts the audit log's pagination
// list sits inside a labelled <nav>, as Tabler's own pagination component emits
// it (shared/ui/Pagination.astro renders `<nav aria-label="Pagination"><ul
// class="pagination">`). A bare list is not announced as a navigation landmark
// and is indistinguishable from the sidebar's navigation.
func TestTablerFidelity_PaginationIsANavLandmark(t *testing.T) {
	t.Setenv("HOME", shortHome(t))
	name := seedRoadmap(t, "platform-core")
	seedRoadmapWithAudit(t, name, 250)
	mux := buildMux()

	body := servePage(t, mux, "/roadmaps/"+name+"/audit")
	nav := strings.Index(body, `<nav aria-label="Audit log pagination"`)
	list := strings.Index(body, `<ul class="pagination`)
	if nav < 0 {
		t.Fatalf("audit page: pagination is not wrapped in a labelled <nav> landmark")
	}
	if list < 0 || list < nav {
		t.Errorf("audit page: the pagination list is not inside the <nav> landmark "+
			"(nav at %d, ul at %d)", nav, list)
	}
	// The control stays read-only: the landmark introduces no form and no
	// non-GET affordance.
	if strings.Contains(body[nav:], "<form") || strings.Contains(body[nav:], "<button") {
		t.Errorf("audit page: the pagination landmark introduced a write affordance")
	}
}

// TestTablerFidelity_PageHeaderActionsAreHiddenInPrint asserts the page-header
// actions column carries d-print-none, as Tabler's PageHeader does
// (shared/components/layout/PageHeader.astro: `<div class="col-auto ms-auto
// d-print-none">`). Without it the actions print on a page header that is
// otherwise excluded from print by its own d-print-none.
func TestTablerFidelity_PageHeaderActionsAreHiddenInPrint(t *testing.T) {
	t.Setenv("HOME", shortHome(t))
	name := seedRoadmap(t, "platform-core")
	seedRoadmapWithAudit(t, name, 3)
	mux := buildMux()

	// Only the pages whose header carries a control or a hierarchical link have an
	// actions column at all: the sprint page's and the task page's back links, and
	// the graph page's layout dropdown. The index, sprints, tasks and audit headers
	// carry none, which TestPageHeader_SharedPartialAndActions asserts
	// (SPEC/WEB.md § Shared Page-Header Partial, rule 5).
	for path, column := range map[string]string{
		"/roadmaps/" + name + "/sprints/1": `<div class="col-12 col-sm-auto ms-auto d-print-none">`,
		"/roadmaps/" + name + "/tasks/1":   `<div class="col-12 col-sm-auto ms-auto d-print-none">`,
		"/roadmaps/" + name + "/graph":     `<div class="col-auto ms-auto d-print-none">`,
	} {
		body := servePage(t, mux, path)
		if !strings.Contains(body, column) {
			t.Errorf("page %s: the page-header actions column is not %s", path, column)
		}
		if strings.Contains(body, `<div class="col-auto ms-auto">`) {
			t.Errorf("page %s: a page-header actions column regressed to the print-visible variant", path)
		}
	}
}

// TestTablerFidelity_FluidLayoutUsesContainerXl asserts the page containers use
// Tabler's fluid idiom: `<body class="layout-fluid">` plus `container-xl`
// containers. The vendored stylesheet carries `.layout-fluid .container,
// .layout-fluid [class*=" container-"], .layout-fluid [class^=container-]`
// selectors, which set max-width:100%, for exactly that pairing; with `container-fluid` containers
// the body class does nothing at all.
//
// The single container-fluid Tabler itself uses — the one inside the vertical
// navbar aside — is the framework's own markup and stays, so the assertion
// counts rather than forbids.
func TestTablerFidelity_FluidLayoutUsesContainerXl(t *testing.T) {
	t.Setenv("HOME", shortHome(t))
	name := seedRoadmap(t, "platform-core")
	seedRoadmapWithAudit(t, name, 3)
	mux := buildMux()

	for _, path := range allPagePaths(name) {
		body := servePage(t, mux, path)
		// The token, not the whole attribute: a page presenting a full-height
		// region carries `full-height-page` alongside layout-fluid (SPEC/WEB.md
		// § Full-Height Page Regions), and the class list is checked as a set of
		// tokens so a second one is not read as the framework class going missing.
		// Nothing invented can hide in there: every token a page emits must
		// resolve to a stylesheet rule, which
		// TestTablerFidelity_NoClassOutsideTheVendoredStylesheets enforces.
		if !bodyClasses(t, body, path)["layout-fluid"] {
			t.Errorf("page %s: the body does not carry Tabler's layout-fluid class", path)
		}
		if !strings.Contains(body, `<div class="container-xl">`) {
			t.Errorf("page %s: no page container uses Tabler's container-xl", path)
		}
		// Exactly one container-fluid survives: the sidebar aside's own, which
		// is Tabler's markup.
		if got := strings.Count(body, `class="container-fluid"`); got != 1 {
			t.Errorf("page %s: %d container-fluid elements, want exactly 1 "+
				"(the sidebar aside's own); page containers must be container-xl", path, got)
		}
	}
}

// bodyClasses returns the class tokens on a served page's <body> element as a
// set. It fails the test when the page carries no <body> class attribute at all,
// so a caller cannot read an absent element as an absent class.
func bodyClasses(t *testing.T, page, path string) map[string]bool {
	t.Helper()
	const open = "<body"
	i := strings.Index(page, open)
	if i < 0 {
		t.Fatalf("page %s: no <body> element in the response", path)
	}
	end := strings.Index(page[i:], ">")
	if end < 0 {
		t.Fatalf("page %s: unterminated <body> tag", path)
	}
	m := classAttrRe.FindStringSubmatch(page[i : i+end+1])
	if m == nil {
		t.Fatalf("page %s: the <body> element carries no class attribute", path)
	}
	set := map[string]bool{}
	for _, class := range strings.Fields(m[1]) {
		set[class] = true
	}
	return set
}

// The class-attribute pattern this file scans with is classAttrRe, declared once
// for the package in comments_test.go; it captures the whitespace-separated
// token list inside a class attribute.

// styleSheetPaths are the embedded stylesheets that may define a class, in the
// order the pages load them: the vendored Tabler distribution and the project's
// own override sheet. A class that resolves in neither is styled by nothing the
// binary ships.
var styleSheetPaths = []string{
	"static/vendor/tabler/tabler.min.css",
	"static/style.css",
}

// structuralHookClasses are the classes that legitimately carry no CSS rule.
// Each is a documented structural hook rather than a styling class, and the
// entry records which component owns it. Anything not on this list and not in a
// stylesheet is an invented class — the failure mode SPEC/WEB.md § UI Framework
// rule 10 exists to prevent, and the one that let `navbar-heading` and
// `navbar-divider` ship propped up by project CSS.
var structuralHookClasses = map[string]string{
	// Project BEM block and element names whose styled members are the
	// children: static/style.css styles .graph-query-bar__row and
	// .labels-sidebar__heading, and these two are their unstyled hooks.
	"graph-query-bar":              "project BEM block for .graph-query-bar__*",
	"labels-sidebar__heading-text": "project BEM element inside .labels-sidebar__heading",
}

// TestTablerFidelity_NoClassOutsideTheVendoredStylesheets asserts every class
// token a served page emits resolves to a rule in one of the embedded
// stylesheets, or is one of the explicitly recorded structural hooks.
//
// This is the general guard behind SPEC/WEB.md § UI Framework rules 8 and 10.
// A class Tabler does not define is either dead markup or, worse, a bespoke
// component wearing a framework-looking name and kept alive by a rule in
// static/style.css — which is a divergence from Tabler dressed as an override.
// Both `navbar-heading` and `navbar-divider` shipped that way until this guard
// existed.
//
// Both sides are read through the go:embed filesystems, so the test gates
// exactly what the binary ships.
func TestTablerFidelity_NoClassOutsideTheVendoredStylesheets(t *testing.T) {
	t.Setenv("HOME", shortHome(t))
	name := seedRoadmap(t, "platform-core")
	seedRoadmapWithAudit(t, name, 3)
	mux := buildMux()

	sheets := make([]string, 0, len(styleSheetPaths))
	for _, p := range styleSheetPaths {
		b, err := staticFS.ReadFile(p)
		if err != nil {
			t.Fatalf("reading embedded stylesheet %s: %v", p, err)
		}
		sheets = append(sheets, string(b))
	}

	// used maps each class token to the first page that emitted it.
	used := map[string]string{}
	for _, path := range allPagePaths(name) {
		for _, m := range classAttrRe.FindAllStringSubmatch(servePage(t, mux, path), -1) {
			for _, class := range strings.Fields(m[1]) {
				if _, seen := used[class]; !seen {
					used[class] = path
				}
			}
		}
	}

	// Falsifiability control: an extraction that found nothing would make the
	// assertion below pass vacuously. The shell alone emits far more than this.
	if len(used) < 50 {
		t.Fatalf("extracted only %d class tokens from the rendered pages; the "+
			"extraction is broken and the assertion below would be vacuous", len(used))
	}

	iconClasses := vendoredIconClasses(t)
	for class, path := range used {
		if _, ok := structuralHookClasses[class]; ok {
			continue
		}
		// A class the vendored Tabler Icons SVG file itself carries is the
		// upstream file's, not an invented one (SPEC/WEB.md § UI Framework,
		// rule 23).
		if iconClasses[class] {
			continue
		}
		if !classDefined(sheets, class) {
			t.Errorf("page %s uses class %q, which no embedded stylesheet defines and "+
				"which is not a recorded structural hook: either use the Tabler class "+
				"that does the job, or record the hook in structuralHookClasses", path, class)
		}
	}

	// The recorded hooks must stay hooks: one that gains a rule should be
	// dropped from the list rather than left claiming it has none.
	for class, owner := range structuralHookClasses {
		if classDefined(sheets, class) {
			t.Errorf("class %q is recorded as a structural hook (%s) but a stylesheet "+
				"now defines it; remove it from structuralHookClasses", class, owner)
		}
	}
}

// classDefined reports whether any stylesheet carries a selector for class. The
// trailing check rejects a prefix match, so `.card` does not satisfy `.card-sm`.
func classDefined(sheets []string, class string) bool {
	needle := "." + class
	for _, sheet := range sheets {
		for i := 0; ; {
			j := strings.Index(sheet[i:], needle)
			if j < 0 {
				break
			}
			end := i + j + len(needle)
			if end == len(sheet) || !isClassNameByte(sheet[end]) {
				return true
			}
			i = i + j + 1
		}
	}
	return false
}

// isClassNameByte reports whether b can continue a CSS class name, so a match
// followed by one of these bytes is a longer class rather than the one sought.
func isClassNameByte(b byte) bool {
	switch {
	case b >= 'a' && b <= 'z', b >= 'A' && b <= 'Z', b >= '0' && b <= '9':
		return true
	case b == '-' || b == '_':
		return true
	}
	return false
}

// TestTablerFidelity_PageBodyIsTheMainLandmark is the regression guard for
// SPEC/WEB.md § UI Framework, rule 18, and Acceptance Criterion 80: every page
// renders exactly one <main class="d-flex flex-column flex-fill">, carrying no
// id, as the child of <div class="page-wrapper">, and it holds the page header
// followed by <div class="page-body">. That is the structure Tabler v1.8.0's
// built shell renders (shared/layouts/DefaultLayout.astro: `<main id="content"
// class="d-flex flex-column flex-fill">` wrapping the PageHeader and
// `<div class="page-body">`), so the page's own content, header included, is the
// document's one main landmark.
//
// The project takes the element and its classes but not the id, which exists
// only as the target of a skip link this interface does not offer. The test
// also fails if the 1.6.x shape comes back — the page body itself rendered as
// <main class="page-body"> after a page header outside it.
func TestTablerFidelity_PageBodyIsTheMainLandmark(t *testing.T) {
	t.Setenv("HOME", shortHome(t))
	name := seedRoadmap(t, "platform-core")
	seedRoadmapWithAudit(t, name, 3)
	mux := buildMux()

	const (
		wrapper    = `<div class="page-wrapper">`
		landmark   = `<main class="d-flex flex-column flex-fill">`
		header     = `<div class="page-header d-print-none">`
		pageBody   = `<div class="page-body">`
		oldShape   = `<main class="page-body">`
		mainOpenRe = `<main\b[^>]*>`
	)
	mainOpen := regexp.MustCompile(mainOpenRe)
	for _, path := range allPagePaths(name) {
		body := servePage(t, mux, path)
		opens := mainOpen.FindAllString(body, -1)
		if len(opens) != 1 || opens[0] != landmark {
			t.Errorf("page %s: <main> opening tags %q, want exactly one %s with no id", path, opens, landmark)
			continue
		}
		if got := strings.Count(body, "</main>"); got != 1 {
			t.Errorf("page %s: %d </main> closings, want exactly 1", path, got)
		}
		if strings.Contains(body, oldShape) {
			t.Errorf("page %s: renders %s, the page body as the landmark; Tabler's shell "+
				"wraps the page header and the page body in the landmark instead", path, oldShape)
		}

		// The landmark is the first child of the page wrapper: nothing but
		// whitespace lies between the two opening tags.
		w := strings.Index(body, wrapper)
		m := strings.Index(body, landmark)
		if w < 0 || m < w || strings.TrimSpace(body[w+len(wrapper):m]) != "" {
			t.Errorf("page %s: %s is not the first child of %s", path, landmark, wrapper)
			continue
		}

		// It holds the page header and then the page body, both inside it.
		closeAt := strings.Index(body, "</main>")
		h := strings.Index(body, header)
		b := strings.Index(body, pageBody)
		if h < m || b < h || closeAt < b {
			t.Errorf("page %s: the landmark (at %d to %d) does not hold the page header (at %d) "+
				"followed by the page body (at %d)", path, m, closeAt, h, b)
		}
		if got := strings.Count(body, pageBody); got != 1 {
			t.Errorf("page %s: %d %s elements, want exactly 1", path, got, pageBody)
		}
		if strings.TrimSpace(body[m+len(landmark):h]) != "" {
			t.Errorf("page %s: something other than the page header opens the landmark", path)
		}
	}
}

// TestPageHeader_SharedPartialAndActions is the regression guard for
// SPEC/WEB.md § Shared Page-Header Partial and Acceptance Criterion 109.
//
// Before the partial, the six page headers said the same kinds of things in
// different shapes: the pretitle axis inverted between the graph page and the
// other roadmap views, the active view was stated as a title suffix on two
// pages, as the pretitle on one, and not at all on the sprints landing page,
// and the roadmap name was printed three times on one screen once the top
// navbar took it. This test fixes what each header now says and what its
// actions column may hold.
func TestPageHeader_SharedPartialAndActions(t *testing.T) {
	t.Setenv("HOME", shortHome(t))
	name := seedRoadmap(t, "platform-core")
	seedRoadmapWithAudit(t, name, 3)
	mux := buildMux()

	// The title names the VIEW. The roadmap is named by the sidebar and the top
	// navbar; a third statement here would repeat what the user can already see.
	titles := map[string]string{
		"/":                              `<h2 class="page-title">Roadmaps</h2>`,
		"/roadmaps/" + name:              `<h2 class="page-title">Dashboard</h2>`,
		"/roadmaps/" + name + "/sprints": `<h2 class="page-title">Sprints</h2>`,
		"/roadmaps/" + name + "/tasks":   `<h2 class="page-title">Tasks</h2>`,
		"/roadmaps/" + name + "/audit":   `<h2 class="page-title">Audit</h2>`,
		"/roadmaps/" + name + "/graph":   `<h2 class="page-title">Knowledge graph</h2>`,
	}
	for path, want := range titles {
		body := servePage(t, mux, path)
		if !strings.Contains(body, want) {
			t.Errorf("page %s: header title is not %s", path, want)
		}
		// None of these six carries a pretitle: the sprint page and the task page
		// are the only hierarchical headers.
		if strings.Contains(body, "page-pretitle") {
			t.Errorf("page %s: renders a pretitle; only a sprint's or a task's own page carries one", path)
		}
	}

	// The sprint page: pretitle Sprint #<id> followed, after one space, by the
	// sprint's status badge (PENDING -> bg-secondary-lt, the sprint status
	// mapping); the title is the sprint's own title alone; no roadmap name in
	// either.
	sprintPath := "/roadmaps/" + name + "/sprints/1"
	sprintBody := servePage(t, mux, sprintPath)
	sprintColumn := titleColumn(t, sprintPath, sprintBody)
	const wantPretitle = `<div class="page-pretitle">Sprint #1 <span class="badge bg-secondary-lt">PENDING</span></div>`
	if !strings.Contains(sprintColumn, wantPretitle) {
		t.Errorf("sprint page: pretitle is not Sprint #1 followed by the status badge; column=%q", sprintColumn)
	}
	// seedRoadmap's sprint 1, verbatim: the title is the sprint's own title,
	// not a composed one, and carries no badge.
	const seededSprintTitle = "Ship the read-only web UI for roadmap inspection"
	wantTitle := `<h2 class="page-title">` + seededSprintTitle + `</h2>`
	if !strings.Contains(sprintColumn, wantTitle) {
		t.Errorf("sprint page: header title is not the sprint's title alone; column=%q", sprintColumn)
	}
	h2Start := strings.Index(sprintColumn, `<h2 class="page-title">`)
	if h2Start < 0 {
		t.Fatalf("sprint page: no page-title in the title column; column=%q", sprintColumn)
	}
	if h2 := sprintColumn[h2Start:]; strings.Contains(h2[:strings.Index(h2, "</h2>")+len("</h2>")], "badge") {
		t.Errorf("sprint page: the page-title carries a badge; it belongs in the pretitle; column=%q", sprintColumn)
	}

	// The task page: pretitle Task #<id> followed by the task's status badge
	// (seedRoadmap's task 1 joined sprint 1, so it is SPRINT -> bg-cyan-lt, the
	// task status mapping); the title is the task's own title alone.
	taskPath := "/roadmaps/" + name + "/tasks/1"
	taskColumn := titleColumn(t, taskPath, servePage(t, mux, taskPath))
	for _, want := range []string{
		`<div class="page-pretitle">Task #1 <span class="badge bg-cyan-lt">SPRINT</span></div>`,
		`<h2 class="page-title">Wire read-only web server to SQLite</h2>`,
	} {
		if !strings.Contains(taskColumn, want) {
			t.Errorf("task page: the title column does not carry %s; column=%q", want, taskColumn)
		}
	}

	// No other page's header title column carries a badge: the two record pages'
	// status badges are the only ones, and they live in the pretitle.
	for _, path := range allPagePaths(name) {
		if path == sprintPath || path == taskPath {
			continue
		}
		if column := titleColumn(t, path, servePage(t, mux, path)); strings.Contains(column, "badge") {
			t.Errorf("page %s: the header's title column carries a badge; only the sprint page's pretitle does; column=%q", path, column)
		}
	}

	// The roadmap name belongs to the shell, not to any page title. The check is
	// on the TITLE COLUMN, not the whole header: the sprint page's back link
	// legitimately carries the roadmap name inside its URL.
	for _, path := range allPagePaths(name) {
		column := titleColumn(t, path, servePage(t, mux, path))
		if strings.Contains(column, name) {
			t.Errorf("page %s: the header's title column names the roadmap %q, which the sidebar and the top navbar already state; column=%q", path, name, column)
		}
	}

	// The actions column: a control that acts on the page, or the sprint page's
	// hierarchical back link. Never navigation the sidebar already carries.
	withActions := map[string]string{
		"/roadmaps/" + name + "/graph":     `id="layout-select"`,
		"/roadmaps/" + name + "/sprints/1": `href="/roadmaps/` + name + `/sprints">` + iconHTML("arrow-left") + `Back to sprints</a>`,
		"/roadmaps/" + name + "/tasks/1":   `href="/roadmaps/` + name + `/tasks">` + iconHTML("arrow-left") + `Back to tasks</a>`,
	}
	// The two record pages' actions column is full width below sm, so it wraps
	// below a long record title; every other page keeps col-auto (Acceptance
	// Criteria 78 and 230).
	recordPages := map[string]bool{"/roadmaps/" + name + "/sprints/1": true, "/roadmaps/" + name + "/tasks/1": true}
	for path, want := range withActions {
		header := headerRegion(t, path, servePage(t, mux, path))
		column := `<div class="col-auto ms-auto d-print-none">`
		if recordPages[path] {
			column = `<div class="col-12 col-sm-auto ms-auto d-print-none">`
		}
		if !strings.Contains(header, column) {
			t.Errorf("page %s: header actions column is not %s", path, column)
		}
		if !strings.Contains(header, want) {
			t.Errorf("page %s: header actions column no longer carries %s", path, want)
		}
	}
	// The tasks page's header carries no actions column content: its filter bar
	// sits in the header of its task-list card (Acceptance Criteria 100 and 109).
	for _, path := range []string{"/", "/roadmaps/" + name, "/roadmaps/" + name + "/sprints", "/roadmaps/" + name + "/tasks", "/roadmaps/" + name + "/audit"} {
		header := headerRegion(t, path, servePage(t, mux, path))
		if strings.Contains(header, "col-auto ms-auto") || strings.Contains(header, "<input") ||
			strings.Contains(header, "<select") {
			t.Errorf("page %s: header carries an actions column; it should have none; header=%q", path, header)
		}
	}

	// No header links to the knowledge graph: the sidebar lists it on every page.
	// The retired "Tasks & sprints" label, already forbidden on the index card,
	// must be gone from the graph page's header too.
	for _, path := range allPagePaths(name) {
		header := headerRegion(t, path, servePage(t, mux, path))
		if strings.Contains(header, "/graph\"") {
			t.Errorf("page %s: header links to the knowledge-graph page, duplicating the sidebar; header=%q", path, header)
		}
		for _, retired := range []string{"Tasks &amp; sprints", "Tasks & sprints", "Knowledge graph<"} {
			if strings.Contains(header, retired) && path != "/roadmaps/"+name+"/graph" {
				t.Errorf("page %s: header still shows the retired label %q", path, retired)
			}
		}
	}

	// At the source: no page hand-writes a title element; all six go through the
	// partial.
	templates, err := fs.Glob(templatesFS, "templates/*.html")
	if err != nil {
		t.Fatalf("listing the embedded templates: %v", err)
	}
	pages := 0
	for _, tmpl := range templates {
		content, err := templatesFS.ReadFile(tmpl)
		if err != nil {
			t.Fatalf("reading the embedded template %s: %v", tmpl, err)
		}
		source := string(content)
		if !strings.Contains(source, `<div class="page-header d-print-none">`) {
			continue // layout.html: the partials, not a page
		}
		pages++
		if !strings.Contains(source, `{{template "pageTitle" .Chrome.Heading}}`) {
			t.Errorf("template %s writes a page header without invoking the shared pageTitle partial", tmpl)
		}
		for _, handWritten := range []string{`class="page-title"`, `class="page-pretitle"`} {
			if strings.Contains(source, handWritten) {
				t.Errorf("template %s hand-writes %s instead of using the shared partial", tmpl, handWritten)
			}
		}
	}
	if pages != 8 {
		t.Fatalf("found %d page templates carrying a page header, want 8; the sweep is not covering what it claims", pages)
	}
}

// titleColumn returns the header's title column — the <div class="col"> the
// shared partial renders — so an assertion about what the header SAYS is not
// satisfied or falsified by the actions column beside it.
func titleColumn(t *testing.T, path, body string) string {
	t.Helper()

	header := headerRegion(t, path, body)
	const open = `<div class="col">`
	start := strings.Index(header, open)
	if start < 0 {
		t.Fatalf("page %s: the page header has no title column, so any assertion on it would be vacuous", path)
	}
	rest := header[start:]
	end := strings.Index(rest, "</div>\n            </div>")
	if end < 0 {
		// Fall back to the start of the actions column, or the end of the row.
		if loc := regexp.MustCompile(`<div class="col-(?:auto|12 col-sm-auto) ms-auto`).FindStringIndex(rest); loc != nil {
			return rest[:loc[0]]
		}
		return rest
	}
	return rest[:end]
}

// headerRegion returns the markup of a page's page-header block, from the
// opening <div class="page-header d-print-none"> to the page body that follows it.
// Assertions about the header are made on this region so they cannot be
// satisfied, or falsified, by markup elsewhere on the page.
func headerRegion(t *testing.T, path, body string) string {
	t.Helper()

	const open = `<div class="page-header d-print-none">`
	start := strings.Index(body, open)
	if start < 0 {
		t.Fatalf("page %s: no page header in the response, so any assertion on it would be vacuous", path)
	}
	rest := body[start:]
	end := strings.Index(rest, `<div class="page-body">`)
	if end < 0 {
		t.Fatalf("page %s: no page body follows the page header", path)
	}
	return rest[:end]
}

// scrollbarOffsetDeclarations returns every declaration of sheet, conditional
// or not, whose value derives a length from the viewport width minus the
// document width — `calc(100vw - 100%)` in any spacing. That length is the width
// of the vertical scrollbar when one is present and zero when none is, so any
// rule that offsets the document or a shell region by it moves the content
// between a page that scrolls and one that does not (SPEC/WEB.md § UI
// Framework, rule 20).
func scrollbarOffsetDeclarations(sheet string) []string {
	var found []string
	for _, rule := range parseCSSRules(sheet) {
		for _, decl := range splitCSSDeclarations(rule.decls) {
			if strings.Contains(stripSpace(decl), "100vw-100%") {
				found = append(found, normaliseSelector(rule.prelude)+" { "+strings.TrimSpace(decl)+" }")
			}
		}
	}
	return found
}

// TestUIFramework_NoScrollbarDependentDocumentOffset is the regression guard for
// SPEC/WEB.md § UI Framework, rule 20, and the stylesheet half of Acceptance
// Criterion 219: no stylesheet served under /static/... offsets anything by the
// viewport width minus the document width.
//
// Tabler v1.4.0 shipped `@media (min-width:992px){:host,:root{margin-left:
// calc(100vw - 100%)}}`, which pushed the whole document right by the scrollbar
// width on a page that scrolls vertically: the sidebar-to-content gap was 15px
// wider on the sprint and audit pages than on the others, and it jumped whenever
// the scrollbar was hidden. The sweep walks the embedded filesystem, so a
// stylesheet added later is covered without editing this test.
func TestUIFramework_NoScrollbarDependentDocumentOffset(t *testing.T) {
	// Falsifiability control: the detector must flag the exact v1.4.0 rule and
	// a differently spaced form of it, or a clean sweep proves nothing.
	for _, bad := range []string{
		"@media (min-width:992px){:host,:root{margin-left:calc(100vw - 100%)}}",
		"html { padding-inline-start: calc( 100vw-100% ); }",
	} {
		if len(scrollbarOffsetDeclarations(bad)) != 1 {
			t.Fatalf("the detector does not flag %q", bad)
		}
	}

	swept := map[string]bool{}
	err := fs.WalkDir(staticFS, "static", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".css") {
			return err
		}
		swept[path] = true
		for _, decl := range scrollbarOffsetDeclarations(readEmbeddedAsset(t, path)) {
			t.Errorf("%s carries a scrollbar-dependent offset: %s", path, decl)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking the embedded static filesystem: %v", err)
	}
	for _, want := range []string{"static/vendor/tabler/tabler.min.css", "static/style.css"} {
		if !swept[want] {
			t.Errorf("the sweep did not reach %s; the walk is broken", want)
		}
	}
}

// tablerBannerRe captures the release named in the licence banner at the head
// of a vendored Tabler file. The CSS and the JavaScript write the banner's
// comment lines with different leading spacing, so the pattern anchors on the
// banner text alone.
var tablerBannerRe = regexp.MustCompile(`^(?:@charset "UTF-8";)?\s*/\*!\s*\*?\s*Tabler v(\d+\.\d+\.\d+) \(https://tabler\.io\)`)

// TestVendoredTabler_CSSAndJSFromTheSameRelease is the SPEC/BUILD.md checklist
// criterion of § Vendored Web Assets, rule 3: the release named in the banner at
// the head of the committed tabler.min.css equals the release named in the
// banner at the head of the committed tabler.min.js.
func TestVendoredTabler_CSSAndJSFromTheSameRelease(t *testing.T) {
	versions := map[string]string{}
	for _, path := range []string{"static/vendor/tabler/tabler.min.css", "static/vendor/tabler/tabler.min.js"} {
		m := tablerBannerRe.FindStringSubmatch(readEmbeddedAsset(t, path))
		if m == nil {
			t.Fatalf("%s does not open with a Tabler licence banner naming its release", path)
		}
		versions[path] = m[1]
	}
	if css, js := versions["static/vendor/tabler/tabler.min.css"], versions["static/vendor/tabler/tabler.min.js"]; css != js {
		t.Errorf("the vendored Tabler CSS is release %s and the JavaScript is release %s; "+
			"both come from the same release and are upgraded together", css, js)
	}
}

// headerOpenTagRe captures the class attribute of every <header> element's
// opening tag.
var headerOpenTagRe = regexp.MustCompile(`<header\b[^>]*\bclass="([^"]*)"`)

// TestTablerFidelity_TopNavbarCarriesNoExpandClass is the regression guard for
// SPEC/WEB.md § UI Framework, rule 12, and Acceptance Criterion 74: the top
// <header> carries no class beginning with navbar-expand.
//
// Tabler v1.8.0 treats a horizontal navbar that expands at a breakpoint as the
// page's primary navigation: while <html> carries no data-bs-navbar-position
// attribute, its `.page:has(>[class*=navbar-expand]:not(.navbar-vertical))
// >.navbar-vertical` rule hides the vertical sidebar and a companion rule sets
// --tblr-sidebar-width to 0px on the header and the page wrapper. The shell's
// former `navbar-expand-md` header therefore hid the sidebar on every page and
// placed the content at the viewport's left edge after the upgrade.
func TestTablerFidelity_TopNavbarCarriesNoExpandClass(t *testing.T) {
	t.Setenv("HOME", shortHome(t))
	name := seedRoadmap(t, "platform-core")
	seedRoadmapWithAudit(t, name, 3)
	mux := buildMux()

	// Falsifiability control: the extraction must see the former header's class.
	if m := headerOpenTagRe.FindStringSubmatch(`<header class="navbar navbar-expand-md d-print-none">`); m == nil ||
		!strings.Contains(m[1], "navbar-expand-md") {
		t.Fatal("the header extraction does not read the class attribute; the sweep below would be vacuous")
	}

	for _, path := range allPagePaths(name) {
		headers := headerOpenTagRe.FindAllStringSubmatch(servePage(t, mux, path), -1)
		if len(headers) == 0 {
			t.Errorf("page %s renders no <header> with a class attribute; the top navbar is missing", path)
			continue
		}
		for _, m := range headers {
			for _, class := range strings.Fields(m[1]) {
				if strings.HasPrefix(class, "navbar-expand") {
					t.Errorf("page %s: the <header> carries %q, which makes Tabler hide the vertical "+
						"sidebar and drop its offset", path, class)
				}
			}
		}
	}
}
