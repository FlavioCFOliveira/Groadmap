package commands

// Product tests for SPEC/GRAPH.md § Node Key Uniqueness and its acceptance
// criterion 31, written for rmp task #310.
//
// THE CONDITION THEY CHASE. Nothing in the product holds a node's `key` unique:
// no constraint exists (the five graph subcommands reject DDL), a node's
// identity in the store is an internal uint64 rather than its key, and keys are
// compared only inside the caller's own Cypher, byte for byte. Two Unicode
// normalisations of one key — visually identical, one precomposed and one
// decomposed — are therefore two nodes, and `MATCH (n {key:'...'})` binds
// whichever spelling the caller happened to write. A duplicate audit that
// groups on the STORED BYTES shows such a pair as two groups of one, so the
// violation is invisible to it. The specification keeps the invariant a
// convention and publishes a two-step audit that detects a breach after the
// fact, normalising for COMPARISON only and storing the caller's bytes
// unchanged.
//
// WHAT THIS FILE GUARDS. The audit query that § Auditing the convention
// publishes as step 1, held to the engine that has to run it. The query is not
// transcribed here: it is parsed out of SPEC/GRAPH.md at test time and then
// run — through the real guard rail, and against a real GoGraph store holding
// the witness pair — so a query edited into something the engine refuses, or
// into something that no longer reports every keyed node, fails here rather
// than at the moment somebody needs the audit. Step 2, the comparison under
// NFC, is driven end to end through internal/graphkeys over the rows step 1
// returns.
//
// Every region the tests need is located by its heading and is fatal when it
// cannot be found, so a renamed or restructured section produces a red test
// rather than a gate that quietly measures nothing.

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/FlavioCFOliveira/GoGraph/cypher"
	"github.com/FlavioCFOliveira/GoGraph/cypher/expr"
	"github.com/FlavioCFOliveira/GoGraph/store/recovery"
	"github.com/FlavioCFOliveira/GoGraph/store/txn"
	"github.com/FlavioCFOliveira/GoGraph/store/wal"

	"github.com/FlavioCFOliveira/Groadmap/internal/graphkeys"
	"github.com/FlavioCFOliveira/Groadmap/internal/graphstore"
)

const (
	// keyUniquenessHeading is the SPEC/GRAPH.md section that is canonical for
	// node-key uniqueness and that carries the published audit.
	keyUniquenessHeading = "### Node Key Uniqueness"

	// auditSubheading is the subsection of keyUniquenessHeading that publishes
	// the audit's first step as a runnable query.
	auditSubheading = "#### Auditing the convention"
)

// ==================== READING THE SPECIFICATION ====================

// mdHeading matches an ATX heading and captures its level and its text.
var mdHeading = regexp.MustCompile(`(?m)^(#{1,6}) +(.+?) *$`)

// specSection is one located section of SPEC/GRAPH.md.
type specSection struct {
	heading string
	level   int
	body    string
	line    int
}

// readGraphSpecSections splits SPEC/GRAPH.md into its sections, each running
// from its own heading to the next heading of the same level or shallower.
//
// It fails the test rather than returning an error: a specification this gate
// cannot parse is a broken gate, not a passing one.
func readGraphSpecSections(t *testing.T) []specSection {
	t.Helper()

	raw, err := os.ReadFile(graphSpecPath)
	if err != nil {
		t.Fatalf("read %s: %v", graphSpecPath, err)
	}
	text := string(raw)
	lines := strings.Split(text, "\n")

	type start struct {
		heading string
		level   int
		at      int
	}
	var starts []start
	inFence := false
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		m := mdHeading.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		starts = append(starts, start{heading: m[2], level: len(m[1]), at: i})
	}
	if len(starts) == 0 {
		t.Fatalf("%s yielded no headings; the gate parses nothing and would pass vacuously", graphSpecPath)
	}

	sections := make([]specSection, 0, len(starts))
	for i, s := range starts {
		end := len(lines)
		for j := i + 1; j < len(starts); j++ {
			if starts[j].level <= s.level {
				end = starts[j].at
				break
			}
		}
		sections = append(sections, specSection{
			heading: s.heading,
			level:   s.level,
			body:    strings.Join(lines[s.at:end], "\n"),
			line:    s.at + 1,
		})
	}
	return sections
}

// ==================== THE PUBLISHED AUDIT QUERY ====================

// cypherFences extracts the fenced Cypher blocks of a section.
func cypherFences(body string) []string {
	var out []string
	lines := strings.Split(body, "\n")
	for i := 0; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) != "```cypher" {
			continue
		}
		var block []string
		for j := i + 1; j < len(lines); j++ {
			if strings.TrimSpace(lines[j]) == "```" {
				out = append(out, strings.Join(block, "\n"))
				i = j
				break
			}
			block = append(block, lines[j])
		}
	}
	return out
}

// readAuditQuery returns the single Cypher query § Auditing the convention
// findSpecSection returns the section of sections whose full ATX heading line
// is heading, failing the test when there is none or more than one.
func findSpecSection(t *testing.T, sections []specSection, heading string) specSection {
	t.Helper()

	var found []specSection
	for _, s := range sections {
		if strings.Repeat("#", s.level)+" "+s.heading == heading {
			found = append(found, s)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%s contains %d sections headed %q, want exactly 1; the tests have lost the text they read",
			graphSpecPath, len(found), heading)
	}
	return found[0]
}

// readAuditQuery returns the single Cypher query § Auditing the convention
// publishes as step 1 of the audit. The subsection must sit inside
// § Node Key Uniqueness, so a query moved elsewhere fails rather than being
// read from the wrong place.
func readAuditQuery(t *testing.T) string {
	t.Helper()

	sections := readGraphSpecSections(t)
	canonical := findSpecSection(t, sections, keyUniquenessHeading)
	audit := findSpecSection(t, sections, auditSubheading)

	if audit.line <= canonical.line || !strings.Contains(canonical.body, auditSubheading) {
		t.Fatalf("%s § %s (line %d) is no longer inside § %s (line %d)",
			graphSpecPath, audit.heading, audit.line, canonical.heading, canonical.line)
	}

	fences := cypherFences(audit.body)
	if len(fences) != 1 {
		t.Fatalf("%s § %s publishes %d Cypher blocks; the tests expect the one step-1 query",
			graphSpecPath, audit.heading, len(fences))
	}
	return strings.TrimSpace(fences[0])
}

// TestKeyUniqueness_PublishedAuditQueryRunsAndReturnsEveryKeyedNode runs the
// published query against a real GoGraph store holding the canonical witness of
// the defect: one file path written with a precomposed E-acute and the same path
// written with a decomposed one.
//
// The specification publishes this query as executable, so the gate executes
// it. A RETURN list edited to drop a column, an ORDER BY the engine cannot
// resolve, or a function the engine does not have all fail here.
func TestKeyUniqueness_PublishedAuditQueryRunsAndReturnsEveryKeyedNode(t *testing.T) {
	query := readAuditQuery(t)
	graphDir := seedKeyUniquenessGraph(t)

	cols, rows := runGraphQueryForTest(t, graphDir, query)

	// The columns are step 2's whole input: it groups the keys by NFC form and
	// uses id and labels to name the nodes of a violating group. A query that
	// stopped returning one of them would leave the audit unable to report.
	if want := []string{"id", "labels", "key"}; !equalStrings(cols, want) {
		t.Fatalf("the published audit query returns columns %v; step 2 consumes %v", cols, want)
	}

	keys := make([]string, 0, len(rows))
	for _, row := range rows {
		keys = append(keys, fmt.Sprintf("%v", row[2]))
	}
	sort.Strings(keys)

	for _, want := range []string{keyPrecomposed, keyDecomposed} {
		if !containsString(keys, want) {
			t.Errorf("the published audit query did not return the key %q (returned %q)", want, keys)
		}
	}
	if len(rows) != len(keyUniquenessSeed) {
		t.Errorf("the published audit query returned %d rows for %d keyed nodes; it must return every one, "+
			"since an audit that narrows to a candidate subset can miss a violation",
			len(rows), len(keyUniquenessSeed))
	}
}

// TestKeyUniqueness_ByteWiseAuditIsBlindToTheNormalisationPair is the half of
// acceptance criterion 31 that says WHY a second audit had to be published: the
// duplicate audit the project already runs groups on the stored bytes, so the
// two spellings appear as two groups of one and it reports nothing.
//
// It is asserted rather than assumed, because the entire case for the two-step
// audit rests on it. If a future engine were to group these two together, the
// two-step audit would be redundant and this test would say so.
func TestKeyUniqueness_ByteWiseAuditIsBlindToTheNormalisationPair(t *testing.T) {
	graphDir := seedKeyUniquenessGraph(t)

	const byteWise = "MATCH (n) WHERE n.key IS NOT NULL RETURN n.key AS key, count(*) AS n"
	_, rows := runGraphQueryForTest(t, graphDir, byteWise)

	counts := map[string]string{}
	for _, row := range rows {
		counts[fmt.Sprintf("%v", row[0])] = fmt.Sprintf("%v", row[1])
	}

	for _, spelling := range []string{keyPrecomposed, keyDecomposed} {
		got, ok := counts[spelling]
		if !ok {
			t.Fatalf("the byte-wise duplicate audit did not report the key %q at all", spelling)
		}
		if got != "1" {
			t.Errorf("the byte-wise duplicate audit reports %q %s times; the case for the two-step audit is that "+
				"it reports each spelling once and so reports no duplicate", spelling, got)
		}
	}
}

// TestKeyUniqueness_EitherSpellingBindsExactlyOneNode is the rest of acceptance
// criterion 31: the stored key is byte-for-byte what the caller supplied, and an
// unlabelled MATCH on either spelling binds that one node and never both.
//
// This is the product behaviour the convention is stated against. It is pinned
// so that a future change which started normalising a key on the way in — the
// option the owner declined — cannot land unnoticed.
func TestKeyUniqueness_EitherSpellingBindsExactlyOneNode(t *testing.T) {
	graphDir := seedKeyUniquenessGraph(t)

	if keyPrecomposed == keyDecomposed {
		t.Fatalf("the two witness spellings are the same string; the test would prove nothing")
	}

	for _, spelling := range []string{keyPrecomposed, keyDecomposed} {
		query := fmt.Sprintf("MATCH (n {key:'%s'}) RETURN n.key AS key", spelling)
		_, rows := runGraphQueryForTest(t, graphDir, query)

		if len(rows) != 1 {
			t.Errorf("MATCH on %q bound %d nodes; the specification states it binds exactly one",
				spelling, len(rows))
			continue
		}
		if got := fmt.Sprintf("%v", rows[0][0]); got != spelling {
			t.Errorf("MATCH on %q bound a node whose stored key is %q; the stored key must be the bytes supplied",
				spelling, got)
		}
	}
}

// TestKeyUniqueness_TheTwoStepAuditReportsTheViolationEndToEnd is the audit run
// whole: the query SPEC/GRAPH.md publishes as step 1, executed against a real
// store, its rows handed to step 2 exactly as a caller would hand them over.
//
// Each step is tested on its own — the query here, the grouping in
// internal/graphkeys — and neither of those proves they compose. This does. It is
// what makes the specification's audit executable rather than described: if the
// published RETURN list and the columns step 2 resolves ever stop lining up, the
// audit silently stops being runnable, and nothing else would notice.
func TestKeyUniqueness_TheTwoStepAuditReportsTheViolationEndToEnd(t *testing.T) {
	query := readAuditQuery(t)
	graphDir := seedKeyUniquenessGraph(t)

	cols, rows := runGraphQueryForTest(t, graphDir, query)

	audited, err := graphkeys.RowsFrom(cols, rows)
	if err != nil {
		t.Fatalf("step 2 cannot read what step 1 returned: %v", err)
	}
	if len(audited) != len(keyUniquenessSeed) {
		t.Fatalf("step 2 received %d rows for %d keyed nodes", len(audited), len(keyUniquenessSeed))
	}

	violations := graphkeys.Audit(audited)
	if len(violations) != 1 {
		t.Fatalf("the two-step audit reported %d violations on the witness graph; want exactly the one pair: %+v",
			len(violations), violations)
	}

	v := violations[0]
	if v.Kind != graphkeys.KindNormalisation {
		t.Errorf("the reported violation is %v; the pair differs in normalisation, not in bytes alone", v.Kind)
	}
	for _, want := range []string{keyPrecomposed, keyDecomposed} {
		if !containsString(v.Spellings, want) {
			t.Errorf("the reported violation does not name the stored spelling %q (named %q)", want, v.Spellings)
		}
	}
	// The audit must name the nodes, which is what the id and labels columns of
	// step 1 are returned for.
	if len(v.Rows) != 2 {
		t.Fatalf("the violation names %d nodes; both must be named", len(v.Rows))
	}
	for _, r := range v.Rows {
		if len(r.Labels) == 0 {
			t.Errorf("the violation names node %d with no labels; step 1 returns them so a report can identify it", r.ID)
		}
	}

	// The same audit reports nothing on a graph whose keys are all distinct under
	// NFC, which acceptance criterion 31 requires and which is what stops the
	// audit from being one that reports everything.
	clean := make([]graphkeys.Row, 0, len(audited))
	for _, r := range audited {
		if r.Key == keyDecomposed {
			continue
		}
		clean = append(clean, r)
	}
	if got := graphkeys.Audit(clean); len(got) != 0 {
		t.Errorf("the audit reported %d violations on a graph whose keys are all distinct under NFC: %+v", len(got), got)
	}
}

// ==================== THE WITNESS GRAPH ====================

// The canonical witness of the defect: one repository-relative path spelled two
// ways that Unicode calls the same text. They render identically and differ in
// bytes, which is the whole of the condition.
const (
	// keyPrecomposed carries U+00C9 LATIN CAPITAL LETTER E WITH ACUTE.
	keyPrecomposed = "docs/CAFÉ.md"
	// keyDecomposed carries U+0045 U+0301, E followed by COMBINING ACUTE ACCENT.
	keyDecomposed = "docs/CAFÉ.md"
)

// keyUniquenessSeed is the witness graph: the two spellings of one path, plus
// three ordinary ASCII keys so the audit query is exercised over a graph that
// is mostly well-behaved, exactly as the project's own is.
var keyUniquenessSeed = []string{
	"CREATE (:Doc {key:'" + keyPrecomposed + "'})",
	"CREATE (:Doc {key:'" + keyDecomposed + "'})",
	"CREATE (:Spec {key:'SPEC/GRAPH.md'})",
	"CREATE (:CodeFile {key:'internal/commands/graph.go'})",
	"CREATE (:Component {key:'internal/graphlock'})",
}

// seedKeyUniquenessGraph builds the witness graph in a temporary directory.
//
// It never touches ~/.roadmaps: the store is opened directly at a t.TempDir()
// path, so the gate cannot disturb a real roadmap's graph.
func seedKeyUniquenessGraph(t *testing.T) string {
	t.Helper()

	graphDir := filepath.Join(t.TempDir(), "graph")
	if err := os.MkdirAll(graphDir, 0o700); err != nil {
		t.Fatalf("creating the witness graph directory: %v", err)
	}
	for _, q := range keyUniquenessSeed {
		writeKeyUniquenessTx(t, graphDir, q)
	}
	return graphDir
}

// writeKeyUniquenessTx commits one seed query against the store at graphDir.
func writeKeyUniquenessTx(t *testing.T, graphDir, query string) {
	t.Helper()

	res, err := recovery.Open[string, float64](graphDir, graphstore.RecoveryOptions())
	if err != nil {
		t.Fatalf("opening the witness graph for seeding: %v", err)
	}
	w, err := wal.Open(filepath.Join(graphDir, "wal"))
	if err != nil {
		t.Fatalf("opening the witness graph WAL: %v", err)
	}
	defer w.Close() //nolint:errcheck // test cleanup

	store := txn.NewStoreWithOptions[string, float64](res.Graph, w, txn.Options[string, float64]{
		Codec:       txn.NewStringCodec(),
		WeightCodec: txn.NewFloat64WeightCodec(),
	})
	result, err := cypher.NewEngineWithStore(store).RunInTx(context.Background(), query, nil)
	if err != nil {
		t.Fatalf("seeding %q: %v", query, err)
	}
	for result.Next() { //nolint:revive // drain so the transaction may commit
	}
	if err := result.Close(); err != nil {
		t.Fatalf("committing the seed %q: %v", query, err)
	}
}

// runGraphQueryForTest executes a read query against the WITNESS graph — a store
// of this test's own, outside any roadmap — and returns its columns and rows with
// every value mapped by serializeValue, the CLI's own value mapping.
//
// # Why the witness store is opened directly, and why that is not a shortcut
//
// The subject of every test that calls this is the QUERY that SPEC/GRAPH.md
// § Auditing the convention publishes for the key-uniqueness audit: whether it
// reports every keyed node, and whether the byte-wise form is blind to a pair
// that differs only in Unicode normalisation form. That is a property of the Cypher
// and of the engine, not of any surface, and the witness graph is deliberately
// not a roadmap's: it holds a defect on purpose, and putting it inside a roadmap
// would make it reachable from the rest of the suite.
//
// It used to call the command's serializeGraphResult, which walked an engine
// result into the published envelope. That function is gone with the store open
// it served: the CLI now assembles the same envelope from a PROTOCOL result, in
// runOnGraphServer, and there is no engine result on that path to hand it. What
// survives unchanged is the part that matters here and the part
// SPEC/DATA_FORMATS.md § One Realisation of the Mapping fixes — serializeValue,
// through which every value the CLI publishes passes — so the cells below are the
// cells the command would print. The envelope around them is assembled here, and
// the tests below assert columns and cells rather than bytes.
func runGraphQueryForTest(t *testing.T, graphDir, query string) ([]string, [][]any) {
	t.Helper()

	res, err := recovery.Open[string, float64](graphDir, graphstore.RecoveryOptions())
	if err != nil {
		t.Fatalf("opening the witness graph: %v", err)
	}
	result, err := cypher.NewEngine(res.Graph).RunInTx(context.Background(), query, nil)
	if err != nil {
		t.Fatalf("running %q against the witness graph: %v", query, err)
	}

	cols := result.Columns()
	if cols == nil {
		cols = []string{}
	}
	rows := [][]any{}
	for result.Next() {
		rec := result.Record()
		row := make([]any, len(cols))
		for i, col := range cols {
			raw := rec[col]
			if v, ok := raw.(expr.Value); ok {
				row[i] = serializeValue(v)
			} else {
				row[i] = raw
			}
		}
		rows = append(rows, row)
	}
	if err := result.Err(); err != nil {
		_ = result.Close() //nolint:errcheck // the walk's error is the one that matters
		t.Fatalf("walking the result of %q: %v", query, err)
	}
	if err := result.Close(); err != nil {
		t.Fatalf("closing the result of %q: %v", query, err)
	}
	return cols, rows
}

// equalStrings reports whether two string slices are equal element for element.
func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
