#!/usr/bin/env python3
"""
Test 42: Security audit battery (red-team reproduction suite).

This module is the reproducible counterpart of the exhaustive security audit
that produced findings #64-#87 in the `groadmap` roadmap. It drives the
compiled binary at ./bin/rmp end-to-end against an isolated HOME and an
ephemeral-port `rmp web` listener, exercising the module the way a hostile
local user (or a malicious roadmap-data author whose tasks are later rendered
by `rmp web`) would.

The suite is split into two clearly separated classes of test:

  * DEFENSE tests (`test_defense_*`)
        Assert that a protection that the audit confirmed is WORKING keeps
        working. These MUST stay green. A failure here is a real regression
        (a defense was removed) and the runner exits non-zero. They guard the
        SQL-injection, path-traversal, ORDER-BY-whitelist, length-limit,
        range-validation, permission-enforcement and html/template auto-escape
        protections so they cannot silently disappear.

  * FINDING probes (`test_finding_*`)
        Each probe asserts the SECURE, post-fix behaviour for one registered
        finding. While the finding is open the probe reproduces the insecure
        behaviour and fails; once the fix lands the probe flips green and
        becomes the finding's permanent regression test (CLAUDE.md
        "Regression Prevention"). Open probes are reported by the runner as
        "OPEN FINDING #NN" and do NOT, by themselves, fail the build — they
        are a live posture dashboard, not a gate.

No test uses skip. Probes that cannot be reproduced deterministically from
outside the process (pure code-level race windows) are intentionally NOT
faked as green; they remain tracked by their rmp task only and are noted in
FINDINGS_INDEX below.

Run standalone:

    python3 tests/test_42_security_audit.py
"""

import http.client
import json
import os
import re
import shutil
import signal
import socket
import stat
import subprocess
import sys
import tempfile
import time
from pathlib import Path

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))

from tests.base_test import GroadmapTestBase  # noqa: E402


# Registered findings this battery reproduces. Severity mirrors the rmp task.
FINDINGS_INDEX = {
    "#64": ("CWE-400", "DB", "audit --limit 0/-1 bypasses the result cap"),
    "#69": ("CWE-400", "WEB", "missing WriteTimeout/IdleTimeout (slowloris)"),
    "#70": ("CWE-548", "WEB", "directory listing on /static/"),
    "#71": ("CWE-16", "WEB", "missing CSP/X-Content-Type-Options/X-Frame-Options"),
    "#72": ("CWE-59", "FS", "symlinked roadmap dir redirects project.db write"),
    "#73": ("CWE-116", "WEB", "graph/data JSON not HTML-escaped"),
    "#75": ("CWE-59", "FS", "os.Chmod follows a ~/.roadmaps symlink"),
    "#76": ("CWE-668", "WEB", "default bind 0.0.0.0, no auth"),
    "#78": ("CWE-276", "FS", "WAL/SHM sidecars inherit umask perms"),
    # The control this finding named was WITHDRAWN by owner decision, not
    # fixed: `rmp graph` no longer classifies a statement at all, so there is
    # no read path for DDL to bypass. The probe below now pins the deliberate
    # posture rather than reproducing a defect (sprint 41).
    "#79": ("CWE-863", "GRAPH", "read-only DDL guard-rail withdrawn by decision"),
    "#82": ("CWE-116", "INPUT", "ANSI escape sequences stored verbatim"),
    "#83": ("CWE-176", "INPUT", "bidi override chars stored (Trojan Source)"),
    "#84": ("CWE-20", "INPUT", "audit history entity id lacks bounds check"),
    "#85": ("CWE-20", "INPUT", "sprint --max-tasks / audit --limit unbounded"),
    "#86": ("CWE-20", "INPUT", "specialist comma delimiter injection (field removed; vector eliminated)"),
    "#87": ("CWE-20", "INPUT", "sprint move-to accepts huge position"),
}


class TestSecurityAudit:
    """Reproducible security battery for the Groadmap CLI and web server."""

    # ------------------------------------------------------------------ setup
    def setup_method(self):
        self.test = GroadmapTestBase()
        self.test.setup()
        self.cli = self.test.cli_path
        self.home = str(self.test.home_dir)
        self._procs = []
        self._extra = []

    def teardown_method(self):
        for proc in self._procs:
            self._kill(proc)
        for path in self._extra:
            shutil.rmtree(path, ignore_errors=True)
        self.test.teardown()

    # --------------------------------------------------------------- helpers
    def _env(self, home=None, umask=None):
        env = os.environ.copy()
        env["HOME"] = home or self.home
        if umask is not None:
            env["_SEC_UMASK"] = str(umask)
        return env

    def _run(self, args, home=None, check=False, umask=None):
        """Run a short-lived rmp command -> (code, stdout, stderr).

        When umask is given the child is started through `sh -c 'umask N; exec ...'`
        so file-creation permissions are deterministic regardless of the
        tester's umask.
        """
        env = self._env(home)
        if umask is not None:
            quoted = " ".join(_shquote(a) for a in [self.cli] + args)
            cmd = ["sh", "-c", f"umask {umask:04o}; exec {quoted}"]
        else:
            cmd = [self.cli] + args
        res = subprocess.run(cmd, capture_output=True, text=True, env=env)
        if check and res.returncode != 0:
            raise AssertionError(
                f"command failed: rmp {' '.join(args)}\n"
                f"exit={res.returncode}\nstdout={res.stdout}\nstderr={res.stderr}"
            )
        return res.returncode, res.stdout, res.stderr

    def _json(self, args, home=None):
        code, out, err = self._run(args, home=home, check=True)
        out = out.strip()
        if not out:
            return []
        data = json.loads(out)
        return [] if data is None else data

    def _roadmaps_dir(self, home=None):
        return Path(home or self.home) / ".roadmaps"

    def _fresh_home(self):
        home = tempfile.mkdtemp(prefix="sec_home_")
        self._extra.append(home)
        return home

    # ---- web lifecycle (mirrors test_35) -------------------------------
    def _start_web(self, extra_args=None, home=None):
        extra_args = list(extra_args or [])
        loopback = not any(a == "--host" or a.startswith("--host=") for a in extra_args)
        if loopback:
            extra_args = ["--host", "127.0.0.1"] + extra_args
        args = [self.cli, "web", "--no-open"] + extra_args
        out = tempfile.TemporaryFile(mode="w+")
        err = tempfile.TemporaryFile(mode="w+")
        proc = subprocess.Popen(args, stdout=out, stderr=err, text=True,
                                env=self._env(home))
        proc.out_file, proc.err_file = out, err
        self._procs.append(proc)
        url = self._read_url(proc)
        assert url, f"server printed no URL; exit={proc.poll()}"
        host = url.split("//", 1)[1].rsplit(":", 1)[0]
        port = int(url.rsplit(":", 1)[1])
        self._wait_accepting(port, "127.0.0.1" if loopback else host)
        return proc, host, port

    @staticmethod
    def _read_url(proc, timeout=10.0):
        deadline = time.time() + timeout
        while time.time() < deadline:
            proc.out_file.seek(0)
            content = proc.out_file.read()
            if content:
                try:
                    obj = json.loads(content)
                    if isinstance(obj, dict) and "url" in obj:
                        return obj["url"]
                except json.JSONDecodeError:
                    pass
            if proc.poll() is not None:
                return None
            time.sleep(0.05)
        return None

    @staticmethod
    def _wait_accepting(port, host="127.0.0.1", timeout=5.0):
        deadline = time.time() + timeout
        while time.time() < deadline:
            try:
                with socket.create_connection((host, port), timeout=0.5):
                    return
            except OSError:
                time.sleep(0.05)
        raise AssertionError(f"server {host}:{port} never accepted connections")

    @staticmethod
    def _http_get(port, path, host="127.0.0.1"):
        conn = http.client.HTTPConnection(host, port, timeout=5)
        try:
            conn.request("GET", path)
            resp = conn.getresponse()
            body = resp.read().decode("utf-8", "replace")
            headers = {k.lower(): v for k, v in resp.getheaders()}
            return resp.status, headers, body
        finally:
            conn.close()

    def _kill(self, proc):
        if proc.poll() is None:
            try:
                proc.send_signal(signal.SIGTERM)
                proc.wait(timeout=8)
            except Exception:  # noqa: BLE001
                try:
                    proc.send_signal(signal.SIGKILL)
                    proc.wait(timeout=5)
                except Exception:  # noqa: BLE001
                    pass
        for attr in ("out_file", "err_file"):
            f = getattr(proc, attr, None)
            if f is not None:
                try:
                    f.close()
                except Exception:  # noqa: BLE001
                    pass

    # =====================================================================
    # DEFENSE tests -- protections the audit confirmed; MUST stay green.
    # =====================================================================

    def test_defense_sql_injection_in_title_is_literal(self):
        """A classic SQLi payload in a task title is stored verbatim and never
        executed: the tasks table survives and the value round-trips intact."""
        rm = self.test.create_roadmap()
        payload = "Robert'); DROP TABLE tasks;-- and 1=1 UNION SELECT *"
        tid = self.test.create_task(rm, payload, "fr", "tr", "ac")
        # The table must still exist and serve reads.
        tasks = self._json(["task", "list", "-r", rm])
        assert len(tasks) == 1, "tasks table appears damaged by SQLi payload"
        got = self._json(["task", "get", "-r", rm, str(tid)])
        got = got[0] if isinstance(got, list) else got
        assert got["title"] == payload, "payload was not stored as a literal"

    def test_defense_order_by_injection_blocked(self):
        """--sort is whitelisted: an ORDER BY injection is rejected (exit 6),
        never interpolated into SQL."""
        rm = self.test.create_roadmap()
        self.test.create_task(rm, "real task", "fr", "tr", "ac")
        for inj in ["priority; DROP TABLE tasks; --",
                    "created_at, (SELECT password FROM users)",
                    "1) UNION SELECT 1--"]:
            code, _, _ = self._run(["task", "list", "-r", rm, "--sort", inj])
            assert code == 6, f"sort injection {inj!r} not rejected (exit {code})"
        # Table intact.
        assert len(self._json(["task", "list", "-r", rm])) == 1

    def test_defense_roadmap_name_path_traversal_blocked(self):
        """Roadmap names that try to escape ~/.roadmaps/ are rejected by the
        allowlist regex before any filesystem access."""
        for name in ["../escape", "../../etc/cron.d/x", "/tmp/evil",
                     "dir/sub", "..", ".hidden", "name with space",
                     "UPPER", "-leadinghyphen"]:
            code, _, _ = self._run(["roadmap", "create", name])
            assert code != 0, f"malicious roadmap name {name!r} accepted (exit {code})"
        # Nothing escaped into /tmp.
        assert not Path("/tmp/evil/project.db").exists()

    def test_defense_field_length_limits_enforced(self):
        """Documented max lengths are enforced before the DB write (exit 6),
        preventing unbounded-storage abuse."""
        rm = self.test.create_roadmap()
        # 256-char title (limit 255).
        code, _, _ = self._run(["task", "create", "-r", rm, "-t", "A" * 256,
                                "-fr", "x", "-tr", "x", "-ac", "x"])
        assert code == 6, "oversize title not rejected"
        # 16385-char functional requirement (limit 16384).
        code, _, _ = self._run(["task", "create", "-r", rm, "-t", "ok",
                                "-fr", "B" * 16385, "-tr", "x", "-ac", "x"])
        assert code == 6, "oversize functional-requirements not rejected"

    def test_defense_priority_severity_range_enforced(self):
        """Priority/severity outside 0-9 are rejected on write (exit 6),
        including integer-overflow attempts."""
        rm = self.test.create_roadmap()
        for flag in ["--priority", "--severity"]:
            for val in ["10", "-1", "2147483648", "9999999999999"]:
                code, _, _ = self._run(["task", "create", "-r", rm, "-t", "ok",
                                        "-fr", "x", "-tr", "x", "-ac", "x",
                                        f"{flag}={val}"])
                assert code == 6, f"{flag}={val} accepted (exit {code})"

    def test_defense_filesystem_permissions(self):
        """~/.roadmaps and each roadmap home are 0700; project.db is 0600,
        even under a permissive umask."""
        home = self._fresh_home()
        self._run(["roadmap", "create", "permcheck"], home=home, check=True, umask=0)
        base = self._roadmaps_dir(home)
        assert _mode(base) == 0o700, f"~/.roadmaps is {oct(_mode(base))}"
        rdir = base / "permcheck"
        assert _mode(rdir) == 0o700, f"roadmap home is {oct(_mode(rdir))}"
        db = rdir / "project.db"
        assert _mode(db) == 0o600, f"project.db is {oct(_mode(db))}"

    def test_defense_roadmap_creation_survives_a_narrowing_umask(self):
        """A umask that clears the owner-write bit must not leave a roadmap
        half-created. The O_EXCL pre-create asks for 0600 and the umask narrows
        it (0600 &~ 0277 = 0400), so the mode has to be repaired BEFORE the
        connection is established: a file the owner cannot write cannot be
        switched to WAL.

        Ordering regression. With the repair sitting after the connection was
        configured, `rmp roadmap create` under umask 0277 failed with
        "configuring database: enabling WAL mode: attempt to write a readonly
        database (8)" (exit 1) and left a 0400 stub project.db behind. The
        SPEC's order -- settle the file's mode, then open the connection --
        is what makes this work.
        """
        home = self._fresh_home()
        rm = "narrowumask"
        code, _, err = self._run(["roadmap", "create", rm], home=home, umask=0o277)
        assert code == 0, (
            f"roadmap creation failed under umask 0277: exit={code} stderr={err!r}")
        db = self._roadmaps_dir(home) / rm / "project.db"
        assert _mode(db) == 0o600, (
            f"project.db is {oct(_mode(db))} under umask 0277; the umask-narrowed "
            "pre-create must be repaired to 0600")

        # The roadmap is genuinely usable, not a stub that merely exists.
        code, _, err = self._run(["task", "create", "-r", rm,
                                  "-t", "created under a narrowing umask",
                                  "-fr", "why", "-tr", "how", "-ac", "verify"],
                                 home=home, umask=0o277)
        assert code == 0, f"the created roadmap is not usable: exit={code} stderr={err!r}"
        assert _mode(db) == 0o600, f"project.db is {oct(_mode(db))} after a write"

    def test_defense_project_db_rehardened_on_every_open(self):
        """#178 CWE-276: the 0600 restriction on project.db is an OPEN-time
        guarantee, not a creation-time one. A database that arrives at 0666 --
        restored from an archive that carried no modes, copied off a filesystem
        that does not record them, rsync'd without -p, or written by an older
        binary under a permissive umask -- must be brought back to 0600 by ANY
        command that opens it, a read exactly as much as a write, mirroring what
        ~/.roadmaps and ~/.roadmaps/<name> already do on every open. Comment
        bodies, the durable record of findings and decisions, live in that file.

        Pins SPEC/ARCHITECTURE.md section Open-Time Permission Enforcement,
        F.1 (a 0666 database is left at 0600 by any command that opens it) and
        F.4 (both directories are 0700 after any successful open).
        """
        home = self._fresh_home()
        rm = "commentledger"
        self._run(["roadmap", "create", rm], home=home, check=True)
        _, out, _ = self._run(["task", "create", "-r", rm,
                               "-t", "Re-verify project.db permissions on open",
                               "-fr", "The 0600 guarantee must survive a restore",
                               "-tr", "Harden and verify before the connection",
                               "-ac", "The mode is 0600 after any open"],
                              home=home, check=True)
        tid = json.loads(out)["id"]
        base = self._roadmaps_dir(home)
        rdir = base / rm
        db = rdir / "project.db"
        assert _mode(db) == 0o600, "precondition: a freshly created project.db is 0600"

        # --- a READ command must re-harden the file -----------------------
        os.chmod(db, 0o666)
        os.chmod(rdir, 0o777)
        os.chmod(base, 0o777)
        code, out, err = self._run(["task", "comment-list", "-r", rm, str(tid)],
                                   home=home)
        assert code == 0, f"read command failed: exit={code} stderr={err!r}"
        assert json.loads(out) == [], "the read must still return the (empty) comment list"
        assert _mode(db) == 0o600, (
            f"OPEN #178: project.db left at {oct(_mode(db))} after `task comment-list`; "
            "0600 must be re-applied and re-verified on every open, not only at creation")
        assert _mode(base) == 0o700, f"~/.roadmaps is {oct(_mode(base))} after a read"
        assert _mode(rdir) == 0o700, f"roadmap home is {oct(_mode(rdir))} after a read"

        # --- a WRITE command must re-harden the file ----------------------
        os.chmod(db, 0o666)
        os.chmod(rdir, 0o777)
        os.chmod(base, 0o777)
        body = "Measured: chmod 666 project.db then comment-add/comment-list both exit 0."
        code, _, err = self._run(["task", "comment-add", "-r", rm, str(tid),
                                  "-y", "FINDING", "-b", body], home=home)
        assert code == 0, f"write command failed: exit={code} stderr={err!r}"
        assert _mode(db) == 0o600, (
            f"OPEN #178: project.db left at {oct(_mode(db))} after `task comment-add`; "
            "0600 must be re-applied and re-verified on every open, not only at creation")
        assert _mode(base) == 0o700, f"~/.roadmaps is {oct(_mode(base))} after a write"
        assert _mode(rdir) == 0o700, f"roadmap home is {oct(_mode(rdir))} after a write"

        # The hardening did not cost the command its work: the comment landed.
        comments = self._json(["task", "comment-list", "-r", rm, str(tid)], home=home)
        assert [c["body"] for c in comments] == [body], (
            f"the appended comment was not persisted: {comments!r}")
        # ... and no sidecar was left group/other-accessible either.
        wide = [(p.name, oct(_mode(p))) for p in rdir.glob("project.db-*")
                if _mode(p) & 0o077]
        assert not wide, f"sidecars left accessible to other users: {wide}"

    def test_defense_web_read_path_rehardens_project_db(self):
        """#178 CWE-276: the strictly read-only open path the web server uses
        applies the same rule. A database that turns 0666 while the server is
        already running is restricted to 0600 by the request that reads it, and
        the request still succeeds. Tightening the mode is the only filesystem
        effect that path may have -- it creates nothing and never widens -- and
        it must not touch the directories, which the writable path owns.

        Pins SPEC/ARCHITECTURE.md section Open-Time Permission Enforcement,
        E. The read-only open path, and SPEC/WEB.md section Read-Only Data Flow.
        """
        home = self._fresh_home()
        rm = "webledger"
        self._run(["roadmap", "create", rm], home=home, check=True)
        self._run(["task", "create", "-r", rm, "-t", "Served read-only",
                   "-fr", "why", "-tr", "how", "-ac", "verify"],
                  home=home, check=True)
        proc, host, port = self._start_web(home=home)

        base = self._roadmaps_dir(home)
        rdir = base / rm
        db = rdir / "project.db"
        # Widen AFTER startup, so the startup schema migration (a writable
        # open) cannot be what repairs it: only the per-request read-only open
        # is left to do it.
        os.chmod(db, 0o666)
        # Widen the roadmap home too. The read-only path must leave it exactly
        # as it found it: enforcing 0700 is the writable path's job, and a
        # read-only open that silently re-created or re-hardened directories
        # would be doing more than reading.
        os.chmod(rdir, 0o777)

        status, _, _ = self._http_get(port, f"/roadmaps/{rm}/tasks", host=host)
        assert status == 200, f"tasks page status {status}; the read must still succeed"
        assert _mode(db) == 0o600, (
            f"OPEN #178: project.db left at {oct(_mode(db))} after a read-only web "
            "request; the read-only path must restrict it too")
        assert _mode(rdir) == 0o777, (
            "the read-only path must not create, modify or verify directories "
            f"(roadmap home became {oct(_mode(rdir))})")
        assert proc.poll() is None, "the server must keep serving"

    def test_defense_graph_statement_cannot_reach_another_roadmaps_store(self):
        """A statement runs against the graph of the roadmap `-r` names, and
        against no other. Roadmap isolation is what remains of the graph's
        security boundary and it is asserted here.

        This test replaces `test_defense_graph_guardrail_blocks_dml_writes`,
        which asserted that the read path refused every DML write clause. That
        control was WITHDRAWN by owner decision rather than broken: the graph is
        reached only through a running `rmp graph serve`, spoken to by `rmp
        graph client`, neither of them classifies a statement, and a statement
        that writes is executed whatever it says
        (SPEC/GRAPH.md section "What Groadmap Does Not Check", item 1). Keeping
        the old assertion would have been asserting a control that the
        specification says does not exist.

        What that decision does NOT change is the boundary the store keeps: a
        statement reaches one roadmap's graph directory, the directory is 0700,
        and the lock file beside it is 0600. A caller who can read another
        roadmap's graph already has the filesystem access to read it directly.

        The neighbour is served LAST, and deliberately so. Starting a server is
        what creates a roadmap's graph store -- nothing else does -- so the
        neighbour's directory has to be observed absent while only the target
        has ever been served. Serving both up front would make the fixture,
        rather than the statement under test, the thing that materialised it.
        """
        target = self.test.create_roadmap()
        neighbour = self.test.create_roadmap()

        self.test.start_graph_server(target)

        # A write against `target`, of the shape the withdrawn guard rail used
        # to refuse. It is expected to SUCCEED: the point of the test is where
        # it lands, not whether it runs.
        code, _, err = self.test.graph_client(
            target, query="CREATE (s:Spec {key:'isolation-probe'})")
        assert code == 0, (
            f"a write must execute: the served graph path refuses no statement for "
            f"what it does (exit {code}, stderr={err!r})")

        rows = self.test.graph_ok(target, query="MATCH (n:Spec) RETURN n.key")
        assert rows["rows"] == [["isolation-probe"]], (
            f"the write did not land in the roadmap it named: {rows!r}")

        # The neighbour's graph is untouched, and the neighbour's graph
        # directory was not even created by the write above: nothing has served
        # the neighbour yet, and nothing but a server creates a graph store.
        neighbour_graph = Path(self.test.roadmaps_dir) / neighbour / "graph"
        assert not neighbour_graph.exists(), (
            f"a statement against {target!r} materialised {neighbour!r}'s graph store at "
            f"{neighbour_graph}")

        # Only now is the neighbour served, which creates its store empty. A
        # statement against it must find nothing the target's write put there.
        self.test.start_graph_server(neighbour)
        rows = self.test.graph_ok(neighbour, query="MATCH (n) RETURN count(n)")
        assert rows["rows"][0][0] == 0, (
            f"a statement against {target!r} leaked into {neighbour!r}: {rows!r}")

        # The boundary that carries the isolation: 0700 on the directory, 0600
        # on the lock file Groadmap maintains inside it (the server takes it
        # when it opens the store, before any statement arrives).
        target_graph = Path(self.test.roadmaps_dir) / target / "graph"
        assert _mode(target_graph) == 0o700, (
            f"graph store directory is {oct(_mode(target_graph))}, want 0700")
        lock = target_graph / "write.lock"
        assert lock.exists(), "the advisory lock file was not created by the server"
        assert _mode(lock) == 0o600, (
            f"graph store lock file is {oct(_mode(lock))}, want 0600")

    def test_defense_web_user_content_is_html_escaped(self):
        """Task titles/fields containing markup are HTML-escaped by
        html/template in every rendered page -- no stored XSS in HTML."""
        rm = "secxss"
        self._run(["roadmap", "create", rm], check=True)
        self.test_payload = '<script>alert(1)</script>'
        self._run(["task", "create", "-r", rm, "-t", self.test_payload,
                   "-fr", "</script><img src=x onerror=alert(2)>",
                   "-tr", '"><svg onload=alert(3)>', "-ac", "ac"], check=True)
        proc, host, port = self._start_web()
        status, _, body = self._http_get(port, f"/roadmaps/{rm}/tasks")
        assert status == 200, f"tasks page status {status}"
        assert "<script>alert(1)</script>" not in body, "stored XSS: title not escaped"
        assert "&lt;script&gt;alert(1)&lt;/script&gt;" in body, "title not HTML-escaped"

    # =====================================================================
    # FINDING probes -- assert SECURE post-fix behaviour; OPEN until fixed.
    # =====================================================================

    def test_finding_64_audit_limit_bounds(self):
        """#64 CWE-400: `audit list --limit` must reject out-of-range values
        (<=0 and absurdly large) like `task list --limit` does (1..100)."""
        rm = self.test.create_roadmap()
        self.test.create_task(rm, "a task", "fr", "tr", "ac")
        for bad in ["0", "-1", "1000000"]:
            code, _, _ = self._run(["audit", "list", "-r", rm, "--limit", bad])
            assert code == 6, (
                f"OPEN #64: audit list --limit {bad} accepted (exit {code}); "
                "expected exit 6 once the 1..100 cap is enforced")

    def _assert_symlink_refusal(self, code, err, finding):
        """The refusal contract for a symlinked roadmap directory.

        SPEC/ARCHITECTURE.md states it twice -- § Directory Structure
        (location rule 10) and § Security Guarantees -- and both say the
        operation fails with `utils.ErrDatabase` and exit code 1.

        The exit code is the machine-readable half of the contract: an AI
        agent driving this binary branches on it. Exit 2 is documented as
        MISUSE (a syntax or flag error), which a symbolic link on disk is
        not, so exit 2 would misreport the condition. Task #186 moved the
        refusal from exit 2 to exit 1; this assertion is its regression pin.
        """
        assert code == 1, (
            f"OPEN {finding}: symlink refusal exited {code}, expected 1 "
            "(utils.ErrDatabase). SPEC/ARCHITECTURE.md location rule 10 and "
            "§ Security Guarantees both mandate exit 1; exit 2 is MISUSE and "
            f"misclassifies a filesystem condition. stderr={err!r}")
        assert "database error" in err, (
            f"OPEN {finding}: refusal must render the ErrDatabase sentinel "
            f"prefix; stderr={err!r}")
        assert "is a symbolic link" in err, (
            f"OPEN {finding}: refusal must say why it refused; stderr={err!r}")

    def test_finding_72_symlinked_roadmap_dir_not_followed(self):
        """#72 CWE-59: a pre-placed symlink at ~/.roadmaps/<name> must not
        redirect the project.db write outside ~/.roadmaps, and must be
        refused with exit 1 (utils.ErrDatabase) per SPEC/ARCHITECTURE.md."""
        home = self._fresh_home()
        # Materialise ~/.roadmaps (0700) via a first, legitimate roadmap.
        self._run(["roadmap", "create", "seed"], home=home, check=True)
        target = tempfile.mkdtemp(prefix="sec_target_")
        self._extra.append(target)
        os.chmod(target, 0o755)
        link = self._roadmaps_dir(home) / "evil"
        os.symlink(target, link)
        # Attempt to create a roadmap whose dir is the attacker symlink.
        code, _, err = self._run(["roadmap", "create", "evil"], home=home)
        self._assert_symlink_refusal(code, err, "#72")
        leaked = Path(target) / "project.db"
        assert not leaked.exists(), (
            f"OPEN #72: project.db was written through the symlink to {leaked}; "
            "creation must refuse or stay inside ~/.roadmaps")
        # The refusal must precede every write AND every chmod through the link.
        assert _mode(Path(target)) == 0o755, (
            f"OPEN #72: external dir was re-chmod'd to {oct(_mode(Path(target)))}; "
            "the refusal must happen before the 0700 hardening")
        # The link itself is left in place; rmp refuses, it does not repair.
        assert link.is_symlink(), "the symlink must be left untouched, not deleted"
        assert os.readlink(link) == target, "the symlink target must be unchanged"

    def test_finding_75_roadmaps_symlink_chmod_not_followed(self):
        """#75 CWE-59: if ~/.roadmaps itself is a symlink, the tool must not
        chmod the external target to 0700, and must be refused with exit 1
        (utils.ErrDatabase) per SPEC/ARCHITECTURE.md."""
        home = self._fresh_home()
        target = tempfile.mkdtemp(prefix="sec_rmtarget_")
        self._extra.append(target)
        os.chmod(target, 0o755)
        link = self._roadmaps_dir(home)
        os.symlink(target, link)
        code, _, err = self._run(["roadmap", "create", "viactl"], home=home)
        self._assert_symlink_refusal(code, err, "#75")
        assert _mode(Path(target)) == 0o755, (
            f"OPEN #75: external dir was re-chmod'd to {oct(_mode(Path(target)))}; "
            "a ~/.roadmaps symlink must be detected and refused, not followed")
        # Nothing may be created inside the target through the link.
        assert not list(Path(target).iterdir()), (
            f"OPEN #75: files were created through the symlink into {target}: "
            f"{[p.name for p in Path(target).iterdir()]}")
        assert link.is_symlink(), "the symlink must be left untouched, not deleted"

    def test_finding_78_wal_sidecar_permissions(self):
        """#78 CWE-276: SQLite WAL/SHM sidecar files must be 0600, not the
        umask default. Reproduced by holding a WAL open with concurrent writers
        under umask 000 and scanning for group/other-readable sidecars."""
        home = self._fresh_home()
        rm = "walperm"
        self._run(["roadmap", "create", rm], home=home, check=True, umask=0)
        rdir = self._roadmaps_dir(home) / rm
        # Launch concurrent writers to keep a -wal/-shm pair alive.
        writers = []
        for i in range(6):
            quoted = " ".join(_shquote(a) for a in [
                self.cli, "task", "create", "-r", rm, "-t", f"writer {i}",
                "-fr", "x", "-tr", "x", "-ac", "x"])
            writers.append(subprocess.Popen(
                ["sh", "-c", f"umask 0000; for n in $(seq 1 25); do {quoted}; done"],
                stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
                env=self._env(home)))
        insecure = []
        deadline = time.time() + 4.0
        try:
            while time.time() < deadline and any(w.poll() is None for w in writers):
                for side in rdir.glob("project.db-*"):
                    if _mode(side) & 0o077:
                        insecure.append((side.name, oct(_mode(side))))
                time.sleep(0.02)
        finally:
            for w in writers:
                try:
                    w.wait(timeout=15)
                except Exception:  # noqa: BLE001
                    w.kill()
        assert not insecure, (
            f"OPEN #78: WAL/SHM sidecars created group/other-accessible: "
            f"{sorted(set(insecure))}; expected 0600")

    def test_finding_79_ddl_control_withdrawn_and_ddl_now_executes(self):
        """#79 CWE-863, WITHDRAWN. The finding was "DDL bypasses the read-only
        guard-rail". There is no read-only guard-rail and no read path: the
        graph is reached only through a running `rmp graph serve`, spoken to by
        `rmp graph client`, that client does not classify a statement, and
        schema DDL is one of the classes it is specified to run
        (SPEC/COMMANDS.md section "Graph Management").

        The probe is kept and inverted rather than deleted. Its job now is to
        notice a refusal being REINTRODUCED without a change to the
        specification: schema DDL must execute and take effect, and a well
        formed statement must not be answered with the validation exit code the
        withdrawn control used.
        """
        rm = self.test.create_roadmap()
        self.test.start_graph_server(rm)
        code, _, err = self.test.graph_client(
            rm, query="CREATE INDEX spec_key FOR (n:Spec) ON (n.key)")
        assert code == 0, (
            f"schema DDL must execute (exit {code}, stderr={err!r}); the operation-class "
            f"refusal was withdrawn and must not be reintroduced without a SPEC change")

        listing = self.test.graph_ok(rm, query="SHOW INDEXES")
        names = {row[listing["columns"].index("name")] for row in listing["rows"]}
        assert "spec_key" in names, (
            f"the DDL exited 0 without taking effect; SHOW INDEXES reports {names!r}")

        code, _, err = self.test.graph_client(rm, query="DROP INDEX spec_key IF EXISTS")
        assert code == 0, f"DROP INDEX must execute (exit {code}, stderr={err!r})"
        listing = self.test.graph_ok(rm, query="SHOW INDEXES")
        names = {row[listing["columns"].index("name")] for row in listing["rows"]}
        assert "spec_key" not in names, (
            f"the DROP exited 0 without taking effect; SHOW INDEXES reports {names!r}")

    def test_finding_82_ansi_escape_rejected_or_sanitised(self):
        """#82 CWE-116/150: ANSI terminal control bytes (ESC, 0x1b) must not be
        stored verbatim in text fields (terminal-injection in `jq -r` / printf
        consumers). Secure behaviour: reject (exit 6) or strip the ESC byte."""
        rm = self.test.create_roadmap()
        title = "\x1b[31mPWNED\x1b[0m alert"
        code, out, _ = self._run(["task", "create", "-r", rm, "-t", title,
                                  "-fr", "x", "-tr", "x", "-ac", "x"])
        if code != 0:
            return  # rejected -> secure
        tid = json.loads(out)["id"]
        got = self._json(["task", "get", "-r", rm, str(tid)])
        got = got[0] if isinstance(got, list) else got
        assert "\x1b" not in got["title"], (
            "OPEN #82: raw ESC (0x1b) stored verbatim in title; reject or strip it")

    def test_finding_83_bidi_override_rejected_or_sanitised(self):
        """#83 CWE-176: Unicode bidi override chars (Trojan Source,
        CVE-2021-42574) must not be stored verbatim. Secure: reject or strip."""
        rm = self.test.create_roadmap()
        bidi = "‮fix‮ security"  # RIGHT-TO-LEFT OVERRIDE
        code, out, _ = self._run(["task", "create", "-r", rm, "-t", bidi,
                                  "-fr", "x", "-tr", "x", "-ac", "x"])
        if code != 0:
            return  # rejected -> secure
        tid = json.loads(out)["id"]
        got = self._json(["task", "get", "-r", rm, str(tid)])
        got = got[0] if isinstance(got, list) else got
        assert "‮" not in got["title"] and "‭" not in got["title"], (
            "OPEN #83: bidi override chars stored verbatim; reject or strip them")

    def test_finding_84_audit_history_id_bounds(self):
        """#84 CWE-20: `audit history <ENTITY> <id>` must validate the id
        (positive, in range) like `task get` does -- not silently accept
        negative/zero ids."""
        rm = self.test.create_roadmap()
        for bad in ["-1", "0"]:
            code, _, _ = self._run(["audit", "history", "-r", rm, "TASK", bad])
            assert code == 6, (
                f"OPEN #84: audit history TASK {bad} accepted (exit {code}); "
                "expected exit 6 (id must be >= 1)")

    def test_finding_85_max_tasks_upper_bound(self):
        """#85 CWE-20: `sprint create --max-tasks` must reject absurd upper
        values (overflow-class), not store an unbounded int64."""
        rm = self.test.create_roadmap()
        for bad in ["2147483648", "9999999999999"]:
            code, _, _ = self._run(["sprint", "create", "-r", rm,
                                    "-t", "capacity probe",
                                    "-d", "capacity probe", f"--max-tasks={bad}"])
            assert code == 6, (
                f"OPEN #85: --max-tasks={bad} accepted (exit {code}); "
                "expected a sane upper bound")

    def test_finding_86_specialist_comma_injection(self):
        """#86 CWE-20: a specialist name containing the ',' field delimiter must
        not silently inflate the specialist list (structure corruption).

        The specialists field and the `task assign` subcommand that wrote to it
        were removed entirely (rmp task #246; SPEC/VERSION.md § Migration 1.9.0
        -> 1.10.0), which eliminates the injection vector at its root rather
        than escaping or rejecting the delimiter within it. The probe now
        asserts that removal: `task assign` must be an unresolved subcommand
        (exit 127, a dispatch failure), so there is no longer any
        comma-delimited list for a crafted name to corrupt."""
        rm = self.test.create_roadmap()
        tid = self.test.create_task(rm, "task", "fr", "tr", "ac")
        code, out, _ = self._run(["task", "assign", "-r", rm, str(tid),
                                  "alice,bob,charlie"])
        assert code == 127, (
            f"OPEN #86: `task assign` is reachable (exit {code}); the "
            "specialist comma-injection surface must be fully removed")
        assert out == "", "a rejected unresolved subcommand must write nothing to stdout"
        got = self._json(["task", "get", "-r", rm, str(tid)])
        got = got[0] if isinstance(got, list) else got
        assert "specialists" not in got, (
            f"OPEN #86: the specialists field still exists on the task JSON: {got!r}"
        )

    def test_finding_87_move_to_position_bound(self):
        """#87 CWE-20: `sprint move-to` must reject a position far beyond the
        sprint's task count rather than accept any int64."""
        rm = self.test.create_roadmap()
        sid = self.test.create_sprint(rm, "ordering sprint")
        tid = self.test.create_task(rm, "only task", "fr", "tr", "ac")
        self._run(["sprint", "add-tasks", "-r", rm, str(sid), str(tid)], check=True)
        code, _, _ = self._run(["sprint", "move-to", "-r", rm,
                                str(sid), str(tid), "9999999999"])
        assert code != 0, (
            "OPEN #87: move-to accepted position 9999999999 with 1 task "
            "(exit 0); expected rejection of out-of-range positions")

    # ---- web finding probes (server lifecycle) -------------------------

    def test_finding_70_no_static_directory_listing(self):
        """#70 CWE-548: GET /static/ must not return a browseable listing of
        the embedded asset tree."""
        self._run(["roadmap", "create", "secdir"], check=True)
        proc, host, port = self._start_web()
        status, _, body = self._http_get(port, "/static/")
        assert not (status == 200 and ("<a href=" in body or "LICENSES" in body)), (
            f"OPEN #70: /static/ returns a directory listing (status {status})")

    def test_finding_71_security_headers_present(self):
        """#71 CWE-16: HTML responses serving user content must carry CSP,
        X-Content-Type-Options and X-Frame-Options."""
        self._run(["roadmap", "create", "sechdr"], check=True)
        proc, host, port = self._start_web()
        status, headers, _ = self._http_get(port, "/")
        missing = [h for h in ("content-security-policy", "x-content-type-options",
                               "x-frame-options") if h not in headers]
        assert not missing, (
            f"OPEN #71: HTML response missing security headers: {missing}")

    def test_finding_73_graph_json_html_escaped(self):
        """#73 CWE-116: /graph/data JSON must HTML-escape '<'/'>' (\\u003c) so a
        `</script>` token in node data can never break out if inlined in HTML.

        The endpoint reaches the graph through that roadmap's running graph
        server and answers HTTP 503 when none is listening, so the server
        started here stays up for the whole request. Both halves of the
        assertion depend on it: a 503 carries no node data at all, and a probe
        that let one pass would be certifying the encoder without ever having
        exercised it.
        """
        rm = "secgraphjson"
        self._run(["roadmap", "create", rm], check=True)
        # Seed a graph node whose property carries a </script> breakout token.
        # Starting the server is what creates this roadmap's graph store, so it
        # precedes the seed rather than following it.
        self.test.start_graph_server(rm)
        self.test.graph_ok(
            rm, query="CREATE (n:Note {key:'</script><img src=x onerror=alert(1)>'})")

        proc, host, port = self._start_web()
        status, headers, body = self._http_get(port, f"/roadmaps/{rm}/graph/data")
        assert status == 200, (
            f"a graph server is listening for {rm!r}, so the endpoint must serve the "
            f"graph rather than report it unavailable; got {status} {body!r}")
        assert "</script>" not in body, (
            "OPEN #73: raw '</script>' present in graph/data JSON; "
            "enable SetEscapeHTML so '<' is emitted as \\u003c")
        # The escaped token is present, which is what proves the seeded node
        # actually reached the response: without this the previous assertion
        # would also hold for a payload that carried no node at all.
        assert "\\u003c/script\\u003e" in body, (
            f"the seeded node must appear in the served payload with its '<' "
            f"encoded as \\u003c; got {body!r}")

    def test_finding_76_default_bind_is_loopback(self):
        """#76 CWE-668: the default `rmp web` bind address must be loopback
        (127.0.0.1), not 0.0.0.0, to avoid exposing data to the LAN with no
        authentication."""
        self._run(["roadmap", "create", "secbind"], check=True)
        # Start with NO --host so the default is exercised.
        out = tempfile.TemporaryFile(mode="w+")
        err = tempfile.TemporaryFile(mode="w+")
        proc = subprocess.Popen(
            [self.cli, "web", "--no-open", "--port", "0"],
            stdout=out, stderr=err, text=True, env=self._env())
        proc.out_file, proc.err_file = out, err
        self._procs.append(proc)
        url = self._read_url(proc)
        assert url, "server printed no URL"
        bound_host = url.split("//", 1)[1].rsplit(":", 1)[0]
        assert bound_host in ("127.0.0.1", "localhost", "[::1]"), (
            f"OPEN #76: default bind host is {bound_host!r}; expected loopback")


# ----------------------------------------------------------------- utilities
def _mode(path: Path) -> int:
    return stat.S_IMODE(os.lstat(path).st_mode)


def _shquote(s: str) -> str:
    return "'" + s.replace("'", "'\\''") + "'"


# --------------------------------------------------------------------- runner
def main():
    test = TestSecurityAudit()
    defense = sorted(m for m in dir(test) if m.startswith("test_defense_"))
    findings = sorted(m for m in dir(test) if m.startswith("test_finding_"))

    def run_one(name):
        test.setup_method()
        try:
            getattr(test, name)()
            return None
        except Exception as e:  # noqa: BLE001
            return str(e).strip().splitlines()[0] if str(e).strip() else repr(e)
        finally:
            test.teardown_method()

    print("=== DEFENSE (protections that MUST hold) ===")
    defense_failures = 0
    for name in defense:
        err = run_one(name)
        if err is None:
            print(f"  PASS  {name}")
        else:
            defense_failures += 1
            print(f"  FAIL  {name}: {err}")

    print("\n=== FINDING probes (SECURE = fixed, OPEN = still vulnerable) ===")
    open_findings, secured = [], []
    for name in findings:
        err = run_one(name)
        tag = _finding_tag(name)
        if err is None:
            secured.append(tag)
            print(f"  SECURE  {name} [{tag}]")
        else:
            open_findings.append(tag)
            print(f"  OPEN    {name} [{tag}]: {err}")

    print("\n=== SUMMARY ===")
    print(f"defense: {len(defense) - defense_failures}/{len(defense)} holding")
    print(f"findings: {len(secured)} secured, {len(open_findings)} open")
    if open_findings:
        print("open findings still reproducible: " + ", ".join(sorted(open_findings)))

    # The suite gates only on defense regressions. Open findings are tracked as
    # rmp tasks and reported above; they do not fail the build by themselves.
    return defense_failures == 0


def _finding_tag(method_name: str) -> str:
    m = re.search(r"finding_(\d+)", method_name)
    if not m:
        return "?"
    key = f"#{m.group(1)}"
    cwe = FINDINGS_INDEX.get(key, ("", "", ""))[0]
    return f"{key} {cwe}".strip()


if __name__ == "__main__":
    sys.exit(0 if main() else 1)
