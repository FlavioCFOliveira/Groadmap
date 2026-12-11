package graphclient

// A single message larger than the client accepts (SPEC/GRAPH.md § Received
// Result Ceiling, rules 4 and 8; § Error Handling and Exit Codes, rule 15;
// acceptance criteria 117 and 118 at the client).
//
// The protocol library's two per-message limits are read from the library: the
// chunk reader's limit is proto.DefaultMaxMessageBytes, and the decoder's budget
// is unexported, so the list that exceeds it is sized from the reader's limit —
// half of it in one-byte elements, a list no decoder budget below the reader's
// limit times sixteen admits — and every test that relies on it requires the
// failure to match packstream.ErrDecodedMemoryExceeded, so a budget that grew
// past it fails here rather than passing on another cause.
//
// The records are framed as raw bytes rather than built as packstream values:
// a list of millions of elements built as values would cost the test the very
// memory the decoder's budget exists to refuse.

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/FlavioCFOliveira/GoGraph/bolt/packstream"
	"github.com/FlavioCFOliveira/GoGraph/bolt/proto"
	"github.com/FlavioCFOliveira/GoGraph/cypher/expr"
)

// stringRecordOfLength returns a one-column RECORD whose reassembled message is
// exactly length bytes: the RECORD's marker, signature and one-element list
// marker, then a STRING32 header and the string's bytes.
func stringRecordOfLength(t *testing.T, length int) []byte {
	t.Helper()
	const overhead = 8
	size := length - overhead
	if size <= 0xFFFF {
		t.Fatalf("a record of %d bytes does not need a STRING32 value", length)
	}
	msg := make([]byte, 0, length)
	msg = append(msg, recordMarker, proto.TagRecord, 0x91, 0xD2)
	msg = binary.BigEndian.AppendUint32(msg, uint32(size)) //nolint:gosec // G115: size is below the reader's limit, far below 2^32
	msg = append(msg, bytes.Repeat([]byte("k"), size)...)
	if len(msg) != length {
		t.Fatalf("a record sized for %d bytes is %d bytes", length, len(msg))
	}
	return msg
}

// listRecord returns a one-column RECORD whose one field is a LIST32 of count
// TinyInt 1 elements: one wire byte each, so its reassembled length is count
// plus eight bytes while its decoded collection is count elements.
func listRecord(count int) []byte {
	msg := make([]byte, 0, count+8)
	msg = append(msg, recordMarker, proto.TagRecord, 0x91, 0xD6)
	msg = binary.BigEndian.AppendUint32(msg, uint32(count)) //nolint:gosec // G115: count is below the reader's limit, far below 2^32
	return append(msg, bytes.Repeat([]byte{0x01}, count)...)
}

// overBudgetList is a list record within the chunk reader's limit whose
// collection exceeds the decoder's budget: half the reader's limit in elements.
func overBudgetList() []byte { return listRecord(proto.DefaultMaxMessageBytes / 2) }

// encoded encodes one response message with the engine's own encoder.
func encoded(t *testing.T, response any) []byte {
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

// rawServer is a recording scripted server whose answers are raw messages. It
// answers HELLO and LOGON with SUCCESS, every RUN with runAnswer, and every
// PULL with pullAnswer, and records every request of every connection and
// whether the client closed the connection after its statement. It reads on one
// goroutine and writes on another, so a message the client sends while the
// server is still writing is recorded rather than lost.
type rawServer struct {
	socket   string
	closed   chan struct{}
	requests []any
	runs     int
	mu       sync.Mutex
}

func startRawServer(t *testing.T, runAnswer []byte, pullAnswer [][]byte) *rawServer {
	t.Helper()
	path := socketPathIn(t)
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatalf("binding %s: %v", path, err)
	}
	rs := &rawServer{socket: path, closed: make(chan struct{}, 16)}
	setup := encoded(t, &proto.Success{Metadata: map[string]packstream.Value{}})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, acceptErr := ln.Accept()
			if acceptErr != nil {
				return
			}
			go rs.serve(conn, setup, runAnswer, pullAnswer)
		}
	}()
	t.Cleanup(func() {
		_ = ln.Close() //nolint:errcheck // the scripted listener is done with
		<-done
	})
	return rs
}

func (rs *rawServer) serve(conn net.Conn, setup, runAnswer []byte, pullAnswer [][]byte) {
	defer conn.Close() //nolint:errcheck // the scripted server has nothing to report

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := proto.Negotiate(ctx, conn); err != nil {
		return
	}
	outbox := make(chan [][]byte, 16)
	writerDone := make(chan struct{})
	go func() {
		defer close(writerDone)
		writer := proto.NewChunkedWriter(conn)
		for messages := range outbox {
			for _, msg := range messages {
				// A write the closed connection refuses is the client having
				// gone, which the reader observes.
				_ = writer.WriteMessage(msg) //nolint:errcheck // see above
			}
		}
	}()
	defer func() {
		close(outbox)
		<-writerDone
	}()

	reader := proto.NewChunkedReader(conn)
	statement := false
	for {
		msg, err := reader.ReadMessage()
		if err != nil {
			if statement {
				rs.closed <- struct{}{}
			}
			return
		}
		request, err := proto.DecodeRequest(packstream.NewDecoder(bytes.NewReader(msg)))
		if err != nil {
			return
		}
		rs.mu.Lock()
		rs.requests = append(rs.requests, request)
		rs.mu.Unlock()
		switch request.(type) {
		case *proto.Run:
			statement = true
			rs.mu.Lock()
			rs.runs++
			rs.mu.Unlock()
			outbox <- [][]byte{runAnswer}
		case *proto.Pull:
			outbox <- pullAnswer
		default:
			outbox <- [][]byte{setup}
		}
	}
}

// requireClosedWithNothingAfterTheLastPull requires the client to have closed
// the connection, sent one RUN, and sent no message after its last PULL.
func (rs *rawServer) requireClosedWithNothingAfterTheLastPull(t *testing.T) {
	t.Helper()
	select {
	case <-rs.closed:
	case <-time.After(10 * time.Second):
		t.Fatal("the client did not close the connection")
	}
	rs.mu.Lock()
	defer rs.mu.Unlock()
	if rs.runs != 1 {
		t.Errorf("the server saw %d RUN message(s), want 1: the failure is never retried", rs.runs)
	}
	last := -1
	for i, request := range rs.requests {
		if _, isPull := request.(*proto.Pull); isPull {
			last = i
		}
	}
	if last < 0 {
		t.Fatal("the server saw no PULL")
	}
	for _, request := range rs.requests[last+1:] {
		t.Errorf("the client sent %T after its last PULL; it closes the connection and sends "+
			"nothing more", request)
	}
}

// requireMessageTooLarge requires err to be the single-message failure, caused
// by the library error sentinel names, carrying that error's text as its
// diagnostic, never retriable and returning no result.
func requireMessageTooLarge(t *testing.T, result *Result, err, sentinel error) {
	t.Helper()
	var sendErr *SendError
	if !errors.As(err, &sendErr) {
		t.Fatalf("error = %v (%T), want a *SendError of kind FailureMessageTooLarge", err, err)
	}
	if sendErr.Kind != FailureMessageTooLarge {
		t.Fatalf("kind = %v (%v), want FailureMessageTooLarge: a message the client refused for "+
			"its size is not a lost connection (SPEC/GRAPH.md § Received Result Ceiling, rule 4)",
			sendErr.Kind, sendErr)
	}
	if !errors.Is(err, sentinel) {
		t.Errorf("error = %v, want it to match %v: the failure is the library's own refusal", err, sentinel)
	}
	if sendErr.Cause == nil || sendErr.Diagnostic != sendErr.Cause.Error() {
		t.Errorf("diagnostic = %q, want the library's own error text %q", sendErr.Diagnostic, causeText(sendErr.Cause))
	}
	if !strings.Contains(sendErr.Diagnostic, sentinel.Error()) {
		t.Errorf("diagnostic = %q, want it to carry the library's text %q", sendErr.Diagnostic, sentinel.Error())
	}
	if isRetriable(err) {
		t.Error("the single-message failure is retriable; it must never be re-sent")
	}
	if result != nil {
		t.Errorf("a refused message returned %d row(s); no part of the result may be returned", len(result.Rows))
	}
}

// TestSend_ARowOverTheReadersLimitFailsAndARowAtItIsReceived is criterion 117
// at the client: a RECORD one byte longer than the chunk reader's limit fails
// with FailureMessageTooLarge — not FailureLost — and the client closes the
// connection with nothing sent after its last PULL and one RUN; a RECORD exactly
// at the limit is received.
func TestSend_ARowOverTheReadersLimitFailsAndARowAtItIsReceived(t *testing.T) {
	run := encoded(t, &proto.Success{Metadata: map[string]packstream.Value{
		"fields": []packstream.Value{"s"}, "qid": int64(-1),
	}})
	end := encoded(t, &proto.Success{Metadata: map[string]packstream.Value{"has_more": false}})

	t.Run("one byte over the limit", func(t *testing.T) {
		rs := startRawServer(t, run, [][]byte{stringRecordOfLength(t, proto.DefaultMaxMessageBytes+1), end})
		result, err := Send(context.Background(), rs.socket, "RETURN reduce(s = 'x', i IN range(1, 24) | s + s) AS s")
		requireMessageTooLarge(t, result, err, proto.ErrMessageTooLarge)
		rs.requireClosedWithNothingAfterTheLastPull(t)
	})

	t.Run("exactly at the limit", func(t *testing.T) {
		rs := startRawServer(t, run, [][]byte{stringRecordOfLength(t, proto.DefaultMaxMessageBytes), end})
		result, err := Send(context.Background(), rs.socket, "RETURN reduce(s = 'x', i IN range(1, 23) | s + s) AS s")
		if err != nil {
			t.Fatalf("Send with a row exactly at the reader's limit: %v", err)
		}
		if len(result.Rows) != 1 {
			t.Fatalf("rows = %d, want 1", len(result.Rows))
		}
		got, ok := result.Rows[0][0].(expr.StringValue)
		if !ok || len(got) != proto.DefaultMaxMessageBytes-8 {
			t.Errorf("the row is %T of %d bytes, want the %d-byte string sent", result.Rows[0][0], len(got),
				proto.DefaultMaxMessageBytes-8)
		}
	})
}

// TestSend_ARowOverTheDecodersBudgetFailsTheSameWay is criterion 118 at the
// client: a RECORD within the reader's limit whose list exceeds the decoder's
// budget fails with the same kind, caused by the decoder's sentinel.
func TestSend_ARowOverTheDecodersBudgetFailsTheSameWay(t *testing.T) {
	run := encoded(t, &proto.Success{Metadata: map[string]packstream.Value{
		"fields": []packstream.Value{"r"}, "qid": int64(-1),
	}})
	end := encoded(t, &proto.Success{Metadata: map[string]packstream.Value{"has_more": false}})
	record := overBudgetList()
	if len(record) > proto.DefaultMaxMessageBytes {
		t.Fatalf("the list record is %d bytes, over the reader's limit", len(record))
	}

	rs := startRawServer(t, run, [][]byte{record, end})
	result, err := Send(context.Background(), rs.socket, "RETURN range(1, 8388608) AS r")
	requireMessageTooLarge(t, result, err, packstream.ErrDecodedMemoryExceeded)
	rs.requireClosedWithNothingAfterTheLastPull(t)
}

// TestSend_AnotherMessageOfTheAnswerOverTheLimitFailsTheSameWay pins rule 4's
// last clause: a message of the statement's answer other than a row — here the
// SUCCESS that answers the RUN — that exceeds the reader's limit is recognised
// and reported the same way.
func TestSend_AnotherMessageOfTheAnswerOverTheLimitFailsTheSameWay(t *testing.T) {
	run := encoded(t, &proto.Success{Metadata: map[string]packstream.Value{
		"fields": []packstream.Value{"s"}, "qid": int64(-1),
		"note": strings.Repeat("n", proto.DefaultMaxMessageBytes),
	}})
	rs := startRawServer(t, run, nil)
	result, err := Send(context.Background(), rs.socket, "MATCH (s:Spec) RETURN s.key")
	requireMessageTooLarge(t, result, err, proto.ErrMessageTooLarge)
}

// TestSend_TheThreeChecksOfOneRecordRunInOrder is rule 8's order within one
// record: the reader's limit, then the count, then the decoder's budget. A
// record longer than the reader's limit is reported as a single row too large
// even though the count it would have taken exceeds the ceiling, because it is
// never counted; a record that takes the count above the ceiling is reported as
// the ceiling even though its list would exceed the decoder's budget, because
// it is never decoded.
func TestSend_TheThreeChecksOfOneRecordRunInOrder(t *testing.T) {
	run := encoded(t, &proto.Success{Metadata: map[string]packstream.Value{
		"fields": []packstream.Value{"s"}, "qid": int64(-1),
	}})
	end := encoded(t, &proto.Success{Metadata: map[string]packstream.Value{"has_more": false}})
	const ceiling = 4096

	t.Run("the reader's limit before the count", func(t *testing.T) {
		rs := startRawServer(t, run, [][]byte{stringRecordOfLength(t, proto.DefaultMaxMessageBytes+1), end})
		result, err := send(context.Background(), rs.socket, "RETURN reduce(s = 'x', i IN range(1, 24) | s + s) AS s", ceiling)
		requireMessageTooLarge(t, result, err, proto.ErrMessageTooLarge)
	})

	t.Run("the count before the decoder's budget", func(t *testing.T) {
		rs := startRawServer(t, run, [][]byte{overBudgetList(), end})
		result, err := send(context.Background(), rs.socket, "RETURN range(1, 8388608) AS r", ceiling)
		requireCeilingFailure(t, result, err)
	})
}
