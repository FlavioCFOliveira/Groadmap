package graphclient

// The received result ceiling and the batched PULL (SPEC/GRAPH.md § Received
// Result Ceiling, rules 1 to 8; acceptance criteria 111, 113, 114 and 116).
//
// The boundary is driven through send, which takes the ceiling as a parameter,
// at a ceiling of a few kilobytes: the production ceiling's worth of records,
// 256 MiB, decoded under the race detector is a cost no unit test needs to pay
// to establish where the boundary falls. Send itself passes the one declaration,
// ReceivedResultCeiling, whose value TestReceivedResultCeiling_IsTheDeclaredValue
// pins; the boundary at the production value is driven end to end against the
// binary by tests/test_55_error_string_parity.py.
//
// The lengths a script's records total are computed by encoding each RECORD
// with the engine's own proto package, independently of the client's counting,
// so a client that counted anything other than the reassembled message would
// put the boundary somewhere else and fail here.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/FlavioCFOliveira/GoGraph/bolt/packstream"
	"github.com/FlavioCFOliveira/GoGraph/bolt/proto"
	"github.com/FlavioCFOliveira/GoGraph/cypher/expr"
)

// recordLength is the length of rec's message as reassembled from its chunks:
// the PackStream encoding of the RECORD structure, encoded by the engine's own
// proto package.
func recordLength(t *testing.T, rec *proto.Record) int64 {
	t.Helper()
	var buf bytes.Buffer
	enc := packstream.NewEncoder(&buf)
	if err := proto.EncodeResponse(enc, rec); err != nil {
		t.Fatalf("encoding a record: %v", err)
	}
	if err := enc.Flush(); err != nil {
		t.Fatalf("flushing a record: %v", err)
	}
	return int64(buf.Len())
}

// taskRecords returns n one-column records naming task specifications, each
// distinct so their order is observable.
func taskRecords(n int) []*proto.Record {
	out := make([]*proto.Record, n)
	for i := range out {
		out[i] = &proto.Record{Data: []packstream.Value{
			fmt.Sprintf("spec/payments/capture-%04d: settle the authorised amount", i),
		}}
	}
	return out
}

// totalLength sums the reassembled lengths of records.
func totalLength(t *testing.T, records []*proto.Record) int64 {
	t.Helper()
	var total int64
	for _, rec := range records {
		total += recordLength(t, rec)
	}
	return total
}

// recordsThenSuccess answers one PULL with records and the SUCCESS that ends the
// result.
func recordsThenSuccess(records []*proto.Record) exchange {
	responses := make([]any, 0, len(records)+1)
	for _, rec := range records {
		responses = append(responses, rec)
	}
	responses = append(responses, &proto.Success{Metadata: map[string]packstream.Value{"has_more": false}})
	return exchange{responses: responses}
}

// singleBatchServer answers every RUN with one column and every PULL with
// records followed by the SUCCESS that ends the result.
func singleBatchServer(t *testing.T, records []*proto.Record) *scriptedServer {
	t.Helper()
	return startScriptedServer(t, func(request any, runCount int64) exchange {
		return defaultSession(request, func(request any, _ int64) exchange {
			switch request.(type) {
			case *proto.Run:
				return runSuccess("s.key")
			case *proto.Pull:
				return recordsThenSuccess(records)
			default:
				return ok()
			}
		}, runCount)
	})
}

// requireCeilingFailure requires err to be the ceiling's failure.
func requireCeilingFailure(t *testing.T, result *Result, err error) {
	t.Helper()
	var sendErr *SendError
	if !errors.As(err, &sendErr) {
		t.Fatalf("error = %v (%T), want a *SendError of kind FailureResultCeiling", err, err)
	}
	if sendErr.Kind != FailureResultCeiling {
		t.Fatalf("kind = %v (%v), want FailureResultCeiling", sendErr.Kind, sendErr)
	}
	if isRetriable(err) {
		t.Error("the ceiling's failure is retriable; the same statement over the same graph returns " +
			"the same result, so it must never be re-sent (rule 6)")
	}
	if result != nil {
		t.Errorf("a result over the ceiling returned %d row(s); no part of it may be returned (rule 6)",
			len(result.Rows))
	}
}

// TestReceivedResultCeiling_IsTheDeclaredValue pins the declaration criterion
// 111 asserts: 268,435,456 bytes, rendered as the figure the published lines
// carry, and the batch size of rule 1.
func TestReceivedResultCeiling_IsTheDeclaredValue(t *testing.T) {
	if ReceivedResultCeiling != 268435456 {
		t.Errorf("ReceivedResultCeiling = %d, want 268435456 (SPEC/GRAPH.md § Received Result "+
			"Ceiling, rule 2)", ReceivedResultCeiling)
	}
	if got := ReceivedResultCeilingFigure(); got != "256 MiB" {
		t.Errorf("ReceivedResultCeilingFigure() = %q, want %q", got, "256 MiB")
	}
	if got := ceilingFigure(3 << 20); got != "3 MiB" {
		t.Errorf("ceilingFigure(3 MiB) = %q: the figure is rendered from the value, not written", got)
	}
	if got := ceilingFigure(1500); got != "1500 bytes" {
		t.Errorf("ceilingFigure(1500) = %q, want %q: a value that is not whole mebibytes renders "+
			"exactly", got, "1500 bytes")
	}
	if pullBatchSize != 1000 {
		t.Errorf("pullBatchSize = %d, want 1000 (rule 1)", pullBatchSize)
	}
}

// TestSend_AResultAtTheCeilingIsReceivedWholeAndOneByteOverIsNot is criterion
// 111's boundary: records totalling exactly the ceiling are received whole and
// in order, and the same records with one byte added to the last fail with the
// ceiling's failure on the one attempt (rules 3, 4 and 6).
func TestSend_AResultAtTheCeilingIsReceivedWholeAndOneByteOverIsNot(t *testing.T) {
	records := taskRecords(40)
	ceiling := totalLength(t, records)

	t.Run("exactly at the ceiling", func(t *testing.T) {
		server := singleBatchServer(t, records)
		result, err := send(context.Background(), server.socket, "MATCH (s:Spec) RETURN s.key", ceiling)
		if err != nil {
			t.Fatalf("send at exactly the ceiling (%d bytes): %v", ceiling, err)
		}
		if got := len(result.Rows); got != len(records) {
			t.Fatalf("rows = %d, want %d", got, len(records))
		}
		for i, rec := range records {
			if got, want := result.Rows[i][0], expr.StringValue(rec.Data[0].(string)); got != want {
				t.Fatalf("row %d = %v, want %v: the rows are published in the order sent", i, got, want)
			}
		}
	})

	t.Run("one byte over the ceiling", func(t *testing.T) {
		over := append([]*proto.Record{}, records...)
		last := over[len(over)-1].Data[0].(string)
		over[len(over)-1] = &proto.Record{Data: []packstream.Value{last + "."}}
		if got := totalLength(t, over); got != ceiling+1 {
			t.Fatalf("the over-ceiling script totals %d bytes, want %d", got, ceiling+1)
		}
		server := singleBatchServer(t, over)
		result, err := send(context.Background(), server.socket, "MATCH (s:Spec) RETURN s.key", ceiling)
		requireCeilingFailure(t, result, err)
		if got := server.runs.Load(); got != 1 {
			t.Errorf("the server saw %d RUN message(s), want 1: the ceiling is never retried", got)
		}
	})
}

// TestSend_TheCrossingRecordIsDroppedUnmapped pins rule 4: the record that takes
// the count over the ceiling is not mapped. It carries a structure the mapping
// refuses, so a client that mapped it would report a mapping failure instead.
func TestSend_TheCrossingRecordIsDroppedUnmapped(t *testing.T) {
	records := taskRecords(10)
	ceiling := totalLength(t, records)
	crossing := &proto.Record{Data: []packstream.Value{packstream.Struct{Tag: 0x01, Fields: []packstream.Value{}}}}

	server := singleBatchServer(t, append(append([]*proto.Record{}, records...), crossing))
	result, err := send(context.Background(), server.socket, "MATCH (s:Spec) RETURN s.key", ceiling)
	requireCeilingFailure(t, result, err)
}

// TestSend_OnlyRecordBytesAreCounted pins rule 3's exclusions: the SUCCESS that
// answers RUN, the SUCCESS that ends each batch and the final SUCCESS with its
// notifications count for nothing, so records totalling exactly the ceiling are
// received whole however large those messages are.
func TestSend_OnlyRecordBytesAreCounted(t *testing.T) {
	first := taskRecords(30)
	second := taskRecords(60)[30:]
	ceiling := totalLength(t, first) + totalLength(t, second)

	longDescription := strings.Repeat("the planner chose a label scan over every Spec node; ", 40)
	var pulls int
	var mu sync.Mutex
	server := startScriptedServer(t, func(request any, runCount int64) exchange {
		return defaultSession(request, func(request any, _ int64) exchange {
			switch request.(type) {
			case *proto.Run:
				return exchange{responses: []any{&proto.Success{Metadata: map[string]packstream.Value{
					"fields":   []packstream.Value{"s.key"},
					"qid":      int64(-1),
					"t_first":  int64(3),
					"run_note": longDescription,
				}}}}
			case *proto.Pull:
				mu.Lock()
				pulls++
				n := pulls
				mu.Unlock()
				if n == 1 {
					responses := make([]any, 0, len(first)+1)
					for _, rec := range first {
						responses = append(responses, rec)
					}
					responses = append(responses, &proto.Success{Metadata: map[string]packstream.Value{
						"has_more": true, "batch_note": longDescription,
					}})
					return exchange{responses: responses}
				}
				responses := make([]any, 0, len(second)+1)
				for _, rec := range second {
					responses = append(responses, rec)
				}
				responses = append(responses, &proto.Success{Metadata: map[string]packstream.Value{
					"has_more": false,
					"notifications": []packstream.Value{map[string]packstream.Value{
						"severity": "INFORMATION", "code": "Neo.ClientNotification.Statement.CartesianProduct",
						"description": longDescription,
					}},
				}})
				return exchange{responses: responses}
			default:
				return ok()
			}
		}, runCount)
	})

	result, err := send(context.Background(), server.socket, "MATCH (s:Spec) RETURN s.key", ceiling)
	if err != nil {
		t.Fatalf("send with records totalling exactly the ceiling: %v; a message other than a RECORD "+
			"was counted", err)
	}
	if got := len(result.Rows); got != 60 {
		t.Errorf("rows = %d, want 60", got)
	}
	if len(result.Notifications) != 1 {
		t.Errorf("notifications = %d, want the 1 the final SUCCESS carried", len(result.Notifications))
	}
}

// TestSend_TheCountStartsAgainOnEachAttempt pins rule 3's last sentence: an
// attempt abandoned to the retry policy drops the rows it received, and the
// retry counts from zero. Each attempt receives three quarters of the ceiling,
// so a count carried across the two would exceed it.
func TestSend_TheCountStartsAgainOnEachAttempt(t *testing.T) {
	conflict := engineConflictMessage(t)
	records := taskRecords(30)
	ceiling := totalLength(t, records) * 4 / 3

	var attempt atomic.Int64
	server := startScriptedServer(t, func(request any, runCount int64) exchange {
		return defaultSession(request, func(request any, count int64) exchange {
			switch request.(type) {
			case *proto.Run:
				attempt.Store(count)
				return runSuccess("s.key")
			case *proto.Pull:
				if attempt.Load() == 1 {
					responses := make([]any, 0, len(records)+1)
					for _, rec := range records {
						responses = append(responses, rec)
					}
					responses = append(responses, &proto.Failure{Code: outdatedCode, Message: conflict})
					return exchange{responses: responses}
				}
				return recordsThenSuccess(records)
			default:
				return ok()
			}
		}, runCount)
	})

	result, err := send(context.Background(), server.socket, "MATCH (s:Spec) RETURN s.key", ceiling)
	if err != nil {
		t.Fatalf("send: %v; the retry's count carried the abandoned attempt's bytes", err)
	}
	if got := len(result.Rows); got != len(records) {
		t.Errorf("rows = %d, want %d: the abandoned attempt's rows are dropped", got, len(records))
	}
	if got := server.runs.Load(); got != 2 {
		t.Errorf("the server saw %d RUN message(s), want 2", got)
	}
}

// pullRecorder records the n of every PULL a scripted server receives.
type pullRecorder struct {
	ns []int64
	mu sync.Mutex
}

func (r *pullRecorder) add(n int64) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ns = append(r.ns, n)
	return len(r.ns)
}

func (r *pullRecorder) snapshot() []int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]int64(nil), r.ns...)
}

// batchedServer answers a statement with rows rows, a batch of at most 1000 per
// PULL, ending each batch but the last with has_more set to true, and records
// the n of every PULL.
func batchedServer(t *testing.T, rows int) (*scriptedServer, *pullRecorder) {
	t.Helper()
	all := taskRecords(rows)
	rec := &pullRecorder{}
	server := startScriptedServer(t, func(request any, runCount int64) exchange {
		return defaultSession(request, func(request any, _ int64) exchange {
			switch m := request.(type) {
			case *proto.Run:
				return runSuccess("s.key")
			case *proto.Pull:
				batch := rec.add(m.N)
				start := (batch - 1) * 1000
				end := min(start+1000, len(all))
				responses := make([]any, 0, end-start+1)
				for _, r := range all[start:end] {
					responses = append(responses, r)
				}
				responses = append(responses, &proto.Success{Metadata: map[string]packstream.Value{
					"has_more": end < len(all),
				}})
				return exchange{responses: responses}
			default:
				return ok()
			}
		}, runCount)
	})
	return server, rec
}

// TestSend_PullsInBatchesOf1000 is criterion 113 at the client: 2500 rows take
// exactly three PULLs of n 1000 and come back in the order sent, and 1000 rows
// take exactly one. No PULL has n -1 (rule 1).
func TestSend_PullsInBatchesOf1000(t *testing.T) {
	for _, c := range []struct {
		rows  int
		pulls []int64
	}{
		{rows: 2500, pulls: []int64{1000, 1000, 1000}},
		{rows: 1000, pulls: []int64{1000}},
	} {
		t.Run(fmt.Sprintf("%d rows", c.rows), func(t *testing.T) {
			server, rec := batchedServer(t, c.rows)
			result, err := Send(context.Background(), server.socket, "MATCH (s:Spec) RETURN s.key")
			if err != nil {
				t.Fatalf("Send: %v", err)
			}
			if got := rec.snapshot(); !reflect.DeepEqual(got, c.pulls) {
				t.Errorf("PULL n values = %v, want %v", got, c.pulls)
			}
			want := taskRecords(c.rows)
			if got := len(result.Rows); got != c.rows {
				t.Fatalf("rows = %d, want %d", got, c.rows)
			}
			for i := range want {
				if got := result.Rows[i][0]; got != expr.StringValue(want[i].Data[0].(string)) {
					t.Fatalf("row %d = %v: the rows are published in the order sent", i, got)
				}
			}
		})
	}
}

// wireServer is a scripted server for the close criterion: it records every
// request a connection carries until the client closes it, reading on one
// goroutine and writing on another, so a message the client sent while the
// server was still writing records is observed rather than lost.
type wireServer struct {
	socket   string
	mu       sync.Mutex
	requests []any
	runs     int
	closed   chan struct{}
}

// startWireServer answers HELLO and LOGON with SUCCESS, RUN with one column,
// and every PULL with 1000 records and has_more set to true: a result with no
// end, which only the ceiling stops.
func startWireServer(t *testing.T) *wireServer {
	t.Helper()
	path := socketPathIn(t)
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatalf("binding %s: %v", path, err)
	}
	ws := &wireServer{socket: path, closed: make(chan struct{})}
	accepted := make(chan struct{})
	go func() {
		conn, acceptErr := ln.Accept()
		close(accepted)
		if acceptErr != nil {
			close(ws.closed)
			return
		}
		ws.serve(conn)
	}()
	t.Cleanup(func() {
		_ = ln.Close() //nolint:errcheck // the scripted listener is done with
		<-accepted
	})
	return ws
}

func (ws *wireServer) serve(conn net.Conn) {
	defer close(ws.closed)
	defer conn.Close() //nolint:errcheck // the scripted server has nothing to report

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := proto.Negotiate(ctx, conn); err != nil {
		return
	}
	outbox := make(chan []any, 64)
	writerDone := make(chan struct{})
	go func() {
		defer close(writerDone)
		writer := proto.NewChunkedWriter(conn)
		for responses := range outbox {
			for _, response := range responses {
				var buf bytes.Buffer
				enc := packstream.NewEncoder(&buf)
				if proto.EncodeResponse(enc, response) != nil || enc.Flush() != nil {
					continue
				}
				// A write the closed connection refuses is the client having
				// gone, which is what the test waits for; the reader observes it.
				_ = writer.WriteMessage(buf.Bytes()) //nolint:errcheck // see above
			}
		}
	}()
	defer func() {
		close(outbox)
		<-writerDone
	}()

	batch := taskRecords(1000)
	reader := proto.NewChunkedReader(conn)
	for {
		msg, err := reader.ReadMessage()
		if err != nil {
			return
		}
		request, err := proto.DecodeRequest(packstream.NewDecoder(bytes.NewReader(msg)))
		if err != nil {
			return
		}
		ws.mu.Lock()
		ws.requests = append(ws.requests, request)
		ws.mu.Unlock()
		switch request.(type) {
		case *proto.Run:
			ws.mu.Lock()
			ws.runs++
			ws.mu.Unlock()
			outbox <- []any{&proto.Success{Metadata: map[string]packstream.Value{
				"fields": []packstream.Value{"s.key"}, "qid": int64(-1),
			}}}
		case *proto.Pull:
			responses := make([]any, 0, len(batch)+1)
			for _, r := range batch {
				responses = append(responses, r)
			}
			responses = append(responses, &proto.Success{Metadata: map[string]packstream.Value{"has_more": true}})
			outbox <- responses
		default:
			outbox <- []any{&proto.Success{Metadata: map[string]packstream.Value{}}}
		}
	}
}

// TestSend_OnTheCeilingTheClientClosesSendsNothingMoreAndDoesNotRetry is
// criterion 114: against a result with no end, the client stops at the ceiling,
// sends no message after its last PULL — no further PULL, no DISCARD, no RESET
// and no GOODBYE — closes the connection, and the server sees one RUN (rules 5
// and 6). The ceiling is set inside the third batch, so the client has sent
// further PULLs before it.
func TestSend_OnTheCeilingTheClientClosesSendsNothingMoreAndDoesNotRetry(t *testing.T) {
	ceiling := totalLength(t, taskRecords(1000))*2 + 1234
	ws := startWireServer(t)

	result, err := send(context.Background(), ws.socket, "MATCH (a:Spec), (b:Spec) RETURN a.key", ceiling)
	requireCeilingFailure(t, result, err)

	select {
	case <-ws.closed:
	case <-time.After(10 * time.Second):
		t.Fatal("the client did not close the connection after reaching the ceiling")
	}

	ws.mu.Lock()
	defer ws.mu.Unlock()
	if ws.runs != 1 {
		t.Errorf("the server saw %d RUN message(s), want 1", ws.runs)
	}
	last := -1
	for i, request := range ws.requests {
		if _, isPull := request.(*proto.Pull); isPull {
			last = i
		}
	}
	if last < 0 {
		t.Fatal("the server saw no PULL")
	}
	pulls := 0
	for _, request := range ws.requests {
		if p, isPull := request.(*proto.Pull); isPull {
			pulls++
			if p.N != pullBatchSize {
				t.Errorf("a PULL carried n = %d, want %d", p.N, pullBatchSize)
			}
		}
	}
	if pulls != 3 {
		t.Errorf("the server saw %d PULL message(s), want 3: the ceiling falls inside the third batch", pulls)
	}
	for _, request := range ws.requests[last+1:] {
		t.Errorf("the client sent %T after its last PULL; on the ceiling it sends nothing more "+
			"before it closes the connection", request)
	}
}

// TestSend_TheFirstFailureToArriveIsReported is criterion 116: a FAILURE that
// arrives before the count exceeds the ceiling is reported as itself, and a
// count that exceeds the ceiling before the FAILURE arrives is reported as the
// ceiling (rule 8).
func TestSend_TheFirstFailureToArriveIsReported(t *testing.T) {
	records := taskRecords(20)
	under := totalLength(t, records) + 1
	over := totalLength(t, records) - 1

	server := startScriptedServer(t, func(request any, runCount int64) exchange {
		return defaultSession(request, func(request any, _ int64) exchange {
			switch request.(type) {
			case *proto.Run:
				return runSuccess("a.key")
			case *proto.Pull:
				responses := make([]any, 0, len(records)+1)
				for _, rec := range records {
					responses = append(responses, rec)
				}
				responses = append(responses, &proto.Failure{Code: timeoutCode, Message: "context deadline exceeded"})
				return exchange{responses: responses}
			default:
				return ok()
			}
		}, runCount)
	})

	_, err := send(context.Background(), server.socket, "MATCH (a),(b),(c) RETURN a.key", under)
	var sendErr *SendError
	if !errors.As(err, &sendErr) || sendErr.Kind != FailureBudget {
		t.Errorf("records under the ceiling then the budget's FAILURE: error = %v, want FailureBudget", err)
	}

	result, err := send(context.Background(), server.socket, "MATCH (a),(b),(c) RETURN a.key", over)
	requireCeilingFailure(t, result, err)
}
