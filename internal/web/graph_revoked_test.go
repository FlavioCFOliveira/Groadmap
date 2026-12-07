package web

// The revoked snapshot on the graph data endpoint (SPEC/WEB.md § Query-Bar Error
// Handling, rules 11 and 14; acceptance criterion 307).
//
// The server here is scripted, for the reason graph_batched_point_test.go gives
// for criterion 306: the server this package starts is a child process, and only
// an in-process server can be given the one-byte retention budget and the
// fixture that holds a read open while its snapshot is revoked. The real engine's
// revocation, its retry and its messages are established in internal/graphserve
// (revoked_test.go); what this file establishes is what the endpoint does with
// exactly those messages.

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/FlavioCFOliveira/GoGraph/bolt/packstream"
	"github.com/FlavioCFOliveira/GoGraph/bolt/proto"
	"github.com/FlavioCFOliveira/Groadmap/internal/backoff"
	"github.com/FlavioCFOliveira/Groadmap/internal/graphclient"
)

// The two lines of SPEC/COMMANDS.md § Client Error Cases this file compares
// against, after their `Error: graph engine error: ` head, behind the endpoint's
// own `query failed to execute: ` prefix.
const (
	webRevokedLine = "query failed to execute: graph read snapshot revoked: concurrent writes outpaced " +
		"the read and its snapshot was revoked on every attempt within the 2.5s retry budget; nothing " +
		"was written. The statement is valid — run it again, narrow the read, or run it when writes " +
		"are quieter."
	webContentionLine = "query failed to execute: graph write conflict: another writer committed first " +
		"on every attempt within the 2.5s retry budget; nothing was written. The statement is valid — " +
		"run it again, and spread concurrent writes across distinct nodes."
	webRevokedMessage = "An internal error occurred. See server logs for details (session: 7c1e0a94b2d35f68)."
)

// webEngineConflictMessage reads the conflict message captured from the real
// engine, which internal/graphserve re-captures on every run.
func webEngineConflictMessage(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("../graphclient/testdata/engine_conflict_message.txt")
	if err != nil {
		t.Fatalf("reading the captured conflict message: %v", err)
	}
	return strings.TrimSuffix(string(raw), "\n")
}

// sequencedBoltServer answers the RUN numbered n on the roadmap's derived socket
// with Neo.TransientError.Transaction.Outdated and message(n), or, when
// message(n) is empty, with one Spec node. It counts the RUNs.
func sequencedBoltServer(t *testing.T, socket string, message func(run int64) string) *atomic.Int64 {
	t.Helper()
	ln, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatalf("binding %s: %v", socket, err)
	}
	runs := &atomic.Int64{}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, acceptErr := ln.Accept()
			if acceptErr != nil {
				return
			}
			go sequencedBoltSession(conn, runs, message)
		}
	}()
	t.Cleanup(func() {
		_ = ln.Close() //nolint:errcheck // the scripted listener is done with
		<-done
	})
	return runs
}

// sequencedBoltSession drives one connection of sequencedBoltServer.
func sequencedBoltSession(conn net.Conn, runs *atomic.Int64, message func(run int64) string) {
	defer conn.Close() //nolint:errcheck // the scripted server has nothing to report

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := proto.Negotiate(ctx, conn); err != nil {
		return
	}
	reader := proto.NewChunkedReader(conn)
	writer := proto.NewChunkedWriter(conn)
	for {
		msg, err := reader.ReadMessage()
		if err != nil {
			return
		}
		request, err := proto.DecodeRequest(packstream.NewDecoder(bytes.NewReader(msg)))
		if err != nil {
			return
		}
		responses := []any{&proto.Success{Metadata: map[string]packstream.Value{}}}
		switch request.(type) {
		case *proto.Run:
			if m := message(runs.Add(1)); m != "" {
				responses = []any{&proto.Failure{Code: "Neo.TransientError.Transaction.Outdated", Message: m}}
			} else {
				responses = []any{&proto.Success{Metadata: map[string]packstream.Value{
					"fields": []packstream.Value{"s"}, "qid": int64(-1),
				}}}
			}
		case *proto.Pull:
			node := packstream.Struct{Tag: 0x4E, Fields: []packstream.Value{
				int64(140), []packstream.Value{"Spec"},
				map[string]packstream.Value{"key": "user-authentication"}, "140",
			}}
			responses = []any{
				&proto.Record{Data: []packstream.Value{node}},
				&proto.Success{Metadata: map[string]packstream.Value{"has_more": false}},
			}
		}
		for _, response := range responses {
			var buf bytes.Buffer
			enc := packstream.NewEncoder(&buf)
			if proto.EncodeResponse(enc, response) != nil || enc.Flush() != nil || writer.WriteMessage(buf.Bytes()) != nil {
				return
			}
		}
	}
}

// TestServedGraphError_TheRevokedSnapshotLineIsTheClientsOwn pins rule 14's
// wording: an execution failure, 400 and not the unavailable 503, whose `error`
// is the revoked-snapshot line and carries neither the engine's generic message
// nor the contention line.
func TestServedGraphError_TheRevokedSnapshotLineIsTheClientsOwn(t *testing.T) {
	err := servedGraphError(context.Background(), "/tmp/graph.sock", &graphclient.SendError{
		Kind: graphclient.FailureRevoked,
		Code: "Neo.TransientError.Transaction.Outdated", Diagnostic: webRevokedMessage,
	})
	queryErr, ok := asGraphQueryError(err)
	if !ok {
		t.Fatalf("the served revoked snapshot is %T, want a query-bar failure answered 400", err)
	}
	if _, unavailable := asGraphUnavailable(err); unavailable {
		t.Error("a retry exhausted on revoked snapshots was classified as the unavailable condition, " +
			"answered 503; the server was reached and ran the statement (rule 4)")
	}
	if queryErr.Kind != graphErrExecution {
		t.Errorf("kind = %q, want %q", queryErr.Kind, graphErrExecution)
	}
	if queryErr.Reason != webRevokedLine {
		t.Errorf("error = %q, want %q", queryErr.Reason, webRevokedLine)
	}
	if got := backoff.Total().String(); got != "2.5s" {
		t.Errorf("backoff.Total() renders %q, but the published line names 2.5s", got)
	}
}

// TestHandleGraphData_ARevokedSnapshotIsRetriedAndAnsweredWithTheGraph is the
// first half of criterion 307 as this endpoint observes it: a first attempt
// refused with the engine's revoked-snapshot message is re-sent, and the request
// is answered 200 with the graph the retry read.
func TestHandleGraphData_ARevokedSnapshotIsRetriedAndAnsweredWithTheGraph(t *testing.T) {
	t.Setenv("HOME", shortHome(t))
	name := seedRoadmap(t, "release-train")
	socket, err := graphclient.SocketPath(name)
	if err != nil {
		t.Fatalf("deriving the socket: %v", err)
	}
	runs := sequencedBoltServer(t, socket, func(run int64) string {
		if run == 1 {
			return webRevokedMessage
		}
		return ""
	})

	rec := doGraphData(t, name, url.Values{"q": {"MATCH (s:Spec) RETURN s"}, "limit": {"100"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: a revoked snapshot is retried and not surfaced on its first "+
			"occurrence; body=%q", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "user-authentication") {
		t.Errorf("the body does not carry the node the retry read: %q", rec.Body.String())
	}
	if got := runs.Load(); got != 2 {
		t.Errorf("the server saw %d RUN message(s), want 2: the revoked attempt and its retry", got)
	}
}

// TestHandleGraphData_AnExhaustedOutdatedRetryIsAnsweredWithItsOwnLine is the
// rest of criterion 307: every attempt refused with the revoked-snapshot message
// is answered 400 `execution` with exactly the revoked-snapshot line, and every
// attempt refused with the message the real engine forwards for a lost conflict
// with exactly the contention line — each under the retry policy's full walk,
// and neither with the other's line. A run that met both conditions is answered
// with the line of the condition its last attempt met.
func TestHandleGraphData_AnExhaustedOutdatedRetryIsAnsweredWithItsOwnLine(t *testing.T) {
	conflict := webEngineConflictMessage(t)

	cases := []struct {
		name    string
		message func(run int64) string
		want    string
		notWant string
	}{
		{
			name:    "every attempt met a revoked snapshot",
			message: func(int64) string { return webRevokedMessage },
			want:    webRevokedLine, notWant: webContentionLine,
		},
		{
			name:    "every attempt lost a serialisation conflict",
			message: func(int64) string { return conflict },
			want:    webContentionLine, notWant: webRevokedLine,
		},
		{
			name: "the last attempt met a revoked snapshot after conflicts",
			message: func(run int64) string {
				if run == 1 || run == 3 {
					return conflict
				}
				return webRevokedMessage
			},
			want: webRevokedLine, notWant: webContentionLine,
		},
		{
			name: "the last attempt lost a conflict after revoked snapshots",
			message: func(run int64) string {
				if run == 1 || run == 3 {
					return webRevokedMessage
				}
				return conflict
			},
			want: webContentionLine, notWant: webRevokedLine,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("HOME", shortHome(t))
			name := seedRoadmap(t, "release-train")
			socket, err := graphclient.SocketPath(name)
			if err != nil {
				t.Fatalf("deriving the socket: %v", err)
			}
			runs := sequencedBoltServer(t, socket, c.message)

			rec := doGraphData(t, name, url.Values{"q": {"MATCH (s:Spec) RETURN s"}, "limit": {"100"}})
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400; body=%q", rec.Code, rec.Body.String())
			}
			kind, reason := decodeQueryError(t, rec.Body.Bytes())
			if kind != string(graphErrExecution) {
				t.Errorf("kind = %q, want %q", kind, graphErrExecution)
			}
			if reason != c.want {
				t.Errorf("error = %q, want %q", reason, c.want)
			}
			if reason == c.notWant {
				t.Errorf("error is the other condition's line %q", reason)
			}
			if got := runs.Load(); got <= int64(backoff.Attempts) || got > int64(backoff.JitterAttempts) {
				t.Errorf("the server saw %d RUN message(s), want more than %d and at most %d: the "+
					"endpoint retries under the client's policy and never outside it",
					got, backoff.Attempts, backoff.JitterAttempts)
			}
		})
	}
}
