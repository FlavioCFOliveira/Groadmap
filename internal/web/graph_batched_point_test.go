package web

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/FlavioCFOliveira/GoGraph/bolt/packstream"
	"github.com/FlavioCFOliveira/GoGraph/bolt/proto"
	"github.com/FlavioCFOliveira/Groadmap/internal/graphclient"
	"github.com/FlavioCFOliveira/Groadmap/internal/graphjson"
)

// The batched statement on the graph data endpoint (SPEC/WEB.md § Query-Bar Error
// Handling, rule 13; acceptance criterion 306) and the point value it publishes
// (SPEC/DATA_FORMATS.md § Graph View Data, rule 2; acceptance criterion 304).

// The batched-statement lines of SPEC/COMMANDS.md § Client Error Cases after
// their `Error: graph engine error: ` head, which the endpoint's `error` carries
// after its own `query failed to execute: ` prefix. internal/commands holds the
// same text against the CLI's lines; this package cannot import it.
const (
	webBatchedCountHead = "query failed to execute: graph batched write stopped before completing and " +
		"was not retried; "
	webBatchedCountTail = " batch(es) committed before the failure remain committed. Read the graph " +
		"back before running the statement again: "
	webBatchedUnknownHead = "query failed to execute: graph batched write stopped before completing and " +
		"was not retried; some batches may have been committed before the failure, and their number " +
		"is unknown. Read the graph back before running the statement again: "
)

// TestServedGraphError_TheBatchedLinesAreTheClientsOwn pins rule 13's wording:
// an execution failure, 400 and not the unavailable 503, whose `error` is the
// batched-statement line in the form the client's count selects.
func TestServedGraphError_TheBatchedLinesAreTheClientsOwn(t *testing.T) {
	const conflictDiagnostic = "cypher: CALL { … } IN TRANSACTIONS failed in batch 3, which was rolled " +
		"back; 2 earlier batch(es) remain committed: mvcc: serialization conflict in node properties"
	// internalCauseDiagnostic is what the engine's server forwards for a cause
	// internal to the engine: its description, then the generic text naming a
	// session in place of the cause. withoutDescriptionDiagnostic carries no
	// description in the form the client reads — an engine that reworded or
	// withheld it — and is the case the unknown-count line exists for.
	const internalCauseDiagnostic = "cypher: CALL { … } IN TRANSACTIONS failed in batch 4, which was rolled " +
		"back; 3 earlier batch(es) remain committed: An internal error occurred. See server logs for " +
		"details (session: 2fe0eed8e9a883ec)."
	const withoutDescriptionDiagnostic = "An internal error occurred. See server logs for details (session: 2fe0eed8e9a883ec)."

	cases := []struct {
		name       string
		committed  int64
		diagnostic string
		want       string
	}{
		{"the engine states the count", 2, conflictDiagnostic, webBatchedCountHead + "2" + webBatchedCountTail + conflictDiagnostic},
		{"an internal cause after the count", 3, internalCauseDiagnostic, webBatchedCountHead + "3" + webBatchedCountTail + internalCauseDiagnostic},
		{"the diagnostic does not state the count", -1, withoutDescriptionDiagnostic, webBatchedUnknownHead + withoutDescriptionDiagnostic},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := servedGraphError(context.Background(), "/tmp/graph.sock", &graphclient.SendError{
				Kind: graphclient.FailureBatched, Code: "Neo.DatabaseError.Statement.ExecutionFailed",
				Diagnostic: c.diagnostic, Committed: c.committed,
			})
			queryErr, ok := asGraphQueryError(err)
			if !ok {
				t.Fatalf("the served batched failure is %T, want a query-bar failure answered 400", err)
			}
			if _, unavailable := asGraphUnavailable(err); unavailable {
				t.Error("a batched statement that stopped was classified as the unavailable condition, " +
					"answered 503; the server was reached and ran the statement")
			}
			if queryErr.Kind != graphErrExecution {
				t.Errorf("kind = %q, want %q", queryErr.Kind, graphErrExecution)
			}
			if queryErr.Reason != c.want {
				t.Errorf("error = %q, want %q", queryErr.Reason, c.want)
			}
		})
	}
}

// TestHandleGraphData_ABatchedStatementIsAnsweredWithWhatRemainsCommitted is the
// first half of criterion 306 against a real server: the statement divides by
// zero in its fourth batch, the endpoint answers 400 with the line stating that
// three batches remain committed — the engine's server forwards its description
// for every cause — and a read-back finds the three
// committed batches exactly once, which establishes that the endpoint did not
// re-send the statement.
func TestHandleGraphData_ABatchedStatementIsAnsweredWithWhatRemainsCommitted(t *testing.T) {
	t.Setenv("HOME", shortHome(t))
	name := seedRoadmap(t, "release-train")
	serveGraph(t, name)
	socket, err := graphclient.SocketPath(name)
	if err != nil {
		t.Fatalf("deriving the socket: %v", err)
	}

	rec := doGraphData(t, name, url.Values{
		"q":     {"UNWIND [1, 2, 3, 0, 5] AS i CALL { WITH i CREATE (:Probe {v: 10 / i}) } IN TRANSACTIONS OF 1 ROWS"},
		"limit": {"100"},
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%q", rec.Code, rec.Body.String())
	}
	kind, reason := decodeQueryError(t, rec.Body.Bytes())
	if kind != string(graphErrExecution) {
		t.Errorf("kind = %q, want %q", kind, graphErrExecution)
	}
	if countHead := webBatchedCountHead + "3" + webBatchedCountTail; !strings.HasPrefix(reason, countHead) ||
		len(reason) == len(countHead) {
		t.Errorf("error = %q, want the batched line stating that 3 batches remain committed, followed by "+
			"the engine's diagnostic", reason)
	}
	if strings.HasPrefix(reason, webBatchedUnknownHead) {
		t.Errorf("error = %q is the unknown-count line; the engine transmitted the count", reason)
	}

	result := sendOrFail(t, socket, "MATCH (p:Probe) RETURN p.v ORDER BY p.v")
	got := make([]string, 0, len(result.Rows))
	for _, row := range result.Rows {
		got = append(got, row[0].String())
	}
	if strings.Join(got, ",") != "3,5,10" {
		t.Errorf("the store holds Probe values %v, want exactly 3, 5 and 10: a re-send would have "+
			"created them a second time", got)
	}
}

// failingBoltServer answers every RUN on the roadmap's derived socket with one
// FAILURE and counts the RUNs, so a re-send is observable.
func failingBoltServer(t *testing.T, socket, code, message string) *atomic.Int64 {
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
			go failingBoltSession(conn, runs, code, message)
		}
	}()
	t.Cleanup(func() {
		_ = ln.Close() //nolint:errcheck // the scripted listener is done with
		<-done
	})
	return runs
}

// failingBoltSession drives one connection: handshake, SUCCESS for the session
// set-up, and the FAILURE for a RUN.
func failingBoltSession(conn net.Conn, runs *atomic.Int64, code, message string) {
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
		var response any = &proto.Success{Metadata: map[string]packstream.Value{}}
		if _, isRun := request.(*proto.Run); isRun {
			runs.Add(1)
			response = &proto.Failure{Code: code, Message: message}
		}
		var buf bytes.Buffer
		enc := packstream.NewEncoder(&buf)
		if proto.EncodeResponse(enc, response) != nil || enc.Flush() != nil || writer.WriteMessage(buf.Bytes()) != nil {
			return
		}
	}
}

// TestHandleGraphData_ABatchedConflictIsAnsweredWithTheCount is the second half
// of criterion 306 as this endpoint observes it: the failure the engine's server
// gives a batched statement whose third batch lost a serialisation conflict — the
// batched code, carrying the engine's description that two batches remain
// committed — is answered 400 with the count line, and the statement is sent
// exactly once.
//
// The conflict itself is produced deterministically against a real server in
// internal/graphserve (TestServer_ABatchedStatementWhoseBatchLosesAConflictReportsTheCount),
// whose engine can be given the fixture that holds the third batch open; the
// server this package starts is a child process and cannot. What that test
// establishes is the code and the description the real engine gives; what this
// one establishes is what the endpoint does with exactly them.
func TestHandleGraphData_ABatchedConflictIsAnsweredWithTheCount(t *testing.T) {
	t.Setenv("HOME", shortHome(t))
	name := seedRoadmap(t, "release-train")
	socket, err := graphclient.SocketPath(name)
	if err != nil {
		t.Fatalf("deriving the socket: %v", err)
	}
	const diagnostic = "cypher: CALL { … } IN TRANSACTIONS failed in batch 3, which was rolled back; " +
		"2 earlier batch(es) remain committed: mvcc: serialization conflict in node properties: the " +
		"newest version is not visible to this transaction"
	runs := failingBoltServer(t, socket, "Neo.DatabaseError.Statement.ExecutionFailed", diagnostic)

	rec := doGraphData(t, name, url.Values{
		"q": {"UNWIND [1, 2, 3] AS i CALL { WITH i MATCH (h:Hot {key: 'release-train'}) SET h.v = i " +
			"CREATE (:Probe {v: i}) } IN TRANSACTIONS OF 1 ROWS"},
		"limit": {"100"},
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%q", rec.Code, rec.Body.String())
	}
	kind, reason := decodeQueryError(t, rec.Body.Bytes())
	if kind != string(graphErrExecution) {
		t.Errorf("kind = %q, want %q", kind, graphErrExecution)
	}
	if want := webBatchedCountHead + "2" + webBatchedCountTail + diagnostic; reason != want {
		t.Errorf("error = %q, want %q", reason, want)
	}
	if got := runs.Load(); got != 1 {
		t.Errorf("the server saw %d RUN message(s), want 1: the endpoint must not re-send a batched "+
			"statement, under the retry policy or otherwise", got)
	}
}

// TestHandleGraphData_APointIsPublishedAsThePointObject is criterion 304: the
// `at` property of the two Place nodes is exactly the point object in two and in
// three dimensions, member for member the object the CLI's mapping publishes for
// the same node — `rmp graph client` maps the served value through the same
// graphjson.Value this comparison calls.
func TestHandleGraphData_APointIsPublishedAsThePointObject(t *testing.T) {
	t.Setenv("HOME", shortHome(t))
	name := seedRoadmap(t, "release-train")
	serveGraph(t, name)
	socket, err := graphclient.SocketPath(name)
	if err != nil {
		t.Fatalf("deriving the socket: %v", err)
	}
	sendOrFail(t, socket, "CREATE (:Place {key: 'office', at: point({x: 1.5, y: -2})}), "+
		"(:Place {key: 'summit', at: point({longitude: 12.5, latitude: 55.25, height: 30})})")

	rec := doGraphData(t, name, url.Values{"q": {"MATCH (p:Place) RETURN p"}, "limit": {"100"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%q", rec.Code, rec.Body.String())
	}
	var body struct {
		Nodes []struct {
			Properties map[string]json.RawMessage `json:"properties"`
		} `json:"nodes"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding the body: %v; body=%q", err, rec.Body.String())
	}
	web := map[string]string{}
	for _, node := range body.Nodes {
		var key string
		if err := json.Unmarshal(node.Properties["key"], &key); err != nil {
			t.Fatalf("a Place node carries no string key: %v", err)
		}
		var compact bytes.Buffer
		if err := json.Compact(&compact, node.Properties["at"]); err != nil {
			t.Fatalf("the %s node's at property is not JSON: %v", key, err)
		}
		web[key] = compact.String()
	}

	want := map[string]string{
		"office": `{"srid":7203,"x":1.5,"y":-2}`,
		"summit": `{"srid":4979,"x":12.5,"y":55.25,"z":30}`,
	}
	for key, at := range want {
		if web[key] != at {
			t.Errorf("the %s node's at property is %s on the endpoint, want exactly %s", key, web[key], at)
		}
	}

	// The CLI's surface for the same property.
	result := sendOrFail(t, socket, "MATCH (p:Place) RETURN p.key, p.at")
	if len(result.Rows) != len(want) {
		t.Fatalf("the CLI read back %d Place nodes, want %d", len(result.Rows), len(want))
	}
	for _, row := range result.Rows {
		key, _ := graphjson.Value(row[0], nil).(string)
		cli, err := json.Marshal(graphjson.Value(row[1], nil))
		if err != nil {
			t.Fatalf("encoding the CLI's value: %v", err)
		}
		if string(cli) != web[key] {
			t.Errorf("the %s node's at property is %s on the CLI and %s on the endpoint; the two "+
				"surfaces must publish one object", key, cli, web[key])
		}
	}
}
