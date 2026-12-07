// Regression fence for SPEC/HELP.md § Graph family help specifics, item 13:
// the received result ceiling is named in the exit-code-1 entry of
// `rmp graph client --help`, with the published line's remedy, and the help
// writes no figure for the ceiling.
//
// It reuses the parser of graph_conflict_help_test.go, scoped to the exit-1
// entry for the reason that file gives: the prose above the block does not
// discharge an obligation the block carries.
package commands

import (
	"strings"
	"testing"

	"github.com/FlavioCFOliveira/Groadmap/internal/graphclient"
)

// ceilingClauseFragments are the words item 13 fixes: the cause, that nothing
// was printed, that any change the statement made was committed, and the remedy
// in the published error line's terms.
var ceilingClauseFragments = []string{
	"exceeded the received result ceiling",
	"nothing was printed",
	"any change the statement made was committed",
	"add a LIMIT, or narrow the RETURN to fewer or smaller values",
}

// graphClientHelpText renders `rmp graph client --help`.
func graphClientHelpText(t *testing.T) string {
	t.Helper()
	graphCmd := AppRegistry().FindCommand("graph")
	if graphCmd == nil {
		t.Fatal("the graph command is missing from the registry")
	}
	return captureStdout(t, func() {
		_ = graphCmd.DispatchFamily([]string{"client", "--help"})
	})
}

// TestGraphClientHelp_ExitCode1NamesTheReceivedResultCeiling is the content
// half: the exit-1 entry names the cause, what it left behind, and its remedy.
func TestGraphClientHelp_ExitCode1NamesTheReceivedResultCeiling(t *testing.T) {
	help := graphClientHelpText(t)

	entry := exitCodeEntry(help, "1")
	if entry == "" {
		t.Fatalf("no entry for exit code 1 was found in the 'Exit codes:' block:\n%s", help)
	}
	for _, foreign := range []string{condNoRoadmap, condRoadmapNotFound} {
		if strings.Contains(entry, foreign) {
			t.Fatalf("the parsed exit-1 entry reaches into another code's entry (%q):\n%s", foreign, entry)
		}
	}
	for _, fragment := range ceilingClauseFragments {
		if !strings.Contains(entry, fragment) {
			t.Errorf("the exit-code-1 entry does not carry %q. SPEC/HELP.md § Graph family help "+
				"specifics item 13 requires it to name the received result ceiling, to state that "+
				"nothing was printed and that any change the statement made was committed, and to "+
				"give the remedy in the published error line's terms.\nentry: %s", fragment, entry)
		}
	}
}

// TestGraphClientHelp_TheCeilingRemedyClaimsNothingUnwrittenAndWritesNoFigure is
// the prohibition half: the remedy literal that names the ceiling does not say
// that nothing was written, and no part of the help writes the ceiling's figure.
func TestGraphClientHelp_TheCeilingRemedyClaimsNothingUnwrittenAndWritesNoFigure(t *testing.T) {
	var b strings.Builder
	for _, lit := range stringLiteralsOfFunc(t, "graph_client.go", "printGraphClientHelp") {
		if strings.Contains(lit, "received result ceiling") || strings.Contains(lit, "nothing was printed") ||
			strings.Contains(lit, "narrow the RETURN") {
			b.WriteString(lit)
		}
	}
	remedy := b.String()
	if !strings.Contains(remedy, "received result ceiling") || !strings.Contains(remedy, "narrow the RETURN") {
		t.Fatalf("no literal of printGraphClientHelp carries the ceiling remedy, so this gate is not "+
			"reading the text it was written to read: %q", remedy)
	}
	if conflictNothingWritten.MatchString(remedy) {
		t.Errorf("the ceiling remedy says that nothing was written. SPEC/HELP.md item 13 forbids it: "+
			"a writing statement has committed before its first row is returned.\nremedy: %s", remedy)
	}

	help := graphClientHelpText(t)
	for _, figure := range []string{graphclient.ReceivedResultCeilingFigure(), "268435456", "268,435,456", "256 MiB"} {
		if strings.Contains(help, figure) {
			t.Errorf("the graph client help writes the ceiling's figure %q. SPEC/HELP.md item 13 "+
				"applies item 10's prohibition to it: the published line renders it from "+
				"graphclient.ReceivedResultCeiling, and a figure in the help is a second expression "+
				"of it", figure)
		}
	}
}
