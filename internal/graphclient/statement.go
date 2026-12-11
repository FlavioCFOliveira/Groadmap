// Package graphclient — the statement-sending half: SPEC/GRAPH.md § The Bolt
// Client.
//
// [Send] is the ONE realisation of "run this statement on that server" in the
// product. `rmp graph client` is a thin command-line wrapper over it, and the
// web graph data endpoint calls it too — the two surfaces that reach a graph,
// now that a server is the only way in. A second implementation would be a second set of
// answers to every question that section settles — which retry, which deadline,
// which mapping — so there is one.
//
// # What crosses the boundary, and in which direction
//
// A statement goes out as text and comes back as [Result]: column names and rows
// of expr.Value, the engine's OWN value model, not JSON.
//
// That choice is what makes SPEC/DATA_FORMATS.md § Graph Client Result's central
// requirement — that the bytes `rmp graph client` writes render faithfully what
// the engine returned for the statement, losing nothing on the way through the
// wire — hold by construction rather than by inspection. The step from those values to the published JSON is the ONE
// realisation every surface shares, internal/graphjson, and each caller runs it
// over a served result exactly as it runs it over a result the engine handed it
// in-process (SPEC/DATA_FORMATS.md § One Realisation of the Mapping). Mapping to
// JSON here instead would have created another copy of the property-type mapping
// and of the element mapping, free to drift from the one that already exists, and
// the identity would then be an assertion in a test rather than a property of the
// code.
//
// This paragraph used to say a copy here would be the THIRD of one mapping and
// the FOURTH of the other, because at the time it was written the mapping really
// was expressed twice and the element rows three times. Declining to add another
// was right and it left the ones that existed; rmp task #394 collapsed them, and
// internal/testenv now fails the build if a second appears.
//
// The mapping this file does own is therefore the protocol's encoding back onto
// expr.Value, and it is exact in both directions for everything the engine can
// produce: the encoder that wrote these bytes is
// GoGraph's bolt/server/entity_struct.go and session.go, and this is its inverse.
package graphclient

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"net"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/FlavioCFOliveira/GoGraph/bolt/packstream"
	"github.com/FlavioCFOliveira/GoGraph/bolt/proto"
	"github.com/FlavioCFOliveira/GoGraph/cypher/exec"
	"github.com/FlavioCFOliveira/GoGraph/cypher/expr"
	"github.com/FlavioCFOliveira/Groadmap/internal/backoff"
	"github.com/FlavioCFOliveira/Groadmap/internal/graphjson"
	"github.com/FlavioCFOliveira/Groadmap/internal/graphlock"
)

// outdatedCode is the engine's code for the two retriable conditions a server
// reports for a statement that committed nothing: a serialisation conflict —
// two write transactions overlapped and the loser's snapshot no longer covered
// what it tried to change — and a snapshot the engine revoked because
// concurrent writes pushed the versions it retained past the MVCC retention
// budget (SPEC/GRAPH.md § Concurrency Inside the Server, rule 3).
//
// It is matched as a STRING because that is the only form it arrives in: the
// failure crosses the protocol as a code and a message, and the typed error the
// engine classified is on the other side of the wire. The engine's own mapping
// (bolt/server/errors.go) is the authority for the value, and the code was chosen
// there over the plausible-looking Neo.TransientError.Transaction.Terminated
// precisely because the latter is silently demoted out of the transient family by
// the reference driver.
const outdatedCode = "Neo.TransientError.Transaction.Outdated"

// conflictMarker is the text that separates the two conditions outdatedCode
// carries. The engine's server forwards its own description of a lost
// serialisation conflict, which contains this text, and replaces its description
// of a revoked snapshot with its generic internal-error message, which names a
// server session and nothing else (bolt/server/session.go, sanitiseErr).
//
// It is the one place a Groadmap surface reads the engine's message to classify
// a failure, and only because the code cannot decide it (SPEC/GRAPH.md
// § Concurrency Inside the Server, rule 4). The match is a substring match, so a
// conflict description the server wraps in a longer message is still a
// conflict. Every other message under outdatedCode is a revoked snapshot, and
// that default is the safe direction: an engine that reworded its conflict text
// would have its conflicts reported as revoked snapshots, both of whose lines
// say that nothing was written and that the statement may be run again, and a
// test against the real engine (internal/graphserve) fails on the rewording.
const conflictMarker = "mvcc: serialization conflict"

// timeoutCode is the engine's code for a statement its own deadline cut. The
// server bounds every statement at the statement budget
// (SPEC/GRAPH.md § Server Options), and this is what that bound looks like from
// the client: a TYPED failure on an intact connection, not a disconnect.
const timeoutCode = "Neo.ClientError.Transaction.TransactionTimedOut"

// overLongNameCode and overLongFieldCode are the engine's two codes for a field
// the statement writes that is too long for a durable format: a name — a label,
// a relationship type, a property key or a schema identifier — longer than the
// engine's token limit, and any other field a durable format cannot carry (SPEC/GRAPH.md § Field Length Limits, rule 3).
//
// They are the whole of the match, and the specification forbids widening it.
// The argument-error code an earlier engine gave this refusal is also the code it
// gives a numeric argument out of range, so matching it would report refusals
// that are not this condition; and matching the forwarded diagnostic's text would
// fail silently the moment the engine rewords it (rule 13).
const (
	overLongNameCode  = "Neo.ClientError.Schema.TokenLengthError"
	overLongFieldCode = "Neo.ClientError.Data.DataUnsupportedByStoreFormat"
)

// batchedCode is the engine's code for a statement that commits in batches —
// `CALL { ... } IN TRANSACTIONS` — and stopped before completing. Each batch
// commits as a transaction of its own, so the batches before the failing one
// remain committed (SPEC/GRAPH.md § Error Handling and Exit Codes, rule 13).
//
// The engine's server classifies this condition AHEAD of its cause
// (bolt/server/errors.go, FailureCode): a batch that loses a serialisation
// conflict, exhausts the statement budget or writes a field too long for a
// durable format arrives under this code and under none of theirs. It is never
// the conflict code, so the retry policy never engages, and nothing here may
// retry it on any other ground: a retry would apply the committed batches a
// second time.
//
// It is the whole of the recognition. The diagnostic's text decides only which
// of the two published lines is written, never whether this class is selected.
const batchedCode = "Neo.DatabaseError.Statement.ExecutionFailed"

// committedBatchesPattern reads the number of batches that remain committed out
// of the engine's own description of a batched statement that stopped
// (GoGraph cypher/in_transactions.go, InTransactionsError.Error):
//
//	cypher: CALL { … } IN TRANSACTIONS failed in batch 3, which was rolled back; 2 earlier batch(es) remain committed: <cause>
//	cypher: CALL { … } IN TRANSACTIONS failed after the last batch; 4 earlier batch(es) remain committed: <cause>
//
// The engine's server forwards that description for every cause, followed by
// the cause sanitised as it sanitises every failure: a cause internal to the
// engine is replaced by the generic text naming a session, which still follows
// the description (bolt/server/session.go, sanitiseErr, through
// InTransactionsError.Prefix). The pattern is written
// against the whole of the engine's fixed wording up to the number, so a
// reworded description withholds the number — the unknown-count line is written
// instead — and can never make the client report a wrong one
// (SPEC/GRAPH.md § Error Handling and Exit Codes, rule 13). The leftmost match
// is the engine's own prefix: the cause, which may carry text a caller wrote,
// follows it.
var committedBatchesPattern = regexp.MustCompile(
	`CALL \{ … \} IN TRANSACTIONS failed (?:after the last batch|in batch [0-9]+, which was rolled back); ` +
		`([0-9]+) earlier batch\(es\) remain committed: `)

// userAgent identifies this client in the HELLO metadata. The server logs it and
// nothing branches on it.
const userAgent = "rmp-graph-client/1.0"

// authScheme is the scheme the LOGON carries. The server this client talks to
// runs with no authentication at all — the socket's mode is the whole of the
// access control (SPEC/GRAPH.md § Socket Path and Permissions) — and "none" is
// the scheme name that says so.
const authScheme = "none"

// ReceivedResultCeiling is the most record bytes the client receives for one
// statement: 268,435,456 bytes, 256 MiB (SPEC/GRAPH.md § Received Result
// Ceiling, rule 2).
//
// It is the ONE declaration of the value. The client reads it, and both
// published lines that report a result over it — the CLI's and the web graph
// data endpoint's — render their figure from it through
// [ReceivedResultCeilingFigure], so the value and the lines cannot disagree. It
// is fixed: no flag, environment variable or request parameter changes it.
const ReceivedResultCeiling int64 = 256 << 20

// pullBatchSize is the number of rows one PULL asks for (SPEC/GRAPH.md
// § Received Result Ceiling, rule 1). It decides how many records one round
// trip carries and nothing about the ceiling, which is counted per record. The
// client never sends a PULL whose n is -1: an unbounded PULL is what let a read
// stream its whole result into this process.
const pullBatchSize int64 = 1000

// ReceivedResultCeilingFigure renders [ReceivedResultCeiling] as the published
// lines write it: "256 MiB". A ceiling that is not a whole number of mebibytes
// renders in bytes, so the figure is exact for whatever value is declared.
func ReceivedResultCeilingFigure() string {
	return ceilingFigure(ReceivedResultCeiling)
}

// ceilingFigure renders a byte count as a whole number of mebibytes when it is
// one, and as a number of bytes otherwise.
func ceilingFigure(n int64) string {
	const mebibyte = 1 << 20
	if n > 0 && n%mebibyte == 0 {
		return strconv.FormatInt(n/mebibyte, 10) + " MiB"
	}
	return strconv.FormatInt(n, 10) + " bytes"
}

// Failure classifies why a statement did not produce a result, so that each
// surface can report the outcome in its own terms without re-deciding what
// happened.
//
// The classification is this package's; the WORDING is not. internal/commands
// turns these into the lines SPEC/COMMANDS.md § Graph Server Socket Error Lines
// publishes, and internal/web turns them into HTTP statuses
// (SPEC/WEB.md § Knowledge Graph from the GoGraph Store, rule 1). A package that
// decided the wording would have decided it for a surface whose wording it cannot
// see.
type Failure uint8

const (
	// FailureUnreachable is a server that could not be reached through the
	// socket at all: the connection failed, the handshake did not complete, or
	// the session could not be established. The statement was NOT sent, so
	// nothing ran — but the caller still must not fall back to the store, because
	// a socket that answers may belong to a server holding the lock
	// (SPEC/GRAPH.md § Server Resolution, rule 2).
	FailureUnreachable Failure = iota + 1

	// FailureLost is a connection lost AFTER the statement was sent. The
	// statement's outcome is genuinely unknown: a commit is durable before it is
	// acknowledged, so a connection that dies between the two leaves the caller
	// unable to tell whether it happened (rule 4).
	FailureLost

	// FailureUnanswered is the caller's own backstop deadline firing on an intact
	// connection. The server is alive and simply not answering, which is what a
	// statement the budget cut mid-write looks like from outside (rule 7). The
	// outcome is unknown for FailureLost's reason.
	FailureUnanswered

	// FailureStatement is the server reporting that the statement failed: a
	// parse error, an execution error, a schema refusal. It is a statement that
	// will fail the same way every time, which is what separates it from
	// FailureConflict.
	FailureStatement

	// FailureConflict is a serialisation conflict every attempt of the retry
	// policy collided on. It reaches the caller as itself once retrying has
	// stopped being the answer (rule 8).
	//
	// It is kept apart from FailureStatement for the reason the separate line
	// exists at all: the two demand OPPOSITE things of a caller. A statement the
	// engine refused must be corrected; a statement that lost every conflict is
	// valid and must be run again, and nothing distinguished the two while both
	// arrived here as one kind carrying an engine diagnostic the contract
	// deliberately declines to specify (SPEC/GRAPH.md § Concurrency Inside the
	// Server, rule 9).
	FailureConflict

	// FailureBudget is the statement exhausting the time budget the server
	// enforces. It is kept apart from FailureStatement because the two have
	// different remedies and SPEC/COMMANDS.md publishes a different line for
	// each: the budget line names a valid statement against a healthy store.
	FailureBudget

	// FailureFieldTooLong is the engine refusing a field the statement writes as
	// too long for its durable format, recognised by the two failure codes the
	// engine's server gives that refusal and by nothing else. Nothing was
	// written. It is kept apart from FailureStatement because SPEC/COMMANDS.md
	// publishes a line of its own for it, whose remedy — shorten the field the
	// engine names — is not the remedy for a statement that failed to parse
	// (SPEC/GRAPH.md § Field Length Limits, rules 2, 3 and 13).
	FailureFieldTooLong

	// FailureBatched is a statement that commits in batches —
	// `CALL { ... } IN TRANSACTIONS` — and stopped before completing,
	// recognised by the one failure code the engine's server gives that
	// condition. The batches committed before the failure REMAIN committed, so
	// it is the one failure after which the graph is not as the statement found
	// it, and it is never retried (SPEC/GRAPH.md § Error Handling and Exit
	// Codes, rule 13). [SendError.Committed] carries the number of committed
	// batches when the engine's diagnostic states it, and is -1 when it does
	// not.
	FailureBatched

	// FailureMapping is a value the server returned that cannot be represented in
	// the published result shape. It fails the statement rather than substituting
	// a placeholder, so that a caller never reads a result that is quietly not
	// the one the graph holds (SPEC/DATA_FORMATS.md § Graph Client Result,
	// rule 3).
	FailureMapping

	// FailureRevoked is a read-only statement whose snapshot the engine revoked
	// on the last attempt the retry policy allowed: concurrent writes pushed the
	// versions the snapshot retained past the engine's MVCC retention budget.
	// Nothing was written — the statement wrote nothing, and a revoked statement
	// returns no row — and a retry takes a fresh snapshot, so it is retried under
	// the same policy as FailureConflict.
	//
	// It arrives under the conflict's code and is told apart from it by the
	// message alone (conflictMarker). It is kept apart from FailureConflict
	// because the conflict's remedy — spread concurrent writes across distinct
	// nodes — is no remedy for a statement that wrote nothing, and
	// SPEC/COMMANDS.md publishes a line of its own for it (SPEC/GRAPH.md
	// § Concurrency Inside the Server, rules 3, 4 and 9).
	FailureRevoked

	// FailureResultCeiling is a result whose record bytes exceeded
	// [ReceivedResultCeiling]. The client stopped receiving it at the first
	// record that took the count above the ceiling, dropped that record
	// unmapped, and closed the connection without sending anything more; no
	// part of the result is returned. It is never retried: the same statement
	// over the same graph returns the same result. A statement that writes has
	// committed before its first row is returned, so its changes stand
	// (SPEC/GRAPH.md § Received Result Ceiling, rules 4 to 7).
	FailureResultCeiling

	// FailureMessageTooLarge is a message of the statement's answer — in
	// practice one row of its result — that the protocol library the client
	// reads with refused: its chunk reader's limit on one reassembled message
	// (proto.ErrMessageTooLarge) or its decoder's budget for the decoded
	// collections of one message (packstream.ErrDecodedMemoryExceeded). It is
	// recognised by matching the library's error against those two sentinels
	// with errors.Is, and never by its text.
	//
	// The outcome is the ceiling's in everything but its line: the client closes
	// the connection and sends nothing more, no part of the result is returned,
	// it is never retried, and a statement that writes has committed before its
	// first row is returned, so its changes stand. It is NOT FailureLost: the
	// client closed the connection itself, the server was healthy, and the
	// outcome is known. Cause carries the library's error, and Diagnostic its
	// text, which the published lines end with because it states which limit
	// was met and by how much (SPEC/GRAPH.md § Received Result Ceiling, rule 4;
	// § Error Handling and Exit Codes, rule 15).
	FailureMessageTooLarge
)

// SendError is a classified failure of [Send].
//
// Cause carries the transport observation for the three failures that are the
// connection's; Code and Diagnostic carry the server's own for the failures that
// are the statement's. They are strings rather than an error because that is what
// crossed the wire: the engine's typed error stayed on the server, and minting a
// Go error to hold its text would claim a chain this side never had.
type SendError struct {
	Cause      error
	Socket     string
	Code       string
	Diagnostic string
	// Committed is, for FailureBatched, the number of batches that remain
	// committed as the engine's diagnostic states it, and -1 when the
	// diagnostic does not state it. It is never inferred: a number the engine
	// did not report is not one this field may carry. It is 0 and meaningless
	// for every other kind.
	Committed int64
	Kind      Failure
	retriable bool
}

// Error renders the failure for a diagnostic. It is deliberately NOT one of the
// published error lines: those are the CLI's and live in internal/commands, which
// selects between them on [SendError.Kind].
func (e *SendError) Error() string {
	switch e.Kind {
	case FailureUnreachable:
		return "graph server unreachable at " + e.Socket + ": " + causeText(e.Cause)
	case FailureLost:
		return "connection to the graph server at " + e.Socket + " lost: " + causeText(e.Cause)
	case FailureUnanswered:
		return "no answer from the graph server at " + e.Socket
	case FailureConflict:
		return "serialisation conflict on every attempt: " + e.Code + ": " + e.Diagnostic
	case FailureBudget:
		return "statement cut by the server's time budget: " + e.Diagnostic
	case FailureFieldTooLong:
		return "field too long for the store's durable format: " + e.Code + ": " + e.Diagnostic
	case FailureBatched:
		return "batched statement stopped before completing: " + e.Code + ": " + e.Diagnostic
	case FailureMapping:
		return "cannot represent a value the server returned: " + e.Diagnostic
	case FailureRevoked:
		return "read snapshot revoked on every attempt: " + e.Code + ": " + e.Diagnostic
	case FailureResultCeiling:
		return "result exceeded the " + ReceivedResultCeilingFigure() + " received result ceiling"
	case FailureMessageTooLarge:
		return "a single message of the answer exceeded the client's per-message limit: " + e.Diagnostic
	default:
		return "graph server reported " + e.Code + ": " + e.Diagnostic
	}
}

// Unwrap exposes the transport cause, so a caller may still ask errors.Is about
// it. It is nil for a failure the server reported.
func (e *SendError) Unwrap() error { return e.Cause }

// causeText renders a possibly-nil transport cause.
func causeText(err error) string {
	if err == nil {
		return "no further detail"
	}
	return err.Error()
}

// Notification is one advisory the server attached to a statement's result. It
// carries exactly the three fields the CLI prints per notification, in the shape
// SPEC/GRAPH.md § Query Notifications as Diagnostics fixes.
type Notification struct {
	Severity    string
	Code        string
	Description string
}

// Result is one statement's outcome as it came back from a server.
//
// Columns is empty for a statement that produces none, which is the discriminator
// SPEC/DATA_FORMATS.md § Graph Write Result uses to select between the two
// published shapes — the same discriminator the direct path uses, applied to the
// same information.
//
// Rows is never nil: a statement that matched nothing carries its columns and no
// rows, which the published shape renders as [] rather than null.
type Result struct {
	// The two plan pointers lead the struct because the fieldalignment linter
	// requires the pointer prefix to be as short as the fields allow, and this is
	// an internal type with no published field order to preserve. The published
	// key order lives on graphQueryResult, which is a different struct for
	// exactly that reason.
	//
	// Plan is the ESTIMATED plan of a statement written with the EXPLAIN prefix
	// and Profile the MEASURED plan of one written with PROFILE. At most one is
	// ever non-nil, and both are nil for an unprefixed statement, which is what
	// keeps an estimate from being read as a measurement
	// (SPEC/GRAPH.md § Query Plans: The EXPLAIN and PROFILE Prefixes).
	//
	// They are the engine's own representation rather than published JSON,
	// deliberately: the step from here to the JSON is the one realisation every
	// surface shares, so this surface adds no second opinion about it
	// (SPEC/DATA_FORMATS.md § Graph Client Result).
	Plan    *exec.PlanNode
	Profile *exec.PlanNode

	// Counters is what the statement changed in the graph, nil when it changed
	// nothing — which is what the server's omission of the statistics map means
	// and what a read produces (SPEC/GRAPH.md § Write Counters: What a Statement Changed, rule 4).
	//
	// It joins the pointer prefix for the alignment reason the two plan pointers
	// are there for, and it is the engine's own representation for the reason
	// they are: the step from here to the published JSON is the one realisation
	// every surface shares, so this surface adds no second opinion about it.
	Counters *exec.QueryCounters

	Columns       []string
	Rows          [][]expr.Value
	Notifications []Notification
}

// Send runs statement on the server listening at socketPath and returns what it
// produced.
//
// It does NOT resolve: the caller has already done that, and what it does with
// each of the four states differs by surface (SPEC/GRAPH.md § Server Resolution).
// Send is what happens after the one state in which a statement is sent.
//
// # The two bounds, and why they are not the same value
//
// The SERVER bounds the statement at the statement budget. Send keeps a deadline
// of its own so that a server which answers nothing at all cannot hold a caller
// for ever, and that deadline is the WAIT budget — the statement budget plus the
// backoff total — and deliberately not the statement budget itself. Rule 7 gives
// the reason: a statement that commits a few milliseconds before the budget
// expires has its acknowledgement in flight when a caller-side deadline of
// exactly the budget fires, and the caller would then report that nothing was
// written over a write that had succeeded. The later deadline makes the server's
// typed failure the one that arrives, so the budget line is printed only when the
// engine really did cut the statement and really did roll it back.
//
// Both bounds are read from graphlock, which declares the budget once, so they
// cannot come to disagree about the value.
//
// # The retry, and what it protects
//
// A serialisation conflict is a NORMAL outcome inside a server: MVCC is the only
// concurrency control, writers do not exclude one another, and a collision is
// detected rather than prevented. A client that surfaced one at once would report
// a defect where the store reported ordinary concurrency, so the statement is
// re-sent under the project's single retry policy. Re-sending is safe because the
// losing transaction committed nothing (rule 5), and it is bounded by the policy
// and by the deadline above, whichever ends first. A read-only statement whose
// snapshot the engine revoked under concurrent writes arrives under the same code
// and is re-sent under the same policy, for a plainer reason: it wrote nothing,
// and the retry takes a fresh snapshot (rules 3 and 4).
//
// # Which of the policy's two shapes, and why it is not the ladder
//
// Full jitter, backoff.RetryJitteredWithin, and not the fixed ladder every other
// retry in this project walks (SPEC/IMPLEMENTATION.md § Retry Logic is canonical
// for both shapes; SPEC/GRAPH.md § Concurrency Inside the Server, rule 4,
// requires this one here). The conflict is not a wait for a resource somebody
// holds: the winner committed before the loser learned it had lost, so there is
// nothing left to wait for, and what the delay buys is the loser leaving the
// contending set. That makes the conflict rate a function of the load the
// retries themselves offer — measured, immediate re-sending exhausts far more
// often than the fixed ladder does — and it makes identical ladders, walked by
// every loser at the same instant, the wrong shape: they keep the contending set
// synchronised. Drawing each wait independently spreads the losers out, and
// inside the SAME 2500 ms budget it cut the failure at sixteen writers on one
// node below the ladder's, with a worst case SHORTER than the ladder's (rmp task
// #384). SPEC/IMPLEMENTATION.md § Retry Logic is canonical for the measured
// figures, and this comment does not restate them.
//
// The residual is stated rather than hidden: a deadline that expires DURING a
// wait is observed at the end of it rather than at the instant it fires. Under
// this shape the longest a wait can be is the 250 ms ceiling rather than the
// ladder's second, so the residual is a quarter of what it was. The published
// line names a fixed duration rather than the elapsed time, so what a caller
// reads is unaffected; what it costs is that much extra waiting on an invocation
// that was going to fail.
//
// # The ceiling on what is received
//
// The result is pulled in batches of pullBatchSize rows, and at most
// [ReceivedResultCeiling] bytes of records are received for the statement. A
// result over the ceiling fails with FailureResultCeiling and is never returned
// in part (SPEC/GRAPH.md § Received Result Ceiling). A single message the
// protocol library refuses for its size fails with FailureMessageTooLarge, on
// the same terms (rule 4).
func Send(ctx context.Context, socketPath, statement string) (*Result, error) {
	return send(ctx, socketPath, statement, ReceivedResultCeiling)
}

// send is [Send] with the received result ceiling as a parameter. Send passes
// [ReceivedResultCeiling], the one declaration; the parameter exists so that the
// boundary the ceiling draws can be exercised at a small value without
// allocating the production ceiling's worth of records in a unit test.
func send(ctx context.Context, socketPath, statement string, ceiling int64) (*Result, error) {
	ctx, cancel := context.WithTimeout(ctx, graphlock.WaitBudget())
	defer cancel()

	// "Whichever ends first": the policy's own sleeping total, or what is left of
	// the caller's deadline. The two are equal on an ordinary invocation, because
	// the wait budget is the larger of the two by construction; they part company
	// when the caller arrived with a nearer deadline of its own, which is what a
	// web request does.
	bound := backoff.Total()
	if remaining := timeUntilDeadline(ctx); remaining < bound {
		bound = remaining
	}

	return backoff.RetryJitteredWithin(bound, func() (*Result, error) {
		return sendOnce(ctx, socketPath, statement, ceiling)
	}, isRetriable)
}

// timeUntilDeadline reports how long ctx has left, or the largest possible
// duration when it carries no deadline. Send always derives one, so the fallback
// is unreachable there and exists so the helper is total.
func timeUntilDeadline(ctx context.Context) time.Duration {
	deadline, ok := ctx.Deadline()
	if !ok {
		return time.Duration(1<<63 - 1)
	}
	return time.Until(deadline)
}

// isRetriable reports whether err is the one failure code the policy re-sends:
// the code a server gives a serialisation conflict and a revoked snapshot alike.
// Neither committed anything, and a retry of either runs against a fresh
// snapshot (SPEC/GRAPH.md § Concurrency Inside the Server, rules 4 and 5).
//
// Nothing else is retried, and the omissions are deliberate. A statement the
// engine refused fails the same way every time. A connection lost after the
// statement was sent must NOT be re-sent, because the statement may already have
// committed (SPEC/GRAPH.md § Server Resolution, rule 4). An unreachable server is
// a resolution failure the caller reports rather than works around.
func isRetriable(err error) bool {
	var se *SendError
	return errors.As(err, &se) && se.retriable
}

// sendOnce performs one attempt: connect, handshake, authenticate, RUN, PULL.
//
// The boundary that matters is the RUN write. Before it, a transport failure is
// a server that could not be reached and nothing has run; after it, the statement
// is in flight and its outcome is unknown, which is a different failure with a
// different line and a different rule about falling back.
//
// Each attempt counts the record bytes it receives from zero, because each runs
// on a session of its own: the rows an abandoned attempt received are dropped
// with it (SPEC/GRAPH.md § Received Result Ceiling, rule 3).
func sendOnce(ctx context.Context, socketPath, statement string, ceiling int64) (*Result, error) {
	if err := ctx.Err(); err != nil {
		// The deadline expired while the retry policy was sleeping. Attempting
		// the connection would only produce the same verdict a moment later.
		return nil, &SendError{Kind: FailureUnanswered, Socket: socketPath, Cause: err}
	}

	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", socketPath)
	if err != nil {
		return nil, &SendError{Kind: FailureUnreachable, Socket: socketPath, Cause: err}
	}
	defer conn.Close() //nolint:errcheck // the result is already read or already lost; a close error cannot change it

	if deadline, ok := ctx.Deadline(); ok {
		if err := conn.SetDeadline(deadline); err != nil {
			return nil, &SendError{Kind: FailureUnreachable, Socket: socketPath, Cause: err}
		}
	}

	// **A caller that cancels stops the statement, not merely its wait for the
	// answer.** The deadline above ends the wait, and it leaves the connection
	// intact on purpose (see transportFailure). A cancellation is different: the
	// caller has gone — a browser that disconnected from the web endpoint — and a
	// connection left open would let the server run the statement to its end and
	// commit it for nobody, which is what rmp task #563 observed: a write
	// cancelled half a second in was committed seconds later. The server cancels a
	// statement whose connection closes, so closing it is how the cancellation
	// crosses the protocol (SPEC/WEB.md § Graph Query Time Budget, rule 2).
	//
	// Only a cancellation closes it. ctx is Send's derived context, so it reports
	// Canceled when the caller's context was cancelled and DeadlineExceeded when a
	// deadline fired; the second keeps its own classification, FailureUnanswered,
	// which a closed connection would turn into FailureLost (SPEC/GRAPH.md
	// § Server Resolution, rule 7).
	var cancelled atomic.Bool
	stopWatching := context.AfterFunc(ctx, func() {
		if errors.Is(ctx.Err(), context.Canceled) {
			cancelled.Store(true)
			_ = conn.Close() //nolint:errcheck // closing is the whole purpose; the read it interrupts reports the outcome
		}
	})
	defer stopWatching()

	result, err := runExchange(ctx, conn, socketPath, statement, ceiling)
	if err != nil && cancelled.Load() {
		return nil, cancelledFailure(err, ctx.Err())
	}
	return result, err
}

// runExchange runs one connection's Bolt exchange: handshake, authentication, and
// the statement.
func runExchange(ctx context.Context, conn net.Conn, socketPath, statement string, ceiling int64) (*Result, error) {
	s := &session{
		socket:  socketPath,
		conn:    conn,
		reader:  proto.NewChunkedReader(conn),
		writer:  proto.NewChunkedWriter(conn),
		ceiling: ceiling,
	}

	version, err := handshake(ctx, conn)
	if err != nil {
		return nil, &SendError{Kind: FailureUnreachable, Socket: socketPath, Cause: err}
	}
	if err := s.authenticate(version); err != nil {
		return nil, err
	}
	return s.run(ctx, statement)
}

// cancelledFailure restates a failure the caller's cancellation caused, so its
// cause says so: the transport observation alone reads as a server that closed
// the connection, when it was this side that closed it. The kind is kept — a
// statement that had been sent is still one whose outcome is unknown, because it
// may have committed before the close reached the server — and the cancellation
// is matchable with errors.Is.
func cancelledFailure(err, cancellation error) error {
	var sendErr *SendError
	if !errors.As(err, &sendErr) {
		return err
	}
	restated := *sendErr
	restated.Cause = fmt.Errorf("the caller cancelled the statement: %w", errors.Join(cancellation, sendErr.Cause))
	restated.retriable = false
	return &restated
}

// session is one connection's client half of the Bolt exchange.
//
// It is not safe for concurrent use and is never shared: one is built per
// attempt, used once, and dropped with its connection. The engine's own packages
// carry the same restriction (proto and packstream are both documented as unsafe
// for concurrent use), and this respects it by construction rather than by
// discipline.
type session struct {
	conn   net.Conn
	reader *proto.ChunkedReader
	writer *proto.ChunkedWriter
	socket string

	// ceiling is the most record bytes this attempt receives, and received the
	// record bytes it has received so far (SPEC/GRAPH.md § Received Result
	// Ceiling, rules 2 to 4).
	ceiling  int64
	received int64

	// sent records that the statement has crossed the wire, which is what
	// separates a server that could not be reached from a statement whose outcome
	// is unknown.
	sent bool
}

// authenticate performs HELLO and, on Bolt 5.1 and above, the LOGON that version
// split out of it.
//
// Sending a LOGON to a server that authenticates inline at HELLO would be an
// illegal transition, and omitting one on a server that defers authentication
// leaves the session short of READY, so the version decides. The threshold is the
// protocol's, not a preference: 5.1 introduced the split flow.
func (s *session) authenticate(version proto.Version) error {
	hello := &proto.Hello{Extra: map[string]packstream.Value{
		"user_agent": userAgent,
	}}
	if !deferredAuth(version) {
		// Bolt 5.0 and below authenticate inline, so the credentials the LOGON
		// would have carried travel on the HELLO instead.
		hello.Extra["scheme"] = authScheme
	}
	if err := s.exchangeSuccess(hello); err != nil {
		return err
	}
	if !deferredAuth(version) {
		return nil
	}
	return s.exchangeSuccess(&proto.Logon{Auth: map[string]packstream.Value{
		"scheme": authScheme,
	}})
}

// deferredAuth reports whether version defers authentication from HELLO to
// LOGON, which Bolt 5.1 and later do.
func deferredAuth(version proto.Version) bool {
	if version.Major != 5 {
		return version.Major > 5
	}
	return version.Minor >= 1
}

// exchangeSuccess sends one request and requires a SUCCESS in reply. It is the
// shape of every step of the session's setup, where anything but a success means
// the server could not be reached in a usable state.
func (s *session) exchangeSuccess(request any) error {
	if err := s.write(request); err != nil {
		return err
	}
	response, err := s.read()
	if err != nil {
		return err
	}
	if _, ok := response.(*proto.Success); ok {
		return nil
	}
	if failure, ok := response.(*proto.Failure); ok {
		return &SendError{
			Kind: FailureUnreachable, Socket: s.socket,
			Code: failure.Code, Diagnostic: failure.Message,
			Cause: fmt.Errorf("the server refused the session: %s: %w", failure.Code, errProtocolViolation),
		}
	}
	return &SendError{
		Kind: FailureUnreachable, Socket: s.socket,
		Cause: fmt.Errorf("the server answered %T where a success was required: %w", response, errProtocolViolation),
	}
}

// run sends the statement and streams its result back, a batch of
// pullBatchSize rows per PULL, for as long as the record bytes stay within the
// session's ceiling (SPEC/GRAPH.md § Received Result Ceiling).
//
// The statement executes at RUN and not at PULL, measured on rmp task #367: an
// aggregating statement returned its RUN success only after its full budget had
// been spent, and the PULL that followed carried the failure. Both messages are
// therefore treated as places a statement's failure can surface, and neither is
// assumed to be the cheap one.
func (s *session) run(ctx context.Context, statement string) (*Result, error) {
	runMsg := &proto.Run{
		Query:      statement,
		Parameters: map[string]packstream.Value{},
		Extra:      map[string]packstream.Value{},
	}
	if err := s.write(runMsg); err != nil {
		return nil, err
	}
	// From here the statement is in flight, whatever happens to the connection.
	s.sent = true

	response, err := s.read()
	if err != nil {
		return nil, err
	}
	success, ok := response.(*proto.Success)
	if !ok {
		return nil, s.responseFailure(ctx, response)
	}

	result := &Result{Columns: columnsOf(success.Metadata), Rows: [][]expr.Value{}}

	// The result is pulled a batch of pullBatchSize rows at a time, and never
	// with n = -1 (SPEC/GRAPH.md § Received Result Ceiling, rule 1).
	if err := s.write(&proto.Pull{N: pullBatchSize, QID: -1}); err != nil {
		return nil, err
	}
	for {
		response, err := s.readStreamed()
		if err != nil {
			return nil, err
		}
		switch m := response.(type) {
		case *proto.Record:
			row, mapErr := s.mapRow(m.Data)
			if mapErr != nil {
				return nil, mapErr
			}
			result.Rows = append(result.Rows, row)
		case *proto.Success:
			if hasMore(m.Metadata) {
				// The SUCCESS that ends a batch with more to come carries
				// nothing the result needs: the notifications, the plan and the
				// counters travel in the SUCCESS that ends the stream.
				if err := s.write(&proto.Pull{N: pullBatchSize, QID: -1}); err != nil {
					return nil, err
				}
				continue
			}
			result.Notifications = notificationsOf(m.Metadata)
			// The plan travels in the SUCCESS that terminates the stream, beside
			// the notifications, because it is complete only once the statement
			// is. At most one of the two keys is ever written.
			result.Plan = planOf(m.Metadata, "plan")
			result.Profile = planOf(m.Metadata, "profile")
			// Same message, same window, same reason: the write effects are
			// final only once the statement is, so the server computes them for
			// the SUCCESS that terminates the stream and writes them beside the
			// notifications and the plan. The key is absent whenever the
			// statement changed nothing.
			result.Counters = countersOf(m.Metadata)
			return result, nil
		default:
			return nil, s.responseFailure(ctx, response)
		}
	}
}

// mapRow maps one record's fields onto the engine's value model.
func (s *session) mapRow(data []packstream.Value) ([]expr.Value, error) {
	row := make([]expr.Value, len(data))
	for i, cell := range data {
		value, err := toExprValue(cell)
		if err != nil {
			return nil, &SendError{Kind: FailureMapping, Socket: s.socket, Diagnostic: err.Error()}
		}
		row[i] = value
	}
	return row, nil
}

// responseFailure classifies a server response that is not the one the exchange
// expected.
//
// A FAILURE carries the server's own code, which is what separates the outcomes
// a caller reports differently: the budget, the retriable code of a conflict or
// a revoked snapshot — split by its message — and everything else. An IGNORED or an unexpected message type is neither the
// statement's failure nor the connection's, so it is reported as the connection
// having become unusable, which is what it is.
func (s *session) responseFailure(ctx context.Context, response any) error {
	failure, ok := response.(*proto.Failure)
	if !ok {
		return &SendError{
			Kind: FailureLost, Socket: s.socket,
			Cause: fmt.Errorf("the server answered %T mid-statement: %w", response, errProtocolViolation),
		}
	}
	switch failure.Code {
	case timeoutCode:
		// The server cut the statement at its own budget and answered. The
		// caller's deadline is deliberately later than that, so this is the
		// failure that should arrive — and it says truthfully that nothing was
		// written, because the engine rolled the transaction back before
		// reporting it.
		return &SendError{
			Kind: FailureBudget, Socket: s.socket,
			Code: failure.Code, Diagnostic: failure.Message,
		}
	case outdatedCode:
		return &SendError{
			// The code carries two conditions and the message decides which, on
			// THIS attempt. The policy returns the last attempt's error, so an
			// exhausted run reports the condition its last attempt met, whatever
			// the earlier ones met (SPEC/GRAPH.md § Concurrency Inside the
			// Server, rule 4).
			Kind: outdatedKind(failure.Message), Socket: s.socket,
			Code: failure.Code, Diagnostic: failure.Message,
			// Retried while the policy and the deadline allow it, whichever
			// condition it is. Once neither does, this same value reaches the
			// caller as the condition it is, under a kind and a published line
			// of its own (SPEC/GRAPH.md § Server Resolution, rule 8).
			retriable: ctx.Err() == nil,
		}
	case batchedCode:
		// A batched statement that stopped. Not retriable on any ground: the
		// batches before the failing one are committed, and a re-send would
		// apply them again. The count is read from the diagnostic and from
		// nothing else (SPEC/GRAPH.md § Error Handling and Exit Codes, rule 13).
		return &SendError{
			Kind: FailureBatched, Socket: s.socket,
			Code: failure.Code, Diagnostic: failure.Message,
			Committed: committedBatches(failure.Message),
		}
	case overLongNameCode, overLongFieldCode:
		// The engine refused the field before the statement changed anything and
		// rolled the transaction back, so nothing was written; its diagnostic,
		// which names the field kind and both figures, is forwarded unchanged.
		return &SendError{
			Kind: FailureFieldTooLong, Socket: s.socket,
			Code: failure.Code, Diagnostic: failure.Message,
		}
	default:
		return &SendError{
			Kind: FailureStatement, Socket: s.socket,
			Code: failure.Code, Diagnostic: failure.Message,
		}
	}
}

// outdatedKind splits a failure under outdatedCode by its message: a message
// that contains conflictMarker is a serialisation conflict, and every other one
// is a revoked snapshot (SPEC/GRAPH.md § Concurrency Inside the Server, rule 4).
func outdatedKind(message string) Failure {
	if strings.Contains(message, conflictMarker) {
		return FailureConflict
	}
	return FailureRevoked
}

// committedBatches returns the number of batches the engine's diagnostic states
// remain committed, or -1 when the diagnostic does not state it in the form
// committedBatchesPattern reads — including a number too large to hold, which
// no engine reports and which this function declines to guess at.
func committedBatches(diagnostic string) int64 {
	m := committedBatchesPattern.FindStringSubmatch(diagnostic)
	if m == nil {
		return -1
	}
	n, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil {
		return -1
	}
	return n
}

// write frames and sends one request message.
func (s *session) write(request any) error {
	var buf bytes.Buffer
	enc := packstream.NewEncoder(&buf)
	if err := proto.EncodeRequest(enc, request); err != nil {
		return s.transportFailure(err)
	}
	if err := enc.Flush(); err != nil {
		return s.transportFailure(err)
	}
	if err := s.writer.WriteMessage(buf.Bytes()); err != nil {
		return s.transportFailure(err)
	}
	return nil
}

// hasMore reports whether a PULL's SUCCESS says the result has more rows to
// pull. An absent or non-boolean has_more is a result that is complete.
func hasMore(metadata map[string]packstream.Value) bool {
	more, _ := metadata["has_more"].(bool)
	return more
}

// readStreamed receives one response message in answer to a PULL, counting the
// record bytes against the attempt's ceiling.
//
// What is counted is the length of each RECORD message as reassembled from its
// chunks — the PackStream structure, its marker, signature and field list
// included, the chunk headers and the end-of-message marker excluded — and
// nothing else (SPEC/GRAPH.md § Received Result Ceiling, rule 3). The structure
// is recognised by its marker and signature before it is decoded, so the record
// that takes the count above the ceiling is dropped unread and unmapped: the
// rows the attempt holds never amount to more than the ceiling (rule 4). A count
// equal to the ceiling is within it.
//
// Returning the failure is all that ends the reception: the session sends
// nothing more, and sendOnce closes the connection on its way out, with no
// DISCARD, RESET or GOODBYE (rule 5). The failure is not retriable (rule 6).
//
// The three checks one record meets run in a fixed order: the chunk reader's
// limit on one message while ReadMessage reassembles it, then the count, then
// the decoder's budget while decode decodes it (rule 8). A record longer than
// the reader's limit is therefore never counted, and a record that takes the
// count above the ceiling is never decoded.
func (s *session) readStreamed() (any, error) {
	msg, err := s.reader.ReadMessage()
	if err != nil {
		return nil, s.readFailure(err)
	}
	if isRecordMessage(msg) {
		s.received += int64(len(msg))
		if s.received > s.ceiling {
			return nil, &SendError{Kind: FailureResultCeiling, Socket: s.socket}
		}
	}
	return s.decode(msg)
}

// recordMarker is the PackStream marker of a structure of one field, which is
// what a RECORD is: TinyStruct (0xB0) with a field count of 1, its one field the
// list of values.
const recordMarker byte = 0xB1

// isRecordMessage reports whether msg is a RECORD message, by the marker and
// signature that open it. DecodeResponse selects the message type by the same
// signature, so a message recognised here decodes as a RECORD and as nothing
// else.
func isRecordMessage(msg []byte) bool {
	return len(msg) >= 2 && msg[0] == recordMarker && msg[1] == proto.TagRecord
}

// read receives one response message.
func (s *session) read() (any, error) {
	msg, err := s.reader.ReadMessage()
	if err != nil {
		return nil, s.readFailure(err)
	}
	return s.decode(msg)
}

// decode decodes one response message the reader reassembled.
func (s *session) decode(msg []byte) (any, error) {
	response, err := proto.DecodeResponse(packstream.NewDecoder(bytes.NewReader(msg)))
	if err != nil {
		return nil, s.readFailure(err)
	}
	return response, nil
}

// readFailure classifies a failure to read or decode a response message.
//
// A message of the statement's answer that the protocol library refused for
// its size — the chunk reader's limit on one message, or the decoder's budget
// for one message — is FailureMessageTooLarge, matched against the library's
// two sentinels and never by the error's text. It is checked ahead of the
// deadline, because the library wraps a drain the deadline interrupted under
// the same sentinel, and the refusal is what ended the read. Every other
// failure is classified by transportFailure.
//
// Before the statement is sent the refusal stays the unreachable server it
// always was: no statement had an answer to refuse, and the session never
// reached the state in which one runs (SPEC/GRAPH.md § Received Result
// Ceiling, rule 4).
func (s *session) readFailure(err error) error {
	if s.sent && messageTooLarge(err) {
		return &SendError{
			Kind: FailureMessageTooLarge, Socket: s.socket,
			Cause: err, Diagnostic: err.Error(),
		}
	}
	return s.transportFailure(err)
}

// messageTooLarge reports whether err is the protocol library refusing one
// message for its size: the chunk reader's message-too-large sentinel or the
// decoder's decoded-memory sentinel.
func messageTooLarge(err error) bool {
	return errors.Is(err, proto.ErrMessageTooLarge) || errors.Is(err, packstream.ErrDecodedMemoryExceeded)
}

// transportFailure classifies an I/O or framing failure by WHEN it happened and
// by WHAT ended the wait.
//
// Before the statement was sent, nothing ran and the server was simply not
// reachable through this socket. After it, the statement is in flight and the
// question becomes which of two things happened: the connection died, or it
// stayed up and the server did not answer inside the caller's backstop. They are
// told apart by the deadline, because a deadline that fires leaves the connection
// intact and the server alive — which is exactly what a statement the budget cut
// mid-write looks like from outside, the engine's undo replay running past the
// deadline by a factor nothing bounds.
func (s *session) transportFailure(err error) error {
	if !s.sent {
		return &SendError{Kind: FailureUnreachable, Socket: s.socket, Cause: err}
	}
	if errors.Is(err, os.ErrDeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		return &SendError{Kind: FailureUnanswered, Socket: s.socket, Cause: err}
	}
	return &SendError{Kind: FailureLost, Socket: s.socket, Cause: err}
}

// columnsOf reads the result's ordered column names out of a RUN success's
// metadata. A statement that produces no columns carries no "fields" key, and the
// nil this returns for it is the discriminator between the two published shapes.
func columnsOf(metadata map[string]packstream.Value) []string {
	raw, ok := metadata["fields"].([]packstream.Value)
	if !ok {
		return nil
	}
	columns := make([]string, 0, len(raw))
	for _, field := range raw {
		name, ok := field.(string)
		if !ok {
			continue
		}
		columns = append(columns, name)
	}
	if len(columns) == 0 {
		return nil
	}
	return columns
}

// notificationsOf reads the advisory notifications out of the final success's
// metadata. The key is absent when the engine attached none, which is the
// ordinary case.
func notificationsOf(metadata map[string]packstream.Value) []Notification {
	raw, ok := metadata["notifications"].([]packstream.Value)
	if !ok || len(raw) == 0 {
		return nil
	}
	out := make([]Notification, 0, len(raw))
	for _, entry := range raw {
		fields, ok := entry.(map[string]packstream.Value)
		if !ok {
			continue
		}
		out = append(out, Notification{
			Severity:    stringField(fields, "severity"),
			Code:        stringField(fields, "code"),
			Description: stringField(fields, "description"),
		})
	}
	return out
}

// stringField reads one string out of a protocol map, yielding the empty string
// for a key that is absent or carries something else.
func stringField(fields map[string]packstream.Value, key string) string {
	s, _ := fields[key].(string)
	return s
}

// Bolt structure tags. They are the tags GoGraph's own encoder writes
// (bolt/server/entity_struct.go and session.go), transcribed from the decoder
// contract both sides were built against — the neo4j-go-driver hydrator — so the
// two halves of this product describe one protocol.
const (
	tagNode                byte = 0x4E // 'N' [id, labels, properties, element_id]
	tagRelationship        byte = 0x52 // 'R' [id, start, end, type, properties, +3 element ids]
	tagUnboundRelationship byte = 0x72 // 'r' [id, type, properties, element_id]
	tagPath                byte = 0x50 // 'P' [nodes, unbound relationships, indices]
	tagDate                byte = 0x44 // 'D' [epoch day]
	tagLocalTime           byte = 0x74 // 't' [nanoseconds of day]
	tagTime                byte = 0x54 // 'T' [nanoseconds of day, zone offset seconds]
	tagLocalDateTime       byte = 0x64 // 'd' [epoch second, nanosecond]
	tagDateTimeOffset      byte = 0x49 // 'I' [utc epoch second, nanosecond, zone offset seconds]
	tagDateTimeZoneID      byte = 0x69 // 'i' [utc epoch second, nanosecond, zone id]
	tagLegacyDateTimeOff   byte = 0x46 // 'F' [local epoch second, nanosecond, zone offset seconds]
	tagLegacyDateTimeZone  byte = 0x66 // 'f' [local epoch second, nanosecond, zone id]
	tagDuration            byte = 0x45 // 'E' [months, days, seconds, nanoseconds]
	tagPoint2D             byte = 0x58 // 'X' [srid, x, y]
	tagPoint3D             byte = 0x59 // 'Y' [srid, x, y, z]
)

// errUnrepresentable is the class every failure of the protocol-to-value mapping
// carries.
//
// It exists because a mapping failure has to be MATCHABLE and not merely
// readable: SPEC/DATA_FORMATS.md § Graph Client Result, rule 3, makes such a
// value fail the statement rather than become a placeholder, and a caller that
// has to tell that outcome from an engine refusal needs something better than a
// string comparison. Each wrap adds what was found; this says what was wrong with
// it.
var errUnrepresentable = errors.New("the published result shape has no representation for it")

// errProtocolViolation is the class of a server answer the exchange cannot
// continue from: a message where another was required, or a session the server
// refused. It is not the statement's failure and not the connection's — the bytes
// arrived and were decoded — so it is named apart from both.
var errProtocolViolation = errors.New("the server did not answer the protocol")

// secondsPerDay is the divisor GoGraph's encoder used to turn a date into an
// epoch day, and therefore the multiplier that inverts it.
const secondsPerDay = 86400

// toExprValue maps one protocol value onto the engine's value model.
//
// A value it cannot map is an ERROR and never a substitute. The published result
// shape is a claim about what the graph holds, and a placeholder in place of a
// value would make that claim false in the one case a caller most needs it to be
// true (SPEC/DATA_FORMATS.md § Graph Client Result, rule 3).
func toExprValue(v packstream.Value) (expr.Value, error) {
	switch x := v.(type) {
	case nil:
		return expr.Null, nil
	case bool:
		return expr.BoolValue(x), nil
	case int64:
		return expr.IntegerValue(x), nil
	case float64:
		return expr.FloatValue(x), nil
	case string:
		return expr.StringValue(x), nil
	case []byte:
		// PackStream carries a byte string; the published shape carries a
		// base64-standard-encoded JSON string for one, and the engine's value
		// model has no byte kind to hold it in between. Encoding here is what
		// makes the serialiser downstream produce exactly the published
		// representation without learning a new kind
		// (SPEC/DATA_FORMATS.md § Property-Type Mapping).
		return expr.StringValue(base64.StdEncoding.EncodeToString(x)), nil
	case []packstream.Value:
		return toListValue(x)
	case map[string]packstream.Value:
		return toMapValue(x)
	case packstream.Struct:
		return toStructValue(x)
	default:
		return nil, fmt.Errorf("unsupported protocol value of type %T: %w", v, errUnrepresentable)
	}
}

// toListValue maps a protocol list element-wise.
func toListValue(raw []packstream.Value) (expr.ListValue, error) {
	out := make(expr.ListValue, len(raw))
	for i, element := range raw {
		value, err := toExprValue(element)
		if err != nil {
			return nil, err
		}
		out[i] = value
	}
	return out, nil
}

// toMapValue maps a protocol map value-wise. It returns a non-nil map for an
// empty one, so a property bag with no entries renders as {} rather than null.
func toMapValue(raw map[string]packstream.Value) (expr.MapValue, error) {
	out := make(expr.MapValue, len(raw))
	for key, element := range raw {
		value, err := toExprValue(element)
		if err != nil {
			return nil, err
		}
		out[key] = value
	}
	return out, nil
}

// toStructValue maps a protocol structure onto the value kind its tag names.
//
//nolint:gocyclo,cyclop // one branch per protocol structure tag; splitting the dispatch would hide which tags are covered
func toStructValue(s packstream.Struct) (expr.Value, error) {
	switch s.Tag {
	case tagNode:
		return toNodeValue(s)
	case tagRelationship:
		return toRelationshipValue(s)
	case tagPath:
		return toPathValue(s)
	case tagDate:
		day, err := intField(s, 0)
		if err != nil {
			return nil, err
		}
		return expr.DateFromTime(time.Unix(day*secondsPerDay, 0).UTC()), nil
	case tagLocalTime:
		nanos, err := intField(s, 0)
		if err != nil {
			return nil, err
		}
		return expr.LocalTimeValue{Nanos: nanos}, nil
	case tagTime:
		nanos, err := intField(s, 0)
		if err != nil {
			return nil, err
		}
		offset, err := narrowField(s, 1)
		if err != nil {
			return nil, err
		}
		return expr.TimeValue{Nanos: nanos, OffsetSec: offset}, nil
	case tagLocalDateTime:
		return toLocalDateTimeValue(s)
	case tagDateTimeOffset, tagLegacyDateTimeOff:
		return toOffsetDateTimeValue(s, s.Tag == tagLegacyDateTimeOff)
	case tagDateTimeZoneID, tagLegacyDateTimeZone:
		return toZonedDateTimeValue(s, s.Tag == tagLegacyDateTimeZone)
	case tagDuration:
		return toDurationValue(s)
	case tagPoint2D, tagPoint3D:
		return toPointValue(s)
	default:
		return nil, fmt.Errorf("unsupported protocol structure tag 0x%02X: %w", s.Tag, errUnrepresentable)
	}
}

// toNodeValue maps the 'N' structure. The element id Bolt 5 appends is read and
// dropped: publishing it would make a result depend on which path carried it,
// which is the one thing the published shape may not do
// (SPEC/DATA_FORMATS.md § Graph Client Result, rules 1 and 2).
func toNodeValue(s packstream.Struct) (expr.NodeValue, error) {
	id, err := identifierField(s, 0)
	if err != nil {
		return expr.NodeValue{}, err
	}
	labels, err := stringListField(s, 1)
	if err != nil {
		return expr.NodeValue{}, err
	}
	properties, err := propertiesField(s, 2)
	if err != nil {
		return expr.NodeValue{}, err
	}
	return expr.NodeValue{ID: id, Labels: labels, Properties: properties}, nil
}

// toRelationshipValue maps the 'R' structure, which carries its endpoints.
func toRelationshipValue(s packstream.Struct) (expr.RelationshipValue, error) {
	id, err := identifierField(s, 0)
	if err != nil {
		return expr.RelationshipValue{}, err
	}
	startID, err := identifierField(s, 1)
	if err != nil {
		return expr.RelationshipValue{}, err
	}
	endID, err := identifierField(s, 2)
	if err != nil {
		return expr.RelationshipValue{}, err
	}
	relType, err := stringFieldAt(s, 3)
	if err != nil {
		return expr.RelationshipValue{}, err
	}
	properties, err := propertiesField(s, 4)
	if err != nil {
		return expr.RelationshipValue{}, err
	}
	return expr.RelationshipValue{
		ID: id, StartID: startID, EndID: endID,
		Type: relType, Properties: properties,
	}, nil
}

// toPathValue maps the 'P' structure by REPLAYING its index list rather than by
// trusting the order of its node list.
//
// A path carries its relationships in the unbound form, which omits the
// endpoints, and supplies them through pairs of indices instead: a one-based,
// signed relationship index whose sign says whether the hop traverses the
// relationship in its natural direction, and a zero-based node index naming the
// hop's end node. Replaying that is what makes a reverse-traversed hop come back
// with its endpoints the right way round, and it is the only way to recover the
// endpoints the unbound form dropped.
func toPathValue(s packstream.Struct) (expr.PathValue, error) {
	rawNodes, err := listField(s, 0)
	if err != nil {
		return expr.PathValue{}, err
	}
	rawRels, err := listField(s, 1)
	if err != nil {
		return expr.PathValue{}, err
	}
	indices, err := listField(s, 2)
	if err != nil {
		return expr.PathValue{}, err
	}
	if len(indices)%2 != 0 {
		return expr.PathValue{}, fmt.Errorf("a path carries %d index entries, which is not a whole number of hops: %w", len(indices), errUnrepresentable)
	}

	nodes, err := pathNodes(rawNodes)
	if err != nil {
		return expr.PathValue{}, err
	}
	if len(nodes) == 0 {
		return expr.PathValue{}, errEmptyPath
	}

	unbound, err := pathRelationships(rawRels)
	if err != nil {
		return expr.PathValue{}, err
	}

	walk := make([]expr.NodeValue, 0, len(indices)/2+1)
	hops := make([]expr.RelationshipValue, 0, len(indices)/2)
	walk = append(walk, nodes[0])
	previous := nodes[0]
	for i := 0; i < len(indices); i += 2 {
		relIndex, ok := indices[i].(int64)
		if !ok {
			return expr.PathValue{}, fmt.Errorf("a path's relationship index is %T rather than an integer: %w", indices[i], errUnrepresentable)
		}
		nodeIndex, ok := indices[i+1].(int64)
		if !ok {
			return expr.PathValue{}, fmt.Errorf("a path's node index is %T rather than an integer: %w", indices[i+1], errUnrepresentable)
		}
		if nodeIndex < 0 || nodeIndex >= int64(len(nodes)) {
			return expr.PathValue{}, fmt.Errorf("a path's node index %d is outside its %d nodes: %w", nodeIndex, len(nodes), errUnrepresentable)
		}
		next := nodes[nodeIndex]

		reversed := relIndex < 0
		slot := relIndex - 1
		if reversed {
			slot = -relIndex - 1
		}
		if slot < 0 || slot >= int64(len(unbound)) {
			return expr.PathValue{}, fmt.Errorf("a path's relationship index %d is outside its %d relationships: %w", relIndex, len(unbound), errUnrepresentable)
		}
		hop := unbound[slot]
		if reversed {
			hop.StartID, hop.EndID = next.ID, previous.ID
		} else {
			hop.StartID, hop.EndID = previous.ID, next.ID
		}
		hops = append(hops, hop)
		walk = append(walk, next)
		previous = next
	}

	return expr.PathValue{Nodes: walk, Relationships: hops}, nil
}

// errEmptyPath is a path structure carrying no node at all, which no well-formed
// path is: the shortest one is a single node with no relationship.
var errEmptyPath = fmt.Errorf("a path carries no node: %w", errUnrepresentable)

// pathNodes maps a path's node list.
func pathNodes(raw []packstream.Value) ([]expr.NodeValue, error) {
	out := make([]expr.NodeValue, len(raw))
	for i, entry := range raw {
		s, ok := entry.(packstream.Struct)
		if !ok || s.Tag != tagNode {
			return nil, fmt.Errorf("a path's node %d is %T rather than a node structure: %w", i, entry, errUnrepresentable)
		}
		node, err := toNodeValue(s)
		if err != nil {
			return nil, err
		}
		out[i] = node
	}
	return out, nil
}

// pathRelationships maps a path's unbound-relationship list. The endpoints are
// left zero here and are filled in by the index replay, which is the only place
// they exist.
func pathRelationships(raw []packstream.Value) ([]expr.RelationshipValue, error) {
	out := make([]expr.RelationshipValue, len(raw))
	for i, entry := range raw {
		s, ok := entry.(packstream.Struct)
		if !ok || s.Tag != tagUnboundRelationship {
			return nil, fmt.Errorf("a path's relationship %d is %T rather than an unbound relationship structure: %w", i, entry, errUnrepresentable)
		}
		id, err := identifierField(s, 0)
		if err != nil {
			return nil, err
		}
		relType, err := stringFieldAt(s, 1)
		if err != nil {
			return nil, err
		}
		properties, err := propertiesField(s, 2)
		if err != nil {
			return nil, err
		}
		out[i] = expr.RelationshipValue{ID: id, Type: relType, Properties: properties}
	}
	return out, nil
}

// toLocalDateTimeValue maps the 'd' structure. The engine stores a zoneless
// date-time as a UTC time.Time whose zone is a sentinel rather than an offset, so
// the instant is rebuilt in UTC and the wall clock comes back unchanged.
func toLocalDateTimeValue(s packstream.Struct) (expr.LocalDateTimeValue, error) {
	seconds, err := intField(s, 0)
	if err != nil {
		return expr.LocalDateTimeValue{}, err
	}
	nanos, err := intField(s, 1)
	if err != nil {
		return expr.LocalDateTimeValue{}, err
	}
	return expr.LocalDateTimeValue{T: time.Unix(seconds, nanos).UTC()}, nil
}

// toOffsetDateTimeValue maps the 'I' and 'F' structures, which differ only in
// what their seconds field means: Bolt 5 carries the true UTC instant, while the
// legacy Bolt 4.4 form carries the wall clock expressed as if it were UTC. The
// offset is subtracted from the legacy form to recover the instant.
func toOffsetDateTimeValue(s packstream.Struct, legacy bool) (expr.DateTimeValue, error) {
	seconds, err := intField(s, 0)
	if err != nil {
		return expr.DateTimeValue{}, err
	}
	nanos, err := intField(s, 1)
	if err != nil {
		return expr.DateTimeValue{}, err
	}
	offset, err := intField(s, 2)
	if err != nil {
		return expr.DateTimeValue{}, err
	}
	if legacy {
		seconds -= offset
	}
	zone := time.FixedZone("", int(offset)) //nolint:gosec // G115: a zone offset is bounded by ±18 hours, far inside int
	return expr.DateTimeValue{T: time.Unix(seconds, nanos).In(zone)}, nil
}

// toZonedDateTimeValue maps the 'i' and 'f' structures, whose third field is an
// IANA zone name rather than an offset.
//
// A name the running system cannot resolve falls back to UTC rather than failing
// the statement: the instant is already exact — it is carried by the seconds and
// nanoseconds — and every published rendering of a date-time is in UTC, so the
// zone affects nothing a caller reads. Failing here would refuse a result that is
// correct because a time-zone database is missing.
func toZonedDateTimeValue(s packstream.Struct, legacy bool) (expr.DateTimeValue, error) {
	seconds, err := intField(s, 0)
	if err != nil {
		return expr.DateTimeValue{}, err
	}
	nanos, err := intField(s, 1)
	if err != nil {
		return expr.DateTimeValue{}, err
	}
	name, err := stringFieldAt(s, 2)
	if err != nil {
		return expr.DateTimeValue{}, err
	}
	zone, loadErr := time.LoadLocation(name)
	if loadErr != nil {
		zone = time.UTC
	}
	if legacy {
		// The legacy form's seconds are the wall clock expressed as if UTC, so
		// the instant is whatever that wall clock is in the named zone.
		asUTC := time.Unix(seconds, nanos).UTC()
		return expr.DateTimeValue{T: time.Date(asUTC.Year(), asUTC.Month(), asUTC.Day(),
			asUTC.Hour(), asUTC.Minute(), asUTC.Second(), asUTC.Nanosecond(), zone)}, nil
	}
	return expr.DateTimeValue{T: time.Unix(seconds, nanos).In(zone)}, nil
}

// toDurationValue maps the 'E' structure.
func toDurationValue(s packstream.Struct) (expr.DurationValue, error) {
	months, err := intField(s, 0)
	if err != nil {
		return expr.DurationValue{}, err
	}
	days, err := intField(s, 1)
	if err != nil {
		return expr.DurationValue{}, err
	}
	seconds, err := intField(s, 2)
	if err != nil {
		return expr.DurationValue{}, err
	}
	nanos, err := narrowField(s, 3)
	if err != nil {
		return expr.DurationValue{}, err
	}
	return expr.DurationValue{Months: months, Days: days, Seconds: seconds, Nanos: nanos}, nil
}

// toPointValue maps the 'X' (two-dimensional) and 'Y' (three-dimensional)
// structures onto the engine's point.
//
// The engine writes a point as 'Y' exactly when its coordinate reference system
// is three-dimensional, and as 'X' otherwise (GoGraph bolt/server/session.go),
// and the published object carries a z member by the same rule
// (internal/graphjson). A structure whose tag disagrees with its SRID is
// therefore refused rather than mapped: a 'Y' under a two-dimensional SRID would
// lose its z, and an 'X' under a three-dimensional one would gain a z the server
// never sent (SPEC/DATA_FORMATS.md § Graph Client Result, rule 3).
func toPointValue(s packstream.Struct) (expr.PointValue, error) {
	srid, err := intField(s, 0)
	if err != nil {
		return expr.PointValue{}, err
	}
	p := expr.PointValue{SRID: srid}
	if p.X, err = floatField(s, 1); err != nil {
		return expr.PointValue{}, err
	}
	if p.Y, err = floatField(s, 2); err != nil {
		return expr.PointValue{}, err
	}
	threeD := s.Tag == tagPoint3D
	if threeD {
		if p.Z, err = floatField(s, 3); err != nil {
			return expr.PointValue{}, err
		}
	}
	if graphjson.Is3DPoint(p) != threeD {
		return expr.PointValue{}, fmt.Errorf("structure 0x%02X carries SRID %d, whose dimension the "+
			"structure does not have: %w", s.Tag, srid, errUnrepresentable)
	}
	return p, nil
}

// floatField reads field i of s as a floating-point number.
func floatField(s packstream.Struct, i int) (float64, error) {
	if i >= len(s.Fields) {
		return 0, fmt.Errorf("structure 0x%02X carries %d fields, and field %d was required: %w", s.Tag, len(s.Fields), i, errUnrepresentable)
	}
	f, ok := s.Fields[i].(float64)
	if !ok {
		return 0, fmt.Errorf("field %d of structure 0x%02X is %T rather than a float: %w", i, s.Tag, s.Fields[i], errUnrepresentable)
	}
	return f, nil
}

// intField reads field i of s as an integer.
func intField(s packstream.Struct, i int) (int64, error) {
	if i >= len(s.Fields) {
		return 0, fmt.Errorf("structure 0x%02X carries %d fields, and field %d was required: %w", s.Tag, len(s.Fields), i, errUnrepresentable)
	}
	n, ok := s.Fields[i].(int64)
	if !ok {
		return 0, fmt.Errorf("field %d of structure 0x%02X is %T rather than an integer: %w", i, s.Tag, s.Fields[i], errUnrepresentable)
	}
	return n, nil
}

// identifierField reads field i of s as an entity identifier.
//
// The engine's identifiers are uint64 and the protocol carries them as int64, so
// the narrowing has to happen somewhere; doing it here rather than at each call
// site is what lets a NEGATIVE value be refused instead of wrapping silently into
// an enormous one. Nothing this server sends is negative — the same engine wrote
// these bytes from its own uint64 — but the value arrives over a socket, and a
// mapping that trusted it would turn a corrupt or hostile message into a node
// that appears to exist (SPEC/DATA_FORMATS.md § Graph Client Result, rule 3).
func identifierField(s packstream.Struct, i int) (uint64, error) {
	n, err := intField(s, i)
	if err != nil {
		return 0, err
	}
	if n < 0 {
		return 0, fmt.Errorf("field %d of structure 0x%02X carries the negative identifier %d: %w",
			i, s.Tag, n, errUnrepresentable)
	}
	return uint64(n), nil
}

// narrowField reads field i of s as a 32-bit integer.
//
// Two protocol fields are 32-bit in the engine's value model and 64-bit on the
// wire: a zone offset in seconds, and a duration's sub-second component. Both are
// bounded far inside int32 by their own definitions — a zone offset by ±18 hours,
// a nanosecond component by 999,999,999 — so a value outside the range is a
// message that is not what it claims to be, and it is refused rather than
// truncated into a plausible one.
func narrowField(s packstream.Struct, i int) (int32, error) {
	n, err := intField(s, i)
	if err != nil {
		return 0, err
	}
	if n < math.MinInt32 || n > math.MaxInt32 {
		return 0, fmt.Errorf("field %d of structure 0x%02X carries %d, which is outside the range "+
			"the value model holds it in: %w", i, s.Tag, n, errUnrepresentable)
	}
	return int32(n), nil
}

// stringFieldAt reads field i of s as a string.
func stringFieldAt(s packstream.Struct, i int) (string, error) {
	if i >= len(s.Fields) {
		return "", fmt.Errorf("structure 0x%02X carries %d fields, and field %d was required: %w", s.Tag, len(s.Fields), i, errUnrepresentable)
	}
	value, ok := s.Fields[i].(string)
	if !ok {
		return "", fmt.Errorf("field %d of structure 0x%02X is %T rather than a string: %w", i, s.Tag, s.Fields[i], errUnrepresentable)
	}
	return value, nil
}

// listField reads field i of s as a list.
func listField(s packstream.Struct, i int) ([]packstream.Value, error) {
	if i >= len(s.Fields) {
		return nil, fmt.Errorf("structure 0x%02X carries %d fields, and field %d was required: %w", s.Tag, len(s.Fields), i, errUnrepresentable)
	}
	if s.Fields[i] == nil {
		return nil, nil
	}
	list, ok := s.Fields[i].([]packstream.Value)
	if !ok {
		return nil, fmt.Errorf("field %d of structure 0x%02X is %T rather than a list: %w", i, s.Tag, s.Fields[i], errUnrepresentable)
	}
	return list, nil
}

// stringListField reads field i of s as a list of strings. It returns a non-nil
// empty slice for an empty list, because a node with no labels publishes [] and
// never null (SPEC/DATA_FORMATS.md § Graph element mapping, rule 2).
func stringListField(s packstream.Struct, i int) ([]string, error) {
	raw, err := listField(s, i)
	if err != nil {
		return nil, err
	}
	out := make([]string, len(raw))
	for j, entry := range raw {
		value, ok := entry.(string)
		if !ok {
			return nil, fmt.Errorf("entry %d of field %d of structure 0x%02X is %T rather than a string: %w", j, i, s.Tag, entry, errUnrepresentable)
		}
		out[j] = value
	}
	return out, nil
}

// propertiesField reads field i of s as a property bag. It returns a non-nil map
// for an absent or empty one, so the published shape carries {} rather than null.
func propertiesField(s packstream.Struct, i int) (expr.MapValue, error) {
	if i >= len(s.Fields) {
		return nil, fmt.Errorf("structure 0x%02X carries %d fields, and field %d was required: %w", s.Tag, len(s.Fields), i, errUnrepresentable)
	}
	if s.Fields[i] == nil {
		return expr.MapValue{}, nil
	}
	raw, ok := s.Fields[i].(map[string]packstream.Value)
	if !ok {
		return nil, fmt.Errorf("field %d of structure 0x%02X is %T rather than a map: %w", i, s.Tag, s.Fields[i], errUnrepresentable)
	}
	return toMapValue(raw)
}
