package db

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/FlavioCFOliveira/Groadmap/internal/models"
)

// This file gates the related-tasks read of SPEC/DATABASE.md § List the Related
// Tasks of One Task: what it returns, and the plan its Index paragraph states.

// TestListRelatedTasks asserts what the one statement returns: the tasks the
// given task depends on, the tasks that depend on it, and its direct subtasks,
// each once, in id ascending order, with their type, title, status, and parent;
// a subtask of a subtask and an unrelated task are not returned; a task with no
// relationship yields a non-nil empty slice.
func TestListRelatedTasks(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	ctx := testContext()

	types := []models.TaskType{models.TypeTask, models.TypeBug, models.TypeChore, models.TypeSpike}
	mk := func(i int, parent *int) int {
		id, err := seedTask(db, &models.Task{
			Title:                  fmt.Sprintf("Reconcile the settlement batch of region %d", i),
			Type:                   types[i%len(types)],
			Status:                 models.StatusBacklog,
			Priority:               3,
			Severity:               2,
			FunctionalRequirements: "Every settlement batch reconciles against the ledger.",
			TechnicalRequirements:  "Compare the batch totals with the ledger entries.",
			AcceptanceCriteria:     "No unreconciled batch remains after the nightly run.",
		})
		if err != nil {
			t.Fatalf("creating task %d: %v", i, err)
		}
		if parent != nil {
			if _, err := db.Exec(`UPDATE tasks SET parent_task_id = ? WHERE id = ?`, *parent, id); err != nil {
				t.Fatalf("setting the parent of task %d: %v", id, err)
			}
		}
		return id
	}

	subject := mk(1, nil)
	dependency := mk(2, nil)
	dependant := mk(3, nil)
	child := mk(4, &subject)
	grandchild := mk(5, &child)
	unrelated := mk(6, nil)
	bothChildAndDependency := mk(7, &subject)
	lonely := mk(8, nil)
	_ = grandchild // created so the read can be shown to skip it
	_ = unrelated  // created so the read can be shown to skip it

	for _, dep := range [][2]int{{subject, dependency}, {dependant, subject}, {subject, bothChildAndDependency}} {
		if err := db.AddTaskDependencyWithAudit(ctx, dep[0], dep[1]); err != nil {
			t.Fatalf("adding dependency %v: %v", dep, err)
		}
	}

	related, err := db.ListRelatedTasks(ctx, subject)
	if err != nil {
		t.Fatalf("ListRelatedTasks: %v", err)
	}
	wantIDs := []int{dependency, dependant, child, bothChildAndDependency}
	gotIDs := make([]int, 0, len(related))
	for _, rt := range related {
		gotIDs = append(gotIDs, rt.ID)
	}
	if fmt.Sprint(gotIDs) != fmt.Sprint(wantIDs) {
		t.Fatalf("related tasks %v, want %v (each once, id ascending, no grandchild, no unrelated task)", gotIDs, wantIDs)
	}

	for _, rt := range related {
		stored, err := db.GetTask(ctx, rt.ID)
		if err != nil {
			t.Fatalf("reading task %d: %v", rt.ID, err)
		}
		if rt.Title != stored.Title || rt.Type != stored.Type || rt.Status != stored.Status {
			t.Errorf("task %d read as %q %s %s, stored as %q %s %s",
				rt.ID, rt.Title, rt.Type, rt.Status, stored.Title, stored.Type, stored.Status)
		}
		gotParent, wantParent := "nil", "nil"
		if rt.ParentTaskID != nil {
			gotParent = strconv.Itoa(*rt.ParentTaskID)
		}
		if stored.ParentTaskID != nil {
			wantParent = strconv.Itoa(*stored.ParentTaskID)
		}
		if gotParent != wantParent {
			t.Errorf("task %d read with parent %s, stored with parent %s", rt.ID, gotParent, wantParent)
		}
	}

	none, err := db.ListRelatedTasks(ctx, lonely)
	if err != nil {
		t.Fatalf("ListRelatedTasks of a task with no relationship: %v", err)
	}
	if none == nil || len(none) != 0 {
		t.Errorf("a task with no relationship yields %v, want a non-nil empty slice", none)
	}
}

// TestRelatedTasksReadNeedsNoNewIndex asserts the plan SPEC/DATABASE.md § List
// the Related Tasks of One Task states for its statement: a multi-index OR whose
// dependencies are found through the primary key of task_dependencies, whose
// dependants through idx_task_deps_depends_on, and whose subtasks through
// idx_tasks_parent_task_id; each dependency row resolves its task by the tasks
// primary key; no table is scanned; and a temporary B-tree orders the returned
// rows alone.
func TestRelatedTasksReadNeedsNoNewIndex(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	fixture := seedIndexFixture(t, db)
	id := fixture.commentedTaskIDs[0]

	plan := queryPlan(t, db, relatedTasksQuery, id, id, id)

	for _, want := range []string{
		"MULTI-INDEX OR",
		"SEARCH task_dependencies USING COVERING INDEX " + constraintIndexOf(t, db, "task_dependencies", "pk") + " (task_id=?)",
		"SEARCH task_dependencies USING INDEX idx_task_deps_depends_on (depends_on_task_id=?)",
		"SEARCH t USING INDEX idx_tasks_parent_task_id (parent_task_id=?)",
		"SEARCH t USING INTEGER PRIMARY KEY (rowid=?)",
		"USE TEMP B-TREE FOR ORDER BY",
	} {
		if !strings.Contains(plan, want) {
			t.Errorf("the related-tasks plan lacks %q.\nplan: %s", want, plan)
		}
	}
	if strings.Contains(plan, "SCAN ") {
		t.Errorf("the related-tasks read scans a table.\nplan: %s", plan)
	}
}
