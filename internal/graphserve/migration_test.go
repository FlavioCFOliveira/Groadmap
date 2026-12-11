// Package graphserve — the store format migration as `rmp graph serve` performs
// it: SPEC/GRAPH.md § Graph Store Format Migration and acceptance criteria 88 to
// 93.
//
// Every test here runs over each of the two fixtures of criterion 88, copies of
// real stores written by `rmp graph serve` built against an earlier engine:
// fixture (a), in the single-file write-ahead-log format
// (testenv.SingleFileStoreFixture), and fixture (b), in the earlier
// relationship-property format, written by GoGraph v0.17.2
// (testenv.RelPropStoreFixture). All but the last run the production entry point
// in a child process, because what is under test is the start as a whole: which
// records reach stderr before the socket is announced on stdout, the exit code of
// a start that fails, and what the roadmap home holds afterwards.
package graphserve

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/FlavioCFOliveira/GoGraph/store/wal"
	"github.com/FlavioCFOliveira/Groadmap/internal/graphlock"
	"github.com/FlavioCFOliveira/Groadmap/internal/graphstore"
	"github.com/FlavioCFOliveira/Groadmap/internal/testenv"
)

// backupDirName is the shape of a backup directory's name: the prefix, then a
// UTC instant in the ISO 8601 basic format (rule 3).
var backupDirName = regexp.MustCompile(`^graph-backup-(\d{8}T\d{6}Z)$`)

// backupRecord is one record of the server's stderr that names a backup: its
// level, its message and the absolute path it names.
var backupRecord = regexp.MustCompile(`level=(INFO|WARN) msg="([^"]*)" backup=(\S+)`)

// migrationFixture is one fixture of acceptance criterion 88 and what a test
// asserts of it.
type migrationFixture struct {
	// name labels the subtest; path is the fixture, relative to the module root.
	name, path string
	// ackKey is the key of the Memory node the fixture's acknowledged write that
	// no snapshot covers created.
	ackKey string
	// nodes is the node count the fixture holds, that write included.
	nodes string
	// singleFile reports fixture (a), whose log is the single-file one.
	singleFile bool
}

// migrationFixtures are the two fixtures of acceptance criterion 88.
var migrationFixtures = []migrationFixture{
	{
		name: "a-single-file", path: testenv.SingleFileStoreFixture,
		ackKey: "acknowledged-after-the-fold", nodes: "6", singleFile: true,
	},
	{
		name: "b-relationship-property", path: testenv.RelPropStoreFixture,
		ackKey: "acknowledged-beyond-the-snapshot", nodes: "9",
	},
}

// forEachFixture runs test once per fixture of acceptance criterion 88.
func forEachFixture(t *testing.T, test func(t *testing.T, fx migrationFixture)) {
	t.Helper()

	for _, fx := range migrationFixtures {
		t.Run(fx.name, func(t *testing.T) { test(t, fx) })
	}
}

// fixtureRoot lays out a test root whose graph/ is a copy of the fixture: the
// roadmap home a server started over it backs up into.
func fixtureRoot(t *testing.T, fx migrationFixture) (root, graphDir string) {
	t.Helper()

	root = graphRoot(t)
	graphDir = filepath.Join(root, "graph")
	if err := os.RemoveAll(graphDir); err != nil {
		t.Fatal(err)
	}
	testenv.CopyTree(t, filepath.Join("..", "..", fx.path), graphDir)
	return root, graphDir
}

// conversionRecord is the record the pinned engine emits while it converts a
// store from the earlier relationship-property format during the open, as the
// server's handler writes it: the engine's level, message and attributes,
// unchanged. Its wording is the engine's and is not fixed by the specification;
// what is under test is that it is forwarded (SPEC/GRAPH.md § Graph Store Format
// Migration, rule 11). It is therefore matched by its level and its message
// alone: the attributes, and the order in which the engine writes them, are the
// engine's and differ between releases.
var conversionRecord = regexp.MustCompile(`level=(INFO|WARN) msg="recovery: [^"]*"`)

// backupEntries lists every name in root that a backup could have left, final or
// staging.
func backupEntries(t *testing.T, root string) []string {
	t.Helper()

	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("reading %s: %v", root, err)
	}
	var names []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), graphstore.BackupDirPrefix) {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	return names
}

// backupRecords returns every record in stderr that names a backup, as
// level, message and path.
func backupRecords(stderr string) [][3]string {
	matches := backupRecord.FindAllStringSubmatch(stderr, -1)
	out := make([][3]string, 0, len(matches))
	for _, m := range matches {
		out = append(out, [3]string{m[1], m[2], m[3]})
	}
	return out
}

// treeFingerprint is every entry under dir — its type, and a regular file's
// length and content digest — keyed by its path relative to dir.
func treeFingerprint(t *testing.T, dir string) map[string]string {
	t.Helper()

	entries := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == dir {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		switch {
		case info.IsDir():
			entries[rel] = "dir"
		case info.Mode().IsRegular():
			content, err := os.ReadFile(path) //nolint:gosec // a path inside this test's own temporary directory
			if err != nil {
				return err
			}
			sum := sha256.Sum256(content)
			entries[rel] = fmt.Sprintf("%d bytes, sha256 %s", len(content), hex.EncodeToString(sum[:]))
		default:
			target, _ := os.Readlink(path) //nolint:errcheck // a non-link reads as an empty target, still a distinct fingerprint
			entries[rel] = info.Mode().Type().String() + " -> " + target
		}
		return nil
	})
	if err != nil {
		t.Fatalf("fingerprinting %s: %v", dir, err)
	}
	return entries
}

// lessLock is a fingerprint without the store lock, the one entry of graph/ a
// backup does not copy and a start may create (rules 4 and 7).
func lessLock(entries map[string]string) map[string]string {
	out := make(map[string]string, len(entries))
	for k, v := range entries {
		if k != graphlock.LockFileName {
			out[k] = v
		}
	}
	return out
}

// waitForExit waits for a start that must fail and returns its exit code.
func waitForExit(t *testing.T, p *serverProcess) int {
	t.Helper()

	err := p.waitWithin(serverStartDeadline)
	if err == nil {
		return 0
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		t.Fatalf("the child server did not exit on its own: %v\nstderr:\n%s", err, p.capturedStderr(t))
	}
	return exitErr.ExitCode()
}

// TestServe_BacksUpConvertsAndRemovesTheBackup is acceptance criterion 88, over
// each fixture: a start over a store in an earlier format takes a backup, the
// engine converts the store, and the backup is removed once the conversion has
// succeeded — and the records saying so, the engine's own record of the
// conversion among them, reach stderr before the socket announcement reaches
// stdout.
func TestServe_BacksUpConvertsAndRemovesTheBackup(t *testing.T) {
	forEachFixture(t, func(t *testing.T, fx migrationFixture) {
		root, graphDir := fixtureRoot(t, fx)
		started := time.Now().UTC().Truncate(time.Second)

		p := launchServerProcess(t, root, "convert")
		stderrAtAnnouncement := stderrWhenAnnounced(t, p)
		p.waitUntilServed(t)
		p.requireAnnounced(t)

		records := backupRecords(stderrAtAnnouncement)
		if len(records) != 2 {
			t.Fatalf("stderr carried %d backup record(s) when the socket was announced, want 2 (taken, "+
				"then removed):\n%s", len(records), stderrAtAnnouncement)
		}
		taken, removed := records[0], records[1]
		if taken[0] != "INFO" || !strings.Contains(taken[1], "backed up") {
			t.Errorf("the first record is %v, want the INFO record of the backup taken", taken)
		}
		if removed[0] != "INFO" || !strings.Contains(removed[1], "removed") || removed[2] != taken[2] {
			t.Errorf("the second record is %v, want the INFO record naming %s as removed", removed, taken[2])
		}
		if filepath.Dir(taken[2]) != root || !filepath.IsAbs(taken[2]) {
			t.Errorf("the backup %s is not an absolute path in the roadmap home %s", taken[2], root)
		}
		m := backupDirName.FindStringSubmatch(filepath.Base(taken[2]))
		if m == nil {
			t.Fatalf("the backup's name %q is not graph-backup-YYYYMMDDTHHMMSSZ", filepath.Base(taken[2]))
		}
		instant, err := time.Parse(graphstore.BackupInstantLayout, m[1])
		if err != nil || instant.Before(started) {
			t.Errorf("the backup is named for %v (%v), want a UTC instant no earlier than the start, %v",
				instant, err, started)
		}
		// Both fixtures predate the pinned engine's relationship-property format
		// (a store in the single-file format is in both), so the engine reports
		// its conversion, and the server forwards that record with the rest.
		if conv := conversionRecord.FindAllString(stderrAtAnnouncement, -1); len(conv) != 1 {
			t.Errorf("stderr carried %d record(s) of the engine's conversion when the socket was announced, "+
				"want 1:\n%s", len(conv), stderrAtAnnouncement)
		}

		result := mustSend(t, p.socket, "MATCH (n) RETURN count(n)")
		if len(result.Rows) != 1 || result.Rows[0][0].String() != fx.nodes {
			t.Errorf("the converted store counts %v nodes, want the %s the fixture holds, the acknowledged "+
				"write no snapshot covered among them", result.Rows, fx.nodes)
		}
		if keys := stringColumn(t, mustSend(t, p.socket,
			"MATCH (m:Memory {key:'"+fx.ackKey+"'}) RETURN m.key")); len(keys) != 1 {
			t.Errorf("the converted store holds Memory keys %v, want the acknowledged write %s", keys, fx.ackKey)
		}
		if !fx.singleFile {
			assertRelPropFixtureContent(t, p.socket)
		}
		p.signalAndWait(t, syscall.SIGINT)

		if got := backupEntries(t, root); len(got) != 0 {
			t.Errorf("the roadmap home holds %v after the start, want no backup and no staging directory", got)
		}
		if fx.singleFile && !testenv.InspectWAL(t, graphDir).HasControl {
			t.Errorf("graph/ carries no write-ahead-log control file after the start; the store was not converted")
		}
	})
}

// stderrWhenAnnounced waits for the socket announcement on p's stdout and
// returns what p's stderr held at that first moment. Every record queued during
// startup must already be there: the server flushes its queue before it
// announces (SPEC/GRAPH.md § Graph Store Format Migration, rules 10 and 11).
func stderrWhenAnnounced(t *testing.T, p *serverProcess) string {
	t.Helper()

	deadline := time.Now().Add(serverStartDeadline)
	for {
		if out, err := os.ReadFile(p.stdout); err == nil && len(out) > 0 {
			return p.capturedStderr(t)
		}
		if time.Now().After(deadline) {
			t.Fatalf("the server announced nothing within %s.\nstderr:\n%s", serverStartDeadline, p.capturedStderr(t))
		}
		time.Sleep(time.Millisecond)
	}
}

// TestServe_ForwardsTheConversionRecordOfAStoreWithoutASnapshot is the
// no-snapshot half of SPEC/GRAPH.md § Graph Store Format Migration, rule 11:
// the engine emits exactly one record for every conversion recovery performs of
// a store in the earlier relationship-property format, whether the store had a
// snapshot or not, and the server forwards it before the socket announcement.
// Both fixtures of acceptance criterion 88 carry a snapshot, so this one does
// not: testenv.RelPropNoSnapshotStoreFixture is a store written by GoGraph
// v0.17.2 whose whole history is in its segmented log. It is neither of the
// rule's exceptions — it is not a single-file store, and its recovery is clean —
// so a record is owed.
//
// The fixture was generated as fixture (b) was (see
// internal/graphstore/relprop_upgrade_test.go), in one server lifetime, in an
// isolated HOME:
//
//  1. `git archive 3a58980 | tar -x`, the commit that pinned GoGraph v0.17.2,
//     and `go build -o rmp0172 ./cmd/rmp` in that tree.
//  2. `rmp0172 roadmap create groadmap`, then `rmp0172 graph serve -r groadmap`;
//     through `rmp0172 graph client`, each statement in its own transaction and
//     acknowledged: (:Component {key: 'internal/graphstore', layer: 'code'}),
//     (:Spec {key: 'SPEC/GRAPH.md', title: 'Knowledge graph'}), an IMPLEMENTS
//     relationship from the first to the second carrying section and since, and
//     a REFERENCES relationship from the second to the first carrying rule.
//  3. The server killed with SIGKILL before any fold, so graph/ holds no
//     snapshot: a control file at version 1, and two segments.
//  4. The graph directory copied as it stood, and read back by a second
//     `rmp0172 graph serve` over a separate copy: two nodes, and one
//     relationship of each type carrying three properties between them.
func TestServe_ForwardsTheConversionRecordOfAStoreWithoutASnapshot(t *testing.T) {
	root := graphRoot(t)
	graphDir := filepath.Join(root, "graph")
	if err := os.RemoveAll(graphDir); err != nil {
		t.Fatal(err)
	}
	testenv.CopyTree(t, filepath.Join("..", "..", testenv.RelPropNoSnapshotStoreFixture), graphDir)
	if _, err := os.Stat(filepath.Join(graphDir, "snapshot")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the fixture holds a snapshot directory (%v); this test needs a store without one", err)
	}

	p := launchServerProcess(t, root, "nosnapshot")
	stderrAtAnnouncement := stderrWhenAnnounced(t, p)
	p.waitUntilServed(t)
	p.requireAnnounced(t)

	if conv := conversionRecord.FindAllString(stderrAtAnnouncement, -1); len(conv) != 1 {
		t.Errorf("stderr carried %d record(s) of the engine's conversion when the socket was announced, "+
			"want exactly 1 for a store without a snapshot:\n%s", len(conv), stderrAtAnnouncement)
	}
	if records := backupRecords(stderrAtAnnouncement); len(records) != 2 {
		t.Errorf("stderr carried backup records %v when the socket was announced, want 2 (taken, then "+
			"removed): a store without a snapshot is still in the earlier format", records)
	}

	if got := fmt.Sprint(mustSend(t, p.socket, "MATCH (n) RETURN n.key ORDER BY n.key").Rows); got !=
		`[["SPEC/GRAPH.md"] ["internal/graphstore"]]` {
		t.Errorf("the converted store holds the nodes %s, want the fixture's two", got)
	}
	if got := fmt.Sprint(mustSend(t, p.socket,
		"MATCH ()-[r]->() RETURN type(r), count(*), sum(size(keys(r))) ORDER BY type(r)").Rows); got !=
		`[["IMPLEMENTS" 1 2] ["REFERENCES" 1 1]]` {
		t.Errorf("the converted store's relationships are %s, want the fixture's", got)
	}
	p.signalAndWait(t, syscall.SIGINT)
}

// assertRelPropFixtureContent is the content half of acceptance criterion 88 for
// fixture (b): the server answers the relationship count, the distribution of
// relationship types and the total number of properties carried by
// relationships that GoGraph v0.17.2 read back from the fixture, and lists the
// index the fixture declared (see internal/graphstore/relprop_upgrade_test.go,
// where those values were recorded).
func assertRelPropFixtureContent(t *testing.T, socket string) {
	t.Helper()

	if got := fmt.Sprint(mustSend(t, socket, "MATCH ()-[r]->() RETURN count(r)").Rows); got != "[[11]]" {
		t.Errorf("the converted store counts %s relationships, want [[11]]", got)
	}
	if got := fmt.Sprint(mustSend(t, socket,
		"MATCH ()-[r]->() RETURN type(r), count(*) ORDER BY type(r)").Rows); got !=
		`[["CONTAINS" 1] ["DEPENDS_ON" 3] ["IMPLEMENTS" 4] ["SEE_ALSO" 1] ["TESTS" 2]]` {
		t.Errorf("the converted store's relationship types are %s, want the fixture's distribution", got)
	}
	if got := fmt.Sprint(mustSend(t, socket, "MATCH ()-[r]->() RETURN sum(size(keys(r)))").Rows); got != "[[18]]" {
		t.Errorf("the converted store's relationships carry %s properties, want [[18]]", got)
	}
	if got := fmt.Sprint(mustSend(t, socket,
		"SHOW INDEXES YIELD name, entityType, labelsOrTypes, properties").Rows); got !=
		`[["component_key" "NODE" ["Component"] ["key"]]]` {
		t.Errorf("the converted store lists the indexes %s, want the fixture's component_key", got)
	}
}

// corruptMiddleFrame flips the first payload byte of the frame in the middle of
// the single-file log at path, so that its checksum no longer matches and the
// frames after it are behind genuine corruption.
func corruptMiddleFrame(t *testing.T, path string) {
	t.Helper()

	content, err := os.ReadFile(path) //nolint:gosec // a copy of a fixture in this test's directory
	if err != nil {
		t.Fatal(err)
	}
	// The single-file format's frame: magic (4), version (2), payload length
	// (4, little-endian), checksum (4), payload.
	const header = 14
	var starts []int
	for off := 0; off+header <= len(content); {
		length := int(binary.LittleEndian.Uint32(content[off+6 : off+10]))
		starts = append(starts, off)
		off += header + length
	}
	if len(starts) < 3 {
		t.Fatalf("the fixture's single-file log holds %d frames; a frame in the middle needs at least 3", len(starts))
	}
	middle := starts[len(starts)/2]
	content[middle+header] ^= 0xFF
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
}

// corruptMiddleSegmentFrame flips the first payload byte of the frame in the
// middle of the history fixture (b)'s segmented log holds beyond the position its
// snapshot covers, so that its checksum no longer matches and the frames after
// it are behind genuine corruption that recovery must replay through.
//
// The fixture keeps every retained frame in its first segment, whose file is a
// 32-byte header followed by frames of a 36-byte header — magic, then the
// payload length at bytes 8 to 12 — and a payload. The frames are matched one for
// one with the engine's own inspection, which gives each its log position.
func corruptMiddleSegmentFrame(t *testing.T, graphDir string) {
	t.Helper()

	const segmentHeader, frameHeader = 32, 36
	segments := testenv.WALSegmentFiles(t, graphDir)
	if len(segments) == 0 {
		t.Fatalf("the fixture's log holds no segment")
	}
	path := filepath.Join(wal.SegmentDir(filepath.Join(graphDir, "wal")), segments[0])
	content, err := os.ReadFile(path) //nolint:gosec // a copy of a fixture in this test's directory
	if err != nil {
		t.Fatal(err)
	}
	var starts []int
	for off := segmentHeader; off+frameHeader <= len(content); {
		if string(content[off:off+4]) != "GGWA" {
			t.Fatalf("no frame magic at offset %d of %s", off, path)
		}
		starts = append(starts, off)
		off += frameHeader + int(binary.LittleEndian.Uint32(content[off+8:off+12]))
	}
	state := testenv.InspectWAL(t, graphDir)
	if len(state.Frames) != len(starts) {
		t.Fatalf("the first segment holds %d frames and the log %d; the fixture must keep every retained "+
			"frame in its first segment", len(starts), len(state.Frames))
	}
	var tail []int
	for i, f := range state.Frames {
		if f.Pos >= state.Covered() {
			tail = append(tail, starts[i])
		}
	}
	if len(tail) < 3 {
		t.Fatalf("the fixture's log holds %d frames beyond its snapshot; a frame in the middle needs at least 3", len(tail))
	}
	middle := tail[len(tail)/2]
	content[middle+frameHeader] ^= 0xFF
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestServe_KeepsACompleteBackupWhenTheOpenFails is acceptance criterion 89, over
// each fixture: a store the engine refuses to open is backed up first,
// completely and at the required modes, and the backup is kept and its path
// reported.
func TestServe_KeepsACompleteBackupWhenTheOpenFails(t *testing.T) {
	forEachFixture(t, func(t *testing.T, fx migrationFixture) {
		root, graphDir := fixtureRoot(t, fx)
		if fx.singleFile {
			corruptMiddleFrame(t, filepath.Join(graphDir, "wal"))
		} else {
			corruptMiddleSegmentFrame(t, graphDir)
		}
		before := treeFingerprint(t, graphDir)

		p := launchServerProcess(t, root, "corrupt")
		if code := waitForExit(t, p); code != 1 {
			t.Fatalf("the start over a corrupt store exited %d, want 1.\nstderr:\n%s", code, p.capturedStderr(t))
		}
		stderr := p.capturedStderr(t)
		if out := readFile(t, p.stdout); len(out) != 0 {
			t.Errorf("a failed start wrote %q to stdout", out)
		}
		// Fixture (b) may also end on the not-clean-recovery line, when the
		// recovery returns no error and reports itself not clean.
		errorLine := strings.Index(stderr, "graph store error: graph store unavailable: ")
		if errorLine < 0 && !fx.singleFile {
			errorLine = strings.Index(stderr, "graph store error: graph store recovery was not clean; ")
		}
		if errorLine < 0 {
			t.Fatalf("stderr does not carry the open-or-recovery line:\n%s", stderr)
		}

		var kept string
		for _, r := range backupRecords(stderr) {
			if r[0] == "WARN" {
				kept = r[2]
			}
		}
		if kept == "" {
			t.Fatalf("no WARN record names the backup the failed start kept:\n%s", stderr)
		}
		if strings.Index(stderr, kept) > errorLine {
			t.Errorf("the WARN record naming the kept backup follows the error line; it must precede it:\n%s", stderr)
		}
		if got := backupEntries(t, root); len(got) != 1 || filepath.Join(root, got[0]) != kept ||
			!backupDirName.MatchString(got[0]) {
			t.Fatalf("the roadmap home holds %v, want exactly the kept backup %s and no staging directory", got, kept)
		}

		if diff := describeFingerprintDiff(lessLock(before), treeFingerprint(t, kept)); diff != "" {
			t.Errorf("the kept backup is not a copy of graph/ as the server found it, write.lock aside:\n%s", diff)
		}
		if _, ok := treeFingerprint(t, kept)[graphlock.LockFileName]; ok {
			t.Errorf("the backup holds %s, which it must not copy", graphlock.LockFileName)
		}
		err := filepath.WalkDir(kept, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			info, err := os.Lstat(path)
			if err != nil {
				return err
			}
			want := os.FileMode(0o600)
			if info.IsDir() {
				want = 0o700 | fs.ModeDir
			}
			if info.Mode() != want {
				t.Errorf("%s has mode %v, want %v", path, info.Mode(), want)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walking the kept backup: %v", err)
		}
	})
}

// TestServe_TakesNoBackupWhenNoneIsDue is acceptance criterion 90: a roadmap with
// no graph, and a store already converted from either fixture, are started
// without a backup.
func TestServe_TakesNoBackupWhenNoneIsDue(t *testing.T) {
	t.Run("a roadmap with no graph", func(t *testing.T) {
		root := graphRoot(t)
		p := startServerProcess(t, root, "fresh")
		p.signalAndWait(t, syscall.SIGINT)
		if got := backupEntries(t, root); len(got) != 0 {
			t.Errorf("the roadmap home holds %v after starting a server for a roadmap with no graph", got)
		}
		if records := backupRecords(p.capturedStderr(t)); len(records) != 0 {
			t.Errorf("stderr carries backup records %v for a start that owed no backup", records)
		}
	})

	forEachFixture(t, func(t *testing.T, fx migrationFixture) {
		root, _ := fixtureRoot(t, fx)
		first := startServerProcess(t, root, "convert")
		first.signalAndWait(t, syscall.SIGINT)
		if records := backupRecords(first.capturedStderr(t)); len(records) != 2 {
			t.Fatalf("the first start's stderr carries backup records %v; the test needs a start that "+
				"converted the store", records)
		}

		second := startServerProcess(t, root, "again")
		second.signalAndWait(t, syscall.SIGINT)
		if got := backupEntries(t, root); len(got) != 0 {
			t.Errorf("the roadmap home holds %v after a second start of a converted store", got)
		}
		if records := backupRecords(second.capturedStderr(t)); len(records) != 0 {
			t.Errorf("the second start's stderr carries backup records %v; it owed no backup", records)
		}
	})
}

// TestServe_AFailedBackupLeavesTheStoreUnconverted is acceptance criterion 91,
// over each fixture: a symbolic link inside graph/ fails the backup, the server
// does not start, and the store, the link's target and the roadmap home are
// exactly as they were.
func TestServe_AFailedBackupLeavesTheStoreUnconverted(t *testing.T) {
	forEachFixture(t, func(t *testing.T, fx migrationFixture) {
		root, graphDir := fixtureRoot(t, fx)
		outside := filepath.Join(root, "operator-files")
		if err := os.MkdirAll(outside, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(outside, "release-checklist.md"), []byte("verify the backup\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, filepath.Join(graphDir, "operator-files")); err != nil {
			t.Fatalf("creating the symbolic link the criterion needs: %v", err)
		}
		storeBefore, outsideBefore := treeFingerprint(t, graphDir), treeFingerprint(t, outside)

		p := launchServerProcess(t, root, "refused")
		if code := waitForExit(t, p); code != 1 {
			t.Fatalf("the start exited %d, want 1.\nstderr:\n%s", code, p.capturedStderr(t))
		}
		if out := readFile(t, p.stdout); len(out) != 0 {
			t.Errorf("a refused start wrote %q to stdout", out)
		}
		if stderr := p.capturedStderr(t); !strings.Contains(stderr,
			"graph store error: graph store backup failed; the store was not migrated: ") {
			t.Errorf("stderr does not carry the published backup line:\n%s", stderr)
		}
		// The fingerprint covers every byte of the store, so a control file
		// created or rewritten, a snapshot rewritten, or a segment reclaimed all
		// show here: the engine converted nothing.
		if diff := describeFingerprintDiff(lessLock(storeBefore), lessLock(treeFingerprint(t, graphDir))); diff != "" {
			t.Errorf("graph/ changed across a backup that failed, write.lock aside:\n%s", diff)
		}
		if got := backupEntries(t, root); len(got) != 0 {
			t.Errorf("the roadmap home holds %v after a failed backup", got)
		}
		if diff := describeFingerprintDiff(outsideBefore, treeFingerprint(t, outside)); diff != "" {
			t.Errorf("the link's target changed:\n%s", diff)
		}
	})
}

// TestServe_NeverTouchesABackupAnEarlierStartLeft is acceptance criterion 92,
// over each fixture.
func TestServe_NeverTouchesABackupAnEarlierStartLeft(t *testing.T) {
	forEachFixture(t, func(t *testing.T, fx migrationFixture) {
		root, _ := fixtureRoot(t, fx)
		earlier := filepath.Join(root, "graph-backup-20000101T000000Z")
		testenv.CopyTree(t, filepath.Join("..", "..", fx.path), earlier)
		before := treeFingerprint(t, earlier)

		p := startServerProcess(t, root, "convert")
		p.signalAndWait(t, syscall.SIGINT)

		records := backupRecords(p.capturedStderr(t))
		if len(records) != 2 || records[0][2] == earlier || records[1][2] != records[0][2] {
			t.Errorf("the start's backup records are %v; want one backup of its own, taken and removed", records)
		}
		if got := backupEntries(t, root); len(got) != 1 || got[0] != filepath.Base(earlier) {
			t.Errorf("the roadmap home holds %v, want only the earlier backup", got)
		}
		if diff := describeFingerprintDiff(before, treeFingerprint(t, earlier)); diff != "" {
			t.Errorf("the earlier backup changed:\n%s", diff)
		}
	})
}

// TestServe_ConvertedHistoryIsFoldedDuringTheOpen is acceptance criterion 93,
// over each fixture: the history a store held in an earlier format is folded
// while the engine converts it during the open, so a server that has started and
// received no statement and no connection already holds a snapshot the fixture
// did not hold — and, for fixture (a), the engine's one-record stub in place of
// the single-file log — and the conversion leaves no fold owed: the store's files
// are unchanged after the first due instants of the cadence have passed while
// the server stays idle.
func TestServe_ConvertedHistoryIsFoldedDuringTheOpen(t *testing.T) {
	forEachFixture(t, func(t *testing.T, fx migrationFixture) {
		root, graphDir := fixtureRoot(t, fx)
		manifestBefore := fingerprintDir(t, filepath.Join(graphDir, "snapshot"))["manifest.json"]

		served := startRealServerOver(t, graphDir, filepath.Join(root, "idle.sock"), testCadence(), discardLogger())
		defer served.stop()

		if after := fingerprintDir(t, filepath.Join(graphDir, "snapshot"))["manifest.json"]; after == manifestBefore {
			t.Errorf("snapshot/manifest.json is the fixture's once the server has started; the conversion " +
				"did not fold the earlier history into a new snapshot during the open")
		}
		if fx.singleFile {
			assertSealStub(t, graphDir)
		}
		converted := lessLock(treeFingerprint(t, graphDir))

		// Two due instants passed while idle: the first is the one a fold the
		// conversion still owed would have been taken at.
		deadline := time.Now().Add(30 * time.Second)
		for served.closer.inFlight.due.Load() < 2 {
			if time.Now().After(deadline) {
				t.Fatalf("fewer than two due instants passed within 30s (%d)", served.closer.inFlight.due.Load())
			}
			time.Sleep(intervalFloor)
		}
		if n := served.closer.inFlight.attempts.Load(); n != 0 {
			t.Errorf("the idle server folded %d time(s) after the conversion; the conversion leaves no fold owed", n)
		}
		if diff := describeFingerprintDiff(converted, lessLock(treeFingerprint(t, graphDir))); diff != "" {
			t.Errorf("graph/ changed while the server was idle after the conversion, write.lock aside; "+
				"the converted history was folded a second time:\n%s", diff)
		}

		keys := stringColumn(t, mustSend(t, served.socket, "MATCH (m:Memory {key:'"+fx.ackKey+"'}) RETURN m.key"))
		if len(keys) != 1 {
			t.Errorf("after the conversion the graph holds Memory keys %v, want the acknowledged write %s", keys, fx.ackKey)
		}
	})
}

// assertSealStub fails the test unless graph/'s single-file log is the engine's
// one-record stub. The file alone is read, through the engine's frame reader:
// wal.OpenReader on this path would read the store's whole segmented log instead.
func assertSealStub(t *testing.T, graphDir string) {
	t.Helper()

	file, err := os.Open(filepath.Join(graphDir, "wal"))
	if err != nil {
		t.Fatalf("reading the single-file log: %v", err)
	}
	reader := wal.NewReader(file, file)
	var frames, seals int
	for f := range reader.Frames() {
		frames++
		if _, ok := wal.DecodeLegacySeal(f.Payload); ok {
			seals++
		}
	}
	_ = reader.Close() //nolint:errcheck // a read-only reader
	if frames != 1 || seals != 1 {
		t.Errorf("the single-file log holds %d record(s), %d of them a seal; want the engine's "+
			"one-record stub", frames, seals)
	}
}
