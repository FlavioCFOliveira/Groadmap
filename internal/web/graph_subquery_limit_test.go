package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/FlavioCFOliveira/GoGraph/cypher/expr"
	"github.com/FlavioCFOliveira/Groadmap/internal/graphclient"
)

// The node-limit decision reads the statement's top level only (SPEC/WEB.md
// § Graph Data Endpoint, "The decision reads the top level only"; acceptance
// criterion 305; SPEC/GRAPH.md § Dependency Maturity Risk, mitigation 5).
//
// The defect: the decision read a RETURN or a LIMIT ANYWHERE in the masked
// statement. A RETURN confined to a subquery body made a write with no
// projection look limitable, so the endpoint appended a LIMIT the parser
// refused; and a LIMIT confined to a subquery body made a projecting statement
// look already bounded, so the endpoint returned every node it matched.

// subqueryFormTable is the form table of SPEC/WEB.md, row for row: each
// statement and whether the endpoint injects into it.
var subqueryFormTable = []struct {
	query   string
	injects bool
}{
	{"MATCH (n) RETURN n", true},
	{"MATCH (n) RETURN n LIMIT 5", false},
	{"MATCH (t) CALL { WITH t RETURN t.n AS d } SET t.d = d", false},
	{"MATCH (b:Bulk) CALL { WITH b MATCH (b)-[:HAS]->(c) RETURN c AS child LIMIT 1 } RETURN b", true},
	{"UNWIND [1, 2, 3] AS i CALL { WITH i CREATE (:Probe {v: i}) } IN TRANSACTIONS OF 1 ROWS", false},
	{"MATCH (n) WHERE COUNT { MATCH (n)-->(m) RETURN m } > 1 SET n.busy = true", false},
	{"MATCH (n) WHERE COUNT { MATCH (n)-->(m) RETURN m } > 1 RETURN n", true},
	{"MATCH (n) WHERE EXISTS { MATCH (n)-->(m) RETURN m LIMIT 1 } SET n.linked = true", false},
	{"MATCH (n) WHERE EXISTS { MATCH (n)-->(m) RETURN m LIMIT 1 } RETURN n", true},
	{"MATCH (n) SET n.names = COLLECT { MATCH (n)-->(m) RETURN m.name }", false},
	{"MATCH (n) RETURN n, COLLECT { MATCH (n)-->(m) RETURN m.name LIMIT 3 } AS names", true},
	{"SHOW INDEXES YIELD name RETURN name", false},
}

// TestApplyGraphLimit_TheFormTableRowByRow asserts every row of the form table in
// both directions: the rows that inject receive exactly the appended clause, and
// the rows that do not are sent unchanged. A test that only checked suppression
// would be satisfied by an endpoint that injects nothing at all.
func TestApplyGraphLimit_TheFormTableRowByRow(t *testing.T) {
	const limit = 50
	for _, row := range subqueryFormTable {
		t.Run(row.query, func(t *testing.T) {
			want := row.query
			if row.injects {
				want = row.query + "\nLIMIT " + strconv.Itoa(limit)
			}
			if got := applyGraphLimit(row.query, limit); got != want {
				t.Errorf("applyGraphLimit(%q, %d) = %q, want %q (injects = %v)",
					row.query, limit, got, want, row.injects)
			}
		})
	}
}

// TestTopLevelOnly_BlanksEveryBodyAndKeepsTheRest pins the recognition the table
// rests on: braces delimit a body, a body nested in a body is blanked with it, a
// brace already masked as part of a literal is not counted, and an unbalanced
// brace neither panics nor drives the depth negative.
func TestTopLevelOnly_BlanksEveryBodyAndKeepsTheRest(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"no braces", "MATCH (n) RETURN n", "MATCH (n) RETURN n"},
		{"one body", "A { RETURN x } B", "A " + blank("{ RETURN x }") + " B"},
		{"a nested body", "A { B { RETURN x } C } D", "A " + blank("{ B { RETURN x } C }") + " D"},
		{"two bodies", "{ x } RETURN { y }", blank("{ x }") + " RETURN " + blank("{ y }")},
		{"a stray closing brace", "} RETURN n", "} RETURN n"},
		{"an unclosed body", "RETURN { LIMIT 1", "RETURN " + blank("{ LIMIT 1")},
		{"multi-byte text outside a body", "MATCH (n:Café) { é } RETURN n", "MATCH (n:Café) " + blank("{ é }") + " RETURN n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := topLevelOnly(c.in)
			if got != c.want {
				t.Errorf("topLevelOnly(%q) = %q, want %q", c.in, got, c.want)
			}
			if len(got) != len(c.in) {
				t.Errorf("topLevelOnly(%q) changed the length from %d to %d", c.in, len(c.in), len(got))
			}
		})
	}

	t.Run("a brace inside a literal is masked before it is counted", func(t *testing.T) {
		const q = "MATCH (n) WHERE n.note = '{' RETURN n"
		if got := applyGraphLimit(q, 50); got != q+"\nLIMIT 50" {
			t.Errorf("applyGraphLimit(%q, 50) = %q: an opening brace inside a string literal swallowed "+
				"the top-level RETURN", q, got)
		}
	})
}

// blank is text of the same byte length as s, every byte a space: what
// topLevelOnly leaves where a body was.
func blank(s string) string { return strings.Repeat(" ", len(s)) }

// sendOrFail runs a statement through the client every surface uses and
// requires it to succeed.
func sendOrFail(t *testing.T, socket, statement string) *graphclient.Result {
	t.Helper()
	result, err := graphclient.Send(context.Background(), socket, statement)
	if err != nil {
		t.Fatalf("%q failed: %v", statement, err)
	}
	return result
}

// countOf runs a single-cell count statement and returns the integer.
func countOf(t *testing.T, socket, statement string) int64 {
	t.Helper()
	result := sendOrFail(t, socket, statement)
	if len(result.Rows) != 1 || len(result.Rows[0]) != 1 {
		t.Fatalf("%q returned %v, want one cell", statement, result.Rows)
	}
	n, ok := result.Rows[0][0].(expr.IntegerValue)
	if !ok {
		t.Fatalf("%q returned %#v, want an integer", statement, result.Rows[0][0])
	}
	return int64(n)
}

// graphDataNodes runs q through the endpoint at limit and returns the nodes of
// a 200 answer, failing on any other status.
func graphDataNodes(t *testing.T, name, q string, limit int) []map[string]any {
	t.Helper()
	rec := doGraphData(t, name, url.Values{"q": {q}, "limit": {strconv.Itoa(limit)}})
	if rec.Code != http.StatusOK {
		kind, reason := decodeQueryError(t, rec.Body.Bytes())
		t.Fatalf("%q: status = %d, want 200 (kind=%q, reason=%q)", q, rec.Code, kind, reason)
	}
	var body struct {
		Nodes []map[string]any `json:"nodes"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding %q's body: %v; body=%q", q, err, rec.Body.String())
	}
	return body.Nodes
}

// TestHandleGraphData_SubqueryFormsDecideNothing is criterion 305 against a real
// server: the forms whose only RETURN is in a subquery body are answered 200 and
// carry out their write, and the forms that project at the top level are bounded
// by the limit even when a subquery body carries a LIMIT of its own.
func TestHandleGraphData_SubqueryFormsDecideNothing(t *testing.T) {
	t.Setenv("HOME", shortHome(t))
	name := seedRoadmap(t, "release-train")
	serveGraph(t, name)
	socket, err := graphclient.SocketPath(name)
	if err != nil {
		t.Fatalf("deriving the socket: %v", err)
	}

	// 120 Bulk nodes, each joined by HAS to two named parts, and two items that
	// carry n. Every Bulk node has more than one outgoing relationship, so the
	// COUNT and EXISTS predicates match 120 nodes: more than the limit, so a
	// bounded answer is distinguishable from an unbounded one.
	const bulk, limit = 120, 50
	sendOrFail(t, socket, "UNWIND range(1, "+strconv.Itoa(bulk)+") AS i "+
		"CREATE (b:Bulk {i: i})-[:HAS]->(:Part {name: 'gear-' + toString(i)}), "+
		"(b)-[:HAS]->(:Part {name: 'axle-' + toString(i)})")
	sendOrFail(t, socket, "CREATE (:Item {n: 7}), (:Item {n: 11})")

	countBulk := func(nodes []map[string]any) int {
		n := 0
		for _, node := range nodes {
			labels, _ := node["labels"].([]any)
			for _, l := range labels {
				if l == "Bulk" {
					n++
				}
			}
		}
		return n
	}

	t.Run("a LIMIT inside a CALL body does not bound the result", func(t *testing.T) {
		nodes := graphDataNodes(t, name,
			"MATCH (b:Bulk) CALL { WITH b MATCH (b)-[:HAS]->(c) RETURN c AS child LIMIT 1 } RETURN b", limit)
		if got := countBulk(nodes); got != limit {
			t.Errorf("the endpoint returned %d Bulk nodes, want exactly %d: the subquery's LIMIT bounds "+
				"its own rows, not the statement's result", got, limit)
		}
	})

	t.Run("a RETURN inside a CALL body is not a projection", func(t *testing.T) {
		graphDataNodes(t, name, "MATCH (t) CALL { WITH t RETURN t.n AS d } SET t.d = d", limit)
		if missing := countOf(t, socket, "MATCH (t) WHERE t.n IS NOT NULL AND (t.d IS NULL OR t.d <> t.n) RETURN count(t)"); missing != 0 {
			t.Errorf("%d node(s) carrying n do not carry an equal d after the write", missing)
		}
		if got := countOf(t, socket, "MATCH (t) WHERE t.d IS NOT NULL RETURN count(t)"); got != 2 {
			t.Errorf("%d node(s) carry d, want the 2 that carry n", got)
		}
	})

	t.Run("the COUNT body", func(t *testing.T) {
		graphDataNodes(t, name, "MATCH (n) WHERE COUNT { MATCH (n)-->(m) RETURN m } > 1 SET n.busy = true", limit)
		if got := countOf(t, socket, "MATCH (n) WHERE n.busy = true RETURN count(n)"); got != bulk {
			t.Errorf("%d node(s) were marked busy, want all %d: the write is not bounded by the limit", got, bulk)
		}
		nodes := graphDataNodes(t, name, "MATCH (n) WHERE COUNT { MATCH (n)-->(m) RETURN m } > 1 RETURN n", limit)
		if len(nodes) != limit {
			t.Errorf("the projecting COUNT form returned %d nodes, want exactly %d", len(nodes), limit)
		}
	})

	t.Run("the EXISTS body", func(t *testing.T) {
		graphDataNodes(t, name, "MATCH (n) WHERE EXISTS { MATCH (n)-->(m) RETURN m LIMIT 1 } SET n.linked = true", limit)
		if got := countOf(t, socket, "MATCH (n) WHERE n.linked = true RETURN count(n)"); got != bulk {
			t.Errorf("%d node(s) were marked linked, want all %d", got, bulk)
		}
		nodes := graphDataNodes(t, name, "MATCH (n) WHERE EXISTS { MATCH (n)-->(m) RETURN m LIMIT 1 } RETURN n", limit)
		if len(nodes) != limit {
			t.Errorf("the projecting EXISTS form returned %d nodes, want exactly %d: the body's LIMIT "+
				"does not bound the statement", len(nodes), limit)
		}
	})

	t.Run("the COLLECT body", func(t *testing.T) {
		graphDataNodes(t, name, "MATCH (n) SET n.names = COLLECT { MATCH (n)-->(m) RETURN m.name }", limit)
		if got := countOf(t, socket, "MATCH (b:Bulk) WHERE size(b.names) = 2 RETURN count(b)"); got != bulk {
			t.Errorf("%d Bulk node(s) carry their two part names, want all %d", got, bulk)
		}
		nodes := graphDataNodes(t, name,
			"MATCH (n) RETURN n, COLLECT { MATCH (n)-->(m) RETURN m.name LIMIT 3 } AS names", limit)
		if len(nodes) != limit {
			t.Errorf("the projecting COLLECT form returned %d nodes, want exactly %d", len(nodes), limit)
		}
	})

	t.Run("the batched CALL IN TRANSACTIONS", func(t *testing.T) {
		graphDataNodes(t, name,
			"UNWIND [1, 2, 3] AS i CALL { WITH i CREATE (:Probe {v: i}) } IN TRANSACTIONS OF 1 ROWS", limit)
		result := sendOrFail(t, socket, "MATCH (p:Probe) RETURN p.v ORDER BY p.v")
		got := make([]string, 0, len(result.Rows))
		for _, row := range result.Rows {
			got = append(got, row[0].String())
		}
		if strings.Join(got, ",") != "1,2,3" {
			t.Errorf("the store holds Probe values %v, want exactly 1, 2 and 3", got)
		}
	})
}
