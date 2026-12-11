// Mitigation 4 of SPEC/GRAPH.md § Dependency Maturity Risk, for the engine
// upgrade that moved the snapshot's edgehandles.bin component to a new format
// version (risk 2, the fifth format change): a store written by the previously
// pinned engine is opened through Groadmap's own open path, read back by the
// published measures — node count, relationship count, distribution of
// relationship types, total number of properties carried by relationships, and
// every declared index — written to, folded, reopened, and read back again.
//
// The change is documented and not detected (SPEC/GRAPH.md § Graph Store Format
// Migration, rules 2 and 12): the snapshot manifest and the write-ahead log keep
// their versions, so the store owes no backup, and production code reads no file
// of the store to tell the component's version apart. This test reads the
// component's version field itself, so that the check observes what the risk
// describes: the component is in the earlier version until the first fold after
// a write, and that fold rewrites it.
//
// # The fixture
//
// testdata/edgehandles-v018-store is a real store written by `rmp graph serve`
// built against GoGraph v0.18.0, the engine pinned before v0.19.0. Its log is
// segmented, its control file and snapshot manifest are at the versions v0.19.0
// still writes, and its snapshot's edgehandles.bin is at format version 4. It
// holds five nodes of four labels (Spec 1, Component 2, Test 1, Memory 1), five
// relationships of three types (DEPENDS_ON 1, IMPLEMENTS 3, TESTS 1) carrying
// nine properties between them, two parallel IMPLEMENTS relationships between
// one ordered pair, and the index component_key on (:Component).key.
//
// It was generated in two server lifetimes, in an isolated HOME:
//
//  1. `git archive d0dc1e2 | tar -x`, the last commit pinning GoGraph v0.18.0,
//     and `go build -o rmp018 ./cmd/rmp` in that tree.
//  2. `rmp018 roadmap create groadmap`, then `rmp018 graph serve -r groadmap`;
//     the index, four nodes and four relationships written through
//     `rmp018 graph client`; the server stopped with SIGINT, so its shutdown
//     fold wrote the snapshot, edgehandles.bin at format version 4 among it.
//  3. A second `rmp018 graph serve`; one Memory node and one IMPLEMENTS
//     relationship carrying two properties, written through `rmp018 graph
//     client` in one transaction and acknowledged; the server killed with
//     SIGKILL before it could fold. That history is in the segmented log beyond
//     the position the snapshot records, so an open must replay it.
//  4. The graph directory copied as it stood, and its content read back by a
//     third `rmp018 graph serve` over a separate copy: the values recorded
//     below.
//
// It is copied for every test, so no test changes it.
package graphstore

import (
	"crypto/sha256"
	"encoding/binary"
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/FlavioCFOliveira/GoGraph/store/snapshot"
	"github.com/FlavioCFOliveira/Groadmap/internal/testenv"
)

// edgeHandlesFixture is the store written by GoGraph v0.18.0, as this package's
// tests reach it.
var edgeHandlesFixture = filepath.Join("testdata", "edgehandles-v018-store")

// The edgehandles.bin format versions this upgrade spans: the one GoGraph
// v0.18.0 wrote, which the fixture carries, and the one GoGraph v0.19.0 writes
// at a fold. The engine keeps both unexported; the values are read from its
// file header documentation (store/snapshot/edgehandles.go).
const (
	previousEdgeHandlesVersion = 4
	adoptedEdgeHandlesVersion  = 5
)

// recordedEdgeHandlesContent is what GoGraph v0.18.0 read back from the fixture
// when it was written.
func recordedEdgeHandlesContent() relPropContent {
	return relPropContent{
		graph: graphContent{
			nodes:         5,
			relationships: 5,
			types: map[string]int64{
				"DEPENDS_ON": 1,
				"IMPLEMENTS": 3,
				"TESTS":      1,
			},
		},
		relProperties: 9,
		indexes:       []string{`component_key NODE ["Component"] ["key"]`},
	}
}

// edgeHandlesFile reads the snapshot's edgehandles.bin under graphDir and
// returns its format version and the digest of its bytes. The header is the
// magic 'SEHD' followed by the format version, each a little-endian uint32;
// test code reads it so that production code never parses a file of the store.
func edgeHandlesFile(t *testing.T, graphDir string) (version uint32, digest [sha256.Size]byte) {
	t.Helper()

	path := filepath.Join(graphDir, snapshotDirName, snapshot.EdgeHandlesFile)
	content, err := os.ReadFile(path) //nolint:gosec // a copy of a fixture in this test's directory
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	if len(content) < 8 || string(content[:4]) != "SEHD" {
		t.Fatalf("%s does not start with the edgehandles.bin magic and a version field", path)
	}
	return binary.LittleEndian.Uint32(content[4:8]), sha256.Sum256(content)
}

// TestOpen_ReadsAndRewritesAStoreWithAnEarlierEdgeHandlesComponent is
// mitigation 4's empirical check for the adoption of GoGraph v0.19.0: the store
// v0.18.0 wrote owes no backup, opens and reads back the content recorded when
// it was written without its edgehandles.bin being touched, a write against it
// is read back, the fold after it rewrites edgehandles.bin at the adopted
// engine's format version, and the store reopens with the same content.
func TestOpen_ReadsAndRewritesAStoreWithAnEarlierEdgeHandlesComponent(t *testing.T) {
	home := filepath.Join(t.TempDir(), "groadmap")
	graphDir := filepath.Join(home, "graph")
	testenv.CopyTree(t, edgeHandlesFixture, graphDir)

	versionBefore, digestBefore := edgeHandlesFile(t, graphDir)
	if versionBefore != previousEdgeHandlesVersion {
		t.Fatalf("the fixture's edgehandles.bin is at format version %d, want %d: it is not the store the "+
			"previous engine wrote", versionBefore, previousEdgeHandlesVersion)
	}
	if got := manifestVersion(t, graphDir); got != snapshot.ManifestVersion {
		t.Fatalf("the fixture's snapshot manifest is at version %d, want the adopted engine's %d: the "+
			"fifth format change leaves the manifest version as it was", got, snapshot.ManifestVersion)
	}
	if state := testenv.InspectWAL(t, graphDir); len(state.FramesFrom(state.Covered())) == 0 {
		t.Fatalf("the fixture's log holds no frame beyond the position its snapshot covers; it carries no " +
			"acknowledged write that an open must replay")
	}
	if due, err := NeedsBackup(graphDir); err != nil || due {
		t.Fatalf("NeedsBackup = %v, %v over the fixture, want false, nil: the change is documented and not "+
			"detected, so no backup is due", due, err)
	}

	st, err := Open(graphDir)
	if err != nil {
		t.Fatalf("opening the store the previous engine wrote: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() }) //nolint:errcheck // the explicit Close below is the one checked

	want := recordedEdgeHandlesContent()
	assertRelPropContent(t, "opened by the adopted engine,", want, readRelPropContent(t, st))
	if version, digest := edgeHandlesFile(t, graphDir); version != previousEdgeHandlesVersion || digest != digestBefore {
		t.Fatalf("after the open and the reads edgehandles.bin is at format version %d and its bytes "+
			"changed=%v; opening and reading rewrite nothing", version, digest != digestBefore)
	}

	// A parallel relationship carrying properties, of a type the pair already
	// carries, and a node: the write that makes the fold owed.
	commitWrite(t, st, "MATCH (a:Component {key:'internal/graphserve'}), (b:Component {key:'internal/graphstore'}) "+
		"CREATE (a)-[:DEPENDS_ON {via:'NeedsBackup', since:'1.24.0'}]->(b), "+
		"(:Memory {key:'gograph-v0-19-0-fold', summary:'The first fold after a write rewrites edgehandles.bin'})")
	want.graph.nodes++
	want.graph.relationships++
	want.graph.types = maps.Clone(want.graph.types)
	want.graph.types["DEPENDS_ON"]++
	want.relProperties += 2
	assertRelPropContent(t, "after the write,", want, readRelPropContent(t, st))
	if version, _ := edgeHandlesFile(t, graphDir); version != previousEdgeHandlesVersion {
		t.Fatalf("after the write and before the fold edgehandles.bin is at format version %d, want %d: "+
			"only a fold rewrites it", version, previousEdgeHandlesVersion)
	}

	ran, err := st.CheckpointIfAppended(engineFold(st))
	if err != nil || !ran {
		t.Fatalf("the fold after the write did not run (ran=%v, err=%v)", ran, err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("closing the store after the fold: %v", err)
	}
	if version, _ := edgeHandlesFile(t, graphDir); version != adoptedEdgeHandlesVersion {
		t.Errorf("after the fold edgehandles.bin is at format version %d, want the adopted engine's %d",
			version, adoptedEdgeHandlesVersion)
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
		t.Errorf("NeedsBackup = %v, %v over the folded store, want false, nil", due, err)
	}
	if got := homeEntries(t, home); len(got) != 0 {
		t.Errorf("the roadmap home holds %v; the store lifecycle's own open takes no backup", got)
	}
}
