// Regression fence for SPEC/HELP.md § Graph family help specifics, item 14:
// the single row larger than the client accepts in one message is named in the
// exit-code-1 entry of `rmp graph client --help`, with the published line's
// remedy and no LIMIT, never as a lost connection, and with no figure for either
// per-message limit.
package commands

import (
	"strconv"
	"strings"
	"testing"

	"github.com/FlavioCFOliveira/GoGraph/bolt/proto"
)

// singleRowClauseFragments are the words item 14 fixes: the cause, that nothing
// was printed, that any change the statement made was committed, and the remedy
// in the published error line's terms.
var singleRowClauseFragments = []string{
	"single row",
	"larger than the client accepts in one message",
	"nothing was printed",
	"any change the statement made was committed",
	"narrow the RETURN to fewer or smaller values",
}

// singleRowSentences returns every sentence of the exit-1 entry that names the
// single row, each ending at its full stop.
func singleRowSentences(entry string) []string {
	var out []string
	for _, sentence := range strings.SplitAfter(entry, ". ") {
		if strings.Contains(sentence, "larger than the client accepts in one message") {
			out = append(out, sentence)
		}
	}
	return out
}

// TestGraphClientHelp_ExitCode1NamesTheSingleRowTooLarge is the content half:
// the exit-1 entry names the cause in a condition and in a remedy, each stating
// that nothing was printed and that any change was committed, and the remedy
// narrows the RETURN.
func TestGraphClientHelp_ExitCode1NamesTheSingleRowTooLarge(t *testing.T) {
	entry := exitCodeEntry(graphClientHelpText(t), "1")
	if entry == "" {
		t.Fatal("no entry for exit code 1 was found in the 'Exit codes:' block")
	}
	sentences := singleRowSentences(entry)
	if len(sentences) != 2 {
		t.Fatalf("the exit-1 entry names the single row in %d sentence(s), want 2 (the condition and "+
			"the remedy):\n%s", len(sentences), entry)
	}
	joined := strings.Join(sentences, " ")
	for _, fragment := range singleRowClauseFragments {
		if !strings.Contains(joined, fragment) {
			t.Errorf("the single-row sentences of the exit-1 entry do not carry %q (SPEC/HELP.md item 14):\n%s",
				fragment, joined)
		}
	}
}

// TestGraphClientHelp_TheSingleRowRemedyOffersNoLimitAndNoFigure is the
// prohibition half: the sentences naming the single row offer no LIMIT, say
// neither that nothing was written nor that the connection was lost or the
// outcome unknown, and the help writes no figure for either per-message limit.
func TestGraphClientHelp_TheSingleRowRemedyOffersNoLimitAndNoFigure(t *testing.T) {
	help := graphClientHelpText(t)
	joined := strings.Join(singleRowSentences(exitCodeEntry(help, "1")), " ")
	if joined == "" {
		t.Fatal("no sentence of the exit-1 entry names the single row, so this gate reads nothing")
	}
	for _, forbidden := range []string{"LIMIT", "lost", "unknown"} {
		if strings.Contains(joined, forbidden) {
			t.Errorf("a single-row sentence carries %q (SPEC/HELP.md item 14):\n%s", forbidden, joined)
		}
	}
	if conflictNothingWritten.MatchString(joined) {
		t.Errorf("a single-row sentence says that nothing was written:\n%s", joined)
	}
	limit := proto.DefaultMaxMessageBytes
	for _, figure := range []string{
		strconv.Itoa(limit), strconv.Itoa(limit >> 20), "16 MiB", "16MiB",
		strconv.Itoa(8 * limit), "128 MiB", "128MiB",
	} {
		if strings.Contains(joined, figure) {
			t.Errorf("a single-row sentence writes the figure %q (SPEC/HELP.md item 14, item 10's prohibition)", figure)
		}
	}
	for _, figure := range []string{strconv.Itoa(limit), "16 MiB", "128 MiB"} {
		if strings.Contains(help, figure) {
			t.Errorf("the graph client help writes a per-message limit's figure %q (SPEC/HELP.md item 14)", figure)
		}
	}
}
