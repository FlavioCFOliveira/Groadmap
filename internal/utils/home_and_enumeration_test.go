package utils

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// homeVariable is the environment variable os.UserHomeDir reads on this
// platform.
func homeVariable() string {
	if runtime.GOOS == "windows" {
		return "USERPROFILE"
	}
	return "HOME"
}

// TestGetDataDir_RefusesARelativeHome pins SPEC/ARCHITECTURE.md § Directory
// Structure, location rule 1: a home directory that is not an absolute path is
// refused with the published line and ErrDatabase (exit 1), before anything is
// read or created under it — so neither the data directory nor a roadmap home
// appears relative to the working directory.
func TestGetDataDir_RefusesARelativeHome(t *testing.T) {
	work := t.TempDir()
	t.Chdir(work)
	for _, home := range []string{"relative-home", "./payments", "../elsewhere", "home with spaces"} {
		t.Setenv(homeVariable(), home)

		_, err := GetDataDir()
		want := `database error: home directory "` + home + `" is not an absolute path; refusing to locate the data directory under it`
		if err == nil || err.Error() != want || !errors.Is(err, ErrDatabase) || !errors.Is(err, ErrHomeUnresolved) {
			t.Errorf("HOME=%q: %v, want %q", home, err, want)
		}
		if err := EnsureRoadmapDir("payments-api"); err == nil {
			t.Errorf("HOME=%q: EnsureRoadmapDir created a roadmap home", home)
		}
		if err := MigrateLegacyLayout(); err == nil || !errors.Is(err, ErrHomeUnresolved) {
			t.Errorf("HOME=%q: the layout-migration sweep ran: %v", home, err)
		}
		if _, err := ListRoadmapEntries(); err == nil {
			t.Errorf("HOME=%q: enumeration read a relative data directory", home)
		}
	}
	entries, err := os.ReadDir(work)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("a refused relative home left %d entries in the working directory", len(entries))
	}
}

func TestGetDataDir_AcceptsAnAbsoluteHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv(homeVariable(), home)
	got, err := GetDataDir()
	if err != nil || got != filepath.Join(home, DataDirName) {
		t.Errorf("GetDataDir() = %q, %v", got, err)
	}
}

// TestListRoadmapEntries_OneNamePredicate pins SPEC/ARCHITECTURE.md § Directory
// Structure, location rule 9: enumeration offers every subdirectory whose name is
// not a form the open rule refuses and that holds a project.db, under its name
// exactly as the listing returns it, whether or not `roadmap create` would
// accept it; it skips every other entry silently, without reading or changing
// it.
func TestListRoadmapEntries_OneNamePredicate(t *testing.T) {
	t.Setenv(homeVariable(), t.TempDir())
	if err := EnsureDataDir(); err != nil {
		t.Fatal(err)
	}
	dataDir, _ := GetDataDir()
	// Names the creation rule refuses but the open rule accepts: each is a
	// roadmap once its directory holds a project.db.
	accepted := []string{"help", "con", "LPT1", "Payments", "-leading", "has space", "notes%2026", strings.Repeat("b", 51), "billing_v2", "payments-api"}
	// Names the open rule refuses: never listed, whether or not they hold a
	// project.db.
	refused := []string{".archive", "..hidden", "tab\there", "bell\x07", "del\x7f", "bad\xffutf8"}
	for _, n := range append(append([]string{}, accepted...), refused...) {
		if err := os.Mkdir(filepath.Join(dataDir, n), 0o700); err != nil {
			t.Fatalf("mkdir %q: %v", n, err)
		}
		if err := os.WriteFile(filepath.Join(dataDir, n, DBFileName), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// A directory without project.db, a directory whose project.db is a
	// directory, and a top-level file are not roadmaps.
	if err := os.Mkdir(filepath.Join(dataDir, "drafts"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dataDir, "scratch", DBFileName), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "notes.db"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	entries, err := ListRoadmapEntries()
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name)
		if e.Size != 1 || e.Path != filepath.Join(dataDir, e.Name, DBFileName) {
			t.Errorf("entry %+v carries the wrong path or size", e)
		}
	}
	want := append([]string{}, accepted...)
	slices.Sort(want)
	if !slices.Equal(names, want) {
		t.Errorf("enumerated %q, want %q", names, want)
	}
	listed, err := ListRoadmaps()
	if err != nil || !slices.Equal(listed, want) {
		t.Errorf("ListRoadmaps() = %q, %v; it must enumerate under the same rule", listed, err)
	}
	for _, n := range refused {
		data, err := os.ReadFile(filepath.Join(dataDir, n, DBFileName))
		if err != nil || string(data) != "x" {
			t.Errorf("the skipped entry %q was changed", n)
		}
	}
}

// TestGetDataDir_AnUnsetHomeIsUnresolved: a home that is not set at all is
// refused too, and marked so the startup sweep leaves the refusal to the
// command (location rule 1).
func TestGetDataDir_AnUnsetHomeIsUnresolved(t *testing.T) {
	t.Setenv(homeVariable(), "")
	if _, err := GetDataDir(); err == nil || !errors.Is(err, ErrHomeUnresolved) {
		t.Errorf("an empty home: %v, want a refusal marked ErrHomeUnresolved", err)
	}
}
