// Regression fence for the batched statement — `CALL { ... } IN TRANSACTIONS` —
// that stops before completing (SPEC/GRAPH.md § Error Handling and Exit Codes,
// rule 13; SPEC/COMMANDS.md § Client Error Cases, the two batched-statement
// rows; SPEC/HELP.md § Graph family help specifics, item 11).
//
// The defect this closes. Such a statement commits batch by batch, so when one
// batch fails the batches before it remain committed. Before these lines
// existed the failure reached the caller as the parse-or-execution line, whose
// engine tail for most causes names nothing but a server session: a caller
// learned that the statement failed, and not that the graph was no longer as the
// statement had found it — the one failure for which that is so.
package commands

import (
	"errors"
	"strings"
	"testing"

	"github.com/FlavioCFOliveira/Groadmap/internal/graphclient"
	"github.com/FlavioCFOliveira/Groadmap/internal/utils"
)

// The two published lines, character for character, with the placeholders
// SPEC/COMMANDS.md § Client Error Cases writes as N and <engine diagnostic>
// substituted by the values the cases below supply.
const (
	batchedCountHead = "Error: graph engine error: graph batched write stopped before completing and was " +
		"not retried; "
	batchedCountTail = " batch(es) committed before the failure remain committed. Read the graph back " +
		"before running the statement again: "
	batchedUnknownHead = "Error: graph engine error: graph batched write stopped before completing and was " +
		"not retried; some batches may have been committed before the failure, and their number is " +
		"unknown. Read the graph back before running the statement again: "
)

// TestGraphBatchedWrite_MatchesThePublishedLines pins both lines against
// SPEC/COMMANDS.md, the selection between them, and that neither is any of the
// lines that say nothing was written.
func TestGraphBatchedWrite_MatchesThePublishedLines(t *testing.T) {
	const socket = "/home/user/.roadmaps/backend-platform/graph.sock"
	const conflictDiagnostic = "cypher: CALL { … } IN TRANSACTIONS failed in batch 3, which was rolled " +
		"back; 2 earlier batch(es) remain committed: mvcc: serialization conflict in node properties"
	// internalCauseDiagnostic is what the engine's server forwards for a cause
	// internal to the engine: its description, then the generic text naming a
	// session in place of the cause. withoutDescriptionDiagnostic carries no
	// description in the form the client reads — an engine that reworded or
	// withheld it — and is the case the unknown-count line exists for.
	const internalCauseDiagnostic = "cypher: CALL { … } IN TRANSACTIONS failed in batch 4, which was rolled " +
		"back; 3 earlier batch(es) remain committed: An internal error occurred. See server logs for " +
		"details (session: 199408bb9a751a67)."
	const withoutDescriptionDiagnostic = "An internal error occurred. See server logs for details (session: 199408bb9a751a67)."

	cases := []struct {
		name       string
		committed  int64
		diagnostic string
		want       string
	}{
		{"the engine states the count", 2, conflictDiagnostic, batchedCountHead + "2" + batchedCountTail + conflictDiagnostic},
		{"the engine states that none committed", 0, conflictDiagnostic, batchedCountHead + "0" + batchedCountTail + conflictDiagnostic},
		{"an internal cause after the count", 3, internalCauseDiagnostic, batchedCountHead + "3" + batchedCountTail + internalCauseDiagnostic},
		{"the diagnostic does not state the count", -1, withoutDescriptionDiagnostic, batchedUnknownHead + withoutDescriptionDiagnostic},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := graphServerFailure(socket, &graphclient.SendError{
				Kind: graphclient.FailureBatched, Socket: socket,
				Code: "Neo.DatabaseError.Statement.ExecutionFailed", Diagnostic: c.diagnostic,
				Committed: c.committed,
			})
			if got := errorLine(err); got != c.want {
				t.Errorf("the batched-statement line does not match SPEC/COMMANDS.md § Client Error "+
					"Cases character for character:\n got %q\nwant %q", got, c.want)
			}
			if !errors.Is(err, utils.ErrGraphEngine) {
				t.Errorf("error = %v, want it to wrap utils.ErrGraphEngine (exit code 1): the condition "+
					"introduces no new sentinel and no new exit code (SPEC/GRAPH.md § Error Handling "+
					"and Exit Codes, rule 13)", err)
			}
			for _, foreign := range []string{"nothing was written", "graph query failed: ", "graph write conflict"} {
				if strings.Contains(err.Error(), foreign) {
					t.Errorf("the batched-statement line carries %q, which belongs to a line this "+
						"condition never meets: its committed batches remain committed. Got %q",
						foreign, err.Error())
				}
			}
		})
	}
}

// batchedClauseFragments are the words item 11 fixes for the exit-code-1 entry:
// the cause — committed in batches, stopped before completing, earlier batches
// remain committed — and the remedy in the published lines' own terms, together
// with the statement that rmp does not retry it.
var batchedClauseFragments = []string{
	"committed in batches",
	"stopped before completing",
	"the batches committed before the failure remain committed",
	"was not retried",
	"read the graph back before running the statement again",
}

// TestGraphClientHelp_ExitCode1NamesTheBatchedStatement is item 11's fence,
// scoped to the exit-code-1 entry for the reason graph_conflict_help_test.go
// gives: the block is where a caller learns why the command exited 1.
//
// It also pins what item 11 forbids. The sentences that carry the batched cause
// must not claim that nothing was written — the committed batches remain — and
// must not state a number of batches, which belongs to the error line.
func TestGraphClientHelp_ExitCode1NamesTheBatchedStatement(t *testing.T) {
	graphCmd := AppRegistry().FindCommand("graph")
	if graphCmd == nil {
		t.Fatal("the graph command is missing from the registry")
	}
	help := captureStdout(t, func() {
		_ = graphCmd.DispatchFamily([]string{"client", "--help"})
	})

	entry := exitCodeEntry(help, "1")
	if entry == "" {
		t.Fatalf("no entry for exit code 1 was found in the 'Exit codes:' block:\n%s", help)
	}
	for _, fragment := range batchedClauseFragments {
		if !strings.Contains(entry, fragment) {
			t.Errorf("the exit-code-1 entry does not carry %q.\nSPEC/HELP.md § Graph family help "+
				"specifics item 11 requires the entry to name the batched statement that stopped, to "+
				"state that the batches committed before the failure remain committed, that rmp does "+
				"not retry it, and to give the remedy in the published lines' terms.\nentry: %s",
				fragment, entry)
		}
	}

	for _, sentence := range strings.SplitAfter(entry, ".") {
		if !strings.Contains(sentence, "in batches") {
			continue
		}
		if conflictNothingWritten.MatchString(sentence) {
			t.Errorf("a sentence naming the batched statement claims that nothing was written, which "+
				"item 11 forbids: the committed batches remain. Sentence: %q", sentence)
		}
		for _, digit := range "0123456789" {
			if strings.ContainsRune(sentence, digit) {
				t.Errorf("a sentence naming the batched statement states a number, which item 11 "+
					"forbids: the number belongs to the error line. Sentence: %q", sentence)
				break
			}
		}
	}
}
