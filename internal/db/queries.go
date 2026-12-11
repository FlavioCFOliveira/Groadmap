// Package db provides SQLite database connectivity and operations.
//
// Resource Management Pattern:
// When querying multiple rows, always use defer at the FUNCTION level (not inside loops):
//
//	rows, err := db.Query(...)
//	if err != nil {
//	    return err
//	}
//	defer rows.Close()  // This runs when the FUNCTION returns
//	for rows.Next() {   // Loop through results
//	    // process row
//	}
//
// This pattern ensures:
// - Resources are released when the function exits
// - No resource accumulation in loops
// - Proper cleanup even if errors occur during iteration
//
// NEVER use defer inside a loop - it will accumulate defers until the function returns.
package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/FlavioCFOliveira/Groadmap/internal/models"
	"github.com/FlavioCFOliveira/Groadmap/internal/utils"
)

// Package-level sentinel errors for static error conditions.
var (
	// ErrTasksNotInSprint indicates that one or more task IDs do not belong to the given sprint.
	ErrTasksNotInSprint = errors.New("some task IDs do not belong to sprint")
	// ErrCannotSwapSelf indicates an attempt to swap a task with itself.
	ErrCannotSwapSelf = errors.New("cannot swap a task with itself")
	// ErrSwapTasksNotFound indicates that one or both tasks were not found in the sprint.
	ErrSwapTasksNotFound = errors.New("one or both tasks not found in sprint")
)

// SQL fragments built from models constants so that renaming an enum value
// (e.g. StatusSprint -> StatusInSprint) won't silently leave a stale string
// literal in a query. Computed at package init.
var (
	// sqlActiveTaskStatuses lists the three non-terminal statuses a task can
	// hold while it sits inside a sprint: SPRINT, DOING, TESTING. Used for
	// sprint capacity accounting (a merely-assigned SPRINT task still occupies
	// a slot).
	sqlActiveTaskStatuses = "('" + string(models.StatusSprint) + "', '" +
		string(models.StatusDoing) + "', '" + string(models.StatusTesting) + "')"
	// sqlStatusCompleted and sqlSprintClosed are inlined into stats queries
	// that group by status; using parameters there would require restructuring
	// already-complex multi-clause aggregations.
	sqlStatusCompleted = "'" + string(models.StatusCompleted) + "'"
	sqlSprintClosed    = "'" + string(models.SprintClosed) + "'"
)

// ==================== TASK QUERIES ====================

// InsertTaskTx inserts one task row inside an existing transaction and returns
// its id.
//
// This is the only implementation of the task INSERT. `task create` runs it
// inside the transaction that also writes the TASK_CREATE audit entry
// (SPEC/DATABASE.md § Transactional Atomicity Guarantees), and this package's
// fixtures seed through it, so no test can be built on SQL the binary does not
// run. The connection-scoped CreateTask that used to sit here was a second
// INSERT with no audit entry and no transaction to share; no command could use
// it, and only tests ever did (task #188).
//
// Only the columns a task is born with are written. The lifecycle columns —
// started_at, tested_at, closed_at, completion_summary, commit_open,
// commit_close — are left to the schema, because a new task is in BACKLOG and
// reaches them only through a transition.
//
// Errors are returned unwrapped: the caller owns the message, because the same
// failure means different things to `task create` and to a fixture.
func InsertTaskTx(tx *sql.Tx, task *models.Task) (int, error) {
	result, err := tx.Exec(
		`INSERT INTO tasks (title, status, type, functional_requirements, technical_requirements, acceptance_criteria, created_at, priority, severity, parent_task_id)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		task.Title, task.Status, task.Type, task.FunctionalRequirements, task.TechnicalRequirements,
		task.AcceptanceCriteria, task.CreatedAt, task.Priority, task.Severity,
		task.ParentTaskID,
	)
	if err != nil {
		return 0, err
	}

	id, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}

	return int(id), nil
}

// GetTask retrieves a task by ID, including dependencies and subtask_count.
// Uses scanTasksWithDeps to fold depends_on / blocks into the same query.
func (db *DB) GetTask(ctx context.Context, id int) (*models.Task, error) {
	query := `SELECT t.id, t.title, t.status, t.type, t.functional_requirements, t.technical_requirements, t.acceptance_criteria,
	        t.created_at, t.started_at, t.tested_at, t.closed_at, t.completion_summary,
	        t.commit_open, t.commit_close, t.parent_task_id,
	        t.priority, t.severity,
	        (SELECT COUNT(*) FROM tasks s WHERE s.parent_task_id = t.id) AS subtask_count` + taskDepsSelect + `
	 FROM tasks t WHERE t.id = ?`

	rows, err := db.QueryContext(ctx, query, id)
	if err != nil {
		return nil, fmt.Errorf("querying task: %w", err)
	}
	defer rows.Close()

	tasks, err := scanTasksWithDeps(rows)
	if err != nil {
		return nil, err
	}
	if len(tasks) == 0 {
		return nil, fmt.Errorf("%w: task %d", utils.ErrNotFound, id)
	}
	return &tasks[0], nil
}

// GetTasks retrieves multiple tasks by IDs, ordered by id ascending.
//
// The id set is sorted then chunked through the BatchProcessor so it never
// exceeds SQLite's variable limit (SQLITE_LIMIT_VARIABLE_NUMBER, ~999) and each
// chunk reuses the cached OpGetTasks template (a query plan). Because the ids
// are pre-sorted and chunks are processed in order, each chunk's per-query
// "ORDER BY t.id" composes into a globally id-ascending result — identical to
// the single-query behaviour for small sets.
func (db *DB) GetTasks(ctx context.Context, ids []int) ([]models.Task, error) {
	if len(ids) == 0 {
		return []models.Task{}, nil
	}

	// Sort a copy so the caller's slice is not mutated and cross-chunk order
	// is globally ascending.
	sorted := make([]int, len(ids))
	copy(sorted, ids)
	sort.Ints(sorted)

	// The cached template is byte-identical to the projection
	// scanTasksWithDeps expects, so the row shape is unchanged.
	return ProcessChunksWithResult(sorted, db.batchProc.BatchSize(), func(chunk []int) ([]models.Task, error) {
		query := db.queryCache.GetQuery(OpGetTasks, len(chunk))
		args := make([]any, len(chunk))
		for i, id := range chunk {
			args[i] = id
		}

		rows, err := db.QueryContext(ctx, query, args...)
		if err != nil {
			return nil, fmt.Errorf("querying tasks: %w", err)
		}
		defer rows.Close()

		return scanTasksWithDeps(rows)
	})
}

// TaskListFilter holds all optional filter and sort parameters for ListTasks and
// the web tasks page's task listing (ReadTaskListPage).
//
// SprintID and NoSprint are the sprint-membership predicates of the web tasks
// page's read (SPEC/DATABASE.md § Main SQL Queries, "List All"): SprintID admits
// only the member tasks of that sprint, NoSprint only the tasks that belong to no
// sprint. The page's sprint parameter carries one value, so a caller sets at most
// one of them; when both are set, both predicates are appended and the conjunction
// admits no task.
//
// Statuses and TaskTypes are the web tasks page's multi-value status and type
// predicates (SPEC/DATABASE.md § Main SQL Queries, "List All"): a non-empty
// Statuses appends one `t.status IN (?, ...)` holding one placeholder per
// DISTINCT value, so the values combine by OR within the dimension, and TaskTypes
// likewise for `t.type`. An empty slice appends nothing. They are independent of
// the CLI's single-value Status and TaskType: a caller that sets both forms gets
// both predicates, combined by AND.
type TaskListFilter struct {
	Status       *models.TaskStatus
	MinPriority  *int
	MinSeverity  *int
	TaskType     *models.TaskType
	CreatedSince *time.Time // inclusive lower bound on created_at
	CreatedUntil *time.Time // inclusive upper bound on created_at
	SprintID     *int       // only the member tasks of this sprint
	Sort         string     // "priority" (default), "created", "status", "severity"
	Statuses     []models.TaskStatus
	TaskTypes    []models.TaskType
	Limit        int
	NoSprint     bool // only the tasks that belong to no sprint
}

// sortPriorityThenID is the fifth ordering of the listing: the default ordering
// with t.id ASC appended as its final key, which makes the order total. It is the
// web tasks page's alone, because that page paginates the result and a page
// boundary between two rows equal on priority and created_at must fall the same
// way on every request (SPEC/DATABASE.md § Main SQL Queries, "List All",
// Ordering). It is unexported and is not one of the values `rmp task list --sort`
// accepts, so the CLI keeps its four orderings.
const sortPriorityThenID = "priority-id"

// ListTasks retrieves tasks with optional filters.
// Filters: status, minPriority, minSeverity, taskType, createdSince, createdUntil, sort, limit.
//
// A nil filter means "no filter at all" and is answered with the default page, as
// in GetAuditEntries: every field of TaskListFilter is optional, so the whole
// struct is too, and a nil pointer must not crash a read.
//
// The clamping is applied to a LOCAL COPY, so the caller's struct is never
// mutated. That matters beyond tidiness: one filter value shared by concurrent
// readers would otherwise be written by each of them, which is a data race on
// caller memory rather than an internal detail.
func (db *DB) ListTasks(ctx context.Context, filter *TaskListFilter) ([]models.Task, error) {
	effective := TaskListFilter{}
	if filter != nil {
		effective = *filter
	}
	if effective.Limit < 1 {
		effective.Limit = models.DefaultTaskLimit
	}
	if effective.Limit > models.MaxTaskLimit {
		effective.Limit = models.MaxTaskLimit
	}

	query, args := buildListTasksQuery(&effective)

	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("listing tasks: %w", err)
	}
	defer rows.Close()

	return scanTasksWithDeps(rows)
}

// buildListTasksQuery assembles the SQL and bind arguments ListTasks executes.
// Assembly is separated from execution so that the index tests can take the
// query plan of the exact SQL production runs, rather than of a lookalike
// (SPEC/DATABASE.md § Performance Optimization).
//
// The caller is responsible for clamping filter.Limit beforehand.
func buildListTasksQuery(filter *TaskListFilter) (string, []any) {
	return buildTaskListQuery(taskListFullSelect, filter)
}

// taskListFullSelect is the listing's head for `rmp task list`: the complete
// Task, with its subtask count and dependency sets.
const taskListFullSelect = `SELECT t.id, t.title, t.status, t.type, t.functional_requirements, t.technical_requirements, t.acceptance_criteria,
		        t.created_at, t.started_at, t.tested_at, t.closed_at, t.completion_summary,
		        t.commit_open, t.commit_close, t.parent_task_id,
		        t.priority, t.severity,
		        (SELECT COUNT(*) FROM tasks s WHERE s.parent_task_id = t.id) AS subtask_count` + taskDepsSelect + `
		      FROM tasks t WHERE 1=1`

// taskListingSelect and taskListingIDSelect are the listing's heads for the web
// tasks page's task listing: each task's id and title when the request carries a
// search term, and each task's id alone when it carries none, and no other
// column in either case (SPEC/DATABASE.md § Main SQL Queries, "List All", "The
// web tasks page's two reads", Projection). Without a term the title is read by
// nothing, and the id alone lets an index cover the statement.
const (
	taskListingSelect   = `SELECT t.id, t.title FROM tasks t WHERE 1=1`
	taskListingIDSelect = `SELECT t.id FROM tasks t WHERE 1=1`
)

// buildTaskListQuery appends the listing's predicates, ordering and optional
// LIMIT to head, a select list ending in "FROM tasks t WHERE 1=1".
func buildTaskListQuery(head string, filter *TaskListFilter) (string, []any) {
	query := head
	// 6 filters + LIMIT = up to 7 placeholders; +1 to absorb a future
	// arg without forcing an extra grow.
	args := make([]any, 0, 8)

	if filter.Status != nil {
		query += " AND t.status = ?"
		args = append(args, string(*filter.Status))
	}
	if filter.MinPriority != nil {
		query += " AND t.priority >= ?"
		args = append(args, *filter.MinPriority)
	}
	if filter.MinSeverity != nil {
		query += " AND t.severity >= ?"
		args = append(args, *filter.MinSeverity)
	}
	if filter.TaskType != nil {
		query += " AND t.type = ?"
		args = append(args, string(*filter.TaskType))
	}
	// The web tasks page's multi-value predicates: one IN list per dimension, one
	// bound placeholder per distinct value, nothing interpolated.
	if len(filter.Statuses) > 0 {
		var clause string
		clause, args = appendDistinctIn(" AND t.status IN (", filter.Statuses, args)
		query += clause
	}
	if len(filter.TaskTypes) > 0 {
		var clause string
		clause, args = appendDistinctIn(" AND t.type IN (", filter.TaskTypes, args)
		query += clause
	}
	if filter.CreatedSince != nil {
		query += " AND t.created_at >= ?"
		args = append(args, filter.CreatedSince.UTC().Format(time.RFC3339))
	}
	if filter.CreatedUntil != nil {
		query += " AND t.created_at <= ?"
		args = append(args, filter.CreatedUntil.UTC().Format(time.RFC3339))
	}
	// The sprint-membership predicates of the web tasks page. The sprint-id
	// subquery is a covering search of the index of the sprint_tasks primary key
	// (leading column sprint_id); the no-sprint correlated subquery is a covering
	// search of the implicit unique index of UNIQUE(task_id). The id is bound;
	// nothing is interpolated.
	if filter.SprintID != nil {
		query += " AND t.id IN (SELECT st.task_id FROM sprint_tasks st WHERE st.sprint_id = ?)"
		args = append(args, *filter.SprintID)
	}
	if filter.NoSprint {
		query += " AND NOT EXISTS (SELECT 1 FROM sprint_tasks st WHERE st.task_id = t.id)"
	}

	switch filter.Sort {
	case "created":
		query += " ORDER BY t.created_at ASC"
	case "status":
		query += " ORDER BY t.status ASC, t.priority DESC, t.created_at ASC"
	case "severity":
		query += " ORDER BY t.severity DESC, t.priority DESC, t.created_at ASC"
	case sortPriorityThenID:
		query += " ORDER BY t.priority DESC, t.created_at ASC, t.id ASC"
	default: // "priority" or empty — matches existing default behaviour
		query += " ORDER BY t.priority DESC, t.created_at ASC"
	}
	// The LIMIT is emitted only when the caller asked for one. SPEC/DATABASE.md
	// § Main SQL Queries, "List All" states the listing itself carries no LIMIT:
	// any bound on the row count is imposed by the caller. ListTasks always
	// clamps its limit to at least 1 before calling, so the CLI listing is
	// unchanged; the web tasks page's listing passes 0 to read every row.
	if filter.Limit > 0 {
		query += " LIMIT ?"
		args = append(args, filter.Limit)
	}

	return query, args
}

// appendDistinctIn renders the tail of an IN predicate — the given prefix, one
// "?" per DISTINCT value, and the closing parenthesis — and appends each distinct
// value to args as a bound parameter, in first-occurrence order. A value repeated
// in values is bound once, so the list carries one placeholder per distinct value
// whatever the caller passed (SPEC/DATABASE.md § Main SQL Queries, "List All",
// Predicates). values must not be empty.
func appendDistinctIn[T ~string](prefix string, values []T, args []any) (string, []any) {
	var b strings.Builder
	b.WriteString(prefix)
	written := 0
	for i, value := range values {
		if slices.Contains(values[:i], value) {
			continue
		}
		if written > 0 {
			b.WriteString(", ")
		}
		b.WriteByte('?')
		args = append(args, string(value))
		written++
	}
	b.WriteByte(')')
	return b.String(), args
}

// TaskRef is one row of the web tasks page's task listing: a task's id and
// title, the whole searchable text of the page and the key that selects its
// rows (SPEC/DATABASE.md § Main SQL Queries, "List All", "The web tasks page's
// two reads"). Title is read only when the listing is asked for it, and is empty
// otherwise. It is deliberately not a partially populated models.Task.
type TaskRef struct {
	Title string
	ID    int
}

// TaskRow is one row of the web tasks page's page-rows read: the seven columns a
// row of the page shows and no other (SPEC/WEB.md § Roadmap Tasks Page, Row
// content). It is deliberately not a partially populated models.Task: it carries
// no subtask count, no dependency set, and no requirement text.
type TaskRow struct {
	Title     string
	Type      models.TaskType
	Status    models.TaskStatus
	CreatedAt string
	ID        int
	Severity  int
	Priority  int
}

// queryer is the read surface the web tasks page's two statements run on: a
// *sql.Tx in production, so both see one snapshot of the roadmap.
type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// ReadTaskListPage performs the web tasks page's two reads in ONE read
// transaction (SPEC/DATABASE.md § Main SQL Queries, "List All", "The web tasks
// page's two reads"; SPEC/WEB.md § Roadmap Tasks Page, Read cost):
//
//  1. the task listing: the id of every task the filter admits, and its title
//     when withTitle is set, with no LIMIT and no OFFSET, in the order priority
//     DESC, created_at ASC, id ASC;
//  2. the page-rows read: the seven shown columns of the tasks whose ids
//     selectPage returned, issued only when it returned at least one id.
//
// selectPage receives the listing in its order and returns the ids of the
// rendered page; the caller applies its search term and page selection there,
// between the two statements, because the term's Unicode normalisation and
// folding cannot be expressed in SQLite. The ids must come from the listing, and
// there are at most the largest page size of them. The returned rows are in the
// order of the returned ids, not in the id order of the statement. Because both
// statements see the same snapshot, every returned id has its row.
//
// The filter's Status, TaskType, Statuses, TaskTypes, MinPriority, MinSeverity,
// SprintID and NoSprint fields each append one predicate to the listing, every
// value bound as a parameter. Its Sort and Limit fields are ignored: the ordering
// is always the total one above, and neither the `rmp task list` display default
// (models.DefaultTaskLimit) nor its cap (models.MaxTaskLimit) is applied. A nil
// filter admits every task. The caller's struct is never mutated.
//
// withTitle is set exactly when the caller has a search term to match: the title
// is then projected and every TaskRef carries it; otherwise the listing projects
// the id alone and every TaskRef's Title is empty.
func (db *DB) ReadTaskListPage(ctx context.Context, filter *TaskListFilter, withTitle bool,
	selectPage func(listing []TaskRef) []int) ([]TaskRow, error) {
	// ReadOnly, so the driver begins it with a plain BEGIN even on a read-write
	// open, whose transactions otherwise begin IMMEDIATE and would hold the
	// write lock against every writer for the length of this read
	// (SPEC/IMPLEMENTATION.md § Transaction Lock Mode).
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("beginning the task list read: %w", err)
	}
	// A no-op once Commit has run; on an error path it releases the snapshot, and
	// the error that caused it is the one returned.
	defer func() { _ = tx.Rollback() }()

	rows, err := readTaskListPage(ctx, tx, filter, withTitle, selectPage)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("ending the task list read: %w", err)
	}
	return rows, nil
}

// readTaskListPage is ReadTaskListPage's two statements on a given queryer, so a
// test can run them on its own connection.
func readTaskListPage(ctx context.Context, q queryer, filter *TaskListFilter, withTitle bool,
	selectPage func(listing []TaskRef) []int) ([]TaskRow, error) {
	listing, err := listTaskRefs(ctx, q, filter, withTitle)
	if err != nil {
		return nil, err
	}
	ids := selectPage(listing)
	if len(ids) == 0 {
		return nil, nil
	}
	return taskRowsByID(ctx, q, ids)
}

// buildTaskListingQuery assembles the web tasks page's task listing: the
// listing's predicates and its fifth, total ordering, projecting t.id and t.title
// when withTitle is set and t.id alone otherwise, with no LIMIT. The ordering
// keys are applied, not projected.
func buildTaskListingQuery(filter *TaskListFilter, withTitle bool) (string, []any) {
	effective := TaskListFilter{}
	if filter != nil {
		effective = *filter
	}
	effective.Sort = sortPriorityThenID
	effective.Limit = 0
	if withTitle {
		return buildTaskListQuery(taskListingSelect, &effective)
	}
	return buildTaskListQuery(taskListingIDSelect, &effective)
}

// listTaskRefs runs the task listing and returns its rows in its order, each
// with its title when withTitle is set.
func listTaskRefs(ctx context.Context, q queryer, filter *TaskListFilter, withTitle bool) ([]TaskRef, error) {
	query, args := buildTaskListingQuery(filter, withTitle)
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("listing every task: %w", err)
	}
	defer rows.Close()

	refs := make([]TaskRef, 0, 64)
	for rows.Next() {
		var ref TaskRef
		var err error
		if withTitle {
			err = rows.Scan(&ref.ID, &ref.Title)
		} else {
			err = rows.Scan(&ref.ID)
		}
		if err != nil {
			return nil, fmt.Errorf("scanning task listing row: %w", err)
		}
		refs = append(refs, ref)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating task listing rows: %w", err)
	}
	return refs, nil
}

// errPageRowsMismatch reports a page-rows read whose rows are not exactly the
// selected ids; inside the listing's read transaction it cannot occur.
var errPageRowsMismatch = errors.New("page-rows read does not match the selected task ids")

// taskRowsSelect is the page-rows read up to its IN list: the seven columns a
// row of the web tasks page shows, and no other.
const taskRowsSelect = `SELECT t.id, t.title, t.type, t.status, t.severity, t.priority, t.created_at
		      FROM tasks t WHERE t.id IN (`

// buildTaskRowsQuery assembles the page-rows read for ids: one bound placeholder
// per id, in id order. ids must not be empty.
func buildTaskRowsQuery(ids []int) (string, []any) {
	var b strings.Builder
	b.Grow(len(taskRowsSelect) + 3*len(ids) + len(") ORDER BY t.id"))
	b.WriteString(taskRowsSelect)
	args := make([]any, len(ids))
	for i, id := range ids {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteByte('?')
		args[i] = id
	}
	b.WriteString(") ORDER BY t.id")
	return b.String(), args
}

// taskRowsByID runs the page-rows read for ids and returns the rows in the order
// of ids. A missing row is an error: inside the listing's transaction every id
// the listing supplied has its row.
func taskRowsByID(ctx context.Context, q queryer, ids []int) ([]TaskRow, error) {
	query, args := buildTaskRowsQuery(ids)
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("reading the page's task rows: %w", err)
	}
	defer rows.Close()

	at := make(map[int]int, len(ids))
	for i, id := range ids {
		at[id] = i
	}
	out := make([]TaskRow, len(ids))
	found := 0
	for rows.Next() {
		var row TaskRow
		if err := rows.Scan(&row.ID, &row.Title, &row.Type, &row.Status,
			&row.Severity, &row.Priority, &row.CreatedAt); err != nil {
			return nil, fmt.Errorf("scanning page task row: %w", err)
		}
		i, ok := at[row.ID]
		if !ok {
			return nil, fmt.Errorf("%w: task %d was not requested", errPageRowsMismatch, row.ID)
		}
		out[i] = row
		found++
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating page task rows: %w", err)
	}
	if found != len(ids) {
		return nil, fmt.Errorf("%w: %d rows for %d task ids", errPageRowsMismatch, found, len(ids))
	}
	return out, nil
}

// Task mutation has no method here on purpose, and neither have the field
// edit, the status transition, the priority and severity changes, nor the
// delete. Each is one indivisible operation with its audit entries, and each
// is decided by rules the database layer is the wrong place to hold: the state
// machine and its lifecycle timestamps and commit hashes for a transition
// (SPEC/STATE_MACHINE.md), the per-field audit operation for an edit, the
// fail-fast existence check for a batch, and the BACKLOG-only rule plus the
// subtask guard for a delete. They live in internal/commands, next to the
// validation that decides them, in the transaction that also writes what
// happened.
//
// A second copy here would be unreachable from the binary and therefore
// ungated, which is not a hypothetical: the copy of the status update that used
// to sit at this spot never wrote an audit entry, never touched commit_open or
// commit_close, and cleared started_at/tested_at/closed_at on a reopening while
// leaving completion_summary behind — three ways of being wrong that nothing
// reported, because only the shipped copy was ever exercised (task #188, after
// the same finding closed sprint deletion in task #176).
//
// The one part that is pure persistence — the INSERT itself — did move here,
// as InsertTaskTx, and `task create` runs it.

// GetSubTasks retrieves all direct subtasks of the given parent task ID.
// Tasks are ordered by priority descending, then created_at ascending.
func (db *DB) GetSubTasks(ctx context.Context, parentID int) ([]models.Task, error) {
	rows, err := db.QueryContext(ctx,
		`SELECT t.id, t.title, t.status, t.type, t.functional_requirements, t.technical_requirements, t.acceptance_criteria,
		        t.created_at, t.started_at, t.tested_at, t.closed_at, t.completion_summary,
		        t.commit_open, t.commit_close, t.parent_task_id,
		        t.priority, t.severity,
		        (SELECT COUNT(*) FROM tasks s WHERE s.parent_task_id = t.id) AS subtask_count`+taskDepsSelect+`
		 FROM tasks t WHERE t.parent_task_id = ?
		 ORDER BY t.priority DESC, t.created_at ASC`,
		parentID,
	)
	if err != nil {
		return nil, fmt.Errorf("querying subtasks: %w", err)
	}
	defer rows.Close()

	return scanTasksWithDeps(rows)
}

// CountSubTasksByParents returns a map from parent_task_id to its subtask
// count, restricted to the given parent IDs. Parents with no subtasks are
// absent from the result. One round-trip regardless of the number of parents.
func (db *DB) CountSubTasksByParents(ctx context.Context, parentIDs []int) (map[int]int, error) {
	if len(parentIDs) == 0 {
		return map[int]int{}, nil
	}
	placeholders := db.queryCache.GetPlaceholders(len(parentIDs))
	args := make([]any, len(parentIDs))
	for i, id := range parentIDs {
		args[i] = id
	}
	query := fmt.Sprintf( // #nosec G201 -- only ? placeholders interpolated
		`SELECT parent_task_id, COUNT(*) FROM tasks
		 WHERE parent_task_id IN (%s)
		 GROUP BY parent_task_id`,
		placeholders,
	)
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("counting subtasks: %w", err)
	}
	defer rows.Close()
	counts := make(map[int]int, len(parentIDs))
	for rows.Next() {
		var pid, c int
		if err := rows.Scan(&pid, &c); err != nil {
			return nil, fmt.Errorf("scanning subtask count: %w", err)
		}
		counts[pid] = c
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating subtask count rows: %w", err)
	}
	return counts, nil
}

// GetIncompleteSubTasksByParents returns a map from parent_task_id to the
// list of its subtask IDs that are NOT in COMPLETED status. Parents with
// no incomplete subtasks are absent from the result. One round-trip
// regardless of the number of parents.
func (db *DB) GetIncompleteSubTasksByParents(ctx context.Context, parentIDs []int) (map[int][]int, error) {
	if len(parentIDs) == 0 {
		return map[int][]int{}, nil
	}
	placeholders := db.queryCache.GetPlaceholders(len(parentIDs))
	args := make([]any, 0, len(parentIDs)+1)
	for _, id := range parentIDs {
		args = append(args, id)
	}
	args = append(args, models.StatusCompleted)
	query := fmt.Sprintf( // #nosec G201 -- only ? placeholders interpolated
		`SELECT parent_task_id, id FROM tasks
		 WHERE parent_task_id IN (%s) AND status != ?
		 ORDER BY parent_task_id, id`,
		placeholders,
	)
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("querying incomplete subtasks: %w", err)
	}
	defer rows.Close()
	result := make(map[int][]int, len(parentIDs))
	for rows.Next() {
		var pid, id int
		if err := rows.Scan(&pid, &id); err != nil {
			return nil, fmt.Errorf("scanning incomplete subtask: %w", err)
		}
		result[pid] = append(result[pid], id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating incomplete subtask rows: %w", err)
	}
	return result, nil
}

// taskDepsSelect is the SQL fragment that appends two comma-separated
// columns of dependency IDs (depends_on then blocks) to a tasks query.
// Use together with scanTasksWithDeps. The subqueries are ORDER-BY'd so
// the resulting CSV is stable for callers that depend on order.
const taskDepsSelect = `,
		(SELECT COALESCE(group_concat(d), '') FROM (
			SELECT depends_on_task_id AS d FROM task_dependencies
			WHERE task_id = t.id ORDER BY depends_on_task_id
		)) AS depends_on_csv,
		(SELECT COALESCE(group_concat(b), '') FROM (
			SELECT task_id AS b FROM task_dependencies
			WHERE depends_on_task_id = t.id ORDER BY task_id
		)) AS blocks_csv`

// parseCSVInts parses an unquoted comma-separated list of integers as
// produced by SQLite's group_concat. Returns an empty slice for "".
func parseCSVInts(s string) []int {
	if s == "" {
		return []int{}
	}
	parts := strings.Split(s, ",")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			continue // group_concat output is trusted; skip if somehow malformed
		}
		out = append(out, n)
	}
	return out
}

// scanTasksWithDeps is like scanTasks but expects two extra trailing
// columns (depends_on_csv, blocks_csv) produced by taskDepsSelect, and
// populates Task.DependsOn / Task.Blocks from them. This collapses what
// used to be 2N follow-up queries into the original SELECT.
func scanTasksWithDeps(rows *sql.Rows) ([]models.Task, error) {
	tasks := make([]models.Task, 0, 100)

	var startedAt, testedAt, closedAt, completionSummary sql.NullString
	var commitOpen, commitClose sql.NullString
	var parentTaskID sql.NullInt64
	var dependsOnCSV, blocksCSV string

	for rows.Next() {
		var task models.Task
		startedAt = sql.NullString{}
		testedAt = sql.NullString{}
		closedAt = sql.NullString{}
		completionSummary = sql.NullString{}
		commitOpen = sql.NullString{}
		commitClose = sql.NullString{}
		parentTaskID = sql.NullInt64{}
		dependsOnCSV = ""
		blocksCSV = ""

		err := rows.Scan(
			&task.ID,
			&task.Title,
			&task.Status,
			&task.Type,
			&task.FunctionalRequirements,
			&task.TechnicalRequirements,
			&task.AcceptanceCriteria,
			&task.CreatedAt,
			&startedAt,
			&testedAt,
			&closedAt,
			&completionSummary,
			&commitOpen,
			&commitClose,
			&parentTaskID,
			&task.Priority,
			&task.Severity,
			&task.SubtaskCount,
			&dependsOnCSV,
			&blocksCSV,
		)
		if err != nil {
			return nil, fmt.Errorf("scanning task row: %w", err)
		}

		// Copy each nullable string into a fresh per-iteration variable before
		// taking its address. Taking the address of the loop-external scan
		// variable would make every task in a multi-row result share the same
		// backing storage and serialize the LAST row's values.
		if startedAt.Valid {
			v := startedAt.String
			task.StartedAt = &v
		}
		if testedAt.Valid {
			v := testedAt.String
			task.TestedAt = &v
		}
		if closedAt.Valid {
			v := closedAt.String
			task.ClosedAt = &v
		}
		if completionSummary.Valid {
			v := completionSummary.String
			task.CompletionSummary = &v
		}
		if commitOpen.Valid {
			v := commitOpen.String
			task.CommitOpen = &v
		}
		if commitClose.Valid {
			v := commitClose.String
			task.CommitClose = &v
		}
		if parentTaskID.Valid {
			v := int(parentTaskID.Int64)
			task.ParentTaskID = &v
		}
		task.DependsOn = parseCSVInts(dependsOnCSV)
		task.Blocks = parseCSVInts(blocksCSV)

		tasks = append(tasks, task)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating task rows: %w", err)
	}
	return tasks, nil
}

// GetOpenSprint retrieves the currently open sprint (status = OPEN), with its
// membership resolved. Returns ErrNotFound if no sprint is currently open.
//
// It is the third read of this package that returns a models.Sprint, and it
// answers to the same two rules as the other two: both computed fields are
// populated, and the ids are published in ASCENDING TASK ID, fixed by the
// aggregate's own ORDER BY rather than by the plan that feeds it
// (SPEC/MODELS.md § Sprint Field Constraints). The statement is deliberately the
// same shape as GetSprint's, differing only in its predicate, so the two cannot
// drift apart into two different answers about one sprint.
//
// Only one sprint can be OPEN at a time, which the command layer enforces; the
// LIMIT 1 here is the read's own guard rather than the rule itself.
func (db *DB) GetOpenSprint(ctx context.Context) (*models.Sprint, error) {
	var sprint models.Sprint
	var startedAt sql.NullString
	var closedAt sql.NullString
	var tasksJSON sql.NullString
	var maxTasks sql.NullInt64

	// Single query using JSON aggregation to get sprint data and task IDs, in the
	// order the aggregate states. A sprint with no member task yields '[null]'
	// from the outer join's single NULL row, which parseJSONIntArray reads as the
	// empty set, so the empty case stays [] and never null.
	err := db.QueryRowContext(ctx,
		`SELECT
			s.id, s.status, s.title, s.description, s.created_at, s.started_at, s.closed_at, s.max_tasks, s.order_index,
			COALESCE(json_group_array(DISTINCT st.task_id ORDER BY st.task_id), '[]') as tasks
		 FROM sprints s
		 LEFT JOIN sprint_tasks st ON s.id = st.sprint_id
		 WHERE s.status = ?
		 GROUP BY s.id
		 LIMIT 1`,
		models.SprintOpen,
	).Scan(
		&sprint.ID,
		&sprint.Status,
		&sprint.Title,
		&sprint.Description,
		&sprint.CreatedAt,
		&startedAt,
		&closedAt,
		&maxTasks,
		&sprint.Order,
		&tasksJSON,
	)

	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("%w: no sprint is currently open. Use 'rmp sprint start <id>' to open a sprint first", utils.ErrNotFound)
		}
		return nil, fmt.Errorf("querying open sprint: %w", err)
	}

	if startedAt.Valid {
		sprint.StartedAt = &startedAt.String
	}
	if closedAt.Valid {
		sprint.ClosedAt = &closedAt.String
	}
	if maxTasks.Valid {
		v := int(maxTasks.Int64)
		sprint.MaxTasks = &v
	}

	// Parse task IDs from JSON array
	if tasksJSON.Valid && tasksJSON.String != "" && tasksJSON.String != "[]" {
		tasks, err := parseJSONIntArray(tasksJSON.String)
		if err != nil {
			return nil, fmt.Errorf("parsing sprint tasks: %w", err)
		}
		sprint.Tasks = tasks
		sprint.TaskCount = len(tasks)
	} else {
		sprint.Tasks = []int{}
		sprint.TaskCount = 0
	}

	return &sprint, nil
}

// GetNextTasks retrieves the next N open tasks from the currently open sprint.
// Tasks are ordered by sprint task position (task_order) alone.
// Only returns tasks with status SPRINT, DOING, or TESTING.
//
// THERE IS NO TIEBREAKER, because there are no ties. The query reads a single
// sprint and position is unique within one sprint (SPEC/DATABASE.md § Position
// Uniqueness Within a Sprint), so ORDER BY st.position ASC already places every
// row at exactly one rank and repeating the call over unchanged data returns the
// same tasks in the same sequence. The t.priority DESC key this ORDER BY used to
// carry could never fire once the order became total, and carrying it implied a
// promotion rule that does not exist: the planned order is the answer to "what
// do I do next", and a task's priority is what the plan was built from, not a
// second chance to override it (SPEC/COMMANDS.md § Get Next Tasks (next)).
func (db *DB) GetNextTasks(ctx context.Context, limit int) ([]models.Task, error) {
	if limit < 1 {
		limit = 1
	}
	if limit > models.MaxTaskLimit {
		limit = models.MaxTaskLimit
	}

	// First, get the open sprint ID
	var sprintID int
	err := db.QueryRowContext(ctx,
		"SELECT id FROM sprints WHERE status = ? LIMIT 1",
		models.SprintOpen,
	).Scan(&sprintID)

	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("%w: no sprint is currently open. Use 'rmp sprint start <id>' to open a sprint first", utils.ErrNotFound)
		}
		return nil, fmt.Errorf("querying open sprint: %w", err)
	}

	// Get open tasks from the sprint, ordered by sprint task position
	query := `SELECT t.id, t.title, t.status, t.type, t.functional_requirements, t.technical_requirements,
		         t.acceptance_criteria, t.created_at, t.started_at, t.tested_at,
		         t.closed_at, t.completion_summary,
		         t.commit_open, t.commit_close, t.parent_task_id,
		         t.priority, t.severity,
		         (SELECT COUNT(*) FROM tasks s WHERE s.parent_task_id = t.id) AS subtask_count` + taskDepsSelect + `
		      FROM tasks t
		      INNER JOIN sprint_tasks st ON t.id = st.task_id
		      WHERE st.sprint_id = ?
		        AND t.status IN ` + sqlActiveTaskStatuses + `
		      ORDER BY st.position ASC
		      LIMIT ?`

	rows, err := db.QueryContext(ctx, query, sprintID, limit)
	if err != nil {
		return nil, fmt.Errorf("querying next tasks: %w", err)
	}
	defer rows.Close()

	return scanTasksWithDeps(rows)
}

// ==================== TASK DEPENDENCY QUERIES ====================

// auditDependencyPair is one side of the mirrored pair of audit entries a
// dependency change writes: the task whose history the entry belongs to, and
// the other task of the pair, which the entry names.
type auditDependencyPair struct {
	entity  int
	related int
}

// auditDependencyPairs returns the two sides of a dependency change in the
// order they are written, dependent first. Both TASK_ADD_DEP and
// TASK_REMOVE_DEP use the same arrangement (SPEC/COMMANDS.md § Remove Task
// Dependency), so it is spelled out once rather than twice with a transposition
// that has to be read carefully to be believed.
func auditDependencyPairs(taskID, depID int) [2]auditDependencyPair {
	return [2]auditDependencyPair{
		{entity: taskID, related: depID},
		{entity: depID, related: taskID},
	}
}

// AddTaskDependencyWithAudit adds a dependency and writes audit entries in a single transaction.
func (db *DB) AddTaskDependencyWithAudit(ctx context.Context, taskID, depID int) error {
	// Self-dependency check and circular check run before opening the
	// transaction to fail fast.
	if taskID == depID {
		return fmt.Errorf("%w: task cannot depend on itself", utils.ErrValidation)
	}
	wouldCycle, err := db.hasTransitiveDependency(ctx, depID, taskID)
	if err != nil {
		return fmt.Errorf("checking circular dependency: %w", err)
	}
	if wouldCycle {
		return fmt.Errorf("%w: adding dependency would create a circular dependency between task #%d and task #%d",
			utils.ErrValidation, taskID, depID)
	}

	now := utils.NowISO8601()

	return db.WithTransaction(func(tx *sql.Tx) error {
		if _, err := tx.Exec(
			`INSERT OR IGNORE INTO task_dependencies (task_id, depends_on_task_id) VALUES (?, ?)`,
			taskID, depID,
		); err != nil {
			return fmt.Errorf("inserting task dependency: %w", err)
		}

		// Two entries, one against each task of the pair, each naming the other
		// one. Naming the counterpart is what makes an entry state WHICH
		// dependency it concerns: without it the two entries of one invocation
		// are indistinguishable from the two of any other (SPEC/COMMANDS.md §
		// Add Task Dependency).
		audit := NewAuditWriter(tx)
		defer audit.Close() //nolint:errcheck // releasing the statement; the transaction releases it too
		for _, pair := range auditDependencyPairs(taskID, depID) {
			if err := audit.Log(models.OpTaskAddDep, models.EntityTask, pair.entity, now,
				WithRelatedEntity(pair.related)); err != nil {
				return err
			}
		}
		return nil
	})
}

// RemoveTaskDependencyWithAudit removes a dependency and writes audit entries in a single transaction.
func (db *DB) RemoveTaskDependencyWithAudit(ctx context.Context, taskID, depID int) error {
	now := utils.NowISO8601()

	return db.WithTransaction(func(tx *sql.Tx) error {
		result, err := tx.Exec(
			`DELETE FROM task_dependencies WHERE task_id = ? AND depends_on_task_id = ?`,
			taskID, depID,
		)
		if err != nil {
			return fmt.Errorf("deleting task dependency: %w", err)
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("checking rows affected: %w", err)
		}
		if affected == 0 {
			return fmt.Errorf("%w: dependency from task #%d to task #%d not found", utils.ErrNotFound, taskID, depID)
		}

		// The same mirrored pair the addition writes; see auditDependencyPairs.
		audit := NewAuditWriter(tx)
		defer audit.Close() //nolint:errcheck // releasing the statement; the transaction releases it too
		for _, pair := range auditDependencyPairs(taskID, depID) {
			if err := audit.Log(models.OpTaskRemoveDep, models.EntityTask, pair.entity, now,
				WithRelatedEntity(pair.related)); err != nil {
				return err
			}
		}
		return nil
	})
}

// GetBlockers returns tasks that are blocking taskID (tasks that taskID depends on and are not COMPLETED).
func (db *DB) GetBlockers(ctx context.Context, taskID int) ([]models.Task, error) {
	rows, err := db.QueryContext(ctx,
		`SELECT t.id, t.title, t.status, t.type, t.functional_requirements, t.technical_requirements, t.acceptance_criteria,
		        t.created_at, t.started_at, t.tested_at, t.closed_at, t.completion_summary,
		        t.commit_open, t.commit_close, t.parent_task_id,
		        t.priority, t.severity,
		        (SELECT COUNT(*) FROM tasks s WHERE s.parent_task_id = t.id) AS subtask_count`+taskDepsSelect+`
		 FROM tasks t
		 INNER JOIN task_dependencies td ON t.id = td.depends_on_task_id
		 WHERE td.task_id = ? AND t.status != ?
		 ORDER BY t.priority DESC, t.created_at ASC`,
		taskID, models.StatusCompleted,
	)
	if err != nil {
		return nil, fmt.Errorf("querying blockers: %w", err)
	}
	defer rows.Close()
	return scanTasksWithDeps(rows)
}

// GetBlocking returns tasks that depend on taskID (tasks this task is blocking).
func (db *DB) GetBlocking(ctx context.Context, taskID int) ([]models.Task, error) {
	rows, err := db.QueryContext(ctx,
		`SELECT t.id, t.title, t.status, t.type, t.functional_requirements, t.technical_requirements, t.acceptance_criteria,
		        t.created_at, t.started_at, t.tested_at, t.closed_at, t.completion_summary,
		        t.commit_open, t.commit_close, t.parent_task_id,
		        t.priority, t.severity,
		        (SELECT COUNT(*) FROM tasks s WHERE s.parent_task_id = t.id) AS subtask_count`+taskDepsSelect+`
		 FROM tasks t
		 INNER JOIN task_dependencies td ON t.id = td.task_id
		 WHERE td.depends_on_task_id = ?
		 ORDER BY t.priority DESC, t.created_at ASC`,
		taskID,
	)
	if err != nil {
		return nil, fmt.Errorf("querying blocking tasks: %w", err)
	}
	defer rows.Close()
	return scanTasksWithDeps(rows)
}

// GetIncompleteDependenciesByTasks returns a map from task_id to the list of
// task IDs it depends on that are NOT in COMPLETED status. Tasks with no
// incomplete dependencies are absent from the result. One round-trip
// regardless of the number of tasks queried.
func (db *DB) GetIncompleteDependenciesByTasks(ctx context.Context, taskIDs []int) (map[int][]int, error) {
	if len(taskIDs) == 0 {
		return map[int][]int{}, nil
	}
	placeholders := db.queryCache.GetPlaceholders(len(taskIDs))
	args := make([]any, 0, len(taskIDs)+1)
	for _, id := range taskIDs {
		args = append(args, id)
	}
	args = append(args, models.StatusCompleted)
	query := fmt.Sprintf( // #nosec G201 -- only ? placeholders interpolated
		`SELECT td.task_id, td.depends_on_task_id
		 FROM task_dependencies td
		 INNER JOIN tasks t ON t.id = td.depends_on_task_id
		 WHERE td.task_id IN (%s) AND t.status != ?
		 ORDER BY td.task_id, td.depends_on_task_id`,
		placeholders,
	)
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("querying incomplete dependencies: %w", err)
	}
	defer rows.Close()
	result := make(map[int][]int, len(taskIDs))
	for rows.Next() {
		var tid, depID int
		if err := rows.Scan(&tid, &depID); err != nil {
			return nil, fmt.Errorf("scanning incomplete dependency: %w", err)
		}
		result[tid] = append(result[tid], depID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating incomplete dependency rows: %w", err)
	}
	return result, nil
}

// hasTransitiveDependency checks if fromID transitively depends on targetID.
// Returns true if there is a path fromID →...→ targetID through
// task_dependencies, computed via a single recursive CTE in SQLite.
func (db *DB) hasTransitiveDependency(ctx context.Context, fromID, targetID int) (bool, error) {
	if fromID == targetID {
		return true, nil
	}
	const query = `
		WITH RECURSIVE deps(id) AS (
			SELECT depends_on_task_id FROM task_dependencies WHERE task_id = ?
			UNION
			SELECT td.depends_on_task_id
			FROM task_dependencies td
			JOIN deps ON td.task_id = deps.id
		)
		SELECT 1 FROM deps WHERE id = ? LIMIT 1`
	var found int
	err := db.QueryRowContext(ctx, query, fromID, targetID).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("checking transitive dependency: %w", err)
	}
	return found == 1, nil
}

// ==================== SPRINT QUERIES ====================

// NextSprintOrderTx returns the execution order a sprint created without
// --order takes: MAX(order_index)+1, so the first sprint of an empty roadmap
// gets 1.
//
// It takes a transaction rather than a connection on purpose. The read and the
// INSERT that consumes it must be one atomic step, or two concurrent creations
// read the same MAX and both try to write it; the idx_sprints_order unique
// index is only the final backstop, and a collision there surfaces as
// utils.ErrAlreadyExists (exit code 5). See SPEC/DATABASE.md § Create Sprint
// and § Transactional Atomicity Guarantees #6.
func NextSprintOrderTx(tx *sql.Tx) (int, error) {
	var next int
	if err := tx.QueryRow(
		`SELECT COALESCE(MAX(order_index), 0) + 1 FROM sprints`,
	).Scan(&next); err != nil {
		return 0, fmt.Errorf("computing next sprint order: %w", err)
	}
	return next, nil
}

// InsertSprintTx inserts one sprint row inside an existing transaction and
// returns its id. sprint.Order must already hold the execution order, whether
// the caller was given one or took it from NextSprintOrderTx.
//
// This is the only implementation of the sprint INSERT, for the reason recorded
// on InsertTaskTx. The error is returned unwrapped so the caller can recognise
// an idx_sprints_order collision with IsUniqueConstraintErr and name the order
// that collided.
func InsertSprintTx(tx *sql.Tx, sprint *models.Sprint) (int, error) {
	result, err := tx.Exec(
		`INSERT INTO sprints (status, title, description, created_at, max_tasks, order_index) VALUES (?, ?, ?, ?, ?, ?)`,
		sprint.Status, sprint.Title, sprint.Description, sprint.CreatedAt, sprint.MaxTasks, sprint.Order,
	)
	if err != nil {
		return 0, err
	}

	id, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}

	return int(id), nil
}

// GetSprint retrieves a sprint by ID, with its membership resolved.
//
// One round trip: the sprint row and its member task ids come back together,
// the ids aggregated into a JSON array, so reading a sprint never costs a
// second statement and never one per member task.
//
// The id order is ASCENDING TASK ID, and it is the aggregate's own ORDER BY
// that fixes it. That is the order SPEC/MODELS.md § Sprint Field Constraints
// requires of the Tasks field, and stating it here is not decoration: without
// it the result would still arrive sorted, but only because DISTINCT dedupes
// through a sorted ephemeral index and because the join happens to walk
// the primary-key index in (sprint_id, task_id) order. Both are properties of
// the current query plan, not of the statement, and a specified order may not
// rest on either. The grouped listing read states the same order for the same
// reason (see groupedSprintMembershipQuery).
//
// Ascending id is deliberately NOT the sprint's planned execution order: that
// one is sprint_tasks.position and is published by the sprint task listings
// (SPEC/DATABASE.md § List by Sprint).
func (db *DB) GetSprint(ctx context.Context, id int) (*models.Sprint, error) {
	var sprint models.Sprint
	var startedAt sql.NullString
	var closedAt sql.NullString
	var tasksJSON sql.NullString
	var maxTasks sql.NullInt64

	// Single query using JSON aggregation to get sprint data and task IDs.
	// json_group_array returns a JSON array of task IDs, ordered by the
	// aggregate's own ORDER BY rather than by the plan that feeds it. A sprint
	// with no member task yields '[null]' from the outer join's single NULL row,
	// which parseJSONIntArray reads as the empty set.
	err := db.QueryRowContext(ctx,
		`SELECT
			s.id, s.status, s.title, s.description, s.created_at, s.started_at, s.closed_at, s.max_tasks, s.order_index,
			COALESCE(json_group_array(DISTINCT st.task_id ORDER BY st.task_id), '[]') as tasks
		 FROM sprints s
		 LEFT JOIN sprint_tasks st ON s.id = st.sprint_id
		 WHERE s.id = ?
		 GROUP BY s.id`,
		id,
	).Scan(
		&sprint.ID,
		&sprint.Status,
		&sprint.Title,
		&sprint.Description,
		&sprint.CreatedAt,
		&startedAt,
		&closedAt,
		&maxTasks,
		&sprint.Order,
		&tasksJSON,
	)

	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("%w: sprint %d", utils.ErrNotFound, id)
		}
		return nil, fmt.Errorf("querying sprint: %w", err)
	}

	if startedAt.Valid {
		sprint.StartedAt = &startedAt.String
	}
	if closedAt.Valid {
		sprint.ClosedAt = &closedAt.String
	}
	if maxTasks.Valid {
		v := int(maxTasks.Int64)
		sprint.MaxTasks = &v
	}

	// Parse task IDs from JSON array
	if tasksJSON.Valid && tasksJSON.String != "" && tasksJSON.String != "[]" {
		tasks, err := parseJSONIntArray(tasksJSON.String)
		if err != nil {
			return nil, fmt.Errorf("parsing sprint tasks: %w", err)
		}
		sprint.Tasks = tasks
		sprint.TaskCount = len(tasks)
	} else {
		sprint.Tasks = []int{}
		sprint.TaskCount = 0
	}

	return &sprint, nil
}

// parseJSONIntArray parses a JSON array of integers into a Go []int.
// Example: '[1,2,3]' -> []int{1, 2, 3}
// Handles edge cases like '[null]' (empty result from json_group_array).
func parseJSONIntArray(jsonStr string) ([]int, error) {
	if jsonStr == "" || jsonStr == "[]" || jsonStr == "[null]" {
		return []int{}, nil
	}

	var result []int
	if err := json.Unmarshal([]byte(jsonStr), &result); err != nil {
		return nil, fmt.Errorf("parsing JSON array: %w", err)
	}

	return result, nil
}

// groupedSprintMembershipQuery returns the grouped membership read of
// SPEC/DATABASE.md § Read the Membership of Many Sprints (Grouped) for an IN
// list of the given placeholders: the member task ids of several sprints at
// once, so a listing resolves every sprint it returns in ONE statement instead
// of one per sprint.
//
// It reads sprint_tasks alone and joins nothing, because membership is a
// sprint_tasks row: the answer is a set of ids per sprint, so no tasks row is
// fetched to produce it. It applies no predicate on task status either, for the
// same reason — status is a tasks column — so a member task in BACKLOG status
// is included and counted (SPEC/STATE_MACHINE.md § Sprint Membership and the
// BACKLOG Status).
//
// The ORDER BY is stated, not inherited from the plan: sprint_id ascending
// groups each sprint's rows together so the result is walkable in one pass, and
// task_id ascending fixes the order the Tasks field publishes
// (SPEC/MODELS.md § Sprint Field Constraints). Neither column is the sprint's
// planned execution order, which is sprint_tasks.position.
//
// The index of the sprint_tasks primary key covers the statement exactly —
// (sprint_id, task_id),
// the leading column for the IN lookup and the pair for the ordering — so it
// plans as a covering index search with no sort step and no table row read.
//
// It is a function rather than a constant because the IN list has one
// placeholder per id. Assembly is separated from execution so the index tests
// can plan the exact SQL production runs, rather than a lookalike.
func groupedSprintMembershipQuery(placeholders string) string {
	return fmt.Sprintf( // #nosec G201 -- only ? placeholders are interpolated; every id is bound
		`SELECT sprint_id, task_id
	 FROM sprint_tasks
	 WHERE sprint_id IN (%s)
	 ORDER BY sprint_id ASC, task_id ASC`,
		placeholders,
	)
}

// tasksBySprints returns the member task ids of each of the given sprints, keyed
// by sprint id, in ONE statement whatever the number of sprints.
//
// A sprint that holds no task is ABSENT from the map, exactly as in
// GetSprintsByTasks and CountTaskCommentsBySprint: it has no sprint_tasks row, so
// the absence of an entry is the answer, and the caller reads a missing key as
// the empty set. Callers publishing the value MUST turn that nil into an empty
// slice, never a JSON null (SPEC/DATA_FORMATS.md § Implementation Notes, Empty
// arrays); resolveSprintMembership below is where that happens.
//
// An empty id set issues no statement at all and returns an empty map. The id
// set is bound as one placeholder per id in a single statement, so it carries
// the same bind-variable ceiling as the sibling grouped reads and, for the same
// reason, applies no chunking.
func (db *DB) tasksBySprints(ctx context.Context, sprintIDs []int) (map[int][]int, error) {
	membership := make(map[int][]int, len(sprintIDs))
	if len(sprintIDs) == 0 {
		return membership, nil
	}

	args := make([]any, len(sprintIDs))
	for i, id := range sprintIDs {
		args[i] = id
	}

	rows, err := db.QueryContext(ctx, groupedSprintMembershipQuery(db.Placeholders(len(sprintIDs))), args...)
	if err != nil {
		return nil, fmt.Errorf("querying sprint membership: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var sprintID, taskID int
		if err := rows.Scan(&sprintID, &taskID); err != nil {
			return nil, fmt.Errorf("scanning sprint membership: %w", err)
		}
		membership[sprintID] = append(membership[sprintID], taskID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating sprint membership rows: %w", err)
	}
	return membership, nil
}

// resolveSprintMembership fills in the two computed fields of every sprint of a
// listing — Tasks and TaskCount — from ONE grouped read over the sprint ids the
// listing already holds.
//
// Both fields are populated for every sprint, because SPEC/MODELS.md § Sprint
// requires it of every read that returns a Sprint object: a listing that left
// them at their zero values would report `"tasks": null` and `"task_count": 0`
// for sprints that hold work, and would disagree with GetSprint about the same
// sprint read at the same moment.
//
// TaskCount is the length of the ids just read, never a COUNT(*) of its own, so
// the two fields are two readings of one result and cannot diverge. A sprint
// with no member task gets the empty slice and zero, and the empty slice is
// allocated rather than left nil so it marshals as `[]` and not `null`.
func (db *DB) resolveSprintMembership(ctx context.Context, sprints []models.Sprint) error {
	if len(sprints) == 0 {
		return nil
	}

	ids := make([]int, len(sprints))
	for i := range sprints {
		ids[i] = sprints[i].ID
	}

	membership, err := db.tasksBySprints(ctx, ids)
	if err != nil {
		return err
	}

	for i := range sprints {
		tasks := membership[sprints[i].ID]
		if tasks == nil {
			tasks = []int{}
		}
		sprints[i].Tasks = tasks
		sprints[i].TaskCount = len(tasks)
	}
	return nil
}

// ListSprints retrieves all sprints, optionally narrowed to one status, with the
// membership of every returned sprint resolved.
//
// The result is ordered by Order ascending — the roadmap's planned execution
// order, lowest first (SPEC/COMMANDS.md § List Sprints, Result Ordering). Order
// is unique and NOT NULL across the roadmap, so the sequence is total: every
// sprint sits at exactly one position, and repeating the read over unchanged
// data returns the same sequence. The --status filter narrows WHICH sprints the
// slice contains and never reorders the ones it keeps.
//
// Every Sprint object it returns carries Tasks and TaskCount populated, exactly
// as GetSprint returns them for the same sprint: same ids, same ascending order,
// same count (SPEC/COMMANDS.md § List Sprints). The --status filter selects which
// SPRINTS the array contains and never touches the membership of the sprints it
// keeps.
//
// The cost is TWO statements whatever the number of sprints: one read of
// sprints, then one grouped read of the membership of all of them. No statement
// is issued per sprint and none per returned id; a roadmap with no sprint (or
// none matching the filter) costs one, because the grouped read is skipped
// outright rather than sent with an empty IN list.
func (db *DB) ListSprints(ctx context.Context, status *models.SprintStatus) ([]models.Sprint, error) {
	query := `SELECT id, status, title, description, created_at, started_at, closed_at, max_tasks, order_index FROM sprints WHERE 1=1`
	args := []any{}

	if status != nil {
		query += " AND status = ?"
		args = append(args, string(*status))
	}

	// Sprints come back in the roadmap's PLANNED execution order: order_index
	// ascending, lowest first (SPEC/COMMANDS.md § List Sprints, Result Ordering).
	// order_index is the field a sprint carries for exactly that purpose, and it
	// is the published order of this command, not an incidental property of the
	// query — a caller may rely on it.
	//
	// The ordering is TOTAL, so no tie-break is needed and none is specified:
	// order_index is NOT NULL and unique across the roadmap (idx_sprints_order,
	// SPEC/DATABASE.md § sprints Table), so no two sprints can share a position
	// and none can lack one.
	//
	// The clause sits AFTER the optional status predicate on purpose: --status
	// narrows WHICH sprints the result contains and never reorders the ones it
	// keeps, which are returned in the same relative sequence they hold in the
	// unfiltered listing.
	query += " ORDER BY order_index ASC"

	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("listing sprints: %w", err)
	}
	defer rows.Close()

	// Initialize to a non-nil empty slice so an empty result marshals to JSON
	// `[]`, not `null`, per SPEC/DATA_FORMATS.md Implementation Notes #6
	// (finding #53).
	sprints := []models.Sprint{}
	for rows.Next() {
		var sprint models.Sprint
		var startedAt sql.NullString
		var closedAt sql.NullString
		var maxTasks sql.NullInt64

		err := rows.Scan(
			&sprint.ID,
			&sprint.Status,
			&sprint.Title,
			&sprint.Description,
			&sprint.CreatedAt,
			&startedAt,
			&closedAt,
			&maxTasks,
			&sprint.Order,
		)
		if err != nil {
			return nil, fmt.Errorf("scanning sprint row: %w", err)
		}

		if startedAt.Valid {
			sprint.StartedAt = &startedAt.String
		}
		if closedAt.Valid {
			sprint.ClosedAt = &closedAt.String
		}
		if maxTasks.Valid {
			v := int(maxTasks.Int64)
			sprint.MaxTasks = &v
		}

		sprints = append(sprints, sprint)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating sprint rows: %w", err)
	}

	// The rows are closed before the second statement is issued, so the two reads
	// never hold two connections of the pool at once.
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("closing sprint rows: %w", err)
	}

	if err := db.resolveSprintMembership(ctx, sprints); err != nil {
		return nil, err
	}

	return sprints, nil
}

// Sprint mutation has no method here on purpose, for the reason recorded above
// InsertTaskTx: the update of a sprint's fields and the transitions of its
// status are inseparable from the rules that admit them — the CLOSED-order
// immutability check, the --order collision mapped to exit code 5, the
// one-open-sprint rule, the active-task check behind --force — and from the
// audit entries they owe. They live in sprintUpdate, sprintStart, sprintClose
// and sprintReopen in internal/commands.
//
// The copy of the field update that used to sit here reached sprints.description
// with no validation at all, below every free-text rule the command layer
// enforces, and no caller: it was a route around those rules waiting for one
// (task #188, finding recorded on it).

// Sprint deletion has no method here on purpose. The whole operation — the
// member tasks' reset to BACKLOG, the removal of the sprint_tasks rows, the
// DELETE of the sprints row and the SPRINT_DELETE audit entry, in one
// transaction (SPEC/DATABASE.md § Transactional Atomicity Guarantees, finding
// #65) — lives in sprintRemove in internal/commands/sprint_crud.go, next to
// every other sprint mutation. A second copy here would be unreachable from
// the binary and therefore ungated: the copy that used to sit at this spot had
// silently missed the finding-#49 fix that clears started_at, tested_at,
// closed_at and completion_summary on the reset, because only the shipped copy
// was ever exercised.

// sprintTasksLookupQuery is the membership lookup the index of the sprint_tasks
// primary key serves (SPEC/DATABASE.md § Performance Optimization). It is a named
// constant so the index tests can take the query plan of the exact SQL
// production runs, rather than of a lookalike.
const sprintTasksLookupQuery = `SELECT task_id FROM sprint_tasks WHERE sprint_id = ? ORDER BY task_id`

// GetSprintTasks retrieves all tasks in a sprint.
func (db *DB) GetSprintTasks(ctx context.Context, sprintID int) ([]int, error) {
	rows, err := db.QueryContext(ctx,
		sprintTasksLookupQuery,
		sprintID,
	)
	if err != nil {
		return nil, fmt.Errorf("querying sprint tasks: %w", err)
	}
	defer rows.Close()

	var tasks []int
	for rows.Next() {
		var taskID int
		if err := rows.Scan(&taskID); err != nil {
			return nil, fmt.Errorf("scanning task id: %w", err)
		}
		tasks = append(tasks, taskID)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating task ids: %w", err)
	}

	return tasks, nil
}

// SprintRef identifies one sprint by the two values that name it without
// ambiguity: its title and its id. The title alone does not identify a sprint —
// SPEC/MODELS.md § Sprint requires it and caps its length but places no
// uniqueness constraint on it, so two sprints of one roadmap may carry the same
// title — while the id is the primary key.
//
// It is the value of the grouped sprint resolution below, not a domain model: it
// carries what a caller needs to name a task's sprint, and deliberately not a
// partially populated models.Sprint, which would look like a whole sprint while
// carrying only two of its fields.
type SprintRef struct {
	Title string
	ID    int
}

// groupedTaskSprintsQuery returns the grouped sprint resolution of
// SPEC/DATABASE.md § Resolve the Sprint of Many Tasks (Grouped) for an IN list of
// the given placeholders. The ORDER BY is task_id ascending, which makes the
// result walkable in one pass against a caller-side set of task ids; no
// tie-breaker is needed, because sprint_tasks.task_id is UNIQUE and the query
// therefore returns at most one row per task.
//
// It is a function rather than a constant because the IN list has one
// placeholder per id. Assembly is separated from execution so the index tests can
// plan the exact SQL production runs, rather than a lookalike.
func groupedTaskSprintsQuery(placeholders string) string {
	return fmt.Sprintf( // #nosec G201 -- only ? placeholders are interpolated; every id is bound
		`SELECT st.task_id, s.id, s.title
	 FROM sprint_tasks st
	 INNER JOIN sprints s ON s.id = st.sprint_id
	 WHERE st.task_id IN (%s)
	 ORDER BY st.task_id ASC`,
		placeholders,
	)
}

// ListSprintTitles returns the id and title of every sprint of the roadmap, in
// the sprints' planned execution order (order_index ascending), and nothing else
// (SPEC/DATABASE.md § List Sprint Titles).
//
// It is the web tasks page's sprint read: the page offers one option per sprint
// in its sprint filter, labelled by the sprint's id and title, and accepts a
// sprint parameter only when it names one of these ids. The statement reads
// sprints alone: it joins nothing and reads no membership. order_index is unique
// (idx_sprints_order), so the order is total and the index serves it with no sort
// step. An empty roadmap yields a non-nil empty slice.
func (db *DB) ListSprintTitles(ctx context.Context) ([]SprintRef, error) {
	rows, err := db.QueryContext(ctx, `SELECT id, title FROM sprints ORDER BY order_index ASC`)
	if err != nil {
		return nil, fmt.Errorf("listing sprint titles: %w", err)
	}
	defer rows.Close()

	sprints := []SprintRef{}
	for rows.Next() {
		var sprint SprintRef
		if err := rows.Scan(&sprint.ID, &sprint.Title); err != nil {
			return nil, fmt.Errorf("scanning sprint title: %w", err)
		}
		sprints = append(sprints, sprint)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating sprint title rows: %w", err)
	}
	return sprints, nil
}

// CountTasks returns the number of tasks the roadmap holds, of any status, and
// nothing else (SPEC/DATABASE.md § Count Roadmap Tasks). It takes no parameter.
//
// It is the web tasks page's third read, issued only when the page's filtered
// list is empty and its task read carried at least one filter predicate: it tells
// a roadmap that holds no task from one whose tasks the filters all exclude
// (SPEC/WEB.md § Roadmap Tasks Page, Empty states and Read cost). It is
// read-only and never writes an audit entry.
func (db *DB) CountTasks(ctx context.Context) (int, error) {
	var total int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM tasks`).Scan(&total); err != nil {
		return 0, fmt.Errorf("counting tasks: %w", err)
	}
	return total, nil
}

// GetSprintsByTasks returns the sprint each of the given tasks belongs to, keyed
// by task id, in ONE statement whatever the number of tasks.
//
// This is the read the web interface MUST use to name the sprint in every row of
// its tasks page's list: one row per rendered task means the sprint of every
// rendered task is needed, and resolving them one row at a time would reintroduce
// the N+1 pattern the project has removed elsewhere (SPEC/WEB.md § Roadmap Tasks
// Page, Read cost; SPEC/DATABASE.md § Resolve the Sprint of Many Tasks (Grouped)).
//
// A task that belongs to no sprint is ABSENT from the map, exactly as in
// CountTaskCommentsBySprint and CountSubTasksByParents: it has no sprint_tasks row,
// so the absence of an entry is the answer, and the zero value a caller reads for
// a missing key is the zero SprintRef. At most one entry exists per task, which
// the schema guarantees rather than the query: sprint_tasks.task_id carries a
// UNIQUE constraint (SPEC/DATABASE.md § sprint_tasks Table). The inner join drops
// nothing, because sprint_id is NOT NULL and carries a foreign key to sprints(id).
//
// An empty id set issues no statement at all and returns an empty map. Duplicate
// ids in the input are harmless; each row is returned once. The id set is bound as
// one placeholder per id in a single statement, so it carries the same
// bind-variable ceiling as the sibling grouped reads named above, and for the same
// reason applies no chunking.
func (db *DB) GetSprintsByTasks(ctx context.Context, taskIDs []int) (map[int]SprintRef, error) {
	sprints := make(map[int]SprintRef, len(taskIDs))
	if len(taskIDs) == 0 {
		return sprints, nil
	}

	args := make([]any, len(taskIDs))
	for i, id := range taskIDs {
		args[i] = id
	}

	rows, err := db.QueryContext(ctx, groupedTaskSprintsQuery(db.Placeholders(len(taskIDs))), args...)
	if err != nil {
		return nil, fmt.Errorf("querying sprints by task: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var taskID int
		var sprint SprintRef
		if err := rows.Scan(&taskID, &sprint.ID, &sprint.Title); err != nil {
			return nil, fmt.Errorf("scanning task sprint: %w", err)
		}
		sprints[taskID] = sprint
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating task sprint rows: %w", err)
	}
	return sprints, nil
}

// RelatedTask is one row of the related-tasks read: the four columns a row of the
// web task page's Relationships card shows, and the parent id the caller groups
// the subtasks by (SPEC/DATABASE.md § List the Related Tasks of One Task). It is
// deliberately not a partially populated models.Task. ParentTaskID is nil for a
// task that has no parent.
type RelatedTask struct {
	ParentTaskID *int
	Title        string
	Type         models.TaskType
	Status       models.TaskStatus
	ID           int
}

// relatedTasksQuery is the one fixed statement of SPEC/DATABASE.md § List the
// Related Tasks of One Task. The same task id is bound to its three placeholders:
// the first predicate selects the tasks the given task depends on, the second the
// tasks that depend on it, and the third its direct subtasks. A task matching more
// than one predicate is returned once. It is a named constant so the index tests
// plan the exact SQL production runs.
const relatedTasksQuery = `SELECT t.id, t.type, t.title, t.status, t.parent_task_id
FROM tasks t
WHERE t.id IN (SELECT depends_on_task_id FROM task_dependencies WHERE task_id = ?)
   OR t.id IN (SELECT task_id FROM task_dependencies WHERE depends_on_task_id = ?)
   OR t.parent_task_id = ?
ORDER BY t.id ASC`

// ListRelatedTasks returns, in ONE statement, every task related to the given
// task: the tasks it depends on, the tasks that depend on it, and its direct
// subtasks (one level only), in id ascending order (SPEC/DATABASE.md § List the
// Related Tasks of One Task).
//
// The result is one set, not three lists: the caller forms the groups, placing
// the dependency groups in the order of the task's depends_on and blocks fields
// and taking the subtasks as the rows whose ParentTaskID is the given id. The
// statement is the same whatever the task's relationships and is issued even
// when the task has none; it then returns a non-nil empty slice. It is read-only
// and never writes an audit entry.
func (db *DB) ListRelatedTasks(ctx context.Context, taskID int) ([]RelatedTask, error) {
	rows, err := db.QueryContext(ctx, relatedTasksQuery, taskID, taskID, taskID)
	if err != nil {
		return nil, fmt.Errorf("listing related tasks: %w", err)
	}
	defer rows.Close()

	related := []RelatedTask{}
	for rows.Next() {
		var task RelatedTask
		var parent sql.NullInt64
		if err := rows.Scan(&task.ID, &task.Type, &task.Title, &task.Status, &parent); err != nil {
			return nil, fmt.Errorf("scanning related task: %w", err)
		}
		if parent.Valid {
			id := int(parent.Int64)
			task.ParentTaskID = &id
		}
		related = append(related, task)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating related task rows: %w", err)
	}
	return related, nil
}

// TaskState is the lean projection of a task: its id, status and severity, and
// nothing else. It is what a command reads of a set of tasks when it only
// decides on them or counts them, and publishes none of them
// (SPEC/IMPLEMENTATION.md, "Read only the columns the caller uses"). Reading the
// complete models.Task there would also read every text column, the subtask
// count and both dependency sets of every task, to use none of them.
type TaskState struct {
	Status   models.TaskStatus
	ID       int
	Severity int
}

// scanTaskStates collects rows of (id, status, severity).
func scanTaskStates(rows *sql.Rows) ([]TaskState, error) {
	states := []TaskState{}
	for rows.Next() {
		var st TaskState
		if err := rows.Scan(&st.ID, &st.Status, &st.Severity); err != nil {
			return nil, fmt.Errorf("scanning task state: %w", err)
		}
		states = append(states, st)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating task states: %w", err)
	}
	return states, nil
}

// GetTaskStates reads the lean projection of the tasks with the given ids,
// ordered by id ascending. It returns exactly the tasks, in exactly the order,
// GetTasks returns for the same ids — the id set is sorted, then chunked at the
// same batch size — so a command that validates a batch against it reports the
// same task first.
func (db *DB) GetTaskStates(ctx context.Context, ids []int) ([]TaskState, error) {
	if len(ids) == 0 {
		return []TaskState{}, nil
	}

	sorted := slices.Clone(ids)
	slices.Sort(sorted)

	return ProcessChunksWithResult(sorted, db.batchProc.BatchSize(), func(chunk []int) ([]TaskState, error) {
		args := make([]any, len(chunk))
		for i, id := range chunk {
			args[i] = id
		}
		rows, err := db.QueryContext(ctx, taskStatesQuery(db.queryCache.GetPlaceholders(len(chunk))), args...)
		if err != nil {
			return nil, fmt.Errorf("querying tasks: %w", err)
		}
		defer rows.Close()

		return scanTaskStates(rows)
	})
}

// TaskSprintState is the lean projection of a task together with the sprint it
// belongs to: its status, the sprint's id and the sprint's status. SprintID is 0
// and SprintStatus empty when the task belongs to no sprint. It is what a
// command reads when it decides on a set of tasks by their place in the sprint
// membership invariant (SPEC/STATE_MACHINE.md § Sprint Membership and the
// BACKLOG Status): `task reopen` refuses a task whose sprint is CLOSED, and the
// sprint assignment commands refuse a COMPLETED task and count the tasks an
// addition makes active.
type TaskSprintState struct {
	Status       models.TaskStatus
	SprintStatus models.SprintStatus
	ID           int
	SprintID     int
}

// GetTaskSprintStates reads the TaskSprintState of the tasks with the given
// ids, ordered by id ascending, exactly the tasks and the order GetTaskStates
// returns for the same ids. It is one set-based read per chunk: sprint_tasks
// declares task_id UNIQUE, so the LEFT JOINs yield exactly one row per task.
func (db *DB) GetTaskSprintStates(ctx context.Context, ids []int) ([]TaskSprintState, error) {
	if len(ids) == 0 {
		return []TaskSprintState{}, nil
	}

	sorted := slices.Clone(ids)
	slices.Sort(sorted)

	return ProcessChunksWithResult(sorted, db.batchProc.BatchSize(), func(chunk []int) ([]TaskSprintState, error) {
		args := make([]any, len(chunk))
		for i, id := range chunk {
			args[i] = id
		}
		rows, err := db.QueryContext(ctx, taskSprintStatesQuery(db.queryCache.GetPlaceholders(len(chunk))), args...)
		if err != nil {
			return nil, fmt.Errorf("querying tasks: %w", err)
		}
		defer rows.Close()

		states := []TaskSprintState{}
		for rows.Next() {
			var st TaskSprintState
			var sprintID sql.NullInt64
			var sprintStatus sql.NullString
			if err := rows.Scan(&st.ID, &st.Status, &sprintID, &sprintStatus); err != nil {
				return nil, fmt.Errorf("scanning task state: %w", err)
			}
			st.SprintID = int(sprintID.Int64)
			st.SprintStatus = models.SprintStatus(sprintStatus.String)
			states = append(states, st)
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("iterating task states: %w", err)
		}
		return states, nil
	})
}

// taskSprintStatesQuery returns the read of GetTaskSprintStates for an IN list
// of the given placeholders.
func taskSprintStatesQuery(placeholders string) string {
	return fmt.Sprintf( // #nosec G201 -- only ? placeholders are interpolated; every id is bound
		`SELECT t.id, t.status, st.sprint_id, s.status
		   FROM tasks t
		   LEFT JOIN sprint_tasks st ON st.task_id = t.id
		   LEFT JOIN sprints s ON s.id = st.sprint_id
		  WHERE t.id IN (%s)
		  ORDER BY t.id`,
		placeholders,
	)
}

// taskStatesQuery returns the lean read of GetTaskStates for an IN list of the
// given placeholders.
func taskStatesQuery(placeholders string) string {
	return fmt.Sprintf( // #nosec G201 -- only ? placeholders are interpolated; every id is bound
		"SELECT id, status, severity FROM tasks WHERE id IN (%s) ORDER BY id",
		placeholders,
	)
}

// sprintTaskStatesQuery is the member read of a sprint: the lean projection of
// every member task, with its closed_at, in the sprint's planned order. The join
// is driven from sprint_tasks, through the ordering index, with one primary-key
// lookup of tasks per member. position is unique within a sprint, so the order
// is total (SPEC/DATABASE.md § Join Order of the Sprint Completion Counts).
const sprintTaskStatesQuery = `SELECT t.id, t.status, t.severity, t.closed_at
	 FROM sprint_tasks st CROSS JOIN tasks t ON t.id = st.task_id
	 WHERE st.sprint_id = ?
	 ORDER BY st.position ASC`

// SprintMemberState is one row of the member read of a sprint: the lean
// projection of a member task and its closed_at, which `rmp sprint stats`
// derives the burndown from (SPEC/DATABASE.md § Join Order of the Sprint
// Completion Counts). ClosedAt is invalid when the task's closed_at is NULL.
type SprintMemberState struct {
	ClosedAt sql.NullString
	TaskState
}

// GetSprintTaskStates is the member read of a sprint: the lean projection and
// the closed_at of every member task, ordered by position — the tasks, and the
// order, GetSprintTasksFull returns for the sprint with no status filter and
// position ordering.
func (db *DB) GetSprintTaskStates(ctx context.Context, sprintID int) ([]SprintMemberState, error) {
	return sprintTaskStates(ctx, db, sprintID)
}

// sprintTaskStates is the member read of GetSprintTaskStates on a given queryer,
// so the web dashboard can issue it inside its one read transaction
// (SPEC/DATABASE.md § Dashboard Queries).
func sprintTaskStates(ctx context.Context, q queryer, sprintID int) ([]SprintMemberState, error) {
	rows, err := q.QueryContext(ctx, sprintTaskStatesQuery, sprintID)
	if err != nil {
		return nil, fmt.Errorf("querying sprint tasks: %w", err)
	}
	defer rows.Close()

	members := []SprintMemberState{}
	for rows.Next() {
		var m SprintMemberState
		if err := rows.Scan(&m.ID, &m.Status, &m.Severity, &m.ClosedAt); err != nil {
			return nil, fmt.Errorf("scanning task state: %w", err)
		}
		members = append(members, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating task states: %w", err)
	}
	return members, nil
}

// activeSprintTaskStatesQuery reads the lean projection of the active member
// tasks of one sprint — SPRINT, DOING or TESTING — ordered by position.
var activeSprintTaskStatesQuery = `SELECT t.id, t.status, t.severity
	 FROM sprint_tasks st CROSS JOIN tasks t ON t.id = st.task_id
	 WHERE st.sprint_id = ? AND t.status IN ` + sqlActiveTaskStatuses + `
	 ORDER BY st.position ASC`

// countActiveSprintTasksQuery counts the active member tasks of one sprint. It is
// shared by the capacity pre-check and by the authoritative check inside
// AddTasksToSprint, so the two count the same thing.
var countActiveSprintTasksQuery = `SELECT COUNT(*) FROM sprint_tasks st
	   INNER JOIN tasks t ON t.id = st.task_id
	 WHERE st.sprint_id = ? AND t.status IN ` + sqlActiveTaskStatuses

// GetActiveSprintTaskStates reads the lean projection of the tasks of a sprint
// whose status is SPRINT, DOING or TESTING, ordered by position. SPRINT tasks
// were assigned but never started; DOING and TESTING tasks are in progress.
// Used to validate sprint close safety, which names each of them by id and
// status.
func (db *DB) GetActiveSprintTaskStates(ctx context.Context, sprintID int) ([]TaskState, error) {
	rows, err := db.QueryContext(ctx, activeSprintTaskStatesQuery, sprintID)
	if err != nil {
		return nil, fmt.Errorf("querying active sprint tasks: %w", err)
	}
	defer rows.Close()

	return scanTaskStates(rows)
}

// ReopenCandidate is one task `task reopen` names that belongs to a sprint, in
// the order the command line supplied it.
type ReopenCandidate struct {
	TaskID   int
	SprintID int
}

// CheckReopenCapacityTx refuses, inside the transaction that reopens the
// tasks, a `task reopen` that would take a sprint past the cap its max_tasks
// sets (SPEC/COMMANDS.md § Reopen Task; SPEC/DATABASE.md § Transactional
// Atomicity Guarantees, item 3).
//
// Reopening a COMPLETED member returns to the sprint's active load a task that
// did not count against it; reopening a DOING or TESTING one leaves the load
// unchanged. So, for each sprint that sets a cap, the candidates that are
// COMPLETED in the state tx reads — not in a read made before it — are counted,
// once each, and the invocation is refused when the sprint's load plus that
// count exceeds the cap. Reading the statuses here is what keeps two
// concurrent invocations from both passing the check and together exceeding
// the cap. When more than one sprint would be taken past its cap, the refusal
// names the sprint of the first such candidate in command-line order.
func CheckReopenCapacityTx(tx *sql.Tx, candidates []ReopenCandidate) error {
	order := make([]int, 0, len(candidates))
	completed := make(map[int]int, len(candidates))
	counted := make(map[int]bool, len(candidates))
	for _, c := range candidates {
		if counted[c.TaskID] {
			continue
		}
		counted[c.TaskID] = true
		var status string
		if err := tx.QueryRow("SELECT status FROM tasks WHERE id = ?", c.TaskID).Scan(&status); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			return fmt.Errorf("reading task status: %w", err)
		}
		if models.TaskStatus(status) != models.StatusCompleted {
			continue
		}
		if _, seen := completed[c.SprintID]; !seen {
			order = append(order, c.SprintID)
		}
		completed[c.SprintID]++
	}

	for _, sprintID := range order {
		var maxTasks sql.NullInt64
		if err := tx.QueryRow("SELECT max_tasks FROM sprints WHERE id = ?", sprintID).Scan(&maxTasks); err != nil {
			return fmt.Errorf("querying sprint capacity: %w", err)
		}
		if !maxTasks.Valid {
			continue
		}
		var load int
		if err := tx.QueryRow(countActiveSprintTasksQuery, sprintID).Scan(&load); err != nil {
			return fmt.Errorf("counting active sprint tasks: %w", err)
		}
		if load+completed[sprintID] > int(maxTasks.Int64) {
			return utils.ReopenCapacityError(completed[sprintID], sprintID, load, int(maxTasks.Int64))
		}
	}
	return nil
}

// CountActiveSprintTasks returns how many tasks of a sprint are SPRINT, DOING or
// TESTING: the member count the sprint's max_tasks capacity applies to.
func (db *DB) CountActiveSprintTasks(ctx context.Context, sprintID int) (int, error) {
	var n int
	if err := db.QueryRowContext(ctx, countActiveSprintTasksQuery, sprintID).Scan(&n); err != nil {
		return 0, fmt.Errorf("counting active sprint tasks: %w", err)
	}
	return n, nil
}

// CheckSprintExists reports whether the sprint exists, failing exactly as
// GetSprint fails: a missing sprint is utils.ErrNotFound with the message
// "sprint <id>". It reads no column and no membership row, so a command that
// needs only to know the sprint is there does not pay for GetSprint's
// aggregation of the whole membership.
func (db *DB) CheckSprintExists(ctx context.Context, id int) error {
	var one int
	err := db.QueryRowContext(ctx, "SELECT 1 FROM sprints WHERE id = ?", id).Scan(&one)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: sprint %d", utils.ErrNotFound, id)
		}
		return fmt.Errorf("querying sprint: %w", err)
	}
	return nil
}

// sprintMember is one row of sprint_tasks as the ordering routines read it: a
// member task and the position it currently holds.
type sprintMember struct {
	taskID   int
	position int
}

// sprintMembersInOrderTx reads a sprint's members in the sprint's planned order,
// each with the position it currently holds, inside an existing transaction.
//
// position is unique within one sprint (SPEC/DATABASE.md § Position Uniqueness
// Within a Sprint), so position ASC alone already places every member at exactly
// one rank; task_id ASC is kept as a second key so the read is total by its own
// terms rather than by relying on the index for it, which is what makes every
// routine built on this read deterministic on its face.
//
// The rows are fully consumed and closed before the function returns, so a
// caller may issue writes on the same transaction with no open cursor over the
// table it is writing.
func sprintMembersInOrderTx(tx *sql.Tx, sprintID int) ([]sprintMember, error) {
	rows, err := tx.Query(
		"SELECT task_id, position FROM sprint_tasks WHERE sprint_id = ? ORDER BY position ASC, task_id ASC",
		sprintID,
	)
	if err != nil {
		return nil, fmt.Errorf("reading sprint positions: %w", err)
	}
	defer rows.Close() // #nosec G104 -- rows are fully consumed; close error is not actionable

	var members []sprintMember
	for rows.Next() {
		var m sprintMember
		if err := rows.Scan(&m.taskID, &m.position); err != nil {
			return nil, fmt.Errorf("scanning sprint position: %w", err)
		}
		members = append(members, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating sprint positions: %w", err)
	}
	return members, nil
}

// parkPositionSQL and assignPositionSQL are the two per-member position writes.
// Each is prepared once per transaction and executed once per member it writes
// (SPEC/DATABASE.md § Compact Sprint Positions, "Step 2 is one prepared
// statement, executed once per member it writes").
const (
	parkPositionSQL   = "UPDATE sprint_tasks SET position = -1 - position WHERE sprint_id = ? AND task_id = ?"
	assignPositionSQL = "UPDATE sprint_tasks SET position = ? WHERE sprint_id = ? AND task_id = ?"
)

// positionAssignment is one position write: the member task and the position it
// is to hold.
type positionAssignment struct {
	taskID   int
	position int
}

// execPerMemberTx prepares query once in tx and executes it once for each
// argument list, stopping on the first failure. It prepares nothing when there
// is nothing to write, so a caller whose sprint needs no change issues no
// statement at all.
func execPerMemberTx(tx *sql.Tx, query string, argLists [][]any) error {
	if len(argLists) == 0 {
		return nil
	}
	stmt, err := tx.Prepare(query)
	if err != nil {
		return fmt.Errorf("preparing position update: %w", err)
	}
	defer stmt.Close() //nolint:errcheck // releasing the statement; the transaction releases it too

	for _, args := range argLists {
		if _, err := stmt.Exec(args...); err != nil {
			return err
		}
	}
	return nil
}

// parkMembersTx moves the named members of one sprint into the negative range,
// out of the range the assignment that follows writes into.
//
// SQLite checks a unique index per row as each row is written and has no
// deferred constraint check, so a statement sequence with a legal final state
// can still fail partway through if an intermediate state holds two equal
// positions in one sprint. Parking is what removes that possibility for any
// operation that PERMUTES existing positions: -1 - position maps distinct
// non-negative values to distinct negative ones, so the parked state satisfies
// the unique index as well, and every value the assignment then writes is
// non-negative and therefore held by no parked member. Parked values never
// escape the transaction, so no reader observes one (SPEC/DATABASE.md
// § Position Uniqueness Within a Sprint, "Every write path must reach its
// result without a transient collision").
//
// Only the members that change are parked. That is sufficient because the
// caller assigns them a permutation of values no member it leaves in place
// holds; see permuteSprintPositionsTx.
func parkMembersTx(tx *sql.Tx, sprintID int, taskIDs []int) error {
	argLists := make([][]any, len(taskIDs))
	for i, taskID := range taskIDs {
		argLists[i] = []any{sprintID, taskID}
	}
	if err := execPerMemberTx(tx, parkPositionSQL, argLists); err != nil {
		return fmt.Errorf("parking sprint positions: %w", err)
	}
	return nil
}

// assignPositionsTx writes each assignment, one row per member.
//
// It assumes the values it writes are free, which a caller establishes either by
// parking first (parkMembersTx) or by renumbering downwards over an ascending
// read (see CompactSprintPositionsTx).
func assignPositionsTx(tx *sql.Tx, sprintID int, assignments []positionAssignment) error {
	argLists := make([][]any, len(assignments))
	for i, a := range assignments {
		argLists[i] = []any{a.position, sprintID, a.taskID}
	}
	if err := execPerMemberTx(tx, assignPositionSQL, argLists); err != nil {
		return fmt.Errorf("updating sprint positions: %w", err)
	}
	return nil
}

// permuteSprintPositionsTx applies a set of position changes that together form
// a permutation of values the changed members may hold: every changed member is
// parked first, then each is assigned its final position.
//
// Members the caller leaves out keep their position and are not written. The
// sequence is collision-free as long as no change assigns a value a kept member
// holds, which each caller guarantees: a reorder assigns the distinct indexes of
// its list, and a kept member already holds its own index; a move-to assigns
// the affected range a permutation of the positions that range already held.
func permuteSprintPositionsTx(tx *sql.Tx, sprintID int, changes []positionAssignment) error {
	if len(changes) == 0 {
		return nil
	}
	parked := make([]int, len(changes))
	for i, c := range changes {
		parked[i] = c.taskID
	}
	if err := parkMembersTx(tx, sprintID, parked); err != nil {
		return err
	}
	return assignPositionsTx(tx, sprintID, changes)
}

// CompactSprintPositionsTx renumbers a sprint's task positions to a contiguous
// 0..N-1 sequence (preserving the current order), eliminating gaps left by a
// removal, so any operation that deletes sprint_tasks rows compacts afterwards.
// Runs inside an existing transaction.
//
// This is THE repair routine of the density invariant, and it is the only one
// (SPEC/DATABASE.md § Position Density Within a Sprint, "The repair").
//
// MoveTaskToPosition no longer needs density for its OWN correctness -- it writes
// a permutation rather than shifting a range -- but the CALLER-FACING meaning of
// a position value still rests on it: `sprint bottom` derives its target from the
// member count, and MoveTaskToPosition's no-op guard compares the moved task's
// STORED position against the TARGET RANK, so the two mean the same thing only
// while the run is dense. Over a run with a gap they are two different
// quantities, so a real move is read as no move at all and still reported as a
// success. That is not an unstated assumption: density is specified in
// SPEC/DATABASE.md § Position Density Within a Sprint, which enumerates every
// write path that touches position and states, for each, whether it preserves
// the run or must repair it. The schema cannot carry the invariant -- SQLite has
// no constraint form that ranges over a whole set of rows -- so the write paths
// listed there carry it, by calling this routine inside the same transaction as
// the removal that opened the gap.
//
// This routine needs NO parking step, and the reason is no longer that position
// is unconstrained: since schema 1.13.0 the pair (sprint_id, position) is unique
// (SPEC/DATABASE.md § Position Uniqueness Within a Sprint). It is safe because it
// renumbers DOWNWARDS over an ascending read. The members are read in ascending
// position order and the i-th of them is assigned i, which is never greater than
// the position that row already holds: the i rows ranked before it hold i
// distinct smaller non-negative positions, so its own position is at least i.
// Every row not yet written therefore still holds a position strictly greater
// than the current row's — hence strictly greater than i — and every row already
// written holds a value strictly below i, so no write can land on a value another
// row of the same sprint still holds (SPEC/DATABASE.md § Position Uniqueness
// Within a Sprint, first alternative of "Every write path must reach its result
// without a transient collision").
func CompactSprintPositionsTx(tx *sql.Tx, sprintID int) error {
	members, err := sprintMembersInOrderTx(tx, sprintID)
	if err != nil {
		return err
	}

	// Only the members whose position is not already their index are written,
	// so a sprint that is already dense costs this routine no write at all. A
	// skipped member holds exactly the value the write would have given it, so
	// skipping changes neither the result nor the argument above.
	var changes []positionAssignment
	for i, m := range members {
		if m.position != i {
			changes = append(changes, positionAssignment{taskID: m.taskID, position: i})
		}
	}
	return assignPositionsTx(tx, sprintID, changes)
}

// SprintsOfTasksTx reads which sprints the given tasks belong to RIGHT NOW,
// inside an existing transaction, and returns those sprint ids once each in
// ascending order. Tasks that belong to no sprint contribute nothing.
//
// IT MUST BE CALLED BEFORE THE REMOVAL, and that is the whole point of its
// existing. The re-parenting form of `sprint add-tasks` takes a row out of a
// sprint the caller's arguments never name, so it must first learn which sprint
// the row it is about to re-parent belonged to. Once the removal has run, the
// rows that carried that answer are gone (SPEC/DATABASE.md § Position Density Within a
// Sprint, "Every path that can leave a gap is a removal, and every removal owes
// the same repair").
//
// ONE SET-BASED READ PER CHUNK, NEVER ONE PER TASK. The ids are read with
// `SELECT DISTINCT sprint_id ... WHERE task_id IN (...)`, chunked at the batch
// size every other IN list uses so no statement exceeds SQLite's variable
// limit, and the union of the chunks' results is returned (SPEC/DATABASE.md
// § Position Density Within a Sprint). A task with no membership row matches
// nothing and so contributes nothing.
//
// The ids come back in ascending order so that a caller compacting them writes
// in a deterministic order, which keeps two concurrent transactions from taking
// the same sprints' row locks in opposite orders.
func SprintsOfTasksTx(tx *sql.Tx, taskIDs []int) ([]int, error) {
	if len(taskIDs) == 0 {
		return nil, nil
	}

	var sprintIDs []int
	for start := 0; start < len(taskIDs); start += sprintsOfTasksChunk {
		chunk := taskIDs[start:min(start+sprintsOfTasksChunk, len(taskIDs))]
		args := make([]any, len(chunk))
		for i, id := range chunk {
			args[i] = id
		}
		ids, err := scanIDs(tx, sprintsOfTasksQuery(generatePlaceholders(len(chunk))), args)
		if err != nil {
			return nil, fmt.Errorf("reading the sprints of the tasks: %w", err)
		}
		sprintIDs = append(sprintIDs, ids...)
	}

	// Each chunk is already distinct and ascending; the union of several is
	// not, so it is sorted and deduplicated here.
	slices.Sort(sprintIDs)
	return slices.Compact(sprintIDs), nil
}

// sprintsOfTasksChunk is the largest number of task ids one sprintsOfTasksQuery
// binds: the batch size of every chunked IN list in this package.
const sprintsOfTasksChunk = 100

// sprintsOfTasksQuery returns the set-based membership read of SprintsOfTasksTx
// for an IN list of the given placeholders. It is a function rather than a
// constant because the IN list has one placeholder per id.
func sprintsOfTasksQuery(placeholders string) string {
	return fmt.Sprintf( // #nosec G201 -- only ? placeholders are interpolated; every id is bound
		"SELECT DISTINCT sprint_id FROM sprint_tasks WHERE task_id IN (%s) ORDER BY sprint_id ASC",
		placeholders,
	)
}

// CompactSprintsTx repairs the run of every named sprint, inside an existing
// transaction, by calling CompactSprintPositionsTx on each.
//
// It is the counterpart of SprintsOfTasksTx: the pair turns "read which sprints
// this removal is about to damage, then repair exactly those" into two calls
// that cannot be transposed, because the read returns the list the repair
// consumes.
//
// No sprint is exempt, CLOSED ones included. A removal that reaches a closed
// sprint has already changed that sprint's membership, so leaving the survivors
// with a gap preserves nothing; the compaction renumbers them and never reorders
// them, so the sprint's recorded plan is unchanged (SPEC/DATABASE.md § Position
// Density Within a Sprint, "The obligation is not suspended for a CLOSED
// sprint").
func CompactSprintsTx(tx *sql.Tx, sprintIDs []int) error {
	for _, sprintID := range sprintIDs {
		if err := CompactSprintPositionsTx(tx, sprintID); err != nil {
			return err
		}
	}
	return nil
}

// GetSprintTasksFull retrieves full task objects for a sprint, ordered by position or priority.
func (db *DB) GetSprintTasksFull(ctx context.Context, sprintID int, status *models.TaskStatus, orderByPriority bool) ([]models.Task, error) {
	query := `SELECT t.id, t.title, t.status, t.type, t.functional_requirements, t.technical_requirements,
		         t.acceptance_criteria, t.created_at, t.started_at, t.tested_at,
		         t.closed_at, t.completion_summary,
		         t.commit_open, t.commit_close, t.parent_task_id,
		         t.priority, t.severity,
		         (SELECT COUNT(*) FROM tasks s WHERE s.parent_task_id = t.id) AS subtask_count` + taskDepsSelect + `
		      FROM tasks t
		      INNER JOIN sprint_tasks st ON t.id = st.task_id
		      WHERE st.sprint_id = ?`
	args := []any{sprintID}

	if status != nil {
		query += " AND t.status = ?"
		args = append(args, string(*status))
	}

	if orderByPriority {
		query += " ORDER BY t.priority DESC, st.position ASC"
	} else {
		query += " ORDER BY st.position ASC"
	}

	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("querying sprint tasks: %w", err)
	}
	defer rows.Close()

	return scanTasksWithDeps(rows)
}

// GetOpenSprintTasks retrieves tasks in a sprint that are not yet completed.
// Returns tasks with status SPRINT, DOING, or TESTING, ordered by sprint position.
// When orderByPriority is true, tasks are ordered by priority DESC then position ASC.
// Returns an empty slice (not an error) when the sprint has no open tasks.
func (db *DB) GetOpenSprintTasks(ctx context.Context, sprintID int, orderByPriority bool) ([]models.Task, error) {
	query := `SELECT t.id, t.title, t.status, t.type, t.functional_requirements, t.technical_requirements,
		         t.acceptance_criteria, t.created_at, t.started_at, t.tested_at,
		         t.closed_at, t.completion_summary,
		         t.commit_open, t.commit_close, t.parent_task_id,
		         t.priority, t.severity,
		         (SELECT COUNT(*) FROM tasks s WHERE s.parent_task_id = t.id) AS subtask_count` + taskDepsSelect + `
		      FROM tasks t
		      INNER JOIN sprint_tasks st ON t.id = st.task_id
		      WHERE st.sprint_id = ?
		        AND t.status IN ` + sqlActiveTaskStatuses + ``

	if orderByPriority {
		query += " ORDER BY t.priority DESC, st.position ASC"
	} else {
		query += " ORDER BY st.position ASC"
	}

	rows, err := db.QueryContext(ctx, query, sprintID)
	if err != nil {
		return nil, fmt.Errorf("querying open sprint tasks: %w", err)
	}
	defer rows.Close()

	return scanTasksWithDeps(rows)
}

// AddTasksToSprint adds tasks to a sprint with automatic position assignment.
// Tasks are added at the end of the sprint task list (highest position + 1).
//
// A task that already belonged to a sprint is RE-PARENTED rather than
// duplicated: sprint_tasks declares task_id UNIQUE, so the ON CONFLICT clause
// below moves that task's single row onto this sprint. The sprint it leaves is
// renumbered before this transaction commits, which is why the sprint of every
// named task is read before the insert (SPEC/DATABASE.md § Position Density
// Within a Sprint).
//
// Only a BACKLOG task changes status: it joins the sprint as SPRINT. A SPRINT,
// DOING or TESTING task, from another sprint or already in this one, keeps its
// status and every tracking field (SPEC/STATE_MACHINE.md § Sprint Membership and
// the BACKLOG Status, rule 2). A COMPLETED task is refused: the command refuses
// it before this call, and the transaction refuses it again with the same line,
// because the rows it reads are the ones it is about to commit.
//
// The sprint membership guard checks the result before commit
// (SPEC/DATABASE.md § Sprint Membership Invariant Enforcement).
func (db *DB) AddTasksToSprint(ctx context.Context, sprintID int, taskIDs []int) error {
	if len(taskIDs) == 0 {
		return nil
	}

	return db.WithTransaction(func(tx *sql.Tx) error {
		now := utils.NowISO8601()

		// The status and the sprint of every named task, read BEFORE any write
		// below: the ON CONFLICT(task_id) clause rewrites the very rows that
		// say which sprint a task belonged to, and the status update rewrites
		// the column that says which tasks join from BACKLOG. Both answers
		// decide what the addition writes (SPEC/COMMANDS.md § Task Assignment,
		// Audit) and which sprints it must compact.
		placements, err := taskPlacementsTx(tx, taskIDs)
		if err != nil {
			return err
		}
		// The sprints a re-parented task leaves, read with the one set-based
		// statement SPEC/DATABASE.md § Position Density Within a Sprint
		// prescribes for this removal. A task already in THIS sprint is the
		// same case seen from closer up: its row is appended after the sprint's
		// own maximum and the position it vacated becomes a gap in this sprint,
		// so this sprint is among the ids and gets the same repair.
		previousOwners, err := SprintsOfTasksTx(tx, taskIDs)
		if err != nil {
			return err
		}

		// COMPLETED is bound to the sprint it was completed in: refused on any
		// sprint, its own included, naming the first such task in the order the
		// command line supplied them.
		for _, taskID := range taskIDs {
			p := placements[taskID]
			if p.status != models.StatusCompleted {
				continue
			}
			if p.sprintID.Valid {
				return utils.CompletedTaskInSprintError(taskID, int(p.sprintID.Int64))
			}
			return utils.CompletedTaskWithoutSprintError(taskID)
		}

		// Authoritative capacity enforcement (finding #67). Performing the check
		// INSIDE the insert transaction closes the TOCTOU window that exists
		// when the CLI checks capacity in a separate read transaction: two
		// concurrent `sprint add-tasks` could each pass a standalone pre-check
		// and both insert. The single SQLite writer serializes these
		// transactions, so an addition never raises a sprint's active load
		// above max_tasks (SPEC/DATABASE.md § Transactional Atomicity
		// Guarantees #3). The CLI keeps a friendly pre-check for fast feedback,
		// and both count the same way: the named tasks that are not already
		// members of this sprint, each of which becomes active in it.
		var maxTasks sql.NullInt64
		if err := tx.QueryRow(
			"SELECT max_tasks FROM sprints WHERE id = ?",
			sprintID,
		).Scan(&maxTasks); err != nil {
			return fmt.Errorf("querying sprint capacity: %w", err)
		}
		if maxTasks.Valid {
			joining := 0
			for _, taskID := range taskIDs {
				if !placements[taskID].inSprint(sprintID) {
					joining++
				}
			}
			if joining > 0 {
				var activeCount int
				if err := tx.QueryRow(countActiveSprintTasksQuery, sprintID).Scan(&activeCount); err != nil {
					return fmt.Errorf("counting active sprint tasks: %w", err)
				}
				if activeCount+joining > int(maxTasks.Int64) {
					return utils.SprintCapacityError(joining, sprintID, activeCount, int(maxTasks.Int64))
				}
			}
		}

		// The status first (SPEC/DATABASE.md § Transactional Atomicity
		// Guarantees #4): SPRINT on the named tasks that join from BACKLOG, and
		// on no other. The cached template carries the status as a bound
		// parameter and the BACKLOG predicate as a literal, and the ids are
		// chunked so large sets stay within SQLite's variable limit.
		if err := db.batchProc.ProcessChunks(taskIDs, func(chunk []int) error {
			statusQuery := db.queryCache.GetQuery(OpAddTasksToSprint, len(chunk))
			args := make([]any, 0, len(chunk)+1)
			args = append(args, models.StatusSprint)
			for _, id := range chunk {
				args = append(args, id)
			}
			if _, err := tx.Exec(statusQuery, args...); err != nil {
				return fmt.Errorf("updating task statuses: %w", err)
			}
			return nil
		}); err != nil {
			return err
		}

		// Get current max position for this sprint within the transaction
		var maxPos sql.NullInt64
		if err := tx.QueryRow(
			"SELECT MAX(position) FROM sprint_tasks WHERE sprint_id = ?",
			sprintID,
		).Scan(&maxPos); err != nil {
			return fmt.Errorf("querying max position: %w", err)
		}

		startPos := -1
		if maxPos.Valid {
			startPos = int(maxPos.Int64)
		}

		// Multi-row INSERT: one round-trip for all tasks.
		valueGroups := make([]string, len(taskIDs))
		insertArgs := make([]any, 0, 4*len(taskIDs))
		for i, taskID := range taskIDs {
			valueGroups[i] = "(?, ?, ?, ?)"
			insertArgs = append(insertArgs, sprintID, taskID, now, startPos+i+1)
		}
		insertQuery := fmt.Sprintf( // #nosec G201 -- only ? placeholders interpolated
			`INSERT INTO sprint_tasks (sprint_id, task_id, added_at, position) VALUES %s
			 ON CONFLICT(task_id) DO UPDATE SET sprint_id = excluded.sprint_id, added_at = excluded.added_at, position = excluded.position`,
			strings.Join(valueGroups, ","),
		)
		if _, err := tx.Exec(insertQuery, insertArgs...); err != nil {
			return fmt.Errorf("adding tasks to sprint: %w", err)
		}

		// Audit, INSIDE this same transaction so a committed membership change
		// can never exist without its audit record (SPEC/DATABASE.md §
		// Transactional Atomicity Guarantees #4; ARCHITECTURE.md § Security
		// Guarantees). One entry per entity the addition changes, all sharing
		// the one `now` this transaction captured (SPEC/COMMANDS.md § Task
		// Assignment, Audit):
		//
		//   - every task: SPRINT_ADD_TASK against the sprint, naming the task;
		//   - a task that joined from BACKLOG: TASK_STATUS_SPRINT against the
		//     task, naming the sprint, the mirror of the entry above;
		//   - a task taken from another sprint: SPRINT_MOVE_TASK_OUT against the
		//     sprint it left, naming the task, and TASK_SPRINT_CHANGE against
		//     the task, naming the sprint it entered. Its status did not change,
		//     so it receives no TASK_STATUS_* entry;
		//   - a task already in this sprint: nothing more.
		//
		// All rows go through one prepared statement (SPEC/DATABASE.md § Insert
		// Audit Entry, "One prepared statement per transaction").
		audit := NewAuditWriter(tx)
		defer audit.Close() //nolint:errcheck // releasing the statement; the transaction releases it too
		for _, taskID := range taskIDs {
			p := placements[taskID]
			if err := audit.Log(models.OpSprintAddTask, models.EntitySprint, sprintID, now,
				WithRelatedEntity(taskID)); err != nil {
				return err
			}
			switch {
			case p.inSprint(sprintID):
				// Already a member: the SPRINT_ADD_TASK entry is the whole record.
			case p.sprintID.Valid:
				from := int(p.sprintID.Int64)
				if err := audit.Log(models.OpSprintMoveTaskOut, models.EntitySprint, from, now,
					WithRelatedEntity(taskID)); err != nil {
					return err
				}
				if err := audit.Log(models.OpTaskSprintChange, models.EntityTask, taskID, now,
					WithRelatedEntity(sprintID)); err != nil {
					return err
				}
			case p.status == models.StatusBacklog:
				if err := audit.Log(models.OpTaskStatusSprint, models.EntityTask, taskID, now,
					WithRelatedEntity(sprintID)); err != nil {
					return err
				}
			}
		}

		// Repair every sprint a re-parented task left, inside this same
		// transaction as the insert that emptied its slot, so no committed state
		// holds the gap and no reader ever observes one.
		if err := CompactSprintsTx(tx, previousOwners); err != nil {
			return err
		}

		return CheckSprintMembershipTx(tx, taskIDs)
	})
}

// taskPlacement is the status of a task and the sprint it belongs to, read
// through a transaction. sprintID is invalid when the task belongs to no sprint.
type taskPlacement struct {
	status   models.TaskStatus
	sprintID sql.NullInt64
}

// inSprint reports whether the task belongs to sprint sprintID.
func (p taskPlacement) inSprint(sprintID int) bool {
	return p.sprintID.Valid && int(p.sprintID.Int64) == sprintID
}

// taskPlacementsChunk is the largest number of task ids one taskPlacementsTx
// statement binds: the batch size of every chunked IN list in this package.
const taskPlacementsChunk = 100

// taskPlacementsTx reads the status and the sprint of every named task through
// tx, keyed by task id. It is one set-based read per chunk of ids, never one
// statement per task; sprint_tasks declares task_id UNIQUE, so the LEFT JOIN
// yields exactly one row per existing task. A task id that names no task is
// absent from the result.
func taskPlacementsTx(tx *sql.Tx, taskIDs []int) (map[int]taskPlacement, error) {
	placements := make(map[int]taskPlacement, len(taskIDs))
	for start := 0; start < len(taskIDs); start += taskPlacementsChunk {
		chunk := taskIDs[start:min(start+taskPlacementsChunk, len(taskIDs))]
		args := make([]any, len(chunk))
		for i, id := range chunk {
			args[i] = id
		}
		if err := func() error {
			rows, err := tx.Query(fmt.Sprintf( // #nosec G201 -- only ? placeholders are interpolated; every id is bound
				`SELECT t.id, t.status, st.sprint_id
				   FROM tasks t LEFT JOIN sprint_tasks st ON st.task_id = t.id
				  WHERE t.id IN (%s)`,
				generatePlaceholders(len(chunk)),
			), args...)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var id int
				var p taskPlacement
				if err := rows.Scan(&id, &p.status, &p.sprintID); err != nil {
					return err
				}
				placements[id] = p
			}
			return rows.Err()
		}(); err != nil {
			return nil, fmt.Errorf("reading the status and sprint of the tasks: %w", err)
		}
	}
	return placements, nil
}

// MoveTasksBetweenSprints relocates the membership of taskIDs from fromID to
// toID atomically, preserving each task's status.
//
// Unlike AddTasksToSprint (used by `sprint add-tasks`), this method DOES NOT
// modify tasks.status: a task that is DOING or TESTING in the source sprint
// keeps that status in the destination sprint. Per SPEC/COMMANDS.md, moving a
// task between sprints is a re-parenting of work, not a re-admission to the
// sprint backlog, so the lifecycle state must be carried over unchanged.
//
// Validation, the membership step of SPEC/COMMANDS.md § Task Assignment: every
// task in taskIDs must currently be a member of fromID (a row in sprint_tasks
// with sprint_id = fromID). The step is named by what it does rather than by
// its ordinal, because that list is renumbered whenever a step is published or
// removed and COMMANDS.md carries several Validation Orders whose step 5 says
// different things. If any task is not a member of the source sprint, no rows
// are moved and the call returns ErrTasksNotInSprint wrapped with
// utils.ErrValidation so the CLI maps it to exit code 6, the code that step
// publishes for a non-member. The membership check and the re-parenting run
// in the same transaction, so the move is all-or-nothing.
//
// Re-parenting (mirrors AddTasksToSprint's position/added_at conventions):
//   - sprint_id is set to toID
//   - added_at is refreshed to now
//   - position values are appended after the current max position in toID,
//     preserving the relative order of the moved tasks (taskIDs order)
//   - the SOURCE sprint is compacted before the transaction commits, so the
//     members it keeps hold a gapless 0..N-1 run again (SPEC/DATABASE.md
//     § Position Density Within a Sprint)
//
// No capacity (max_tasks) check is applied: relocating existing work must not
// be blocked by the destination sprint's cap (SPEC requires the cap only for
// `add-tasks`).
func (db *DB) MoveTasksBetweenSprints(ctx context.Context, fromID, toID int, taskIDs []int) error {
	if len(taskIDs) == 0 {
		return nil
	}

	return db.WithTransaction(func(tx *sql.Tx) error {
		// Verify every task is currently a member of the source sprint.
		// Count matching membership rows and compare against the requested
		// count; this mirrors ReorderSprintTasks's membership guard and
		// fails the whole move if any task is absent.
		memberArgs := make([]any, 0, len(taskIDs)+1)
		memberArgs = append(memberArgs, fromID)
		for _, id := range taskIDs {
			memberArgs = append(memberArgs, id)
		}
		// Read WHICH ids are members rather than how many. A COUNT compared
		// against len(taskIDs) cannot tell a non-member from a repeat -- the IN
		// clause collapses a repeated id and the length does not -- so it
		// refused a valid move and reported a membership failure that had not
		// occurred. Reading the ids answers the question the message has to
		// carry anyway (SPEC/COMMANDS.md § Task ID Lists (Batch Commands)).
		memberQuery := fmt.Sprintf( // #nosec G201 -- only ? placeholders interpolated, values are parameterized
			"SELECT task_id FROM sprint_tasks WHERE sprint_id = ? AND task_id IN (%s)",
			db.queryCache.GetPlaceholders(len(taskIDs)),
		)
		members, err := scanIDs(tx, memberQuery, memberArgs)
		if err != nil {
			return fmt.Errorf("verifying task membership: %w", err)
		}
		// TasksNotInSprintError carries utils.ErrValidation, which the CLI maps
		// to exit 6 -- the code the membership step of SPEC/COMMANDS.md
		// § Task Assignment publishes for a non-member.
		if err := utils.TasksNotInSprintError(utils.MissingIDs(taskIDs, members), fromID); err != nil {
			return err
		}

		// Then none of them may be COMPLETED: a completed task stays in the
		// sprint it was completed in, so it is refused naming the first such
		// task in the order the command line supplied them, and the sprint it
		// belongs to, which the check above has just proven is fromID
		// (SPEC/COMMANDS.md § Task Assignment, Validation Order, step 8).
		completedQuery := fmt.Sprintf( // #nosec G201 -- only ? placeholders interpolated, values are parameterized
			"SELECT id FROM tasks WHERE status = '"+string(models.StatusCompleted)+"' AND id IN (%s)",
			db.queryCache.GetPlaceholders(len(taskIDs)),
		)
		completed, err := scanIDs(tx, completedQuery, memberArgs[1:])
		if err != nil {
			return fmt.Errorf("verifying task status: %w", err)
		}
		for _, taskID := range taskIDs {
			if slices.Contains(completed, taskID) {
				return utils.CompletedTaskInSprintError(taskID, fromID)
			}
		}

		// Re-parent the membership rows, appending after the destination's
		// current max position to preserve order. added_at is refreshed.
		now := utils.NowISO8601()
		var maxPos sql.NullInt64
		if err := tx.QueryRow(
			"SELECT MAX(position) FROM sprint_tasks WHERE sprint_id = ?",
			toID,
		).Scan(&maxPos); err != nil {
			return fmt.Errorf("querying max position: %w", err)
		}
		startPos := -1
		if maxPos.Valid {
			startPos = int(maxPos.Int64)
		}

		for i, taskID := range taskIDs {
			if _, err := tx.Exec(
				`UPDATE sprint_tasks SET sprint_id = ?, added_at = ?, position = ?
				 WHERE task_id = ? AND sprint_id = ?`,
				toID, now, startPos+i+1, taskID, fromID,
			); err != nil {
				return fmt.Errorf("moving task %d: %w", taskID, err)
			}
		}

		// The source sprint has just lost every moved row, so the values its
		// SURVIVING members hold are no longer the dense 0..N-1 run the
		// invariant requires: moving the task at position 2 out of a run of
		// five leaves 0, 1, 3, 4. Compacting here, inside the same transaction
		// as the re-parenting, is what keeps the gap out of every committed
		// state, so no reader ever observes one (SPEC/DATABASE.md § Position
		// Density Within a Sprint, `sprint move-tasks`, source sprint).
		//
		// This is the ONE of the four gap-opening removals whose caller already
		// names the sprint to repair, so it needs no lookup: fromID is an
		// argument. It is also correct when fromID == toID, which the command
		// does not reject: the re-parenting then appends the named tasks after
		// the sprint's own maximum and leaves the gap they came from, and this
		// call closes it.
		//
		// The destination needs nothing: it appended after its own MAX(position),
		// which continues a dense run.
		if err := CompactSprintPositionsTx(tx, fromID); err != nil {
			return err
		}

		// Intentionally NOT updating tasks.status: the task keeps whatever
		// status it had (SPRINT, DOING or TESTING; COMPLETED is refused above).

		// Audit: three entries per task, written INSIDE this same transaction as
		// the re-parenting so a committed move can never exist without its
		// audit record (SPEC/DATABASE.md § Transactional Atomicity Guarantees
		// #5; ARCHITECTURE.md § Security Guarantees).
		//
		// The two sprint entries name the task, and which sprint a row belongs
		// to is what the direction in its operation states. The single
		// SPRINT_MOVE_TASK entry they replace was written against the
		// destination alone; SPRINT_MOVE_TASK is now LEGACY and no path writes
		// it (SPEC/DATABASE.md § One Row per Thing That Happened, rule 2).
		//
		// The task's own history records the change of sprint with
		// TASK_SPRINT_CHANGE, naming the sprint it entered; the sprint it left
		// is named by the SPRINT_MOVE_TASK_OUT entry of the same instant. No
		// TASK_STATUS_* entry is written, because the status did not change
		// (SPEC/COMMANDS.md § Task Assignment, Audit, rule 4).
		audit := NewAuditWriter(tx)
		defer audit.Close() //nolint:errcheck // releasing the statement; the transaction releases it too
		for _, taskID := range taskIDs {
			if err := audit.Log(models.OpSprintMoveTaskOut, models.EntitySprint, fromID, now,
				WithRelatedEntity(taskID)); err != nil {
				return err
			}
			if err := audit.Log(models.OpSprintMoveTaskIn, models.EntitySprint, toID, now,
				WithRelatedEntity(taskID)); err != nil {
				return err
			}
			if err := audit.Log(models.OpTaskSprintChange, models.EntityTask, taskID, now,
				WithRelatedEntity(toID)); err != nil {
				return err
			}
		}

		// The sprint membership guard checks the result before commit
		// (SPEC/DATABASE.md § Sprint Membership Invariant Enforcement).
		return CheckSprintMembershipTx(tx, taskIDs)
	})
}

// Removing tasks from a sprint has no method here on purpose, for the reason
// recorded above InsertTaskTx. It is sprintRemoveTasks in internal/commands,
// which deletes the sprint_tasks row scoped to the named sprint, resets the
// task with every lifecycle field it may have acquired, compacts the remaining
// positions, and writes the two audit entries the removal owes
// (SPEC/DATABASE.md § Transactional Atomicity Guarantees #2).
//
// The copy that used to sit here had drifted from all four: it deleted by
// task_id alone, so it yanked a task out of whatever sprint it was actually in
// — the corruption finding #40 fixed in the shipped path — and it set status
// to BACKLOG without clearing started_at, tested_at, closed_at,
// completion_summary or commit_close, which is finding #49. Nothing reported
// either, because no command reached it (task #188).

// ==================== AUDIT QUERIES ====================

// ErrAuditCommitHashNotAllowed is returned when a caller attaches a commit hash
// to an operation that does not carry one.
var ErrAuditCommitHashNotAllowed = errors.New("audit operation does not carry a commit hash")

// ErrAuditRelatedEntityNotAllowed is returned when a caller names a counterpart
// entity on an operation that has no counterpart.
var ErrAuditRelatedEntityNotAllowed = errors.New("audit operation does not carry a related entity")

// auditOptionalColumns holds the two nullable columns of an audit row, both NULL
// unless a caller sets them.
type auditOptionalColumns struct {
	relatedEntityID *int
	commitHash      *string
}

// AuditOption sets one of the two optional columns of the audit row LogAuditTx
// writes.
//
// The variadic-option form is deliberate, and the alternatives were weighed.
// Both columns are NULL on the great majority of the catalogue — 33 of the 43
// operations carry neither — so the ~20 existing call sites must keep reading
// as they do, naming only what they actually record. An options struct would
// have made every one of them spell out a literal with two zero fields, and a
// second constructor per column would have needed a third for the sites that
// one day set both. A trailing option list leaves the common call untouched,
// costs no allocation when none is passed, and takes a fourth column the same
// way it took these two.
type AuditOption func(*auditOptionalColumns)

// WithCommitHash records the git commit bracketing a task's development work.
// The value is the already-normalised, lowercase hash the transition also
// writes to tasks.commit_open or tasks.commit_close — the audit row copies what
// the transition was given rather than reading it back from the task
// (SPEC/DATABASE.md § The Commit Hash of an Audit Entry).
//
// Only TASK_STATUS_DOING and TASK_STATUS_COMPLETED accept it; see LogAuditTx.
func WithCommitHash(hash string) AuditOption {
	return func(row *auditOptionalColumns) { row.commitHash = &hash }
}

// WithRelatedEntity names the counterpart entity of the operation that produced
// the row: the task a sprint row is about, or the sprint a task row is about,
// or the other task of a dependency pair (SPEC/DATABASE.md § The Two Entities of
// a Relational Operation).
//
// It is what makes two rows of the same operation distinguishable. Without it
// every SPRINT_ADD_TASK row of a sprint reads identically and none of them says
// which task was added.
//
// Only the eight operations of that section accept it; see LogAuditTx. Passing
// it is a decision of the call site even among those eight, because the same
// operation can be written by a command that has a counterpart and by one that
// has none: `sprint remove-tasks` names the sprint on its TASK_STATUS_BACKLOG
// row and `task stat <ids> BACKLOG` names nothing on its own.
func WithRelatedEntity(id int) AuditOption {
	return func(row *auditOptionalColumns) { row.relatedEntityID = &id }
}

// auditInsertSQL is the one statement every audit row is written with
// (SPEC/DATABASE.md § Insert Audit Entry).
const auditInsertSQL = `INSERT INTO audit (operation, entity_type, entity_id, related_entity_id, commit_hash, performed_at)
		 VALUES (?, ?, ?, ?, ?, ?)`

// auditRowColumns applies opts and enforces both table-wide column rules: a
// commit hash only on the operations that carry one, a related entity only on
// the operations that carry one. It is the single validation every audit
// writer runs before it writes a row.
func auditRowColumns(op models.AuditOperation, opts []AuditOption) (auditOptionalColumns, error) {
	var row auditOptionalColumns
	for _, opt := range opts {
		opt(&row)
	}

	if row.commitHash != nil && !models.OperationCarriesCommitHash(op) {
		return row, fmt.Errorf("%w: %s", ErrAuditCommitHashNotAllowed, op)
	}
	if row.relatedEntityID != nil && !models.OperationCarriesRelatedEntity(op) {
		return row, fmt.Errorf("%w: %s", ErrAuditRelatedEntityNotAllowed, op)
	}
	return row, nil
}

// LogAuditTx inserts one audit row inside an existing transaction. It is the
// writer of a transaction that writes exactly one audit row; a transaction that
// writes several writes them through one AuditWriter instead, so the INSERT is
// prepared once and executed once per row (SPEC/DATABASE.md § Insert Audit
// Entry, "One prepared statement per transaction"). For one row the two are the
// same thing: a single Exec prepares the statement once and runs it once.
//
// It takes a *sql.Tx and not a *DB on purpose. SPEC/ARCHITECTURE.md § Security
// Guarantees requires the audit entry for a modification to be written in the
// same transaction as the modification itself, so an audit insert that opened
// its own connection could commit a record for a change that later rolled
// back. A convenience wrapper that inserted one row outside a transaction used
// to live here, reachable only from test fixtures; it is gone, and the
// fixtures now seed through this function, which is the path production runs.
//
// LogAuditTx and AuditWriter are the only audit writers, and both run
// auditRowColumns before writing, which is what makes both column rules
// enforceable rather than merely stated. SPEC/DATABASE.md allows commit_hash on
// exactly two operations and related_entity_id on exactly eight, and forbids
// each column everywhere else; both table-wide invariants are checked in that
// one function instead of being left to the discipline of each call site.
func LogAuditTx(tx *sql.Tx, op models.AuditOperation, entityType models.EntityType, entityID int, performedAt string, opts ...AuditOption) error {
	row, err := auditRowColumns(op, opts)
	if err != nil {
		return err
	}

	// The nullable columns are bound as *int and *string: database/sql converts
	// a nil pointer to SQL NULL, which is what every operation that carries
	// neither must store.
	if _, err := tx.Exec(auditInsertSQL,
		op, entityType, entityID, row.relatedEntityID, row.commitHash, performedAt,
	); err != nil {
		return fmt.Errorf("inserting audit entry: %w", err)
	}
	return nil
}

// AuditWriter writes the audit rows of one transaction through one prepared
// statement: the INSERT is prepared on the first row and executed once per row,
// whatever the number of rows and whichever operations they record
// (SPEC/DATABASE.md § Insert Audit Entry, "One prepared statement per
// transaction"). Preparing the statement once instead of once per row is what
// makes a batch command's audit write cost one compilation rather than one per
// task.
//
// Batching changes no stored value: every row is validated by auditRowColumns
// exactly as LogAuditTx validates a single one, before it is written, and a row
// that fails validation is not written.
//
// A writer belongs to the transaction it was created on and must not outlive
// it. Close releases the prepared statement; the transaction releases it too
// when it ends, so a Close skipped on an error path leaks nothing.
type AuditWriter struct {
	tx   *sql.Tx
	stmt *sql.Stmt
}

// NewAuditWriter returns an audit writer bound to tx. It prepares nothing until
// the first row is written, so a writer that writes no row costs nothing.
func NewAuditWriter(tx *sql.Tx) *AuditWriter {
	return &AuditWriter{tx: tx}
}

// Log writes one audit row, with the same arguments and the same validation as
// LogAuditTx.
func (w *AuditWriter) Log(op models.AuditOperation, entityType models.EntityType, entityID int, performedAt string, opts ...AuditOption) error {
	row, err := auditRowColumns(op, opts)
	if err != nil {
		return err
	}

	if w.stmt == nil {
		stmt, err := w.tx.Prepare(auditInsertSQL)
		if err != nil {
			return fmt.Errorf("preparing audit insert: %w", err)
		}
		w.stmt = stmt
	}

	if _, err := w.stmt.Exec(op, entityType, entityID, row.relatedEntityID, row.commitHash, performedAt); err != nil {
		return fmt.Errorf("inserting audit entry: %w", err)
	}
	return nil
}

// LogFields writes one audit row per field a single invocation supplied, all of
// them against the same entity and all of them carrying the same performed_at.
// It is the writer for the two commands that edit fields, `task edit` and
// `sprint update`, whose audit contract is one row per supplied flag rather than
// one row per invocation (SPEC/COMMANDS.md § Edit Task and § Update Sprint).
//
// ops is the operations of the supplied fields, in the order the caller built
// its UPDATE statement, so the stored rows read in the same order the command
// applied the columns. A caller that supplied no field passes none and no row
// is written, which is the no-op `task edit` documents.
//
// The single performedAt parameter is the point of the method. "All entries of
// one invocation share one performed_at" is what makes them recognisable as one
// event, and a per-row timestamp is the natural way to get that wrong: with
// millisecond resolution and a handful of rows, a re-stamped write is
// indistinguishable from a correct one almost every time it runs, so the defect
// would survive testing. Taking the timestamp as a parameter makes the property
// structural — the loop has no clock to call — instead of leaving it to be
// asserted after the fact.
func (w *AuditWriter) LogFields(entityType models.EntityType, entityID int, performedAt string, ops ...models.AuditOperation) error {
	for _, op := range ops {
		if err := w.Log(op, entityType, entityID, performedAt); err != nil {
			return err
		}
	}
	return nil
}

// Close releases the prepared statement, if one was prepared. It is safe to
// call more than once.
func (w *AuditWriter) Close() error {
	if w.stmt == nil {
		return nil
	}
	err := w.stmt.Close()
	w.stmt = nil
	return err
}

// LogAuditFieldsTx writes one audit row per supplied field through one
// AuditWriter, inside tx; see AuditWriter.LogFields for the contract.
func LogAuditFieldsTx(tx *sql.Tx, entityType models.EntityType, entityID int, performedAt string, ops ...models.AuditOperation) error {
	w := NewAuditWriter(tx)
	defer w.Close() //nolint:errcheck // releasing the statement; the transaction releases it too
	return w.LogFields(entityType, entityID, performedAt, ops...)
}

// AuditFilter bundles every optional knob for GetAuditEntries. A nil
// pointer in any of the *Field positions means "no filter on this field".
// Limit == 0 means "no limit"; Offset == 0 means "start from the top".
type AuditFilter struct {
	Operation  *string
	EntityType *string
	EntityID   *int
	Since      *string
	Until      *string
	Limit      int
	Offset     int
}

// GetAuditEntries retrieves audit entries matching the supplied filter,
// ordered by performed_at DESC.
//
// Returns an empty slice (no error) when no rows match.
//
// Example:
//
//	op := "TASK_CREATE"
//	entries, err := db.GetAuditEntries(ctx, &db.AuditFilter{
//	    Operation: &op,
//	    Limit:     100,
//	})
func (db *DB) GetAuditEntries(ctx context.Context, f *AuditFilter) ([]models.AuditEntry, error) {
	return auditEntries(ctx, db, f)
}

// auditEntries is GetAuditEntries' read on a given queryer, so the web dashboard
// can issue the audit read inside its one read transaction (SPEC/DATABASE.md
// § Dashboard Queries).
func auditEntries(ctx context.Context, q queryer, f *AuditFilter) ([]models.AuditEntry, error) {
	if f == nil {
		f = &AuditFilter{}
	}
	// Defense-in-depth server-side hard cap (finding #64). The CLI already
	// rejects out-of-range --limit values (SPEC/DATABASE.md § Audit Result
	// Limit), but a programmatic caller could pass 0 (unbounded) or a value
	// above MaxAuditLimit. Clamp here so the query is never issued with an
	// unbounded or larger-than-MaxAuditLimit LIMIT, mirroring ListTasks.
	if f.Limit <= 0 || f.Limit > models.MaxAuditLimit {
		f.Limit = models.MaxAuditLimit
	}

	query, args := buildAuditEntriesQuery(f)

	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("querying audit entries: %w", err)
	}
	defer rows.Close()

	return scanAuditEntries(rows)
}

// buildAuditEntriesQuery assembles the SQL and bind arguments GetAuditEntries
// executes. Assembly is separated from execution so that the index tests can
// take the query plan of the exact SQL production runs, rather than of a
// lookalike (SPEC/DATABASE.md § Performance Optimization).
//
// The caller is responsible for clamping f.Limit beforehand.
func buildAuditEntriesQuery(f *AuditFilter) (string, []any) {
	// Build the query with strings.Builder so we don't allocate a new
	// backing string for every appended clause.
	var qb strings.Builder
	qb.Grow(256) // rough upper bound for SELECT + 7 clauses
	// Columns are named explicitly and in the DDL's own order. A migrated audit
	// table carries related_entity_id and commit_hash appended after
	// performed_at, while a fresh one declares them before it, so no statement
	// here may use SELECT * or bind by position (SPEC/VERSION.md § Migration
	// 1.11.0 to 1.12.0).
	qb.WriteString(`SELECT id, operation, entity_type, entity_id, related_entity_id, commit_hash, performed_at FROM audit WHERE 1=1`)
	args := make([]any, 0, 7)

	if f.Operation != nil {
		qb.WriteString(" AND operation = ?")
		args = append(args, *f.Operation)
	}
	if f.EntityType != nil {
		qb.WriteString(" AND entity_type = ?")
		args = append(args, *f.EntityType)
	}
	if f.EntityID != nil {
		qb.WriteString(" AND entity_id = ?")
		args = append(args, *f.EntityID)
	}
	if f.Since != nil {
		qb.WriteString(" AND performed_at >= ?")
		args = append(args, *f.Since)
	}
	if f.Until != nil {
		qb.WriteString(" AND performed_at <= ?")
		args = append(args, *f.Until)
	}

	qb.WriteString(" ORDER BY performed_at DESC")
	// f.Limit is always > 0 here (clamped above), so the LIMIT clause is
	// always present and bounded by MaxAuditLimit.
	qb.WriteString(" LIMIT ?")
	args = append(args, f.Limit)
	if f.Offset > 0 {
		qb.WriteString(" OFFSET ?")
		args = append(args, f.Offset)
	}

	return qb.String(), args
}

// scanAuditEntries materialises the rows GetAuditEntries selected.
func scanAuditEntries(rows *sql.Rows) ([]models.AuditEntry, error) {
	// Initialize to a non-nil empty slice so an empty result marshals to JSON
	// `[]`, not `null`, per SPEC/DATA_FORMATS.md Implementation Notes #6
	// (finding #53).
	entries := []models.AuditEntry{}

	var relatedEntityID sql.NullInt64
	var commitHash sql.NullString

	for rows.Next() {
		var entry models.AuditEntry
		relatedEntityID = sql.NullInt64{}
		commitHash = sql.NullString{}

		err := rows.Scan(
			&entry.ID,
			&entry.Operation,
			&entry.EntityType,
			&entry.EntityID,
			&relatedEntityID,
			&commitHash,
			&entry.PerformedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("scanning audit entry: %w", err)
		}

		// Each value is copied into a fresh variable before its address is
		// taken. Pointing every entry at the loop-external scan variable would
		// make the whole result share one backing value and report the LAST
		// row's counterpart and hash on all of them.
		if relatedEntityID.Valid {
			v := int(relatedEntityID.Int64)
			entry.RelatedEntityID = &v
		}
		if commitHash.Valid {
			v := commitHash.String
			entry.CommitHash = &v
		}

		entries = append(entries, entry)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating audit entries: %w", err)
	}

	return entries, nil
}

// CountAuditEntries returns the total number of rows in the audit table.
//
// It is a lightweight COUNT(*) used by paginating callers (for example the
// read-only web audit log page) to compute the total page count without
// reading any row. It is read-only and never writes an audit entry.
//
// Returns 0 (no error) when the audit table is empty.
func (db *DB) CountAuditEntries(ctx context.Context) (int, error) {
	var total int
	err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit`).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("counting audit entries: %w", err)
	}
	return total, nil
}

// GetEntityHistory retrieves audit history for a specific entity.
func (db *DB) GetEntityHistory(ctx context.Context, entityType string, entityID int) ([]models.AuditEntry, error) {
	return db.GetAuditEntries(ctx, &AuditFilter{
		EntityType: &entityType,
		EntityID:   &entityID,
	})
}

// GetAuditStats retrieves aggregated statistics for audit entries in a date range.
//
// Parameters (all optional, use nil to skip):
//   - ctx: Context for timeout and cancellation
//   - since: Start of date range (ISO 8601 format, inclusive)
//   - until: End of date range (ISO 8601 format, inclusive)
//
// Returns:
//   - AuditStats struct containing:
//   - TotalEntries: Total count of audit entries in range
//   - ByOperation: Map of operation type to count (e.g., {"TASK_CREATE": 10, "TASK_UPDATE": 5})
//   - ByEntityType: Map of entity type to count (e.g., {"TASK": 15, "SPRINT": 3})
//
// Error conditions:
//   - Returns wrapped database errors for connection/query failures
//   - Returns empty stats (zeros) if no entries match the date range
//
// Side effects: None (read-only operation)
//
// Complexity: O(n) where n is the number of unique operations/entity types
//
// Example:
//
//	stats, err := db.GetAuditStats(ctx,
//	    strPtr("2024-01-01T00:00:00.000Z"),
//	    strPtr("2024-12-31T23:59:59.999Z"),
//	)
//	fmt.Printf("Total operations: %d\n", stats.TotalEntries)
//	for op, count := range stats.ByOperation {
//	    fmt.Printf("  %s: %d\n", op, count)
//	}
func (db *DB) GetAuditStats(ctx context.Context, since, until *string) (*models.AuditStats, error) {
	q := buildAuditStatsQueries(since, until)

	// The four statements share ONE read transaction, so every figure describes
	// the same snapshot of the log (SPEC/DATABASE.md § Audit Statistics). It is
	// ReadOnly, so the driver begins it with a plain BEGIN even on the read-write
	// open of `rmp audit stats`, whose transactions otherwise begin IMMEDIATE and
	// would hold the write lock against every writer for the length of this read
	// (SPEC/IMPLEMENTATION.md § Transaction Lock Mode).
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("beginning the audit stats read: %w", err)
	}
	// A no-op once Commit has run; on an error path it releases the snapshot, and
	// the error that caused it is the one returned.
	defer func() { _ = tx.Rollback() }()

	stats := &models.AuditStats{
		ByOperation:  make(map[string]int),
		ByEntityType: make(map[string]int),
	}
	// total_entries is the sum of the per-operation counts: every entry has one
	// operation, and no statement counts the entries a second time.
	if stats.TotalEntries, err = readAuditCounts(ctx, tx, q.byOperation, q.args, stats.ByOperation); err != nil {
		return nil, err
	}
	if _, err = readAuditCounts(ctx, tx, q.byEntityType, q.args, stats.ByEntityType); err != nil {
		return nil, err
	}
	if stats.FirstEntryAt, err = readAuditBound(ctx, tx, q.first, q.args); err != nil {
		return nil, err
	}
	if stats.LastEntryAt, err = readAuditBound(ctx, tx, q.last, q.args); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("ending the audit stats read: %w", err)
	}
	return stats, nil
}

// auditStatsQueries are the four statements of `rmp audit stats` and the bind
// arguments every one of them takes (SPEC/DATABASE.md § Audit Statistics).
type auditStatsQueries struct {
	byOperation  string
	byEntityType string
	first        string
	last         string
	args         []any
}

// buildAuditStatsQueries assembles the four statements of GetAuditStats, each
// carrying the same inclusive date bounds, appended only for the bounds given
// and bound as parameters. Assembly is separated from execution so the index
// tests plan the exact SQL production runs.
func buildAuditStatsQueries(since, until *string) auditStatsQueries {
	where := " FROM audit WHERE 1=1"
	args := make([]any, 0, 2)
	if since != nil {
		where += " AND performed_at >= ?"
		args = append(args, *since)
	}
	if until != nil {
		where += " AND performed_at <= ?"
		args = append(args, *until)
	}
	return auditStatsQueries{
		byOperation:  "SELECT operation, COUNT(*)" + where + " GROUP BY operation",
		byEntityType: "SELECT entity_type, COUNT(*)" + where + " GROUP BY entity_type",
		first:        "SELECT MIN(performed_at)" + where,
		last:         "SELECT MAX(performed_at)" + where,
		args:         args,
	}
}

// readAuditCounts runs one grouping statement of the audit statistics, stores
// each group's count in counts, and returns the sum of the counts.
func readAuditCounts(ctx context.Context, q queryer, query string, args []any, counts map[string]int) (int, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return 0, fmt.Errorf("aggregating audit stats: %w", err)
	}
	defer rows.Close()

	total := 0
	for rows.Next() {
		var key string
		var n int
		if err := rows.Scan(&key, &n); err != nil {
			return 0, fmt.Errorf("scanning audit stats row: %w", err)
		}
		counts[key] = n
		total += n
	}
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("iterating audit stats rows: %w", err)
	}
	return total, nil
}

// readAuditBound runs the oldest- or newest-entry statement of the audit
// statistics and returns its value, or nil when no entry passes the filters.
func readAuditBound(ctx context.Context, q queryer, query string, args []any) (*string, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("aggregating audit stats: %w", err)
	}
	defer rows.Close()

	var bound sql.NullString
	if rows.Next() {
		if err := rows.Scan(&bound); err != nil {
			return nil, fmt.Errorf("scanning audit stats row: %w", err)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating audit stats rows: %w", err)
	}
	if !bound.Valid {
		return nil, nil
	}
	return &bound.String, nil
}

// ==================== SPRINT TASK ORDERING QUERIES ====================

// ReorderSprintTasks sets the exact order of tasks in a sprint.
// All task IDs must belong to the sprint, and the list must be complete.
// Positions are assigned sequentially starting from 0.
//
// THE THREE VALIDATIONS RUN INSIDE THE WRITE TRANSACTION, and that is the point
// of them being here at all: the CLI performs the same three checks first for a
// friendly error message, but it performs them in a SEPARATE read. Checking
// completeness in an earlier, separate read leaves a window in which another
// process adds a task to the sprint — the list is then complete when it is read
// and partial when it is applied, and a partial assignment leaves the omitted
// tasks holding positions this reorder also assigns. That race was reproduced,
// not hypothesised. Moving the checks inside follows the precedent of the
// max_tasks capacity check in AddTasksToSprint: the single SQLite writer
// serialises these transactions, so a committed reorder can only ever be a
// permutation of the sprint's membership as it stood when the reorder ran.
//
// Together the three establish exactly that: no duplicate in the list, one list
// entry per member of the sprint, and every entry a member.
func (db *DB) ReorderSprintTasks(sprintID int, taskIDs []int) error {
	if len(taskIDs) == 0 {
		return nil
	}

	return db.WithTransaction(func(tx *sql.Tx) error {
		// 1. No duplicate task ID. Costs no I/O and is what makes the two counts
		// below add up to a permutation rather than merely to a total.
		seen := make(map[int]struct{}, len(taskIDs))
		for _, id := range taskIDs {
			if _, dup := seen[id]; dup {
				return fmt.Errorf("%w: duplicate task ID %d", utils.ErrValidation, id)
			}
			seen[id] = struct{}{}
		}

		// 2. The list names EVERY member of the sprint. A partial reorder is not
		// supported (SPEC/COMMANDS.md § Reorder Tasks (Set Exact Order)).
		var memberCount int
		if err := tx.QueryRow(
			"SELECT COUNT(*) FROM sprint_tasks WHERE sprint_id = ?",
			sprintID,
		).Scan(&memberCount); err != nil {
			return fmt.Errorf("counting sprint members: %w", err)
		}
		if memberCount != len(taskIDs) {
			return fmt.Errorf("%w: expected %d task IDs, got %d (must include all sprint tasks)",
				utils.ErrValidation, memberCount, len(taskIDs))
		}

		// 3. Every task ID belongs to this sprint. Wrapped with utils.ErrValidation
		// so a list invalidated by a concurrent removal maps to exit 6, the code
		// SPEC/COMMANDS.md § Reorder Tasks gives "Task ID not in sprint", and
		// matching the identical guard in MoveTasksBetweenSprints.
		args := make([]any, 0, len(taskIDs)+1)
		args = append(args, sprintID)
		for _, id := range taskIDs {
			args = append(args, id)
		}

		countQuery := fmt.Sprintf( // #nosec G201 -- only ? placeholders interpolated, values are parameterized
			"SELECT COUNT(*) FROM sprint_tasks WHERE sprint_id = ? AND task_id IN (%s)",
			db.queryCache.GetPlaceholders(len(taskIDs)),
		)
		var count int
		if err := tx.QueryRow(countQuery, args...).Scan(&count); err != nil {
			return fmt.Errorf("verifying task membership: %w", err)
		}
		if count != len(taskIDs) {
			return fmt.Errorf("%w: %w: sprint %d", utils.ErrValidation, ErrTasksNotInSprint, sprintID)
		}

		// Every member ends at its index in the requested order. Only the members
		// whose current position is not that index are written, so a reorder
		// that names the current order writes no row (SPEC/DATABASE.md § Reorder
		// Sprint Tasks (Set Exact Order)).
		members, err := sprintMembersInOrderTx(tx, sprintID)
		if err != nil {
			return err
		}
		current := make(map[int]int, len(members))
		for _, m := range members {
			current[m.taskID] = m.position
		}
		var changes []positionAssignment
		for i, taskID := range taskIDs {
			if current[taskID] != i {
				changes = append(changes, positionAssignment{taskID: taskID, position: i})
			}
		}

		// A reorder is a permutation, so assigning the final positions directly
		// makes the first task of the new order claim a position another task
		// still holds and the unique index rejects the statement. The members
		// that change are parked first; a member that keeps its position already
		// holds its index, and the indexes of the list are distinct, so no change
		// is assigned a value a kept member holds.
		if err := permuteSprintPositionsTx(tx, sprintID, changes); err != nil {
			return err
		}

		// Log audit entry
		now := utils.NowISO8601()
		if err := LogAuditTx(tx, models.OpSprintReorderTasks, models.EntitySprint, sprintID, now); err != nil {
			return fmt.Errorf("logging audit entry: %w", err)
		}
		return nil
	})
}

// MoveTaskToPosition moves a single task to a specific position within a sprint,
// shifting other tasks to maintain continuous positions (0, 1, 2...).
// If position >= task count, the task is moved to the end.
//
// A RANGE SHIFT CANNOT EXPRESS THIS MOVE. The shift form —
// UPDATE ... SET position = position + 1 WHERE position >= ? AND position < ? —
// walks a contiguous run of rows and moves each onto the value its neighbour
// still holds, so the unique index over (sprint_id, position) rejects it on the
// first row, and it does so in BOTH directions. This routine therefore lifts the
// moved task out of the sprint's current order, re-inserts it at the target
// slot, parks the affected range, and writes the range's permutation: the same
// final state, reached without ever presenting a duplicate, and with no write to
// a member outside the range (SPEC/DATABASE.md § Move Task to Position).
//
// One SPRINT_TASK_MOVE_POSITION entry is written per call against the sprint,
// including when the task already holds the target position and no row changes
// (SPEC/COMMANDS.md § Audit of the ordering commands).
func (db *DB) MoveTaskToPosition(sprintID, taskID, newPosition int) error {
	return db.WithTransaction(func(tx *sql.Tx) error {
		// Get current position of the task
		var currentPos int
		err := tx.QueryRow(
			"SELECT position FROM sprint_tasks WHERE sprint_id = ? AND task_id = ?",
			sprintID, taskID,
		).Scan(&currentPos)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("%w: task %d not found in sprint %d", utils.ErrNotFound, taskID, sprintID)
			}
			return fmt.Errorf("getting current position: %w", err)
		}

		// Read the sprint's current order. It doubles as the task count, so no
		// separate COUNT(*) is issued.
		members, err := sprintMembersInOrderTx(tx, sprintID)
		if err != nil {
			return err
		}
		taskCount := len(members)

		// If position >= task count, move to end
		if newPosition >= taskCount {
			newPosition = taskCount - 1
		}

		// A NO-OP MOVE STILL WRITES ITS ENTRY. When the task already holds the
		// target slot there is no permutation left to write, so the rewrite below
		// is skipped -- but only the rewrite. The audit entry underneath it is
		// written on every invocation that reaches here, because SPEC/COMMANDS.md
		// § Audit of the ordering commands states the rule without qualification:
		// "A no-op move (moving a task to the position it already holds) still
		// writes its entry, on the same rule that governs `task edit`: the audit
		// log records the command issued, not the delta it produced." A log that
		// recorded only deltas could not answer who issued a command, which is the
		// question an audit log exists to answer, and the sibling paths already
		// answer it: `task edit -t` re-supplying the stored title writes
		// TASK_TITLE_CHANGE, and an identical `sprint reorder` writes a second
		// SPRINT_REORDER_TASKS.
		if currentPos != newPosition {
			if newPosition < 0 {
				newPosition = 0
			}
			if err := permuteSprintPositionsTx(tx, sprintID,
				moveToRankChanges(members, taskID, newPosition)); err != nil {
				return err
			}
		}

		// Log audit entry
		now := utils.NowISO8601()
		if err := LogAuditTx(tx, models.OpSprintTaskMovePosition, models.EntitySprint, sprintID, now); err != nil {
			return fmt.Errorf("logging audit entry: %w", err)
		}
		return nil
	})
}

// moveToRankChanges returns the position writes that move taskID, a member of
// members (the sprint in ascending position order), to the target rank, with
// every other member keeping its relative order.
//
// Only the affected range is written: the members whose rank lies between the
// moved task's current rank and the target rank, both included. They receive,
// in their new order, the positions the range already held, in ascending order,
// so the range gets a permutation of its own values and no write can land on a
// value a member outside the range holds. A member whose position does not
// change is left out, so a move to the rank the task already holds returns no
// write (SPEC/DATABASE.md § Move Task to Position).
//
// target is clamped to the valid ranks 0..len(members)-1.
func moveToRankChanges(members []sprintMember, taskID, target int) []positionAssignment {
	from := slices.IndexFunc(members, func(m sprintMember) bool { return m.taskID == taskID })
	if from < 0 {
		return nil
	}
	target = max(0, min(target, len(members)-1))

	lo, hi := min(from, target), max(from, target)
	affected := members[lo : hi+1]

	// The range in its new order: the moved task lifted out of it and
	// re-inserted at the target end.
	newOrder := make([]int, 0, len(affected))
	if from < target {
		for _, m := range members[from+1 : target+1] {
			newOrder = append(newOrder, m.taskID)
		}
		newOrder = append(newOrder, taskID)
	} else {
		newOrder = append(newOrder, taskID)
		for _, m := range members[target:from] {
			newOrder = append(newOrder, m.taskID)
		}
	}

	var changes []positionAssignment
	for i, id := range newOrder {
		if affected[i].taskID != id {
			changes = append(changes, positionAssignment{taskID: id, position: affected[i].position})
		}
	}
	return changes
}

// SwapTasks exchanges the positions of two tasks in a sprint.
// Both tasks must belong to the same sprint.
func (db *DB) SwapTasks(sprintID, taskID1, taskID2 int) error {
	if taskID1 == taskID2 {
		return ErrCannotSwapSelf
	}

	return db.WithTransaction(func(tx *sql.Tx) error {
		// Get positions of both tasks
		var pos1, pos2 int
		var count int

		rows, err := tx.Query(
			"SELECT task_id, position FROM sprint_tasks WHERE sprint_id = ? AND task_id IN (?, ?)",
			sprintID, taskID1, taskID2,
		)
		if err != nil {
			return fmt.Errorf("querying task positions: %w", err)
		}
		defer rows.Close()

		for rows.Next() {
			var id, pos int
			if err := rows.Scan(&id, &pos); err != nil {
				return fmt.Errorf("scanning task position: %w", err)
			}
			if id == taskID1 {
				pos1 = pos
			} else {
				pos2 = pos
			}
			count++
		}

		if err := rows.Err(); err != nil {
			return fmt.Errorf("iterating task positions: %w", err)
		}

		if count != 2 {
			return fmt.Errorf("%w: sprint %d", ErrSwapTasksNotFound, sprintID)
		}

		// ONLY ONE ROW NEEDS PARKING HERE. A swap touches exactly two rows, and
		// once the first has left its position the second can take it, so these
		// three statements are the cheapest form that never presents a duplicate.
		// Writing the two positions directly fails on the first statement,
		// because the position it assigns is the one the other task still holds
		// (SPEC/DATABASE.md § Swap Tasks).
		if _, err := tx.Exec(
			"UPDATE sprint_tasks SET position = -1 - position WHERE sprint_id = ? AND task_id = ?",
			sprintID, taskID1,
		); err != nil {
			return fmt.Errorf("parking position for task %d: %w", taskID1, err)
		}

		if _, err := tx.Exec(
			"UPDATE sprint_tasks SET position = ? WHERE sprint_id = ? AND task_id = ?",
			pos1, sprintID, taskID2,
		); err != nil {
			return fmt.Errorf("updating position for task %d: %w", taskID2, err)
		}

		if _, err := tx.Exec(
			"UPDATE sprint_tasks SET position = ? WHERE sprint_id = ? AND task_id = ?",
			pos2, sprintID, taskID1,
		); err != nil {
			return fmt.Errorf("updating position for task %d: %w", taskID1, err)
		}

		// Log audit entry
		now := utils.NowISO8601()
		if err := LogAuditTx(tx, models.OpSprintTaskSwap, models.EntitySprint, sprintID, now); err != nil {
			return fmt.Errorf("logging audit entry: %w", err)
		}
		return nil
	})
}

// ==================== ROADMAP STATISTICS QUERIES ====================

// GetRoadmapStats retrieves comprehensive statistics for a roadmap.
// Returns sprint counts (total, open, closed, current), task counts by status,
// and average velocity across the last 5 closed sprints.
func (db *DB) GetRoadmapStats(ctx context.Context, roadmapName string) (*models.RoadmapStats, error) {
	stats := &models.RoadmapStats{
		Roadmap: roadmapName,
	}

	// Get sprint statistics
	sprintStats, err := db.getSprintStats(ctx)
	if err != nil {
		return nil, fmt.Errorf("getting sprint stats: %w", err)
	}
	stats.Sprints = *sprintStats

	// Get task statistics by status
	taskStats, err := db.getTaskStatsByStatus(ctx)
	if err != nil {
		return nil, fmt.Errorf("getting task stats: %w", err)
	}
	stats.Tasks = *taskStats

	// Get average velocity across last 5 closed sprints.
	avgVelocity, err := db.GetAverageVelocity(ctx, 5)
	if err != nil {
		return nil, fmt.Errorf("getting average velocity: %w", err)
	}
	stats.AverageVelocity = avgVelocity

	return stats, nil
}

// getSprintStats retrieves sprint statistics from the database.
func (db *DB) getSprintStats(ctx context.Context) (*models.SprintStatsSummary, error) {
	stats := &models.SprintStatsSummary{}

	// Get total sprint count
	err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sprints").Scan(&stats.Total)
	if err != nil {
		return nil, fmt.Errorf("counting total sprints: %w", err)
	}

	// Get completed (closed) sprint count
	err = db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM sprints WHERE status = ?",
		models.SprintClosed,
	).Scan(&stats.Completed)
	if err != nil {
		return nil, fmt.Errorf("counting closed sprints: %w", err)
	}

	// Get pending (never-started) sprint count
	err = db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM sprints WHERE status = ?",
		models.SprintPending,
	).Scan(&stats.Pending)
	if err != nil {
		return nil, fmt.Errorf("counting pending sprints: %w", err)
	}

	// Get current open sprint ID (if any)
	var currentSprintID sql.NullInt64
	err = db.QueryRowContext(ctx,
		"SELECT id FROM sprints WHERE status = ? LIMIT 1",
		models.SprintOpen,
	).Scan(&currentSprintID)

	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("getting current sprint: %w", err)
	}

	if currentSprintID.Valid {
		id := int(currentSprintID.Int64)
		stats.Current = &id
	}

	return stats, nil
}

// getTaskStatsByStatus retrieves task counts grouped by status.
func (db *DB) getTaskStatsByStatus(ctx context.Context) (*models.TaskStatsSummary, error) {
	stats := &models.TaskStatsSummary{}

	// Query to get counts by status
	rows, err := db.QueryContext(ctx,
		"SELECT status, COUNT(*) FROM tasks GROUP BY status",
	)
	if err != nil {
		return nil, fmt.Errorf("querying task counts by status: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var statusStr string
		var count int
		if err := rows.Scan(&statusStr, &count); err != nil {
			return nil, fmt.Errorf("scanning task count: %w", err)
		}

		switch models.TaskStatus(statusStr) {
		case models.StatusBacklog:
			stats.Backlog = count
		case models.StatusSprint:
			stats.Sprint = count
		case models.StatusDoing:
			stats.Doing = count
		case models.StatusTesting:
			stats.Testing = count
		case models.StatusCompleted:
			stats.Completed = count
		}
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating task counts: %w", err)
	}

	return stats, nil
}

// ==================== SPRINT VELOCITY QUERIES ====================

// The completed count of the average velocity, like the member read of a sprint
// (sprintTaskStatesQuery), drives the join from sprint_tasks and fixes that
// order with CROSS JOIN (SPEC/DATABASE.md § Join Order of the Sprint Completion
// Counts). The burndown of `rmp sprint stats` is derived from the member read and
// has no statement of its own.
//
// The application never runs ANALYZE, so the planner has no statistics, and with
// an INNER JOIN it is free to drive the join from tasks through
// idx_tasks_status_priority: it then walks every COMPLETED task of the roadmap
// and probes sprint_tasks for each, for every sprint counted. In SQLite, CROSS
// JOIN makes the left table the outer loop and leaves the result unchanged, so
// the plan is a search of the sprint_tasks primary-key index by sprint_id
// followed by one primary-key lookup of tasks per member: its cost follows the
// size of the sprint, not the size of the roadmap. The statement is
// package-level so the index tests plan the exact SQL production runs.
var (
	// averageVelocityQuery reads the last N closed sprints that have both
	// started_at and closed_at set, each with its completed count. The LIMIT is
	// applied in the inner statement, so the count runs for the selected sprints
	// alone; the outer ORDER BY returns them most recent first (SPEC/DATABASE.md
	// § Join Order of the Sprint Completion Counts).
	averageVelocityQuery = `SELECT s.id, s.started_at, s.closed_at,
		        (SELECT COUNT(*) FROM sprint_tasks st CROSS JOIN tasks t ON t.id = st.task_id
		         WHERE st.sprint_id = s.id AND t.status = ` + sqlStatusCompleted + `) AS completed_count
		 FROM (SELECT id, started_at, closed_at FROM sprints
		       WHERE status = ` + sqlSprintClosed + `
		         AND started_at IS NOT NULL
		         AND closed_at IS NOT NULL
		       ORDER BY closed_at DESC
		       LIMIT ?) s
		 ORDER BY s.closed_at DESC`
)

// GetAverageVelocity computes the average velocity across the last N closed sprints.
// Velocity for each sprint = completed_tasks / sprint_duration_days.
// Sprints without a started_at or closed_at, or with zero duration, are excluded from the count.
// Sprints with zero completed tasks contribute 0.0 to the average.
// Returns 0.0 when no qualifying sprints exist.
func (db *DB) GetAverageVelocity(ctx context.Context, limit int) (float64, error) {
	return averageVelocity(ctx, db, limit)
}

// averageVelocity is GetAverageVelocity's read and computation on a given
// queryer, so the web dashboard can issue it inside its one read transaction and
// show exactly the value `rmp stats` reports (SPEC/DATABASE.md § Dashboard
// Queries).
func averageVelocity(ctx context.Context, q queryer, limit int) (float64, error) {
	if limit <= 0 {
		limit = 5
	}

	// Fetch the last N closed sprints that have both started_at and closed_at set.
	rows, err := q.QueryContext(ctx, averageVelocityQuery, limit)
	if err != nil {
		return 0.0, fmt.Errorf("querying closed sprints for velocity: %w", err)
	}
	defer rows.Close()

	var totalVelocity float64
	var count int

	for rows.Next() {
		var sprintID, completedCount int
		var startedAt, closedAt string
		if scanErr := rows.Scan(&sprintID, &startedAt, &closedAt, &completedCount); scanErr != nil {
			return 0.0, fmt.Errorf("scanning sprint velocity row: %w", scanErr)
		}

		startTime, err1 := time.Parse("2006-01-02T15:04:05.000Z", startedAt)
		closeTime, err2 := time.Parse("2006-01-02T15:04:05.000Z", closedAt)
		// Also try RFC3339 variants for robustness.
		if err1 != nil {
			startTime, err1 = time.Parse(time.RFC3339, startedAt)
		}
		if err2 != nil {
			closeTime, err2 = time.Parse(time.RFC3339, closedAt)
		}
		if err1 != nil || err2 != nil {
			// Skip sprints with unparseable dates.
			continue
		}

		// Floor the duration at 1 day so a sub-day (or same-day) sprint does not
		// inflate velocity. The previous zero-duration skip is no longer needed:
		// with the floor, durationDays is always >= 1.0, so every qualifying
		// closed sprint stays counted.
		durationDays := math.Max(1.0, closeTime.Sub(startTime).Hours()/24)

		if completedCount > 0 {
			totalVelocity += float64(completedCount) / durationDays
		}
		// completedCount == 0: contribute 0.0 (already zero, just increment count).
		count++
	}
	if err := rows.Err(); err != nil {
		return 0.0, fmt.Errorf("iterating sprint velocity rows: %w", err)
	}

	if count == 0 {
		return 0.0, nil
	}

	return totalVelocity / float64(count), nil
}

// scanIDs runs a query whose rows are a single integer column and collects them.
//
// It exists so a membership check can read WHICH ids are present rather than how
// many: a COUNT compared against the length of the caller's list cannot tell a
// non-member from a repeated id, because the IN clause collapses a repeat and
// the length does not. Reading the ids answers both questions at once and gives
// the error message the ids it has to name (SPEC/COMMANDS.md § Task ID Lists
// (Batch Commands)).
//
// The deferred close reports its own failure only when nothing else already
// failed, so a scan error is never masked by a close error.
func scanIDs(tx *sql.Tx, query string, args []any) (ids []int, err error) {
	rows, err := tx.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer func() {
		if cerr := rows.Close(); cerr != nil && err == nil {
			err = cerr
		}
	}()
	for rows.Next() {
		var id int
		if scanErr := rows.Scan(&id); scanErr != nil {
			return nil, scanErr
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
