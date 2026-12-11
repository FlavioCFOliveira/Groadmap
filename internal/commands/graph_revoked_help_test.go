// Regression fence for SPEC/HELP.md § Graph family help specifics, item 12:
// the retry exhausted on revoked snapshots is named in the exit-code-1 entry of
// `rmp graph client --help`, with a remedy of its own and not the conflict's.
//
// It reuses the parser of graph_conflict_help_test.go, scoped to the exit-1
// entry for the reason that file gives: the prose above the block does not
// discharge an obligation the block carries.
package commands

import (
	"strings"
	"testing"

	"github.com/FlavioCFOliveira/Groadmap/internal/backoff"
)

// revokedClauseFragments are the words item 12 fixes: the cause — every attempt
// of the retry policy met a revoked snapshot — and the remedy in the published
// error line's terms, all three of its parts.
var revokedClauseFragments = []string{
	"every attempt of the retry policy met a snapshot the server revoked",
	"run the statement again",
	"narrow the read",
	"run it when writes are quieter",
}

// TestGraphClientHelp_ExitCode1NamesTheRetryExhaustedOnRevokedSnapshots is the
// content half: the exit-1 entry names the cause and its remedy and states that
// nothing was written.
func TestGraphClientHelp_ExitCode1NamesTheRetryExhaustedOnRevokedSnapshots(t *testing.T) {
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
	for _, foreign := range []string{condNoRoadmap, condRoadmapNotFound} {
		if strings.Contains(entry, foreign) {
			t.Fatalf("the parsed exit-1 entry reaches into another code's entry (%q):\n%s", foreign, entry)
		}
	}
	for _, fragment := range revokedClauseFragments {
		if !strings.Contains(entry, fragment) {
			t.Errorf("the exit-code-1 entry does not carry %q. SPEC/HELP.md § Graph family help "+
				"specifics item 12 requires it to name the retry exhausted on revoked snapshots and "+
				"to give its remedy in the published error line's terms.\nentry: %s", fragment, entry)
		}
	}
	if !conflictNothingWritten.MatchString(entry) {
		t.Errorf("the exit-code-1 entry does not state that nothing was written.\nentry: %s", entry)
	}
}

// TestGraphClientHelp_TheRevokedRemedyIsNotContentionAndWritesNoFigure is the
// prohibition half: the remedy literal that names the revoked snapshot does not
// present it as contention between writers, does not hand it the conflict's
// remedy, and does not write the retry budget's figure.
func TestGraphClientHelp_TheRevokedRemedyIsNotContentionAndWritesNoFigure(t *testing.T) {
	figure := backoff.Total().String()

	var b strings.Builder
	for _, lit := range stringLiteralsOfFunc(t, "graph_client.go", "printGraphClientHelp") {
		if strings.Contains(lit, "snapshot the server revoked") || strings.Contains(lit, "read, or run it when writes") {
			b.WriteString(lit)
		}
	}
	remedy := b.String()
	if remedy == "" {
		t.Fatal("no literal of printGraphClientHelp carries the revoked-snapshot remedy, so this gate " +
			"is not reading the text it was written to read")
	}
	for _, forbidden := range []string{"contention", "conflict", "spread concurrent writes", figure} {
		if strings.Contains(remedy, forbidden) {
			t.Errorf("the revoked-snapshot remedy carries %q. SPEC/HELP.md item 12 forbids presenting "+
				"the condition as contention between writers, and item 10's prohibition of the retry "+
				"budget's figure holds unchanged.\nremedy: %s", forbidden, remedy)
		}
	}
}
