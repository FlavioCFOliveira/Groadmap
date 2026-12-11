package db

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/FlavioCFOliveira/Groadmap/internal/utils"
)

// MigrationFunc is a function that performs a schema migration.
type MigrationFunc func(*sql.Tx) error

// Migration represents a database schema migration.
type Migration struct {
	Apply   MigrationFunc
	Version string
	Name    string
	// RebuildsTables marks a migration that rebuilds at least one table. It
	// runs under SPEC/DATABASE.md § Table Rebuild Procedure: on one dedicated
	// connection with foreign-key enforcement switched off around its
	// transaction, and with PRAGMA foreign_key_check as a condition of its
	// commit. Every other migration runs on the pool, enforcement on.
	RebuildsTables bool
}

// migrations is a list of all available migrations, ordered by version.
// Each migration must be idempotent and safe to run multiple times.
// NOTE: v1.0.0 is the initial schema version, no migrations needed.
var migrations = []Migration{
	{
		Version: "1.1.0",
		Name:    "Add sprint_tasks position column",
		Apply:   migrateV1_0_0_toV1_1_0,
	},
	{
		Version: "1.2.0",
		Name:    "Add partial unique index to enforce at most one OPEN sprint",
		Apply:   migrateV1_1_0_toV1_2_0,
	},
	{
		Version: "1.3.0",
		Name:    "Add completion_summary column to tasks table",
		Apply:   migrateV1_2_0_toV1_3_0,
	},
	{
		Version: "1.4.0",
		Name:    "Add max_tasks column to sprints table",
		Apply:   migrateV1_3_0_toV1_4_0,
	},
	{
		Version: "1.5.0",
		Name:    "Add parent_task_id column and index to tasks table",
		Apply:   migrateV1_4_0_toV1_5_0,
	},
	{
		Version: "1.6.0",
		Name:    "Add task_dependencies table for blocking relationships",
		Apply:   migrateV1_5_0_toV1_6_0,
	},
	{
		Version: "1.7.0",
		Name:    "Add title column to sprints table",
		Apply:   migrateV1_6_0_toV1_7_0,
	},
	{
		Version: "1.8.0",
		Name:    "Add order_index column and unique index to sprints table",
		Apply:   migrateV1_7_0_toV1_8_0,
	},
	{
		Version: "1.9.0",
		Name:    "Add task_comments and sprint_comments tables for durable comment records",
		Apply:   migrateV1_8_0_toV1_9_0,
	},
	{
		Version: "1.10.0",
		Name:    "Drop the specialists column from the tasks table",
		Apply:   migrateV1_9_0_toV1_10_0,
	},
	{
		Version: "1.11.0",
		Name:    "Add commit_open and commit_close columns to tasks table",
		Apply:   migrateV1_10_0_toV1_11_0,
	},
	{
		Version: "1.12.0",
		Name:    "Add related_entity_id and commit_hash columns to audit table and reclassify the legacy TASK_STATUS_CHANGE entries",
		Apply:   migrateV1_11_0_toV1_12_0,
	},
	{
		Version: "1.13.0",
		Name:    "Make the sprint_tasks ordering index unique so a sprint's planned task order is total",
		Apply:   migrateV1_12_0_toV1_13_0,
	},
	{
		Version: "1.14.0",
		Name:    "Densify sprint_tasks positions so every sprint holds exactly the run 0..N-1",
		Apply:   migrateV1_13_0_toV1_14_0,
	},
	{
		Version: "1.15.0",
		Name:    "Replace the task, sprint_tasks, audit and task_dependencies index set with one free of duplicates that serves each listing order with no sort step",
		Apply:   migrateV1_14_0_toV1_15_0,
	},
	{
		Version: "1.16.0",
		Name:    "Repair the rows that break the sprint membership invariant, then verify the whole roadmap with the sprint membership guard",
		Apply:   migrateV1_15_0_toV1_16_0,
	},
	{
		Version: "1.17.0",
		Name:    "Drop idx_sprints_created_at, the index on sprints(created_at) that serves no statement",
		Apply:   migrateV1_16_0_toV1_17_0,
	},
	{
		Version:        "1.18.0",
		Name:           "Raise the cap of six free-text columns from 4096 to 16384 characters by rebuilding tasks, task_comments and sprint_comments",
		Apply:          migrateV1_17_0_toV1_18_0,
		RebuildsTables: true,
	},
}

// RunMigrations executes all pending migrations in a transaction.
// It checks the current schema version and applies migrations in order.
func (db *DB) RunMigrations() error {
	currentVersion, err := db.GetSchemaVersion()
	if err != nil {
		// If _metadata table doesn't exist, this is a fresh database
		// Schema will be created fresh by CreateSchema
		return nil
	}

	for _, migration := range migrations {
		if shouldApplyMigration(currentVersion, migration.Version) {
			if err := db.runMigration(migration); err != nil {
				return fmt.Errorf("migration %s failed: %w", migration.Version, err)
			}
		}
	}

	return nil
}

// shouldApplyMigration determines if a migration should be applied.
// Returns true if targetVersion is strictly greater than currentVersion.
func shouldApplyMigration(currentVersion, targetVersion string) bool {
	return compareVersions(currentVersion, targetVersion) < 0
}

// compareVersions compares two dotted version strings (e.g. "1.9.0", "1.10.0")
// numerically, component by component. It returns -1 if a < b, 0 if equal, and
// +1 if a > b. A lexicographic string comparison is WRONG for versions because
// it orders "1.10.0" before "1.9.0" ("1" < "9"), which would skip migrations
// once any version component reaches two digits. Missing trailing components
// are treated as 0 (so "1.5" == "1.5.0"); non-numeric components compare as 0.
func compareVersions(a, b string) int {
	pa := strings.Split(a, ".")
	pb := strings.Split(b, ".")
	n := len(pa)
	if len(pb) > n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		var na, nb int
		if i < len(pa) {
			na, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			nb, _ = strconv.Atoi(pb[i])
		}
		if na < nb {
			return -1
		}
		if na > nb {
			return 1
		}
	}
	return 0
}

// runMigration executes a single migration in a transaction. A migration that
// rebuilds a table runs on a dedicated connection instead (runRebuildMigration).
func (db *DB) runMigration(migration Migration) error {
	if migration.RebuildsTables {
		return db.runRebuildMigration(migration)
	}

	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // deferred rollback, migration error already captured

	return applyMigrationTx(tx, migration)
}

// applyMigrationTx applies migration inside tx, records its version in the same
// transaction, and commits. For a migration that rebuilds a table, the
// referential-integrity check of SPEC/DATABASE.md § Table Rebuild Procedure,
// step 10, runs after the migration's own statements and before the commit; it
// is reported as a step of the migration, so its failure line has the shape of
// SPEC/DATABASE.md § The failure surface. The caller owns the rollback.
func applyMigrationTx(tx *sql.Tx, migration Migration) error {
	if err := migration.Apply(tx); err != nil {
		return fmt.Errorf("applying migration: %w", err)
	}

	if migration.RebuildsTables {
		if err := checkForeignKeysTx(tx); err != nil {
			return fmt.Errorf("applying migration: %w", err)
		}
	}

	if _, err := tx.Exec(
		"UPDATE _metadata SET value = ? WHERE key = 'schema_version'",
		migration.Version,
	); err != nil {
		return fmt.Errorf("updating schema version: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing migration: %w", err)
	}

	return nil
}

// errForeignKeysNotSwitched is the failure of a PRAGMA foreign_keys switch that
// the read-back shows did not take effect. SQLite ignores the switch, without an
// error, inside a pending transaction, so only the read-back can tell.
var errForeignKeysNotSwitched = errors.New("foreign-key enforcement did not change")

// errForeignKeyCheckFailed opens the detail SPEC/DATABASE.md § Table Rebuild
// Procedure, step 10, publishes for a PRAGMA foreign_key_check that returned
// rows. Its text is the first words of that detail.
var errForeignKeyCheckFailed = errors.New("foreign key check found")

// runRebuildMigration runs a migration that rebuilds a table under
// SPEC/DATABASE.md § Table Rebuild Procedure, steps 1 to 3, 11 and 12; the
// migration's own statements are steps 4 to 9 and applyMigrationTx runs step 10.
//
// Foreign-key enforcement must be off while a referenced table is dropped: with
// it on, DROP TABLE deletes the table's rows first and fires every
// ON DELETE CASCADE that references it, destroying the rows the rebuild
// preserves. The PRAGMA is connection-scoped and does nothing inside a
// transaction, so the migration holds one connection for its whole duration,
// switches enforcement off on it before BEGIN, and switches it back on after the
// transaction ends, on every path. A connection whose restoration cannot be
// verified is discarded, never returned to the pool, so no connection with
// enforcement off ever runs another statement
// (SPEC/IMPLEMENTATION.md § Where Each PRAGMA Is Applied).
func (db *DB) runRebuildMigration(migration Migration) error {
	ctx := context.Background()

	// Step 1.
	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("taking a dedicated connection: %w", err)
	}
	// Runs last: returns the connection to the pool, or closes it when step 12
	// marked it bad. The error carries nothing: a discarded connection reports
	// sql.ErrConnDone here, and a returned one cannot fail.
	defer conn.Close() //nolint:errcheck // see above

	// Step 12, registered before step 2 is issued so that it runs on every path
	// that issued step 2, step 2's own failure included, and after the deferred
	// rollback below.
	defer func() {
		if rerr := setForeignKeys(ctx, conn, true); rerr != nil {
			// Raw marks the connection bad when its function returns
			// driver.ErrBadConn, and database/sql then closes it on release
			// instead of returning it to the pool. Raw returns that same error,
			// which is the requested outcome, not a failure.
			_ = conn.Raw(func(any) error { return driver.ErrBadConn }) //nolint:errcheck // see above
			// The migration's outcome stands either way: a committed migration
			// is durable, and a failed one is already reported. The SPEC's remedy
			// for a failed restoration is the discard, which leaves every
			// connection the application uses with enforcement on.
		}
	}()

	// Step 2.
	if err := setForeignKeys(ctx, conn, false); err != nil {
		return fmt.Errorf("switching foreign-key enforcement off: %w", err)
	}

	// Step 3: BEGIN IMMEDIATE, from the _txlock=immediate of the read-write DSN.
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // deferred rollback, migration error already captured

	// Steps 4 to 11.
	return applyMigrationTx(tx, migration)
}

// setForeignKeys switches foreign-key enforcement on conn on or off and reads
// the setting back, failing with errForeignKeysNotSwitched when the read does
// not report the requested state.
func setForeignKeys(ctx context.Context, conn *sql.Conn, on bool) error {
	statement, want := "PRAGMA foreign_keys = OFF", 0
	if on {
		statement, want = "PRAGMA foreign_keys = ON", 1
	}
	if _, err := conn.ExecContext(ctx, statement); err != nil {
		return fmt.Errorf("%s: %w", statement, err)
	}
	var got int
	if err := conn.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&got); err != nil {
		return fmt.Errorf("reading PRAGMA foreign_keys: %w", err)
	}
	if got != want {
		return fmt.Errorf("%w: PRAGMA foreign_keys reads %d, want %d", errForeignKeysNotSwitched, got, want)
	}
	return nil
}

// checkForeignKeysTx runs PRAGMA foreign_key_check over the whole database
// inside tx and fails when it returns any row (SPEC/DATABASE.md § Table Rebuild
// Procedure, step 10). Every row is read before the function returns, so the
// caller's rollback follows a complete read, and the detail is composed from
// the row count and the first row, in the order the PRAGMA returned them:
//
//	foreign key check found <n> violation(s); first: table <t> rowid <r> references <p>
func checkForeignKeysTx(tx *sql.Tx) error {
	rows, err := tx.Query("PRAGMA foreign_key_check")
	if err != nil {
		return fmt.Errorf("checking foreign keys: %w", err)
	}
	defer rows.Close()

	var (
		n                    int
		firstTable, firstRef string
		firstRowID           sql.NullInt64
	)
	for rows.Next() {
		var (
			table, parent string
			rowID         sql.NullInt64
			fkID          int
		)
		if err := rows.Scan(&table, &rowID, &parent, &fkID); err != nil {
			return fmt.Errorf("checking foreign keys: %w", err)
		}
		if n == 0 {
			firstTable, firstRowID, firstRef = table, rowID, parent
		}
		n++
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("checking foreign keys: %w", err)
	}
	if n == 0 {
		return nil
	}

	// rowid is NULL only for a WITHOUT ROWID table, which this schema has none
	// of; the word keeps the detail well-formed should one ever be checked.
	rowID := "NULL"
	if firstRowID.Valid {
		rowID = strconv.FormatInt(firstRowID.Int64, 10)
	}
	return fmt.Errorf("checking foreign keys: %w %d violation(s); first: table %s rowid %s references %s",
		errForeignKeyCheckFailed, n, firstTable, rowID, firstRef)
}

// safeTableIdentifier is the shape columnExists requires of a table name before
// it will interpolate one into a statement: a plain lowercase SQL identifier,
// which is what every table in this schema is (SPEC/DATABASE.md § Schema).
//
// The class is deliberately narrower than SQLite's own identifier rules. It
// admits no quote of any kind, no semicolon, no whitespace, no hyphen and no
// "--", so a name that satisfies it cannot terminate the single-quoted literal
// it is placed inside, cannot append a second statement, and cannot open a
// comment. It also rejects the empty string, which would otherwise ask
// pragma_table_info about a table with no name — a well-formed query whose zero
// answer would be read as "the column is absent" and would send an ALTER at a
// table the caller never named.
var safeTableIdentifier = regexp.MustCompile(`^[a-z_][a-z0-9_]*$`)

// errUnsafeTableIdentifier is what columnExists returns for a table name outside
// safeTableIdentifier. It is a refusal, not a repair: the function does not
// escape, quote or trim the name, because a caller passing such a name has a bug
// that an accommodation would hide.
var errUnsafeTableIdentifier = errors.New("table name is not a plain lowercase SQL identifier")

// columnExists reports whether table already has a column named column.
//
// Neither `ALTER TABLE … ADD COLUMN` nor `ALTER TABLE … DROP COLUMN` is
// idempotent in SQLite: re-running the first for an existing column raises
// "duplicate column name", and re-running the second for a column already gone
// raises "no such column". Because a migration may be applied to a database that
// has already been partially or fully migrated, every ALTER step guards itself
// with this one check and reads it in the sense its own statement needs — an ADD
// runs only when the column is ABSENT, a DROP only while it is still PRESENT
// (SPEC/DATABASE.md § Migration Idempotency (ALTER TABLE ADD COLUMN) and
// § Migration Idempotency (ALTER TABLE DROP COLUMN)).
//
// THE COLUMN IS BOUND AND THE TABLE CANNOT BE, which is why the table is
// guarded. SQLite does not accept a bound parameter as a PRAGMA argument —
// pragma_table_info(?) is a syntax error, not a parameterized call — so the table
// name has to be interpolated into the statement text, and this is the only
// place in the module where a value rather than a placeholder is. What makes
// that safe is the guard below and NOT the call sites: every caller passes a
// string literal today, but that is a property of today's callers rather than of
// this function, and the #nosec on the interpolation is a permanent blindfold
// that would keep the scanner silent about a caller that stopped doing so.
//
// So the name is refused unless it matches safeTableIdentifier, a class that
// contains no quote, no semicolon, no whitespace, no comment introducer and no
// empty string, and therefore nothing that could close the quoted literal, end
// the statement or start another one. A name needing an escape is a caller bug,
// and the answer to a caller bug is a refusal rather than an accommodation.
func columnExists(tx *sql.Tx, table, column string) (bool, error) {
	// BEFORE the interpolation, never after: the format string must never see a
	// name outside the class.
	if !safeTableIdentifier.MatchString(table) {
		return false, fmt.Errorf("checking column %s.%s: %w", table, column, errUnsafeTableIdentifier)
	}

	var count int
	query := fmt.Sprintf("SELECT COUNT(*) FROM pragma_table_info('%s') WHERE name = ?", table) // #nosec G201 -- safeTableIdentifier already refused everything that could close the quoted literal, so only ^[a-z_][a-z0-9_]*$ reaches this format string; the column value is bound
	if err := tx.QueryRow(query, column).Scan(&count); err != nil {
		return false, fmt.Errorf("checking column %s.%s: %w", table, column, err)
	}
	return count > 0, nil
}

// migrateV1_0_0_toV1_1_0 adds the position column to sprint_tasks table.
// It initializes existing tasks with sequential positions based on their order.
//
// Idempotent: the ADD COLUMN is guarded by columnExists, and the positions are
// initialised only in the same application that adds the column, so
// re-applying the migration on a database that already has the column changes
// nothing (SPEC/VERSION.md § Migration Chain Guarantee, item 3). It used to
// re-initialise the positions on every application, which replaced a sprint's
// planned order with the order its tasks were added in.
func migrateV1_0_0_toV1_1_0(tx *sql.Tx) error {
	// Add position column with DEFAULT 0 only when it does not already exist.
	exists, err := columnExists(tx, "sprint_tasks", "position")
	if err != nil {
		return err
	}
	if exists {
		return nil
	}
	if _, err := tx.Exec(
		`ALTER TABLE sprint_tasks ADD COLUMN position INTEGER NOT NULL DEFAULT 0`,
	); err != nil {
		return fmt.Errorf("adding position column: %w", err)
	}

	// Add index for sprint task ordering
	if _, err := tx.Exec(
		`CREATE INDEX IF NOT EXISTS idx_sprint_tasks_order ON sprint_tasks(sprint_id, position ASC)`,
	); err != nil {
		return fmt.Errorf("creating idx_sprint_tasks_order: %w", err)
	}

	// Initialize positions for existing sprint tasks
	// Assign sequential positions (0, 1, 2...) based on added_at order within each sprint
	if _, err := tx.Exec(`
		UPDATE sprint_tasks
		SET position = new_pos
		FROM (
			SELECT
				sprint_id,
				task_id,
				ROW_NUMBER() OVER (PARTITION BY sprint_id ORDER BY added_at ASC) - 1 AS new_pos
			FROM sprint_tasks
		) AS ordered
		WHERE sprint_tasks.sprint_id = ordered.sprint_id
		  AND sprint_tasks.task_id = ordered.task_id
	`); err != nil {
		return fmt.Errorf("initializing task positions: %w", err)
	}

	return nil
}

// migrateV1_1_0_toV1_2_0 adds a partial unique index that enforces at most one OPEN sprint.
// This prevents TOCTOU races between concurrent processes starting sprints simultaneously.
func migrateV1_1_0_toV1_2_0(tx *sql.Tx) error {
	_, err := tx.Exec(
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_one_open_sprint ON sprints(status) WHERE status = 'OPEN'`,
	)
	if err != nil {
		return fmt.Errorf("creating idx_one_open_sprint: %w", err)
	}
	return nil
}

// migrateV1_3_0_toV1_4_0 adds the max_tasks column to the sprints table.
// The column is optional (NULL by default) and enables sprint capacity management.
// Idempotent: the ADD COLUMN is guarded by columnExists, so re-applying the
// migration on a database that already has the column is a no-op (not an error).
func migrateV1_3_0_toV1_4_0(tx *sql.Tx) error {
	exists, err := columnExists(tx, "sprints", "max_tasks")
	if err != nil {
		return err
	}
	if exists {
		return nil
	}
	if _, err := tx.Exec(`ALTER TABLE sprints ADD COLUMN max_tasks INTEGER`); err != nil {
		return fmt.Errorf("adding max_tasks column: %w", err)
	}
	return nil
}

// migrateV1_4_0_toV1_5_0 adds the parent_task_id column and its index to the tasks table.
// The column is optional (NULL by default) and enables sub-task hierarchy.
// Idempotent: the ADD COLUMN is guarded by columnExists and the index uses
// CREATE INDEX IF NOT EXISTS, so re-applying the migration is a no-op.
func migrateV1_4_0_toV1_5_0(tx *sql.Tx) error {
	exists, err := columnExists(tx, "tasks", "parent_task_id")
	if err != nil {
		return err
	}
	if !exists {
		if _, err := tx.Exec(
			`ALTER TABLE tasks ADD COLUMN parent_task_id INTEGER REFERENCES tasks(id)`,
		); err != nil {
			return fmt.Errorf("adding parent_task_id column: %w", err)
		}
	}

	if _, err := tx.Exec(
		`CREATE INDEX IF NOT EXISTS idx_tasks_parent_task_id ON tasks(parent_task_id)`,
	); err != nil {
		return fmt.Errorf("creating idx_tasks_parent_task_id: %w", err)
	}

	return nil
}

// migrateV1_5_0_toV1_6_0 creates the task_dependencies table for blocking relationships.
// The migration is idempotent: CREATE TABLE IF NOT EXISTS is a no-op if the table already exists.
func migrateV1_5_0_toV1_6_0(tx *sql.Tx) error {
	if _, err := tx.Exec(`
CREATE TABLE IF NOT EXISTS task_dependencies (
    task_id INTEGER NOT NULL,
    depends_on_task_id INTEGER NOT NULL,
    PRIMARY KEY (task_id, depends_on_task_id),
    FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE,
    FOREIGN KEY (depends_on_task_id) REFERENCES tasks(id) ON DELETE CASCADE
)`); err != nil {
		return fmt.Errorf("creating task_dependencies table: %w", err)
	}

	if _, err := tx.Exec(
		`CREATE INDEX IF NOT EXISTS idx_task_deps_task_id ON task_dependencies(task_id)`,
	); err != nil {
		return fmt.Errorf("creating idx_task_deps_task_id: %w", err)
	}

	if _, err := tx.Exec(
		`CREATE INDEX IF NOT EXISTS idx_task_deps_depends_on ON task_dependencies(depends_on_task_id)`,
	); err != nil {
		return fmt.Errorf("creating idx_task_deps_depends_on: %w", err)
	}

	return nil
}

// migrateV1_6_0_toV1_7_0 adds the required title column to the sprints table and
// backfills existing rows with a deterministic title derived from the sprint id.
//
// SQLite cannot add a bare NOT NULL column to a populated table, so the column is
// added with DEFAULT ” and then every backfilled row receives the literal title
// 'Sprint ' || id. The backfill is restricted to rows whose title is still the
// empty-string default, so re-running the migration never clobbers a real title.
// Idempotent: the ADD COLUMN is guarded by columnExists, so re-applying the
// migration on a database that already has the column is a no-op (not an error).
func migrateV1_6_0_toV1_7_0(tx *sql.Tx) error {
	exists, err := columnExists(tx, "sprints", "title")
	if err != nil {
		return err
	}
	if !exists {
		if _, err := tx.Exec(
			`ALTER TABLE sprints ADD COLUMN title TEXT NOT NULL DEFAULT '' CHECK(length(title) <= 255)`,
		); err != nil {
			return fmt.Errorf("adding title column: %w", err)
		}
	}

	// Backfill only rows still holding the empty-string default so a second
	// apply does not overwrite titles set after the first migration.
	if _, err := tx.Exec(
		`UPDATE sprints SET title = 'Sprint ' || id WHERE title = ''`,
	); err != nil {
		return fmt.Errorf("backfilling sprint titles: %w", err)
	}

	return nil
}

// migrateV1_7_0_toV1_8_0 adds the required order_index column to the sprints
// table and backfills every existing sprint with a deterministic, collision-free
// execution order, so pre-existing sprints satisfy the NOT NULL, > 0, and
// uniqueness invariants before the unique index is created.
//
// SQLite cannot add a bare NOT NULL column to a populated table, so the column is
// added with a temporary DEFAULT 0 and then every row is overwritten with a
// unique positive value (1, 2, 3, ...) ordered by created_at ascending, then id
// ascending as the tie-breaker. The unique index is created only after the
// backfill, once every row holds a distinct positive value.
//
// Idempotent: the ADD COLUMN is guarded by columnExists; the backfill is a
// deterministic full-table assignment that yields the same result on every run;
// and the index creation uses CREATE UNIQUE INDEX IF NOT EXISTS. Re-applying the
// migration on an already-migrated database is therefore a no-op.
func migrateV1_7_0_toV1_8_0(tx *sql.Tx) error {
	exists, err := columnExists(tx, "sprints", "order_index")
	if err != nil {
		return err
	}
	if !exists {
		// Temporary DEFAULT 0 lets the ADD COLUMN succeed against existing rows
		// under NOT NULL; the backfill below overwrites every row with a unique
		// positive value before the unique index is created. The CHECK(order_index
		// > 0) constraint is intentionally NOT included on the ALTER: SQLite
		// evaluates a column CHECK against the DEFAULT for every existing row at
		// ADD COLUMN time, so a "> 0" CHECK with DEFAULT 0 would fail on a
		// populated table. The constraint lives in the fresh-schema CREATE TABLE
		// (SPEC/DATABASE.md § sprints Table); the > 0 invariant on migrated
		// databases is upheld by the deterministic positive backfill below and by
		// application-level validation on every write.
		if _, err := tx.Exec(
			`ALTER TABLE sprints ADD COLUMN order_index INTEGER NOT NULL DEFAULT 0`,
		); err != nil {
			return fmt.Errorf("adding order_index column: %w", err)
		}
	}

	// Backfill a deterministic, unique, positive execution order across all
	// sprints, ordered by created_at ascending, then id ascending as the
	// tie-breaker. The correlated count yields 1 for the earliest row and N for
	// the latest, so the result is always a dense 1..N sequence with no
	// collisions. Running it again is harmless: it recomputes the same values.
	if _, err := tx.Exec(`
		UPDATE sprints
		SET order_index = (
			SELECT COUNT(*)
			FROM sprints AS s2
			WHERE s2.created_at < sprints.created_at
			   OR (s2.created_at = sprints.created_at AND s2.id <= sprints.id)
		)
	`); err != nil {
		return fmt.Errorf("backfilling sprint order_index: %w", err)
	}

	// Create the unique index that enforces order uniqueness across the roadmap.
	if _, err := tx.Exec(
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_sprints_order ON sprints(order_index)`,
	); err != nil {
		return fmt.Errorf("creating idx_sprints_order: %w", err)
	}

	return nil
}

// migrateV1_8_0_toV1_9_0 creates the two comment tables, task_comments and
// sprint_comments, and the one index each of them needs (SPEC/VERSION.md
// § Migration 1.8.0 → 1.9.0).
//
// The migration adds no column to any existing table, so the columnExists guard
// used by every ALTER TABLE ADD COLUMN migration does not apply here: every
// statement carries IF NOT EXISTS and is therefore inherently idempotent.
//
// There is no backfill. Comments are new data with no pre-existing source, so an
// already-populated database migrates to two empty tables and every existing
// task and sprint simply has no comments until one is written.
//
// The DDL is deliberately a copy of the statements in CreateSchema rather than a
// shared constant: a migration is a historical record of the shape the schema had
// at one version, so it must not follow a later change to the fresh-schema
// definition. TestMigratedAndFreshCommentTablesAreIdentical asserts the two are
// identical today, which is what SPEC/VERSION.md § Migration 1.8.0 → 1.9.0
// guarantees; a future change to the comment tables belongs in a new migration,
// not in this one.
func migrateV1_8_0_toV1_9_0(tx *sql.Tx) error {
	if _, err := tx.Exec(`
CREATE TABLE IF NOT EXISTS task_comments (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    task_id INTEGER NOT NULL,               -- Owning task
    type TEXT NOT NULL CHECK(type IN ('FINDING', 'HYPOTHESIS', 'TEST', 'DECISION', 'PROGRESS', 'UPDATE', 'NOTE')),
    body TEXT NOT NULL CHECK(length(body) <= 4096),  -- Comment text, max 4096 chars
    created_at TEXT NOT NULL,               -- ISO 8601 UTC, set when the comment is created
    updated_at TEXT,                        -- ISO 8601 UTC, NULL until the comment is edited
    FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE
)`); err != nil {
		return fmt.Errorf("creating task_comments table: %w", err)
	}

	if _, err := tx.Exec(
		`CREATE INDEX IF NOT EXISTS idx_task_comments_task_created ON task_comments(task_id, created_at ASC)`,
	); err != nil {
		return fmt.Errorf("creating idx_task_comments_task_created: %w", err)
	}

	if _, err := tx.Exec(`
CREATE TABLE IF NOT EXISTS sprint_comments (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    sprint_id INTEGER NOT NULL,             -- Owning sprint
    type TEXT NOT NULL CHECK(type IN ('FINDING', 'DECISION', 'PROGRESS', 'UPDATE')),
    body TEXT NOT NULL CHECK(length(body) <= 4096),  -- Comment text, max 4096 chars
    created_at TEXT NOT NULL,               -- ISO 8601 UTC, set when the comment is created
    updated_at TEXT,                        -- ISO 8601 UTC, NULL until the comment is edited
    FOREIGN KEY (sprint_id) REFERENCES sprints(id) ON DELETE CASCADE
)`); err != nil {
		return fmt.Errorf("creating sprint_comments table: %w", err)
	}

	if _, err := tx.Exec(
		`CREATE INDEX IF NOT EXISTS idx_sprint_comments_sprint_created ON sprint_comments(sprint_id, created_at ASC)`,
	); err != nil {
		return fmt.Errorf("creating idx_sprint_comments_sprint_created: %w", err)
	}

	return nil
}

// migrateV1_2_0_toV1_3_0 adds the completion_summary column to the tasks table.
// The column is optional (NULL by default) and capped at 4096 characters.
// Idempotent: the ADD COLUMN is guarded by columnExists, so re-applying the
// migration on a database that already has the column is a no-op (not an error).
func migrateV1_2_0_toV1_3_0(tx *sql.Tx) error {
	exists, err := columnExists(tx, "tasks", "completion_summary")
	if err != nil {
		return err
	}
	if exists {
		return nil
	}
	if _, err := tx.Exec(
		`ALTER TABLE tasks ADD COLUMN completion_summary TEXT CHECK(completion_summary IS NULL OR length(completion_summary) <= 4096)`,
	); err != nil {
		return fmt.Errorf("adding completion_summary column: %w", err)
	}
	return nil
}

// migrateV1_9_0_toV1_10_0 drops the specialists column from the tasks table
// (SPEC/VERSION.md § Migration 1.9.0 → 1.10.0).
//
// THE MIGRATION DESTROYS DATA, AND THAT IS ITS PURPOSE. Every value stored in
// tasks.specialists is discarded and is not recoverable from the database
// afterwards. There is deliberately no backfill, no archive column, and no audit
// entry recording the discarded values: the change removes a field, and removing
// a field means removing what it held.
//
// A single ALTER TABLE … DROP COLUMN is sufficient and no table rebuild is
// required, because specialists is a plain nullable TEXT column: it is not a
// primary key or part of one, carries no UNIQUE constraint, is not indexed, is
// named in no CHECK constraint and in no partial index, is used by no foreign key
// and by no generated column, and appears in no view and in no trigger. Every
// other column keeps its values, its CHECK constraint and its DEFAULT clause, and
// the table's indexes and its parent_task_id self-reference survive the drop
// (SPEC/DATABASE.md § Migration Idempotency (ALTER TABLE DROP COLUMN)).
//
// Idempotent: the DROP COLUMN is guarded by columnExists read in the opposite
// sense to the ADD COLUMN migrations — the statement runs only WHILE THE COLUMN
// IS STILL PRESENT. Without the guard a second apply raises "no such column:
// \"specialists\"" and the whole migration set fails.
//
// The audit log is NOT rewritten. Rows whose operation is TASK_ASSIGN or
// TASK_UNASSIGN are retained untouched: audit.operation carries no CHECK, so
// they need no schema accommodation, and a roadmap's recorded history stays
// complete (SPEC/DATABASE.md § audit Table).
func migrateV1_9_0_toV1_10_0(tx *sql.Tx) error {
	exists, err := columnExists(tx, "tasks", "specialists")
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}
	if _, err := tx.Exec(`ALTER TABLE tasks DROP COLUMN specialists`); err != nil {
		return fmt.Errorf("dropping specialists column: %w", err)
	}
	return nil
}

// migrateV1_10_0_toV1_11_0 adds the two commit-tracking columns, commit_open and
// commit_close, to the tasks table (SPEC/VERSION.md § Migration 1.10.0 → 1.11.0).
//
// Both are nullable TEXT columns carrying a git commit hash, and each takes the
// CHECK constraint specified in SPEC/DATABASE.md § Commit Hash Format Constraint
// WITH the column. SQLite accepts a CHECK clause on ADD COLUMN and the constraint
// is live on the migrated table immediately afterwards, so a migrated database
// and a fresh one end up with identical tasks tables;
// TestMigratedAndFreshTasksTablesAreIdentical is what stops the two copies of
// the DDL drifting apart.
//
// THERE IS NO BACKFILL, AND THERE CAN BE NONE. The two values record which commit
// a task was started from and which it was concluded at. Groadmap holds no record
// of either fact for work already done — it runs no git command and reads no
// repository — so nothing on disk could supply a truthful value for a task that
// reached DOING or COMPLETED before this migration. Every existing task therefore
// migrates with NULL in both columns and keeps them until its next transition
// into DOING or COMPLETED supplies a value. That is also why the columns are
// nullable even though the CLI makes them mandatory on those transitions: the
// mandatory rule governs the transition, not the column.
//
// SQLite does not re-validate existing rows when a column is added, and it does
// not need to here: every existing row receives NULL, and NULL satisfies both
// CHECKs.
//
// Idempotent: each ADD COLUMN is guarded INDEPENDENTLY by its own columnExists
// check, so re-running the migration is a no-op rather than a "duplicate column
// name" error, and a database that somehow carries one column and not the other
// is brought to the full shape.
//
// No index is created on either column. Neither is a filter, a sort key or a
// join key for any query in SPEC/DATABASE.md § Main SQL Queries: both are read as
// part of the Task object and are never searched, so an index would cost write
// time on every status change and buy nothing.
func migrateV1_10_0_toV1_11_0(tx *sql.Tx) error {
	for _, column := range []struct {
		name string
		ddl  string
	}{
		{
			name: "commit_open",
			ddl:  `ALTER TABLE tasks ADD COLUMN commit_open TEXT CHECK(commit_open IS NULL OR (length(commit_open) BETWEEN 7 AND 64 AND commit_open NOT GLOB '*[^0-9a-f]*'))`,
		},
		{
			name: "commit_close",
			ddl:  `ALTER TABLE tasks ADD COLUMN commit_close TEXT CHECK(commit_close IS NULL OR (length(commit_close) BETWEEN 7 AND 64 AND commit_close NOT GLOB '*[^0-9a-f]*'))`,
		},
	} {
		exists, err := columnExists(tx, "tasks", column.name)
		if err != nil {
			return err
		}
		if exists {
			continue
		}
		if _, err := tx.Exec(column.ddl); err != nil {
			return fmt.Errorf("adding %s column: %w", column.name, err)
		}
	}
	return nil
}

// migrateV1_11_0_toV1_12_0 adds the two new columns of the audit table,
// related_entity_id and commit_hash, and reclassifies the legacy
// TASK_STATUS_CHANGE entries whose destination state the stored data determines
// beyond doubt (SPEC/VERSION.md § Migration 1.11.0 to 1.12.0).
//
// NO TABLE REBUILD. Both shape changes are new columns, and ALTER TABLE ADD
// COLUMN carries each column's CHECK with it, so nothing about an existing
// column changes: entity_type keeps its CHECK(entity_type IN ('TASK', 'SPRINT'))
// unaltered, entity_id keeps its definition, and no constraint is widened,
// narrowed, or added to a column that already exists. The migration is therefore
// two guarded ALTER TABLE statements and three UPDATE statements — no
// replacement table, no row copy, no drop, and no rename.
//
// The physical column order consequently differs between a migrated and a fresh
// database, and NOTHING MAY DEPEND ON IT. ADD COLUMN appends, so a migrated
// audit table ends `... entity_id, performed_at, related_entity_id,
// commit_hash`, while a fresh one ends `... entity_id, related_entity_id,
// commit_hash, performed_at`. The two are equivalent because every statement in
// this package names its columns explicitly and none uses SELECT * or positional
// binding. Reordering them would require the rebuild this migration refuses.
//
// NEITHER NEW COLUMN IS BACKFILLED, and there is no truthful backfill available
// for either. commit_hash records which commit a task was started from or
// concluded at, and Groadmap runs no git command and reads no repository; the
// two columns that could have supplied a value, tasks.commit_open and
// tasks.commit_close, arrived only at 1.11.0 and are NULL for every task older
// than it. related_entity_id records the counterpart entity of the operation
// that wrote the row, and a stored SPRINT_ADD_TASK row names its sprint and
// nothing else — sprint_tasks says which tasks are members NOW, which is a
// different question and cannot say which of them a given row was about.
//
// Idempotent: each ADD COLUMN is guarded INDEPENDENTLY by its own columnExists
// check, so re-running the migration is a no-op rather than a "duplicate column
// name" error, and a database that somehow carries one column and not the other
// is brought to the full shape. The three UPDATE statements are idempotent by
// construction: a row the first run rewrites no longer carries
// TASK_STATUS_CHANGE, so a second run matches nothing.
//
// No index is created on either column: neither is a filter, a sort key or a
// join key for any audit read — the read statement's predicates are operation,
// entity_type, entity_id and performed_at only — so an index would cost write
// time on every audited operation and buy nothing.
func migrateV1_11_0_toV1_12_0(tx *sql.Tx) error {
	for _, column := range []struct {
		name string
		ddl  string
	}{
		{
			name: "related_entity_id",
			ddl:  `ALTER TABLE audit ADD COLUMN related_entity_id INTEGER CHECK(related_entity_id IS NULL OR related_entity_id > 0)`,
		},
		{
			name: "commit_hash",
			ddl:  `ALTER TABLE audit ADD COLUMN commit_hash TEXT CHECK(commit_hash IS NULL OR (length(commit_hash) BETWEEN 7 AND 64 AND commit_hash NOT GLOB '*[^0-9a-f]*'))`,
		},
	} {
		exists, err := columnExists(tx, "audit", column.name)
		if err != nil {
			return err
		}
		if exists {
			continue
		}
		if _, err := tx.Exec(column.ddl); err != nil {
			return fmt.Errorf("adding audit.%s column: %w", column.name, err)
		}
	}

	for _, step := range reclassifyStatusChangeSteps {
		if _, err := tx.Exec(step.update); err != nil {
			return fmt.Errorf("reclassifying TASK_STATUS_CHANGE entries as %s: %w", step.operation, err)
		}
	}

	return nil
}

// migrateV1_12_0_toV1_13_0 tightens idx_sprint_tasks_order into a UNIQUE index,
// so that no two member tasks of one sprint can hold the same position and the
// sprint's planned execution order is total (SPEC/VERSION.md § Migration 1.12.0
// → 1.13.0; SPEC/DATABASE.md § Position Uniqueness Within a Sprint).
//
// It follows the sequence SPEC/DATABASE.md § Introducing a Uniqueness Constraint
// over Existing Rows requires, and the reason the two steps are ordered this way
// is that CREATE UNIQUE INDEX validates every existing row at creation time:
//
//  1. Repair the existing rows FIRST, while no unique index is in force, so the
//     repair's own intermediate states cannot violate one.
//  2. Then replace the non-unique index with its unique form under the same
//     name, so the schema ends with exactly ONE index over (sprint_id, position)
//     serving both the ordering reads and the constraint.
//
// Both steps run inside the single transaction runMigration opens, which is what
// makes step 2 safe to fail: the repair is rolled back with it and
// _metadata.schema_version keeps its previous value, leaving the database exactly
// as it was. The migration NEVER deletes a sprint_tasks row to make the index
// succeed — a duplicate position is an ambiguous order, not a redundant
// membership, so both tasks are genuine members and both must survive.
//
// Idempotent: the repair assigns each row the rank it already holds on a database
// that is already dense and distinct, and the index step is DROP … IF EXISTS
// followed by CREATE … IF NOT EXISTS. Re-applying the migration is a no-op.
func migrateV1_12_0_toV1_13_0(tx *sql.Tx) error {
	// Step 0 — complete a schema the release recorded wrongly. The v1.0.0
	// release created new databases recording schema version 1.2.0 with neither
	// the sprint_tasks.position column of 1.1.0 nor the idx_one_open_sprint
	// index of 1.2.0, so the two migrations that add them never ran on such a
	// database, and this one — the first whose statements read position —
	// failed with "no such column: position". Both are applied here first. Each
	// is idempotent and changes nothing on a database that already carries its
	// effects, which is every database that did not come from that release; on
	// one that did, the positions are initialised by the order the tasks were
	// added in, which is the only order such a database ever had
	// (SPEC/VERSION.md § Migration Chain Guarantee).
	if err := migrateV1_0_0_toV1_1_0(tx); err != nil {
		return err
	}
	if err := migrateV1_1_0_toV1_2_0(tx); err != nil {
		return err
	}

	// Step 1 — repair. Renumber every sprint's positions to a dense 0..N-1 run.
	//
	// The ranking is computed in a SUBQUERY that is evaluated as a unit and
	// joined to the target, NOT by a correlated count over the table being
	// written. SQLite applies an UPDATE row by row and a correlated subquery in
	// the SET clause observes rows the same statement has already rewritten, so
	// ranking by the very column being written is wrong: measured against the
	// pinned driver on the input (t10@0, t11@0, t12@1, t13@1) the correlated form
	// left t12 and t13 BOTH at 2, trading one collision for another. This is the
	// form migration 1.1.0 already uses (SPEC/DATABASE.md § Introducing a
	// Uniqueness Constraint over Existing Rows, The repair must not read its own
	// writes).
	//
	// The ordering keys are what make the repair honest. position ASC keeps the
	// order the roadmap's owner planned and task_id ASC breaks precisely the ties
	// that are the rows in violation. Ranking by added_at would also produce a
	// valid dense run while silently replacing the planned order with the order
	// the tasks happened to be added in, which is data loss dressed up as a
	// repair — so it is deliberately NOT used here, even though the 1.1.0
	// migration ranks by added_at (there, no position existed yet to preserve).
	//
	// The repair is unconditional rather than guarded by a duplicate count: a
	// database that already satisfies the constraint and is already dense
	// receives the value each row already holds, a database with gaps has them
	// closed, and a database with duplicates has them separated. A measurement of
	// one database establishes nothing about anyone else's, which is why the
	// repair always runs.
	if _, err := tx.Exec(`
		UPDATE sprint_tasks
		SET position = ranked.new_pos
		FROM (
			SELECT sprint_id, task_id,
			       ROW_NUMBER() OVER (
			           PARTITION BY sprint_id
			           ORDER BY position ASC, task_id ASC
			       ) - 1 AS new_pos
			FROM sprint_tasks
		) AS ranked
		WHERE sprint_tasks.sprint_id = ranked.sprint_id
		  AND sprint_tasks.task_id   = ranked.task_id
	`); err != nil {
		return fmt.Errorf("repairing sprint task positions: %w", err)
	}

	// Step 2 — tighten the index. idx_sprint_tasks_order already covers
	// (sprint_id, position ASC), so a separate unique index over the same pair
	// would be an exact duplicate. The existing index is dropped and recreated
	// under the same name as UNIQUE instead.
	if _, err := tx.Exec(`DROP INDEX IF EXISTS idx_sprint_tasks_order`); err != nil {
		return fmt.Errorf("dropping idx_sprint_tasks_order: %w", err)
	}
	if _, err := tx.Exec(
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_sprint_tasks_order ON sprint_tasks(sprint_id, position ASC)`,
	); err != nil {
		return fmt.Errorf("creating unique idx_sprint_tasks_order: %w", err)
	}

	return nil
}

// migrateV1_13_0_toV1_14_0 renumbers every sprint's task positions to the dense
// run 0..N-1, closing the gaps that four write paths left behind before they
// were taught to compact (SPEC/VERSION.md § Migration 1.13.0 → 1.14.0;
// SPEC/DATABASE.md § Position Density Within a Sprint).
//
// WHY A MIGRATION AND NOT A REPAIR OF ONE MACHINE. Teaching the write paths to
// compact stops new gaps; it does nothing about the ones already committed. The
// measured instance was a sprint holding 39 members at positions 0..36, 53 and
// 57, produced by the source side of `sprint move-tasks`, which re-parented rows
// away without repairing the run it left. A gap is not cosmetic there: `sprint
// move-to`, `sprint top` and `sprint bottom` decide whether they have work to do
// by comparing the moved task's STORED position against the TARGET RANK, so over
// a sparse run a real move is read as no move at all and still reported as a
// success. Every installation that ever ran one of the four paths carries the
// same damage, and only a migration reaches them.
//
// WHY THE UNIQUE INDEX COMES DOWN FIRST. This is the ONE structural difference
// from migration 1.13.0, which ran the same repair without touching any index:
// there the unique index did not exist yet, and here it already does. That
// matters, and it was measured rather than assumed. The repair is a single
// multi-row UPDATE, SQLite applies it row by row, checks the unique index as
// each row is written, and offers no deferred check; the order in which it
// visits the rows follows the physical layout, not the position order. Whenever
// the two disagree, a row moving DOWN can land on a value a row not yet
// rewritten still holds. Against the pinned driver, a sprint holding positions
// 0, 2 and 5 whose rows sit in the reverse physical order failed with
// "UNIQUE constraint failed: sprint_tasks.sprint_id, sprint_tasks.position",
// leaving the run untouched; the same three rows in ascending physical order
// succeeded. A migration that only works when the rows happen to be laid out
// conveniently is not a migration, so the index is dropped for the duration of
// the repair — which is exactly the sequence SPEC/DATABASE.md § Introducing a
// Uniqueness Constraint over Existing Rows requires, and exactly the reason it
// gives for it: with no unique index in force, the intermediate states of the
// repair cannot violate one.
//
// Re-creating the index at the end is also what makes this migration FAIL
// CLOSED. CREATE UNIQUE INDEX validates every existing row, so if the repair
// ever left two members of one sprint sharing a position, the statement fails,
// the single transaction runMigration opened is rolled back, the repair is undone
// with it, and _metadata.schema_version keeps its previous value. The database is
// left exactly as it was. The migration NEVER deletes a sprint_tasks row to make
// the index succeed.
//
// The repair statement is transcribed rather than shared with
// migrateV1_12_0_toV1_13_0, which runs the same SQL. A migration is a frozen
// historical artefact: two of them reading one constant means a future edit to
// either silently rewrites the other's recorded behaviour on databases that have
// already applied it.
//
// Idempotent: on a sprint whose positions are already dense the UPDATE assigns
// every row the value it already holds, and the index step is DROP … IF EXISTS
// followed by CREATE … IF NOT EXISTS. Re-applying the migration is a no-op.
func migrateV1_13_0_toV1_14_0(tx *sql.Tx) error {
	// Step 1 — take the unique ordering index down for the duration of the
	// repair. IF EXISTS rather than a bare DROP, because a database that has
	// already been through this migration once is a database this must not fail
	// on.
	if _, err := tx.Exec(`DROP INDEX IF EXISTS idx_sprint_tasks_order`); err != nil {
		return fmt.Errorf("dropping idx_sprint_tasks_order: %w", err)
	}

	// Step 2 — repair. Renumber every sprint's positions to a dense 0..N-1 run.
	//
	// The ranking is computed in a SUBQUERY that is evaluated as a unit and
	// joined to the target, NOT by a correlated count over the table being
	// written: SQLite applies an UPDATE row by row, and a correlated subquery in
	// the SET clause observes rows the same statement has already rewritten, so
	// ranking by the very column being written is wrong (SPEC/DATABASE.md
	// § Introducing a Uniqueness Constraint over Existing Rows, The repair must
	// not read its own writes).
	//
	// The ordering keys are what make the repair honest. position ASC keeps the
	// order the roadmap's owner planned — this migration changes the VALUES a
	// sprint's members hold and never their SEQUENCE — and task_id ASC breaks
	// ties deterministically. Ranking by added_at would also produce a valid
	// dense run while silently replacing the planned order with the order the
	// tasks happened to be added in, which is data loss dressed up as a repair,
	// so it is deliberately NOT used.
	//
	// The repair is unconditional rather than guarded by a gap count: a database
	// that is already dense receives the value each row already holds. A
	// measurement of one database establishes nothing about anyone else's, which
	// is why the repair always runs.
	if _, err := tx.Exec(`
		UPDATE sprint_tasks
		SET position = ranked.new_pos
		FROM (
			SELECT sprint_id, task_id,
			       ROW_NUMBER() OVER (
			           PARTITION BY sprint_id
			           ORDER BY position ASC, task_id ASC
			       ) - 1 AS new_pos
			FROM sprint_tasks
		) AS ranked
		WHERE sprint_tasks.sprint_id = ranked.sprint_id
		  AND sprint_tasks.task_id   = ranked.task_id
	`); err != nil {
		return fmt.Errorf("densifying sprint task positions: %w", err)
	}

	// Step 3 — put the constraint back, under the same name and over the same
	// pair of columns, so the schema ends with exactly ONE index there serving
	// both the ordering reads and the uniqueness constraint.
	if _, err := tx.Exec(
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_sprint_tasks_order ON sprint_tasks(sprint_id, position ASC)`,
	); err != nil {
		return fmt.Errorf("recreating unique idx_sprint_tasks_order: %w", err)
	}

	return nil
}

// migrateV1_14_0_toV1_15_0 replaces the index set of the tasks, sprint_tasks,
// audit and task_dependencies tables with the one SPEC/DATABASE.md § DDL - Table
// Creation declares (SPEC/VERSION.md § Migration 1.14.0 → 1.15.0; the reasons
// for each index are in SPEC/DATABASE.md § Index Design Rationale).
//
// Six indexes are dropped because each duplicates another index, a leading
// prefix of one, or the implicit index of a constraint, and so costs write time
// on every row change while serving no lookup the longer index does not. Four
// are recreated under the same name with the ordering columns of the reads they
// serve appended, so those reads need no sort step. One is added for the
// severity ordering of the task listing.
//
// Only index definitions change: no column is added, no table is rebuilt, and no
// row is touched. The statements are transcribed from the SPEC rather than
// shared with CreateSchema, because a migration is a frozen historical artefact
// (see migrateV1_13_0_toV1_14_0).
//
// Idempotent: every drop is guarded by IF EXISTS and every creation by IF NOT
// EXISTS, and a recreated index is dropped and created again with the same
// definition, so re-applying the migration is a no-op in effect.
func migrateV1_14_0_toV1_15_0(tx *sql.Tx) error {
	for _, step := range indexSet1150Steps {
		if _, err := tx.Exec(step); err != nil {
			return fmt.Errorf("replacing the index set (%s): %w", step, err)
		}
	}
	return nil
}

// indexSet1150Steps are the statements of migration 1.14.0 → 1.15.0, in the
// order SPEC/VERSION.md gives them.
var indexSet1150Steps = []string{
	// 1. Drop the indexes that duplicate another index or a prefix of one.
	`DROP INDEX IF EXISTS idx_tasks_status`,         // prefix of idx_tasks_status_priority
	`DROP INDEX IF EXISTS idx_tasks_priority`,       // prefix of idx_tasks_priority_created
	`DROP INDEX IF EXISTS idx_sprint_tasks_task_id`, // duplicate of the UNIQUE(task_id) index
	`DROP INDEX IF EXISTS idx_sprint_tasks_lookup`,  // duplicate of the PRIMARY KEY index
	`DROP INDEX IF EXISTS idx_task_deps_task_id`,    // prefix of the PRIMARY KEY index
	`DROP INDEX IF EXISTS idx_audit_performed_at`,   // duplicate of idx_audit_date

	// 2. Recreate four indexes under the same name, with the ordering columns appended.
	`DROP INDEX IF EXISTS idx_tasks_status_priority`,
	`CREATE INDEX IF NOT EXISTS idx_tasks_status_priority ON tasks(status, priority DESC, created_at ASC)`,
	`DROP INDEX IF EXISTS idx_tasks_type`,
	`CREATE INDEX IF NOT EXISTS idx_tasks_type ON tasks(type, priority DESC, created_at ASC)`,
	`DROP INDEX IF EXISTS idx_audit_entity`,
	`CREATE INDEX IF NOT EXISTS idx_audit_entity ON audit(entity_type, entity_id, performed_at DESC)`,
	`DROP INDEX IF EXISTS idx_audit_operation`,
	`CREATE INDEX IF NOT EXISTS idx_audit_operation ON audit(operation, performed_at DESC, entity_type)`,

	// 3. Add the index of the severity ordering.
	`CREATE INDEX IF NOT EXISTS idx_tasks_severity_priority ON tasks(severity DESC, priority DESC, created_at ASC)`,
}

// reclassifyStatusChangeSteps rewrites the operation of a legacy
// TASK_STATUS_CHANGE entry to the destination-specific operation ONLY WHERE THE
// STORED DATA DETERMINES THAT DESTINATION BY EXACT EQUALITY (SPEC/VERSION.md
// § Migration 1.11.0 to 1.12.0, Reclassifying TASK_STATUS_CHANGE). The rule has
// no tolerance window, no nearest-match, and no ordering heuristic, and the
// statements are transcribed from that section rather than generated, because
// the specification's SQL is the contract.
//
// An entry is reclassified when its performed_at is exactly equal to exactly one
// of the owning task's three lifecycle timestamps. It keeps TASK_STATUS_CHANGE
// when its performed_at matches none of them (a transition to BACKLOG stamps no
// timestamp, and a reopening clears the ones that would have matched), when it
// matches more than one (two transitions recorded at the same instant leave no
// evidence of which one the entry recorded), and when the task named by
// entity_id no longer exists (a deleted task takes its timestamps with it).
//
// WHAT THE STATEMENTS DELIBERATELY DO NOT DO:
//
//   - They do not infer. Choosing the nearest timestamp, ordering the entries and
//     assigning destinations by position, or reading a task's current status to
//     guess the destination would each write a fact the database does not hold.
//   - They do not touch TASK_UPDATE or SPRINT_UPDATE, whose entries record a
//     field edit that stamps no timestamp anywhere, nor SPRINT_MOVE_TASK, whose
//     entries name one sprint and no task. The `operation = 'TASK_STATUS_CHANGE'`
//     predicate is what excludes them, and the `entity_type = 'TASK'` predicate
//     keeps a sprint-scoped entry out even if its entity_id collided with a task
//     id.
//   - They delete and renumber nothing. No DELETE, no id rewrite, no compaction:
//     afterwards the table holds exactly the entries it held before, with the
//     same id and performed_at values, and only some operation values changed.
//   - They write no audit entry of their own. A migration is not a roadmap
//     operation.
//
// The three are independent of each other and of their order: the exclusion
// clauses make their WHERE conditions mutually exclusive, so no entry can satisfy
// two of them. `t.started_at = audit.performed_at` is false when t.started_at is
// NULL, because a comparison with NULL yields NULL rather than true, so the NULL
// cases need no extra guard on the matched timestamp — only on the two excluded
// ones.
var reclassifyStatusChangeSteps = []struct {
	operation string
	update    string
}{
	{
		operation: "TASK_STATUS_DOING",
		update: `
UPDATE audit
SET operation = 'TASK_STATUS_DOING'
WHERE operation = 'TASK_STATUS_CHANGE'
  AND entity_type = 'TASK'
  AND EXISTS (
      SELECT 1 FROM tasks t
      WHERE t.id = audit.entity_id
        AND t.started_at = audit.performed_at
        AND (t.tested_at IS NULL OR t.tested_at <> audit.performed_at)
        AND (t.closed_at IS NULL OR t.closed_at <> audit.performed_at)
  )`,
	},
	{
		operation: "TASK_STATUS_TESTING",
		update: `
UPDATE audit
SET operation = 'TASK_STATUS_TESTING'
WHERE operation = 'TASK_STATUS_CHANGE'
  AND entity_type = 'TASK'
  AND EXISTS (
      SELECT 1 FROM tasks t
      WHERE t.id = audit.entity_id
        AND t.tested_at = audit.performed_at
        AND (t.started_at IS NULL OR t.started_at <> audit.performed_at)
        AND (t.closed_at IS NULL OR t.closed_at <> audit.performed_at)
  )`,
	},
	{
		operation: "TASK_STATUS_COMPLETED",
		update: `
UPDATE audit
SET operation = 'TASK_STATUS_COMPLETED'
WHERE operation = 'TASK_STATUS_CHANGE'
  AND entity_type = 'TASK'
  AND EXISTS (
      SELECT 1 FROM tasks t
      WHERE t.id = audit.entity_id
        AND t.closed_at = audit.performed_at
        AND (t.started_at IS NULL OR t.started_at <> audit.performed_at)
        AND (t.tested_at IS NULL OR t.tested_at <> audit.performed_at)
  )`,
	},
}

// migrateV1_15_0_toV1_16_0 brings the existing rows under the sprint membership
// invariant, which application code enforces from this version on
// (SPEC/VERSION.md § Migration 1.15.0 → 1.16.0; SPEC/DATABASE.md § Sprint
// Membership Invariant Enforcement).
//
// Before 1.16.0 neither half of the invariant was enforced. Three commands left
// a sprint member in BACKLOG status — `task stat <ids> BACKLOG` from SPRINT and
// from COMPLETED, and `task reopen` from COMPLETED — and data written outside
// the rules may hold an active task outside every sprint. The two repairs undo
// both, each writing one audit entry per task it repairs BEFORE the status
// change it records, so the statement that selects the tasks to record reads
// rows the repair has not yet rewritten:
//
//   - Repair A returns every SPRINT, DOING or TESTING task that has no
//     sprint_tasks row to BACKLOG, clearing what removal from a sprint clears
//     and keeping commit_open, with one TASK_STATUS_BACKLOG entry naming no
//     sprint.
//   - Repair B sets every sprint member found in BACKLOG to SPRINT, keeping its
//     membership row and position, with one TASK_STATUS_SPRINT entry naming its
//     sprint.
//
// The two touch disjoint sets — A only non-members, B only members — so
// neither creates a violation the other must repair. The sprint membership
// guard is then applied to every task of the roadmap, and a violation it finds
// fails the migration, which rolls every step back, the audit entries included.
//
// The migration adds no table, column, index or trigger: business rules are
// enforced by application code (SPEC/DATABASE.md § Business Rules Are Enforced
// by Application Code). The statements are transcribed from the SPEC, as every
// migration's are.
//
// Idempotent: once both repairs have run, no statement selects anything, so a
// second application writes no row and no audit entry, and the guard finds
// nothing.
func migrateV1_15_0_toV1_16_0(tx *sql.Tx) error {
	// One timestamp for the whole migration, the moment it runs.
	now := utils.NowISO8601()
	for _, step := range membershipRepair1160Steps {
		var err error
		if step.stamped {
			_, err = tx.Exec(step.statement, now)
		} else {
			_, err = tx.Exec(step.statement)
		}
		if err != nil {
			return fmt.Errorf("repairing the sprint membership invariant (%s): %w", step.name, err)
		}
	}

	// Step 3: the guard over every task of the roadmap.
	ids, err := allTaskIDsTx(tx)
	if err != nil {
		return fmt.Errorf("reading the tasks to verify: %w", err)
	}
	return CheckSprintMembershipTx(tx, ids)
}

// membershipRepair1160Steps are the statements of migration 1.15.0 → 1.16.0, in
// the order SPEC/VERSION.md gives them. A stamped step binds the migration's one
// performed_at timestamp.
var membershipRepair1160Steps = []struct {
	name      string
	statement string
	stamped   bool
}{
	{
		name:    "A1, record the active tasks outside every sprint",
		stamped: true,
		statement: `INSERT INTO audit (operation, entity_type, entity_id, related_entity_id, commit_hash, performed_at)
SELECT 'TASK_STATUS_BACKLOG', 'TASK', t.id, NULL, NULL, ?
FROM tasks t
WHERE t.status IN ('SPRINT', 'DOING', 'TESTING')
  AND NOT EXISTS (SELECT 1 FROM sprint_tasks st WHERE st.task_id = t.id)
ORDER BY t.id ASC`,
	},
	{
		name: "A2, return the active tasks outside every sprint to BACKLOG",
		statement: `UPDATE tasks
SET status = 'BACKLOG', started_at = NULL, tested_at = NULL, closed_at = NULL,
    completion_summary = NULL, commit_close = NULL
WHERE status IN ('SPRINT', 'DOING', 'TESTING')
  AND id NOT IN (SELECT task_id FROM sprint_tasks)`,
	},
	{
		name:    "1, record the sprint members in BACKLOG",
		stamped: true,
		statement: `INSERT INTO audit (operation, entity_type, entity_id, related_entity_id, commit_hash, performed_at)
SELECT 'TASK_STATUS_SPRINT', 'TASK', st.task_id, st.sprint_id, NULL, ?
FROM sprint_tasks st
JOIN tasks t ON t.id = st.task_id
WHERE t.status = 'BACKLOG'
ORDER BY st.task_id ASC`,
	},
	{
		name: "2, set the sprint members in BACKLOG to SPRINT",
		statement: `UPDATE tasks SET status = 'SPRINT'
WHERE status = 'BACKLOG' AND id IN (SELECT task_id FROM sprint_tasks)`,
	},
}

// migrateV1_16_0_toV1_17_0 drops idx_sprints_created_at, the index on
// sprints(created_at), which serves no statement the application issues
// (SPEC/VERSION.md § Migration 1.16.0 → 1.17.0; SPEC/DATABASE.md § Index Design
// Rationale). A database created at 1.17.0 never holds it, so the drop brings
// every existing database to the index set a fresh one is created with.
//
// The migration drops one index and does nothing else: it adds no table,
// column, index or trigger, rebuilds no table and changes no row.
//
// Idempotent: the drop is guarded by IF EXISTS, so a second application finds
// nothing to drop and raises no error.
func migrateV1_16_0_toV1_17_0(tx *sql.Tx) error {
	if _, err := tx.Exec(`DROP INDEX IF EXISTS idx_sprints_created_at`); err != nil {
		return fmt.Errorf("dropping idx_sprints_created_at: %w", err)
	}
	return nil
}

// migrateV1_17_0_toV1_18_0 raises the cap of tasks.functional_requirements,
// tasks.technical_requirements, tasks.acceptance_criteria,
// tasks.completion_summary, task_comments.body and sprint_comments.body from
// 4096 to 16384 characters (SPEC/VERSION.md § Migration 1.17.0 → 1.18.0).
//
// SQLite cannot change the CHECK constraint of an existing column, so the
// migration rebuilds the three tables by SPEC/DATABASE.md § Table Rebuild
// Procedure, steps 4 to 9 for each: create <table>_new with the 1.18.0
// definition, copy every row naming every column, carry the AUTOINCREMENT
// counter over exactly, drop the original, rename the replacement, and recreate
// the indexes. It is registered with RebuildsTables, so the runner holds a
// dedicated connection with foreign-key enforcement off around its transaction
// and runs PRAGMA foreign_key_check before the commit; with enforcement on,
// dropping tasks would cascade into sprint_tasks, task_dependencies and
// task_comments.
//
// The migration changes no value, adds no table, column or trigger, and leaves
// every rebuilt table with the column order of its fresh definition. The
// statements are transcribed from the SPEC and frozen at the 1.18.0
// definitions: a later schema change adds a migration of its own.
//
// Idempotent in effect: rebuilding a table that already has the 1.18.0
// definition yields the same rows, ids, counters, definitions and indexes, and
// the one transaction leaves no <table>_new behind on failure.
func migrateV1_17_0_toV1_18_0(tx *sql.Tx) error {
	for _, step := range rebuild1180Steps {
		if _, err := tx.Exec(step.statement); err != nil {
			return fmt.Errorf("%s: %w", step.name, err)
		}
	}
	return nil
}

// rebuild1180Steps are the statements of migration 1.17.0 → 1.18.0, in the
// order SPEC/VERSION.md gives them. A step's name is the <step> of the failure
// line SPEC/DATABASE.md § The failure surface publishes.
var rebuild1180Steps = []struct {
	name      string
	statement string
}{
	{name: "creating tasks_new", statement: `CREATE TABLE tasks_new (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    title TEXT NOT NULL CHECK(length(title) <= 255),
    status TEXT NOT NULL DEFAULT 'BACKLOG' CHECK(status IN ('BACKLOG', 'SPRINT', 'DOING', 'TESTING', 'COMPLETED')),
    type TEXT NOT NULL DEFAULT 'TASK' CHECK(type IN ('USER_STORY', 'TASK', 'BUG', 'SUB_TASK', 'EPIC', 'REFACTOR', 'CHORE', 'SPIKE', 'DESIGN_UX', 'IMPROVEMENT')),
    functional_requirements TEXT NOT NULL CHECK(length(functional_requirements) <= 16384),
    technical_requirements TEXT NOT NULL CHECK(length(technical_requirements) <= 16384),
    acceptance_criteria TEXT NOT NULL CHECK(length(acceptance_criteria) <= 16384),
    created_at TEXT NOT NULL,
    started_at TEXT,
    tested_at TEXT,
    closed_at TEXT,
    completion_summary TEXT CHECK(completion_summary IS NULL OR length(completion_summary) <= 16384),
    commit_open TEXT CHECK(commit_open IS NULL OR (length(commit_open) BETWEEN 7 AND 64 AND commit_open NOT GLOB '*[^0-9a-f]*')),
    commit_close TEXT CHECK(commit_close IS NULL OR (length(commit_close) BETWEEN 7 AND 64 AND commit_close NOT GLOB '*[^0-9a-f]*')),
    parent_task_id INTEGER REFERENCES tasks(id),
    priority INTEGER NOT NULL DEFAULT 0 CHECK(priority >= 0 AND priority <= 9),
    severity INTEGER NOT NULL DEFAULT 0 CHECK(severity >= 0 AND severity <= 9)
)`},
	{name: "copying the rows of tasks", statement: `INSERT INTO tasks_new (id, title, status, type, functional_requirements, technical_requirements,
    acceptance_criteria, created_at, started_at, tested_at, closed_at, completion_summary,
    commit_open, commit_close, parent_task_id, priority, severity)
SELECT id, title, status, type, functional_requirements, technical_requirements,
    acceptance_criteria, created_at, started_at, tested_at, closed_at, completion_summary,
    commit_open, commit_close, parent_task_id, priority, severity
FROM tasks`},
	{name: "clearing the counter of tasks_new", statement: `DELETE FROM sqlite_sequence WHERE name = 'tasks_new'`},
	{name: "carrying the counter of tasks over", statement: `INSERT INTO sqlite_sequence (name, seq) SELECT 'tasks_new', seq FROM sqlite_sequence WHERE name = 'tasks'`},
	{name: "dropping tasks", statement: `DROP TABLE tasks`},
	{name: "renaming tasks_new to tasks", statement: `ALTER TABLE tasks_new RENAME TO tasks`},
	{name: "creating idx_tasks_created_at", statement: `CREATE INDEX idx_tasks_created_at ON tasks(created_at)`},
	{name: "creating idx_tasks_status_priority", statement: `CREATE INDEX idx_tasks_status_priority ON tasks(status, priority DESC, created_at ASC)`},
	{name: "creating idx_tasks_type", statement: `CREATE INDEX idx_tasks_type ON tasks(type, priority DESC, created_at ASC)`},
	{name: "creating idx_tasks_priority_created", statement: `CREATE INDEX idx_tasks_priority_created ON tasks(priority DESC, created_at ASC)`},
	{name: "creating idx_tasks_severity_priority", statement: `CREATE INDEX idx_tasks_severity_priority ON tasks(severity DESC, priority DESC, created_at ASC)`},
	{name: "creating idx_tasks_parent_task_id", statement: `CREATE INDEX idx_tasks_parent_task_id ON tasks(parent_task_id)`},

	{name: "creating task_comments_new", statement: `CREATE TABLE task_comments_new (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    task_id INTEGER NOT NULL,
    type TEXT NOT NULL CHECK(type IN ('FINDING', 'HYPOTHESIS', 'TEST', 'DECISION', 'PROGRESS', 'UPDATE', 'NOTE')),
    body TEXT NOT NULL CHECK(length(body) <= 16384),
    created_at TEXT NOT NULL,
    updated_at TEXT,
    FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE
)`},
	{name: "copying the rows of task_comments", statement: `INSERT INTO task_comments_new (id, task_id, type, body, created_at, updated_at)
SELECT id, task_id, type, body, created_at, updated_at FROM task_comments`},
	{name: "clearing the counter of task_comments_new", statement: `DELETE FROM sqlite_sequence WHERE name = 'task_comments_new'`},
	{name: "carrying the counter of task_comments over", statement: `INSERT INTO sqlite_sequence (name, seq) SELECT 'task_comments_new', seq FROM sqlite_sequence WHERE name = 'task_comments'`},
	{name: "dropping task_comments", statement: `DROP TABLE task_comments`},
	{name: "renaming task_comments_new to task_comments", statement: `ALTER TABLE task_comments_new RENAME TO task_comments`},
	{name: "creating idx_task_comments_task_created", statement: `CREATE INDEX idx_task_comments_task_created ON task_comments(task_id, created_at ASC)`},

	{name: "creating sprint_comments_new", statement: `CREATE TABLE sprint_comments_new (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    sprint_id INTEGER NOT NULL,
    type TEXT NOT NULL CHECK(type IN ('FINDING', 'DECISION', 'PROGRESS', 'UPDATE')),
    body TEXT NOT NULL CHECK(length(body) <= 16384),
    created_at TEXT NOT NULL,
    updated_at TEXT,
    FOREIGN KEY (sprint_id) REFERENCES sprints(id) ON DELETE CASCADE
)`},
	{name: "copying the rows of sprint_comments", statement: `INSERT INTO sprint_comments_new (id, sprint_id, type, body, created_at, updated_at)
SELECT id, sprint_id, type, body, created_at, updated_at FROM sprint_comments`},
	{name: "clearing the counter of sprint_comments_new", statement: `DELETE FROM sqlite_sequence WHERE name = 'sprint_comments_new'`},
	{name: "carrying the counter of sprint_comments over", statement: `INSERT INTO sqlite_sequence (name, seq) SELECT 'sprint_comments_new', seq FROM sqlite_sequence WHERE name = 'sprint_comments'`},
	{name: "dropping sprint_comments", statement: `DROP TABLE sprint_comments`},
	{name: "renaming sprint_comments_new to sprint_comments", statement: `ALTER TABLE sprint_comments_new RENAME TO sprint_comments`},
	{name: "creating idx_sprint_comments_sprint_created", statement: `CREATE INDEX idx_sprint_comments_sprint_created ON sprint_comments(sprint_id, created_at ASC)`},
}
