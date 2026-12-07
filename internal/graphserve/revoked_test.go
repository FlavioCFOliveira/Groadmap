// Package graphserve — the revoked snapshot, driven against a REAL server
// (SPEC/GRAPH.md § Concurrency Inside the Server, rules 3, 4, 5 and 9;
// § Acceptance Criteria, criteria 106, 107 and 109).
//
// # Why these live here
//
// The engine's server reports a snapshot revoked under its MVCC retention
// budget under the code it gives a lost serialisation conflict,
// Neo.TransientError.Transaction.Outdated, and the client tells the two apart
// by the message alone. internal/graphclient pins that split against a scripted
// server; what only a real engine can establish is the message it really sends
// for each condition — the generic internal-error text for a revoked snapshot,
// the engine's own description for a conflict — so that a rewording of either
// fails here rather than turning one condition into the other unnoticed.
//
// # How a revocation is made deterministic
//
// A read-only statement sent outside a transaction takes a revocable snapshot
// when it starts and validates it after its reads. A procedure registered on the
// engine before the server is built, and called first by the statement, holds
// the statement at a point where its snapshot is pinned; while it holds, the
// fixture forces the retention budget to one byte and commits writes until the
// engine's own counter of revoked snapshots rises. The statement then reads
// under a revoked snapshot and fails. Nothing depends on timing: the fixture
// waits for the engine's counter, not for a clock.
//
// A lost conflict is produced the same way for a statement that writes: the
// fixture commits a concurrent write to the node the held statement updates.
package graphserve

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/FlavioCFOliveira/GoGraph/cypher/expr"
	"github.com/FlavioCFOliveira/GoGraph/cypher/procs"
	"github.com/FlavioCFOliveira/Groadmap/internal/backoff"
	"github.com/FlavioCFOliveira/Groadmap/internal/graphclient"
	"github.com/FlavioCFOliveira/Groadmap/internal/graphstore"
)

// engineConflictMessageFixture is the message the real engine's server forwards
// for a lost serialisation conflict on a node property, as captured from it. It
// is the fixture the scripted servers of internal/graphclient, internal/web and
// tests/test_55_error_string_parity.py answer with, and
// TestServer_TheOutdatedSplitIsPinnedAgainstTheRealEngine re-captures it on
// every run, so the scripted servers can never drift from the engine.
const engineConflictMessageFixture = "../graphclient/testdata/engine_conflict_message.txt"

// holdGate is the fixture: a procedure that, on the calls it holds, runs during
// while the calling statement's snapshot is pinned, and only then returns.
type holdGate struct {
	during func(call int64)
	calls  atomic.Int64
	// holdUpTo is the last call the gate holds; a negative value holds every
	// call.
	holdUpTo int64
}

// impl is the procedure body.
func (g *holdGate) impl(_ context.Context, _ []expr.Value) ([][]expr.Value, error) {
	call := g.calls.Add(1)
	if g.holdUpTo < 0 || call <= g.holdUpTo {
		g.during(call)
	}
	return [][]expr.Value{{expr.IntegerValue(1)}}, nil
}

// startHeldServer assembles a real server whose engine carries gate as
// groadmap.test.hold() and returns the store, whose graph the fixture reads the
// engine's counters from.
func startHeldServer(t *testing.T, gate *holdGate) (string, *graphstore.Store) {
	t.Helper()
	socket, st, _ := startConfiguredServer(t, func(st *graphstore.Store) {
		err := st.Engine().Procs().Register(procs.Signature{
			Namespace: []string{"groadmap", "test"},
			Name:      "hold",
			Outputs:   []procs.NamedType{{Name: "ok", Kind: expr.KindInteger}},
		}, gate.impl)
		if err != nil {
			t.Fatalf("registering the hold gate: %v", err)
		}
	})
	return socket, st
}

// revokeWhileHeld forces the retention budget to one byte and commits writes
// through the server until the engine has revoked one more snapshot than it had
// when it was called. The held statement's snapshot is the only revocable one,
// so it is the one revoked.
//
// The budget is set again after every write because setting it is what signals
// the engine's vacuum to enforce it: measured, a second revocation in the same
// run did not happen within seconds of writes without the re-signal, and
// happened at once with it.
func revokeWhileHeld(t *testing.T, socket string, st *graphstore.Store) {
	g := st.Graph()
	g.SetMVCCRetentionBudget(1)
	before := g.MVCCStats().SnapshotsRevoked
	deadline := time.Now().Add(3 * time.Second)
	for i := 0; g.MVCCStats().SnapshotsRevoked == before; i++ {
		if time.Now().After(deadline) {
			t.Errorf("no snapshot was revoked within 3s of writes under a one-byte retention "+
				"budget: %+v", g.MVCCStats())
			return
		}
		if _, err := graphclient.Send(context.Background(), socket,
			"MERGE (c:Churn {key: 'ingest-pipeline'}) SET c.w = "+itoa(i)); err != nil {
			t.Errorf("a churn write failed: %v", err)
			return
		}
		g.SetMVCCRetentionBudget(1)
	}
}

// seedSpecs writes the committed content every read below is asserted against.
func seedSpecs(t *testing.T, socket string) {
	t.Helper()
	mustSend(t, socket, "CREATE (:Spec {key: 'audit-log'}), (:Spec {key: 'user-authentication'}), "+
		"(:Spec {key: 'webhook-delivery'})")
}

// heldRead is the read-only statement every revocation below is produced on.
const heldRead = "CALL groadmap.test.hold() YIELD ok MATCH (s:Spec) RETURN s.key ORDER BY s.key"

// TestServer_ARevokedSnapshotIsRetriedAndNotSurfaced is criterion 106: the first
// attempt of a read-only statement has its snapshot revoked under a one-byte
// retention budget while a concurrent writer commits, and the statement still
// succeeds with the graph's committed content.
//
// That at least one attempt WAS refused with a revoked snapshot is established
// rather than assumed, on two counts: the engine's own counter of revoked
// snapshots rose while the first attempt was held, and the procedure was called
// a second time — which only a re-sent statement does. A read-only statement
// cannot lose a conflict, so the only refusal that is retried and that it can
// have met is the revoked snapshot.
func TestServer_ARevokedSnapshotIsRetriedAndNotSurfaced(t *testing.T) {
	var socket string
	var st *graphstore.Store
	gate := &holdGate{holdUpTo: 1}
	gate.during = func(int64) { revokeWhileHeld(t, socket, st) }
	socket, st = startHeldServer(t, gate)
	seedSpecs(t, socket)

	before := st.Graph().MVCCStats().SnapshotsRevoked
	result, err := graphclient.Send(context.Background(), socket, heldRead)
	if err != nil {
		t.Fatalf("a read whose snapshot was revoked once reached the caller as %v. A revoked "+
			"snapshot is retried under the retry policy and is not surfaced on its first "+
			"occurrence (SPEC/GRAPH.md § Concurrency Inside the Server, rule 4)", err)
	}
	if revoked := st.Graph().MVCCStats().SnapshotsRevoked; revoked <= before {
		t.Fatalf("the engine revoked no snapshot (%d before, %d after), so this run is a read that "+
			"met no revocation at all and proves nothing", before, revoked)
	}
	if calls := gate.calls.Load(); calls != 2 {
		t.Errorf("the statement was run %d time(s), want 2: the revoked first attempt, then the "+
			"retry that succeeded", calls)
	}
	got := stringColumn(t, result)
	if want := "audit-log,user-authentication,webhook-delivery"; strings.Join(got, ",") != want {
		t.Errorf("the read returned %v, want the committed Spec keys %s", got, want)
	}
}

// exhaustedOutdated runs statement against a server whose gate refuses every
// attempt with the condition during produces, and returns the classified
// failure.
func exhaustedOutdated(t *testing.T, gate *holdGate, socket, statement string) *graphclient.SendError {
	t.Helper()
	_, err := graphclient.Send(context.Background(), socket, statement)
	var sendErr *graphclient.SendError
	if !errors.As(err, &sendErr) {
		t.Fatalf("%q: error = %v (%T), want a *graphclient.SendError", statement, err, err)
	}
	if sendErr.Code != "Neo.TransientError.Transaction.Outdated" {
		t.Fatalf("%q: code = %q (diagnostic %q), want Neo.TransientError.Transaction.Outdated: the "+
			"engine's server gives both conditions that code", statement, sendErr.Code, sendErr.Diagnostic)
	}
	if calls := gate.calls.Load(); calls <= int64(backoff.Attempts) || calls > int64(backoff.JitterAttempts) {
		t.Errorf("%q: the statement was run %d time(s), want more than %d and at most %d: the "+
			"retry policy's full-jitter walk to exhaustion", statement, calls, backoff.Attempts,
			backoff.JitterAttempts)
	}
	return sendErr
}

// TestServer_ARetryExhaustedOnRevokedSnapshotsWritesNothing is criterion 107
// against the real engine: every attempt of a read-only statement has its
// snapshot revoked, the client reports the revoked snapshot — not the conflict —
// once the policy is spent, and a read-back finds the graph's content
// unchanged.
func TestServer_ARetryExhaustedOnRevokedSnapshotsWritesNothing(t *testing.T) {
	var socket string
	var st *graphstore.Store
	gate := &holdGate{holdUpTo: -1}
	gate.during = func(int64) { revokeWhileHeld(t, socket, st) }
	socket, st = startHeldServer(t, gate)
	seedSpecs(t, socket)

	failure := exhaustedOutdated(t, gate, socket, heldRead)
	if failure.Kind != graphclient.FailureRevoked {
		t.Errorf("kind = %v (diagnostic %q), want FailureRevoked", failure.Kind, failure.Diagnostic)
	}

	// Restore the default budget so the read-back cannot itself be revoked.
	st.Graph().SetMVCCRetentionBudget(0)
	got := stringColumn(t, mustSend(t, socket, "MATCH (s:Spec) RETURN s.key ORDER BY s.key"))
	if want := "audit-log,user-authentication,webhook-delivery"; strings.Join(got, ",") != want {
		t.Errorf("the graph holds Spec keys %v after the exhausted read, want exactly %s", got, want)
	}
}

// TestServer_TheOutdatedSplitIsPinnedAgainstTheRealEngine is criterion 109: the
// client's classification applied to failures the real engine produced. A
// read-only statement whose snapshot the engine revoked is a revoked snapshot;
// a statement that lost a serialisation conflict is a conflict, and the message
// the engine forwarded for it is the captured fixture every scripted server
// answers with. The third outcome — that conflict message wrapped in further
// text is still a conflict — is pinned in internal/graphclient
// (TestSend_AWrappedConflictMessageIsStillAConflict) over this same fixture,
// which is what ties it to the engine's text.
//
// A rewording of the engine's conflict text fails here twice: the conflict is
// classified as a revoked snapshot, and its message no longer equals the
// fixture.
func TestServer_TheOutdatedSplitIsPinnedAgainstTheRealEngine(t *testing.T) {
	t.Run("a revoked snapshot", func(t *testing.T) {
		var socket string
		var st *graphstore.Store
		gate := &holdGate{holdUpTo: -1}
		gate.during = func(int64) { revokeWhileHeld(t, socket, st) }
		socket, st = startHeldServer(t, gate)
		seedSpecs(t, socket)

		failure := exhaustedOutdated(t, gate, socket, heldRead)
		if failure.Kind != graphclient.FailureRevoked {
			t.Errorf("kind = %v, want FailureRevoked for the failure the engine gave a read whose "+
				"snapshot it revoked; diagnostic %q", failure.Kind, failure.Diagnostic)
		}
		if !strings.HasPrefix(failure.Diagnostic, "An internal error occurred. See server logs for "+
			"details (session: ") {
			t.Errorf("diagnostic = %q, want the engine's server's generic internal-error message, "+
				"which is what SPEC/GRAPH.md § Concurrency Inside the Server, rule 3, states it "+
				"forwards for a revoked snapshot", failure.Diagnostic)
		}
	})

	t.Run("a lost serialisation conflict", func(t *testing.T) {
		var socket string
		gate := &holdGate{holdUpTo: -1}
		gate.during = func(call int64) {
			if _, err := graphclient.Send(context.Background(), socket,
				"MATCH (h:Hot {key: 'release-train'}) SET h.v = "+itoa(int(call))); err != nil {
				t.Errorf("the concurrent write failed: %v", err)
			}
		}
		socket, _ = startHeldServer(t, gate)
		mustSend(t, socket, "CREATE (:Hot {key: 'release-train', v: 0})")

		failure := exhaustedOutdated(t, gate, socket,
			"CALL groadmap.test.hold() YIELD ok MATCH (h:Hot {key: 'release-train'}) SET h.v = -1")
		if failure.Kind != graphclient.FailureConflict {
			t.Errorf("kind = %v, want FailureConflict for the failure the engine gave a statement "+
				"that lost a serialisation conflict; diagnostic %q", failure.Kind, failure.Diagnostic)
		}

		fixture, err := os.ReadFile(engineConflictMessageFixture)
		if err != nil {
			t.Fatalf("reading the captured conflict message: %v", err)
		}
		if want := strings.TrimSuffix(string(fixture), "\n"); failure.Diagnostic != want {
			t.Errorf("the engine forwarded %q for a lost conflict, but the fixture every scripted "+
				"server answers with holds %q. Re-capture it: the scripted servers must answer with "+
				"what the engine sends", failure.Diagnostic, want)
		}

		hot := mustSend(t, socket, "MATCH (h:Hot {key: 'release-train'}) RETURN h.v")
		if v, ok := hot.Rows[0][0].(expr.IntegerValue); !ok || v < 1 {
			t.Errorf("the hot node carries v = %#v, want a concurrent writer's value: the losing "+
				"statement's -1 must never have committed", hot.Rows[0][0])
		}
	})
}
