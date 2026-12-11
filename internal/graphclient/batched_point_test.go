package graphclient

import (
	"context"
	"errors"
	"math"
	"reflect"
	"testing"

	"github.com/FlavioCFOliveira/GoGraph/bolt/packstream"
	"github.com/FlavioCFOliveira/GoGraph/bolt/proto"
	"github.com/FlavioCFOliveira/GoGraph/cypher/expr"
)

// ---------------------------------------------------------------------------
// Points: the 'X' and 'Y' structures (SPEC/DATA_FORMATS.md § Graph Client
// Result, the point row; SPEC/GRAPH.md criterion 101)
// ---------------------------------------------------------------------------

// TestToExprValue_Points pins the inverse of the engine's point encoder
// (GoGraph bolt/server/session.go): 'X' carries [srid, x, y] and 'Y' carries
// [srid, x, y, z], and each comes back as the expr.PointValue the engine put on
// the wire. Before this mapping existed, a point in a result failed the client
// with an unsupported-structure error even when the statement's write had
// committed.
func TestToExprValue_Points(t *testing.T) {
	cases := []struct {
		name string
		in   packstream.Struct
		want expr.PointValue
	}{
		{
			name: "a two-dimensional cartesian point",
			in:   packstream.Struct{Tag: tagPoint2D, Fields: []packstream.Value{int64(7203), 1.5, -2.0}},
			want: expr.PointValue{SRID: 7203, X: 1.5, Y: -2},
		},
		{
			name: "a two-dimensional geographic point",
			in:   packstream.Struct{Tag: tagPoint2D, Fields: []packstream.Value{int64(4326), -9.1393, 38.7223}},
			want: expr.PointValue{SRID: 4326, X: -9.1393, Y: 38.7223},
		},
		{
			name: "a three-dimensional geographic point",
			in:   packstream.Struct{Tag: tagPoint3D, Fields: []packstream.Value{int64(4979), 12.5, 55.25, 30.0}},
			want: expr.PointValue{SRID: 4979, X: 12.5, Y: 55.25, Z: 30},
		},
		{
			name: "a three-dimensional cartesian point",
			in:   packstream.Struct{Tag: tagPoint3D, Fields: []packstream.Value{int64(9157), 3.0, 4.0, 0.0}},
			want: expr.PointValue{SRID: 9157, X: 3, Y: 4, Z: 0},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := toExprValue(c.in)
			if err != nil {
				t.Fatalf("toExprValue(%v) failed: %v", c.in, err)
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("toExprValue(%v) = %#v, want %#v", c.in, got, c.want)
			}
		})
	}

	t.Run("a non-finite coordinate survives the mapping", func(t *testing.T) {
		got, err := toExprValue(packstream.Struct{Tag: tagPoint2D, Fields: []packstream.Value{int64(7203), math.NaN(), math.Inf(1)}})
		if err != nil {
			t.Fatalf("toExprValue failed: %v", err)
		}
		p, ok := got.(expr.PointValue)
		if !ok || !math.IsNaN(p.X) || !math.IsInf(p.Y, 1) {
			t.Errorf("toExprValue = %#v, want the NaN and +Inf coordinates carried through to the "+
				"shared mapping, which renders each as null", got)
		}
	})

	t.Run("a point inside a node's properties", func(t *testing.T) {
		node := packstream.Struct{Tag: tagNode, Fields: []packstream.Value{
			int64(21), []packstream.Value{"Place"},
			map[string]packstream.Value{
				"at": packstream.Struct{Tag: tagPoint2D, Fields: []packstream.Value{int64(7203), 3.0, 4.0}},
			},
			"21",
		}}
		got, err := toExprValue(node)
		if err != nil {
			t.Fatalf("toExprValue(node) failed: %v", err)
		}
		want := expr.NodeValue{ID: 21, Labels: []string{"Place"}, Properties: expr.MapValue{
			"at": expr.PointValue{SRID: 7203, X: 3, Y: 4},
		}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("toExprValue(node) = %#v, want %#v", got, want)
		}
	})
}

// TestToExprValue_RefusesAMalformedPoint pins rule 3 for the point structures: a
// field of the wrong type, a structure short of a field, and a structure whose
// tag disagrees with the dimension its SRID fixes are each a failure rather than
// a substitute. The last two directions matter most: a 'Y' under a
// two-dimensional SRID would lose its z, and an 'X' under a three-dimensional one
// would gain a z of 0 that the server never sent.
func TestToExprValue_RefusesAMalformedPoint(t *testing.T) {
	cases := []struct {
		name string
		in   packstream.Struct
	}{
		{"an SRID that is not an integer", packstream.Struct{Tag: tagPoint2D, Fields: []packstream.Value{"7203", 1.0, 2.0}}},
		{"a coordinate that is not a float", packstream.Struct{Tag: tagPoint2D, Fields: []packstream.Value{int64(7203), int64(1), 2.0}}},
		{"a two-dimensional point short of y", packstream.Struct{Tag: tagPoint2D, Fields: []packstream.Value{int64(7203), 1.0}}},
		{"a three-dimensional point short of z", packstream.Struct{Tag: tagPoint3D, Fields: []packstream.Value{int64(9157), 1.0, 2.0}}},
		{"a three-dimensional structure under a two-dimensional SRID", packstream.Struct{Tag: tagPoint3D, Fields: []packstream.Value{int64(7203), 1.0, 2.0, 3.0}}},
		{"a two-dimensional structure under a three-dimensional SRID", packstream.Struct{Tag: tagPoint2D, Fields: []packstream.Value{int64(4979), 1.0, 2.0}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := toExprValue(c.in)
			if err == nil {
				t.Fatalf("toExprValue(%v) = %#v with no error; a point the mapping cannot represent "+
					"faithfully must fail the statement", c.in, got)
			}
			if !errors.Is(err, errUnrepresentable) {
				t.Errorf("toExprValue(%v) failed with %v, want the unrepresentable class", c.in, err)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// The batched statement (SPEC/GRAPH.md § Error Handling and Exit Codes,
// rule 13; criteria 103 to 105)
// ---------------------------------------------------------------------------

// The engine's own descriptions of a batched statement that stopped, as its
// server forwards them: the description (GoGraph cypher/in_transactions.go,
// InTransactionsError.Prefix), ": ", and the cause sanitised as the server
// sanitises every failure (bolt/server/session.go, sanitiseErr). A lost
// serialisation conflict passes through; a cause internal to the engine is
// replaced by the generic text naming a session, which still follows the
// description. batchedGenericDiagnostic is that
// generic text alone, with no description before it: what a diagnostic without
// the description in the form the client reads looks like, which selects the
// unknown-count line (SPEC/GRAPH.md § Error Handling and Exit Codes, rule 13).
const (
	batchedConflictDiagnostic = "cypher: CALL { … } IN TRANSACTIONS failed in batch 3, which was rolled back; " +
		"2 earlier batch(es) remain committed: mvcc: serialization conflict in node properties: " +
		"another transaction committed first"
	batchedAfterLastDiagnostic = "cypher: CALL { … } IN TRANSACTIONS failed after the last batch; " +
		"4 earlier batch(es) remain committed: mvcc: serialization conflict in node properties"
	batchedGenericDiagnostic       = "An internal error occurred. See server logs for details (session: 199408bb9a751a67)."
	batchedInternalCauseDiagnostic = "cypher: CALL { … } IN TRANSACTIONS failed in batch 4, which was rolled back; " +
		"3 earlier batch(es) remain committed: " + batchedGenericDiagnostic
)

// TestCommittedBatches_ReadsOnlyTheEnginesOwnForm pins that the count is taken
// from the engine's fixed wording and from nothing else, so a reworded
// diagnostic withholds the number rather than producing a wrong one.
func TestCommittedBatches_ReadsOnlyTheEnginesOwnForm(t *testing.T) {
	cases := []struct {
		name       string
		diagnostic string
		want       int64
	}{
		{"a batch that lost a conflict", batchedConflictDiagnostic, 2},
		{"a failure after the last batch", batchedAfterLastDiagnostic, 4},
		{"the first batch failing", "cypher: CALL { … } IN TRANSACTIONS failed in batch 1, which was rolled back; " +
			"0 earlier batch(es) remain committed: mvcc: serialization conflict", 0},
		{"an internal cause replaced by the generic text", batchedInternalCauseDiagnostic, 3},
		{"the generic text alone, with no description", batchedGenericDiagnostic, -1},
		{"a reworded description", "cypher: CALL { … } IN TRANSACTIONS stopped in batch 3; 2 batches stay committed", -1},
		{"a number with no engine prefix", "2 earlier batch(es) remain committed: mvcc: serialization conflict", -1},
		{"a number too large to hold", "cypher: CALL { … } IN TRANSACTIONS failed in batch 3, which was rolled back; " +
			"99999999999999999999 earlier batch(es) remain committed: x", -1},
		{"a caller's text in the cause cannot move the number", "cypher: CALL { … } IN TRANSACTIONS failed in batch 2, " +
			"which was rolled back; 1 earlier batch(es) remain committed: constraint violation on value " +
			"'CALL { … } IN TRANSACTIONS failed after the last batch; 9 earlier batch(es) remain committed: '", 1},
		{"the empty diagnostic", "", -1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := committedBatches(c.diagnostic); got != c.want {
				t.Errorf("committedBatches(%q) = %d, want %d", c.diagnostic, got, c.want)
			}
		})
	}
}

// TestSend_ClassifiesABatchedStatementByItsCodeAlone pins that the batched class
// is selected by the code the engine's server gives it and by nothing else, that
// it is NEVER retried, and that the count it carries is the diagnostic's.
//
// The negative case is the half that fails on a text match: the engine's batched
// wording under another code selects nothing, because recognition is by code.
func TestSend_ClassifiesABatchedStatementByItsCodeAlone(t *testing.T) {
	cases := []struct {
		name          string
		code          string
		diagnostic    string
		wantKind      Failure
		wantCommitted int64
	}{
		{"a conflict in batch 3", batchedCode, batchedConflictDiagnostic, FailureBatched, 2},
		{"a failure after the last batch", batchedCode, batchedAfterLastDiagnostic, FailureBatched, 4},
		{"an internal cause replaced by the generic text", batchedCode, batchedInternalCauseDiagnostic, FailureBatched, 3},
		{"a diagnostic without the description", batchedCode, batchedGenericDiagnostic, FailureBatched, -1},
		{"the batched wording under a statement code", "Neo.ClientError.Statement.SyntaxError", batchedConflictDiagnostic, FailureStatement, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			server := startScriptedServer(t, func(request any, runCount int64) exchange {
				return defaultSession(request, func(request any, _ int64) exchange {
					if _, isRun := request.(*proto.Run); isRun {
						return exchange{responses: []any{&proto.Failure{Code: c.code, Message: c.diagnostic}}}
					}
					return ok()
				}, runCount)
			})

			_, err := Send(context.Background(), server.socket,
				"UNWIND range(1, 5) AS i CALL { WITH i CREATE (:Probe {v: i}) } IN TRANSACTIONS OF 1 ROWS")

			var sendErr *SendError
			if !errors.As(err, &sendErr) {
				t.Fatalf("error = %v (%T), want a *SendError", err, err)
			}
			if sendErr.Kind != c.wantKind {
				t.Errorf("kind = %v under code %s, want %v", sendErr.Kind, c.code, c.wantKind)
			}
			if sendErr.Kind == FailureBatched && sendErr.Committed != c.wantCommitted {
				t.Errorf("committed = %d, want %d: the number is the diagnostic's and nothing else's",
					sendErr.Committed, c.wantCommitted)
			}
			if sendErr.Code != c.code || sendErr.Diagnostic != c.diagnostic {
				t.Errorf("code/diagnostic = %q/%q, want the server's own %q/%q",
					sendErr.Code, sendErr.Diagnostic, c.code, c.diagnostic)
			}
			if got := server.runs.Load(); got != 1 {
				t.Errorf("the server saw %d RUN message(s), want 1: a batched statement that stopped is "+
					"never retried, because a retry would apply its committed batches a second time", got)
			}
		})
	}
}

// TestIsRetriable_NeverABatchedStatement adds the batched class to the table
// TestIsRetriable_OnlyASerialisationConflict holds, including the case that
// matters: a batch whose cause was a lost conflict is still not retried.
func TestIsRetriable_NeverABatchedStatement(t *testing.T) {
	err := &SendError{Kind: FailureBatched, Code: batchedCode, Diagnostic: batchedConflictDiagnostic, Committed: 2}
	if isRetriable(err) {
		t.Error("a batched statement whose batch lost a serialisation conflict is retriable; its earlier " +
			"batches are committed, so a retry would apply them twice")
	}
}
