package commands

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/FlavioCFOliveira/Groadmap/internal/utils"
)

// The tests in this file drive the acceptance criteria of SPEC/COMMANDS.md
// § Existing Roadmap Name Resolution through the command dispatcher: a roadmap
// directory made outside the CLI under a name the creation rule refuses is
// listed, selected, and removed by its exact name, letter case significant, and
// is never renamed.

// plantRoadmapAs creates a complete roadmap through `roadmap create` under a
// creation-valid name and renames its home directory to name, which is how a
// directory made by hand, or copied from another machine, appears to rmp. It
// returns the data directory.
func plantRoadmapAs(t *testing.T, name string) string {
	t.Helper()
	const source = "planted-roadmap-source"
	if _, err := dispatchInvocation(t, "roadmap", "create", source); err != nil {
		t.Fatalf("roadmap create %s: %v", source, err)
	}
	dataDir, err := utils.GetDataDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(dataDir, source), filepath.Join(dataDir, name)); err != nil {
		t.Fatalf("renaming the roadmap home to %q: %v", name, err)
	}
	return dataDir
}

// dataDirNames returns the names the data directory holds, in listing order.
func dataDirNames(t *testing.T, dataDir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name()
	}
	return names
}

// listedNames runs `roadmap list` and returns the names it lists.
func listedNames(t *testing.T) []string {
	t.Helper()
	out, err := dispatchInvocation(t, "roadmap", "list")
	if err != nil {
		t.Fatalf("roadmap list: %v", err)
	}
	var listed []struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal([]byte(out), &listed); err != nil {
		t.Fatalf("roadmap list wrote %q: %v", out, err)
	}
	names := make([]string, len(listed))
	for i := range listed {
		names[i] = listed[i].Name
	}
	return names
}

// TestExistingRoadmapName_CreationRefusedNameIsServed covers criteria 1, 2, 3
// and 9: kgA634 is listed and selected, `roadmap create kgA634` is refused by the
// creation rule, kga634 is not found, and `roadmap remove` removes kgA634 by its
// exact name only.
func TestExistingRoadmapName_CreationRefusedNameIsServed(t *testing.T) {
	t.Setenv("HOME", shortHome(t))
	dataDir := plantRoadmapAs(t, "kgA634")
	before := dataDirNames(t, dataDir)

	// Criterion 1.
	if got := listedNames(t); !slices.Equal(got, []string{"kgA634"}) {
		t.Errorf("roadmap list = %q, want [kgA634]", got)
	}
	for _, inv := range []struct {
		family string
		args   []string
	}{
		{"task", []string{"list", "-r", "kgA634"}},
		{"sprint", []string{"list", "-r", "kgA634"}},
		{"stats", []string{"-r", "kgA634"}},
	} {
		out, err := dispatchInvocation(t, inv.family, inv.args...)
		if err != nil {
			t.Errorf("%s %q: %v, want success", inv.family, inv.args, err)
			continue
		}
		if !json.Valid([]byte(out)) {
			t.Errorf("%s %q: stdout is not JSON: %.120q", inv.family, inv.args, out)
		}
	}

	// Criterion 2.
	out, err := dispatchInvocation(t, "roadmap", "create", "kgA634")
	assertPublishedRefusal(t, "roadmap create kgA634", err, utils.ErrValidation, 6,
		"Roadmap name must only contain lowercase letters, numbers, underscores, and hyphens")
	if out != "" {
		t.Errorf("roadmap create kgA634 wrote %q to stdout", out)
	}

	// Criterion 3.
	out, err = dispatchInvocation(t, "task", "list", "-r", "kga634")
	assertPublishedRefusal(t, "task list -r kga634", err, utils.ErrNotFound, 4, `resource not found: roadmap "kga634"`)
	if out != "" {
		t.Errorf("task list -r kga634 wrote %q to stdout", out)
	}

	// Nothing was renamed or created by any of the above.
	if after := dataDirNames(t, dataDir); !slices.Equal(after, before) {
		t.Fatalf("the data directory changed from %q to %q", before, after)
	}

	// Criterion 9.
	_, err = dispatchInvocation(t, "roadmap", "remove", "kga634")
	assertPublishedRefusal(t, "roadmap remove kga634", err, utils.ErrNotFound, 4, `resource not found: roadmap "kga634" not found`)
	if after := dataDirNames(t, dataDir); !slices.Equal(after, before) {
		t.Fatalf("roadmap remove kga634 changed the data directory to %q", after)
	}
	if _, err := dispatchInvocation(t, "roadmap", "remove", "kgA634"); err != nil {
		t.Fatalf("roadmap remove kgA634: %v", err)
	}
	if after := dataDirNames(t, dataDir); len(after) != 0 {
		t.Errorf("roadmap remove kgA634 left %q", after)
	}
}

// TestExistingRoadmapName_RefusedFormsWithAnEntry covers criterion 4 for every
// refused form the filesystem can hold as a roadmap directory: each is refused
// with exit 6 even though an entry of that name holds a project.db.
func TestExistingRoadmapName_RefusedFormsWithAnEntry(t *testing.T) {
	t.Setenv("HOME", shortHome(t))
	planted := []string{".archive", "q4\x07plan", "q4\x7fplan", "q4\xffplan"}
	var dataDir string
	for _, name := range planted {
		dataDir = plantRoadmapAs(t, name)
	}
	before := dataDirNames(t, dataDir)

	for _, name := range append([]string{"a/b", `a\b`, ".", ".."}, planted...) {
		out, err := dispatchInvocation(t, "task", "list", "-r", name)
		assertPublishedRefusal(t, "task list -r "+name, err, utils.ErrValidation, 6, utils.RoadmapNameRefusedFormMessage)
		if out != "" {
			t.Errorf("task list -r %q wrote %q to stdout", name, out)
		}
		_, err = dispatchInvocation(t, "roadmap", "remove", name)
		assertPublishedRefusal(t, "roadmap remove "+name, err, utils.ErrValidation, 6, utils.RoadmapNameRefusedFormMessage)
	}
	// Criterion 6: none of them is listed.
	if got := listedNames(t); len(got) != 0 {
		t.Errorf("roadmap list = %q, want none of the refused forms", got)
	}
	if after := dataDirNames(t, dataDir); !slices.Equal(after, before) {
		t.Errorf("the data directory changed from %q to %q", before, after)
	}

	// The empty name reaches the open rule through `roadmap remove`.
	_, err := dispatchInvocation(t, "roadmap", "remove", "")
	assertPublishedRefusal(t, `roadmap remove ""`, err, utils.ErrValidation, 6, "Roadmap name is required")
}

// TestExistingRoadmapName_NotARoadmapAndOtherNames covers criteria 5, 7 and 8.
func TestExistingRoadmapName_NotARoadmapAndOtherNames(t *testing.T) {
	t.Setenv("HOME", shortHome(t))
	plantRoadmapAs(t, "Q4 Planning")
	dataDir := plantRoadmapAs(t, "con")
	if err := os.Mkdir(filepath.Join(dataDir, "drafts"), 0o700); err != nil {
		t.Fatal(err)
	}

	// Criteria 5 and 7: drafts is not listed; Q4 Planning and con are.
	if got := listedNames(t); !slices.Equal(got, []string{"Q4 Planning", "con"}) {
		t.Errorf("roadmap list = %q, want [Q4 Planning con]", got)
	}
	_, err := dispatchInvocation(t, "task", "list", "-r", "drafts")
	assertPublishedRefusal(t, "task list -r drafts", err, utils.ErrNotFound, 4, `resource not found: roadmap "drafts"`)

	// Criteria 7 and 8.
	for _, name := range []string{"Q4 Planning", "con"} {
		if _, err := dispatchInvocation(t, "task", "list", "-r", name); err != nil {
			t.Errorf("task list -r %q: %v, want success", name, err)
		}
	}
	_, err = dispatchInvocation(t, "task", "list", "-r", "nul")
	assertPublishedRefusal(t, "task list -r nul", err, utils.ErrNotFound, 4, `resource not found: roadmap "nul"`)
}

// TestExistingRoadmapName_SymlinkedHomeIsRefused pins outcome 3: an entry of
// exactly the selected name that is a symbolic link is refused as
// SPEC/ARCHITECTURE.md § Directory Structure, location rule 10, requires
// (exit 1), and not as not found, whether or not its target holds a roadmap.
func TestExistingRoadmapName_SymlinkedHomeIsRefused(t *testing.T) {
	home := shortHome(t)
	t.Setenv("HOME", home)
	dataDir := plantRoadmapAs(t, "payments")
	if err := os.Symlink(filepath.Join(dataDir, "payments"), filepath.Join(dataDir, "Payments-Link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(home, "nowhere"), filepath.Join(dataDir, "dangling")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Payments-Link", "dangling"} {
		_, err := dispatchInvocation(t, "task", "list", "-r", name)
		if !errors.Is(err, utils.ErrDatabase) || exitCodeFor(err) != 1 {
			t.Errorf("task list -r %s = %v (exit %d), want the symbolic-link refusal (exit 1)", name, err, exitCodeFor(err))
			continue
		}
		if !strings.Contains(err.Error(), "is a symbolic link; refusing to use it as a roadmap directory") {
			t.Errorf("task list -r %s printed %q, want the symbolic-link line", name, err.Error())
		}
	}
}
