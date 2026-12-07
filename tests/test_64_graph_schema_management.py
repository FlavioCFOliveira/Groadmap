#!/usr/bin/env python3
"""
Test 64: schema management through `rmp graph serve` and `rmp graph client`.

End-to-end backstop for SPEC/GRAPH.md "Schema Management", Acceptance
Criteria 32 to 38, and the schema half of Acceptance Criterion 62, driven against
the compiled ./bin/rmp.

A knowledge graph's schema -- its indexes and its constraints -- is managed by
sending DDL to a running graph server. `rmp graph execute` is withdrawn: `rmp
graph serve` is the only thing that opens (and, the first time, creates) a
store, and `rmp graph client` is the only thing that runs a statement against
it, so every invocation below is a client of the server this module's fixture
starts. Three things about that make an end-to-end suite the only place several
of these criteria can be established at all, rather than a duplicate of the Go
tests:

- A schema definition must survive the PROCESS boundary, and the boundary that
  matters has moved. No invocation checkpoints any more: the server holds the
  store open for its whole life and takes its checkpoint at SHUTDOWN, folding
  the write-ahead log the CREATE INDEX event was living in into the snapshot and
  truncating the log. An implementation whose snapshot carries no schema passes
  every assertion made against the server that created it and loses the index
  the moment that server stops, so the assertion that matters is the one made
  through a SECOND server started over the folded snapshot (AC33). Every such
  case here therefore runs the statements, STOPS the server, and reads the
  schema back through a new one -- and
  test_ac63_the_shutdown_checkpoint_folds_the_log_and_the_schema_survives_it
  measures the fold itself, so "it survived a checkpoint" is an observation
  rather than a claim.

- Several criteria turn on the EXIT CODE, and two of them carry the code a
  reader does not expect: a duplicate create and a drop of an object that does
  not exist are engine failures and exit 1, not the 6 a Groadmap-level refusal
  would carry (AC37). A badly spaced DDL statement likewise exits 1, because
  Groadmap inspects nothing and the engine refuses it (AC37). Exit codes are a
  property of the binary, not of a function.

- Two surfaces answer a schema-introspection command -- `graph client` and the
  read-only web graph data endpoint -- and they must agree. The exit code alone
  establishes nothing there: a read path constructed without the recovered
  schema answers the identical query with ZERO ROWS and exits 0, so the rows are
  what is compared (AC34). Both surfaces now reach the graph through the same
  running server rather than through two openings of one store, which is what
  makes their disagreement, if any, a disagreement about the RESPONSE SHAPE and
  nothing else.

One limitation of that last comparison is recorded here rather than hidden. The
web graph data endpoint's response shape is `{"nodes": [...], "edges": [...]}`
and carries no tabular rows at all (SPEC/DATA_FORMATS.md "Graph View Data"), so
a schema listing requested through it comes back as the empty graph. The row
comparison is therefore made through the CLI, and the endpoint is asserted to
answer the same statement successfully against the same store with the shape its
own contract gives it. AC34 settles the two the same way: the endpoint answers the
statement HTTP 200 with the empty graph, and an assertion that it reports the row
named spec_key is one that criterion forbids.
"""

import http.client
import inspect
import json
import os
import subprocess
import sys
import tempfile
import time
import urllib.parse

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))

from tests.base_test import (
    GroadmapTestBase, assert_graph_write_shape, write_ahead_log_fingerprint,
)


EXIT_OK = 0
EXIT_ENGINE = 1
# The code a refusal made by Groadmap itself carries. Only one such refusal is
# left on a statement -- a query longer than the maximum -- so this constant
# exists to name what the engine's failures are NOT.
EXIT_VALIDATION = 6

# The fixed prefix of the parse-or-execution line (SPEC/GRAPH.md "Error Handling
# and Exit Codes", rule 2), as the user reads it. What follows it is the engine's
# own diagnostic, which this module does not match.
PARSE_HEAD = "Error: graph engine error: graph query failed: "

# The one fragment of the generic text the engine's Bolt server substitutes for a
# failure it classifies as its own fault, which names nothing but a session. It is
# used ONLY to assert that a schema failure does NOT arrive as that text
# (Acceptance Criterion 37); nothing here recognises a failure by it.
SESSION_ONLY_TEXT = "(session: "

# The roadmap every case runs against: a realistic backend platform whose
# specifications are the nodes the indexes and constraints below are declared
# over.
ROADMAP = "backend-platform"

# A realistic knowledge-graph fixture: three specifications of that platform,
# one depending on another, each carrying the properties the indexes below are
# declared over.
SEED_QUERY = (
    "CREATE (a:Spec {key:'user-authentication', title:'User authentication', ord:1})"
    "-[:DEPENDS_ON]->"
    "(b:Spec {key:'credential-storage', title:'Credential storage', ord:2}) "
    "CREATE (c:Spec {key:'session-management', title:'Session management', ord:3})"
)


class SchemaTestBase:
    """Shared fixture: a roadmap whose graph carries the seed above, served.

    The server is started BEFORE the seed because starting one is what creates
    the graph store; nothing else does, and a statement sent with nothing
    listening fails rather than opening anything (SPEC/GRAPH.md "Server
    Startup", step 1).
    """

    def setup_method(self):
        self.test = GroadmapTestBase()
        self.test.setup()
        self.roadmap = ROADMAP
        self.server = self.test.served_roadmap(self.roadmap, SEED_QUERY)

    def teardown_method(self):
        self.test.teardown()

    # ---- helpers -----------------------------------------------------

    def run(self, query):
        """One `rmp graph client` invocation: its own process, every time.

        The process boundary is deliberate and is not incidental to the module.
        Each statement is parsed, sent, executed and answered in a connection of
        its own, so nothing an earlier statement left in a client's memory can
        make a later one appear to work.
        """
        return self.test.graph_client(self.roadmap, query=query)

    def ok(self, query):
        """Run a statement that must succeed, and return its parsed stdout."""
        return self.test.graph_ok(self.roadmap, query=query)

    def refused_with_diagnostic(self, query, *named):
        """Run a schema statement the engine refuses, and require what
        Acceptance Criterion 37 requires of the refusal: exit code 1, nothing on
        stdout, and a first stderr line that is the parse-or-execution line
        carrying, after its fixed prefix, the engine's own diagnostic -- not the
        generic text that names only a session.

        `named` are words the STATEMENT itself wrote -- the object's name, the
        rule, the property -- which the engine's diagnostic for that refusal
        repeats and the generic text cannot. They are asserted present so that a
        diagnostic that is merely non-empty cannot pass; nothing of the engine's
        own wording is matched. Returns the diagnostic.
        """
        code, stdout, stderr = self.run(query)
        assert code == EXIT_ENGINE, (
            f"AC37: {query!r} must fail in the engine with exit {EXIT_ENGINE}; "
            f"exit={code} stderr={stderr!r}")
        assert stdout.strip() == "", f"AC37: {query!r} wrote to stdout: {stdout!r}"
        line = stderr.splitlines()[0] if stderr else ""
        assert line.startswith(PARSE_HEAD), (
            f"AC37: {query!r} must write the parse-or-execution line\n"
            f"  expected prefix: {PARSE_HEAD!r}\n  captured: {line!r}")
        diagnostic = line[len(PARSE_HEAD):]
        assert diagnostic.strip(), (
            f"AC37: {query!r} carries no diagnostic after the fixed prefix: {line!r}")
        assert SESSION_ONLY_TEXT not in stderr, (
            f"AC37: {query!r} arrived as the generic text naming only a session, not as "
            f"the engine's diagnostic for the refusal: {stderr!r}")
        for word in named:
            assert word in diagnostic, (
                f"AC37: the diagnostic for {query!r} does not name {word!r}, which the "
                f"statement wrote: {diagnostic!r}")
        return diagnostic

    def restart_server(self):
        """Stop the server and start a fresh one over the store it left.

        This is the process boundary the durability criteria are about. The stop
        is a SIGINT, which is the signal the shutdown sequence is specified for:
        the server drains, shuts the Bolt server down, CHECKPOINTS -- folding the
        write-ahead log into the snapshot and truncating it -- releases the lock,
        removes its socket and exits 0. The server started afterwards therefore
        reads a snapshot, not a log, and the schema it reports is the schema
        recovery reconstructed from disk rather than anything the previous
        process held in memory.
        """
        code = self.server.stop()
        assert code == EXIT_OK, (
            f"`rmp graph serve -r {self.roadmap}` must exit 0 when it is stopped by SIGINT, "
            f"because the shutdown checkpoint is part of that exit; got {code} with "
            f"stderr={self.server.stderr_text()!r}")
        self.server = self.test.start_graph_server(self.roadmap)
        return self.server

    # ---- reading the store from outside the engine ---------------------

    def graph_dir(self):
        return self.test.home_dir / ".roadmaps" / self.roadmap / "graph"

    def log_fingerprint(self):
        """Every file of the store's write-ahead log, each by content hash.

        A change in it is a record appended to the log, observed from outside
        the engine rather than inferred from a statement's answer. The fold is
        observed through the snapshot it writes instead: a fold discards only
        whole segments, so a log shorter than one segment keeps its one segment
        whatever the fold covered (SPEC/GRAPH.md § Synchronous Checkpoint on
        Write, step 3).
        """
        return write_ahead_log_fingerprint(self.graph_dir())

    def snapshot_files(self):
        """Every file under the store's snapshot directory, relative to it.

        Empty when no checkpoint has ever run: a store that has only ever been
        written to has a log and no snapshot at all.
        """
        root = self.graph_dir() / "snapshot"
        if not root.exists():
            return []
        found = []
        for dirpath, dirnames, filenames in os.walk(root):
            dirnames.sort()
            for name in sorted(filenames):
                found.append(os.path.relpath(os.path.join(dirpath, name), root))
        return sorted(found)

    # ---- reading the schema through the engine -------------------------

    def schema_rows(self, statement):
        """The full row set a SHOW statement reports."""
        result = self.ok(statement)
        assert "columns" in result and "rows" in result, (
            f"{statement!r} must return the columns/rows listing shape, not "
            f"{result!r}")
        return result["rows"]

    def schema_names(self, statement="SHOW INDEXES"):
        """The `name` column of every row a SHOW statement reports."""
        result = self.ok(statement)
        name_col = result["columns"].index("name")
        return [row[name_col] for row in result["rows"]]

    def node_count(self):
        return self.ok("MATCH (n) RETURN count(n)")["rows"][0][0]

    def edge_count(self):
        return self.ok("MATCH ()-[r]->() RETURN count(r)")["rows"][0][0]


class TestGraphSchemaStatements(SchemaTestBase):
    """AC32, AC33, AC35, AC36: the statements, their durability, their names."""

    # ---- AC32: each statement returns the shape the specification gives it ---

    def test_ac62_index_lifecycle_across_separate_invocations(self):
        result = self.ok("CREATE INDEX spec_key FOR (n:Spec) ON (n.key)")
        assert_graph_write_shape(
            result,
            "AC32: a schema-mutating statement produces no result columns and "
            'returns {"ok": true}, carrying the counters of the object it '
            "registered",
            {"indexesAdded": 1})

        # A SEPARATE SERVER -- the one that created the index has been stopped,
        # and its shutdown checkpoint folded the log into the snapshot -- must
        # still see it. This is the assertion the destroyed-schema defect fails
        # (AC33): every read below is answered by a process that never saw the
        # CREATE INDEX and reconstructed the definition from disk.
        self.restart_server()

        listing = self.ok("SHOW INDEXES")
        assert set(listing.keys()) == {"columns", "rows"}, (
            f"AC32: SHOW INDEXES returns the columns/rows shape even though it "
            f"carries no RETURN clause, not {{'ok': true}}; got {listing!r}")
        assert listing["columns"] == [
            "name", "state", "type", "entityType", "labelsOrTypes", "properties",
        ], f"AC32: unexpected SHOW INDEXES columns: {listing['columns']!r}"
        assert [row[0] for row in listing["rows"]] == ["spec_key"], (
            f"AC32/AC33: SHOW INDEXES must report the index created before the "
            f"server that holds this store was started; got {listing['rows']!r}")

        result = self.ok("DROP INDEX spec_key")
        assert_graph_write_shape(
            result, "AC32: DROP INDEX returns ok and reports the index it dropped",
            {"indexesRemoved": 1})
        assert self.schema_names() == [], (
            "AC32: a dropped index must be gone from a subsequent SHOW INDEXES")

        # And the drop survives the boundary too, in the other direction: a
        # store whose snapshot re-registered a dropped definition would pass the
        # line above and fail this one.
        self.restart_server()
        assert self.schema_names() == [], (
            "AC32/AC33: a dropped index must not come back when the store is "
            "checkpointed and reopened")

    def test_ac62_constraint_lifecycle_across_separate_invocations(self):
        result = self.ok("CREATE CONSTRAINT spec_key_uq FOR (n:Spec) REQUIRE n.key IS UNIQUE")
        # constraintsAdded and no indexesAdded: a UNIQUE constraint's backing
        # index is the engine's own bookkeeping, not an index the caller asked
        # for, and it is not counted as one.
        assert_graph_write_shape(result, "AC32: CREATE CONSTRAINT", {"constraintsAdded": 1})

        self.restart_server()

        listing = self.ok("SHOW CONSTRAINTS")
        assert listing["columns"] == [
            "name", "type", "entityType", "labelsOrTypes", "properties", "propertyType",
        ], f"AC32: unexpected SHOW CONSTRAINTS columns: {listing['columns']!r}"
        assert [row[0] for row in listing["rows"]] == ["spec_key_uq"], (
            f"AC32/AC33: SHOW CONSTRAINTS must report the constraint created "
            f"before this server was started; got {listing['rows']!r}")

        assert_graph_write_shape(
            self.ok("DROP CONSTRAINT spec_key_uq"), "AC32: DROP CONSTRAINT",
            {"constraintsRemoved": 1})
        assert self.schema_names("SHOW CONSTRAINTS") == [], (
            "AC32: a dropped constraint must be gone from a subsequent listing")

        self.restart_server()
        assert self.schema_names("SHOW CONSTRAINTS") == [], (
            "AC32/AC33: a dropped constraint must not come back when the store is "
            "checkpointed and reopened")

    def test_ac32_every_further_schema_form_succeeds_is_listed_and_drops(self):
        """AC32's further forms: an index over a relationship property, a lookup
        index of relationships by type, a bit-sliced index over an integer node
        property, and a property-type constraint. Each prints {"ok": true},
        exits 0, is reported by SHOW INDEXES or SHOW CONSTRAINTS under its name,
        and is gone after its DROP.
        """
        indexes = (
            ("CREATE INDEX dep_weight FOR ()-[r:DEPENDS_ON]-() ON (r.weight)", "dep_weight"),
            ("CREATE LOOKUP INDEX rel_types FOR ()-[r]-() ON EACH type(r)", "rel_types"),
            ("CREATE INDEX spec_ord_bsi FOR (n:Spec) ON (n.ord) OPTIONS {indexType: 'bsi'}", "spec_ord_bsi"),
        )
        for statement, name in indexes:
            assert_graph_write_shape(
                self.ok(statement), f"AC32: {statement}", {"indexesAdded": 1})
            assert name in self.schema_names(), (
                f"AC32: SHOW INDEXES must report {name!r} after {statement!r}; got "
                f"{self.schema_names()!r}")

        statement = "CREATE CONSTRAINT spec_ord_int FOR (n:Spec) REQUIRE n.ord IS :: INTEGER"
        assert_graph_write_shape(self.ok(statement), f"AC32: {statement}", {"constraintsAdded": 1})
        listing = self.ok("SHOW CONSTRAINTS")
        rows = {row[0]: dict(zip(listing["columns"], row)) for row in listing["rows"]}
        assert "spec_ord_int" in rows, (
            f"AC32: SHOW CONSTRAINTS must report spec_ord_int; got {listing['rows']!r}")
        assert rows["spec_ord_int"]["propertyType"] == "INTEGER", (
            f"AC32: the spec_ord_int row must carry INTEGER in its propertyType column; got "
            f"{rows['spec_ord_int']!r}")

        # The property-type constraint is ENFORCED, not merely listed: a value of
        # another type is refused and leaves nothing behind, while a value of the
        # declared type and a node that holds no ord at all are both accepted.
        code, stdout, stderr = self.run("CREATE (:Spec {ord: 'first'})")
        assert code == EXIT_ENGINE, (
            f"AC32: a string ord must be refused by the property-type constraint with exit "
            f"{EXIT_ENGINE}; exit={code} stdout={stdout!r} stderr={stderr!r}")
        assert self.ok("MATCH (n:Spec) WHERE n.ord = 'first' RETURN count(n)")["rows"][0][0] == 0, (
            "AC32: the refused write must leave no node behind")
        assert_graph_write_shape(
            self.ok("CREATE (:Spec {ord: 7})"), "AC32: an integer ord is accepted",
            {"nodesCreated": 1, "propertiesWritten": 1, "labelsAdded": 1})
        assert_graph_write_shape(
            self.ok("CREATE (:Spec {key: 'no-ord'})"),
            "AC32: a node that holds no ord is accepted: the rule does not require presence",
            {"nodesCreated": 1, "propertiesWritten": 1, "labelsAdded": 1})

        for _statement, name in indexes:
            assert_graph_write_shape(
                self.ok(f"DROP INDEX {name}"), f"AC32: DROP INDEX {name}", {"indexesRemoved": 1})
            assert name not in self.schema_names(), (
                f"AC32: {name!r} must be gone from SHOW INDEXES after its DROP")
        assert_graph_write_shape(
            self.ok("DROP CONSTRAINT spec_ord_int"), "AC32: DROP CONSTRAINT spec_ord_int",
            {"constraintsRemoved": 1})
        assert self.schema_names("SHOW CONSTRAINTS") == [], (
            "AC32: spec_ord_int must be gone from SHOW CONSTRAINTS after its DROP")

    # ---- AC33: the schema survives the checkpoint, and a constraint is
    #            still ENFORCED afterwards ---------------------------------

    def test_ac63_the_shutdown_checkpoint_folds_the_log_and_the_schema_survives_it(self):
        """The criterion's own mechanism, measured rather than assumed.

        "The definition survives a checkpoint" is only worth asserting if a
        checkpoint really happened, and nothing in a statement's answer says
        whether one did. The files on disk do: before the stop the write-ahead log
        has gained the events and there is no snapshot at all; after it the
        snapshot exists. Reading the schema back
        through a new server is then an assertion about a snapshot, which is
        exactly the artefact the destroyed-schema defect wrote without it.
        """
        empty_log = self.log_fingerprint()
        self.ok("CREATE INDEX spec_key FOR (n:Spec) ON (n.key)")
        self.ok("CREATE CONSTRAINT spec_title_nn FOR (n:Spec) REQUIRE n.title IS NOT NULL")

        assert self.log_fingerprint() != empty_log, (
            "AC33: the definitions must be living in the write-ahead log before the "
            "checkpoint; a log they did not change would mean this case could not "
            "observe the fold")
        before_snapshot = self.snapshot_files()

        self.restart_server()

        after_snapshot = self.snapshot_files()
        assert after_snapshot and after_snapshot != before_snapshot, (
            f"AC33: the shutdown checkpoint must have written the snapshot the schema now "
            f"lives in; snapshot files were {before_snapshot!r} and are {after_snapshot!r}")

        assert self.schema_names() == ["spec_key"], (
            "AC33: the index must be reported by a server reading the folded snapshot")
        assert self.schema_names("SHOW CONSTRAINTS") == ["spec_title_nn"], (
            "AC33: the constraint must be reported by a server reading the folded snapshot")
        assert self.node_count() == 3, (
            "AC33: the seeded data must survive the fold alongside the definitions")

    def test_ac63_constraint_is_still_enforced_after_the_process_boundary(self):
        """A constraint that is merely LISTED is not a constraint that is
        APPLIED, so the criterion asks for the write to be refused.

        Executed against an implementation whose checkpoint dropped the
        constraint, the duplicate create below exits 0 reporting {"ok": true}
        and the duplicate is stored -- the silent integrity loss this test
        exists to catch. The server that registered the constraint is stopped
        first, so the refusal comes from a process that recovered it from the
        snapshot rather than from one that still had it in memory.
        """
        self.ok("CREATE CONSTRAINT spec_key_uq FOR (n:Spec) REQUIRE n.key IS UNIQUE")
        self.restart_server()

        code, stdout, stderr = self.run("CREATE (:Spec {key:'user-authentication'})")
        assert code == EXIT_ENGINE, (
            f"AC33: with spec_key_uq declared over Spec.key and a node already "
            f"carrying 'user-authentication', a second create of that key must "
            f"fail; exit={code} stdout={stdout!r} stderr={stderr!r}")
        assert "constraint" in stderr.lower(), (
            f"AC33: the refusal must name the constraint that failed; got {stderr!r}")

        # And the read-back reports one such node, not two.
        count = self.ok("MATCH (n:Spec {key:'user-authentication'}) RETURN count(n)")["rows"][0][0]
        assert count == 1, (
            f"AC33: the duplicate must not have been stored; the graph holds "
            f"{count} nodes with that key")

    def test_ac63_index_survives_later_unrelated_writes_and_the_shutdown_checkpoint(self):
        """An ordinary write later in the graph's life must not destroy a
        definition that was already there, and neither must the checkpoint that
        folds all of them together at shutdown.

        The writes no longer checkpoint one at a time -- the server does that
        once, on the way out -- so what this exercises is a log holding a schema
        event and three data events, folded in one pass, and a fresh server
        reading the result.
        """
        self.ok("CREATE INDEX spec_key FOR (n:Spec) ON (n.key)")
        self.ok("CREATE (:Spec {key:'audit-logging', title:'Audit logging', ord:4})")
        self.ok("MATCH (n:Spec {key:'audit-logging'}) SET n.status = 'draft'")
        self.ok("MATCH (n:Spec {key:'audit-logging'}) DETACH DELETE n")

        assert self.schema_names() == ["spec_key"], (
            "AC33: an ordinary create, update and delete may not destroy a schema "
            "definition already registered")

        self.restart_server()

        assert self.schema_names() == ["spec_key"], (
            "AC33: nor may the shutdown checkpoint that folds all four events into "
            "one snapshot")
        assert self.node_count() == 3, (
            "AC33: the data half of the fold must be right too -- the node created "
            "and then deleted must be gone, and the three seeded ones must remain")

    # ---- AC35: names ---------------------------------------------------

    def test_ac65_declared_name_is_verbatim_and_derived_name_is_the_only_drop_key(self):
        self.ok("CREATE INDEX spec_key FOR (n:Spec) ON (n.key)")
        assert self.schema_names() == ["spec_key"], (
            "AC35: a declared name is used verbatim, with nothing appended")

        self.ok("CREATE INDEX FOR (n:Spec) ON (n.title)")
        assert sorted(self.schema_names()) == ["spec_key", "spec_title_hash"], (
            f"AC35: an omitted name is derived as <label>_<property>_<kind>; "
            f"got {self.schema_names()!r}")

        # The derived name is the ONLY name a drop accepts. Dropping by the name
        # a reader would guess fails, and leaves the index in place.
        code, _stdout, stderr = self.run("DROP INDEX spec_title")
        assert code == EXIT_ENGINE, (
            f"AC35: DROP INDEX by a name no object carries must fail with exit "
            f"{EXIT_ENGINE}; exit={code} stderr={stderr!r}")
        assert "spec_title_hash" in self.schema_names(), (
            "AC35: a failed drop must leave the index in place")

        assert_graph_write_shape(
            self.ok("DROP INDEX spec_title_hash"),
            "AC35: dropping the unnamed index by its derived name",
            {"indexesRemoved": 1})
        assert self.schema_names() == ["spec_key"], (
            "AC35: the derived name is what drops the unnamed index")

        # The derived name is a property of the DEFINITION and not of the
        # session that minted it, so it is still the name after the store has
        # been folded and reopened.
        self.ok("CREATE INDEX FOR (n:Spec) ON (n.title)")
        self.restart_server()
        assert sorted(self.schema_names()) == ["spec_key", "spec_title_hash"], (
            f"AC35: a derived name must be recovered from the snapshot unchanged; "
            f"got {self.schema_names()!r}")

    def test_ac65_unnamed_constraint_is_derived_and_dropped_by_the_derived_name(self):
        self.ok("CREATE CONSTRAINT FOR (n:Spec) REQUIRE n.title IS NOT NULL")
        names = self.schema_names("SHOW CONSTRAINTS")
        assert len(names) == 1, f"AC35: expected one constraint; got {names!r}"
        derived = names[0]
        assert derived != "" and "title" in derived, (
            f"AC35: the derived constraint name must be built from the label and "
            f"property; got {derived!r}")

        # It is the same name after the boundary, which is what makes it usable
        # as a drop key by a caller who read it out of an earlier listing.
        self.restart_server()
        assert self.schema_names("SHOW CONSTRAINTS") == [derived], (
            f"AC35: the derived constraint name must survive the checkpoint and the "
            f"reopen; got {self.schema_names('SHOW CONSTRAINTS')!r}, want [{derived!r}]")

        assert_graph_write_shape(
            self.ok(f"DROP CONSTRAINT {derived}"),
            "AC35: dropping the unnamed constraint by its derived name",
            {"constraintsRemoved": 1})
        assert self.schema_names("SHOW CONSTRAINTS") == [], (
            "AC35: the derived name is what drops the unnamed constraint")

    # ---- AC36: altering an index is two invocations ---------------------

    def test_ac66_altering_an_index_is_two_invocations_with_a_visible_gap(self):
        self.ok("CREATE INDEX spec_ord FOR (n:Spec) ON (n.ord)")
        rows = self.schema_rows("SHOW INDEXES")
        kind_col = self.ok("SHOW INDEXES")["columns"].index("type")
        assert rows[0][kind_col] == "hash", (
            f"AC36: an index is a hash index by default; got {rows[0]!r}")

        assert_graph_write_shape(
            self.ok("DROP INDEX spec_ord"), "AC36: the drop half of an alter",
            {"indexesRemoved": 1})

        # BETWEEN the two invocations the index is absent, and a query over the
        # property it covered still returns the correct rows -- which is what
        # establishes that the intermediate state costs speed and not answers.
        assert self.schema_names() == [], (
            "AC36: between the drop and the create, SHOW INDEXES must report the "
            "index absent")
        ordered = self.ok("MATCH (s:Spec) WHERE s.ord >= 2 RETURN s.key AS k ORDER BY s.ord")
        assert [row[0] for row in ordered["rows"]] == [
            "credential-storage", "session-management"], (
            f"AC36: a query over the uncovered property must still return the "
            f"correct rows; got {ordered['rows']!r}")

        self.ok("CREATE INDEX spec_ord FOR (n:Spec) ON (n.ord) OPTIONS {indexType: 'btree'}")
        listing = self.ok("SHOW INDEXES")
        kind_col = listing["columns"].index("type")
        assert [row[0] for row in listing["rows"]] == ["spec_ord"], (
            f"AC36: the recreated index must be reported; got {listing['rows']!r}")
        assert listing["rows"][0][kind_col] == "btree", (
            f"AC36: the alter must have changed the index kind; got "
            f"{listing['rows'][0]!r}")

        # The alter is what the store keeps: the kind the second invocation
        # asked for is what a server reading the folded snapshot reports, not
        # the kind the first one had.
        self.restart_server()
        listing = self.ok("SHOW INDEXES")
        kind_col = listing["columns"].index("type")
        assert [row[0] for row in listing["rows"]] == ["spec_ord"], (
            f"AC36: the altered index must survive the checkpoint; got {listing['rows']!r}")
        assert listing["rows"][0][kind_col] == "btree", (
            f"AC36: the recovered index must carry the altered kind, not the original "
            f"one; got {listing['rows'][0]!r}")

    def test_ac66_a_failed_second_invocation_leaves_the_index_absent(self):
        """Nothing in Groadmap detects, reports, or repairs the gap: the caller
        learns of it from SHOW INDEXES, which is what this asserts.
        """
        self.ok("CREATE INDEX spec_ord FOR (n:Spec) ON (n.ord)")
        assert_graph_write_shape(
            self.ok("DROP INDEX spec_ord"), "AC36: the drop half of a failed alter",
            {"indexesRemoved": 1})

        # A definition the engine refuses: composite indexes are out of scope.
        code, _stdout, stderr = self.run("CREATE INDEX spec_ord FOR (n:Spec) ON (n.ord, n.key)")
        assert code == EXIT_ENGINE, (
            f"AC36: a composite definition is refused by the engine with exit "
            f"{EXIT_ENGINE}; exit={code} stderr={stderr!r}")

        assert self.schema_names() == [], (
            "AC36: when the second invocation fails the index stays absent, and "
            "no rmp command reports the situation or repairs it")

        # And the gap is durable: restarting the server does not restore the
        # index the drop removed, which is the whole reason the gap is a hazard
        # a caller has to close for itself.
        self.restart_server()
        assert self.schema_names() == [], (
            "AC36: the gap survives the checkpoint and the reopen; nothing repairs it")


class TestGraphSchemaFailureClasses(SchemaTestBase):
    """AC37 and AC38: what is refused, by whom, and with which exit code."""

    # ---- AC38, last bullet: a statement carrying a further clause --------

    def test_a_trailing_clause_after_ddl_executes_in_part_and_reports_success(self):
        """SPEC/GRAPH.md acceptance criterion 38, last bullet, and
        section "What Groadmap Does Not Check", item 6.

        This test asserted the opposite until sprint 41: Groadmap refused a DDL
        statement carrying a further clause, with exit 6 and a message naming
        the trailing text. That refusal was WITHDRAWN, and what it protected
        against is now specified as a hazard rather than prevented.

        The exit code alone establishes nothing here either -- it is 0 in both
        readings -- so what is asserted is the split outcome: the index IS
        created, the trailing clause is NOT run, and the caller is told the
        statement succeeded.
        """
        mixed = ("CREATE INDEX spec_key FOR (n:Spec) ON (n.key) "
                 "MATCH (m:Spec) SET m.reviewed = true")
        code, stdout, stderr = self.run(mixed)
        assert code == EXIT_OK, (
            f"the statement must execute rather than be refused; exit={code} "
            f"stderr={stderr!r}")
        assert '"ok": true' in stdout, (
            f"the caller is told the whole statement succeeded; got {stdout!r}")

        assert self.schema_names() == ["spec_key"], (
            f"the schema half of the statement must have run; "
            f"SHOW INDEXES reports {self.schema_names()!r}")
        reviewed = self.ok("MATCH (m:Spec) WHERE m.reviewed IS NOT NULL RETURN count(m)")
        assert reviewed["rows"][0][0] == 0, (
            f"the MATCH ... SET half must have been discarded by the engine's schema "
            f"parser, leaving `reviewed` absent on every node; got {reviewed['rows']!r}. "
            f"This is the hazard: half the statement never ran and nothing said so")

    def test_ac67_a_property_named_after_a_clause_keyword_is_accepted(self):
        """The opposite direction, and the half a keyword scan fails.

        A check that refused both would be worse than the defect, because it
        would deny the caller an index the engine would have created.
        """
        assert_graph_write_shape(
            self.ok("CREATE INDEX spec_set FOR (n:Spec) ON (n.set)"),
            "AC38: an index on a property named after a clause keyword",
            {"indexesAdded": 1})
        assert self.schema_names() == ["spec_set"], (
            "AC38: an index on a property named after a clause keyword must be "
            "created and reported")

        # And the same for the other clause keywords a scan would look for, so
        # the acceptance is not an accident of the word `set`.
        for prop in ("match", "delete", "remove", "merge", "create"):
            assert_graph_write_shape(
                self.ok(f"CREATE INDEX spec_{prop} FOR (n:Spec) ON (n.{prop})"),
                f"AC38: an index on the property {prop!r}", {"indexesAdded": 1})
        assert sorted(self.schema_names()) == sorted(
            ["spec_set", "spec_match", "spec_delete", "spec_remove", "spec_merge",
             "spec_create"]), (
            f"AC38: every property named after a clause keyword must be "
            f"indexable; got {self.schema_names()!r}")

    def test_the_partial_execution_reaches_all_four_ddl_forms(self):
        """The hazard is a property of the engine's schema parser, so it holds
        for every DDL form the parser routes: two creates and two drops, each
        of which runs and each of which discards the clause after it."""
        self.ok("CREATE INDEX spec_key FOR (n:Spec) ON (n.key)")
        self.ok("CREATE CONSTRAINT spec_title_nn FOR (n:Spec) REQUIRE n.title IS NOT NULL")

        mixed = [
            "CREATE INDEX spec_ord FOR (n:Spec) ON (n.ord) MATCH (m:Spec) SET m.reviewed = true",
            "DROP INDEX spec_key MATCH (m:Spec) SET m.reviewed = true",
            "CREATE CONSTRAINT spec_ord_uq FOR (n:Spec) REQUIRE n.ord IS UNIQUE "
            "MATCH (m:Spec) SET m.reviewed = true",
            "DROP CONSTRAINT spec_title_nn MATCH (m:Spec) SET m.reviewed = true",
        ]
        for query in mixed:
            code, stdout, stderr = self.run(query)
            assert code == EXIT_OK, (
                f"{query!r} must execute; exit={code} stderr={stderr!r}")
            assert '"ok": true' in stdout, f"got stdout {stdout!r}"

        # The DDL half of each ran: spec_key was dropped, spec_ord created,
        # spec_title_nn dropped, spec_ord_uq created -- and the UNIQUE
        # constraint's own backing index is registered alongside spec_ord.
        assert sorted(self.schema_names()) == ["__uniq__Spec.ord", "spec_ord"], (
            f"each statement's DDL half must have run; SHOW INDEXES reports "
            f"{sorted(self.schema_names())!r}")
        assert self.schema_names("SHOW CONSTRAINTS") == ["spec_ord_uq"], (
            f"the DROP CONSTRAINT and the CREATE CONSTRAINT must both have run; "
            f"SHOW CONSTRAINTS reports {self.schema_names('SHOW CONSTRAINTS')!r}")

        # And not one of the four trailing clauses ran.
        reviewed = self.ok("MATCH (m:Spec) WHERE m.reviewed IS NOT NULL RETURN count(m)")
        assert reviewed["rows"][0][0] == 0, (
            "every trailing clause must have been discarded; one of the four ran")

    # ---- AC37: the failure classes and their exit codes -----------------

    def test_ac68_duplicate_create_and_drop_of_absent_are_engine_failures(self):
        """The two that look like input errors and are not.

        Neither Groadmap nor its client can know whether an object exists
        without asking the server, so the check belongs where the knowledge is:
        both exit 1, not 6.
        """
        self.ok("CREATE INDEX spec_key FOR (n:Spec) ON (n.key)")

        code, _stdout, stderr = self.run("CREATE INDEX spec_key FOR (n:Spec) ON (n.key)")
        assert code == EXIT_ENGINE, (
            f"AC37: a duplicate CREATE INDEX exits {EXIT_ENGINE}, not "
            f"{EXIT_VALIDATION}; exit={code} stderr={stderr!r}")
        assert "graph engine error" in stderr, (
            f"AC37: it is an engine failure, so it carries the graph-engine class "
            f"rather than a validation error of Groadmap's. The class names where "
            f"the failure happened and therefore what to act on -- the statement, "
            f"not the store and not the server itself; got {stderr!r}")
        assert "no graph server is listening" not in stderr, (
            f"AC37: the statement reached a server and that server's engine refused it; "
            f"a server-reachability failure would be a different verdict at the same "
            f"exit code; got {stderr!r}")

        # The index already exists, so IF NOT EXISTS registers nothing and the
        # statement carries no `counters` key at all -- which is what
        # distinguishes it from the create that did register one.
        assert_graph_write_shape(
            self.ok("CREATE INDEX IF NOT EXISTS spec_key FOR (n:Spec) ON (n.key)"),
            "AC37: CREATE INDEX IF NOT EXISTS over an index that already exists",
            {})

        code, _stdout, stderr = self.run("DROP INDEX no_such_index")
        assert code == EXIT_ENGINE, (
            f"AC37: DROP INDEX of an absent object exits {EXIT_ENGINE}, not "
            f"{EXIT_VALIDATION}; exit={code} stderr={stderr!r}")
        # An IF EXISTS miss is absorbed, and it changed nothing, so it carries no
        # `counters` key at all (AC37, AC62).
        assert_graph_write_shape(
            self.ok("DROP INDEX no_such_index IF EXISTS"),
            "AC37: DROP INDEX IF EXISTS over an absent object", {})

        # AC62: the SAME statement, run twice. The first run removes an index
        # that exists and says so; the second finds it absent, removes nothing
        # and publishes no counters -- the difference a caller reads.
        assert_graph_write_shape(
            self.ok("CREATE INDEX spec_title FOR (n:Spec) ON (n.title)"),
            "AC62: the index the two runs below drop", {"indexesAdded": 1})
        drop_title = "DROP INDEX spec_title IF EXISTS"
        assert_graph_write_shape(
            self.ok(drop_title),
            "AC62: the first run of DROP INDEX IF EXISTS, over an index that exists",
            {"indexesRemoved": 1})
        assert_graph_write_shape(
            self.ok(drop_title),
            "AC62: the second run of the SAME DROP INDEX IF EXISTS, the index now absent",
            {})

        # The store is unchanged by the two failures and the two no-ops, and the
        # drops removed only the index created for them.
        assert self.schema_names() == ["spec_key"], (
            f"AC37: got {self.schema_names()!r}")

    def test_ac68_unsupported_definitions_are_engine_failures(self):
        """Definitions the engine does not support: a composite index, a
        constraint over a relationship, a bit-sliced index over a relationship
        property, a lookup index over nodes, a composite constraint, and a
        constraint of a kind the engine does not implement (`IS KEY`).

        Each fails in the engine with exit code 1, registers nothing, and carries
        the engine's own diagnostic for the refusal rather than the generic text
        naming only a session (AC37). The diagnostic is asserted to name what the
        statement named -- the object, or for the unnamed lookup index the
        statement form -- and to be nothing more specific: its wording is the
        engine's.

        An index over a relationship property is NOT among them: the pinned
        engine accepts it, and AC37 requires it to succeed, exit 0 and be
        reported by SHOW INDEXES.
        """
        for query, name in (
            ("CREATE INDEX spec_ck FOR (n:Spec) ON (n.key, n.title)", "spec_ck"),
            ("CREATE CONSTRAINT dep_weight_uq FOR ()-[r:DEPENDS_ON]-() REQUIRE r.weight IS UNIQUE",
             "dep_weight_uq"),
            ("CREATE INDEX dep_weight_bsi FOR ()-[r:DEPENDS_ON]-() ON (r.weight) "
             "OPTIONS {indexType: 'bsi'}", "dep_weight_bsi"),
            ("CREATE LOOKUP INDEX FOR (n) ON EACH labels(n)", "LOOKUP"),
            ("CREATE CONSTRAINT spec_nk FOR (n:Spec) REQUIRE (n.key, n.title) IS UNIQUE", "spec_nk"),
            ("CREATE CONSTRAINT spec_node_key FOR (n:Spec) REQUIRE n.key IS KEY", "spec_node_key"),
        ):
            self.refused_with_diagnostic(query, name)
        assert self.schema_names() == [] and self.schema_names("SHOW CONSTRAINTS") == [], (
            "AC37: a refused definition registers nothing")

        result = self.ok("CREATE INDEX dep_weight FOR ()-[r:DEPENDS_ON]-() ON (r.weight)")
        assert_graph_write_shape(
            result, "AC37: an index over a relationship property succeeds", {"indexesAdded": 1})
        assert self.schema_names() == ["dep_weight"], (
            f"AC37: SHOW INDEXES must report the relationship-property index; got "
            f"{self.schema_names()!r}")

    def test_ac68_a_constraint_the_data_does_not_satisfy_registers_nothing(self):
        """The engine validates the graph's current data before registering a
        constraint. Groadmap's obligation is to surface that diagnostic intact,
        so the caller learns WHICH rule failed and on WHICH property -- for a
        uniqueness rule, a presence rule and a property-type rule alike
        (SPEC/GRAPH.md "Schema Failure Classes", rule 3; AC37).
        """
        self.ok("CREATE (:Spec {key:'user-authentication', ord:9})")

        self.refused_with_diagnostic(
            "CREATE CONSTRAINT spec_key_uq FOR (n:Spec) REQUIRE n.key IS UNIQUE",
            "UNIQUE", "key")
        assert self.schema_names("SHOW CONSTRAINTS") == [], (
            "AC37: nothing is registered when the uniqueness validation fails")

        # Presence rules fail the same way, on a property some node lacks.
        self.refused_with_diagnostic(
            "CREATE CONSTRAINT spec_status_nn FOR (n:Spec) REQUIRE n.status IS NOT NULL",
            "NOT NULL", "status")
        assert self.schema_names("SHOW CONSTRAINTS") == [], (
            "AC37: nothing is registered when the presence validation fails")

        # And property-type rules, on a property some node already holds with a
        # value of another type: every Spec's key is a string.
        self.refused_with_diagnostic(
            "CREATE CONSTRAINT spec_key_int FOR (n:Spec) REQUIRE n.key IS :: INTEGER",
            "INTEGER", "key")
        assert self.schema_names("SHOW CONSTRAINTS") == [], (
            "AC37: nothing is registered when the property-type validation fails")

    def test_the_retired_subcommand_names_are_the_other_exit_code(self):
        """What used to distinguish the engine's 1 from a Groadmap refusal's 6.

        This test drove five operation-class mismatches, one per subcommand, and
        required each to exit 6 with a validation-error message. There is no
        operation class and there are no five subcommands: `create`, `query`,
        `update`, `delete` and `search` were retired first, and `execute`, which
        replaced them, is retired in its turn -- the graph is reached only
        through `serve` and `client`. The exit code a caller now meets for
        naming any of the six is 127, the dispatch failure, and it is worth
        asserting beside the engine's 1 for the same reason the old pair was: a
        reader who sees only one of them learns nothing.
        """
        for name in ("execute", "create", "query", "update", "delete", "search"):
            code, stdout, stderr = self.test.run_cli(
                ["graph", name, "-r", self.roadmap, "--query",
                 "CREATE INDEX spec_key FOR (n:Spec) ON (n.key)"])
            assert code == 127, (
                f"`rmp graph {name}` exits 127 as an unresolved subcommand; "
                f"exit={code} stderr={stderr!r}")
            assert f"unknown graph subcommand: {name}" in stderr, (
                f"`rmp graph {name}` must name the subcommand it could not resolve; "
                f"got {stderr!r}")
            assert "validation error" not in stderr, (
                f"a dispatch failure is not a validation failure; got {stderr!r}")
            assert stdout.strip() == "", f"got stdout {stdout!r}"

        assert self.schema_names() == [] and self.node_count() == 3, (
            "an unresolved subcommand never reaches a server, so nothing changed")

    # ---- AC37: DDL the engine will not route to its schema parser -------

    def test_ac69_badly_spaced_ddl_is_refused_by_the_engine(self):
        """SPEC/GRAPH.md section "What Groadmap Does Not Check", item 7.

        The engine routes a statement to its schema parser by testing it against
        literal prefixes carrying exactly one space. A statement that misses
        those prefixes by its spacing goes to the general Cypher grammar, which
        has no such production and rejects it with a diagnostic that names the
        keyword rather than the spacing.

        Groadmap used to admit these statements through a deliberately wide DDL
        matcher and let the engine refuse them, which produced the same outcome
        by a different route. It now inspects nothing at all, so the outcome is
        the engine's alone. The cost is a misleading diagnostic and exit 1 --
        not a schema change that slipped through, which is what the assertions
        after the exit code establish.
        """
        before_nodes, before_edges = self.node_count(), self.edge_count()

        spellings = [
            "CREATE   INDEX spec_key FOR (n:Spec) ON (n.key)",
            "CREATE\tINDEX spec_key FOR (n:Spec) ON (n.key)",
            "CREATE\nINDEX spec_key FOR (n:Spec) ON (n.key)",
            "CREATE /* which one? */ INDEX spec_key FOR (n:Spec) ON (n.key)",
            "DROP   INDEX spec_key",
            "DROP\tINDEX spec_key",
            "CREATE   CONSTRAINT spec_key_uq FOR (n:Spec) REQUIRE n.key IS UNIQUE",
            "DROP  CONSTRAINT spec_key_uq",
        ]
        for query in spellings:
            code, stdout, stderr = self.run(query)
            assert code == EXIT_ENGINE, (
                f"AC37: {query!r} must fail with exit {EXIT_ENGINE}, not "
                f"{EXIT_VALIDATION}: Groadmap inspects nothing and the engine "
                f"refuses it; exit={code} stderr={stderr!r}")
            assert "validation error" not in stderr, (
                f"AC37: the refusal must be the engine's, not a validation "
                f"message of Groadmap's; got {stderr!r}")
            assert stdout.strip() == "", (
                f"AC37: {query!r} must produce no stdout; got {stdout!r}")

        assert self.schema_names() == [] and self.schema_names("SHOW CONSTRAINTS") == [], (
            "AC37: none of those statements may have registered a schema object")
        assert (self.node_count(), self.edge_count()) == (before_nodes, before_edges), (
            "AC37: the graph's node and relationship counts must be what they were")


class TestGraphSchemaOnEverySurface(SchemaTestBase):
    """AC34: every surface that can report the schema reports the same schema.

    The exit code establishes nothing here. An engine constructed WITHOUT the
    recovered schema answers the identical query with zero rows and exits 0, so
    success is exactly what the defect returns -- the rows are compared instead.

    Two surfaces remain: `rmp graph client` and the web graph data endpoint.
    Both reach the graph through the SAME running server -- `rmp web` publishes
    no --socket flag, resolves the roadmap's derived socket, and fails rather
    than opening a store (SPEC/WEB.md; SPEC/ARCHITECTURE.md § internal/graphclient
    and reaching a graph server) -- so any disagreement between them is a
    disagreement about the response shape and about nothing else.
    """

    def setup_method(self):
        super().setup_method()
        self._procs = []
        self.ok("CREATE INDEX spec_key FOR (n:Spec) ON (n.key)")
        self.ok("CREATE CONSTRAINT spec_title_nn FOR (n:Spec) REQUIRE n.title IS NOT NULL")

    def teardown_method(self):
        for proc in self._procs:
            try:
                proc.terminate()
                proc.wait(timeout=5)
            except Exception:  # noqa: BLE001
                proc.kill()
        super().teardown_method()

    # ---- helpers -----------------------------------------------------

    def _start_web(self):
        """Launch `rmp web` against this test's HOME and return its port."""
        out = tempfile.TemporaryFile(mode="w+")
        err = tempfile.TemporaryFile(mode="w+")
        env = os.environ.copy()
        env["HOME"] = str(self.test.home_dir)
        proc = subprocess.Popen(
            [self.test.cli_path, "web", "--no-open", "--host", "127.0.0.1", "--port", "0"],
            stdout=out, stderr=err, text=True, env=env)
        self._procs.append(proc)

        deadline = time.time() + 15.0
        while time.time() < deadline:
            out.seek(0)
            body = out.read()
            if "\"url\"" in body:
                try:
                    url = json.loads(body)["url"]
                except json.JSONDecodeError:
                    time.sleep(0.05)
                    continue
                return int(url.rsplit(":", 1)[1])
            if proc.poll() is not None:
                err.seek(0)
                raise AssertionError(f"rmp web exited early: {err.read()!r}")
            time.sleep(0.05)
        raise AssertionError("rmp web did not print a startup URL within 15s")

    def _graph_data(self, port, query):
        path = (f"/roadmaps/{self.roadmap}/graph/data?"
                + urllib.parse.urlencode({"q": query}))
        conn = http.client.HTTPConnection("127.0.0.1", port, timeout=10)
        try:
            conn.request("GET", path)
            resp = conn.getresponse()
            return resp.status, resp.read().decode("utf-8", "replace")
        finally:
            conn.close()

    # ---- the comparison ----------------------------------------------

    def test_the_cli_reports_the_schema_the_store_holds_across_the_process_boundary(self):
        """SPEC/GRAPH.md section "Recovered Schema on Every Surface".

        This compared THREE CLI surfaces -- `graph update`, `graph query` and
        `graph search` -- against each other. There is one CLI surface now, so
        the comparison that replaces it is across the SERVER boundary: the
        listing taken from the server that registered the definitions is
        compared against the listing taken from a server started afterwards over
        the folded snapshot, which reconstructed them from disk and saw neither
        CREATE statement.

        The exit code establishes nothing here either. An engine constructed
        WITHOUT the recovered schema answers the identical statement with zero
        rows and exits 0, so success is exactly what the defect returns; the
        ROWS are compared, and a declared name is what they must carry.
        """
        registered = {}
        for statement in ("SHOW INDEXES", "SHOW CONSTRAINTS"):
            registered[statement] = self.ok(statement)

        self.restart_server()

        for statement, declared in (("SHOW INDEXES", "spec_key"),
                                    ("SHOW CONSTRAINTS", "spec_title_nn")):
            recovered = self.ok(statement)
            again = self.ok(statement)

            names = [row[0] for row in recovered["rows"]]
            assert names == [declared], (
                f"`graph client --query {statement!r}` reported {names!r} through a server "
                f"that recovered the schema from disk, which is not the single declared "
                f"name [{declared!r}]. Zero rows and exit 0 is exactly what a surface "
                f"constructed without the recovered schema returns, so an empty listing "
                f"would make this comparison vacuous")
            assert (recovered["columns"], recovered["rows"]) == (
                registered[statement]["columns"], registered[statement]["rows"]), (
                f"the server that registered {statement!r} and the server that recovered it "
                f"disagree: {registered[statement]!r} then {recovered!r}")
            assert (recovered["columns"], recovered["rows"]) == (
                again["columns"], again["rows"]), (
                f"two separate invocations against the same server disagree about "
                f"{statement!r}: {recovered!r} then {again!r}")

    def test_the_name_reported_is_the_one_the_caller_declared(self):
        """Not a name synthesised by the engine: an object created under a
        declared name must be reported under it, which is what makes the
        comparison above a statement about the recovered DEFINITIONS rather
        than about a listing rebuilt from the data.
        """
        assert self.schema_names("SHOW INDEXES") == ["spec_key"], (
            "`graph client` must report the declared index name")
        assert self.schema_names("SHOW CONSTRAINTS") == ["spec_title_nn"], (
            "`graph client` must report the declared constraint name")

    def test_ac64_the_web_endpoint_answers_an_empty_graph_and_the_cli_the_rows(self):
        """The second surface, and why it is asserted differently.

        The graph data endpoint's response shape is {"nodes", "edges"} and
        carries no tabular rows (SPEC/DATA_FORMATS.md "Graph View Data"), so it
        has nowhere to put a schema listing. It EXECUTES the statement like any
        other -- through the same server `graph client` reaches, which is why
        the fixture's server must still be running for this case -- and answers
        HTTP 200 with {"nodes": [], "edges": []}, because the rows the statement
        returns carry no node and no edge (SPEC/WEB.md AC156 and AC157,
        canonical for the endpoint's half of AC34).

        The empty answer is only defensible ALONGSIDE the CLI read, and the two
        are asserted together for that reason: the endpoint's answer is empty
        because of its response shape, not because the store's schema is empty,
        and the CLI assertions here and above are what establish the difference.
        Asserting that the endpoint reports the index row MUST fail this test.

        This test has asserted the opposite twice before. The endpoint answered
        HTTP 200 with an empty graph and nothing beside it (the defect of rmp
        task #344, an empty graph reporting success with no way to tell it from
        a query that matched nothing); then it refused the class outright with
        kind schema_introspection; and the guard rail is now withdrawn (rmp task
        #364), so the empty graph is back -- this time as the specified answer,
        with the CLI read named as where the listing is obtained.
        """
        assert self.server.is_alive(), (
            "the endpoint reaches the graph through the roadmap's running server, so "
            "this case is only meaningful while the fixture's server is up")
        port = self._start_web()

        for statement in ("SHOW INDEXES", "SHOW INDEX",
                          "SHOW CONSTRAINTS", "SHOW CONSTRAINT",
                          "SHOW INDEXES YIELD name RETURN name"):
            status, body = self._graph_data(port, statement)
            assert status == 200, (
                f"AC34/AC157: the endpoint executes {statement!r} and answers "
                f"200; got {status} {body!r}")
            assert json.loads(body) == {"nodes": [], "edges": []}, (
                f"AC34/AC157: {statement!r} returns tabular rows the response "
                f"shape cannot carry, so the answer is the empty graph; "
                f"got {body!r}")

        # The same class at a spacing the ENGINE does not route to its schema
        # parser. The endpoint holds no opinion about the spacing and hands the
        # statement to the engine, which fails it: HTTP 400, kind execution, the
        # engine's own diagnostic (SPEC/WEB.md AC151).
        status, body = self._graph_data(port, "SHOW  INDEXES")
        assert status == 400, (
            f"AC151: a badly spaced SHOW is not routed to the engine's schema "
            f"parser and fails there; got {status} {body!r}")
        err = json.loads(body)
        assert err.get("kind") == "execution", (
            f"AC151: the failure is the engine's, so the kind is execution; "
            f"got {err!r}")
        assert set(err) == {"error", "kind"}, (
            f"AC151: the failure body carries neither nodes nor edges; got {err!r}")
        assert "cypher:" in err["error"], (
            f"AC151: the message must be the engine's own diagnostic; got "
            f"{err['error']!r}")

        # The other half of AC157, without which the empty answers above are
        # consistent with a store that simply has no schema: the CLI answers the
        # identical statement with the rows.
        assert self.schema_names("SHOW INDEXES") == ["spec_key"], (
            "AC157: `rmp graph client` must report the declared index, which "
            "is what makes the endpoint's empty answer a property of its "
            "response shape rather than of the store")

        # The control: the same endpoint, the same server, an ordinary read. It
        # returns the seeded graph, which is what makes the empty answers above
        # a fact about a CLASS of statement rather than about an endpoint that
        # answers everything empty or a store that is empty.
        status, body = self._graph_data(port, "MATCH (n:Spec) RETURN n")
        assert status == 200, f"AC34: got {status} {body!r}"
        nodes = json.loads(body)["nodes"]
        assert len(nodes) == 3, (
            f"AC34: the endpoint reads the same graph the schema was declared "
            f"on, which holds three Spec nodes; got {len(nodes)}")

        # And the schema is still there afterwards: nothing the endpoint sent
        # wrote anything, so nothing was lost.
        assert self.schema_names("SHOW INDEXES") == ["spec_key"], (
            "AC157: a statement that writes nothing changes nothing")
        assert self.schema_names("SHOW CONSTRAINTS") == ["spec_title_nn"], (
            "AC157: the declared constraint survives too")


def _run_all():
    """Discover and run every Test* class defined in this module.

    Enumerating the module's own namespace rather than naming the classes in a
    fixed list means a class added later cannot silently fail to run.
    """
    passed = failed = 0
    failures = []
    classes = [
        obj for _name, obj in sorted(inspect.getmembers(sys.modules[__name__], inspect.isclass))
        if obj.__module__ == __name__ and _name.startswith("Test")
    ]
    print(f"Discovered {len(classes)} test classes: "
          f"{', '.join(cls.__name__ for cls in classes)}")
    for cls in classes:
        for m in sorted(name for name in dir(cls) if name.startswith("test_")):
            label = f"{cls.__name__}.{m}"
            instance = cls()
            instance.setup_method()
            try:
                getattr(instance, m)()
                passed += 1
                print(f"PASS {label}")
            except AssertionError as exc:
                failed += 1
                failures.append((label, exc))
                print(f"FAIL {label}")
            except Exception as exc:  # noqa: BLE001
                failed += 1
                failures.append((label, exc))
                print(f"FAIL {label} (error)")
            finally:
                instance.teardown_method()
    print("\n" + "=" * 60)
    print(f"Graph schema-management tests: {passed} passed, {failed} failed")
    print("=" * 60)
    for label, exc in failures:
        print(f"\nFAIL {label}\n  {exc}")
    return failed == 0


if __name__ == "__main__":
    ok = _run_all()
    sys.exit(0 if ok else 1)
