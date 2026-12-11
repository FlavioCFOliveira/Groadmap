package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// ==================== MIGRATION 1.17.0 -> 1.18.0 ====================
//
// The gates of SPEC/VERSION.md § Migration 1.17.0 → 1.18.0 (rmp task 681): the
// migration widens six free-text caps from 4096 to 16384 characters by
// rebuilding tasks, task_comments and sprint_comments under SPEC/DATABASE.md §
// Table Rebuild Procedure, on a dedicated connection with foreign-key
// enforcement off, and changes no row, id, counter, index or foreign key.
//
// The fixture is the real 1.17.0 database of the migration chain
// (testdata/migration_chain/schema-1.17.0.db, written by the binary that
// shipped schema 1.17.0), enriched on a copy so that each rebuilt table's
// AUTOINCREMENT counter is above its largest id: the rows holding the highest
// ids were deleted, which is the case a rebuild that let the copy reset the
// counter would get wrong.

const (
	// The counters the enrichment leaves behind: rows with these ids were
	// inserted and then deleted, so each is above the table's largest id.
	fieldCapsTaskSeq          = 900
	fieldCapsTaskCommentSeq   = 700
	fieldCapsSprintCommentSeq = 500

	fieldCapsTS = "2026-11-20T10:15:00.000Z"
)

// rebuiltIn1180 are the tables migration 1.18.0 rebuilds.
var rebuiltIn1180 = []string{"tasks", "task_comments", "sprint_comments"}

// writableFixture opens path with the production read-write DSN on a pool of
// one connection, so a connection-scoped PRAGMA a test issues holds for every
// later statement.
func writableFixture(t *testing.T, path string) *sql.DB {
	t.Helper()
	conn, err := sql.Open("sqlite", dsnFor(path, false))
	if err != nil {
		t.Fatal(err)
	}
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// execAll runs each statement on conn, failing the test on the first error.
func execAll(t *testing.T, conn *sql.DB, statements ...string) {
	t.Helper()
	for _, s := range statements {
		if _, err := conn.Exec(s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
}

// prepareFieldCaps1170 installs a copy of the 1.17.0 fixture as the project.db
// of chainRoadmap under a fresh HOME and enriches it: one more sprint comment
// that stays, and, in each rebuilt table, a row with a high id that is then
// deleted. It returns the copy's path, with every connection to it closed.
func prepareFieldCaps1170(t *testing.T) string {
	t.Helper()
	path := installFixture(t, "1.17.0")
	conn := writableFixture(t, path)
	execAll(t, conn,
		`INSERT INTO sprint_comments (sprint_id, type, body, created_at)
		 SELECT MIN(id), 'FINDING', 'The acquirer settles card-present batches a day later than e-commerce ones.', '`+fieldCapsTS+`' FROM sprints`,
		fmt.Sprintf(`INSERT INTO tasks (id, title, functional_requirements, technical_requirements, acceptance_criteria, created_at)
		 VALUES (%d, 'Archive the 2025 settlement statements', 'Statements older than a year move to cold storage.',
		 'Copy each statement to the archive bucket, then delete it from the hot store.', 'No statement is reachable from the hot store after archival.', '%s')`,
			fieldCapsTaskSeq, fieldCapsTS),
		fmt.Sprintf(`INSERT INTO task_comments (id, task_id, type, body, created_at)
		 VALUES (%d, %d, 'DECISION', 'Archival is deferred until the retention policy is signed off.', '%s')`,
			fieldCapsTaskCommentSeq, fieldCapsTaskSeq, fieldCapsTS),
		fmt.Sprintf(`INSERT INTO sprint_comments (id, sprint_id, type, body, created_at)
		 SELECT %d, MIN(id), 'UPDATE', 'Archival moved out of this sprint.', '%s' FROM sprints`,
			fieldCapsSprintCommentSeq, fieldCapsTS),
		// Deleting the task cascades to its comment: enforcement is on here.
		fmt.Sprintf(`DELETE FROM tasks WHERE id = %d`, fieldCapsTaskSeq),
		fmt.Sprintf(`DELETE FROM sprint_comments WHERE id = %d`, fieldCapsSprintCommentSeq),
	)

	for _, table := range []string{"tasks", "sprints", "sprint_tasks", "audit", "task_dependencies", "task_comments", "sprint_comments"} {
		var n int
		if err := conn.QueryRow(`SELECT COUNT(*) FROM "` + table + `"`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n == 0 {
			t.Fatalf("the enriched 1.17.0 fixture holds no row in %s; it tests nothing there", table)
		}
	}
	var version string
	if err := conn.QueryRow(`SELECT value FROM _metadata WHERE key = 'schema_version'`).Scan(&version); err != nil || version != "1.17.0" {
		t.Fatalf("the fixture records schema_version %q (%v), want 1.17.0", version, err)
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

// sequenceOf returns every row of sqlite_sequence, by table name.
func sequenceOf(t *testing.T, conn *sql.DB) map[string]int64 {
	t.Helper()
	rows, err := conn.Query(`SELECT name, seq FROM sqlite_sequence`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var name string
		var seq int64
		if err := rows.Scan(&name, &seq); err != nil {
			t.Fatal(err)
		}
		out[name] = seq
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// tableShapeOf renders a table's columns from PRAGMA table_xinfo (position,
// name, type, notnull, dflt_value, pk) and its foreign keys from
// PRAGMA foreign_key_list.
func tableShapeOf(t *testing.T, conn *sql.DB, table string) []string {
	t.Helper()
	var out []string
	cols, err := conn.Query(`SELECT cid, name, type, "notnull", IFNULL(dflt_value, '<null>'), pk FROM pragma_table_xinfo(?)`, table)
	if err != nil {
		t.Fatal(err)
	}
	for cols.Next() {
		var cid, notNull, pk int
		var name, typ, dflt string
		if err := cols.Scan(&cid, &name, &typ, &notNull, &dflt, &pk); err != nil {
			t.Fatal(err)
		}
		out = append(out, fmt.Sprintf("column %d %s %s notnull=%d default=%s pk=%d", cid, name, typ, notNull, dflt, pk))
	}
	if err := cols.Err(); err != nil {
		t.Fatal(err)
	}
	cols.Close()

	fks, err := conn.Query(`SELECT id, seq, "table", "from", IFNULL("to", '<null>'), on_update, on_delete, "match" FROM pragma_foreign_key_list(?) ORDER BY id, seq`, table)
	if err != nil {
		t.Fatal(err)
	}
	for fks.Next() {
		var id, seq int
		var parent, from, to, onUpdate, onDelete, match string
		if err := fks.Scan(&id, &seq, &parent, &from, &to, &onUpdate, &onDelete, &match); err != nil {
			t.Fatal(err)
		}
		out = append(out, fmt.Sprintf("fk %d.%d %s -> %s(%s) update=%s delete=%s match=%s", id, seq, from, parent, to, onUpdate, onDelete, match))
	}
	if err := fks.Err(); err != nil {
		t.Fatal(err)
	}
	fks.Close()
	if len(out) == 0 {
		t.Fatalf("table %s has no column", table)
	}
	return out
}

// schemaSQLOf returns the stored DDL of every object of the rebuilt tables,
// for asserting that a failed migration left their definitions as they were.
func schemaSQLOf(t *testing.T, conn *sql.DB) []string {
	t.Helper()
	rows, err := conn.Query(`SELECT type || ' ' || name || ': ' || IFNULL(sql, '') FROM sqlite_master
		WHERE tbl_name IN ('tasks', 'task_comments', 'sprint_comments') ORDER BY type, name`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// freshFieldCapsDB returns a database created fresh at the current schema.
func freshFieldCapsDB(t *testing.T) *DB {
	t.Helper()
	fresh := openScratchDB(t)
	if err := fresh.CreateSchema(); err != nil {
		t.Fatalf("creating the fresh schema: %v", err)
	}
	return fresh
}

// assertRowsUnchanged compares two snapshots table by table, every row by its
// column names, ignoring _metadata.schema_version, which a successful
// migration advances.
func assertRowsUnchanged(t *testing.T, before, after map[string]tableSnapshot) {
	t.Helper()
	if len(before) != len(after) {
		t.Errorf("the database holds %d tables, want the %d it held before", len(after), len(before))
	}
	for table, b := range before {
		a, ok := after[table]
		if !ok {
			t.Errorf("table %s is gone", table)
			continue
		}
		if len(a.rows) != len(b.rows) {
			t.Errorf("table %s holds %d rows, want %d", table, len(a.rows), len(b.rows))
			continue
		}
		for i := range b.rows {
			if table == "_metadata" && b.rows[i]["key"] == "schema_version" {
				continue
			}
			if !reflect.DeepEqual(a.rows[i], b.rows[i]) {
				t.Errorf("%s row %d changed:\n  before %v\n  after  %v", table, i, b.rows[i], a.rows[i])
			}
		}
	}
}

// assertForeignKeysOnEveryConnection asserts that PRAGMA foreign_keys reads 1
// on two connections of database held at once: whichever the pool hands out
// idle — the connection a migration ran on, when it was returned — and a
// second one.
func assertForeignKeysOnEveryConnection(t *testing.T, database *DB) {
	t.Helper()
	ctx := context.Background()
	held := make([]*sql.Conn, 0, 2)
	defer func() {
		for _, c := range held {
			_ = c.Close()
		}
	}()
	for i := 0; i < 2; i++ {
		c, err := database.Conn(ctx)
		if err != nil {
			t.Fatalf("taking connection %d: %v", i, err)
		}
		held = append(held, c)
		var on int
		if err := c.QueryRowContext(ctx, `PRAGMA foreign_keys`).Scan(&on); err != nil {
			t.Fatal(err)
		}
		if on != 1 {
			t.Errorf("PRAGMA foreign_keys reads %d on pooled connection %d, want 1", on, i)
		}
	}
}

// TestMigrateV1_17_0_toV1_18_0_OnNextOpen settles criteria 1 to 10 and 12 on the
// enriched 1.17.0 fixture opened through the production entry point.
func TestMigrateV1_17_0_toV1_18_0_OnNextOpen(t *testing.T) {
	path := prepareFieldCaps1170(t)

	pre := rawConn(t, path)
	rowsBefore := snapshotDatabase(t, pre)
	seqBefore := sequenceOf(t, pre)
	for table, want := range map[string]int64{
		"tasks": fieldCapsTaskSeq, "task_comments": fieldCapsTaskCommentSeq, "sprint_comments": fieldCapsSprintCommentSeq,
	} {
		if seqBefore[table] != want {
			t.Fatalf("the fixture's %s counter is %d, want %d", table, seqBefore[table], want)
		}
	}
	if err := pre.Close(); err != nil {
		t.Fatal(err)
	}

	database, err := Open(chainRoadmap)
	if err != nil {
		t.Fatalf("opening the 1.17.0 roadmap: %v", err)
	}
	defer database.Close() //nolint:errcheck // test cleanup
	fresh := freshFieldCapsDB(t)

	// Criterion 1.
	if version, err := database.GetSchemaVersion(); err != nil || version != "1.18.0" {
		t.Fatalf("schema_version after open = %q (%v), want 1.18.0", version, err)
	}
	if version, err := fresh.GetSchemaVersion(); err != nil || version != "1.18.0" {
		t.Fatalf("a fresh database reports schema_version %q (%v), want 1.18.0", version, err)
	}

	// Criterion 2.
	for _, table := range rebuiltIn1180 {
		if got, want := tableShapeOf(t, database.DB, table), tableShapeOf(t, fresh.DB, table); !slices.Equal(got, want) {
			t.Errorf("%s after the migration:\n  %s\na fresh database:\n  %s", table, strings.Join(got, "\n  "), strings.Join(want, "\n  "))
		}
	}

	// Criterion 4.
	rowsAfter := snapshotDatabase(t, database.DB)
	assertRowsUnchanged(t, rowsBefore, rowsAfter)

	// Criterion 5, first half: every counter exactly as before.
	seqAfter := sequenceOf(t, database.DB)
	if !reflect.DeepEqual(seqAfter, seqBefore) {
		t.Errorf("sqlite_sequence after the migration = %v, want %v", seqAfter, seqBefore)
	}

	// Criterion 6.
	if n := countOf(t, database, `SELECT COUNT(*) FROM pragma_foreign_key_check`); n != 0 {
		t.Errorf("PRAGMA foreign_key_check returns %d row(s) after the migration, want none", n)
	}
	var integrity string
	if err := database.QueryRow(`PRAGMA integrity_check`).Scan(&integrity); err != nil || integrity != "ok" {
		t.Errorf("PRAGMA integrity_check = %q (%v), want ok", integrity, err)
	}

	// Criterion 8.
	indexesAfter := fullIndexSetOf(t, database)
	if want := fullIndexSetOf(t, fresh); !slices.Equal(indexesAfter, want) {
		t.Errorf("after the migration the database carries\n  %s\na fresh database carries\n  %s",
			strings.Join(indexesAfter, "\n  "), strings.Join(want, "\n  "))
	}

	// Criterion 9.
	if n := countOf(t, database, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'trigger'`); n != 0 {
		t.Errorf("the migration left %d trigger(s), want none", n)
	}
	if n := countOf(t, database, `SELECT COUNT(*) FROM sqlite_master WHERE name LIKE '%\_new' ESCAPE '\'`); n != 0 {
		t.Errorf("the migration left %d object(s) named *_new, want none", n)
	}

	// Criterion 10, success path.
	assertForeignKeysOnEveryConnection(t, database)

	// Re-applying the migration is a no-op in effect (SPEC/DATABASE.md § When
	// the Rebuild Fails, last paragraph).
	if err := database.runMigration(migrations[len(migrations)-1]); err != nil {
		t.Fatalf("re-applying the migration: %v", err)
	}
	if again := snapshotDatabase(t, database.DB); !reflect.DeepEqual(again, rowsAfter) {
		t.Error("re-applying the migration changed rows")
	}
	if again := sequenceOf(t, database.DB); !reflect.DeepEqual(again, seqAfter) {
		t.Errorf("re-applying the migration changed sqlite_sequence: %v, then %v", seqAfter, again)
	}
	if again := fullIndexSetOf(t, database); !slices.Equal(again, indexesAfter) {
		t.Error("re-applying the migration changed the index set")
	}

	// Criterion 12: a second open applies nothing and changes nothing.
	if err := database.Close(); err != nil {
		t.Fatal(err)
	}
	var records []stepRecord
	instrumentMigrations(t, &records, "")
	reopened, err := Open(chainRoadmap)
	if err != nil {
		t.Fatalf("opening a second time: %v", err)
	}
	defer reopened.Close() //nolint:errcheck // test cleanup
	if len(records) != 0 {
		t.Errorf("the second open applied %d migration(s), want none", len(records))
	}
	if twice := snapshotDatabase(t, reopened.DB); !reflect.DeepEqual(twice, rowsAfter) {
		t.Error("the second open changed rows")
	}
	if twice := fullIndexSetOf(t, reopened); !slices.Equal(twice, indexesAfter) {
		t.Error("the second open changed the index set")
	}

	// Criterion 3 and criterion 5, second half: the six widened columns at the
	// new cap and one past it, and the next id of each rebuilt table.
	at, over := strings.Repeat("r", 16384), strings.Repeat("r", 16385)
	var taskID int64
	res, err := reopened.Exec(`INSERT INTO tasks (title, functional_requirements, technical_requirements, acceptance_criteria, created_at, completion_summary)
		VALUES ('Publish the settlement reconciliation runbook', ?, ?, ?, ?, ?)`, at, at, at, fieldCapsTS, at)
	if err != nil {
		t.Fatalf("a task with four 16384-character values was refused: %v", err)
	}
	if taskID, err = res.LastInsertId(); err != nil || taskID != fieldCapsTaskSeq+1 {
		t.Errorf("the first task after the migration has id %d (%v), want %d", taskID, err, fieldCapsTaskSeq+1)
	}
	for column, update := range map[string]string{
		"functional_requirements": `UPDATE tasks SET functional_requirements = ? WHERE id = ?`,
		"technical_requirements":  `UPDATE tasks SET technical_requirements = ? WHERE id = ?`,
		"acceptance_criteria":     `UPDATE tasks SET acceptance_criteria = ? WHERE id = ?`,
		"completion_summary":      `UPDATE tasks SET completion_summary = ? WHERE id = ?`,
	} {
		if _, err := reopened.Exec(update, at, taskID); err != nil {
			t.Errorf("tasks.%s of 16384 characters was refused: %v", column, err)
		}
		_, err := reopened.Exec(update, over, taskID)
		assertRejected(t, "tasks."+column+" of 16385 characters", err, sqliteConstraintCheck)
	}
	_, err = reopened.Exec(`UPDATE tasks SET title = ? WHERE id = ?`, strings.Repeat("t", 256), taskID)
	assertRejected(t, "tasks.title of 256 characters", err, sqliteConstraintCheck)

	res, err = reopened.Exec(`INSERT INTO task_comments (task_id, type, body, created_at) VALUES (?, 'FINDING', ?, ?)`, taskID, at, fieldCapsTS)
	if err != nil {
		t.Fatalf("a task comment of 16384 characters was refused: %v", err)
	}
	if id, err := res.LastInsertId(); err != nil || id != fieldCapsTaskCommentSeq+1 {
		t.Errorf("the first task comment after the migration has id %d (%v), want %d", id, err, fieldCapsTaskCommentSeq+1)
	}
	_, err = reopened.Exec(`INSERT INTO task_comments (task_id, type, body, created_at) VALUES (?, 'FINDING', ?, ?)`, taskID, over, fieldCapsTS)
	assertRejected(t, "task_comments.body of 16385 characters", err, sqliteConstraintCheck)
	_, err = reopened.Exec(`INSERT INTO task_comments (task_id, type, body, created_at) VALUES (?, 'FINDINGS', 'Typed wrong.', ?)`, taskID, fieldCapsTS)
	assertRejected(t, "task_comments.type FINDINGS", err, sqliteConstraintCheck)

	var sprintID int64
	if err := reopened.QueryRow(`SELECT MIN(id) FROM sprints`).Scan(&sprintID); err != nil {
		t.Fatal(err)
	}
	res, err = reopened.Exec(`INSERT INTO sprint_comments (sprint_id, type, body, created_at) VALUES (?, 'PROGRESS', ?, ?)`, sprintID, at, fieldCapsTS)
	if err != nil {
		t.Fatalf("a sprint comment of 16384 characters was refused: %v", err)
	}
	if id, err := res.LastInsertId(); err != nil || id != fieldCapsSprintCommentSeq+1 {
		t.Errorf("the first sprint comment after the migration has id %d (%v), want %d", id, err, fieldCapsSprintCommentSeq+1)
	}
	_, err = reopened.Exec(`INSERT INTO sprint_comments (sprint_id, type, body, created_at) VALUES (?, 'PROGRESS', ?, ?)`, sprintID, over, fieldCapsTS)
	assertRejected(t, "sprint_comments.body of 16385 characters", err, sqliteConstraintCheck)

	// Criterion 7: the foreign keys act on the rebuilt tables.
	var dependency int64
	if err := reopened.QueryRow(`SELECT MIN(id) FROM tasks`).Scan(&dependency); err != nil {
		t.Fatal(err)
	}
	execAll(t, reopened.DB,
		fmt.Sprintf(`INSERT INTO sprints (status, title, description, created_at, order_index)
			SELECT 'PENDING', 'Runbook publication', 'Publish the reconciliation runbook.', '%s', MAX(order_index) + 1 FROM sprints`, fieldCapsTS),
		fmt.Sprintf(`INSERT INTO sprint_tasks (sprint_id, task_id, added_at, position) SELECT MAX(id), %d, '%s', 0 FROM sprints`, taskID, fieldCapsTS),
		fmt.Sprintf(`INSERT INTO task_dependencies (task_id, depends_on_task_id) VALUES (%d, %d)`, taskID, dependency),
		fmt.Sprintf(`INSERT INTO sprint_comments (sprint_id, type, body, created_at) SELECT MAX(id), 'DECISION', 'Publish to the wiki first.', '%s' FROM sprints`, fieldCapsTS),
		fmt.Sprintf(`DELETE FROM tasks WHERE id = %d`, taskID),
	)
	for _, q := range []string{
		`SELECT COUNT(*) FROM sprint_tasks WHERE task_id = ?`,
		`SELECT COUNT(*) FROM task_dependencies WHERE task_id = ?`,
		`SELECT COUNT(*) FROM task_comments WHERE task_id = ?`,
	} {
		if n := countOf(t, reopened, q, taskID); n != 0 {
			t.Errorf("%s: %d row(s) survive the deletion of the task, want none", q, n)
		}
	}
	execAll(t, reopened.DB, `DELETE FROM sprints WHERE id = (SELECT MAX(id) FROM sprints)`)
	if n := countOf(t, reopened, `SELECT COUNT(*) FROM sprint_comments WHERE body = 'Publish to the wiki first.'`); n != 0 {
		t.Errorf("%d sprint comment(s) survive the deletion of their sprint, want none", n)
	}
	_, err = reopened.Exec(`INSERT INTO task_comments (task_id, type, body, created_at) VALUES (999999, 'NOTE', 'No such task.', ?)`, fieldCapsTS)
	assertRejected(t, "a task comment naming no task", err, sqliteConstraintForeignKey)
}

// TestMigrateV1_17_0_toV1_18_0_TableWithoutCounter settles the second half of
// criterion 5's first sentence: a rebuilt table that never received a row has
// no sqlite_sequence row before the migration and none after it.
func TestMigrateV1_17_0_toV1_18_0_TableWithoutCounter(t *testing.T) {
	path := prepareFieldCaps1170(t)
	conn := writableFixture(t, path)
	execAll(t, conn, `DELETE FROM sprint_comments`, `DELETE FROM sqlite_sequence WHERE name = 'sprint_comments'`)
	seqBefore := sequenceOf(t, conn)
	if _, ok := seqBefore["sprint_comments"]; ok {
		t.Fatal("the fixture still holds a sprint_comments counter")
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}

	database, err := Open(chainRoadmap)
	if err != nil {
		t.Fatalf("opening the 1.17.0 roadmap: %v", err)
	}
	defer database.Close() //nolint:errcheck // test cleanup
	if got := sequenceOf(t, database.DB); !reflect.DeepEqual(got, seqBefore) {
		t.Errorf("sqlite_sequence after the migration = %v, want %v", got, seqBefore)
	}
}

// indexColumnCID matches the table-column position fullIndexSetOf writes after
// each index column's seqno.
var indexColumnCID = regexp.MustCompile(`(\(|, )(\d+):-?\d+:`)

// indexSetByName is fullIndexSetOf without the table-column positions: the
// columns of each index by name, order, direction and collation, which is what
// criterion 8 compares. A table the 1.18.0 migration does not rebuild keeps the
// column order its own history gave it — audit gained two columns at 1.12.0 —
// so the positions of its indexed columns differ from a fresh database's while
// the indexes are the same.
func indexSetByName(t *testing.T, database *DB) []string {
	t.Helper()
	set := fullIndexSetOf(t, database)
	for i, entry := range set {
		set[i] = indexColumnCID.ReplaceAllString(entry, "$1$2:")
	}
	return set
}

// TestMigrateV1_17_0_toV1_18_0_FromEarlierVersions settles criteria 1, 2 and 8
// for a database created at every released schema version: once opened, each
// reports 1.18.0 and carries the rebuilt tables' shape and the index set of a
// fresh database.
func TestMigrateV1_17_0_toV1_18_0_FromEarlierVersions(t *testing.T) {
	fresh := freshFieldCapsDB(t)
	wantIndexes := indexSetByName(t, fresh)
	for _, version := range chainFixtureVersions {
		t.Run(version, func(t *testing.T) {
			installFixture(t, version)
			database, err := Open(chainRoadmap)
			if err != nil {
				t.Fatalf("opening the %s fixture: %v", version, err)
			}
			defer database.Close() //nolint:errcheck // test cleanup
			if got, err := database.GetSchemaVersion(); err != nil || got != "1.18.0" {
				t.Fatalf("schema_version after open = %q (%v), want 1.18.0", got, err)
			}
			for _, table := range rebuiltIn1180 {
				if got, want := tableShapeOf(t, database.DB, table), tableShapeOf(t, fresh.DB, table); !slices.Equal(got, want) {
					t.Errorf("%s after the chain:\n  %s\na fresh database:\n  %s", table, strings.Join(got, "\n  "), strings.Join(want, "\n  "))
				}
			}
			if got := indexSetByName(t, database); !slices.Equal(got, wantIndexes) {
				t.Errorf("after the chain the database carries\n  %s\na fresh database carries\n  %s",
					strings.Join(got, "\n  "), strings.Join(wantIndexes, "\n  "))
			}
		})
	}
}

// fieldCapsState is what criterion 11 requires a failed migration to leave as
// it was.
type fieldCapsState struct {
	rows    map[string]tableSnapshot
	seq     map[string]int64
	indexes []string
	ddl     []string
	version string
}

func fieldCapsStateOf(t *testing.T, database *DB) *fieldCapsState {
	t.Helper()
	version, err := database.GetSchemaVersion()
	if err != nil {
		t.Fatal(err)
	}
	return &fieldCapsState{
		rows:    snapshotDatabase(t, database.DB),
		seq:     sequenceOf(t, database.DB),
		indexes: fullIndexSetOf(t, database),
		ddl:     schemaSQLOf(t, database.DB),
		version: version,
	}
}

func assertFieldCapsStateUnchanged(t *testing.T, before, after *fieldCapsState) {
	t.Helper()
	if after.version != "1.17.0" {
		t.Errorf("schema_version after a failed migration = %q, want 1.17.0", after.version)
	}
	if !reflect.DeepEqual(after.rows, before.rows) {
		t.Error("a failed migration changed rows")
	}
	if !reflect.DeepEqual(after.seq, before.seq) {
		t.Errorf("a failed migration changed sqlite_sequence: %v, then %v", before.seq, after.seq)
	}
	if !slices.Equal(after.indexes, before.indexes) {
		t.Error("a failed migration changed the index set")
	}
	if !slices.Equal(after.ddl, before.ddl) {
		t.Errorf("a failed migration changed the definitions of the rebuilt tables:\n  before %v\n  after  %v", before.ddl, after.ddl)
	}
}

// TestMigrateV1_17_0_toV1_18_0_FailureRollsBack settles criterion 11 for a
// failure after the last rebuild step, and criterion 10 on the failure path:
// every connection the database then hands out enforces foreign keys.
func TestMigrateV1_17_0_toV1_18_0_FailureRollsBack(t *testing.T) {
	prepareFieldCaps1170(t)
	rw := openRawRoadmap(t, chainRoadmap)
	before := fieldCapsStateOf(t, rw)

	injected := errors.New("injected failure after the last rebuild step")
	err := rw.runMigration(Migration{Version: "1.18.0", Name: "fails after its last step", RebuildsTables: true,
		Apply: func(tx *sql.Tx) error {
			if err := migrateV1_17_0_toV1_18_0(tx); err != nil {
				return err
			}
			return injected
		}})
	if !errors.Is(err, injected) {
		t.Fatalf("runMigration returned %v, want the injected failure", err)
	}
	assertFieldCapsStateUnchanged(t, before, fieldCapsStateOf(t, rw))
	if n := countOf(t, rw, `SELECT COUNT(*) FROM sqlite_master WHERE name LIKE '%\_new' ESCAPE '\'`); n != 0 {
		t.Errorf("a failed migration left %d object(s) named *_new", n)
	}
	assertForeignKeysOnEveryConnection(t, rw)
}

// TestMigrateV1_17_0_toV1_18_0_ForeignKeyViolation settles criteria 11 and 13
// for a fixture holding two foreign-key violations written before the
// migration: the integrity check refuses the commit, the failure line ends with
// the detail SPEC/DATABASE.md § Table Rebuild Procedure, step 10, publishes,
// the database is left at 1.17.0 exactly as it was, and a second open fails
// with the same line.
func TestMigrateV1_17_0_toV1_18_0_ForeignKeyViolation(t *testing.T) {
	path := prepareFieldCaps1170(t)
	conn := writableFixture(t, path)
	execAll(t, conn,
		`PRAGMA foreign_keys = OFF`,
		`INSERT INTO task_comments (task_id, type, body, created_at)
		 VALUES (99999, 'NOTE', 'Written by a tool that bypassed foreign-key enforcement.', '`+fieldCapsTS+`')`,
		`INSERT INTO task_dependencies (task_id, depends_on_task_id) SELECT MIN(id), 88888 FROM tasks`,
	)
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}

	// The expected detail, from the first row PRAGMA foreign_key_check returns
	// on the unmigrated database.
	check := rawConn(t, path)
	var (
		n             int
		child, parent string
		rowID         int64
	)
	rows, err := check.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var table, parentTable string
		var rid sql.NullInt64
		var fkid int
		if err := rows.Scan(&table, &rid, &parentTable, &fkid); err != nil {
			t.Fatal(err)
		}
		if n == 0 {
			child, rowID, parent = table, rid.Int64, parentTable
		}
		n++
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	rows.Close()
	if n != 2 {
		t.Fatalf("the fixture holds %d foreign-key violation(s), want exactly 2", n)
	}
	before := fieldCapsStateOf(t, &DB{DB: check})
	if err := check.Close(); err != nil {
		t.Fatal(err)
	}

	wantDetail := fmt.Sprintf("foreign key check found 2 violation(s); first: table %s rowid %d references %s", child, rowID, parent)
	wantLine := "running migrations: migration 1.18.0 failed: applying migration: checking foreign keys: " + wantDetail

	for attempt := 1; attempt <= 2; attempt++ {
		database, err := Open(chainRoadmap)
		if err == nil {
			_ = database.Close()
			t.Fatalf("attempt %d: the open succeeded over two foreign-key violations", attempt)
		}
		if err.Error() != wantLine {
			t.Errorf("attempt %d: the failure reads\n  %q\nwant\n  %q", attempt, err.Error(), wantLine)
		}
		if !errors.Is(err, errForeignKeyCheckFailed) {
			t.Errorf("attempt %d: the failure does not wrap errForeignKeyCheckFailed: %v", attempt, err)
		}
		var published *migrationFailure
		if !errors.As(err, &published) {
			t.Errorf("attempt %d: the failure is not a migrationFailure, so it is not published as one: %T", attempt, err)
		}
		// No sentinel: the line is printed as it is and exits 1.
		if classified := ClassifyDriverError(err); classified.Error() != err.Error() {
			t.Errorf("attempt %d: classification rewrote the line to %q", attempt, classified.Error())
		}
		after := rawConn(t, path)
		assertFieldCapsStateUnchanged(t, before, fieldCapsStateOf(t, &DB{DB: after}))
		if err := after.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

// TestSetForeignKeysDetectsASwitchThatDidNothing proves step 2's read-back:
// inside a pending transaction SQLite ignores PRAGMA foreign_keys without an
// error, and only the read-back reveals it, so setForeignKeys must fail there.
func TestSetForeignKeysDetectsASwitchThatDidNothing(t *testing.T) {
	database := openScratchDB(t)
	ctx := context.Background()
	conn, err := database.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close() //nolint:errcheck // test cleanup

	if _, err := conn.ExecContext(ctx, `BEGIN`); err != nil {
		t.Fatal(err)
	}
	err = setForeignKeys(ctx, conn, false)
	if !errors.Is(err, errForeignKeysNotSwitched) {
		t.Errorf("switching enforcement off inside a transaction returned %v, want errForeignKeysNotSwitched", err)
	}
	if _, err := conn.ExecContext(ctx, `ROLLBACK`); err != nil {
		t.Fatal(err)
	}

	// Outside a transaction the switch takes effect both ways.
	if err := setForeignKeys(ctx, conn, false); err != nil {
		t.Errorf("switching enforcement off: %v", err)
	}
	if err := setForeignKeys(ctx, conn, true); err != nil {
		t.Errorf("switching enforcement back on: %v", err)
	}
}

// TestMigrateV1_17_0_toV1_18_0_IsRegistered pins the registration: the newest
// migration targets 1.18.0, is this one, and runs as a table rebuild.
func TestMigrateV1_17_0_toV1_18_0_IsRegistered(t *testing.T) {
	last := migrations[len(migrations)-1]
	if last.Version != "1.18.0" || fmt.Sprintf("%p", last.Apply) != fmt.Sprintf("%p", migrateV1_17_0_toV1_18_0) {
		t.Errorf("the newest migration is %s (%s), want 1.18.0 applied by migrateV1_17_0_toV1_18_0", last.Version, last.Name)
	}
	if !last.RebuildsTables {
		t.Error("the 1.18.0 migration is not registered with RebuildsTables, so it would run with foreign-key enforcement on and cascade")
	}
}
