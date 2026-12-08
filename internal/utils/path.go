package utils

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	// DataDirName is the name of the data directory in user's home.
	DataDirName = ".roadmaps"
	// DataDirPerm is the permission for the data directory (0700 - owner only).
	DataDirPerm = 0700
	// DBFilePerm is the permission for database files (0600 - owner only).
	DBFilePerm = 0600
	// DBFileName is the fixed filename of the SQLite database inside each
	// roadmap home directory (~/.roadmaps/<name>/project.db). The roadmap
	// name is encoded in the directory, not in this basename.
	DBFileName = "project.db"
)

// ValidRoadmapNameRegex validates roadmap names: lowercase letters, numbers, underscores, hyphens.
var ValidRoadmapNameRegex = regexp.MustCompile(`^[a-z0-9_-]+$`)

// Sentinel errors for path and name validation.
var (
	// ErrHomeUnresolved marks a home directory that is not set, or is not an
	// absolute path, so the data directory cannot be located. It is not a
	// class of the catalogue: the refusal of a relative home carries
	// ErrDatabase beside it, and an unset home carries no class.
	ErrHomeUnresolved = errors.New("home directory unresolved")

	ErrPermissionsMismatch         = errors.New("permissions mismatch (umask may have interfered)")
	ErrRoadmapNameEmpty            = errors.New("roadmap name cannot be empty")
	ErrRoadmapNameTooLong          = errors.New("roadmap name too long")
	ErrRoadmapNameStartsWithHyphen = errors.New("roadmap name cannot start with '-'")
	ErrRoadmapNameReserved         = errors.New("roadmap name is a reserved system name")
	ErrInvalidRoadmapName          = errors.New("invalid roadmap name")

	// ErrRoadmapNameRefusedForm marks a name the open rule refuses before any
	// path is built from it: one holding a separator or NUL, `.` or `..`, a
	// hidden name, a control character, or invalid UTF-8
	// (SPEC/COMMANDS.md § Existing Roadmap Name Resolution, condition 1).
	ErrRoadmapNameRefusedForm = errors.New("roadmap name is a refused form")
)

// RoadmapNameRefusedFormMessage is the line the open rule writes for every
// refused form other than the empty name (SPEC/COMMANDS.md § Existing Roadmap
// Name Resolution, "Outcomes on the command line").
const RoadmapNameRefusedFormMessage = "Roadmap name must not be empty, hidden, or contain path separators, control characters, or invalid UTF-8"

// MaxRoadmapNameLength is the maximum allowed length for roadmap names.
const MaxRoadmapNameLength = 50

// WindowsReservedNames contains reserved names that cannot be used on Windows systems.
var WindowsReservedNames = map[string]bool{
	"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true,
	"COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true,
	"LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
}

// GetDataDir returns the absolute path to the ~/.roadmaps/ directory. It
// creates nothing.
//
// The home directory is the one the operating system's convention names — HOME
// on a POSIX platform, USERPROFILE on Windows, which is what os.UserHomeDir
// reads — and it MUST be an absolute path. A relative value would place the data
// directory, and every roadmap in it, under whatever the working directory of
// each invocation happens to be, so it is refused here, before anything is read,
// created, or changed under it. Every surface that resolves the data directory
// reaches this function first — the startup layout-migration sweep included — so
// the refusal is made once, here (SPEC/ARCHITECTURE.md § Directory Structure,
// location rule 1). It carries ErrDatabase, the class of the symbolic-link
// refusal of rule 10, because it is the same kind of decision: the value was
// read, and rmp refuses to locate the data directory under it. A home that is
// not set at all is refused by os.UserHomeDir itself.
//
// Both refusals also carry ErrHomeUnresolved, which classifies nothing and
// lets the startup layout-migration sweep tell a home it cannot use from a
// data directory it cannot read: the sweep does not run under such a home, and
// the refusal is left to the command, so an invocation that only writes help
// is not refused (location rule 1).
func GetDataDir() (string, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", &MessageError{
			Msg:       "getting user home directory: " + err.Error(),
			Sentinels: []error{ErrHomeUnresolved, err},
		}
	}
	if !filepath.IsAbs(homeDir) {
		return "", &MessageError{
			Msg: fmt.Sprintf("%s: home directory %q is not an absolute path; refusing to locate the data directory under it",
				ErrDatabase, homeDir),
			Sentinels: []error{ErrDatabase, ErrHomeUnresolved},
		}
	}

	dataDir := filepath.Join(homeDir, DataDirName)
	return dataDir, nil
}

// assertNotSymlink refuses to operate on a path that already exists as a
// symbolic link. SPEC/ARCHITECTURE.md (Security Guarantees / Directory
// Structure) mandates that ~/.roadmaps and each roadmap home directory MUST NOT
// be symbolic links: rmp must refuse rather than follow a symlink, because the
// permission-hardening (os.Chmod) and the database write would otherwise be
// redirected through the link to a target outside ~/.roadmaps.
//
// os.Lstat does NOT follow symlinks, so it observes the link itself rather than
// its target. A non-existent path is fine (it will be created as a real
// directory); only an existing symlink is refused. Any other stat error is
// surfaced unchanged so genuine I/O failures are not masked.
//
// The refusal carries ErrDatabase, which handleError maps to exit code 1. This
// is the classification SPEC/ARCHITECTURE.md mandates in both § Directory
// Structure (location rule 10) and § Security Guarantees. A symbolic link at
// one of these paths is a condition of the filesystem's state, not a syntax or
// flag error, so exit 2 (documented as MISUSE) would misreport it to the AI
// agents that read the exit code as the contract. Exit 1 also groups this
// refusal with the other file-level refusals it belongs with, including the
// 0600 refusal in db.secureDBFile.
func assertNotSymlink(path string) error {
	fi, err := os.Lstat(path)
	if err == nil && fi.Mode()&os.ModeSymlink != 0 {
		return symlinkRefusal(path)
	}
	if err != nil && !os.IsNotExist(err) {
		return dirIOError(err)
	}
	return nil
}

// symlinkRefusal is the refusal of a data directory or roadmap home directory
// that is a symbolic link (SPEC/ARCHITECTURE.md § Directory Structure, location
// rule 10). assertNotSymlink and the existing-roadmap resolution both write it.
func symlinkRefusal(path string) error {
	return fmt.Errorf("%w: %s is a symbolic link; refusing to use it as a roadmap directory", ErrDatabase, path)
}

// dirIOError classifies a failure to create, bring to 0700, or verify the data
// directory or a roadmap home directory as utils.ErrIO, which is the class
// SPEC/ARCHITECTURE.md § Error Reuse Policy (Mandatory) assigns to a directory the
// CLI writes that is not a roadmap's database.
//
// The classification is added WITHOUT changing the text: Error returns err's own
// message, exactly as before, and err stays in the chain beside the sentinel, so
// every caller that already matched a sentinel inside it — ErrPermissionsMismatch
// among them — still does. That is what lets the classification live here, with
// the owner of the failure, rather than be restated by each caller: every
// command that opens a roadmap, `rmp web` and `rmp graph serve` all reach these
// two functions (SPEC/GRAPH.md § Server Startup, step 1), and the first two print
// the line and return the exit code they did before the classification existed.
func dirIOError(err error) error {
	return &MessageError{Msg: err.Error(), Sentinels: []error{ErrIO, err}}
}

// EnsureDataDir creates the data directory if it doesn't exist.
// Sets permissions to 0700 (owner only) for security.
// Verifies that permissions were set correctly after creation.
func EnsureDataDir() error {
	dataDir, err := GetDataDir()
	if err != nil {
		return err
	}

	// Refuse to follow a symlink planted at ~/.roadmaps: the os.Chmod below
	// would otherwise harden permissions on the link's external target
	// (finding #75).
	if err := assertNotSymlink(dataDir); err != nil {
		return err
	}

	// Create directory with restricted permissions
	if err := os.MkdirAll(dataDir, DataDirPerm); err != nil {
		return dirIOError(fmt.Errorf("creating data directory %s: %w", dataDir, err))
	}

	// Ensure permissions are set correctly (umask may have affected creation)
	if err := os.Chmod(dataDir, DataDirPerm); err != nil { // #nosec G302 -- 0700 on a DIRECTORY is mandated by SPEC (CLAUDE.md §10: 0700 for the ~/.roadmaps tree); gosec G302 false-positives on directory permissions
		return dirIOError(fmt.Errorf("setting permissions on data directory: %w", err))
	}

	// Verify permissions were set correctly
	if err := VerifyPermissions(dataDir, DataDirPerm); err != nil {
		return dirIOError(fmt.Errorf("verifying data directory permissions: %w", err))
	}

	return nil
}

// VerifyPermissions checks if a file or directory has the expected permissions.
// Returns an error if the actual permissions don't match the expected ones.
func VerifyPermissions(path string, expectedPerm os.FileMode) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("checking permissions: %w", err)
	}

	actualPerm := info.Mode().Perm()
	if actualPerm != expectedPerm {
		return fmt.Errorf("expected %04o, got %04o: %w", expectedPerm, actualPerm, ErrPermissionsMismatch)
	}

	return nil
}

// HelpRoadmapName is the roadmap name the CLI itself reserves. No command can
// create or remove a roadmap of this name: the name is a positional argument
// there, and in that position the word is a help token that writes the
// subcommand's help (SPEC/COMMANDS.md § Roadmap Name Validation,
// SPEC/HELP.md § Help tokens). It is therefore refused by the creation rule,
// ValidateRoadmapName; the open rule refuses no reserved name.
const HelpRoadmapName = "help"

// ValidateRoadmapName is the creation rule: it judges the name a new roadmap is
// created with, the positional <name> of `roadmap create`, and nothing else
// (SPEC/COMMANDS.md § Roadmap Name Validation). A name that selects an existing
// roadmap is judged by ValidateExistingRoadmapName instead.
// Names must:
//   - Not be empty
//   - Not exceed 50 characters, counted as code points
//   - Not start with '-' (to prevent flag confusion)
//   - Not be a Windows reserved name (CON, PRN, AUX, NUL, COM1-9, LPT1-9)
//   - Not be HelpRoadmapName, in that exact spelling
//   - Contain only lowercase letters, numbers, underscores, and hyphens
//
// The rules are applied in that order, and the first one the name breaks
// decides the refusal.
func ValidateRoadmapName(name string) error {
	if name == "" {
		// SPEC/COMMANDS.md mandates this verbatim message (finding #60).
		return ValidationMessage("Roadmap name is required", ErrRoadmapNameEmpty)
	}

	// Check maximum length. The rule counts characters (code points), never
	// bytes, and a byte that is not part of a valid UTF-8 sequence counts as one
	// character, which is exactly what utf8.RuneCountInString counts
	// (SPEC/COMMANDS.md § Roadmap Name Validation, "The length rule counts
	// characters"). The rules run in the order that section fixes: empty,
	// length, leading hyphen, reserved, character set.
	if n := utf8.RuneCountInString(name); n > MaxRoadmapNameLength {
		// SPEC/COMMANDS.md + SPEC/ARCHITECTURE.md mandate this verbatim message.
		return &MessageError{
			Msg:       fmt.Sprintf("Roadmap name must not exceed %d characters (got %d)", MaxRoadmapNameLength, n),
			Sentinels: []error{ErrValidation, ErrRoadmapNameTooLong},
		}
	}

	// Check for flag confusion (names starting with '-')
	if name[0] == '-' {
		return fmt.Errorf("%w: %w", ErrValidation, ErrRoadmapNameStartsWithHyphen)
	}

	// Check against Windows reserved names (case-insensitive)
	upperName := strings.ToUpper(name)
	if WindowsReservedNames[upperName] {
		return fmt.Errorf("%w: %q: %w", ErrValidation, name, ErrRoadmapNameReserved)
	}

	// Check for extension variants of reserved names (e.g., CON.txt)
	baseName := strings.SplitN(upperName, ".", 2)[0]
	if WindowsReservedNames[baseName] {
		return fmt.Errorf("%w: %q: %w", ErrValidation, name, ErrRoadmapNameReserved)
	}

	// The CLI's own reserved name, in its exact spelling only: every other
	// letter case is refused by the character rule below with that rule's line.
	if name == HelpRoadmapName {
		return fmt.Errorf("%w: %q: %w", ErrValidation, name, ErrRoadmapNameReserved)
	}

	// Validate against regex
	if !ValidRoadmapNameRegex.MatchString(name) {
		// SPEC/COMMANDS.md mandates this verbatim message (finding #60).
		return &MessageError{
			Msg:       "Roadmap name must only contain lowercase letters, numbers, underscores, and hyphens",
			Sentinels: []error{ErrValidation, ErrInvalidRoadmapName},
		}
	}

	return nil
}

// ValidateExistingRoadmapName is condition 1 of the open rule: it refuses, on
// the name as given and before any filesystem path is built from it, a name that
// cannot select an existing roadmap (SPEC/COMMANDS.md § Existing Roadmap Name
// Resolution). The empty name receives the empty-name line the creation rule
// also writes; every other refused form receives
// RoadmapNameRefusedFormMessage. Both carry ErrValidation (exit code 6).
//
// Every name it accepts is a single path component that is neither `.` nor
// `..`, so joining it under the data directory cannot reach a path outside
// ~/.roadmaps/<name>/. It applies no character set, no length limit, and no
// reserved name: whether the name selects a roadmap is decided by RoadmapExists
// against the listing of the data directory.
func ValidateExistingRoadmapName(name string) error {
	if name == "" {
		return ValidationMessage("Roadmap name is required", ErrRoadmapNameEmpty)
	}
	if isRefusedRoadmapForm(name) {
		return ValidationMessage(RoadmapNameRefusedFormMessage, ErrRoadmapNameRefusedForm)
	}
	return nil
}

// isRefusedRoadmapForm reports whether name is a form the open rule refuses:
// empty, holding `/`, `\` or NUL, `.` or `..`, beginning with `.`, holding a
// control character (U+0000 to U+001F, U+007F), or not valid UTF-8
// (SPEC/COMMANDS.md § Existing Roadmap Name Resolution, condition 1). It is the
// ONE predicate both the selection of a roadmap by name and roadmap
// enumeration apply (SPEC/ARCHITECTURE.md § Directory Structure, location
// rule 9).
//
// The scan is byte-wise: every byte of a multi-byte UTF-8 sequence is at least
// 0x80, so no such byte can be mistaken for a separator or a control
// character. `.` and `..` both begin with `.`.
func isRefusedRoadmapForm(name string) bool {
	if name == "" || name[0] == '.' || !utf8.ValidString(name) {
		return true
	}
	for i := 0; i < len(name); i++ {
		switch c := name[i]; {
		case c == '/', c == '\\', c < 0x20, c == 0x7f:
			return true
		}
	}
	return false
}

// GetRoadmapDir returns the absolute path to a roadmap's home directory
// (~/.roadmaps/<name>/). This directory is the container for every file the
// application stores for that roadmap (today the SQLite database and its
// sidecars; designed to hold further per-roadmap artefacts later).
//
// The name is judged by ValidateExistingRoadmapName before the path is built,
// which is the path-traversal guard: an accepted name is one path component
// that is neither `.` nor `..`. A caller that creates a roadmap applies the
// creation rule, ValidateRoadmapName, itself and first; a caller that selects
// one confirms it through RoadmapExists.
func GetRoadmapDir(name string) (string, error) {
	if err := ValidateExistingRoadmapName(name); err != nil {
		return "", err
	}

	dataDir, err := GetDataDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(dataDir, name), nil
}

// GetRoadmapPath returns the full path to a roadmap database file
// (~/.roadmaps/<name>/project.db). The name is judged as GetRoadmapDir judges
// it.
func GetRoadmapPath(name string) (string, error) {
	dir, err := GetRoadmapDir(name)
	if err != nil {
		return "", err
	}

	return filepath.Join(dir, DBFileName), nil
}

// EnsureRoadmapDir creates a roadmap's home directory if it does not exist.
// Sets permissions to 0700 (owner only) for security and verifies that the
// permissions were applied correctly after creation (umask may interfere).
// It mirrors EnsureDataDir but targets ~/.roadmaps/<name>/.
func EnsureRoadmapDir(name string) error {
	return ensureRoadmapDir(name, true)
}

// SecureExistingRoadmapDir brings an EXISTING roadmap home directory, and the
// data directory above it, to 0700 and verifies them, exactly as
// EnsureRoadmapDir does, but creates neither. A home that does not exist is
// reported as the roadmap-not-found refusal (utils.ErrNotFound, exit code 4).
//
// It exists for `rmp graph serve`, which never creates the roadmap home
// directory: a startup that loses a race to `rmp roadmap remove` must fail
// rather than recreate the home the removal has just deleted
// (SPEC/GRAPH.md § Concurrency and Recovery, obligation 2).
func SecureExistingRoadmapDir(name string) error {
	return ensureRoadmapDir(name, false)
}

// ensureRoadmapDir is EnsureRoadmapDir and SecureExistingRoadmapDir; create
// decides whether a missing directory is made or refused.
func ensureRoadmapDir(name string, create bool) error {
	dir, err := GetRoadmapDir(name)
	if err != nil {
		return err
	}

	if create {
		// The data directory must exist (and be private) before any roadmap
		// home directory can be created under it.
		if err := EnsureDataDir(); err != nil {
			return err
		}
	} else {
		dataDir := filepath.Dir(dir)
		if err := assertNotSymlink(dataDir); err != nil {
			return err
		}
		if err := secureExistingDir(dataDir, name); err != nil {
			return err
		}
	}

	// Refuse to follow a symlink planted at ~/.roadmaps/<name>: the os.Chmod
	// below and the subsequent project.db write would otherwise be redirected
	// through the link to a target outside ~/.roadmaps (finding #72).
	if err := assertNotSymlink(dir); err != nil {
		return err
	}

	if !create {
		return secureExistingDir(dir, name)
	}

	if err := os.MkdirAll(dir, DataDirPerm); err != nil {
		return dirIOError(fmt.Errorf("creating roadmap directory %s: %w", dir, err))
	}

	// Ensure permissions are set correctly (umask may have affected creation).
	if err := os.Chmod(dir, DataDirPerm); err != nil { // #nosec G302 -- 0700 on a DIRECTORY is mandated by SPEC (CLAUDE.md §10: 0700 for the ~/.roadmaps tree); gosec G302 false-positives on directory permissions
		return dirIOError(fmt.Errorf("setting permissions on roadmap directory: %w", err))
	}

	// Verify permissions were set correctly.
	if err := VerifyPermissions(dir, DataDirPerm); err != nil {
		return dirIOError(fmt.Errorf("verifying roadmap directory permissions: %w", err))
	}

	return nil
}

// secureExistingDir brings an existing directory to 0700 and verifies it. A
// directory that does not exist is the roadmap name's not-found refusal.
func secureExistingDir(dir, name string) error {
	info, err := os.Lstat(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("%w: roadmap %q not found", ErrNotFound, name)
		}
		return dirIOError(fmt.Errorf("checking directory %s: %w", dir, err))
	}
	if !info.IsDir() {
		return fmt.Errorf("%w: roadmap %q not found", ErrNotFound, name)
	}
	if err := os.Chmod(dir, DataDirPerm); err != nil { // #nosec G302 -- 0700 on a DIRECTORY is mandated by SPEC (CLAUDE.md §10: 0700 for the ~/.roadmaps tree); gosec G302 false-positives on directory permissions
		return dirIOError(fmt.Errorf("setting permissions on directory %s: %w", dir, err))
	}
	if err := VerifyPermissions(dir, DataDirPerm); err != nil {
		return dirIOError(fmt.Errorf("verifying directory permissions: %w", err))
	}
	return nil
}

// RoadmapHomeOccupied reports whether ~/.roadmaps/<name> is occupied by an
// entry that is neither a directory nor a symbolic link, such as a regular
// file, and returns the absolute path of that entry.
//
// Such an entry is not a roadmap: a roadmap exists only when its home is a
// directory that holds project.db, and an entry of any other kind at that path
// is a roadmap that does not exist, refused with exit code 4 by every command
// that selects it and removed by none (SPEC/COMMANDS.md § Roadmap Selection
// (Always Required), shape 3). `roadmap create` cannot create the home there
// either, and refuses with an I/O line naming the path. A symbolic link is
// outside this rule: it is refused where the home is secured
// (SPEC/ARCHITECTURE.md § Directory Structure), so it is reported as not
// occupied here. Nothing at the path, or a directory, is not occupied.
func RoadmapHomeOccupied(name string) (string, bool, error) {
	dir, err := GetRoadmapDir(name)
	if err != nil {
		return "", false, err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return dir, false, nil
		}
		return dir, false, fmt.Errorf("checking roadmap directory: %w", err)
	}
	mode := info.Mode()
	return dir, !mode.IsDir() && mode&os.ModeSymlink == 0, nil
}

// RoadmapDatabasePresent reports whether ~/.roadmaps/<name>/project.db is
// present as an entry that is not a directory, looked up by the name as given.
//
// It is the existence check of `roadmap create`, whose name has already passed
// the creation rule: the creation rule is judged whether or not a roadmap of
// that name exists, and a name it accepts is refused as one that already exists
// exactly when its database is present (SPEC/COMMANDS.md § Create Roadmap). A
// home occupied by an entry that is neither a directory nor a symbolic link is
// not a roadmap. Every selection of an EXISTING roadmap goes through
// RoadmapExists instead, which never looks a name up.
func RoadmapDatabasePresent(name string) (bool, error) {
	_, occupied, err := RoadmapHomeOccupied(name)
	if err != nil {
		return false, err
	}
	if occupied {
		return false, nil
	}

	path, err := GetRoadmapPath(name)
	if err != nil {
		return false, err
	}

	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, fmt.Errorf("checking roadmap database: %w", err)
	}

	return !info.IsDir(), nil
}

// RoadmapExists is the open rule: it reports whether name selects an existing
// roadmap (SPEC/COMMANDS.md § Existing Roadmap Name Resolution).
//
// It is the one existence check every selection of an existing roadmap makes —
// the -r/--roadmap value of every command, the <name> of `roadmap remove`, both
// graph subcommands, and the {name} segment of every web route — and it decides
// in this order:
//
//  1. A refused form is refused by ValidateExistingRoadmapName (ErrValidation,
//     exit code 6) before any path is built or any directory is read.
//  2. The data directory is listed, and the name must equal, byte for byte and
//     letter case significant, the name of an entry the listing returns. The
//     given name is never looked up: on a filesystem that folds letter case or
//     normalises Unicode, a lookup of `kga634` can find `kgA634`, and `kga634`
//     selects nothing. A data directory that does not exist holds no roadmap; a
//     data directory that cannot be listed is a failure of the check.
//  3. A matching entry that is a symbolic link is refused as
//     SPEC/ARCHITECTURE.md § Directory Structure, location rule 10, requires
//     (ErrDatabase, exit code 1), and not as not found.
//  4. A matching entry that is not a directory — a regular file, for instance —
//     is a roadmap that does not exist, never a failure (SPEC/COMMANDS.md
//     § Roadmap Selection (Always Required), shape 3).
//  5. A matching directory is a roadmap when it holds a project.db that is not a
//     directory. Only a failure of the filesystem to answer that question is an
//     error.
//
// false with a nil error is the roadmap-not-found outcome, which each caller
// reports with its own line.
func RoadmapExists(name string) (bool, error) {
	if err := ValidateExistingRoadmapName(name); err != nil {
		return false, err
	}

	dataDir, err := GetDataDir()
	if err != nil {
		return false, err
	}

	entry, found, err := findListedEntry(dataDir, name)
	if err != nil {
		return false, fmt.Errorf("checking roadmap database: %w", err)
	}
	if !found {
		return false, nil
	}

	home := filepath.Join(dataDir, name)
	if entry.Type()&fs.ModeSymlink != 0 {
		return false, symlinkRefusal(home)
	}
	if !entry.IsDir() {
		return false, nil
	}

	info, err := os.Stat(filepath.Join(home, DBFileName))
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, fmt.Errorf("checking roadmap database: %w", err)
	}
	return !info.IsDir(), nil
}

// listBatch is the number of directory entries findListedEntry reads per call.
const listBatch = 256

// findListedEntry reads the listing of dataDir and returns the entry whose name
// equals name byte for byte, stopping at the first match. A data directory that
// does not exist holds no entry and is not an error. The listing is read in
// batches and not sorted, because only equality is asked of it.
func findListedEntry(dataDir, name string) (fs.DirEntry, bool, error) {
	dir, err := os.Open(dataDir) // #nosec G304 -- dataDir is the data directory GetDataDir resolved, not user input
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	defer func() {
		_ = dir.Close() // #nosec G104 -- read-only directory handle; a close failure changes no outcome
	}()

	for {
		entries, err := dir.ReadDir(listBatch)
		for _, entry := range entries {
			if entry.Name() == name {
				return entry, true, nil
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil, false, nil
			}
			return nil, false, err
		}
	}
}

// RoadmapEntry is one roadmap found by enumeration: its name, the absolute path
// of its project.db, and that file's size in bytes.
type RoadmapEntry struct {
	Name string
	Path string
	Size int64
}

// ListRoadmapEntries enumerates the roadmaps in the data directory, in the order
// the directory listing returns them (lexical by name).
//
// It is the ONE enumeration rule of the application (SPEC/ARCHITECTURE.md
// § Directory Structure, location rule 9): `rmp roadmap list`, the roadmap index
// and the roadmap switcher of `rmp web`, and the web server's startup schema
// migration all read it. A roadmap is an immediate subdirectory of ~/.roadmaps/,
// listed as a directory and not as a symbolic link, whose name is not a form the
// open rule refuses (isRefusedRoadmapForm) and that holds a project.db that is
// not a directory. Its name is the name exactly as the listing returns it,
// whether or not the creation rule would accept it. Every other entry — a
// top-level file, a subdirectory without a project.db, and a subdirectory whose
// name is a refused form, whether or not it holds a project.db — is skipped
// silently: nothing is written, and the skipped entry is neither read nor
// changed. The name check precedes the stat, so a directory with a refused name
// is not even examined.
//
// A data directory that does not exist yields an empty, non-nil slice.
func ListRoadmapEntries() ([]RoadmapEntry, error) {
	dataDir, err := GetDataDir()
	if err != nil {
		return nil, err
	}

	entries, err := os.ReadDir(dataDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []RoadmapEntry{}, nil
		}
		return nil, fmt.Errorf("reading data directory: %w", err)
	}

	// Initialised non-nil so the empty case serialises as [] rather than null.
	roadmaps := make([]RoadmapEntry, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() || isRefusedRoadmapForm(entry.Name()) {
			continue
		}
		dbPath := filepath.Join(dataDir, entry.Name(), DBFileName)
		info, statErr := os.Stat(dbPath)
		if statErr != nil || info.IsDir() {
			continue // not a roadmap home directory
		}
		roadmaps = append(roadmaps, RoadmapEntry{Name: entry.Name(), Path: dbPath, Size: info.Size()})
	}
	return roadmaps, nil
}

// ListRoadmaps returns the names of the roadmaps ListRoadmapEntries
// enumerates, in the same order.
func ListRoadmaps() ([]string, error) {
	entries, err := ListRoadmapEntries()
	if err != nil {
		return nil, err
	}
	names := make([]string, len(entries))
	for i := range entries {
		names[i] = entries[i].Name
	}
	return names, nil
}
