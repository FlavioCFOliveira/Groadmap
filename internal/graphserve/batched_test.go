// Package graphserve — the batched statement and the point value, driven against
// a REAL server (SPEC/GRAPH.md § Error Handling and Exit Codes, rule 13;
// § Acceptance Criteria, criteria 101 and 103 to 105).
//
// # Why these live here
//
// internal/graphclient pins the classification of a batched statement against a
// scripted server, because only a scripted server can promise the exact code and
// message. What a script cannot establish is that the REAL engine gives a
// batched statement that code, forwards the committed count for every cause —
// an internal cause replaced by the generic text included — and leaves the
// committed batches in the store exactly once. This file assembles a real server from the same build the
// production startup sequence uses, as concurrency_test.go does, and asks it.
//
// # How the conflict is made deterministic
//
// Criterion 104 requires the conflict of the third batch to be PRODUCED, not
// waited for: a concurrent writer commits while the third batch is open, held
// there by a fixture under the test's control. The fixture is a procedure
// registered on the engine before the server is built. The batch body calls it
// before it writes, and on the third batch it signals that the batch is open and
// blocks until the test releases it; the test commits the concurrent write in
// between. Nothing about the outcome depends on timing.
package graphserve

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/FlavioCFOliveira/GoGraph/cypher/expr"
	"github.com/FlavioCFOliveira/GoGraph/cypher/procs"
	"github.com/FlavioCFOliveira/Groadmap/internal/graphclient"
	"github.com/FlavioCFOliveira/Groadmap/internal/graphjson"
	"github.com/FlavioCFOliveira/Groadmap/internal/graphstore"
)

// batchGate is the fixture of criterion 104: a procedure that holds one chosen
// batch open until the test releases it.
type batchGate struct {
	entered chan struct{}
	release chan struct{}
	hold    int64
	once    sync.Once
}

// newBatchGate holds the batch whose argument is hold.
func newBatchGate(hold int64) *batchGate {
	return &batchGate{entered: make(chan struct{}), release: make(chan struct{}), hold: hold}
}

// impl is the procedure body: it returns one row for every batch, and on the
// held batch it first announces that the batch is open and waits for release.
func (g *batchGate) impl(ctx context.Context, args []expr.Value) ([][]expr.Value, error) {
	if len(args) == 1 {
		if i, ok := args[0].(expr.IntegerValue); ok && int64(i) == g.hold {
			g.once.Do(func() { close(g.entered) })
			select {
			case <-g.release:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
	}
	return [][]expr.Value{{expr.IntegerValue(1)}}, nil
}

// startGatedServer assembles a real server over a fresh store, exactly as
// startRealServerOver does, after registering gate as groadmap.test.gate(i) on the
// store's engine.
func startGatedServer(t *testing.T, gate *batchGate) (socket string, stop func()) {
	t.Helper()
	socket, _, stop = startConfiguredServer(t, func(st *graphstore.Store) {
		if gate == nil {
			return
		}
		err := st.Engine().Procs().Register(procs.Signature{
			Namespace: []string{"groadmap", "test"},
			Name:      "gate",
			Inputs:    []expr.Kind{expr.KindInteger},
			Outputs:   []procs.NamedType{{Name: "ok", Kind: expr.KindInteger}},
		}, gate.impl)
		if err != nil {
			t.Fatalf("registering the batch gate: %v", err)
		}
	})
	return socket, stop
}

// startConfiguredServer assembles a real server over a fresh store, exactly as
// startRealServerOver does, after handing the open store to configure — where a
// test registers a fixture procedure or sets an engine bound — and returns the
// store so the test can read the engine's own counters.
func startConfiguredServer(t *testing.T, configure func(*graphstore.Store)) (socket string, st *graphstore.Store, stop func()) {
	t.Helper()

	root := t.TempDir()
	graphDir := filepath.Join(root, "graph")
	if err := os.MkdirAll(graphDir, 0o700); err != nil {
		t.Fatalf("creating %s: %v", graphDir, err)
	}
	socket = filepath.Join(root, "graph.sock")

	hold, err := graphstore.Acquire(graphDir)
	if err != nil {
		t.Fatalf("taking the graph store lock: %v", err)
	}
	st, err = hold.Open()
	if err != nil {
		t.Fatalf("opening the graph store: %v", err)
	}
	if configure != nil {
		configure(st)
	}

	closer, srv, err := build(st, graphDir, productionCadence(), logger, nil)
	if err != nil {
		t.Fatalf("building the server: %v", err)
	}
	ln, err := bind(socket)
	if err != nil {
		t.Fatalf("binding %s: %v", socket, err)
	}
	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(context.Background(), ln) }()
	waitUntilServed(t, socket)

	var once sync.Once
	stop = func() { once.Do(func() { teardown(t, srv, ln, st, closer, serveErr) }) }
	t.Cleanup(stop)
	return socket, st, stop
}

// batchedFailure runs a statement that must fail as a batched statement, and
// returns the classified failure.
func batchedFailure(t *testing.T, socket, statement string) *graphclient.SendError {
	t.Helper()
	_, err := graphclient.Send(context.Background(), socket, statement)
	var sendErr *graphclient.SendError
	if !errors.As(err, &sendErr) {
		t.Fatalf("%q: error = %v (%T), want a *graphclient.SendError", statement, err, err)
	}
	if sendErr.Kind != graphclient.FailureBatched {
		t.Fatalf("%q: kind = %v (code %q, diagnostic %q), want FailureBatched: a batched statement "+
			"that stopped is recognised by the code the engine's server gives it", statement,
			sendErr.Kind, sendErr.Code, sendErr.Diagnostic)
	}
	return sendErr
}

// probeValues reads back the v property of every node carrying label, sorted.
func probeValues(t *testing.T, socket, label string) []int64 {
	t.Helper()
	result := mustSend(t, socket, "MATCH (p:"+label+") RETURN p.v")
	values := make([]int64, 0, len(result.Rows))
	for _, row := range result.Rows {
		v, ok := row[0].(expr.IntegerValue)
		if !ok {
			t.Fatalf("a %s node carries v = %#v, want an integer", label, row[0])
		}
		values = append(values, int64(v))
	}
	sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
	return values
}

// equalInts reports whether a and b hold the same values in the same order.
func equalInts(a, b []int64) bool {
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

// TestServer_ABatchedStatementWhoseBatchFailsIsPartiallyCommittedAndNotRetried
// is criterion 103: a batch that divides by zero stops the statement after three
// committed batches. The engine's server forwards its description for every
// cause, so the count — three — is reported, followed by the cause; and the
// three batches are in the store exactly once, which is what establishes that
// nothing retried the statement.
func TestServer_ABatchedStatementWhoseBatchFailsIsPartiallyCommittedAndNotRetried(t *testing.T) {
	socket, _ := startGatedServer(t, nil)

	failure := batchedFailure(t, socket,
		"UNWIND [1, 2, 3, 0, 5] AS i CALL { WITH i CREATE (:Probe {v: 10 / i}) } IN TRANSACTIONS OF 1 ROWS")
	if failure.Committed != 3 {
		t.Errorf("committed = %d, want 3: the engine's server forwards its description for every "+
			"cause, and three batches committed before the fourth divided by zero; diagnostic %q",
			failure.Committed, failure.Diagnostic)
	}
	if !strings.Contains(failure.Diagnostic, "failed in batch 4, which was rolled back") {
		t.Errorf("diagnostic %q does not name the fourth batch as the one that failed", failure.Diagnostic)
	}

	if got, want := probeValues(t, socket, "Probe"), []int64{3, 5, 10}; !equalInts(got, want) {
		t.Errorf("the store holds Probe values %v, want exactly %v: the three batches before the "+
			"failing one, each once, and nothing from the failing batch or after it", got, want)
	}
}

// TestServer_ABatchedStatementWhoseBatchLosesAConflictReportsTheCount is
// criterion 104: the third batch loses a serialisation conflict against a
// concurrent writer that commits while the batch is held open, and the failure
// carries the count the engine forwards — two — and is not retried.
func TestServer_ABatchedStatementWhoseBatchLosesAConflictReportsTheCount(t *testing.T) {
	gate := newBatchGate(3)
	socket, _ := startGatedServer(t, gate)

	mustSend(t, socket, "CREATE (:Hot {key: 'release-train', v: 0})")

	type outcome struct {
		err error
	}
	done := make(chan outcome, 1)
	go func() {
		_, err := graphclient.Send(context.Background(), socket,
			"UNWIND [1, 2, 3] AS i CALL { WITH i CALL groadmap.test.gate(i) YIELD ok "+
				"MATCH (h:Hot {key: 'release-train'}) SET h.v = i CREATE (:Probe {v: i}) } "+
				"IN TRANSACTIONS OF 1 ROWS")
		done <- outcome{err: err}
	}()

	select {
	case <-gate.entered:
	case <-time.After(10 * time.Second):
		close(gate.release)
		t.Fatal("the third batch never reached the gate")
	}
	// The concurrent writer commits while the third batch is open.
	mustSend(t, socket, "MATCH (h:Hot {key: 'release-train'}) SET h.v = 99")
	close(gate.release)

	var got outcome
	select {
	case got = <-done:
	case <-time.After(15 * time.Second):
		t.Fatal("the batched statement did not return after its batch was released")
	}

	var sendErr *graphclient.SendError
	if !errors.As(got.err, &sendErr) {
		t.Fatalf("error = %v (%T), want a *graphclient.SendError", got.err, got.err)
	}
	if sendErr.Kind != graphclient.FailureBatched {
		t.Fatalf("kind = %v (code %q, diagnostic %q), want FailureBatched: a batch's lost conflict "+
			"arrives under the batched code, never the conflict code, so the exhausted-conflict "+
			"line is not written", sendErr.Kind, sendErr.Code, sendErr.Diagnostic)
	}
	if sendErr.Committed != 2 {
		t.Errorf("committed = %d, want 2: the engine forwards its description for a lost conflict, "+
			"and two batches committed before the third lost it; diagnostic %q",
			sendErr.Committed, sendErr.Diagnostic)
	}
	if !strings.Contains(sendErr.Diagnostic, "serialization conflict") {
		t.Errorf("diagnostic %q does not name the conflict, so this run did not produce the "+
			"condition criterion 104 is about", sendErr.Diagnostic)
	}

	if values, want := probeValues(t, socket, "Probe"), []int64{1, 2}; !equalInts(values, want) {
		t.Errorf("the store holds Probe values %v, want exactly %v: the two committed batches, each "+
			"once; a retry would have written them again", values, want)
	}
	hot := mustSend(t, socket, "MATCH (h:Hot {key: 'release-train'}) RETURN h.v")
	if v, ok := hot.Rows[0][0].(expr.IntegerValue); !ok || v != 99 {
		t.Errorf("the hot node carries v = %#v, want the concurrent writer's 99", hot.Rows[0][0])
	}
}

// TestServer_ABatchedStatementNeverMeetsANothingWrittenLine is criterion 105: a
// batch that runs past the statement budget, and a batch that writes a property
// key longer than the engine's token limit, each after an earlier batch
// committed, fail as a batched statement — not as the budget or the field-length
// failure, each of which says nothing was written — and the committed batches'
// writes are present.
//
// The budget case holds its third batch at the gate and never releases it, so
// the statement runs into the server's budget after exactly two batches
// committed, whatever the speed of the machine or the race detector's overhead.
func TestServer_ABatchedStatementNeverMeetsANothingWrittenLine(t *testing.T) {
	gate := newBatchGate(3)
	socket, _ := startGatedServer(t, gate)
	t.Cleanup(func() {
		select {
		case <-gate.release:
		default:
			close(gate.release)
		}
	})

	t.Run("the statement budget", func(t *testing.T) {
		failure := batchedFailure(t, socket,
			"UNWIND [1, 2, 3, 4] AS i CALL { WITH i CALL groadmap.test.gate(i) YIELD ok "+
				"CREATE (:Slow {v: i}) } IN TRANSACTIONS OF 1 ROWS")
		select {
		case <-gate.entered:
		default:
			t.Fatalf("the third batch never reached the gate, so the budget did not cut a statement "+
				"that had committed batches (diagnostic %q)", failure.Diagnostic)
		}
		if got, want := probeValues(t, socket, "Slow"), []int64{1, 2}; !equalInts(got, want) {
			t.Errorf("the store holds Slow values %v, want exactly %v: the two batches committed "+
				"before the budget cut the third", got, want)
		}
	})

	t.Run("a property key longer than the token limit", func(t *testing.T) {
		longKey := strings.Repeat("k", 70000)
		batchedFailure(t, socket,
			"UNWIND [1, 2, 3] AS i CALL { WITH i CREATE (n:Token {v: i}) WITH n, i WHERE i = 3 "+
				"SET n.`"+longKey+"` = 1 } IN TRANSACTIONS OF 1 ROWS")
		if got, want := probeValues(t, socket, "Token"), []int64{1, 2}; !equalInts(got, want) {
			t.Errorf("the store holds Token values %v, want exactly %v: the two batches committed "+
				"before the third wrote the over-long key", got, want)
		}
	})
}

// TestServer_APointCrossesTheServerAsThePointObject is the served half of
// criterion 101: a point returned by a statement, a point stored as a property,
// and a stored list of points come back over the protocol and are published as
// the point object — and a write that returns a point succeeds and commits once.
func TestServer_APointCrossesTheServerAsThePointObject(t *testing.T) {
	socket, _ := startGatedServer(t, nil)

	cell := func(statement string) any {
		t.Helper()
		result := mustSend(t, socket, statement)
		if len(result.Rows) != 1 || len(result.Rows[0]) != 1 {
			t.Fatalf("%q returned %v, want exactly one cell", statement, result.Rows)
		}
		return graphjson.Value(result.Rows[0][0], nil)
	}
	equal := func(label string, got any, want map[string]any) {
		t.Helper()
		gotMap, ok := got.(map[string]any)
		if !ok || len(gotMap) != len(want) {
			t.Errorf("%s = %#v, want %#v", label, got, want)
			return
		}
		for k, v := range want {
			if gotMap[k] != v {
				t.Errorf("%s = %#v, want %#v (member %q)", label, got, want, k)
				return
			}
		}
	}

	office := map[string]any{"srid": int64(7203), "x": 1.5, "y": float64(-2)}
	summit := map[string]any{"srid": int64(4979), "x": 12.5, "y": 55.25, "z": float64(30)}
	equal("RETURN point({x: 1.5, y: -2})", cell("RETURN point({x: 1.5, y: -2}) AS p"), office)
	equal("RETURN point({longitude: 12.5, latitude: 55.25, height: 30})",
		cell("RETURN point({longitude: 12.5, latitude: 55.25, height: 30}) AS p"), summit)

	equal("CREATE ... RETURN n.at",
		cell("CREATE (n:Place {key: 'office', at: point({x: 3, y: 4}), "+
			"route: [point({x: 1.5, y: -2}), point({longitude: 12.5, latitude: 55.25, height: 30})]}) RETURN n.at"),
		map[string]any{"srid": int64(7203), "x": float64(3), "y": float64(4)})

	node, ok := cell("MATCH (n:Place {key: 'office'}) RETURN n").(map[string]any)
	if !ok {
		t.Fatal("the Place node did not map to an element object")
	}
	props, ok := node["properties"].(map[string]any)
	if !ok {
		t.Fatalf("the Place node carries properties %#v", node["properties"])
	}
	equal("the stored at property", props["at"], map[string]any{"srid": int64(7203), "x": float64(3), "y": float64(4)})
	route, ok := props["route"].([]any)
	if !ok || len(route) != 2 {
		t.Fatalf("the stored route property is %#v, want a list of two points", props["route"])
	}
	equal("route[0]", route[0], office)
	equal("route[1]", route[1], summit)

	if count := cell("MATCH (n:Place {key: 'office'}) RETURN count(n)"); count != int64(1) {
		t.Errorf("the office node is present %v times, want exactly once", count)
	}
}
