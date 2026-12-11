package graphclient

// The revoked snapshot and its split from the serialisation conflict
// (SPEC/GRAPH.md § Concurrency Inside the Server, rules 3, 4 and 9; acceptance
// criteria 106 to 110), driven against the scripted server of statement_test.go.
//
// The conflict message every script below answers with is the one the real
// engine forwards, read from testdata/engine_conflict_message.txt. That file is
// re-captured from a real server on every run of
// internal/graphserve's TestServer_TheOutdatedSplitIsPinnedAgainstTheRealEngine,
// so a script here can never answer with a conflict text the engine does not
// send.

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/FlavioCFOliveira/GoGraph/bolt/packstream"
	"github.com/FlavioCFOliveira/GoGraph/bolt/proto"
	"github.com/FlavioCFOliveira/Groadmap/internal/backoff"
)

// revokedMessage is the generic message the engine's server forwards for a
// snapshot it revoked (bolt/server/session.go, sanitiseErr): it names a server
// session and nothing else.
const revokedMessage = "An internal error occurred. See server logs for details (session: 7c1e0a94b2d35f68)."

// engineConflictMessage reads the conflict message captured from the real
// engine.
func engineConflictMessage(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("testdata/engine_conflict_message.txt")
	if err != nil {
		t.Fatalf("reading the captured conflict message: %v", err)
	}
	message := strings.TrimSuffix(string(raw), "\n")
	if !strings.Contains(message, conflictMarker) {
		t.Fatalf("the captured conflict message %q does not contain %q", message, conflictMarker)
	}
	return message
}

// outdatedServer answers the RUN numbered n with Neo.TransientError.Transaction.Outdated
// and message(n), or with a one-row success when message(n) is empty.
func outdatedServer(t *testing.T, message func(run int64) string) *scriptedServer {
	t.Helper()
	return startScriptedServer(t, func(request any, runCount int64) exchange {
		return defaultSession(request, func(request any, count int64) exchange {
			switch request.(type) {
			case *proto.Run:
				if m := message(count); m != "" {
					return exchange{responses: []any{&proto.Failure{Code: outdatedCode, Message: m}}}
				}
				return runSuccess("s.key")
			case *proto.Pull:
				return exchange{responses: []any{
					&proto.Record{Data: []packstream.Value{"user-authentication"}},
					&proto.Success{Metadata: map[string]packstream.Value{"has_more": false}},
				}}
			default:
				return ok()
			}
		}, runCount)
	})
}

// exhaustedKind sends a read to server, requires the retry policy's
// full-jitter walk to exhaustion, and returns the failure.
func exhaustedKind(t *testing.T, server *scriptedServer) *SendError {
	t.Helper()
	_, err := Send(context.Background(), server.socket, "MATCH (s:Spec) RETURN s.key")
	var sendErr *SendError
	if !errors.As(err, &sendErr) {
		t.Fatalf("error = %v (%T), want a *SendError", err, err)
	}
	runs := server.runs.Load()
	if runs <= int64(backoff.Attempts) || runs > int64(backoff.JitterAttempts) {
		t.Errorf("the server saw %d RUN message(s), want more than %d and at most %d: both "+
			"conditions the code carries are retried under the SAME policy as a conflict",
			runs, backoff.Attempts, backoff.JitterAttempts)
	}
	return sendErr
}

// TestSend_ARevokedSnapshotIsRetriedAndNotSurfaced is criterion 106 at the
// exchange: a first attempt refused with the generic message is re-sent, and
// the retry's result reaches the caller.
func TestSend_ARevokedSnapshotIsRetriedAndNotSurfaced(t *testing.T) {
	server := outdatedServer(t, func(run int64) string {
		if run == 1 {
			return revokedMessage
		}
		return ""
	})

	result, err := Send(context.Background(), server.socket, "MATCH (s:Spec) RETURN s.key")
	if err != nil {
		t.Fatalf("a revoked snapshot reached the caller as %v; it is retried under the retry policy "+
			"and not surfaced on its first occurrence", err)
	}
	if got := server.runs.Load(); got != 2 {
		t.Errorf("the server saw %d RUN message(s), want 2: the statement must be re-sent", got)
	}
	if len(result.Rows) != 1 {
		t.Errorf("rows = %d, want the retry's own result", len(result.Rows))
	}
}

// TestSend_ARetryExhaustedOnRevokedSnapshotsReportsTheRevokedSnapshot is
// criterion 107 at the exchange: every attempt refused with the generic message
// exhausts the policy as FailureRevoked, carrying the engine's code and message.
func TestSend_ARetryExhaustedOnRevokedSnapshotsReportsTheRevokedSnapshot(t *testing.T) {
	server := outdatedServer(t, func(int64) string { return revokedMessage })

	failure := exhaustedKind(t, server)
	if failure.Kind != FailureRevoked {
		t.Errorf("kind = %v, want FailureRevoked: a message under the shared code that does not "+
			"contain %q is a revoked snapshot", failure.Kind, conflictMarker)
	}
	if failure.Code != outdatedCode || failure.Diagnostic != revokedMessage {
		t.Errorf("code, diagnostic = %q, %q; want the engine's own %q, %q",
			failure.Code, failure.Diagnostic, outdatedCode, revokedMessage)
	}
}

// TestSend_TheEnginesConflictMessageIsStillAConflict is criterion 108 at the
// exchange: the message the real engine forwards for a lost conflict exhausts
// the policy as FailureConflict, not as FailureRevoked.
func TestSend_TheEnginesConflictMessageIsStillAConflict(t *testing.T) {
	message := engineConflictMessage(t)
	server := outdatedServer(t, func(int64) string { return message })

	if failure := exhaustedKind(t, server); failure.Kind != FailureConflict {
		t.Errorf("kind = %v, want FailureConflict for the engine's own conflict message %q",
			failure.Kind, message)
	}
}

// TestSend_AWrappedConflictMessageIsStillAConflict is the third outcome of
// criterion 109: the engine's conflict message with further text placed before
// and after it is still a conflict, because the split is a substring match.
func TestSend_AWrappedConflictMessageIsStillAConflict(t *testing.T) {
	wrapped := "cypher: statement aborted: " + engineConflictMessage(t) + " (attempt context follows)"
	server := outdatedServer(t, func(int64) string { return wrapped })

	if failure := exhaustedKind(t, server); failure.Kind != FailureConflict {
		t.Errorf("kind = %v, want FailureConflict for the wrapped conflict message %q",
			failure.Kind, wrapped)
	}
}

// TestSend_AMixedRunReportsTheLastAttemptsCondition is criterion 110 at the
// exchange. Each run alternates between the two messages over its first four
// attempts and then holds the condition it must end on, so the last attempt's
// condition is known whatever number of attempts the jittered walk makes — it
// makes more than the fixed ladder's six by construction — and each run met
// the other condition before its last attempt. A client that reported the
// first attempt's condition fails one run, and a client that reported either
// condition whenever it occurred fails the other.
func TestSend_AMixedRunReportsTheLastAttemptsCondition(t *testing.T) {
	conflict := engineConflictMessage(t)

	cases := []struct {
		name  string
		first string
		last  string
		want  Failure
	}{
		{"a run that ends on a lost conflict", revokedMessage, conflict, FailureConflict},
		{"a run that ends on a revoked snapshot", conflict, revokedMessage, FailureRevoked},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			server := outdatedServer(t, func(run int64) string {
				switch run {
				case 1, 3:
					return c.first
				default:
					return c.last
				}
			})
			failure := exhaustedKind(t, server)
			if failure.Kind != c.want {
				t.Errorf("kind = %v, want %v: the line written is the one of the condition the LAST "+
					"attempt met (SPEC/GRAPH.md § Concurrency Inside the Server, rule 4)",
					failure.Kind, c.want)
			}
		})
	}
}

// TestOutdatedKind_SplitsByTheConflictMarkerOnly pins the split itself: the
// marker anywhere in the message selects the conflict, and every other message
// — the generic text, an empty one, the marker's words reordered — selects the
// revoked snapshot, the safe default.
func TestOutdatedKind_SplitsByTheConflictMarkerOnly(t *testing.T) {
	cases := []struct {
		message string
		want    Failure
	}{
		{conflictMarker, FailureConflict},
		{"mvcc: serialization conflict in relationship endpoints: the newest version is not visible", FailureConflict},
		{"batch aborted: mvcc: serialization conflict in labels", FailureConflict},
		{revokedMessage, FailureRevoked},
		{"", FailureRevoked},
		{"serialization conflict", FailureRevoked},
		{"mvcc: snapshot too old: the versions retained for this reader exceeded the retention budget", FailureRevoked},
	}
	for _, c := range cases {
		if got := outdatedKind(c.message); got != c.want {
			t.Errorf("outdatedKind(%q) = %v, want %v", c.message, got, c.want)
		}
	}
}
