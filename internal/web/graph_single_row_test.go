package web

// A single row larger than the client accepts in one message, on the graph data
// endpoint (SPEC/WEB.md § Query-Bar Error Handling, rule 16; § What Is Logged;
// acceptance criterion 310 at the endpoint).
//
// The server here is scripted, so a RECORD one byte over the protocol library's
// limit on one message can be answered without a graph that holds one; the real
// engine's half of criterion 310 is driven against the binary by
// tests/test_35_web_interface.py.

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/FlavioCFOliveira/GoGraph/bolt/packstream"
	"github.com/FlavioCFOliveira/GoGraph/bolt/proto"
	"github.com/FlavioCFOliveira/Groadmap/internal/graphclient"
)

// webSingleRowHead is the fixed part of the single-row line of
// SPEC/COMMANDS.md § Client Error Cases after its `Error: graph engine error: `
// head, behind the endpoint's own `query failed to execute: ` prefix. The
// protocol library's error text follows it.
const webSingleRowHead = "query failed to execute: graph result has a single row larger than the client " +
	"accepts in one message; nothing was printed, and any change the statement made was committed. " +
	"Narrow the RETURN to fewer or smaller values: "

// webLostConnection is rule 10's lost-connection text, which this failure is not.
const webLostConnection = "query failed to execute: the connection to the graph server was lost; " +
	"the statement's outcome is unknown"

// oversizedRecord returns a one-column RECORD of one STRING32 value whose
// reassembled message is one byte longer than the chunk reader's limit, read
// from the library's own declaration.
func oversizedRecord() []byte {
	length := proto.DefaultMaxMessageBytes + 1
	size := length - 8
	msg := make([]byte, 0, length)
	msg = append(msg, 0xB1, proto.TagRecord, 0x91, 0xD2)
	msg = binary.BigEndian.AppendUint32(msg, uint32(size)) //nolint:gosec // G115: size is just above the reader's limit, far below 2^32
	return append(msg, bytes.Repeat([]byte("x"), size)...)
}

// TestServedGraphError_TheSingleRowLineIsTheClientsOwn pins rule 16's wording:
// an execution failure answered 400, whose `error` is the single-row line ending
// with the library's error text, and not the lost-connection text of rule 10.
func TestServedGraphError_TheSingleRowLineIsTheClientsOwn(t *testing.T) {
	const diagnostic = "bolt chunk: cumulative message size exceeds MaxMessageBytes: cap=16777216, attempted=16777220"
	err := servedGraphError(context.Background(), "/tmp/graph.sock", &graphclient.SendError{
		Kind: graphclient.FailureMessageTooLarge, Diagnostic: diagnostic,
	})
	queryErr, ok := asGraphQueryError(err)
	if !ok {
		t.Fatalf("the served single-row failure is %T, want a query-bar failure answered 400", err)
	}
	if _, unavailable := asGraphUnavailable(err); unavailable {
		t.Error("a single row too large was classified as the unavailable condition, answered 503")
	}
	if queryErr.Kind != graphErrExecution {
		t.Errorf("kind = %q, want %q", queryErr.Kind, graphErrExecution)
	}
	if queryErr.Reason != webSingleRowHead+diagnostic {
		t.Errorf("error = %q, want %q", queryErr.Reason, webSingleRowHead+diagnostic)
	}
	if queryErr.Reason == webLostConnection {
		t.Error("the single-row failure carries the lost-connection text of rule 10")
	}
}

// TestHandleGraphData_ARowOverTheReadersLimitIsAnswered400AndRendersNothing is
// the scripted half of criterion 310: a RECORD one byte over the chunk reader's
// limit is answered 400 `execution` with the single-row line ending with the
// library's error text, no `nodes` and no `edges` member, one PULL and no
// re-send, recorded at WARN; the endpoint goes on serving, and the following
// request with the default query is answered 200.
func TestHandleGraphData_ARowOverTheReadersLimitIsAnswered400AndRendersNothing(t *testing.T) {
	t.Setenv("HOME", shortHome(t))
	name := seedRoadmap(t, "release-train")
	socket, err := graphclient.SocketPath(name)
	if err != nil {
		t.Fatalf("deriving the socket: %v", err)
	}
	end := encodedMessage(t, &proto.Success{Metadata: map[string]packstream.Value{"has_more": false}})
	record := oversizedRecord()
	pulls := pulledBoltServer(t, socket, func(pull int) [][]byte {
		if pull == 1 {
			return [][]byte{record, end}
		}
		return [][]byte{end}
	})

	buf := captureLog(t)
	query := url.Values{"q": {"RETURN reduce(s = 'x', i IN range(1, 24) | s + s) AS s"}}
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
	message, _ := body["error"].(string)
	if !strings.HasPrefix(message, webSingleRowHead) {
		t.Errorf("error = %q, want it to begin %q", message, webSingleRowHead)
	}
	if tail := strings.TrimPrefix(message, webSingleRowHead); !strings.Contains(tail, proto.ErrMessageTooLarge.Error()) {
		t.Errorf("the line ends with %q, want the chunk reader's own error text", tail)
	}
	if message == webLostConnection {
		t.Error("the error is the lost-connection text of rule 10")
	}
	for _, member := range []string{"nodes", "edges"} {
		if _, present := body[member]; present {
			t.Errorf("the body carries a %q member; nothing of the result is rendered", member)
		}
	}
	if got := pulls.snapshot(); len(got) != 1 {
		t.Errorf("the server saw %d PULL message(s), want 1: the request is not re-sent", len(got))
	}
	record0 := oneRecord(t, buf)
	mustContainAll(t, record0, "level=WARN", `msg="graph query bar request failed"`,
		"kind="+graphErrExecution, "status=400")

	if next := doGraphData(t, name, nil); next.Code != http.StatusOK {
		t.Errorf("the following default-query request: status = %d, want 200; body=%.300q",
			next.Code, next.Body.String())
	}
}
