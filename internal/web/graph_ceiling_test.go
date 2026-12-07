package web

// The received result ceiling on the graph data endpoint (SPEC/WEB.md
// § Query-Bar Error Handling, rule 15; § Graph Query Time Budget, rules 8 and 9;
// acceptance criteria 308 and 309).
//
// The server here is scripted: only a scripted server can answer with records
// whose reassembled lengths total exactly the ceiling, which is the boundary the
// scripted half of criterion 308 names, and only a recording one can count the
// PULL messages criterion 309 counts. The real engine's half of criterion 308 —
// a Cartesian read over 2000 nodes stopped at the ceiling — is driven against
// the binary by tests/test_35_web_interface.py.

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/FlavioCFOliveira/GoGraph/bolt/packstream"
	"github.com/FlavioCFOliveira/GoGraph/bolt/proto"
	"github.com/FlavioCFOliveira/Groadmap/internal/graphclient"
)

// webCeilingLine is the ceiling line of SPEC/COMMANDS.md § Client Error Cases
// after its `Error: graph engine error: ` head, behind the endpoint's own
// `query failed to execute: ` prefix.
const webCeilingLine = "query failed to execute: graph result exceeded the 256 MiB received result " +
	"ceiling; nothing was printed, and any change the statement made was committed. Add a LIMIT, or " +
	"narrow the RETURN to fewer or smaller values."

// encodedMessage encodes one response message as the reassembled bytes a
// ChunkedWriter frames.
func encodedMessage(t *testing.T, response any) []byte {
	t.Helper()
	var buf bytes.Buffer
	enc := packstream.NewEncoder(&buf)
	if err := proto.EncodeResponse(enc, response); err != nil {
		t.Fatalf("encoding %T: %v", response, err)
	}
	if err := enc.Flush(); err != nil {
		t.Fatalf("flushing %T: %v", response, err)
	}
	return buf.Bytes()
}

// recordOfLength encodes a one-column RECORD whose reassembled message is
// exactly length bytes, by sizing its one string so the engine's own encoder
// produces that length.
func recordOfLength(t *testing.T, length int) []byte {
	t.Helper()
	// A STRING32 value (above 65535 bytes) costs five header bytes, and the
	// RECORD's marker, signature and one-element list marker three more.
	const overhead = 8
	msg := encodedMessage(t, &proto.Record{Data: []packstream.Value{strings.Repeat("k", length-overhead)}})
	if len(msg) != length {
		t.Fatalf("a record sized for %d bytes encodes to %d", length, len(msg))
	}
	return msg
}

// pulledBoltServer answers on the roadmap's derived socket: SUCCESS for the
// session's set-up, one column for a RUN, and for the PULL numbered n the
// messages batch(n) returns, each already encoded. It records the n of every
// PULL.
func pulledBoltServer(t *testing.T, socket string, batch func(pull int) [][]byte) *pullLog {
	t.Helper()
	ln, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatalf("binding %s: %v", socket, err)
	}
	log := &pullLog{}
	runSuccess := encodedMessage(t, &proto.Success{Metadata: map[string]packstream.Value{
		"fields": []packstream.Value{"s.key"}, "qid": int64(-1),
	}})
	setupSuccess := encodedMessage(t, &proto.Success{Metadata: map[string]packstream.Value{}})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, acceptErr := ln.Accept()
			if acceptErr != nil {
				return
			}
			go pulledBoltSession(conn, log, runSuccess, setupSuccess, batch)
		}
	}()
	t.Cleanup(func() {
		_ = ln.Close() //nolint:errcheck // the scripted listener is done with
		<-done
	})
	return log
}

// pullLog records the n of every PULL a scripted server received.
type pullLog struct {
	ns []int64
	mu sync.Mutex
}

func (l *pullLog) add(n int64) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.ns = append(l.ns, n)
	return len(l.ns)
}

func (l *pullLog) snapshot() []int64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]int64(nil), l.ns...)
}

// pulledBoltSession drives one connection of pulledBoltServer.
func pulledBoltSession(conn net.Conn, log *pullLog, runSuccess, setupSuccess []byte, batch func(pull int) [][]byte) {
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
		responses := [][]byte{setupSuccess}
		switch m := request.(type) {
		case *proto.Run:
			responses = [][]byte{runSuccess}
		case *proto.Pull:
			responses = batch(log.add(m.N))
		}
		for _, response := range responses {
			if writer.WriteMessage(response) != nil {
				return
			}
		}
	}
}

// TestServedGraphError_TheCeilingLineIsTheClientsOwn pins rule 15's wording: an
// execution failure, 400 and not the unavailable 503, whose `error` is the
// ceiling line with its figure rendered from the client's declaration.
func TestServedGraphError_TheCeilingLineIsTheClientsOwn(t *testing.T) {
	err := servedGraphError(context.Background(), "/tmp/graph.sock", &graphclient.SendError{
		Kind: graphclient.FailureResultCeiling,
	})
	queryErr, ok := asGraphQueryError(err)
	if !ok {
		t.Fatalf("the served ceiling failure is %T, want a query-bar failure answered 400", err)
	}
	if _, unavailable := asGraphUnavailable(err); unavailable {
		t.Error("a result over the ceiling was classified as the unavailable condition, answered 503")
	}
	if queryErr.Kind != graphErrExecution {
		t.Errorf("kind = %q, want %q", queryErr.Kind, graphErrExecution)
	}
	if queryErr.Reason != webCeilingLine {
		t.Errorf("error = %q, want %q", queryErr.Reason, webCeilingLine)
	}
	if !strings.Contains(graphResultCeilingLine(), " "+graphclient.ReceivedResultCeilingFigure()+" ") {
		t.Errorf("the line does not render its figure from graphclient.ReceivedResultCeiling: %q",
			graphResultCeilingLine())
	}
}

// ceilingRecords returns the encoded records of a result whose reassembled
// lengths total graphclient.ReceivedResultCeiling plus extra bytes: 256 records
// of one mebibyte, the last carrying the extra bytes.
func ceilingRecords(t *testing.T, extra int) [][]byte {
	t.Helper()
	const mebibyte = 1 << 20
	count := int(graphclient.ReceivedResultCeiling / mebibyte)
	if int64(count)*mebibyte != graphclient.ReceivedResultCeiling {
		t.Fatalf("the ceiling %d is not a whole number of mebibytes", graphclient.ReceivedResultCeiling)
	}
	whole := recordOfLength(t, mebibyte)
	out := make([][]byte, 0, count+1)
	for range count - 1 {
		out = append(out, whole)
	}
	return append(out, recordOfLength(t, mebibyte+extra))
}

// TestHandleGraphData_AResultOverTheCeilingIsAnswered400AndRendersNothing is the
// scripted half of criterion 308: records totalling exactly the ceiling are
// answered 200, and the same records with one byte more are answered 400
// `execution` with exactly the ceiling line, no `nodes` and no `edges` member,
// one PULL and no re-send, recorded at WARN. A statement carrying its own LIMIT
// is used, so the endpoint injects none: the ceiling applies regardless.
func TestHandleGraphData_AResultOverTheCeilingIsAnswered400AndRendersNothing(t *testing.T) {
	end := encodedMessage(t, &proto.Success{Metadata: map[string]packstream.Value{"has_more": false}})
	query := url.Values{"q": {"MATCH (s:Spec) RETURN s.key LIMIT 100000000"}, "limit": {"100"}}

	t.Run("exactly at the ceiling", func(t *testing.T) {
		t.Setenv("HOME", shortHome(t))
		name := seedRoadmap(t, "release-train")
		socket, err := graphclient.SocketPath(name)
		if err != nil {
			t.Fatalf("deriving the socket: %v", err)
		}
		records := ceilingRecords(t, 0)
		pulledBoltServer(t, socket, func(int) [][]byte { return append(records, end) })

		rec := doGraphData(t, name, query)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200: a result whose records total exactly the ceiling is "+
				"within it; body=%.300q", rec.Code, rec.Body.String())
		}
	})

	t.Run("one byte over the ceiling", func(t *testing.T) {
		t.Setenv("HOME", shortHome(t))
		name := seedRoadmap(t, "release-train")
		socket, err := graphclient.SocketPath(name)
		if err != nil {
			t.Fatalf("deriving the socket: %v", err)
		}
		records := ceilingRecords(t, 1)
		pulls := pulledBoltServer(t, socket, func(int) [][]byte { return append(records, end) })

		buf := captureLog(t)
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/roadmaps/"+name+"/graph/data?"+query.Encode(), nil)
		handler().ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400; body=%.300q", rec.Code, rec.Body.String())
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decoding the body: %v", err)
		}
		if body["kind"] != graphErrExecution {
			t.Errorf("kind = %v, want %q", body["kind"], graphErrExecution)
		}
		if body["error"] != webCeilingLine {
			t.Errorf("error = %v, want %q", body["error"], webCeilingLine)
		}
		for _, member := range []string{"nodes", "edges"} {
			if _, present := body[member]; present {
				t.Errorf("the body carries a %q member; nothing of a result over the ceiling is rendered", member)
			}
		}
		if got := pulls.snapshot(); len(got) != 1 {
			t.Errorf("the server saw %d PULL message(s), want 1: the request is not re-sent", len(got))
		}
		record := oneRecord(t, buf)
		mustContainAll(t, record, "level=WARN", `msg="graph query bar request failed"`,
			"kind="+graphErrExecution, "status=400")
	})
}

// TestHandleGraphData_PullsInBatchesOf1000 is criterion 309: the endpoint
// receives through the client the CLI uses, so a result of 2500 rows in three
// batches makes the server receive exactly three PULLs of n 1000 and none of
// n -1.
func TestHandleGraphData_PullsInBatchesOf1000(t *testing.T) {
	t.Setenv("HOME", shortHome(t))
	name := seedRoadmap(t, "release-train")
	socket, err := graphclient.SocketPath(name)
	if err != nil {
		t.Fatalf("deriving the socket: %v", err)
	}
	row := encodedMessage(t, &proto.Record{Data: []packstream.Value{"spec/payments/capture"}})
	pulls := pulledBoltServer(t, socket, func(pull int) [][]byte {
		rows := 1000
		if pull == 3 {
			rows = 500
		}
		out := make([][]byte, 0, rows+1)
		for range rows {
			out = append(out, row)
		}
		return append(out, encodedMessage(t, &proto.Success{Metadata: map[string]packstream.Value{
			"has_more": pull < 3,
		}}))
	})

	rec := doGraphData(t, name, url.Values{"q": {"MATCH (s:Spec) RETURN s.key LIMIT 5000"}, "limit": {"100"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%.300q", rec.Code, rec.Body.String())
	}
	got := pulls.snapshot()
	if len(got) != 3 {
		t.Fatalf("the server saw PULL n values %v, want three of 1000", got)
	}
	for i, n := range got {
		if n != 1000 {
			t.Errorf("PULL %d carried n = %d, want 1000 and never -1", i+1, n)
		}
	}
}
