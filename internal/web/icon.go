package web

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"path"
	"regexp"
	"strings"
)

// iconDir is the embedded folder of the vendored Tabler Icons outline SVG
// files, each committed unmodified from the @tabler/icons npm package
// (SPEC/BUILD.md § Vendored Web Assets, rule 9).
const iconDir = "static/vendor/tabler-icons/outline"

// iconHiddenToken is the one extra argument of the icon helper that is not a
// class: it is emitted as the boolean hidden attribute (SPEC/WEB.md § UI
// Framework, rule 23).
const iconHiddenToken = "hidden"

var (
	// iconNameRe is the shape of a Tabler Icons name, as its file is named.
	iconNameRe = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	// iconClassRe is the shape of one extra class token a call site may add.
	iconClassRe = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
	// svgAttrRe matches one double-quoted attribute of the vendored opening
	// tag. The value admits no character that would need escaping in HTML, so
	// the attribute is emitted as the file writes it.
	svgAttrRe = regexp.MustCompile(`^\s+([A-Za-z_:][-A-Za-z0-9_:.]*)="([^"<>&]*)"`)
	// interTagSpaceRe matches the indentation between two child elements.
	interTagSpaceRe = regexp.MustCompile(`>\s+<`)
)

var (
	// errUnknownIcon reports an icon name that has no vendored file.
	errUnknownIcon = errors.New("icon has no vendored file")
	// errIconArgument reports an extra argument of the icon helper that is
	// neither a class token nor the single hidden token.
	errIconArgument = errors.New("invalid icon helper argument")
	// errMalformedIcon reports a vendored icon file outside the shape the
	// helper accepts.
	errMalformedIcon = errors.New("malformed vendored icon")
)

// svgChildElements are the elements a vendored icon may contain. Anything
// else — a script, a foreignObject, a link — makes the file refuse to load, so
// the markup the helper inserts unescaped can only ever draw shapes.
var svgChildElements = map[string]bool{
	"path": true, "circle": true, "ellipse": true, "line": true,
	"polyline": true, "polygon": true, "rect": true, "g": true,
}

// vendoredIcon is one parsed vendored icon file, split around the end of its
// class attribute value, so the helper appends the call site's classes there
// and adds its own attributes after the file's.
type vendoredIcon struct {
	// head is the opening tag from "<svg" up to the end of the class value.
	head string
	// rest is the closing quote of the class value and every attribute the
	// file writes after it.
	rest string
	// children is the inner markup, with the indentation between elements
	// removed.
	children string
}

// iconSet holds every vendored icon by name. It is parsed once, when the
// package initialises; a malformed file is recorded in iconSetErr and makes
// every icon call fail, so a page never renders a partly-parsed icon set.
var iconSet, iconSetErr = loadIcons(staticFS, iconDir)

// iconFuncMap exposes the icon helper to the page templates.
var iconFuncMap = map[string]any{
	"icon": icon,
}

// loadIcons parses every .svg file of dir in fsys.
func loadIcons(fsys fs.FS, dir string) (map[string]vendoredIcon, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, fmt.Errorf("web: reading the vendored icons: %w", err)
	}
	set := make(map[string]vendoredIcon, len(entries))
	for _, entry := range entries {
		file := entry.Name()
		name, isSVG := strings.CutSuffix(file, ".svg")
		if entry.IsDir() || !isSVG {
			return nil, fmt.Errorf("web: %w: %s/%s is not an SVG file", errMalformedIcon, dir, file)
		}
		content, err := fs.ReadFile(fsys, path.Join(dir, file))
		if err != nil {
			return nil, fmt.Errorf("web: reading the vendored icon %s: %w", file, err)
		}
		parsed, err := parseVendoredIcon(name, content)
		if err != nil {
			return nil, fmt.Errorf("web: vendored icon %s: %w", file, err)
		}
		set[name] = parsed
	}
	return set, nil
}

// parseVendoredIcon parses one vendored Tabler Icons file. It accepts exactly
// the shape the @tabler/icons outline files have — one <svg> element whose
// class attribute is "icon icon-tabler icons-tabler-outline icon-tabler-<name>"
// and whose children are shape elements — and refuses anything else.
func parseVendoredIcon(name string, content []byte) (vendoredIcon, error) {
	if !iconNameRe.MatchString(name) {
		return vendoredIcon{}, fmt.Errorf("%w: %q is not an icon name", errMalformedIcon, name)
	}
	if err := checkIconXML(content); err != nil {
		return vendoredIcon{}, err
	}
	src := strings.TrimSpace(string(content))
	if !strings.HasPrefix(src, "<svg") || !strings.HasSuffix(src, "</svg>") {
		return vendoredIcon{}, fmt.Errorf("%w: the file is not one <svg> element", errMalformedIcon)
	}
	end := strings.IndexByte(src, '>')
	if end < 0 || strings.HasSuffix(src[:end], "/") {
		return vendoredIcon{}, fmt.Errorf("%w: the <svg> element has no children", errMalformedIcon)
	}
	tag := src[len("<svg"):end]
	wantClass := "icon icon-tabler icons-tabler-outline icon-tabler-" + name

	var head, rest strings.Builder
	head.WriteString("<svg")
	seenClass := false
	for {
		m := svgAttrRe.FindStringSubmatchIndex(tag)
		if m == nil {
			break
		}
		attr, value := tag[m[2]:m[3]], tag[m[4]:m[5]]
		tag = tag[m[1]:]
		switch attr {
		case "class":
			if value != wantClass {
				return vendoredIcon{}, fmt.Errorf("%w: the class attribute is %q, want %q", errMalformedIcon, value, wantClass)
			}
			fmt.Fprintf(&head, ` class="%s`, value)
			rest.WriteString(`"`)
			seenClass = true
			continue
		case "aria-hidden", iconHiddenToken:
			return vendoredIcon{}, fmt.Errorf("%w: the file already carries the %s attribute the helper adds", errMalformedIcon, attr)
		}
		out := &head
		if seenClass {
			out = &rest
		}
		fmt.Fprintf(out, ` %s="%s"`, attr, value)
	}
	if strings.TrimSpace(tag) != "" {
		return vendoredIcon{}, fmt.Errorf("%w: the <svg> opening tag holds an unparsed %q", errMalformedIcon, tag)
	}
	if !seenClass {
		return vendoredIcon{}, fmt.Errorf("%w: the <svg> element carries no class attribute", errMalformedIcon)
	}
	children := strings.TrimSpace(src[end+1 : len(src)-len("</svg>")])
	return vendoredIcon{
		head:     head.String(),
		rest:     rest.String(),
		children: interTagSpaceRe.ReplaceAllString(children, "><"),
	}, nil
}

// checkIconXML proves the file is well-formed XML whose root is one svg
// element holding only shape elements, with no event-handler or link
// attribute anywhere.
func checkIconXML(content []byte) error {
	dec := xml.NewDecoder(bytes.NewReader(content))
	depth, roots := 0, 0
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("%w: not well-formed XML: %w", errMalformedIcon, err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch {
			case depth == 0 && t.Name.Local == "svg":
				roots++
			case depth == 0:
				return fmt.Errorf("%w: the root element is <%s>, not <svg>", errMalformedIcon, t.Name.Local)
			case !svgChildElements[t.Name.Local]:
				return fmt.Errorf("%w: the element <%s> is not a shape element", errMalformedIcon, t.Name.Local)
			}
			for _, a := range t.Attr {
				local := strings.ToLower(a.Name.Local)
				if strings.HasPrefix(local, "on") || strings.Contains(local, "href") {
					return fmt.Errorf("%w: the attribute %s is not allowed in an icon", errMalformedIcon, a.Name.Local)
				}
			}
			depth++
		case xml.EndElement:
			depth--
		case xml.ProcInst, xml.Directive:
			return fmt.Errorf("%w: the file carries a processing instruction or directive", errMalformedIcon)
		}
	}
	if roots != 1 {
		return fmt.Errorf("%w: the file holds %d root <svg> elements, want 1", errMalformedIcon, roots)
	}
	return nil
}

// icon is the one template helper that renders a Tabler Icons icon inline
// (SPEC/WEB.md § UI Framework, rule 23). It emits the <svg> element of the
// vendored file static/vendor/tabler-icons/outline/<name>.svg with every
// attribute and child of that file preserved, the call site's extra classes
// appended to the file's class attribute, and aria-hidden="true". Among the
// extra arguments, the token "hidden", at most once, is emitted as the boolean
// hidden attribute instead of a class. A name with no vendored file, an extra
// argument that is not a class token, and a repeated "hidden" are errors, so
// the template's execution fails instead of rendering an empty icon.
func icon(name string, extra ...string) (template.HTML, error) {
	if iconSetErr != nil {
		return "", iconSetErr
	}
	vendored, ok := iconSet[name]
	if !ok {
		return "", fmt.Errorf("%w: icon %q has no file %s/%s.svg", errUnknownIcon, name, iconDir, name)
	}
	var classes strings.Builder
	hidden := false
	for _, arg := range extra {
		for _, token := range strings.Fields(arg) {
			switch {
			case token == iconHiddenToken && hidden:
				return "", fmt.Errorf("%w: icon %q: the %q token is given more than once", errIconArgument, name, iconHiddenToken)
			case token == iconHiddenToken:
				hidden = true
			case iconClassRe.MatchString(token):
				classes.WriteByte(' ')
				classes.WriteString(token)
			default:
				return "", fmt.Errorf("%w: icon %q: %q is not a class name", errIconArgument, name, token)
			}
		}
	}
	var b strings.Builder
	b.Grow(len(vendored.head) + classes.Len() + len(vendored.rest) + len(vendored.children) + 48)
	b.WriteString(vendored.head)
	b.WriteString(classes.String())
	b.WriteString(vendored.rest)
	b.WriteString(` aria-hidden="true"`)
	if hidden {
		b.WriteString(" hidden")
	}
	b.WriteByte('>')
	b.WriteString(vendored.children)
	b.WriteString("</svg>")
	return template.HTML(b.String()), nil // #nosec G203 -- built only from the parsed vendored file (attribute values with no character needing escape, shape-element children) and class tokens restricted to [A-Za-z0-9_-]; no request data reaches it
}
