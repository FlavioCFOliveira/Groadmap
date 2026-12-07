// Mitigation 4 of SPEC/GRAPH.md § Dependency Maturity Risk, for the engine
// upgrade that holds each relationship property once, in the relationship's own
// slot (risk 2, the fourth format change): a store written by the previously
// pinned engine is opened through Groadmap's own open path, which converts it,
// read back by the published measures — node count, relationship count,
// distribution of relationship types, total number of properties carried by
// relationships, and every declared index — written to, folded, reopened, and
// read back again.
//
// # The fixture
//
// testdata/relprop-v0172-store is a real store written by `rmp graph serve`
// built against GoGraph v0.17.2, the engine pinned before v0.18.0. Its log is
// segmented, its control file is at version 1 and its snapshot manifest at
// version 5, so it is in the earlier relationship-property format. It holds nine
// nodes of five labels (Spec 2, Component 3, CodeFile 1, Test 1, Memory 2),
// eleven relationships of five types (CONTAINS 1, DEPENDS_ON 3, IMPLEMENTS 4,
// SEE_ALSO 1, TESTS 2) carrying eighteen properties between them, parallel
// relationships of one type between one ordered pair (IMPLEMENTS and
// DEPENDS_ON), and the index component_key on (:Component).key.
//
// It was generated in two server lifetimes, in an isolated HOME:
//
//  1. `git archive HEAD | tar -x` at the commit that pinned GoGraph v0.17.2
//     (3a58980), and `go build -o rmp0172 ./cmd/rmp` in that tree.
//  2. `rmp0172 roadmap create groadmap`, then `rmp0172 graph serve -r groadmap`;
//     the index, eight nodes and ten relationships written through
//     `rmp0172 graph client`; the server stopped with SIGINT, so its shutdown
//     fold wrote the version-5 snapshot (order 8, size 9).
//  3. A second `rmp0172 graph serve`; one Memory node, two relationships with
//     properties, and a property set on a relationship the snapshot already held,
//     each written through `rmp0172 graph client` in its own transaction and
//     acknowledged; the server killed with SIGKILL before it could fold. That
//     history is in the segmented log beyond the position the snapshot records,
//     so an open must replay it.
//  4. The graph directory copied as it stood, and its content read back by a
//     third `rmp0172 graph serve` over a separate copy: the values recorded
//     below.
//
// It is copied for every test, so no test changes it.
package graphstore

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/FlavioCFOliveira/GoGraph/cypher/expr"
	"github.com/FlavioCFOliveira/GoGraph/store/snapshot"
	"github.com/FlavioCFOliveira/GoGraph/store/wal"
)

// relPropManifestVersion is the snapshot manifest version GoGraph v0.17.2
// stamped, which the fixture carries.
const relPropManifestVersion = 5

// relPropContent is the content mitigation 4 compares for this format change:
// the three measures of the earlier ones, the total number of properties carried
// by relationships, and the declared indexes.
type relPropContent struct {
	graph         graphContent
	relProperties int64
	indexes       []string
}

// recordedRelPropContent is what GoGraph v0.17.2 read back from the fixture when
// it was written.
func recordedRelPropContent() relPropContent {
	return relPropContent{
		graph: graphContent{
			nodes:         9,
			relationships: 11,
			types: map[string]int64{
				"CONTAINS":   1,
				"DEPENDS_ON": 3,
				"IMPLEMENTS": 4,
				"SEE_ALSO":   1,
				"TESTS":      2,
			},
		},
		relProperties: 18,
		indexes:       []string{`component_key NODE ["Component"] ["key"]`},
	}
}

// declaredIndexes lists every index st declares, each as its name, entity type,
// labels or types and properties: what identifies a declared index, without the
// state and implementation columns an engine may report differently.
func declaredIndexes(t *testing.T, st *Store) []string {
	t.Helper()

	const statement = "SHOW INDEXES YIELD name, entityType, labelsOrTypes, properties"
	rows := readRows(t, st, statement)
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		if len(row) != 4 {
			t.Fatalf("%q returned a row of %d columns, want 4", statement, len(row))
		}
		out = append(out, fmt.Sprintf("%s %s %s %s",
			stringOf(t, statement, row[0]), stringOf(t, statement, row[1]), row[2], row[3]))
	}
	slices.Sort(out)
	return out
}

// stringOf returns v as a string, failing the test when it is not one.
func stringOf(t *testing.T, statement string, v expr.Value) string {
	t.Helper()

	s, ok := v.(expr.StringValue)
	if !ok {
		t.Fatalf("%q returned %v (%T), want a string", statement, v, v)
	}
	return string(s)
}

// readRelPropContent measures st by every measure of mitigation 4.
func readRelPropContent(t *testing.T, st *Store) relPropContent {
	t.Helper()

	return relPropContent{
		graph:         readContent(t, st),
		relProperties: readCount(t, st, "MATCH ()-[r]->() RETURN sum(size(keys(r)))"),
		indexes:       declaredIndexes(t, st),
	}
}

// assertRelPropContent fails the test when got differs from want by any measure.
func assertRelPropContent(t *testing.T, when string, want, got relPropContent) {
	t.Helper()

	assertContent(t, when, want.graph, got.graph)
	if got.relProperties != want.relProperties {
		t.Fatalf("%s the store's relationships carry %d properties, want %d", when, got.relProperties, want.relProperties)
	}
	if !slices.Equal(got.indexes, want.indexes) {
		t.Fatalf("%s the store declares the indexes %v, want %v", when, got.indexes, want.indexes)
	}
}

// TestOpen_ReadsAndRewritesAStoreInTheEarlierRelationshipPropertyFormat is
// mitigation 4's empirical check for the adoption of GoGraph v0.18.0: the store
// v0.17.2 wrote is converted by the open — its manifest and control file are at
// the adopted engine's versions once the open returns — and reads back the
// content recorded when it was written, a write against it is read back, the
// fold after it is taken, and the store reopens with the same content.
func TestOpen_ReadsAndRewritesAStoreInTheEarlierRelationshipPropertyFormat(t *testing.T) {
	home, graphDir := newRelPropHome(t)

	if got := manifestVersion(t, graphDir); got != relPropManifestVersion || got >= snapshot.ManifestVersion {
		t.Fatalf("the fixture's snapshot manifest is at version %d, want %d, below the adopted engine's %d: it "+
			"is not the store the previous engine wrote", got, relPropManifestVersion, snapshot.ManifestVersion)
	}
	if ctl, ok, err := InspectLog(graphDir); err != nil || !ok || ctl.Version != wal.ControlVersionLegacy {
		t.Fatalf("the fixture's log reports control=%v version=%d err=%v, want a version-%d control file",
			ok, ctl.Version, err, wal.ControlVersionLegacy)
	}
	if due, err := NeedsBackup(graphDir); err != nil || !due {
		t.Fatalf("NeedsBackup = %v, %v over the fixture, want true, nil", due, err)
	}

	st, err := Open(graphDir)
	if err != nil {
		t.Fatalf("opening the store the previous engine wrote: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() }) //nolint:errcheck // the explicit Close below is the one checked

	if got := manifestVersion(t, graphDir); got != snapshot.ManifestVersion {
		t.Fatalf("after the open the snapshot manifest is at version %d, want %d: the engine converts the "+
			"store before the open returns", got, snapshot.ManifestVersion)
	}
	if converted, err := Converted(graphDir); err != nil || !converted {
		t.Fatalf("Converted = %v, %v after the open, want true, nil", converted, err)
	}

	want := recordedRelPropContent()
	assertRelPropContent(t, "opened by the adopted engine,", want, readRelPropContent(t, st))

	// A parallel relationship carrying properties, of a type the pair already
	// carries, and a node: the write that makes the fold owed.
	commitWrite(t, st, "MATCH (a:Component {key:'internal/graphserve'}), (b:Component {key:'internal/graphstore'}) "+
		"CREATE (a)-[:DEPENDS_ON {via:'NeedsBackup', since:'1.23.0'}]->(b), "+
		"(:Memory {key:'gograph-v0-18-0-adoption', summary:'Each relationship property is held once'})")
	want.graph.nodes++
	want.graph.relationships++
	want.graph.types = maps.Clone(want.graph.types)
	want.graph.types["DEPENDS_ON"]++
	want.relProperties += 2
	assertRelPropContent(t, "after the write,", want, readRelPropContent(t, st))

	ran, err := st.CheckpointIfAppended(engineFold(st))
	if err != nil || !ran {
		t.Fatalf("the fold after the write did not run (ran=%v, err=%v)", ran, err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("closing the store after the fold: %v", err)
	}

	reopened, err := Open(graphDir)
	if err != nil {
		t.Fatalf("reopening the store the adopted engine folded: %v", err)
	}
	t.Cleanup(func() { _ = reopened.Close() }) //nolint:errcheck // a read-only reopen
	assertRelPropContent(t, "reopened after the fold,", want, readRelPropContent(t, reopened))
	if err := reopened.Close(); err != nil {
		t.Fatalf("closing the reopened store: %v", err)
	}
	if due, err := NeedsBackup(graphDir); err != nil || due {
		t.Errorf("NeedsBackup = %v, %v over the converted store, want false, nil", due, err)
	}
	if got := homeEntries(t, home); len(got) != 0 {
		t.Errorf("the roadmap home holds %v; the store lifecycle's own open takes no backup", got)
	}
}
