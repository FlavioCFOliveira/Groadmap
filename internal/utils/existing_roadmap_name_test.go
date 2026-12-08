package utils

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The tests in this file pin the open rule, SPEC/COMMANDS.md § Existing Roadmap
// Name Resolution: the refused forms (condition 1), and the byte-for-byte match
// against the listing of ~/.roadmaps/ (condition 2) that RoadmapExists applies.

// openRuleFixture points the home directory at a fresh temporary directory,
// creates the data directory, and returns its path.
func openRuleFixture(t *testing.T) string {
	t.Helper()
	t.Setenv(homeVariable(), t.TempDir())
	if err := EnsureDataDir(); err != nil {
		t.Fatal(err)
	}
	dataDir, err := GetDataDir()
	if err != nil {
		t.Fatal(err)
	}
	return dataDir
}

// plantRoadmap creates ~/.roadmaps/<name>/project.db outside the CLI, as a
// directory made by hand or copied from another machine would be.
func plantRoadmap(t *testing.T, dataDir, name string) {
	t.Helper()
	if err := os.Mkdir(filepath.Join(dataDir, name), 0o700); err != nil {
		t.Fatalf("mkdir %q: %v", name, err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, name, DBFileName), []byte("db"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// refusedRoadmapForms is every refused form of condition 1 other than the empty
// name, each labelled for the subtest name.
var refusedRoadmapForms = []struct{ label, name string }{
	{"slash", "a/b"},
	{"backslash", `a\b`},
	{"nul", "a\x00b"},
	{"dot", "."},
	{"dotdot", ".."},
	{"leading dot", ".archive"},
	{"traversal", "../etc"},
	{"bell U+0007", "q4\x07plan"},
	{"tab U+0009", "q4\tplan"},
	{"newline U+000A", "q4\nplan"},
	{"unit separator U+001F", "q4\x1fplan"},
	{"delete U+007F", "q4\x7fplan"},
	{"invalid UTF-8 0xFF", "q4\xffplan"},
	{"truncated UTF-8", "caf\xc3"},
	{"long refused form", strings.Repeat("x", 60) + "/" + strings.Repeat("y", 60)},
}

func TestValidateExistingRoadmapName_Empty(t *testing.T) {
	err := ValidateExistingRoadmapName("")
	if err == nil {
		t.Fatal("the empty name was accepted")
	}
	if err.Error() != "Roadmap name is required" {
		t.Errorf("message = %q, want the empty-name line", err.Error())
	}
	if !errors.Is(err, ErrValidation) || !errors.Is(err, ErrRoadmapNameEmpty) {
		t.Errorf("the empty name must carry ErrValidation and ErrRoadmapNameEmpty; got %v", err)
	}
}

func TestValidateExistingRoadmapName_RefusedForms(t *testing.T) {
	for _, tc := range refusedRoadmapForms {
		t.Run(tc.label, func(t *testing.T) {
			err := ValidateExistingRoadmapName(tc.name)
			if err == nil {
				t.Fatalf("%q was accepted", tc.name)
			}
			if err.Error() != RoadmapNameRefusedFormMessage {
				t.Errorf("message = %q, want %q", err.Error(), RoadmapNameRefusedFormMessage)
			}
			if !errors.Is(err, ErrValidation) || !errors.Is(err, ErrRoadmapNameRefusedForm) {
				t.Errorf("a refused form must carry ErrValidation and ErrRoadmapNameRefusedForm; got %v", err)
			}
		})
	}
}

// TestValidateExistingRoadmapName_AcceptsWhatCreationRefuses pins "No other rule
// applies on this path": no character set, no length limit, no leading-hyphen
// rule, and no reserved name.
func TestValidateExistingRoadmapName_AcceptsWhatCreationRefuses(t *testing.T) {
	for _, name := range []string{
		"kgA634", "Q4 Planning", "notes%2026", "con", "nul", "help", "LPT1", "-r", "roadmap?#",
		"Planeamento ação", "a.b", "trailing.", strings.Repeat("m", 120),
	} {
		if err := ValidateExistingRoadmapName(name); err != nil {
			t.Errorf("ValidateExistingRoadmapName(%q) = %v, want nil", name, err)
		}
	}
	// The creation rule is unchanged: each of these is still refused there.
	for _, name := range []string{"kgA634", "Q4 Planning", "notes%2026", "con", "help", "-r", strings.Repeat("m", 51)} {
		if err := ValidateRoadmapName(name); err == nil {
			t.Errorf("the creation rule accepted %q", name)
		}
	}
}

func TestRoadmapExists_ExactListingMatch(t *testing.T) {
	dataDir := openRuleFixture(t)
	for _, name := range []string{"kgA634", "Q4 Planning", "notes%2026", "con", strings.Repeat("r", 70)} {
		plantRoadmap(t, dataDir, name)
	}

	for _, name := range []string{"kgA634", "Q4 Planning", "notes%2026", "con", strings.Repeat("r", 70)} {
		exists, err := RoadmapExists(name)
		if err != nil || !exists {
			t.Errorf("RoadmapExists(%q) = %t, %v; want true, nil", name, exists, err)
		}
	}

	// Letter case is significant, and a name is never looked up: on a
	// filesystem that folds case a lookup of these would find kgA634, so the
	// decision must come from the listing.
	for _, name := range []string{"kga634", "KGA634", "q4 planning", "notes 26", "nul"} {
		exists, err := RoadmapExists(name)
		if err != nil || exists {
			t.Errorf("RoadmapExists(%q) = %t, %v; want false, nil", name, exists, err)
		}
	}
}

func TestRoadmapExists_NotARoadmap(t *testing.T) {
	dataDir := openRuleFixture(t)
	// A directory without project.db.
	if err := os.Mkdir(filepath.Join(dataDir, "drafts"), 0o700); err != nil {
		t.Fatal(err)
	}
	// A directory whose project.db is itself a directory.
	if err := os.MkdirAll(filepath.Join(dataDir, "scratch", DBFileName), 0o700); err != nil {
		t.Fatal(err)
	}
	// A regular file in place of a roadmap home.
	if err := os.WriteFile(filepath.Join(dataDir, "ledger"), []byte("not a roadmap"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"drafts", "scratch", "ledger", "absent-roadmap"} {
		exists, err := RoadmapExists(name)
		if err != nil || exists {
			t.Errorf("RoadmapExists(%q) = %t, %v; want false, nil", name, exists, err)
		}
	}
}

// TestRoadmapExists_RefusedFormsBeforeAnyPath plants a roadmap under each
// refused name the filesystem can hold, and one outside the data directory that
// a traversal would reach, and checks every refused form is refused with
// ErrValidation rather than found.
func TestRoadmapExists_RefusedFormsBeforeAnyPath(t *testing.T) {
	dataDir := openRuleFixture(t)
	plantRoadmap(t, dataDir, ".archive")
	plantRoadmap(t, dataDir, "q4\x07plan")
	plantRoadmap(t, dataDir, "q4\xffplan")
	// ~/escaped/project.db, which "../escaped" would reach.
	plantRoadmap(t, filepath.Dir(dataDir), "escaped")

	cases := append([]struct{ label, name string }{{"empty", ""}, {"traversal outside", "../escaped"}}, refusedRoadmapForms...)
	for _, tc := range cases {
		t.Run(tc.label, func(t *testing.T) {
			exists, err := RoadmapExists(tc.name)
			if exists || !errors.Is(err, ErrValidation) {
				t.Errorf("RoadmapExists(%q) = %t, %v; want false and ErrValidation", tc.name, exists, err)
			}
			if _, err := GetRoadmapDir(tc.name); !errors.Is(err, ErrValidation) {
				t.Errorf("GetRoadmapDir(%q) built a path; err = %v", tc.name, err)
			}
		})
	}
}

func TestRoadmapExists_SymlinkedHomeIsRefused(t *testing.T) {
	dataDir := openRuleFixture(t)
	target := filepath.Join(filepath.Dir(dataDir), "elsewhere")
	plantRoadmap(t, filepath.Dir(dataDir), "elsewhere")
	if err := os.Symlink(target, filepath.Join(dataDir, "linked")); err != nil {
		t.Fatalf("planting the symbolic link: %v", err)
	}
	if err := os.Symlink(filepath.Join(dataDir, "nowhere"), filepath.Join(dataDir, "dangling")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"linked", "dangling"} {
		exists, err := RoadmapExists(name)
		if exists {
			t.Errorf("RoadmapExists(%q) followed the link", name)
		}
		assertSymlinkRefusal(t, err, filepath.Join(dataDir, name))
	}
	// A symbolic link is not listed.
	names, err := ListRoadmaps()
	if err != nil || len(names) != 0 {
		t.Errorf("ListRoadmaps() = %q, %v; want none", names, err)
	}
}

func TestRoadmapExists_NoDataDirectory(t *testing.T) {
	t.Setenv(homeVariable(), t.TempDir())
	exists, err := RoadmapExists("kgA634")
	if err != nil || exists {
		t.Errorf("RoadmapExists without a data directory = %t, %v; want false, nil", exists, err)
	}
}

// TestRoadmapExists_UnreadableDataDirectory pins condition 4: a data directory
// that exists but cannot be listed is a failure of the check. The superuser is
// not denied by a mode, so under euid 0 the trigger is a data directory that is a
// regular file, which cannot be listed either. Neither branch skips the test.
func TestRoadmapExists_UnreadableDataDirectory(t *testing.T) {
	if os.Geteuid() == 0 {
		home := t.TempDir()
		t.Setenv(homeVariable(), home)
		if err := os.WriteFile(filepath.Join(home, DataDirName), []byte("a data directory that is a file"), 0o600); err != nil {
			t.Fatal(err)
		}
	} else {
		dataDir := openRuleFixture(t)
		plantRoadmap(t, dataDir, "kgA634")
		if err := os.Chmod(dataDir, 0o300); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(dataDir, 0o700) }) //nolint:errcheck // lets t.TempDir remove it
	}

	exists, err := RoadmapExists("kgA634")
	if err == nil || exists {
		t.Fatalf("RoadmapExists on an unlistable data directory = %t, %v; want a failure", exists, err)
	}
	if !strings.HasPrefix(err.Error(), "checking roadmap database: ") {
		t.Errorf("the failure must read as a failed existence check; got %q", err.Error())
	}
}

// TestRoadmapDatabasePresent_CreationCheck pins the existence check of
// `roadmap create`, which looks its (creation-valid) name up directly.
func TestRoadmapDatabasePresent_CreationCheck(t *testing.T) {
	dataDir := openRuleFixture(t)
	plantRoadmap(t, dataDir, "payments")
	if err := os.WriteFile(filepath.Join(dataDir, "ledger"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{"payments": true, "ledger": false, "absent": false} {
		got, err := RoadmapDatabasePresent(name)
		if err != nil || got != want {
			t.Errorf("RoadmapDatabasePresent(%q) = %t, %v; want %t", name, got, err, want)
		}
	}
}
