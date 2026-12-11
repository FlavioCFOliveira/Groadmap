// Package commands — the socket half the two graph subcommands share.
//
// `graph serve` and `graph client` both name a socket: one binds it, the other
// connects to it. This file holds what is common to them: the `--socket` flag,
// the derivation of the path in force, and the lines
// SPEC/COMMANDS.md § Graph Server Socket Error Lines publishes for a failure that
// belongs to the socket rather than to the roadmap, the statement, or the store.
//
// It holds the lines ONCE. Each is published as a single sentence, and both of
// the error tables in SPEC/COMMANDS.md refer to this section rather than each
// carrying a copy; the code mirrors that arrangement, because two copies of a
// published line are two things to keep in step with one specification.
//
// The RULE those lines report is not here and is not this package's: which of
// the four states a socket is in is decided by internal/graphclient, the one
// realisation SPEC/ARCHITECTURE.md module 9 fixes. What is here is what a
// COMMAND-LINE surface does with each state — a message and an exit code — which
// is exactly the part the web interface answers differently.
package commands

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/FlavioCFOliveira/Groadmap/internal/backoff"
	"github.com/FlavioCFOliveira/Groadmap/internal/graphclient"
	"github.com/FlavioCFOliveira/Groadmap/internal/graphjson"
	"github.com/FlavioCFOliveira/Groadmap/internal/graphlock"
	"github.com/FlavioCFOliveira/Groadmap/internal/graphserve"
	"github.com/FlavioCFOliveira/Groadmap/internal/utils"
)

// backstopLine is the caller-side deadline as it appears in the published
// unanswered line.
//
// It is a LITERAL and not an interpolation, which SPEC/COMMANDS.md § Graph Server
// Socket Error Lines requires in as many words: "7.5s is the backstop itself
// rendered as a duration, a fixed value and not one the binary interpolates".
// The published line is therefore the same characters whatever a test has done to
// the budget, which is what makes it comparable in full.
//
// TestGraphSocket_BackstopLineMatchesTheDeclaredBudget is what keeps the literal
// honest: it renders the default declaration and fails if the two part company.
const backstopLine = "7.5s"

// extractSocketFlag pulls --socket and its value out of args and returns
// everything it did not consume.
//
// It refuses NOTHING else, and that is the difference between it and
// readSocketFlag. `graph serve` takes no other flag and can refuse whatever is
// left where it stands; `graph client` takes --query as well and reads a
// statement out of what remains, so the socket flag has to be removed from the
// arguments without an opinion about the rest.
//
// The flag is read in both forms (SPEC/COMMANDS.md § Serve Options, § Client
// Options): `--socket <path>`, whose value is the following token, and
// `--socket=<path>`, whose value is the text after the first "=" of the same
// token, later "=" characters included. `--socket=` supplies the empty value.
//
// A flag supplied with an empty — or whitespace-only — value is a MISSING
// parameter and not a validation failure: it names no socket at all, which is the
// same condition as writing the flag with nothing after it. The value itself is
// never trimmed, because a path is not text a user reads back and a path may
// legitimately end in a space.
func extractSocketFlag(args []string) (string, []string, error) {
	var value string
	var found bool
	rest := make([]string, 0, len(args))

	for i := 0; i < len(args); i++ {
		// A second occurrence of the flag, in either form, is refused before
		// its value is read (SPEC/COMMANDS.md § Repeated Flags).
		if found && (args[i] == socketFlagLong || strings.HasPrefix(args[i], socketFlagLong+"=")) {
			return "", nil, utils.RepeatedFlagError(args[i])
		}
		if joined, ok := strings.CutPrefix(args[i], socketFlagLong+"="); ok {
			value = joined
			found = true
			continue
		}
		if args[i] != socketFlagLong {
			rest = append(rest, args[i])
			continue
		}
		// The value is missing when there is no following token, or when the
		// next token is itself a flag: the same rule --query is read under, so
		// the two flags cannot disagree about what "supplied with no value"
		// means.
		if i+1 >= len(args) || isFlagLike(args[i+1]) {
			return "", nil, fmt.Errorf("%w: %s", utils.ErrRequired, socketFlagLong)
		}
		value = args[i+1]
		found = true
		i++
	}

	if found && strings.TrimSpace(value) == "" {
		return "", nil, fmt.Errorf("%w: %s", utils.ErrRequired, socketFlagLong)
	}
	return value, rest, nil
}

// graphSocketInForce returns the absolute path of the socket an invocation
// resolves: the value of --socket when one was given, and the path derived from
// the roadmap otherwise.
//
// All three subcommands derive it identically and through this one call, so a
// caller and a server that name the same roadmap name the same socket without
// either being told a path (SPEC/GRAPH.md § Socket Path and Permissions, rule 1;
// § Server Resolution, rule 10).
//
// It is made absolute for two reasons that pull the same way: `graph serve`
// PUBLISHES the value in its startup object, where a relative path would be
// meaningless to a reader who does not know the working directory; and every
// error line below names the socket, where the same is true.
func graphSocketInForce(roadmapName, socketFlag string) (string, error) {
	path := socketFlag
	if path == "" {
		derived, err := graphclient.SocketPath(roadmapName)
		if err != nil {
			return "", err
		}
		path = derived
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("%w: cannot resolve the socket path %s: %v", utils.ErrGraphServer, path, err)
	}
	return abs, nil
}

// graphSocketTooLong is the published line for a resolved socket path longer
// than the platform allows a socket path to be.
//
// It is the line SPEC/COMMANDS.md § Graph Server Socket Error Lines publishes,
// and it carries three interpolations and no figure of its own: the resolved
// path, the number of bytes that path occupies, and the bound in force on the
// platform the binary is running on. The bound is read from
// internal/graphclient, the one place it is derived, so the SAME published line
// is correct on all nine targets SPEC/BUILD.md declares — 107 bytes on Linux and
// Windows, 103 on macOS, FreeBSD and OpenBSD — and no call site can come to
// report a limit the check did not apply.
//
// What it replaces is worth stating, because it is the whole of rmp task #412:
// the kernel's own `bind: invalid argument`, which named the path twice, named
// the cause not at all, and gave the reader nothing to act on. This line names a
// length, a limit, and the flag that moves the socket somewhere shorter.
//
// The failure class does not change with the message. It carries
// utils.ErrGraphServer and exit code 1, the same sentinel and the same code the
// unqualified bind failure already carried (SPEC/GRAPH.md § Socket Path Length,
// rules 4 and 7).
func graphSocketTooLong(socket string) error {
	return graphSocketTooLongFor(socket, graphclient.MaxSocketPathLen)
}

// graphSocketTooLongFor is the same line with the limit it reports supplied by
// the caller: M is the platform's bound for `graph client`, and for
// `graph serve` the bound less what its transient bind path adds
// (SPEC/COMMANDS.md § Graph Server Socket Error Lines; SPEC/GRAPH.md § Socket
// Path Length, rule 9). The wording is one, so both refusals print one line.
func graphSocketTooLongFor(socket string, limit int) error {
	return fmt.Errorf("%w: socket path is too long: %s is %d bytes and this platform "+
		"allows at most %d. Use --socket to name a shorter path.",
		utils.ErrGraphServer, socket, len(socket), limit)
}

// refuseOverLongSocket returns that line when socket is over the platform's
// bound, and nil otherwise.
//
// It is what BOTH subcommands call, in the same position and to the same effect:
// `graph serve`, which must create the socket, and `graph client`, which speaks
// to a server and to nothing else. Where the path came from is never asked. A
// derived path over the bound is refused exactly as a supplied one is
// (SPEC/GRAPH.md § Socket Path Length, rules 5 and 6).
//
// The rule is uniform because the condition it reports is not a moment but a
// defect. A roadmap whose derived socket path cannot be bound has a real and
// permanent fault in its layout: the path is what it is, no server can ever be
// started for that roadmap, and nothing the caller does at the moment of the call
// changes it. A surface that read such a path as evidence that no server happens
// to be listening would report a permanent fault as a transient one, and the two
// call for opposite actions.
//
// The web graph data endpoint publishes no `--socket` flag and applies the same
// refusal to the path it derives, so the fault is reported at every surface
// rather than at some of them. An operator who saw one surface fail while
// another worked would have no reason to connect the two, because from where
// they stand the two are answering different questions.
//
// The check runs on the RESOLVED path and before the socket is used — before the
// lock, the probe, the unlink and the bind on the server side, and before the
// probe on the caller's (§ Server Startup, step 1; § Server Resolution, rule 12).
// A check placed after the attempt would be too late to replace anything, and one
// placed after the probe would report an ordinary file sitting at such a path as
// a server that could not be reached, which names the wrong thing entirely.
func refuseOverLongSocket(socket string) error {
	if graphclient.SocketPathTooLong(socket) {
		return graphSocketTooLong(socket)
	}
	return nil
}

// refuseOverLongServeSocket is [refuseOverLongSocket] for `graph serve`, which
// also binds a transient path beside the socket on a platform with POSIX file
// modes, and must refuse a target whose transient path would exceed the bound
// (SPEC/GRAPH.md § Socket Path Length, rule 9). The limit is graphserve's,
// because the transient path is graphserve's to define; it is never above the
// platform's bound, so this refuses everything refuseOverLongSocket refuses,
// with the same line.
func refuseOverLongServeSocket(socket string) error {
	if limit := graphserve.ServeSocketPathLimit(socket); len(socket) > limit {
		return graphSocketTooLongFor(socket, limit)
	}
	return nil
}

// resolveGraphServer probes the socket in force and reports whether a server is
// answering there.
//
// The probe is internal/graphclient's, unchanged and unwrapped: this function
// exists to turn the ONE failing state into the line a command-line surface
// prints for it, and to leave the other three to the caller. `graph client` is
// the only caller now, and it fails on both negatives with the no-server line.
func resolveGraphServer(socket string) (graphclient.State, error) {
	state, probeErr := graphclient.Resolve(context.Background(), socket)
	if state == graphclient.StateUnreachable {
		return state, graphSocketUnreachable(socket, probeErr)
	}
	return state, nil
}

// graphSocketUnreachable is the published line for a socket that answered and
// yielded no server.
//
// It is a FAILURE and never a fall back. A socket that answers may belong to a
// server holding the store's lock for its process lifetime, so a caller that
// opened the store on this observation would wait its whole wait budget and then
// fail — which is the outcome resolution exists to prevent
// (SPEC/GRAPH.md § Server Resolution, rule 2).
func graphSocketUnreachable(socket string, cause error) error {
	return fmt.Errorf("%w: graph server unreachable at %s: %v", utils.ErrGraphServer, socket, cause)
}

// graphNoServerListening is the published line for `graph client` against a
// roadmap nothing is serving.
//
// It covers the socket that does not exist and the socket file a killed server
// left behind alike, because the two are one condition: there is nothing to send
// the statement to, and there is no second place to send it.
func graphNoServerListening(socket string) error {
	return fmt.Errorf("%w: no graph server is listening on %s", utils.ErrGraphServer, socket)
}

// graphConnectionLost is the published line for a connection that died after the
// statement had been sent.
//
// It deliberately does not claim that nothing was written. A commit is durable
// before it is acknowledged, so a connection lost between the two leaves the
// outcome genuinely unknown, and a line that said "nothing was written" would be
// false in exactly the case a caller most needs the truth
// (SPEC/GRAPH.md § Server Resolution, rule 4).
func graphConnectionLost(socket string) error {
	return fmt.Errorf("%w: the connection to the graph server at %s was lost; "+
		"the statement's outcome is unknown", utils.ErrGraphServer, socket)
}

// graphWriteConflict is the published line for a statement that lost a
// serialisation conflict on every attempt of the retry policy.
//
// It is `rmp`'s own text from end to end, and that is the whole point of it. A
// conflict used to arrive on the parse/execution line, so contention and an
// invalid statement printed the same words and the only thing separating them
// was the engine's diagnostic tail — which SPEC/COMMANDS.md deliberately declines
// to specify and a caller therefore cannot lawfully match. The two conditions
// demand opposite courses: run it again, or correct it. Treating contention as a
// bad statement stops work that was right; treating a bad statement as contention
// re-runs a write that may not be idempotent
// (SPEC/GRAPH.md § Concurrency Inside the Server, rule 9).
//
// It DOES claim that nothing was written, unlike graphConnectionLost, and the
// claim is true rather than optimistic: the conflict is detected before anything
// is applied, so the losing transaction committed nothing (rule 5).
//
// The remedy it names is the measured one. Spreading writes across distinct
// nodes REMOVES the failure rather than moving the threshold at which it starts:
// holding the writer count fixed and varying only the number of nodes the
// writers touch, only writers that all shared one node exhausted the retry at
// all (rule 8). SPEC/IMPLEMENTATION.md § Retry Logic is canonical for that
// measurement and its figures, and this comment does not restate them.
// The budget it names is read from the policy rather than written out. It
// renders "2.5s", the figure SPEC/COMMANDS.md publishes, and it is a FIXED value
// in the sense that section requires — nothing about an invocation can move it,
// because backoff.Total() sums constants — so the line is the same characters on
// every path and is comparable in full. Reading it keeps this line and
// internal/web's, which renders the same quantity the same way, from claiming a
// budget the policy does not spend.
func graphWriteConflict() error {
	return fmt.Errorf("%w: graph write conflict: another writer committed first on every attempt "+
		"within the %s retry budget; nothing was written. The statement is valid — run it again, "+
		"and spread concurrent writes across distinct nodes.", utils.ErrGraphEngine, backoff.Total())
}

// graphReadSnapshotRevoked is the published line for a read-only statement whose
// snapshot the server revoked on every attempt of the retry policy, because
// concurrent writes outpaced it (SPEC/COMMANDS.md § Client Error Cases).
//
// It is `rmp`'s own text from end to end, for the conflict line's reason and one
// more: the only diagnostic the engine's server forwards for this condition is
// its generic internal-error message naming a server session, which tells the
// reader nothing to act on. It is not the conflict line, although the server
// reports both conditions under one code, because the conflict line's remedy —
// spread concurrent writes across distinct nodes — is no remedy for a statement
// that wrote nothing (SPEC/GRAPH.md § Concurrency Inside the Server, rules 4
// and 9).
//
// Its claim that nothing was written is true: the statement is read-only, and a
// revoked statement returns no row read after its versions were freed. The
// budget it names is read from the policy, as graphWriteConflict's is, so the two
// lines render one quantity in one expression.
func graphReadSnapshotRevoked() error {
	return fmt.Errorf("%w: graph read snapshot revoked: concurrent writes outpaced the read and its "+
		"snapshot was revoked on every attempt within the %s retry budget; nothing was written. "+
		"The statement is valid — run it again, narrow the read, or run it when writes are quieter.",
		utils.ErrGraphEngine, backoff.Total())
}

// graphBatchedWrite is the published line for a statement that commits in
// batches — `CALL { ... } IN TRANSACTIONS` — and stopped before completing
// (SPEC/COMMANDS.md § Client Error Cases, the two batched-statement rows).
//
// Two lines, selected by one fact: whether the engine's diagnostic states how
// many batches remain committed. committed is that number as internal/graphclient
// read it from the diagnostic, or negative when the diagnostic does not state it;
// the number is never inferred here, so the first line can only ever carry a
// number the engine reported (SPEC/GRAPH.md § Error Handling and Exit Codes,
// rule 13).
//
// Unlike every other engine line it does NOT claim that nothing was written: the
// committed batches outlive the failure by design (rule 9). Its remedy is the
// opposite of the conflict line's — read the graph back before running the
// statement again — because a re-run would apply the committed batches a second
// time. The engine's diagnostic ends the line, because for most causes its only
// content is the server session to look up in the server's diagnostics.
func graphBatchedWrite(committed int64, diagnostic string) error {
	if committed < 0 {
		return fmt.Errorf("%w: graph batched write stopped before completing and was not retried; "+
			"some batches may have been committed before the failure, and their number is unknown. "+
			"Read the graph back before running the statement again: %s", utils.ErrGraphEngine, diagnostic)
	}
	return fmt.Errorf("%w: graph batched write stopped before completing and was not retried; "+
		"%d batch(es) committed before the failure remain committed. Read the graph back before "+
		"running the statement again: %s", utils.ErrGraphEngine, committed, diagnostic)
}

// graphResultCeiling is the published line for a statement whose result exceeded
// the received result ceiling (SPEC/COMMANDS.md § Client Error Cases).
//
// It is `rmp`'s own text from end to end: no engine produced the failure — the
// client stopped receiving the result — so there is no diagnostic to carry. It
// says that nothing was printed, which is true of every statement it is written
// for, and that any change the statement made was committed, because a statement
// that writes is committed whole before its first row is returned. It never says
// that nothing was written (SPEC/GRAPH.md § Received Result Ceiling, rule 7;
// § Error Handling and Exit Codes, rule 14).
//
// The figure is rendered from graphclient.ReceivedResultCeiling, the one
// declaration the client reads, so the line cannot name a ceiling the client
// does not apply.
func graphResultCeiling() error {
	return fmt.Errorf("%w: graph result exceeded the %s received result ceiling; nothing was printed, "+
		"and any change the statement made was committed. Add a LIMIT, or narrow the RETURN to fewer "+
		"or smaller values.", utils.ErrGraphEngine, graphclient.ReceivedResultCeilingFigure())
}

// graphSingleRowTooLarge is the published line for a statement whose answer
// carried a single message — in practice one row of its result — that the
// protocol library refused for its size (SPEC/COMMANDS.md § Client Error Cases).
//
// It is a hybrid line. `rmp` writes the class, that nothing was printed, that
// any change the statement made was committed — a statement that writes is
// committed whole before its first row is returned — and the remedy, and the
// library's own error text ends the line, because only that text states which of
// the two per-message limits was met and by how much. The remedy names no LIMIT:
// one row is at fault, and a LIMIT bounds the number of rows. It is not the
// lost-connection line, because the client closed the connection itself and the
// outcome is known (SPEC/GRAPH.md § Received Result Ceiling, rule 4; § Error
// Handling and Exit Codes, rule 15).
func graphSingleRowTooLarge(diagnostic string) error {
	return fmt.Errorf("%w: graph result has a single row larger than the client accepts in one message; "+
		"nothing was printed, and any change the statement made was committed. Narrow the RETURN to "+
		"fewer or smaller values: %s", utils.ErrGraphEngine, diagnostic)
}

// graphServerSilent is the published line for a server that stayed connected and
// did not answer inside the caller's backstop deadline.
//
// The connection is intact here and the server is alive; it is simply not
// answering, which is what a statement the budget cut mid-write looks like from
// outside, because the engine's undo replay runs past the deadline by a factor
// nothing bounds (SPEC/GRAPH.md § Statement Time Budget). The outcome is unknown
// for the same reason a lost connection's is, and the caller does not fall back
// to the store.
func graphServerSilent(socket string) error {
	return fmt.Errorf("%w: the graph server at %s did not answer within %s; "+
		"the statement's outcome is unknown", utils.ErrGraphServer, socket, backstopLine)
}

// runOnGraphServer sends one statement to the server at socket and returns the
// value to print for it.
//
// It is the whole of `graph client`'s execution, and it stays a function of its
// own rather than being folded into that handler because the output shape, the
// notifications and the classification of every failure are decided here, once,
// for the one path a statement can take.
//
// The result is serialised through serializeValue because the client hands back
// the engine's own value model rather than JSON, and that function is the single
// mapping SPEC/DATA_FORMATS.md § Graph Client Result fixes — the same one the web
// graph data endpoint's values pass through.
func runOnGraphServer(socket, query string) (any, error) {
	result, err := graphclient.Send(context.Background(), socket, query)
	if err != nil {
		return nil, graphServerFailure(socket, err)
	}

	// Notifications are advisory and reach stderr in the shape
	// printGraphNotifications gives the engine's own: one plain-text line each,
	// changing neither the stdout output nor the exit code
	// (SPEC/GRAPH.md § Query Notifications as Diagnostics).
	for _, n := range result.Notifications {
		fmt.Fprintf(os.Stderr, "%s %s: %s\n", n.Severity, n.Code, n.Description)
	}

	// The discriminator is the columns and not the RETURN clause, which is what
	// lets a schema introspection produce the listing while a CREATE INDEX
	// produces {"ok": true} (SPEC/DATA_FORMATS.md § Graph Write Result). A
	// prefixed statement departs from it because it has a plan to carry, and
	// {"ok": true} has nowhere to put one and would report a write that never
	// happened (SPEC/GRAPH.md § Query Plans, rule 8).
	prefixed := result.Plan != nil || result.Profile != nil
	if len(result.Columns) == 0 && !prefixed {
		return graphOKResult{OK: true, Counters: graphjson.CountersOf(result.Counters)}, nil
	}

	columns := result.Columns
	if columns == nil {
		// A prefixed statement with no result column publishes an empty array,
		// never null (SPEC/DATA_FORMATS.md § Graph Query Result).
		columns = []string{}
	}
	out := graphQueryResult{Columns: columns, Rows: make([][]any, 0, len(result.Rows))}
	for _, row := range result.Rows {
		cells := make([]any, len(row))
		for i, v := range row {
			cells[i] = serializeValue(v)
		}
		out.Rows = append(out.Rows, cells)
	}
	// The plan is mapped by internal/graphjson, over the engine's own plan node:
	// the client inverted the protocol encoding back onto that type, so this step
	// is the shared mapping rather than a second one, and the identity
	// SPEC/DATA_FORMATS.md § Graph Client Result requires holds by construction —
	// the web graph data endpoint's plans pass through the same call.
	out.Plan = graphjson.Plan(result.Plan, false)
	out.Profile = graphjson.Plan(result.Profile, true)
	// And the same for the counters, over the same shared mapping. The client
	// inverted the protocol's statistics map onto the engine's own counters, with
	// the property assignments and removals already folded into one figure by the
	// protocol itself — a property of the protocol rather than a choice made here
	// (SPEC/DATA_FORMATS.md § Graph Client Result, rule 6).
	out.Counters = graphjson.CountersOf(result.Counters)
	return out, nil
}

// graphServerFailure words a failure the shared Bolt client classified, in the
// terms a command-line surface publishes.
//
// The two failures that are the STATEMENT's are worded by graphStatementError: a
// statement that failed to parse and a statement the budget cut are the
// statement's own failures wherever they ran, and SPEC/COMMANDS.md publishes one
// line for each. The three that are the CONNECTION's have lines of their own,
// which this file holds.
//
// The exhausted serialisation retry is the fourth line this file holds, and it is
// the one that is neither the connection's nor the statement's: it reports
// contention INSIDE a server, between two clients writing at once
// (SPEC/COMMANDS.md § Client Error Cases). The retry exhausted on revoked
// snapshots is its sibling: the same code and the same policy, a read outpaced
// by concurrent writes rather than a write that lost to another.
func graphServerFailure(socket string, err error) error {
	var sendErr *graphclient.SendError
	if !errors.As(err, &sendErr) {
		// The client returns nothing else, so this is defence rather than a
		// live path; reporting it as a store failure names the class correctly
		// without inventing a line for a case that does not arise.
		return fmt.Errorf("%w: graph store unavailable: %v", utils.ErrGraphStore, err)
	}

	budget := graphStatementBudget()
	switch sendErr.Kind {
	case graphclient.FailureUnreachable:
		return graphSocketUnreachable(socket, sendErr.Cause)
	case graphclient.FailureLost:
		return graphConnectionLost(socket)
	case graphclient.FailureUnanswered:
		return graphServerSilent(socket)
	case graphclient.FailureConflict:
		// Contention, not a bad statement. It is worded here rather than by
		// graphStatementError because it is not the statement's own failure:
		// the statement is valid and the store healthy, and what it met was
		// another client's transaction committing first
		// (SPEC/GRAPH.md § Concurrency Inside the Server, which is canonical for
		// the conflict now that every statement runs inside one server process;
		// SPEC/IMPLEMENTATION.md § Transactional Model and Writer Serialisation
		// for the retry policy it runs under).
		return graphWriteConflict()
	case graphclient.FailureRevoked:
		// A read-only statement outpaced by concurrent writes on every attempt.
		// The client told it from a conflict by the message the server forwards,
		// since the two share one code, and the line is the one of the condition
		// the last attempt met (SPEC/GRAPH.md § Concurrency Inside the Server,
		// rules 4 and 9).
		return graphReadSnapshotRevoked()
	case graphclient.FailureBudget:
		// The published budget line, produced by the one function that owns it.
		// context.DeadlineExceeded is the value that selects it, and it is the
		// truthful one: the server's typed failure reports a statement its own
		// deadline cut.
		return graphStatementError(budget, "graph query failed", context.DeadlineExceeded)
	case graphclient.FailureBatched:
		// A batched statement that stopped, selected by the failure code the
		// engine's server gives it and by nothing else. The server gives that
		// code ahead of the budget, conflict and field-length codes, so a batch
		// that meets any of those conditions arrives here, and the three lines
		// that say nothing
		// was written are never written for it (SPEC/GRAPH.md § Error Handling
		// and Exit Codes, rule 13).
		return graphBatchedWrite(sendErr.Committed, sendErr.Diagnostic)
	case graphclient.FailureResultCeiling:
		// The result exceeded the received result ceiling. The client stopped
		// receiving it and returned nothing of it, so nothing reaches stdout —
		// not a row and not a notification — and the statement was not retried
		// (SPEC/GRAPH.md § Received Result Ceiling, rule 6). The sentinel is the
		// engine's because what the caller must act on is the statement
		// (§ Error Handling and Exit Codes, rule 14).
		return graphResultCeiling()
	case graphclient.FailureMessageTooLarge:
		// A message of the answer — one row, in practice — that the protocol
		// library refused for its size. The client closed the connection itself
		// and returned nothing of the result, so this is neither the
		// lost-connection line, whose outcome is unknown, nor the ceiling's,
		// whose figure the result did not reach. The sentinel is the engine's,
		// for the ceiling's reason (SPEC/GRAPH.md § Error Handling and Exit
		// Codes, rule 15).
		return graphSingleRowTooLarge(sendErr.Diagnostic)
	case graphclient.FailureFieldTooLong:
		// The published field-length line, selected by the failure code the
		// engine's server gives the refusal, as the conflict and the budget lines
		// are selected by theirs (SPEC/GRAPH.md § Field Length Limits, rules 3
		// and 13).
		return graphFieldTooLong(sendErr.Diagnostic)
	default:
		// A statement the engine refused and a value the mapping could not
		// represent land on the SAME published line, and deliberately: both are
		// failures of the statement, both carry utils.ErrGraphEngine and exit code 1,
		// and the diagnostic is what tells them apart. The mapping's own
		// diagnostic names its class in its own words
		// (internal/graphclient.errUnrepresentable), so a second prefix here would
		// say twice what the line already says once.
		return fmt.Errorf("%w: graph query failed: %s", utils.ErrGraphEngine, sendErr.Diagnostic)
	}
}

// graphStatementBudget reads the statement time budget the served path reports.
//
// It is the SAME declaration the server enforces (internal/graphserve builds its
// options from it) and the same one the web graph data endpoint applies, so a
// test that moves the budget moves the message on every surface together and the
// three can never report different figures for one quantity.
func graphStatementBudget() time.Duration { return graphlock.StatementBudget }
