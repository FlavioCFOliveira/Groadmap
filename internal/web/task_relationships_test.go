package web

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/FlavioCFOliveira/Groadmap/internal/db"
	"github.com/FlavioCFOliveira/Groadmap/internal/models"
	"github.com/FlavioCFOliveira/Groadmap/internal/utils"
)

// This file is the gate for the Relationships card of the Roadmap Task Page: the
// tasks related to one task, in exactly three blocks — Blocks, Depends, Sub-tasks
// — formed in memory from one fixed read (SPEC/WEB.md § Roadmap Task Page,
// Relationships card; SPEC/DATABASE.md § List the Related Tasks of One Task;
// Acceptance Criterion 311). Its read cost is gated with the page's other reads in
// task_page_test.go (Acceptance Criterion 226).

// The roadmap and the tasks Acceptance Criterion 311 describes: task 40 depends on
// tasks 12 and 7, tasks 51 and 44 depend on task 40, tasks 63 and 58 are its
// subtasks, and task 58 has a subtask of its own, task 70; task 90 has no
// relationship at all.
const (
	relRoadmap    = "payments"
	relTaskID     = 40
	relGrandchild = 70
	relLonelyID   = 90
)

// relTask is what the fixture sets on one related task, and what its row must
// show.
type relTask struct {
	title  string
	typ    models.TaskType
	status models.TaskStatus
	id     int
}

// The related tasks of task 40, each with its own type and status so every row
// is told apart by what it renders.
var (
	relDepends = []relTask{ // in the order the depends_on field lists them
		{id: 7, title: "Provision the hardware security module", typ: models.TypeChore, status: models.StatusCompleted},
		{id: 12, title: "Inventory the gateway signing keys", typ: models.TypeSpike, status: models.StatusTesting},
	}
	relBlocks = []relTask{ // in the order the blocks field lists them
		{id: 44, title: "Re-sign the archived settlement files", typ: models.TypeTask, status: models.StatusBacklog},
		{id: 51, title: "Publish the new key fingerprints to merchants", typ: models.TypeUserStory, status: models.StatusDoing},
	}
	relSubtasks = []relTask{ // id ascending
		{id: 58, title: "Rotate the <b>refund</b> signing key", typ: models.TypeBug, status: models.StatusDoing},
		{id: 63, title: "Rotate the payout signing key", typ: models.TypeRefactor, status: models.StatusCompleted},
	}
)

// seedRelationshipsFixture creates the roadmap `payments` of Acceptance Criterion
// 311 under the test's HOME.
func seedRelationshipsFixture(t *testing.T) {
	t.Helper()

	database, err := db.Open(relRoadmap)
	if err != nil {
		t.Fatalf("opening roadmap %q: %v", relRoadmap, err)
	}
	defer database.Close() //nolint:errcheck // test cleanup

	const now = "2026-09-14T09:00:00.000Z"
	byID := map[int]relTask{}
	for _, group := range [][]relTask{relDepends, relBlocks, relSubtasks} {
		for _, rt := range group {
			byID[rt.id] = rt
		}
	}
	for i := 1; i <= relLonelyID; i++ {
		task := seededTask(now, fmt.Sprintf("Review the merchant onboarding checklist, item %d", i))
		if rt, ok := byID[i]; ok {
			task.Title = rt.title
			task.Type = rt.typ
		}
		switch i {
		case relTaskID:
			task.Title = "Rotate the payment gateway signing keys"
		case relLonelyID:
			task.Title = "Translate the dispute notices into Portuguese"
		}
		var parent int
		switch i {
		case 58, 63:
			parent = relTaskID
		case relGrandchild:
			parent = 58
		}
		if parent != 0 {
			task.ParentTaskID = &parent
		}
		id, terr := seedTask(database, task)
		if terr != nil {
			t.Fatalf("creating task %d: %v", i, terr)
		}
		if id != i {
			t.Fatalf("task %d was created with id %d; the fixture relies on the sequence", i, id)
		}
	}
	for id, rt := range byID {
		forceTaskLifecycle(t, database, []int{id}, rt.status)
	}

	ctx := context.Background()
	for _, dep := range [][2]int{{relTaskID, 12}, {relTaskID, 7}, {51, relTaskID}, {44, relTaskID}} {
		if err := database.AddTaskDependencyWithAudit(ctx, dep[0], dep[1]); err != nil {
			t.Fatalf("adding dependency %v: %v", dep, err)
		}
	}
}

// relationshipsCardSlice returns the task page's Relationships card, from its
// marker up to the Comments card.
func relationshipsCardSlice(t *testing.T, body string) string {
	t.Helper()
	return regionBetween(t, body, `data-role="task-relationships-card"`, `data-role="task-comments-card"`)
}

// relListGroup is the opening tag of one block of the card.
const relListGroup = `<div class="list-group list-group-flush">`

// relationBlocks splits the card into its blocks, in document order.
func relationBlocks(t *testing.T, card string) []string {
	t.Helper()
	parts := strings.Split(card, relListGroup)
	if len(parts) < 2 {
		t.Fatalf("the Relationships card holds no %s", relListGroup)
	}
	return parts[1:]
}

var (
	reRelHeader = regexp.MustCompile(`<div class="list-group-header">([^<]*) <span class="badge ([^"]*)">([^<]*)</span></div>`)
	reRelRow    = regexp.MustCompile(`(?s)<div class="list-group-item[^"]*">\s*` +
		`<span class="text-secondary">([^<]*)</span>\s*` +
		`<span class="text-secondary">([^<]*)</span>\s*` +
		`<span class="[^"]*"><a ([^>]*)>([^<]*)</a></span>\s*` +
		`<span class="badge ([^"]*)">([^<]*)</span>\s*</div>`)
	reRelEmpty = regexp.MustCompile(`<div class="[^"]*\btext-secondary\b[^"]*">([^<]*)</div>`)
)

// TestTaskPage_RelationshipsCard is the gate for Acceptance Criterion 311 on a task
// with every kind of relationship: one Tabler card, placed after the Completion
// summary card and before the Comments card, titled Relationships, whose body
// holds exactly the blocks Blocks, Depends, and Sub-tasks, each with its neutral
// count badge, and whose rows show the reference, the type as plain text, the
// title as a plain navigation link, and the status badge in its mapped colour, in
// each block's row order; the subtask of a subtask is listed nowhere; the Details
// card keeps its thirteen fields.
func TestTaskPage_RelationshipsCard(t *testing.T) {
	t.Setenv("HOME", shortHome(t))
	seedRelationshipsFixture(t)

	body := servePage(t, buildMux(), "/roadmaps/"+relRoadmap+"/tasks/"+itoa(relTaskID))

	if got := strings.Count(body, `data-role="task-relationships-card"`); got != 1 {
		t.Fatalf("the page holds %d Relationships cards, want 1", got)
	}
	if !strings.Contains(body, `<div class="card mb-3" data-role="task-relationships-card">`) {
		t.Errorf("the Relationships card is not a Tabler card")
	}
	summaryAt := strings.Index(body, `<h3 class="card-title">Completion summary</h3>`)
	cardAt := strings.Index(body, `data-role="task-relationships-card"`)
	commentsAt := strings.Index(body, `data-role="task-comments-card"`)
	if summaryAt < 0 || !(summaryAt < cardAt && cardAt < commentsAt) {
		t.Errorf("the Relationships card is not between the Completion summary card and the Comments card "+
			"(summary=%d relationships=%d comments=%d)", summaryAt, cardAt, commentsAt)
	}

	card := relationshipsCardSlice(t, body)
	if !regexp.MustCompile(`<div class="card-header">\s*<h3 class="card-title">Relationships</h3>\s*</div>`).MatchString(card) {
		t.Errorf("the card header does not hold the card title Relationships")
	}
	if got := strings.Count(card, `class="list-group `); got != 3 {
		t.Errorf("the card body holds %d list-group elements, want 3", got)
	}

	blocks := relationBlocks(t, card)
	if len(blocks) != 3 {
		t.Fatalf("the card holds %d blocks, want 3", len(blocks))
	}
	want := []struct {
		label string
		rows  []relTask
	}{
		{"Blocks", relBlocks},
		{"Depends", relDepends},
		{"Sub-tasks", relSubtasks},
	}
	for i, w := range want {
		block := blocks[i]
		header := reRelHeader.FindStringSubmatch(block)
		if header == nil {
			t.Errorf("block %d has no list-group-header with a count badge", i+1)
			continue
		}
		if header[1] != w.label || !hasClassToken(header[2], "bg-secondary-lt") || header[3] != itoa(len(w.rows)) {
			t.Errorf("block %d header reads %q with badge %q %q, want %q with badge bg-secondary-lt %q",
				i+1, header[1], header[2], header[3], w.label, itoa(len(w.rows)))
		}
		if strings.Index(block, `<div class="list-group-header">`) > strings.Index(block, `<div class="list-group-item`) &&
			strings.Contains(block, `<div class="list-group-item`) {
			t.Errorf("block %q: a row precedes the header", w.label)
		}

		rows := reRelRow.FindAllStringSubmatch(block, -1)
		if got := strings.Count(block, `<div class="list-group-item`); got != len(rows) {
			t.Errorf("block %q: %d list-group-item elements, but %d match the row shape", w.label, got, len(rows))
		}
		if len(rows) != len(w.rows) {
			t.Errorf("block %q holds %d rows, want %d", w.label, len(rows), len(w.rows))
			continue
		}
		for j, rt := range w.rows {
			r := rows[j]
			ref, typ, attrs, title, badge, status := r[1], r[2], r[3], r[4], r[5], r[6]
			if ref != "#"+itoa(rt.id) {
				t.Errorf("block %q row %d: reference %q, want #%d", w.label, j+1, ref, rt.id)
			}
			if typ != string(rt.typ) {
				t.Errorf("block %q row %d: type %q, want %q", w.label, j+1, typ, rt.typ)
			}
			wantHref := `href="/roadmaps/` + relRoadmap + `/tasks/` + itoa(rt.id) + `"`
			if attrs != wantHref {
				t.Errorf("block %q row %d: the title link carries %q, want exactly %s (no target, no rel)",
					w.label, j+1, attrs, wantHref)
			}
			if title != rendered(rt.title) {
				t.Errorf("block %q row %d: title %q, want %q", w.label, j+1, title, rendered(rt.title))
			}
			if badge != taskStatusBadge(rt.status) || status != string(rt.status) {
				t.Errorf("block %q row %d: status badge %q %q, want %q %q",
					w.label, j+1, badge, status, taskStatusBadge(rt.status), rt.status)
			}
		}
		if strings.Contains(block, `>None<`) {
			t.Errorf("block %q lists tasks and still shows the None line", w.label)
		}
	}

	// The type is plain text, never a badge: the only badges of a row are its
	// status badge, so a populated card carries one badge per row plus the three
	// count badges.
	if got, wantBadges := strings.Count(card, `class="badge `), 3+len(relBlocks)+len(relDepends)+len(relSubtasks); got != wantBadges {
		t.Errorf("the card carries %d badges, want %d (three counts and one status per row)", got, wantBadges)
	}
	// The subtask of a subtask is listed in no block.
	if strings.Contains(card, "#"+itoa(relGrandchild)+"<") || strings.Contains(card, "/tasks/"+itoa(relGrandchild)+`"`) {
		t.Errorf("task #%d, a subtask of a subtask, is listed in the card", relGrandchild)
	}
	// A title carrying markup is escaped text, never markup.
	if strings.Contains(card, "<b>refund</b>") {
		t.Errorf("a related task's title reached the page as markup")
	}

	if titles, _ := datagridItems(t, detailsCardSlice(t, body)); len(titles) != 13 {
		t.Errorf("the Details card holds %d fields, want 13: %v", len(titles), titles)
	}
}

// TestTaskPage_RelationshipsCardOfATaskWithNone is the gate for Acceptance
// Criterion 311 on a task with no relationship: the card is present, each of the
// three blocks keeps its header and a count badge reading 0, and holds exactly one
// muted element reading None and no row; the Details card keeps its thirteen
// fields.
func TestTaskPage_RelationshipsCardOfATaskWithNone(t *testing.T) {
	t.Setenv("HOME", shortHome(t))
	seedRelationshipsFixture(t)

	body := servePage(t, buildMux(), "/roadmaps/"+relRoadmap+"/tasks/"+itoa(relLonelyID))
	card := relationshipsCardSlice(t, body)

	blocks := relationBlocks(t, card)
	if len(blocks) != 3 {
		t.Fatalf("the card holds %d blocks, want 3", len(blocks))
	}
	for i, label := range []string{"Blocks", "Depends", "Sub-tasks"} {
		block := blocks[i]
		header := reRelHeader.FindStringSubmatch(block)
		if header == nil || header[1] != label || !hasClassToken(header[2], "bg-secondary-lt") || header[3] != "0" {
			t.Errorf("block %d header is %v, want %q with badge bg-secondary-lt 0", i+1, header, label)
		}
		if strings.Contains(block, `list-group-item`) {
			t.Errorf("block %q of a task with no relationship holds a row", label)
		}
		empty := reRelEmpty.FindAllStringSubmatch(block, -1)
		if len(empty) != 1 || empty[0][1] != "None" {
			t.Errorf("block %q holds the text-secondary elements %v, want exactly one reading None", label, empty)
		}
	}

	if titles, _ := datagridItems(t, detailsCardSlice(t, body)); len(titles) != 13 {
		t.Errorf("the Details card holds %d fields, want 13: %v", len(titles), titles)
	}
}

// TestNewTaskRelationBlocks pins how the three blocks are formed in memory from
// the one related-tasks read: the dependency blocks follow the order of the
// task's fields, not the read's id order; a task that is both a dependency and a
// subtask is listed in both blocks; the subtask block keeps the read's order and
// only the rows whose parent is the task; and an id of either field the read did
// not return is an inconsistency, never a silently shortened block and never a
// not-found.
func TestNewTaskRelationBlocks(t *testing.T) {
	parent := 40
	other := 58
	related := []db.RelatedTask{
		{ID: 7, Title: "Provision the hardware security module"},
		{ID: 12, Title: "Inventory the gateway signing keys", ParentTaskID: &parent},
		{ID: 44, Title: "Re-sign the archived settlement files", ParentTaskID: &other},
		{ID: 63, Title: "Rotate the payout signing key", ParentTaskID: &parent},
	}
	task := &models.Task{ID: parent, DependsOn: []int{12, 7}, Blocks: []int{44}}

	blocks, err := newTaskRelationBlocks(task, related)
	if err != nil {
		t.Fatalf("newTaskRelationBlocks: %v", err)
	}
	ids := func(b taskRelationBlock) []int {
		out := make([]int, 0, len(b.Tasks))
		for _, rt := range b.Tasks {
			out = append(out, rt.ID)
		}
		return out
	}
	want := []struct {
		label string
		ids   []int
	}{
		{"Blocks", []int{44}},
		{"Depends", []int{12, 7}},
		{"Sub-tasks", []int{12, 63}},
	}
	if len(blocks) != len(want) {
		t.Fatalf("%d blocks, want %d", len(blocks), len(want))
	}
	for i, w := range want {
		if blocks[i].Label != w.label || fmt.Sprint(ids(blocks[i])) != fmt.Sprint(w.ids) {
			t.Errorf("block %d is %q %v, want %q %v", i+1, blocks[i].Label, ids(blocks[i]), w.label, w.ids)
		}
	}

	none, err := newTaskRelationBlocks(&models.Task{ID: 90, DependsOn: []int{}, Blocks: []int{}}, []db.RelatedTask{})
	if err != nil {
		t.Fatalf("newTaskRelationBlocks with no relationship: %v", err)
	}
	if len(none) != 3 {
		t.Fatalf("a task with no relationship yields %d blocks, want 3", len(none))
	}
	for _, b := range none {
		if len(b.Tasks) != 0 {
			t.Errorf("block %q of a task with no relationship lists %v", b.Label, ids(b))
		}
	}

	for _, missing := range []*models.Task{
		{ID: parent, DependsOn: []int{12, 99}},
		{ID: parent, Blocks: []int{99}},
	} {
		_, err := newTaskRelationBlocks(missing, related)
		if !errors.Is(err, errTaskRelationsInconsistent) {
			t.Errorf("an unread id in %+v yields %v, want errTaskRelationsInconsistent", missing, err)
		}
		if errors.Is(err, utils.ErrNotFound) {
			t.Errorf("an unread id in %+v is reported as not found, which the handler would answer 404", missing)
		}
	}
}
