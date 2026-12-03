package web

import (
	"bytes"
	"encoding/xml"
	"errors"
	"html/template"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// The tests in this file are the guard of Acceptance Criterion 296 and of
// SPEC/WEB.md § UI Framework, rule 23, and SPEC/BUILD.md § Vendored Web Assets,
// rule 9: every icon is an inline Tabler Icons SVG rendered by the one icon
// helper from an unmodified vendored file, every referenced icon has its file,
// no vendored file is unreferenced, and no icon webfont is shipped.

// upstreamIconSHA256 records the SHA-256 of icons/outline/<name>.svg in the
// @tabler/icons 3.55.0 npm tarball (icons-3.55.0.tgz, whose sha512 integrity
// was checked against the registry), for every icon the interface vendors. A
// vendored file that differs from its upstream bytes, an extra file, and a
// missing file all fail TestVendoredIcons_AreTheUpstreamFilesByteForByte.
var upstreamIconSHA256 = map[string]string{
	"affiliate":                    "16ef106f4430732c81233df60d7be885ef0398e39b7c04e5fa2425899e41fca8",
	"arrow-left":                   "cca229008bada786cf2f052b5374047478562cb3de0ca1fe7b2a3db61882a2c0",
	"calendar":                     "15f82786ddd7df6dcf1a5ea83934a67d477f7a1f36783113d4de3767c4c1ec9f",
	"checklist":                    "b45866d7f9af810ca0245c91ed8476172616c4dcc6904f2a0f0812ea5002094e",
	"chevron-left":                 "55836d95fec17c6eaafa376b1c203c79fd04baf32fe1cd528a6df6884e16e866",
	"chevron-right":                "0142561fc2fd1b6a18b2cb0c08959b6037643aecf6adc6612aefe16ec4f39f0f",
	"hierarchy-off":                "6ae0f35c0b888a279b1df3407f91b3b0b9974a2a187c640c8592f62c463f29e3",
	"history":                      "a0ade047b62f42441fdf3c157b751452cf7ee7ce92b336329eff20d8c44de8f8",
	"layout-dashboard":             "8be5a8c5feb592d921b87a1bd17024e65f57b6de78fe83c5a1af93eaeafa403d",
	"layout-sidebar-left-collapse": "9c546a639dbfff17ec8f017c32bb3330eba4fdfc4554fdbe2e00c6d10a4261d9",
	"layout-sidebar-left-expand":   "0354e9ebeb4f875dedf6b5b242790e7bfd2a098eb8008323b82a81f255449ff6",
	"list":                         "c1565949477ea4fbc1d7ca9c5839720584f25f5a080cc3a20958314a38ddcccf",
	"map":                          "9906d1550ddd40ec75d282869966c0c5dfa5776f5f17bd99ef486a2f6b2f7329",
	"map-off":                      "085052e2eb022a9c41ad6bb3c57714611bd16a73ca2118c98cda32a1a79096f2",
	"message":                      "de96c172cfdd0bf7b7e83759f54dd30acec8b4dd85bd6794c5f917fe91d77143",
	"plug-connected-x":             "29c69c42a8c7c3f718ba1bbb5d7122e6e7efaf34624e792c7825474a4b8b92ac",
	"run":                          "6260dd6b2004b81df8a52a5096c81b9a757f1742fa378c3cb0bb2334093ff950",
	"search":                       "57e054b6c1508be40d5eba1ea434b702f5ff55dca04e28e5e3f22472c2f6176d",
	"subtask":                      "7eecc9718dbaeecd04de77bb94881e87d6ea2cf72b14316caff17ce0d435ce9c",
}

// vendorPrefix marks the third-party assets, which are not project scripts.
const vendorPrefix = "static/vendor/"

var (
	// templateIconCallRe captures the first argument of every icon helper call
	// in a template.
	templateIconCallRe = regexp.MustCompile(`\{\{-?\s*icon\s+"([^"]*)"`)
	// templateIconAnyCallRe matches every icon helper call, literal or not, so
	// a call whose name is not a string literal cannot escape the collection.
	templateIconAnyCallRe = regexp.MustCompile(`\{\{-?\s*icon\s`)
	// scriptIconRe captures an icon a project script names: scripts select the
	// server-rendered icons by their icon-tabler-<name> class.
	scriptIconRe = regexp.MustCompile(`\bicon-tabler-([a-z0-9]+(?:-[a-z0-9]+)*)`)
	// webfontClassRe matches the class ti or a ti-<name> class as a token: in a
	// class attribute, a quoted script string, a classList call, or a CSS
	// selector. The surrounding characters keep it from matching inside a
	// hyphenated word such as multi-select.
	webfontClassRe = regexp.MustCompile(`(?:^|[\s"'.\x60])ti(?:-[a-z0-9]+)*(?:$|[\s"'\x60:{,.)\[])`)
	// svgOpenRe captures each inline <svg> opening tag of a served page.
	svgOpenRe = regexp.MustCompile(`<svg\b[^>]*>`)
)

// requireIcon renders an icon through the helper, failing the test on error.
// The page tests build their expected markup with it, so they pin the markup
// the helper emits rather than a hand-copied SVG.
func requireIcon(t *testing.T, name string, extra ...string) string {
	t.Helper()
	out, err := icon(name, extra...)
	if err != nil {
		t.Fatalf("icon(%q, %q): %v", name, extra, err)
	}
	return string(out)
}

// TestVendoredIcons_AreTheUpstreamFilesByteForByte checks SPEC/BUILD.md
// § Vendored Web Assets, rule 9: the embedded outline folder holds exactly the
// recorded files, each byte for byte the upstream file, and LICENSES.md names
// the release and the MIT licence.
func TestVendoredIcons_AreTheUpstreamFilesByteForByte(t *testing.T) {
	entries, err := fs.ReadDir(staticFS, iconDir)
	if err != nil {
		t.Fatalf("reading %s: %v", iconDir, err)
	}
	seen := map[string]bool{}
	for _, entry := range entries {
		name, ok := strings.CutSuffix(entry.Name(), ".svg")
		if entry.IsDir() || !ok {
			t.Errorf("%s/%s is not an SVG file", iconDir, entry.Name())
			continue
		}
		seen[name] = true
		want, recorded := upstreamIconSHA256[name]
		if !recorded {
			t.Errorf("%s/%s is vendored but its upstream SHA-256 is not recorded", iconDir, entry.Name())
			continue
		}
		content, err := staticFS.ReadFile(path.Join(iconDir, entry.Name()))
		if err != nil {
			t.Fatalf("reading %s: %v", entry.Name(), err)
		}
		if got := sha256Hex(content); got != want {
			t.Errorf("%s is not byte for byte the @tabler/icons 3.55.0 file: sha256 %s, want %s", entry.Name(), got, want)
		}
	}
	for name := range upstreamIconSHA256 {
		if !seen[name] {
			t.Errorf("the recorded icon %s has no vendored file", name)
		}
	}
	const row = "| Tabler Icons (outline SVG icons, `@tabler/icons` release 3.55.0) | `tabler-icons/outline/*.svg` | Tabler Icons | MIT |"
	if licences := readEmbeddedAsset(t, "static/vendor/LICENSES.md"); !strings.Contains(licences, row) {
		t.Errorf("LICENSES.md lacks the Tabler Icons row %q", row)
	}
	if iconSetErr != nil {
		t.Fatalf("the vendored icon set does not load: %v", iconSetErr)
	}
	if len(iconSet) != len(upstreamIconSHA256) {
		t.Errorf("the helper loaded %d icons, want %d", len(iconSet), len(upstreamIconSHA256))
	}
}

// referencedIcons returns every icon name the embedded templates and the
// project client scripts reference, each mapped to the files naming it.
func referencedIcons(t *testing.T) map[string][]string {
	t.Helper()
	seen := map[string]map[string]bool{}
	record := func(name, file string) {
		if seen[name] == nil {
			seen[name] = map[string]bool{}
		}
		seen[name][file] = true
	}

	templates, err := fs.Glob(templatesFS, "templates/*.html")
	if err != nil || len(templates) == 0 {
		t.Fatalf("globbing the embedded templates: %v (%d found)", err, len(templates))
	}
	for _, file := range templates {
		content, err := templatesFS.ReadFile(file)
		if err != nil {
			t.Fatalf("reading %s: %v", file, err)
		}
		src := string(content)
		literal := templateIconCallRe.FindAllStringSubmatch(src, -1)
		if all := templateIconAnyCallRe.FindAllString(src, -1); len(all) != len(literal) {
			t.Errorf("%s makes %d icon calls but only %d name their icon with a string literal; every name must be collectable", file, len(all), len(literal))
		}
		for _, m := range literal {
			record(m[1], file)
		}
	}
	for _, file := range projectScripts(t) {
		for _, m := range scriptIconRe.FindAllStringSubmatch(readEmbeddedAsset(t, file), -1) {
			record(m[1], file)
		}
	}

	used := make(map[string][]string, len(seen))
	for name, files := range seen {
		used[name] = sortedKeys(files)
	}
	return used
}

// projectScripts lists the embedded client scripts under static/ outside
// static/vendor/.
func projectScripts(t *testing.T) []string {
	t.Helper()
	var scripts []string
	err := fs.WalkDir(staticFS, "static", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && strings.HasPrefix(name+"/", vendorPrefix) {
			return fs.SkipDir
		}
		if !d.IsDir() && path.Ext(name) == ".js" {
			scripts = append(scripts, name)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking the embedded static assets: %v", err)
	}
	if len(scripts) == 0 {
		t.Fatalf("found no project script; the collection would be vacuous")
	}
	return scripts
}

// TestEmbeddedAssets_EveryIconResolvesAndEveryFileIsReferenced is Acceptance
// Criterion 296's resolution clause: every icon name a template or a project
// script references resolves to a vendored file, and every vendored file is
// referenced.
func TestEmbeddedAssets_EveryIconResolvesAndEveryFileIsReferenced(t *testing.T) {
	used := referencedIcons(t)

	// Falsifiability: the sidebar renders affiliate and the board script names
	// both chevrons; an extraction missing any of them is broken.
	for name, where := range map[string]string{
		"affiliate":                  "templates/layout.html",
		"chevron-right":              "static/sprint-board.js",
		"layout-sidebar-left-expand": "static/graph.js",
	} {
		if files := used[name]; !containsString(files, where) {
			t.Errorf("the extraction did not find %s in %s (found it in %v); it is not reading the sources correctly", name, where, files)
		}
	}

	for _, name := range sortedKeys(used) {
		if _, err := staticFS.ReadFile(path.Join(iconDir, name+".svg")); err != nil {
			t.Errorf("icon %q is referenced by %s but has no vendored file %s/%s.svg",
				name, strings.Join(used[name], ", "), iconDir, name)
		}
	}
	entries, err := fs.ReadDir(staticFS, iconDir)
	if err != nil {
		t.Fatalf("reading %s: %v", iconDir, err)
	}
	for _, entry := range entries {
		name := strings.TrimSuffix(entry.Name(), ".svg")
		if _, ok := used[name]; !ok {
			t.Errorf("%s/%s is vendored but no template or project script references it", iconDir, entry.Name())
		}
	}
}

// TestEmbeddedAssets_ShipNoIconWebfont is Acceptance Criterion 296's webfont
// clause: no template, project script, or static/style.css carries the class ti
// or a ti-<name> class, and the embedded asset set holds no
// tabler-icons.min.css and no icon font file.
func TestEmbeddedAssets_ShipNoIconWebfont(t *testing.T) {
	sources := map[string]string{}
	templates, _ := fs.Glob(templatesFS, "templates/*.html")
	for _, file := range templates {
		content, err := templatesFS.ReadFile(file)
		if err != nil {
			t.Fatalf("reading %s: %v", file, err)
		}
		sources[file] = string(content)
	}
	for _, file := range append(projectScripts(t), "static/style.css") {
		sources[file] = readEmbeddedAsset(t, file)
	}
	for _, file := range sortedKeys(sources) {
		if m := webfontClassRe.FindString(sources[file]); m != "" {
			t.Errorf("%s carries the webfont class %q", file, strings.TrimSpace(m))
		}
	}

	// Falsifiability: the pattern recognises the class in each form it took.
	for _, form := range []string{`<i class="ti ti-map"></i>`, `"ti-chevron-left"`, `.ti-map:before{`, `classList.add('ti')`} {
		if !webfontClassRe.MatchString(form) {
			t.Errorf("the webfont pattern misses %q", form)
		}
	}
	for _, word := range []string{"multi-select", "anti-pattern", "icon-tabler-list", "entities"} {
		if webfontClassRe.MatchString(word) {
			t.Errorf("the webfont pattern wrongly matches %q", word)
		}
	}

	err := fs.WalkDir(staticFS, "static", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		base := path.Base(name)
		if strings.HasPrefix(base, "tabler-icons") {
			t.Errorf("the embedded asset set holds %s", name)
		}
		switch path.Ext(name) {
		case ".woff", ".woff2", ".ttf", ".otf", ".eot":
			if !strings.HasPrefix(name, "static/vendor/inter/files/") {
				t.Errorf("the embedded asset set holds the font file %s, which is not the Inter font", name)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking the embedded static assets: %v", err)
	}
}

// svgAttrs decodes one SVG document and returns its root attributes in order
// and the canonical sequence of its child tokens.
func svgAttrs(t *testing.T, doc string) ([]xml.Attr, []string) {
	t.Helper()
	dec := xml.NewDecoder(strings.NewReader(doc))
	var (
		root     []xml.Attr
		children []string
		depth    int
	)
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("decoding %q: %v", doc, err)
		}
		switch tk := tok.(type) {
		case xml.StartElement:
			if depth == 0 {
				root = tk.Attr
			} else {
				var b strings.Builder
				b.WriteString("<" + tk.Name.Local)
				for _, a := range tk.Attr {
					b.WriteString(" " + a.Name.Local + "=" + a.Value)
				}
				children = append(children, b.String())
			}
			depth++
		case xml.EndElement:
			depth--
			if depth > 0 {
				children = append(children, "</"+tk.Name.Local)
			}
		}
	}
	return root, children
}

// TestIconHelper_PreservesTheFileAndAddsClassesAndAriaHidden checks the Output
// clause of rule 23 against the vendored file itself: every attribute and child
// of the file is preserved, the call site's classes follow the file's own,
// aria-hidden="true" is added, and the hidden token becomes the boolean hidden
// attribute and never a class.
func TestIconHelper_PreservesTheFileAndAddsClassesAndAriaHidden(t *testing.T) {
	file := readEmbeddedAsset(t, path.Join(iconDir, "calendar.svg"))
	fileAttrs, fileChildren := svgAttrs(t, file)

	for _, tc := range []struct {
		extra      []string
		wantClass  string
		wantHidden bool
	}{
		{nil, "icon icon-tabler icons-tabler-outline icon-tabler-calendar", false},
		{[]string{"me-1"}, "icon icon-tabler icons-tabler-outline icon-tabler-calendar me-1", false},
		{[]string{"me-1 text-secondary", "d-none"}, "icon icon-tabler icons-tabler-outline icon-tabler-calendar me-1 text-secondary d-none", false},
		{[]string{"hidden"}, "icon icon-tabler icons-tabler-outline icon-tabler-calendar", true},
		{[]string{"me-1", "hidden"}, "icon icon-tabler icons-tabler-outline icon-tabler-calendar me-1", true},
		{[]string{"hidden me-2"}, "icon icon-tabler icons-tabler-outline icon-tabler-calendar me-2", true},
	} {
		out := requireIcon(t, "calendar", tc.extra...)
		if !strings.HasPrefix(out, "<svg ") || !strings.HasSuffix(out, "</svg>") {
			t.Errorf("icon(calendar, %q) is not one <svg> element: %q", tc.extra, out)
			continue
		}
		open := svgOpenRe.FindString(out)
		if strings.Contains(open, `hidden"`) && !strings.Contains(open, `aria-hidden="true"`) {
			t.Errorf("icon(calendar, %q): unexpected hidden value in %q", tc.extra, open)
		}
		if got := regexp.MustCompile(`(?:^|\s)hidden(?:\s|>|$)`).MatchString(open); got != tc.wantHidden {
			t.Errorf("icon(calendar, %q): boolean hidden attribute present = %v, want %v, in %q", tc.extra, got, tc.wantHidden, open)
		}
		// The XML decoder needs a value on the boolean attribute.
		attrs, children := svgAttrs(t, strings.Replace(out, " hidden>", ` hidden="">`, 1))
		got := map[string]string{}
		for _, a := range attrs {
			if _, dup := got[a.Name.Local]; dup {
				t.Errorf("icon(calendar, %q) repeats the attribute %s", tc.extra, a.Name.Local)
			}
			got[a.Name.Local] = a.Value
		}
		for _, a := range fileAttrs {
			want := a.Value
			if a.Name.Local == "class" {
				want = tc.wantClass
			}
			if got[a.Name.Local] != want {
				t.Errorf("icon(calendar, %q): attribute %s = %q, want %q", tc.extra, a.Name.Local, got[a.Name.Local], want)
			}
		}
		if got["aria-hidden"] != "true" {
			t.Errorf("icon(calendar, %q) does not carry aria-hidden=\"true\"", tc.extra)
		}
		if strings.Contains(" "+got["class"]+" ", " hidden ") {
			t.Errorf("icon(calendar, %q) carries a hidden class: %q", tc.extra, got["class"])
		}
		wantCount := len(fileAttrs) + 1
		if tc.wantHidden {
			wantCount++
		}
		if len(attrs) != wantCount {
			t.Errorf("icon(calendar, %q) carries %d attributes, want the file's %d plus aria-hidden (and hidden): %q", tc.extra, len(attrs), len(fileAttrs), open)
		}
		if strings.Join(children, "|") != strings.Join(fileChildren, "|") {
			t.Errorf("icon(calendar, %q) children differ from the file:\n got %q\nwant %q", tc.extra, children, fileChildren)
		}
	}

	// The specification's own examples, verbatim.
	if open := svgOpenRe.FindString(requireIcon(t, "calendar", "me-1")); !strings.Contains(open,
		`class="icon icon-tabler icons-tabler-outline icon-tabler-calendar me-1" aria-hidden="true">`) {
		t.Errorf("{{icon \"calendar\" \"me-1\"}} opens with %q", open)
	}
	if open := svgOpenRe.FindString(requireIcon(t, "chevron-right", "hidden")); !strings.Contains(open,
		`class="icon icon-tabler icons-tabler-outline icon-tabler-chevron-right" aria-hidden="true" hidden>`) {
		t.Errorf("{{icon \"chevron-right\" \"hidden\"}} opens with %q", open)
	}
}

// TestIconHelper_RefusesWhatItCannotRender proves every error branch: an
// unknown name, a name shaped as a path, a repeated hidden token, and an extra
// argument that is not a class token.
func TestIconHelper_RefusesWhatItCannotRender(t *testing.T) {
	for _, tc := range []struct {
		name  string
		extra []string
		want  error
		why   string
	}{
		{"affiliate-off", nil, errUnknownIcon, "a name with no vendored file"},
		{"", nil, errUnknownIcon, "an empty name"},
		{"../outline/map", nil, errUnknownIcon, "a name shaped as a path"},
		{"Map", nil, errUnknownIcon, "a name in another case"},
		{"map", []string{"hidden", "hidden"}, errIconArgument, "the hidden token twice"},
		{"map", []string{"hidden me-1 hidden"}, errIconArgument, "the hidden token twice in one argument"},
		{"map", []string{`me-1" onload="alert(1)`}, errIconArgument, "an argument that breaks out of the class attribute"},
		{"map", []string{"<script>"}, errIconArgument, "markup as a class"},
		{"map", []string{"text:red"}, errIconArgument, "a class token with a punctuation character"},
	} {
		out, err := icon(tc.name, tc.extra...)
		switch {
		case err == nil:
			t.Errorf("icon(%q, %q) (%s) rendered %q instead of failing", tc.name, tc.extra, tc.why, out)
		case !errors.Is(err, tc.want):
			t.Errorf("icon(%q, %q) (%s) failed with %v, want %v", tc.name, tc.extra, tc.why, err, tc.want)
		case out != "":
			t.Errorf("icon(%q, %q) (%s) returned markup alongside its error: %q", tc.name, tc.extra, tc.why, out)
		}
	}

	// A vendored file outside the accepted shape is refused when the set loads.
	for content, why := range map[string]string{
		`<svg xmlns="http://www.w3.org/2000/svg" class="icon icon-tabler icons-tabler-outline icon-tabler-probe"><script>alert(1)</script></svg>`:     "a script child",
		`<svg xmlns="http://www.w3.org/2000/svg" class="icon icon-tabler icons-tabler-outline icon-tabler-probe" onload="x()"><path d="M0 0"/></svg>`: "an event-handler attribute",
		`<svg xmlns="http://www.w3.org/2000/svg" class="something-else"><path d="M0 0"/></svg>`:                                                       "a class other than the upstream four",
		`<svg xmlns="http://www.w3.org/2000/svg" class="icon icon-tabler icons-tabler-outline icon-tabler-probe" aria-hidden="true"><path/></svg>`:    "an attribute the helper adds",
		`<svg class="icon icon-tabler icons-tabler-outline icon-tabler-probe"><path d="M0 0"></svg>`:                                                  "malformed XML",
		`<svg xmlns="http://www.w3.org/2000/svg" class="icon icon-tabler icons-tabler-outline icon-tabler-probe"/>`:                                   "no children",
	} {
		if _, err := parseVendoredIcon("probe", []byte(content)); !errors.Is(err, errMalformedIcon) {
			t.Errorf("a vendored file with %s parsed with %v, want %v", why, err, errMalformedIcon)
		}
	}
	if _, err := parseVendoredIcon("probe", []byte(`<svg xmlns="http://www.w3.org/2000/svg" class="icon icon-tabler icons-tabler-outline icon-tabler-probe"><path d="M0 0"/></svg>`)); err != nil {
		t.Errorf("a well-formed probe file was refused: %v", err)
	}
}

// TestIconHelper_UnknownNameFailsTheTemplateAndProducesNoPage is Acceptance
// Criterion 296's last clause: executing a template that calls the icon helper
// with a name that has no vendored file fails, and the page handler answers
// with a server error and none of the page's markup.
func TestIconHelper_UnknownNameFailsTheTemplateAndProducesNoPage(t *testing.T) {
	const probe = `{{define "icon-probe"}}<p data-role="icon-probe">before the icon</p>{{icon "affiliate-off"}}{{end}}`
	set, err := template.New("").Funcs(templateFuncs()).ParseFS(templatesFS, "templates/*.html")
	if err != nil {
		t.Fatalf("parsing the templates: %v", err)
	}
	if _, err := set.Parse(probe); err != nil {
		t.Fatalf("parsing the probe: %v", err)
	}
	if _, err := set.Parse(`{{define "icon-control"}}{{icon "affiliate"}}{{end}}`); err != nil {
		t.Fatalf("parsing the control: %v", err)
	}
	var buf bytes.Buffer
	err = set.ExecuteTemplate(&buf, "icon-probe", nil)
	if err == nil || !strings.Contains(err.Error(), "affiliate-off") {
		t.Fatalf("executing a template with an unknown icon returned %v, want a template execution error naming the icon", err)
	}

	// The same failure through the page renderer: no 200 and no page.
	saved := pageTemplates
	pageTemplates = set
	defer func() { pageTemplates = saved }()
	rec := httptest.NewRecorder()
	renderHTML(rec, httptest.NewRequest(http.MethodGet, "/", nil), "icon-probe", nil)
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("rendering the probe answered %d, want 500", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "icon-probe") {
		t.Errorf("rendering the probe wrote part of the page: %q", rec.Body.String())
	}

	// Control: the same probe with a vendored name renders.
	buf.Reset()
	if err := set.ExecuteTemplate(&buf, "icon-control", nil); err != nil || !strings.Contains(buf.String(), "icon-tabler-affiliate") {
		t.Errorf("the control with a vendored name did not render (%v): %q", err, buf.String())
	}
}

// TestPages_EveryIconIsAnInlineDecorativeSVG is Acceptance Criterion 296's
// served-HTML clause, on every page: each icon is an inline <svg> whose class
// begins with the file's four classes and holds no hidden class, which carries
// aria-hidden="true"; an icon rendered with the hidden token carries the
// boolean hidden attribute; and no page carries an <i> icon or links an icon
// stylesheet.
func TestPages_EveryIconIsAnInlineDecorativeSVG(t *testing.T) {
	t.Setenv("HOME", shortHome(t))
	name := seedRoadmap(t, "platform-core")
	seedRoadmapWithAudit(t, name, 3)
	mux := buildMux()

	classRe := regexp.MustCompile(`\bclass="([^"]*)"`)
	booleanHiddenRe := regexp.MustCompile(`\shidden(?:\s|>)`)
	hiddenServed := map[string]int{}
	total := 0
	for _, page := range allPagePaths(name) {
		body := servePage(t, mux, page)
		if strings.Contains(body, "tabler-icons") || regexp.MustCompile(`<i\b`).MatchString(body) {
			t.Errorf("page %s links the icon stylesheet or carries an <i> element", page)
		}
		opens := svgOpenRe.FindAllString(body, -1)
		if len(opens) == 0 {
			t.Errorf("page %s renders no inline icon; the sidebar or the header renders at least one", page)
		}
		for _, open := range opens {
			total++
			m := classRe.FindStringSubmatch(open)
			if m == nil {
				t.Errorf("page %s: an <svg> carries no class: %q", page, open)
				continue
			}
			classes := strings.Fields(m[1])
			if len(classes) < 4 || strings.Join(classes[:3], " ") != "icon icon-tabler icons-tabler-outline" ||
				!strings.HasPrefix(classes[3], "icon-tabler-") {
				t.Errorf("page %s: an <svg> class does not begin with the file's four classes: %q", page, m[1])
				continue
			}
			if containsString(classes, "hidden") {
				t.Errorf("page %s: an icon carries a hidden class: %q", page, open)
			}
			if !strings.Contains(open, `aria-hidden="true"`) {
				t.Errorf("page %s: an icon lacks aria-hidden=\"true\": %q", page, open)
			}
			if booleanHiddenRe.MatchString(open) {
				hiddenServed[strings.TrimPrefix(classes[3], "icon-tabler-")]++
			}
		}
	}
	if total == 0 {
		t.Fatalf("no page rendered an icon; the sweep is vacuous")
	}
	// The icons the templates render with the hidden token are exactly the
	// collapsed-state icons of the two toggles.
	for _, want := range []string{"chevron-right", "layout-sidebar-left-expand"} {
		if hiddenServed[want] == 0 {
			t.Errorf("no page serves the %s icon with the hidden attribute; served hidden: %v", want, hiddenServed)
		}
	}
	for got := range hiddenServed {
		if got != "chevron-right" && got != "layout-sidebar-left-expand" {
			t.Errorf("the %s icon is served with the hidden attribute, which no template asks for", got)
		}
	}
}

// sortedKeys returns the keys of m in a deterministic order, so failure
// messages read the same on every run.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// iconHTML renders an icon through the helper for a package-level expected
// fragment, panicking where requireIcon would fail the test: a fragment that
// cannot be built leaves every test using it meaningless.
func iconHTML(name string, extra ...string) string {
	out, err := icon(name, extra...)
	if err != nil {
		panic("iconHTML: " + err.Error())
	}
	return string(out)
}

// vendoredIconClasses returns every class a vendored Tabler Icons file
// carries. They are the upstream file's own classes, so the class-fidelity
// guards accept them although no stylesheet defines most of them.
func vendoredIconClasses(t *testing.T) map[string]bool {
	t.Helper()
	entries, err := fs.ReadDir(staticFS, iconDir)
	if err != nil {
		t.Fatalf("reading %s: %v", iconDir, err)
	}
	classes := map[string]bool{}
	for _, entry := range entries {
		attrs, _ := svgAttrs(t, readEmbeddedAsset(t, path.Join(iconDir, entry.Name())))
		for _, a := range attrs {
			if a.Name.Local == "class" {
				for _, c := range strings.Fields(a.Value) {
					classes[c] = true
				}
			}
		}
	}
	if !classes["icon-tabler-affiliate"] || !classes["icons-tabler-outline"] {
		t.Fatalf("the vendored icon classes were not read: %v", classes)
	}
	return classes
}

// TestPages_IconsInButtonsCarryNoSpacingUtility is the guard of SPEC/WEB.md
// § UI Framework, rule 23 (Colour and size): an icon that is a direct child of
// a .btn carries no spacing utility, because the vendored `.btn .icon` rule
// spaces it from the button's text, as Tabler's own button markup does. It is
// checked on every page and on the template sources, and an icon outside a
// button keeps its spacing utility.
func TestPages_IconsInButtonsCarryNoSpacingUtility(t *testing.T) {
	t.Setenv("HOME", shortHome(t))
	name := seedRoadmap(t, "platform-core")
	seedRoadmapWithAudit(t, name, 3)
	mux := buildMux()

	// A .btn element's opening tag followed, through whitespace only, by an
	// inline icon; the icon's class attribute is captured.
	btnIconRe := regexp.MustCompile(`<(?:a|button)\b[^>]*\bclass="(?:[^"]* )?btn(?: [^"]*)?"[^>]*>\s*<svg\b[^>]*\bclass="([^"]*)"`)
	spacingRe := regexp.MustCompile(`^-?[mp][setbxy]?-(?:\d+|auto|n\d+)$|^[mp][setbxy]?-(?:sm|md|lg|xl|xxl)-`)
	// violations returns how many icons sit inside a .btn and the spacing
	// utilities any of them carries.
	violations := func(markup string) (int, []string) {
		var bad []string
		matches := btnIconRe.FindAllStringSubmatch(markup, -1)
		for _, m := range matches {
			for _, class := range strings.Fields(m[1]) {
				if spacingRe.MatchString(class) {
					bad = append(bad, class)
				}
			}
		}
		return len(matches), bad
	}

	inButtons := 0
	for _, page := range allPagePaths(name) {
		n, bad := violations(servePage(t, mux, page))
		inButtons += n
		if len(bad) > 0 {
			t.Errorf("page %s: icons inside a .btn carry the spacing utilities %v", page, bad)
		}
	}
	// The Dashboard, Knowledge graph, both back links, and the Search button.
	if inButtons < 5 {
		t.Errorf("found %d icons inside a .btn across the pages, want at least 5; the extraction is not reading the markup", inButtons)
	}

	templates, _ := fs.Glob(templatesFS, "templates/*.html")
	btnCallRe := regexp.MustCompile(`<(?:a|button)\b[^>]*\bclass="(?:[^"]* )?btn(?: [^"]*)?"[^>]*>\s*\{\{-?\s*icon\s+"[^"]*"((?:\s+"[^"]*")*)`)
	for _, file := range templates {
		content, err := templatesFS.ReadFile(file)
		if err != nil {
			t.Fatalf("reading %s: %v", file, err)
		}
		for _, m := range btnCallRe.FindAllStringSubmatch(string(content), -1) {
			for _, class := range strings.Fields(strings.ReplaceAll(m[1], `"`, " ")) {
				if spacingRe.MatchString(class) {
					t.Errorf("%s: an icon call inside a .btn passes the spacing utility %q", file, class)
				}
			}
		}
	}

	// Falsifiability: the detector flags the markup the buttons carried before,
	// and an icon outside a button keeps its utility.
	if n, bad := violations(`<a class="btn btn-primary" href="/x">` + iconHTML("layout-dashboard", "me-1") + `Dashboard</a>`); n != 1 || len(bad) != 1 {
		t.Errorf("the detector did not flag the retired button markup: %d icons, utilities %v", n, bad)
	}
	if !spacingRe.MatchString("me-1") || spacingRe.MatchString("icon-tabler-message") || spacingRe.MatchString("text-secondary") {
		t.Errorf("the spacing pattern misclassifies a class")
	}
	if body := servePage(t, mux, "/roadmaps/"+name+"/tasks"); !strings.Contains(body, iconHTML("calendar", "me-1")) {
		t.Errorf("the tasks list's calendar icon, which is not in a button, lost its me-1")
	}
}
