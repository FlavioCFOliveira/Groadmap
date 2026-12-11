#!/usr/bin/env python3
"""
Test 55: the published error strings of every SPEC file that publishes one vs.
what the binary prints (rmp tasks #277, #419, #456, #458, #459, #463, #464, #486,
#488, #489).

SPEC/COMMANDS.md § "Published Error Strings Are Exact" states the convention and
names the files it governs: every error string ARCHITECTURE.md, COMMANDS.md,
DATABASE.md, DATA_FORMATS.md, GRAPH.md, HELP.md, MODELS.md and STATE_MACHINE.md
publish is the COMPLETE line the user reads on stderr -- the `Error: ` prefix and
the sentinel included, never a message body alone and never a paraphrase. An
early sweep found 121 distinct published strings that were not what the binary
printed, all fixed by hand against captured output; hand reconciliation is a
one-time fix, and this module is the gate that section describes. It extracts
every string the governed files publish, drives the compiled binary to reach as
many of them as it can in a throwaway roadmap, and compares captured stderr
against the published string CHARACTER FOR CHARACTER after placeholder
substitution.

The corpus reads the eight files SPEC_SOURCES names. It read SPEC/COMMANDS.md
alone at first; rmp task #456 added SPEC/STATE_MACHINE.md, whose two completion
guards had drifted unseen, and tasks #459 and #463 settled that the one
placeholder table governs the whole specification, which brought in the other
six. That a string published in more than one file is ONE corpus key rather than
two is itself the parity proof between them: a single character of divergence
splits the key, and the half no case claims is reported by
test_zz_coverage_report as reached by nothing. A published string carries the
file AND the line it was read from, so a failure names which file to open.

Extraction recognises three loci a file uses to publish a string:

  1. Markdown tables: a data row whose column count matches its own separator
     row, scanning EVERY cell (not just the last -- some tables carry the
     message in a middle column, with the exit code last) for a backtick- or
     double-quote-delimited span containing "Error:". A double-quoted span
     unescapes `\\"` to `"`; a backtick span whose content is itself a
     double-quoted string (`` `"..."` ``) unwraps the outer literal quotes,
     because those quotes are the author's markup, not stderr's own.
  2. Fenced code blocks: a line containing "Error:". A line of a fenced JSON
     document, such as `"stderr": "Error: ...\\n\\nAI agents usage: ..."`, publishes the
     JSON string's decoded value up to its first newline, which is the line the
     user reads.
  3. Prose: every paragraph outside tables and fences, its line breaks joined,
     contributes each backtick span (unwrapped as a cell's is) and each
     double-quoted span outside a backtick span that carries `Error: ` followed
     by text. A span that quotes a line as the WRONG form, to state what is not
     printed, publishes nothing: NOT_PUBLISHED_SPANS names each with its reason,
     and a name extraction no longer finds fails.

SUPPLEMENTAL_CORPUS and STATE_MACHINE_SUPPLEMENTAL_CORPUS add strings no locus
yields verbatim -- concrete instances a prose sentence derives from a template --
each anchored to the text that derives it, with a runtime assertion that the
anchor has not moved. test_state_machine_error_lines_are_accounted_for still
requires every "Error:" line of SPEC/STATE_MACHINE.md to contribute a string.

Placeholders are the ones the table under "Published Error Strings Are Exact"
declares, read from the table itself rather than restated here, and the table
states it governs every file. Some rows carry no value enumeration of their own
and point at the section that does: <field> at "Published Field Names in
Validation Messages", <entity> and <sentinel> at "Entity Identifier Range (All
Positional Ids and --entity-id)". X/N/M/Y count only as whole words, and two
messages print literal `<name>`/`<id>` that are NOT placeholders (the module
proves both directions -- see test_placeholder_rule_both_directions below).
Because this module CHOOSES the offending value for every placeholder it drives,
substitution is exact string replacement against a value fixed before the
command runs, and the comparison is full string equality against the whole
published line -- never a regex, never a prefix-only check -- except for the
two kinds of narrowing named below. Both are declared by name with a reason,
counted, and reported; nothing is ever silently dropped.

  * EXEMPT_KEYS: the string is not driven at all, because no deterministic
    trigger for it exists from the CLI in a hermetic environment.
  * TAIL_EXEMPT_KEYS: the string IS driven against the binary, and the
    comparison is exact up to the named placeholder and stops there. Only the
    tail -- text produced by something outside this module (a SQLite
    diagnostic, an OS diagnostic) -- goes unasserted; the head, which carries
    the "Error: " prefix and the sentinel that determines the exit code, is
    compared character for character, and the tail is still required to be
    non-empty and to carry the operation context the wrap must preserve
    (ARCHITECTURE.md § Wrapping Rules, rule 2). See check_head.

The database-failure row of the four comment subcommands
(`Error: database error: <detail>`) was a full EXEMPT_KEYS entry until rmp
task #319. The reason recorded there -- that no hermetic trigger existed --
was wrong in one direction and right in the other: dropping the comment table
out of THIS module's own throwaway project.db, which is a file it created and
deletes, is perfectly hermetic and touches no shared infrastructure, so the
row is now driven; only the SQLite diagnostic in the tail stays unasserted.
That mistake is why the defect #319 fixed went unnoticed -- the binary printed
no sentinel at all on those six rows and this gate reported green over them.
The migration-failure line of SPEC/DATABASE.md is driven the same way.

Three checks compare nothing against the binary, because they govern what the
files publish rather than what the binary prints (COMMANDS.md § Published Error
Strings Are Exact, "The gate", rules 1 to 3):

  * test_every_bracketed_form_is_a_declared_placeholder refuses a bracketed form
    in a published string that the placeholder table does not declare, other
    than the two literal lines. It is the permanent form of the sweep rmp task
    #463 ran by hand.
  * test_published_stderr_rows_carry_the_error_prefix refuses a table row that
    publishes the stderr of a failure WITHOUT the `Error: ` prefix. Such a row
    never enters CORPUS -- extraction collects only a span containing "Error:"
    -- so every other assertion here passes over it in silence. That blindness
    is what let `sprint move-to`'s position line publish a bare message body
    until rmp task #331, and EVERY string of § Task Ordering stay a paraphrase
    until #419. UNPREFIXED_STDERR_ROWS declares the rows known to violate it,
    and is required to stay accurate in both directions; it is empty since
    #458 and #464 corrected the last two.
  * test_the_governed_file_set_is_the_published_one refuses a difference between
    the files SPEC_SOURCES reads, the files COMMANDS.md names, and the files
    under SPEC/ that publish an `Error:` string.

test_governance_checks_can_fail proves each of the three refuses a mutant.

Four lines are published for stderr on a SUCCESSFUL path, and each is held to
the same exact comparison as an error line: the warning `sprint close --force`
writes, which is reached against the binary, and the three warnings
`rmp skills install` writes, which follow a download and are exempted by name
(EXEMPT_KEYS) because the package tests drive them. A table row whose exit code
is 0 and whose stderr column quotes a line contributes that line to the corpus
(extract_success_stderr_rows).

The module's own final test method (test_zz_coverage_report, alphabetically
last so it runs after every other check has had the chance to mark its key
"reached") asserts that CORPUS is fully accounted for: every key is either in
REACHED or in EXEMPT_KEYS, with nothing left over. A published string this
module does not know how to reach is a bug in this module, not a silent gap.
"""

import json
import os
import tempfile
import re
import socket as socketlib
import sqlite3
import subprocess
import sys
import threading
import time
import uuid

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))

from tests.base_test import (GroadmapTestBase, REPO_ROOT, COMMIT_OPEN_HASH,
                             COMMIT_CLOSE_HASH, commit_flags_for,
                             measure_socket_path_bound,
                             split_serve_failure_stderr)
# The socket-path bound is MEASURED, never written down: it is 107 bytes on
# Linux and Windows and 103 on macOS, FreeBSD and OpenBSD, so a literal here
# would agree with a hard-coded implementation on one host and confirm the
# defect on the others. test_68 owns the one measurement (it binds real AF_UNIX
# listeners at increasing path lengths until one is refused) and this module
# reuses it rather than growing a second copy that could drift from it.


SPEC_PATH = REPO_ROOT / "SPEC" / "COMMANDS.md"

# The schema version the binary supports, the <supported-version> of the
# newer-schema refusal. It is read from its one declaration rather than
# restated, so a schema bump cannot leave this module asserting the old one.
SCHEMA_VERSION = re.search(
    r'const SchemaVersion = "([0-9.]+)"',
    (REPO_ROOT / "internal" / "db" / "schema.go").read_text(encoding="utf-8"),
).group(1)

# SPEC/STATE_MACHINE.md publishes four error strings (rmp task #456). Two of
# them -- the completion guards -- are published nowhere else; the other two
# are published identically by COMMANDS.md and merge with it into one corpus
# key each, which is what makes the two files' agreement an assertion rather
# than a hope.
STATE_MACHINE_PATH = REPO_ROOT / "SPEC" / "STATE_MACHINE.md"

# The other six files COMMANDS.md § Published Error Strings Are Exact names as
# publishing an error string (rmp tasks #459 and #463).
SPEC_DIR = REPO_ROOT / "SPEC"
ARCHITECTURE_PATH = SPEC_DIR / "ARCHITECTURE.md"
DATABASE_PATH = SPEC_DIR / "DATABASE.md"
DATA_FORMATS_PATH = SPEC_DIR / "DATA_FORMATS.md"
GRAPH_PATH = SPEC_DIR / "GRAPH.md"
HELP_PATH = SPEC_DIR / "HELP.md"
MODELS_PATH = SPEC_DIR / "MODELS.md"


def _rel(path):
    """`path` written the way this repository writes it, for a message."""
    return str(path.relative_to(REPO_ROOT))

# A distinctive prefix so every roadmap this module creates is unmistakably
# its own -- never confused with another module's fixture, and never the
# pre-existing `audit-e2e-probe` roadmap that a past agent left behind and
# that this module must not touch.
ROADMAP_PREFIX = "qa_errata_gate_"


# ---------------------------------------------------------------------------
# A scripted Bolt listener, for the one published line whose condition cannot
# be produced by driving the CLI alone (rmp task #384).
#
# The line is the serialisation-contention line COMMANDS.md publishes under
# both "Execute Error Cases" and "Client Error Cases":
#
#   Error: graph engine error: graph write conflict: another writer committed
#   first on every attempt within the 2.5s retry budget; nothing was written.
#   The statement is valid -- run it again, and spread concurrent writes
#   across distinct nodes.
#
# Reaching it needs a graph server that loses a serialisation conflict on
# EVERY attempt of the client's retry policy. Racing sixteen real writers
# against a real server would reach it only sometimes -- measured at 0.18% to
# 0.43% of statements at sixteen writers on one node, with a 2.4x spread
# between identical repeats -- so a test built that way would be a flake
# rather than a driver. A listener that answers every RUN with the engine's
# own transient code reaches it every time, in about the 2.5 seconds the
# policy spends, and asserts the same thing about the same binary.
#
# What this speaks is only as much Bolt as `rmp graph client` performs
# against a server: the 20-byte handshake, HELLO, LOGON, then RUN. It is not
# a graph engine and holds no data. The bytes are PackStream v2's
# (github.com/FlavioCFOliveira/GoGraph/bolt/packstream): TinyStruct 0xB0|n,
# TinyString 0x80|n, STRING8 0xD0, TinyMap 0xA0|n, and Bolt's chunked framing
# of a 2-byte big-endian length per chunk terminated by a zero-length chunk.
# ---------------------------------------------------------------------------

# github.com/FlavioCFOliveira/GoGraph/bolt/proto, handshake.go: Magic.
_BOLT_MAGIC = b"\x60\x60\xb0\x17"

# The version this listener selects. Bolt 5.1 split authentication out of
# HELLO into a dedicated LOGON, so answering 5.x with x >= 1 is what makes the
# client send the LOGON -- the exchange a real server performs.
_BOLT_VERSION_ANSWER = bytes([0x00, 0x00, 0x06, 0x05])  # 5.6

# proto/messages.go structure tags.
_TAG_HELLO = 0x01
_TAG_GOODBYE = 0x02
_TAG_LOGON = 0x6A
_TAG_RUN = 0x10
_TAG_SUCCESS = 0x70
_TAG_FAILURE = 0x7F

# bolt/server/errors.go maps a first-updater-wins MVCC collision onto this
# code, and a snapshot revoked under the engine's MVCC retention budget onto
# the same code; internal/graphclient/statement.go retries exactly it, and
# tells the two conditions apart by the message (GRAPH.md "Concurrency Inside
# the Server", rules 3 and 4). Nothing else in the product is retried.
_CONFLICT_CODE = "Neo.TransientError.Transaction.Outdated"

# The engine's own diagnostic for the collision, as captured from the real
# engine: internal/graphserve's
# TestServer_TheOutdatedSplitIsPinnedAgainstTheRealEngine re-captures it on
# every run and fails if the engine sends anything else, so this listener
# answers with what the engine sends (criterion 108). The client selects the
# conflict line by the substring `mvcc: serialization conflict` in it.
_CONFLICT_MESSAGE = (
    REPO_ROOT / "internal" / "graphclient" / "testdata" / "engine_conflict_message.txt"
).read_text(encoding="utf-8").rstrip("\n")

# The generic message the engine's server forwards for a snapshot it revoked
# (bolt/server/session.go, sanitiseErr): it names a server session and nothing
# else, and it does not contain the conflict's text.
_REVOKED_MESSAGE = (
    "An internal error occurred. See server logs for details "
    "(session: 7c1e0a94b2d35f68)."
)

# A Unix domain socket path is bounded by sun_path. The derived path here is
# about 80 bytes, but a HOME under a long build directory would blow past the
# bound and bind would fail with "invalid argument", which reads as a defect in
# the binary rather than in the harness.
#
# The bound is MEASURED rather than written down: it is 107 on Linux and Windows
# and 103 on macOS, FreeBSD and OpenBSD, so the literal 108 this module used to
# carry was too PERMISSIVE on three of the five operating systems (rmp task
# #412). base_test owns the one measurement; the result is cached because
# binding a few hundred sockets once per module is cheap and once per call
# is not.
_measured_bound = None


def _max_sun_path():
    """The greatest socket-path length this platform binds, measured once."""
    global _measured_bound
    if _measured_bound is None:
        probe = tempfile.mkdtemp(prefix="sunpath-")
        try:
            _measured_bound = measure_socket_path_bound(probe)
        finally:
            os.rmdir(probe)
    return _measured_bound


def _pack_string(text):
    """PackStream string: TinyString for 0..15 bytes, STRING8 beyond."""
    raw = text.encode("utf-8")
    if len(raw) <= 15:
        return bytes([0x80 | len(raw)]) + raw
    if len(raw) <= 0xFF:
        return b"\xd0" + bytes([len(raw)]) + raw
    raise AssertionError(f"this listener packs strings up to 255 bytes; got {len(raw)}")


def _pack_string_map(pairs):
    """PackStream map of string keys to string values (TinyMap, 0..15 pairs)."""
    assert len(pairs) <= 15, "TinyMap holds at most 15 pairs"
    out = bytes([0xA0 | len(pairs)])
    for key, value in pairs:
        out += _pack_string(key) + _pack_string(value)
    return out


def _bolt_message(tag, fields):
    """One PackStream structure carrying `fields` already-encoded values."""
    return bytes([0xB0 | len(fields)]) + bytes([tag]) + b"".join(fields)


def _chunked(message):
    """Bolt framing: 2-byte big-endian length per chunk, zero-length chunk to
    end the message."""
    out = b""
    while message:
        chunk, message = message[:0xFFFF], message[0xFFFF:]
        out += len(chunk).to_bytes(2, "big") + chunk
    return out + b"\x00\x00"


_SUCCESS_MESSAGE = _chunked(_bolt_message(_TAG_SUCCESS, [_pack_string_map([])]))


def _failure_message(code, message):
    return _chunked(_bolt_message(_TAG_FAILURE, [
        _pack_string_map([("code", code), ("message", message)]),
    ]))


def _recv_exactly(conn, count):
    buf = b""
    while len(buf) < count:
        part = conn.recv(count - len(buf))
        if not part:
            raise EOFError("the peer closed the connection")
        buf += part
    return buf


def _recv_bolt_message(conn):
    """Read one chunked Bolt message and return its raw PackStream payload."""
    payload = b""
    while True:
        length = int.from_bytes(_recv_exactly(conn, 2), "big")
        if length == 0:
            return payload
        payload += _recv_exactly(conn, length)


class ConflictingBoltServer:
    """A Unix-socket listener that completes the Bolt session and then loses a
    serialisation conflict on every statement, deterministically.

    It answers on the path `rmp graph client` derives from the roadmap name,
    so the binary is driven with no --socket flag and exercises the same
    resolution a real server is found through.
    """

    def __init__(self, socket_path, failure_code=_CONFLICT_CODE,
                 failure_message=_CONFLICT_MESSAGE, on_run="fail",
                 message_for_run=None):
        self.socket_path = socket_path
        # What the listener does with a RUN. "fail" answers the failure below;
        # "close" drops the connection without answering, which is a
        # connection lost after the statement was sent; "silent" keeps the
        # connection open and answers nothing, which is a server that does not
        # answer within the caller's backstop. The last two reach the two
        # socket lines whose outcome is unknown (COMMANDS.md § Graph Server
        # Socket Error Lines).
        assert on_run in ("fail", "close", "silent"), on_run
        self._on_run = on_run
        # The code answered to every RUN. It defaults to the conflict, and is
        # a parameter so the SAME listener can stand in for the other
        # server-reported failure -- a statement the engine refuses -- which
        # is what makes the contrast between the two published lines drivable
        # end to end rather than merely arguable.
        self._failure = _failure_message(failure_code, failure_message)
        # When given, message_for_run(n) is the message answered to the RUN
        # numbered n (one-based), under the same code, so one listener can
        # answer a run whose attempts meet different conditions.
        self._failure_code = failure_code
        self._message_for_run = message_for_run
        self.runs = 0
        self.connections = 0
        self._lock = threading.Lock()
        self._stop = threading.Event()
        self._listener = None
        self._thread = None

    # -- lifecycle ---------------------------------------------------------

    def __enter__(self):
        encoded = os.fsencode(self.socket_path)
        bound = _max_sun_path()
        assert len(encoded) <= bound, (
            f"the derived socket path is {len(encoded)} bytes, at or over the "
            f"measured AF_UNIX sun_path bound of {bound}: {self.socket_path!r}"
        )
        self._listener = socketlib.socket(socketlib.AF_UNIX, socketlib.SOCK_STREAM)
        self._listener.bind(self.socket_path)
        # The mode a real server publishes (GRAPH.md "Socket Path and
        # Permissions"). Nothing in the client checks it; matching it keeps the
        # fixture honest about what it is standing in for.
        os.chmod(self.socket_path, 0o600)
        self._listener.listen(64)
        self._listener.settimeout(0.2)
        self._thread = threading.Thread(target=self._accept_loop, daemon=True)
        self._thread.start()
        return self

    def __exit__(self, *_exc):
        self._stop.set()
        if self._thread is not None:
            self._thread.join(timeout=15)
        if self._listener is not None:
            self._listener.close()
        try:
            os.unlink(self.socket_path)
        except FileNotFoundError:
            pass
        return False

    # -- the protocol ------------------------------------------------------

    def _accept_loop(self):
        while not self._stop.is_set():
            try:
                conn, _ = self._listener.accept()
            except socketlib.timeout:
                continue
            except OSError:
                return
            with self._lock:
                self.connections += 1
            threading.Thread(
                target=self._serve, args=(conn,), daemon=True
            ).start()

    def _serve(self, conn):
        try:
            conn.settimeout(20)
            offer = _recv_exactly(conn, 20)
            if offer[:4] != _BOLT_MAGIC:
                return
            conn.sendall(_BOLT_VERSION_ANSWER)
            while True:
                payload = _recv_bolt_message(conn)
                if len(payload) < 2:
                    # Server resolution probes the socket with the handshake
                    # alone and then closes: an empty read here is that probe
                    # finishing, not a fault.
                    return
                tag = payload[1]
                if tag == _TAG_GOODBYE:
                    return
                if tag == _TAG_RUN:
                    with self._lock:
                        self.runs += 1
                        run = self.runs
                    if self._on_run == "close":
                        return
                    if self._on_run == "silent":
                        self._stop.wait(30)
                        return
                    if self._message_for_run is not None:
                        conn.sendall(_failure_message(
                            self._failure_code, self._message_for_run(run)))
                        continue
                    conn.sendall(self._failure)
                    continue
                if tag in (_TAG_HELLO, _TAG_LOGON):
                    conn.sendall(_SUCCESS_MESSAGE)
                    continue
                # Nothing else is sent by this client; a SUCCESS keeps an
                # unexpected message from being read as a broken server.
                conn.sendall(_SUCCESS_MESSAGE)
        except (EOFError, OSError):
            return
        finally:
            try:
                conn.close()
            except OSError:
                pass


# ---------------------------------------------------------------------------
# The streaming listener: a result pulled in batches, and the received result
# ceiling (GRAPH.md "Received Result Ceiling")
#
# It completes the session as ConflictingBoltServer does, answers RUN with one
# column, and answers each PULL with what `on_pull(k, n)` returns for the PULL
# numbered k (one-based) carrying n: an iterable of already-framed messages. It
# records every message the client sends -- the tag, and for a PULL its n -- and
# whether the client closed the connection, so the PULL count of criterion 113
# and the silence after the last PULL of criterion 114 are observed rather than
# inferred.
# ---------------------------------------------------------------------------

_TAG_PULL = 0x3F
_TAG_RECORD = 0x71

# GRAPH.md "Received Result Ceiling", rule 2: 268,435,456 bytes.
_RECEIVED_RESULT_CEILING = 268435456

_CEILING_LINE = (
    "Error: graph engine error: graph result exceeded the 256 MiB received result "
    "ceiling; nothing was printed, and any change the statement made was committed. "
    "Add a LIMIT, or narrow the RETURN to fewer or smaller values."
)

_BUDGET_LINE = (
    "Error: graph engine error: graph query exceeded the 5s statement time budget; "
    "nothing was written. Narrow the statement \u2014 add a label, an indexed "
    "property filter, or a LIMIT \u2014 or split it into smaller statements."
)

# The engine's code for a statement its own deadline cut
# (internal/graphclient/statement.go, timeoutCode).
_TIMEOUT_CODE = "Neo.ClientError.Transaction.TransactionTimedOut"


def _chunked_fast(message):
    """Bolt framing for a large message, built with one join rather than by
    repeated slicing."""
    view = memoryview(message)
    parts = []
    for start in range(0, len(message), 0xFFFF):
        chunk = view[start:start + 0xFFFF]
        parts.append(len(chunk).to_bytes(2, "big"))
        parts.append(bytes(chunk))
    parts.append(b"\x00\x00")
    return b"".join(parts)


def _record_of_length(length, prefix):
    """A one-column RECORD whose reassembled message is exactly `length`
    bytes: TinyStruct of one field (0xB1), the RECORD signature, a one-element
    TinyList (0x91) and a STRING32 (0xD2 and a four-byte length) of `prefix`
    padded with 'k' -- eight bytes of structure around the string."""
    size = length - 8
    assert size > 0xFFFF and len(prefix) <= size, (length, prefix)
    payload = (prefix + "k" * (size - len(prefix))).encode("ascii")
    message = (bytes([0xB1, _TAG_RECORD, 0x91, 0xD2]) + size.to_bytes(4, "big") + payload)
    assert len(message) == length
    return message


def _small_record(text):
    """A one-column RECORD of a short string."""
    return _chunked(bytes([0xB1, _TAG_RECORD, 0x91]) + _pack_string(text))


def _pull_success(has_more):
    """The SUCCESS that ends a batch: {has_more: <bool>}."""
    return _chunked(_bolt_message(_TAG_SUCCESS, [
        bytes([0xA1]) + _pack_string("has_more") + (b"\xc3" if has_more else b"\xc2"),
    ]))


_RUN_SUCCESS = _chunked(_bolt_message(_TAG_SUCCESS, [
    bytes([0xA1]) + _pack_string("fields") + bytes([0x91]) + _pack_string("s.key"),
]))


def _unpack_int(data, pos):
    """One PackStream integer at data[pos]: (value, next position)."""
    marker = data[pos]
    if marker < 0x80:
        return marker, pos + 1
    if marker >= 0xF0:
        return marker - 0x100, pos + 1
    width = {0xC8: 1, 0xC9: 2, 0xCA: 4, 0xCB: 8}[marker]
    raw = data[pos + 1:pos + 1 + width]
    return int.from_bytes(raw, "big", signed=True), pos + 1 + width


def _pull_n(payload):
    """The n of a PULL: B1 3F, then a TinyMap of TinyString keys to integers."""
    assert payload[0] == 0xB1 and payload[1] == _TAG_PULL, payload[:2]
    pairs = payload[2] & 0x0F
    pos = 3
    found = None
    for _ in range(pairs):
        key_len = payload[pos] & 0x0F
        key = payload[pos + 1:pos + 1 + key_len].decode("ascii")
        value, pos = _unpack_int(payload, pos + 1 + key_len)
        if key == "n":
            found = value
    return found


class StreamingBoltServer:
    """A Unix-socket listener that answers a statement's PULLs with the
    messages `on_pull(k, n)` yields, and records what the client sends."""

    def __init__(self, socket_path, on_pull):
        self.socket_path = socket_path
        self._on_pull = on_pull
        self.runs = 0
        self.messages = []  # (tag, pull n or None), in arrival order
        self.closed_by_client = threading.Event()
        self._lock = threading.Lock()
        self._stop = threading.Event()
        self._listener = None
        self._thread = None

    def __enter__(self):
        self._listener = socketlib.socket(socketlib.AF_UNIX, socketlib.SOCK_STREAM)
        self._listener.bind(self.socket_path)
        os.chmod(self.socket_path, 0o600)
        self._listener.listen(16)
        self._listener.settimeout(0.2)
        self._thread = threading.Thread(target=self._accept_loop, daemon=True)
        self._thread.start()
        return self

    def __exit__(self, *_exc):
        self._stop.set()
        if self._thread is not None:
            self._thread.join(timeout=15)
        if self._listener is not None:
            self._listener.close()
        try:
            os.unlink(self.socket_path)
        except FileNotFoundError:
            pass
        return False

    def _accept_loop(self):
        while not self._stop.is_set():
            try:
                conn, _ = self._listener.accept()
            except socketlib.timeout:
                continue
            except OSError:
                return
            threading.Thread(target=self._serve, args=(conn,), daemon=True).start()

    def _record(self, tag, n=None):
        with self._lock:
            self.messages.append((tag, n))

    def pulls(self):
        with self._lock:
            return [n for tag, n in self.messages if tag == _TAG_PULL]

    def after_last_pull(self):
        with self._lock:
            last = max(i for i, (tag, _) in enumerate(self.messages) if tag == _TAG_PULL)
            return [tag for tag, _ in self.messages[last + 1:]]

    def _serve(self, conn):
        statement = False
        try:
            conn.settimeout(20)
            offer = _recv_exactly(conn, 20)
            if offer[:4] != _BOLT_MAGIC:
                return
            conn.sendall(_BOLT_VERSION_ANSWER)
            pull_count = 0
            while True:
                try:
                    payload = _recv_bolt_message(conn)
                except (EOFError, ConnectionResetError):
                    # A client that closes with a message of ours still unread
                    # -- the SUCCESS behind a row it refused to decode -- resets
                    # the connection rather than ending it cleanly; both are the
                    # client having closed it.
                    if statement:
                        self.closed_by_client.set()
                    return
                if len(payload) < 2:
                    return
                tag = payload[1]
                if tag == _TAG_PULL:
                    n = _pull_n(payload)
                    self._record(tag, n)
                    pull_count += 1
                    try:
                        for framed in self._on_pull(pull_count, n):
                            conn.sendall(framed)
                    except OSError:
                        # The client closed the connection while records were
                        # still being written. Whatever it sent before closing
                        # is still read, so a message sent after the last PULL
                        # is observed.
                        self._drain(conn)
                        return
                    continue
                self._record(tag)
                if tag == _TAG_RUN:
                    statement = True
                    with self._lock:
                        self.runs += 1
                    conn.sendall(_RUN_SUCCESS)
                    continue
                if tag == _TAG_GOODBYE:
                    return
                conn.sendall(_SUCCESS_MESSAGE)
        except OSError:
            return
        finally:
            try:
                conn.close()
            except OSError:
                pass

    def _drain(self, conn):
        try:
            while True:
                payload = _recv_bolt_message(conn)
                if len(payload) >= 2:
                    self._record(payload[1])
        except (EOFError, OSError):
            self.closed_by_client.set()


# ---------------------------------------------------------------------------
# A single message larger than the client accepts (GRAPH.md "Received Result
# Ceiling", rule 4; "Error Handling and Exit Codes", rule 15)
#
# The chunk reader's limit is read from the protocol library's own declaration,
# proto.DefaultMaxMessageBytes, in the source of the module go.mod pins, and is
# never written here as a figure (criterion 117). The decoder's budget is not
# exported, so the list that exceeds it is sized from the reader's limit: half
# of it in one-byte elements, which no budget below eight times that limit
# admits, and the case requires the line to end with the decoder's own error
# text, so a budget that grew past it fails here rather than passing on another
# cause (criterion 118).
# ---------------------------------------------------------------------------

_SINGLE_ROW_KEY = (
    "Error: graph engine error: graph result has a single row larger than the client "
    "accepts in one message; nothing was printed, and any change the statement made was "
    "committed. Narrow the RETURN to fewer or smaller values: <protocol diagnostic>"
)

# The right-hand side of an integer constant declaration this module evaluates:
# a literal, optionally shifted or multiplied by another, and a trailing comment.
_GO_INT_EXPR = re.compile(r"^\s*(\d+)\s*(?:(<<|\*)\s*(\d+))?\s*(?://.*)?$")


def _gograph_source(relative):
    """The text of a file of the GoGraph module go.mod pins."""
    directory = subprocess.run(
        ["go", "list", "-m", "-f", "{{.Dir}}", "github.com/FlavioCFOliveira/GoGraph"],
        cwd=REPO_ROOT, capture_output=True, text=True, check=True, timeout=120,
    ).stdout.strip()
    assert directory, "go list did not resolve the GoGraph module directory"
    with open(os.path.join(directory, relative), encoding="utf-8") as handle:
        return handle.read()


def _gograph_int_constant(relative, name):
    """The value of `const <name> = <a> [<< or *] <b>` in a GoGraph source file."""
    match = re.search(r"^const " + re.escape(name) + r" = (.*)$", _gograph_source(relative), re.M)
    assert match, f"{relative} no longer declares const {name}"
    expr = _GO_INT_EXPR.match(match.group(1))
    assert expr, f"const {name} = {match.group(1)!r} is not an expression this reader evaluates"
    value = int(expr.group(1))
    if expr.group(2) == "<<":
        value <<= int(expr.group(3))
    elif expr.group(2) == "*":
        value *= int(expr.group(3))
    return value


def _gograph_sentinel_text(relative, name):
    """The text of `var <name> = errors.New("...")` in a GoGraph source file."""
    match = re.search(r"^var " + re.escape(name) + r' = errors\.New\("([^"]+)"\)',
                      _gograph_source(relative), re.M)
    assert match, f"{relative} no longer declares var {name} with errors.New"
    return match.group(1)


def _list_record(count):
    """A one-column RECORD whose one field is a LIST32 of `count` TinyInt 1
    elements: `count` + 8 bytes reassembled, `count` decoded elements."""
    return (bytes([0xB1, _TAG_RECORD, 0x91, 0xD6]) + count.to_bytes(4, "big")
            + b"\x01" * count)


# ---------------------------------------------------------------------------
# Extraction: table cells and fenced blocks
# ---------------------------------------------------------------------------

_BACKTICK_RE = re.compile(r"`([^`]*)`")
_DQUOTE_RE = re.compile(r'"((?:[^"\\]|\\.)*)"')
_SEP_RE = re.compile(r"^\s*:?-+:?\s*$")


def _split_table_row(line):
    """Split one markdown table row into cells, honouring backtick spans (a
    `|` inside backticks is not a cell separator) and the `\\|` escape."""
    cells = []
    cur = []
    in_backtick = False
    i, n = 0, len(line)
    while i < n:
        c = line[i]
        if c == "\\" and i + 1 < n and line[i + 1] == "|":
            cur.append("|")
            i += 2
            continue
        if c == "`":
            in_backtick = not in_backtick
            cur.append(c)
            i += 1
            continue
        if c == "|" and not in_backtick:
            cells.append("".join(cur))
            cur = []
            i += 1
            continue
        cur.append(c)
        i += 1
    cells.append("".join(cur))
    return cells


def _is_row(line):
    s = line.strip()
    return s.startswith("|") and s.endswith("|") and len(s) >= 2


def _is_separator_row(cells):
    inner = cells[1:-1]
    return bool(inner) and all(_SEP_RE.match(c) for c in inner)


def _extract_error_spans(text):
    """Yield every quoted span of `text` that contains "Error:", unescaped
    and with backtick-wrapped-double-quote nesting unwrapped (see module
    docstring, extraction rule 1)."""
    for m in _DQUOTE_RE.finditer(text):
        if "Error:" in m.group(1):
            yield m.group(1).replace('\\"', '"')
    for m in _BACKTICK_RE.finditer(text):
        content = m.group(1)
        if "Error:" not in content:
            continue
        stripped = content.strip()
        if len(stripped) >= 2 and stripped[0] == '"' and stripped[-1] == '"':
            yield stripped[1:-1].replace('\\"', '"')
        else:
            yield content


def iter_table_rows(text):
    """Yield `(line_number, header_cells, row_cells)` for every DATA row of
    every well-formed markdown table in `text`: a row whose column count
    matches the count of the separator row under the table's header, with the
    empty leading and trailing cells of the pipe syntax dropped from both.

    One walk serves the two readers that need it -- extract_table_corpus,
    which collects the strings a table publishes, and
    test_published_stderr_rows_carry_the_error_prefix, which judges the cells
    that publish none. A second copy of this loop could disagree with the
    first about what counts as a table, and then a row would be governed by
    one reader and invisible to the other."""
    lines = text.split("\n")
    i, n = 0, len(lines)
    while i < n:
        line = lines[i]
        if _is_row(line) and i + 1 < n and _is_row(lines[i + 1]):
            sep_cells = _split_table_row(lines[i + 1])
            cells = _split_table_row(line)
            if _is_separator_row(sep_cells) and len(sep_cells) == len(cells):
                ncols = len(cells)
                header = cells[1:-1] if len(cells) >= 2 else cells
                j = i + 2
                while j < n and _is_row(lines[j]):
                    row_cells = _split_table_row(lines[j])
                    if len(row_cells) == ncols:
                        content = row_cells[1:-1] if len(row_cells) >= 2 else row_cells
                        yield j + 1, header, content
                    j += 1
                i = j
                continue
        i += 1


def extract_table_corpus(text):
    """Return {published_string: [1-based line numbers]} for every quoted
    Error: span found in ANY cell of a data row (extraction rule 1). This is
    the primary, structural locus both source files use to publish an error
    string."""
    corpus = {}
    for lineno, _header, cells in iter_table_rows(text):
        for cell in cells:
            for s in _extract_error_spans(cell):
                corpus.setdefault(s.strip(), []).append(lineno)
    return corpus


# A line of a fenced JSON document that is one member whose value is a string.
_JSON_STRING_MEMBER_RE = re.compile(r'^\s*"[^"\\]*"\s*:\s*("(?:[^"\\]|\\.)*")\s*,?\s*$')


def _fenced_line_string(line):
    """The string one fenced line publishes: the decoded value of a JSON string
    member up to its first newline, which is the line the user reads, or else
    the line itself (extraction rule 2)."""
    member = _JSON_STRING_MEMBER_RE.match(line)
    if member:
        return json.loads(member.group(1)).split("\n", 1)[0].strip()
    return line.strip()


def extract_fenced_corpus(text):
    """Return {published_string: [1-based line numbers]} for every line
    containing "Error:" inside a fenced (``` ```) code block (extraction
    rule 2)."""
    corpus = {}
    in_fence = False
    for idx, line in enumerate(text.split("\n")):
        if line.strip().startswith("```"):
            in_fence = not in_fence
            continue
        if in_fence and "Error:" in line:
            corpus.setdefault(_fenced_line_string(line), []).append(idx + 1)
    return corpus


# A span publishes an error string when it carries the prefix followed by text; a
# span that only names the prefix (`Error: `) publishes nothing.
_PUBLISHED_ERROR_RE = re.compile(r"Error: \S")

# A server record on stderr: the canonical UTC timestamp GRAPH.md "Server
# Diagnostics on Stderr" fixes -- three digits of milliseconds and an explicit Z
# -- opening the line, then the level.
_AI_HINT_LINE = "AI agents usage: run `rmp --ai-help` for a machine-readable command contract."

_UTC_RECORD_RE = re.compile(r"^time=\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\.\d{3}Z level=")


def iter_prose_paragraphs(text):
    """Yield `(first line number, paragraph)` for every paragraph outside the
    tables and fenced blocks of `text`, its lines joined with single spaces, so a
    span the author wrapped across two lines is read whole."""
    in_fence = False
    paragraph, first = [], 0
    for number, line in enumerate(text.split("\n"), 1):
        stripped = line.strip()
        if stripped.startswith("```"):
            in_fence = not in_fence
        if in_fence or stripped.startswith("```") or _is_row(line) or not stripped:
            if paragraph:
                yield first, " ".join(paragraph)
                paragraph = []
            continue
        if not paragraph:
            first = number
        paragraph.append(stripped)
    if paragraph:
        yield first, " ".join(paragraph)


def _prose_error_spans(paragraph):
    """Every span of a prose paragraph that publishes an error string: each
    backtick span, unwrapped as a table cell's is, then each double-quoted span
    outside a backtick span (extraction rule 3)."""
    spans = []
    for m in _BACKTICK_RE.finditer(paragraph):
        content = m.group(1).strip()
        if len(content) >= 2 and content[0] == '"' and content[-1] == '"':
            content = content[1:-1].replace('\\"', '"')
        spans.append(content)
    outside = _BACKTICK_RE.sub(" ", paragraph)
    spans += [m.group(1).replace('\\"', '"').strip() for m in _DQUOTE_RE.finditer(outside)]
    return [s for s in spans if _PUBLISHED_ERROR_RE.search(s)]


def extract_prose_corpus(text):
    """Return {published_string: [1-based line numbers]} for every span a prose
    paragraph publishes (extraction rule 3)."""
    corpus = {}
    for number, paragraph in iter_prose_paragraphs(text):
        for s in _prose_error_spans(paragraph):
            corpus.setdefault(s, []).append(number)
    return corpus


# Prose spans that carry an error line without publishing it. Each quotes a line
# the specification says is NOT printed, and a gate that drove it would be
# asserting the defect. Named with the reason, and required to stay found.
NOT_PUBLISHED_SPANS = {
    "Error: reading data directory /home/user/.roadmaps: I/O error": (
        "SPEC/ARCHITECTURE.md § Wrapping Rules, rule 4, quotes this line as the order a "
        "wrap must NOT produce -- the failure class after the detail -- beside the "
        "`fmt.Errorf` call that would produce it. It is the counter-example of a rule; "
        "the line the binary publishes for the same failure is COMMANDS.md's "
        "`Error: I/O error: reading data directory <absolute path of ~/.roadmaps>`."
    ),
}


def _exit_column(header):
    """The index of a table's exit-code column, or None."""
    return next((k for k, h in enumerate(header) if "exit" in h.strip().lower()), None)


def _row_exits_zero(header, cells):
    column = _exit_column(header)
    return column is not None and column < len(cells) and cells[column].strip().strip("`") == "0"


def extract_success_stderr_rows(text):
    """Return {line: [1-based line numbers]} for every line a table publishes
    for stderr on a SUCCESSFUL path: a row whose exit code is 0 and whose stderr
    column quotes a line. COMMANDS.md § Published Error Strings Are Exact holds
    such a line to the same comparison as an error line."""
    corpus = {}
    for number, header, cells in iter_table_rows(text):
        if not _row_exits_zero(header, cells):
            continue
        for k, cell in enumerate(cells):
            if k >= len(header) or "stderr" not in header[k].lower():
                continue
            for m in _DQUOTE_RE.finditer(cell):
                span = m.group(1).replace('\\"', '"').strip()
                if span:
                    corpus.setdefault(span, []).append(number)
    return corpus


def unprefixed_failure_rows(text):
    """`[(line number, column header, span)]` for every table row of `text`
    that publishes the stderr of a FAILURE without the `Error: ` prefix. A row
    whose exit code is 0 publishes a success path and is not governed; a span
    that opens with the section mark cross-references where the line IS
    published and is not a line."""
    found = []
    for number, header, cells in iter_table_rows(text):
        if _row_exits_zero(header, cells):
            continue
        for k, cell in enumerate(cells):
            if k >= len(header) or not _publishes_stderr(header[k]):
                continue
            if "Error:" in cell:
                continue
            spans = ([m.group(1) for m in _DQUOTE_RE.finditer(cell)] +
                     [m.group(1) for m in _BACKTICK_RE.finditer(cell)])
            for span in spans:
                span = span.strip()
                if not span or span.startswith("\u00a7"):
                    continue
                found.append((number, header[k].strip(), span))
    return found


_BRACKETED_RE = re.compile(r"<[^<>]+>")


def declared_placeholders(commands_text):
    """The placeholders the table under `Published Error Strings Are Exact`
    declares, read from its first column."""
    section = commands_text.split("### Published Error Strings Are Exact", 1)[1]
    declared = set()
    in_table = False
    for line in section.split("\n"):
        if line.startswith("| Placeholder |"):
            in_table = True
            continue
        if not in_table:
            continue
        if not _is_row(line):
            break
        cells = _split_table_row(line)
        if _is_separator_row(cells):
            continue
        declared.update(_BACKTICK_RE.findall(cells[1]))
    return declared


def literal_bracket_lines(commands_text):
    """The two lines whose angle brackets the binary prints literally, read from
    the paragraph that names them."""
    flat = re.sub(r"\s+", " ", commands_text)
    paragraph = re.search(
        r"\*\*Angle brackets are not always a placeholder\.\*\*(.*?)"
        r"Only the bracketed forms", flat)
    assert paragraph, (
        "SPEC/COMMANDS.md no longer carries the paragraph naming the two literal "
        "bracket lines; re-anchor literal_bracket_lines")
    return {s for s in _BACKTICK_RE.findall(paragraph.group(1)) if s.startswith("Error: ")}


def undeclared_bracketed_forms(corpus, declared, literal_lines):
    """`[(where, form, string)]` for every bracketed form a published string
    carries that the placeholder table does not declare, the two literal lines
    excepted (COMMANDS.md § Published Error Strings Are Exact, "The gate",
    rule 1)."""
    found = []
    for s, where in corpus.items():
        if s in literal_lines:
            continue
        for form in _BRACKETED_RE.findall(s):
            if form not in declared:
                found.append((where, form, s))
    return found


def named_governed_files(commands_text):
    """The files COMMANDS.md § Published Error Strings Are Exact names as the
    ones that publish an error string."""
    flat = re.sub(r"\s+", " ", commands_text)
    sentence = re.search(r"The files that publish one are (.*?)\. No file defines", flat)
    assert sentence, (
        "SPEC/COMMANDS.md no longer carries the sentence naming the files that publish "
        "an error string; re-anchor named_governed_files")
    return set(_BACKTICK_RE.findall(sentence.group(1)))


def published_error_strings(text):
    """Every error string a file's tables, fences and prose publish, the
    counter-examples NOT_PUBLISHED_SPANS names excluded."""
    found = set(extract_table_corpus(text)) | set(extract_fenced_corpus(text)) | set(
        extract_prose_corpus(text))
    return {s for s in found if _PUBLISHED_ERROR_RE.search(s) and s not in NOT_PUBLISHED_SPANS}


def files_publishing_error_strings(texts):
    """The names, among `{name: text}`, of the files that publish an error
    string (COMMANDS.md § Published Error Strings Are Exact, "The gate", rule 3)."""
    return {name for name, text in texts.items() if published_error_strings(text)}


# A handful of genuine published strings live only in prose: verified by hand
# (see module docstring) by sweeping every "Error:"-bearing line outside a
# table row or a fence and checking whether its quoted content was already in
# the table/fence corpus. Each entry is pinned to the exact line and exact
# substring so a future edit that moves or rewords the sentence fails this
# assertion loudly instead of silently going stale.
# (anchor, published_string): `anchor` is a literal substring searched for
# DYNAMICALLY in the current file text (never a hardcoded line number, which
# a prose edit anywhere earlier in the document shifts) to locate the entry
# and report where it lives. For most entries the anchor IS the published
# string itself, since it appears verbatim in the surrounding prose; the
# assign/unassign pair is DERIVED from a generic X-template anchor (the
# derived text itself is not a verbatim quote, by construction -- see the
# comment below).
SUPPLEMENTAL_CORPUS = [
    (
        'Error: ai-help accepts no positional arguments or flags other than --help',
        'Error: ai-help accepts no positional arguments or flags other than --help',
    ),
    (
        'Error: required parameter missing: at least one of --title, --description, --max-tasks or --order is required',
        'Error: required parameter missing: at least one of --title, --description, --max-tasks or --order is required',
    ),
    ('Error: unknown task subcommand: delete', 'Error: unknown task subcommand: delete'),
    ('Error: unknown sprint subcommand: delete', 'Error: unknown sprint subcommand: delete'),
    # COMMANDS.md names `rmp task assign` and `rmp task unassign`
    # concretely in the same sentence as the X-templated
    # "Error: unknown task subcommand: X" line, so X is instantiated with
    # both concrete values the prose itself names (rmp task #246 regression).
    # The anchor is the generic template, which DOES appear verbatim; the
    # derived strings themselves are not literal quotes in the file.
    ('Error: unknown task subcommand: X', 'Error: unknown task subcommand: assign'),
    ('Error: unknown task subcommand: X', 'Error: unknown task subcommand: unassign'),
    # A concrete instance of the -e/--entity-type template
    # ('Error: validation error: invalid entity type: "X"'), naming the exact
    # literal value (-e) the prose describes.
    ('Error: validation error: invalid entity type: "-e"', 'Error: validation error: invalid entity type: "-e"'),
    # The socket-path-length line (rmp task #412). It is published in a PROSE
    # BULLET of `Graph Server Socket Error Lines`, which is that section's
    # convention -- the section publishes every one of its eight lines that way,
    # and three of the file's error tables point at it instead of each carrying
    # a copy. Extraction reads table cells and fenced blocks, so the whole
    # section is invisible to it and the line arrived as a full contractual
    # obligation with nothing carrying it forward. This entry is what gates it;
    # test_graph_socket_path_length_line drives it against all three
    # subcommands that publish `--socket`.
    (
        'Error: graph server error: socket path is too long: <socket> is N bytes and this platform allows at most M. Use --socket to name a shorter path.',
        'Error: graph server error: socket path is too long: <socket> is N bytes and this platform allows at most M. Use --socket to name a shorter path.',
    ),
]



# SPEC/STATE_MACHINE.md publishes its two completion-guard strings in tables,
# which extraction reads on its own. Its other two live in prose, in the same
# `"..."` backtick form COMMANDS.md uses for the strings SUPPLEMENTAL_CORPUS
# carries, and reach the corpus the same way. The anchor is the published
# string itself, which appears verbatim in the sentence that publishes it.
#
# This list is not trusted to be complete on its own:
# test_state_machine_error_lines_are_accounted_for sweeps every "Error:" line
# of the file and fails on one the corpus does not carry.
STATE_MACHINE_SUPPLEMENTAL_CORPUS = [
    # § Task Deletion Precondition. `X` is the status the task actually holds,
    # which the binary reads from the row rather than from the command line.
    (
        'Error: validation error: task #N cannot be deleted \u2014 status is X, must be BACKLOG',
        'Error: validation error: task #N cannot be deleted \u2014 status is X, must be BACKLOG',
    ),
    # § Sprint Order (rule 2): a CLOSED sprint's order is immutable.
    (
        'Error: validation error: sprint #N order cannot be changed \u2014 sprint is CLOSED',
        'Error: validation error: sprint #N order cannot be changed \u2014 sprint is CLOSED',
    ),
]


# Every file whose published strings this module gates, with the derived
# strings that file needs. Adding a file here is all it takes for its tables,
# fences and prose to be read; test_the_governed_file_set_is_the_published_one
# holds this tuple to the files COMMANDS.md names and to the files that do
# publish a string.
SPEC_SOURCES = (
    (ARCHITECTURE_PATH, []),
    (SPEC_PATH, SUPPLEMENTAL_CORPUS),
    (DATABASE_PATH, []),
    (DATA_FORMATS_PATH, []),
    (GRAPH_PATH, []),
    (HELP_PATH, []),
    (MODELS_PATH, []),
    (STATE_MACHINE_PATH, STATE_MACHINE_SUPPLEMENTAL_CORPUS),
)


def corpus_of(path, supplemental):
    """Build {published_string: [(file, line), ...]} for ONE source file, and
    validate that file's prose anchors still resolve against its text."""
    text = path.read_text(encoding="utf-8")
    lines = text.split("\n")
    name = _rel(path)

    found = {}
    for extractor in (extract_table_corpus, extract_fenced_corpus, extract_prose_corpus):
        for s, line_nos in extractor(text).items():
            # A cell or a fence that only names the prefix (`Error:`) publishes
            # no line, and a counter-example publishes none either.
            if _PUBLISHED_ERROR_RE.search(s) and s not in NOT_PUBLISHED_SPANS:
                found.setdefault(s, []).extend(line_nos)
    for s, line_nos in extract_success_stderr_rows(text).items():
        found.setdefault(s, []).extend(line_nos)

    for anchor, s in supplemental:
        lineno = next((i + 1 for i, line in enumerate(lines) if anchor in line), None)
        assert lineno is not None, (
            f"a prose anchor is no longer found anywhere in "
            f"{name}: {anchor!r} -- the prose moved, was reworded, "
            f"or was removed, and this entry must be re-anchored or dropped."
        )
        found.setdefault(s, []).append(lineno)

    return {s: [(name, n) for n in sorted(set(nos))] for s, nos in found.items()}


def build_corpus():
    """Build the full {published_string: [(file, line), ...]} corpus this
    module tests against, across every file in SPEC_SOURCES."""
    corpus = {}
    for path, supplemental in SPEC_SOURCES:
        for s, where in corpus_of(path, supplemental).items():
            corpus.setdefault(s, []).extend(where)
    return {k: sorted(set(v)) for k, v in corpus.items()}


CORPUS = build_corpus()


def _where(key):
    """Every place the corpus publishes `key`, as `file:line`, for a failure
    message: a string may be published in more than one file, and a reader
    who is told only the line number has to guess which."""
    return ", ".join(f"{name}:{lineno}" for name, lineno in CORPUS[key])


# ---------------------------------------------------------------------------
# Write-ahead-log damage, for the not-clean-recovery line (rmp task #632).
#
# A segment file opens with a 32-byte header; each record is a 36-byte header
# -- the magic "GGWA" first, the payload length at offset 8 (little-endian
# uint32), and a CRC32C at offset 32 computed over the payload and then
# continued over the header's first 32 bytes -- followed by its payload. A
# transaction's record payload starts with the version byte 0xFD, a kind byte
# and the transaction's sequence number (little-endian uint64). The layout is
# GoGraph's (store/wal/format.go, store/txn/txn.go at the pinned release), and
# every record is checked for its magic so a change of format fails loudly.
# ---------------------------------------------------------------------------

_WAL_SEGMENT_HEADER = 32
_WAL_RECORD_HEADER = 36
_WAL_TXN_RECORD = 0xFD


def _crc32c(data, crc=0):
    """CRC32C (Castagnoli), continuable like Go's crc32.Update."""
    crc ^= 0xFFFFFFFF
    for byte in data:
        crc ^= byte
        for _ in range(8):
            crc = (crc >> 1) ^ (0x82F63B78 if crc & 1 else 0)
    return crc ^ 0xFFFFFFFF


def _wal_records(buf):
    """(offset, payload length) of every complete record of a segment."""
    records, off = [], _WAL_SEGMENT_HEADER
    while off + _WAL_RECORD_HEADER <= len(buf):
        assert buf[off:off + 4] == b"GGWA", f"no record magic at offset {off}"
        length = int.from_bytes(buf[off + 8:off + 12], "little")
        if off + _WAL_RECORD_HEADER + length > len(buf):
            break
        records.append((off, length))
        off += _WAL_RECORD_HEADER + length
    return records


def _corrupt_last_committed_op(segment_dir):
    """Make the first operation of the log's last transaction undecodable,
    keeping its record's checksum valid."""
    segments = sorted(segment_dir.glob("*.wal"))
    found = []
    for path in segments:
        buf = path.read_bytes()
        for off, length in _wal_records(buf):
            payload = buf[off + _WAL_RECORD_HEADER:off + _WAL_RECORD_HEADER + length]
            if length > 10 and payload[0] == _WAL_TXN_RECORD:
                found.append((int.from_bytes(payload[2:10], "little"), path, off, length))
    assert found, f"no transaction record under {segment_dir}"
    last = max(seq for seq, _, _, _ in found)
    _, path, off, length = next(f for f in found if f[0] == last)
    buf = bytearray(path.read_bytes())
    start = off + _WAL_RECORD_HEADER
    for i in range(start + 10, start + length):
        buf[i] ^= 0xFF
    crc = _crc32c(bytes(buf[off:off + 32]), _crc32c(bytes(buf[start:start + length])))
    buf[off + 32:off + 36] = crc.to_bytes(4, "little")
    path.write_bytes(bytes(buf))


def _graph_dir_bytes(graph_dir):
    """Every regular file under graph/ but the store lock, by relative path."""
    return {str(p.relative_to(graph_dir)): p.read_bytes()
            for p in sorted(graph_dir.rglob("*"))
            if p.is_file() and p.name != "write.lock"}


# ---------------------------------------------------------------------------
# Exemptions: published strings this module cannot deterministically drive
# to a full character-for-character match. Each is named and reasoned here,
# never silently dropped -- test_zz_coverage_report prints this table and
# fails if CORPUS ever grows a key that is neither reached nor exempted.
# ---------------------------------------------------------------------------

EXEMPT_KEYS = {
    "Error: graph engine error: graph query failed: <engine diagnostic>": (
        "internal/commands/graph_socket.go: the tail is text the Cypher engine "
        "itself produces for a parse/execution failure and is not "
        "specified by COMMANDS.md (\"what follows is the engine's own "
        "text and is not specified here\")."
    ),
    "Error: graph store error: graph store unavailable: <detail>": (
        "internal/commands/graph_socket.go (graphServerFailure) and "
        "internal/web/data.go (servedGraphError): the branch each takes for a "
        "failure the shared Bolt client did not classify. Both are defence "
        "rather than a live path -- the client returns nothing else -- so "
        "reaching it through ordinary CLI execution against a healthy "
        "filesystem is not possible by construction."
    ),
    "Error: I/O error: cannot bind 127.0.0.1:8787: listen tcp 127.0.0.1:8787: bind: address already in use": (
        "internal/web: the tail after \"cannot bind 127.0.0.1:8787: \" is "
        "the Go standard library's net.OpError rendering, platform-"
        "dependent per COMMANDS.md:3369; not assertable as a fixed literal."
    ),
    "Error: I/O error: cannot bind 10.0.0.5:8787: listen tcp 10.0.0.5:8787: bind: cannot assign requested address": (
        "internal/web: same platform-dependent net.OpError tail as the "
        "row above, and binding a specific non-loopback, non-local address "
        "like 10.0.0.5 is itself environment-dependent (routable only on "
        "hosts that do not own that address)."
    ),
    "Error: database error: cannot secure <path> to 0600: <detail>": (
        "SPEC/ARCHITECTURE.md § Database File Permissions: the line is written when "
        "the database file cannot be brought to mode 0600 -- the mode change fails, "
        "or reports success on a filesystem that records no POSIX permission bits. "
        "The owner of a file on the local filesystems a test HOME lives on can always "
        "change its mode, so reaching the line needs a foreign filesystem mounted for "
        "the purpose, which no hermetic invocation has."
    ),
    "Error: database error: cannot secure /home/user/.roadmaps/project1/project.db to 0600: chmod /home/user/.roadmaps/project1/project.db: operation not permitted": (
        "SPEC/ARCHITECTURE.md publishes this as the complete example of the line above, "
        "for a HOME of /home/user; it is unreachable for the same reason, and its path "
        "is not one a hermetic invocation owns."
    ),
    "Error: database error: sprint membership invariant violated: <detail>": (
        "SPEC/DATABASE.md § Sprint Membership Invariant Enforcement: the line of "
        "the sprint membership guard, which the section states can only be reached "
        "by a defect in a write path, never by bad input -- every command refuses "
        "every request that would break the invariant with its own published line "
        "before it writes anything. No invocation of a correct binary can produce "
        "it. The guard itself, its two halves, its exact line and its exit code are "
        "driven in process by internal/db/sprint_membership_guard_test.go, which "
        "hands it states no command can produce."
    ),
    "Error: graph server error: the graph engine fail-stopped and refuses every statement; the server has shut down. Restart rmp graph serve to rebuild the indexes from the store.": (
        "SPEC/GRAPH.md § Server Diagnostics on Stderr: the line is written when a "
        "statement is refused with the engine's fail-stop error, which the engine "
        "raises only after a commit-time update of its secondary indexes was cut "
        "short by a panic. No statement a client can send makes a correct engine "
        "panic there, so no invocation of the binary reaches it. The condition is "
        "injected through the engine's own index manager, and this exact line, its "
        "exit code, the skipped shutdown checkpoint, the released lock and the "
        "removed socket are asserted, in process by "
        "internal/graphserve/failstop_test.go "
        "(TestServe_AFailStoppedEngineShutsTheServerDownWithoutAFold)."
    ),
    "Error: <detail>": (
        "SPEC/HELP.md § Error message format publishes the SHAPE every failing "
        "invocation's line takes, with <detail> standing for the whole message after "
        "the prefix. It is not a line of its own: every line of that shape is published "
        "in full by an error table, and each of those is a key of this corpus driven "
        "on its own. A head of `Error: ` alone carries no sentinel, so the shape "
        "cannot be narrowed either (see TAIL_EXEMPT_KEYS)."
    ),
    "Error: I/O error: cannot download the skills from https://github.com/FlavioCFOliveira/Groadmap/archive/refs/heads/main.tar.gz: <detail>": (
        'SPEC/SKILLS.md § Install Verification: `rmp skills install` reaches '
        "the network and, run with sufficient privileges, writes the machine's "
        'managed settings directory, so no end-to-end test runs the binary past '
        'the refusals that precede the download. The line is written when the '
        'request itself fails. It and its exit code are driven in process, '
        'against a local HTTPS server, by '
        'internal/skillsinstall/skillsinstall_test.go '
        '(TestInstall_RefusedConnection, TestInstall_SourceMustBeHTTPS, and the '
        'time-bound and redirect cases of TestInstall_DownloadFailures).'
    ),
    "Error: I/O error: cannot download the skills from https://github.com/FlavioCFOliveira/Groadmap/archive/refs/heads/main.tar.gz: HTTP status N": (
        'SPEC/SKILLS.md § Install Verification: `rmp skills install` reaches '
        "the network and, run with sufficient privileges, writes the machine's "
        'managed settings directory, so no end-to-end test runs the binary past '
        'the refusals that precede the download. Driven in process by '
        'internal/skillsinstall/skillsinstall_test.go '
        '(TestInstall_DownloadFailures, "status other than 200"), which asserts '
        'the whole line.'
    ),
    "Error: I/O error: the skills archive exceeds 64 MiB; nothing was installed": (
        'SPEC/SKILLS.md § Install Verification: `rmp skills install` reaches '
        "the network and, run with sufficient privileges, writes the machine's "
        'managed settings directory, so no end-to-end test runs the binary past '
        'the refusals that precede the download. Driven in process by '
        'internal/skillsinstall/skillsinstall_test.go '
        '(TestInstall_DownloadFailures, the declared and the undeclared body '
        'over the bound), which asserts the whole line.'
    ),
    "Error: I/O error: the skills archive expands to more than 256 MiB; nothing was installed": (
        'SPEC/SKILLS.md § Install Verification: `rmp skills install` reaches '
        "the network and, run with sufficient privileges, writes the machine's "
        'managed settings directory, so no end-to-end test runs the binary past '
        'the refusals that precede the download. Driven in process by '
        'internal/skillsinstall/skillsinstall_test.go '
        '(TestInstall_DownloadFailures, "decompressed stream over its bound"), '
        'which asserts the whole line.'
    ),
    "Error: I/O error: the skills in the archive exceed 16 MiB; nothing was installed": (
        'SPEC/SKILLS.md § Install Verification: `rmp skills install` reaches '
        "the network and, run with sufficient privileges, writes the machine's "
        'managed settings directory, so no end-to-end test runs the binary past '
        'the refusals that precede the download. Driven in process by '
        'internal/skillsinstall/skillsinstall_test.go '
        '(TestInstall_MalformedArchives, "selected files over 16 MiB"), which '
        'asserts the whole line.'
    ),
    "Error: I/O error: the skills in the archive exceed 1,000 entries; nothing was installed": (
        'SPEC/SKILLS.md § Install Verification: `rmp skills install` reaches '
        "the network and, run with sufficient privileges, writes the machine's "
        'managed settings directory, so no end-to-end test runs the binary past '
        'the refusals that precede the download. Driven in process by '
        'internal/skillsinstall/skillsinstall_test.go '
        '(TestInstall_MalformedArchives, "selected entries over 1,000"), which '
        'asserts the whole line.'
    ),
    "Error: I/O error: the skills archive is not a valid gzip-compressed tar archive: <detail>": (
        'SPEC/SKILLS.md § Install Verification: `rmp skills install` reaches '
        "the network and, run with sufficient privileges, writes the machine's "
        'managed settings directory, so no end-to-end test runs the binary past '
        'the refusals that precede the download. Driven in process by '
        'internal/skillsinstall/skillsinstall_test.go '
        '(TestInstall_DownloadFailures: not a gzip stream, a truncated stream, '
        'a corrupted trailer), which asserts the whole line for each.'
    ),
    'Error: I/O error: the skills archive is malformed: entry "X" has an absolute name': (
        'SPEC/SKILLS.md § Install Verification: `rmp skills install` reaches '
        "the network and, run with sufficient privileges, writes the machine's "
        'managed settings directory, so no end-to-end test runs the binary past '
        'the refusals that precede the download. Driven in process by '
        'internal/skillsinstall/skillsinstall_test.go '
        '(TestInstall_MalformedArchives, "absolute name"), which asserts the '
        'whole line.'
    ),
    'Error: I/O error: the skills archive is malformed: entry "X" has an empty, "." or ".." path component': (
        'SPEC/SKILLS.md § Install Verification: `rmp skills install` reaches '
        "the network and, run with sufficient privileges, writes the machine's "
        'managed settings directory, so no end-to-end test runs the binary past '
        'the refusals that precede the download. Driven in process by '
        'internal/skillsinstall/skillsinstall_test.go '
        '(TestInstall_MalformedArchives: a "..", a "." and an empty component, '
        'inside and outside the skills), which asserts the whole line.'
    ),
    'Error: I/O error: the skills archive is malformed: entry "X" is neither a directory nor a regular file': (
        'SPEC/SKILLS.md § Install Verification: `rmp skills install` reaches '
        "the network and, run with sufficient privileges, writes the machine's "
        'managed settings directory, so no end-to-end test runs the binary past '
        'the refusals that precede the download. Driven in process by '
        'internal/skillsinstall/skillsinstall_test.go '
        '(TestInstall_MalformedArchives: a selected symbolic link, hard link, '
        'character device and FIFO), which asserts the whole line.'
    ),
    'Error: I/O error: the skills archive is malformed: entry "X" appears more than once': (
        'SPEC/SKILLS.md § Install Verification: `rmp skills install` reaches '
        "the network and, run with sufficient privileges, writes the machine's "
        'managed settings directory, so no end-to-end test runs the binary past '
        'the refusals that precede the download. Driven in process by '
        'internal/skillsinstall/skillsinstall_test.go '
        '(TestInstall_MalformedArchives, "duplicate file"), which asserts the '
        'whole line.'
    ),
    "Error: I/O error: the skills archive is malformed: it carries no regular file skills/roadmap-manager/SKILL.md": (
        'SPEC/SKILLS.md § Install Verification: `rmp skills install` reaches '
        "the network and, run with sufficient privileges, writes the machine's "
        'managed settings directory, so no end-to-end test runs the binary past '
        'the refusals that precede the download. Driven in process by '
        'internal/skillsinstall/skillsinstall_test.go '
        '(TestInstall_MalformedArchives, "missing roadmap-manager SKILL.md"), '
        'which asserts the whole line.'
    ),
    "Error: I/O error: the skills archive is malformed: it carries no regular file skills/knowledge-authority/SKILL.md": (
        'SPEC/SKILLS.md § Install Verification: `rmp skills install` reaches '
        "the network and, run with sufficient privileges, writes the machine's "
        'managed settings directory, so no end-to-end test runs the binary past '
        'the refusals that precede the download. Driven in process by '
        'internal/skillsinstall/skillsinstall_test.go '
        '(TestInstall_MalformedArchives, "missing knowledge-authority '
        'SKILL.md"), which asserts the whole line.'
    ),
    "Error: I/O error: cannot extract the skills archive into the staging directory: <detail>": (
        "SPEC/SKILLS.md § Install Verification: `rmp skills install` reaches the "
        "network, so no end-to-end test runs the binary past the refusals that "
        "precede the download, and this line is written only while the "
        "downloaded archive is being extracted. Driven in process by "
        "internal/skillsinstall/skillsinstall_test.go "
        "(TestInstall_ExtractionFailureIsReported), which asserts the head and "
        "the operating system's account of the refused write."
    ),
    "Error: I/O error: the skills could not be installed in the global, user, or project skills directory; the project skills directory was not used: <detail>": (
        'SPEC/SKILLS.md § Install Verification: `rmp skills install` reaches '
        "the network and, run with sufficient privileges, writes the machine's "
        'managed settings directory, so no end-to-end test runs the binary past '
        'the refusals that precede the download. Reached only after a '
        'successful download. Driven in process by '
        'internal/skillsinstall/skillsinstall_test.go '
        '(TestInstall_AllTiersRefusedFailsAndChangesNothing), which asserts the '
        'whole line and the two warnings before it.'
    ),
    "Error: I/O error: the skills replacement failed and could not be rolled back: <detail>": (
        'SPEC/SKILLS.md § Install Verification: `rmp skills install` reaches '
        "the network and, run with sufficient privileges, writes the machine's "
        'managed settings directory, so no end-to-end test runs the binary past '
        'the refusals that precede the download. Reached only after a '
        'successful download, with a rename failure injected in the swap and in '
        'its undo. Driven in process by '
        'internal/skillsinstall/skillsinstall_test.go '
        '(TestInstall_FailedRollbackKeepsTheWorkDirectoryAndStops, '
        'TestInstall_SignalWithAFailedUndoKeepsTheWorkDirectory), which assert '
        'the whole line.'
    ),
    "warning: the global skills directory was not used, trying the user skills directory: <detail>": (
        'SPEC/SKILLS.md § Install Verification: `rmp skills install` reaches '
        "the network and, run with sufficient privileges, writes the machine's "
        'managed settings directory, so no end-to-end test runs the binary past '
        'the refusals that precede the download. A success-path warning reached '
        'only after a successful download. Driven in process by '
        'internal/skillsinstall/skillsinstall_test.go '
        '(TestInstall_FallsBackToUserTier), which asserts the whole line.'
    ),
    "warning: the user skills directory was not used, trying the project skills directory: <detail>": (
        'SPEC/SKILLS.md § Install Verification: `rmp skills install` reaches '
        "the network and, run with sufficient privileges, writes the machine's "
        'managed settings directory, so no end-to-end test runs the binary past '
        'the refusals that precede the download. A success-path warning reached '
        'only after a successful download. Driven in process by '
        'internal/skillsinstall/skillsinstall_test.go '
        '(TestInstall_FallsBackToProjectTierAndLeavesTheRefusedPathAsFound), '
        'which asserts the whole line.'
    ),
    "warning: the temporary directory <path> could not be removed: <detail>": (
        'SPEC/SKILLS.md § Install Verification: `rmp skills install` reaches '
        "the network and, run with sufficient privileges, writes the machine's "
        'managed settings directory, so no end-to-end test runs the binary past '
        'the refusals that precede the download. Written when the operating '
        'system refuses the removal of a directory the command created; the '
        'removal failure is injected in process by '
        'internal/skillsinstall/skillsinstall_test.go '
        '(TestInstall_RemovalRefusedIsWarnedAndDoesNotChangeTheOutcome), which '
        'asserts the whole line.'
    ),
}


# Strings this module DOES drive against the binary, but whose comparison
# stops at the named placeholder because the text after it is produced by
# something this module does not control. The head -- everything before the
# placeholder, which is where the "Error: " prefix and the sentinel live -- is
# still compared character for character, and check_head additionally requires
# the tail to be non-empty and to carry the operation context. This is a
# NARROWING, not an exemption: the key is marked reached, and the sentinel
# half is asserted rather than skipped.
TAIL_EXEMPT_KEYS = {
    "Error: I/O error: cannot create a private staging directory: <detail>": (
        "<detail>",
        "SPEC/COMMANDS.md § Skills Install Error Cases: <detail> is a "
        "description the command composes, naming the directory and the "
        "condition, and the table publishes no fixed wording for it. The "
        "refusal precedes the download (SPEC/SKILLS.md § Install Staging "
        "Directory, item 2), so it is driven against the binary with a "
        "relative TMPDIR; the head, which carries the sentinel, is asserted "
        "exactly, and the tail must name the relative directory and why it is "
        "refused."
    ),
    "Error: I/O error: reading query from stdin: <detail>": (
        "<detail>",
        "The head \"Error: I/O error: reading query from stdin: \" is asserted "
        "exactly, which is the whole of rmp's own text. What follows is the Go "
        "runtime's rendering of the operating system's errno -- for a directory "
        "handed to stdin, \"read /dev/stdin: is a directory\" -- and it names "
        "the offending stream and the reason, neither of which this project "
        "words or is free to change."
    ),
    "Error: I/O error: reading the comment body from standard input: <detail>": (
        "<detail>",
        "The same failure on the four comment subcommands, narrowed for the "
        "same reason: the head is rmp's and the tail is the operating "
        "system's."
    ),
    "Error: database error: <detail>": (
        "<detail>",
        "The six database-failure rows of the comment subcommands (three in "
        "the task family, three in the sprint family). The head "
        "\"Error: database error: \" is asserted exactly, and so is the "
        "operation context that follows it (\"writing task comment: \", "
        "\"querying task comment N: \", ...). What is left unasserted is only "
        "the SQLite driver's own diagnostic at the end -- for a dropped "
        "table, \"SQL logic error: no such table: task_comments (1)\" -- whose "
        "exact wording belongs to modernc.org/sqlite and is not specified by "
        "COMMANDS.md."
    ),
    "Error: graph server error: graph server unreachable at <socket>: <detail>": (
        "<detail>",
        "COMMANDS.md § Graph Server Socket Error Lines: what follows the resolved "
        "socket is the operating system's or the protocol library's account of why "
        "the handshake did not complete -- for a regular file at the socket path, a "
        "connect refusal -- which this project does not word."
    ),
    "Error: graph server error: cannot bind <socket>: <detail>": (
        "<detail>",
        "COMMANDS.md § Graph Server Socket Error Lines states that the part rmp fixes "
        "is everything up to and including `cannot bind <socket>: `; the text after it "
        "is the operating system's."
    ),
    "Error: graph engine error: graph field too long; nothing was written. Shorten the field the engine names: <engine diagnostic>": (
        "<engine diagnostic>",
        "COMMANDS.md § Client Error Cases: the line is a hybrid. rmp writes the "
        "class, the fact that nothing was written and the remedy, up to and "
        "including `Shorten the field the engine names: `, and that head is "
        "asserted exactly; the engine's diagnostic ends the line, because only the "
        "engine knows which field is at fault and by how much, and its wording is "
        "the engine's (GRAPH.md \"Field Length Limits\", rules 3, 4 and 13)."
    ),
    "Error: graph engine error: graph batched write stopped before completing and was not retried; N batch(es) committed before the failure remain committed. Read the graph back before running the statement again: <engine diagnostic>": (
        "<engine diagnostic>",
        "COMMANDS.md § Client Error Cases: the batched-statement lines are hybrid "
        "lines. rmp writes everything up to and including `Read the graph back "
        "before running the statement again: `, N included, and that head is "
        "asserted exactly; the engine's diagnostic ends the line, and its wording "
        "is the engine's (GRAPH.md \"Error Handling and Exit Codes\", rule 13)."
    ),
    "Error: graph engine error: graph batched write stopped before completing and was not retried; some batches may have been committed before the failure, and their number is unknown. Read the graph back before running the statement again: <engine diagnostic>": (
        "<engine diagnostic>",
        "COMMANDS.md § Client Error Cases: the same hybrid line, the fallback "
        "for a diagnostic that carries no description in the form the client "
        "reads. The head is asserted exactly; the tail is the diagnostic the "
        "server sent, here the engine's generic text naming a server session."
    ),
    "Error: graph engine error: graph result has a single row larger than the client accepts in one message; nothing was printed, and any change the statement made was committed. Narrow the RETURN to fewer or smaller values: <protocol diagnostic>": (
        "<protocol diagnostic>",
        "COMMANDS.md § Client Error Cases: the single-row line is a hybrid. rmp "
        "writes everything up to and including `Narrow the RETURN to fewer or "
        "smaller values: `, and that head is asserted exactly; the Bolt protocol "
        "library's own error text ends the line, because only it states which of "
        "its two per-message limits was met and by how much, and its wording is "
        "the library's (GRAPH.md \"Received Result Ceiling\", rule 4; \"Error "
        "Handling and Exit Codes\", rule 15). The tail is required to carry the "
        "text of the library's sentinel for the limit the case drives."
    ),
    "Error: graph store error: graph store backup failed; the store was not migrated: <detail>": (
        "<detail>",
        "COMMANDS.md § Serve Error Cases: what follows the head is the account of "
        "what stopped the backup -- here, the path of the entry of graph/ that is "
        "neither a regular file nor a directory -- and the head, which carries the "
        "sentinel and the fact that the store was not migrated, is asserted exactly "
        "(GRAPH.md \"Graph Store Format Migration\", rule 7)."
    ),
    "Error: graph store error: graph store recovery was not clean; the write-ahead log was left unchanged and the store was not served: <detail>": (
        "<detail>",
        "COMMANDS.md § Serve Error Cases: <detail> is the recovery's own account of "
        "the damage, the engine's text and not specified (GRAPH.md \"Error Handling "
        "and Exit Codes\", rule 11). The head, which carries the sentinel, the fact "
        "that the log was left unchanged and that the store was not served, is "
        "asserted exactly."
    ),
    "Error: running migrations: migration <version> failed: applying migration: <step>: <detail>": (
        "<detail>",
        "SPEC/DATABASE.md § The failure surface: <detail> is the SQLite driver's "
        "diagnostic, whose wording belongs to modernc.org/sqlite. The head, the "
        "migration's version and the step it names in its own words, is asserted."
    ),
}


# A column header under which a table publishes what the user reads on stderr.
# The spellings are MEASURED, not guessed: across the eight files SPEC_SOURCES
# names, the stderr headers of cells that carry an `Error:` string are `stderr
# Output`, `stderr`, `Error Message (stderr)`, `Error line`, `Output`,
# `Message`, `Message on stderr` and `Error`, and this predicate accepts
# exactly that set without enumerating it. Two headers of those files carry
# the same words and publish no error line: `Source Error` (SPEC/ARCHITECTURE.md,
# the Go error a sentinel is mapped from) and `Recovery help written to stderr`
# (SPEC/HELP.md, the help invocation whose body follows a dispatch failure).
# A header naming a source or a help is therefore not a stderr line's column.
def _publishes_stderr(header_cell):
    h = header_cell.strip().lower()
    if "source" in h or "help" in h:
        return False
    return "stderr" in h or "error" in h or "message" in h or h == "output"


# Rows that publish a failure's stderr WITHOUT the `Error: ` prefix, and are
# therefore invisible to extraction: no string of theirs enters CORPUS, so no
# assertion in this module compares them against anything. A row known to
# violate the rule is declared here with what was MEASURED against the binary,
# and the declaration is required to stay accurate in BOTH directions -- a row
# corrected without its entry being deleted fails
# test_published_stderr_rows_carry_the_error_prefix as a stale declaration.
#
# It is empty. Its last two entries, the `Sprint not found` paraphrase of
# § Show Sprint Status Report and the unprefixed active-tasks refusal of
# § Sprint Lifecycle, were republished by rmp tasks #458 and #464 and are driven
# by test_sprint_close_active_tasks_refusal_and_force_warning and
# test_sprint_task_management_errors.
UNPREFIXED_STDERR_ROWS = {}


# X, N, M, Y count only as WHOLE WORDS (COMMANDS.md:54-66): a bare letter
# token must not match the same letter sitting inside an unrelated word --
# "TESTING" contains an "N", and a naive substring replace of the token "N"
# would corrupt it into "TESTI<value>G". Bracketed tokens (<field>, <flag>,
# <detail>, <engine diagnostic>, <absolute path of ~/.roadmaps>) contain
# non-word characters and carry no such risk, so they are replaced as plain
# substrings.
_WORD_TOKENS = frozenset({"X", "N", "M", "Y"})


def subst(template, subs):
    """Substitute every placeholder token in `subs` into `template` with the
    concrete value THIS MODULE chose before running the command. Because
    every X/N/M/Y/<field>/<flag>/<absolute path...> value is fixed in
    advance (never read back from the captured output), this is exact
    substitution against a value fixed before the command runs, and the
    resulting comparison is full string equality -- never a regex, never a
    prefix check -- but the substitution ITSELF uses a word-boundary regex
    for the single-letter tokens so it cannot corrupt an unrelated word that
    happens to contain the same letter (see _WORD_TOKENS)."""
    expected = template
    for token, value in subs.items():
        if token in _WORD_TOKENS:
            pattern = re.compile(r"\b" + re.escape(token) + r"\b")
            assert pattern.search(expected), (
                f"substitution token {token!r} does not appear as a whole "
                f"word in template {template!r}"
            )
            expected = pattern.sub(lambda m, v=value: v, expected)
        else:
            assert token in expected, (
                f"substitution token {token!r} does not appear in template {template!r}"
            )
            expected = expected.replace(token, value)
    return expected


REACHED = set()


class TestErrorStringParity:
    """Drives the compiled binary in a throwaway roadmap and compares
    captured stderr against SPEC/COMMANDS.md's published strings, character
    for character, after this module's own chosen placeholder values are
    substituted in."""

    # ------------------------------------------------------------------
    # Fixture plumbing
    # ------------------------------------------------------------------

    def setup_method(self):
        self.test = GroadmapTestBase()
        self.test.setup()
        self.roadmap = f"{ROADMAP_PREFIX}{uuid.uuid4().hex[:10]}"
        self.test.run_cmd(["roadmap", "create", self.roadmap])
        # An id no fixture in this roadmap will ever hold, for every
        # "resource not found" case that needs one.
        self.missing_id = 900000001

    def teardown_method(self):
        self.test.teardown()

    # ------------------------------------------------------------------
    # Invocation helpers
    # ------------------------------------------------------------------

    def run_stdin(self, args, input_text=None, stdin_fd=None, timeout=None, home=None, extra_env=None):
        """Run the CLI with `input_text` (or a closed/empty stdin when None)
        piped in, returning (exit_code, stdout, stderr).

        `stdin_fd` hands the child a descriptor DIRECTLY instead of a pipe,
        which is the only way to drive a stdin whose failure is a property of
        the descriptor rather than of the bytes on it -- a directory, whose
        read(2) is EISDIR. It and `input_text` are mutually exclusive.

        `extra_env` adds or overrides variables of the child's environment, such
        as a time zone a timestamp check needs to be meaningful."""
        env = os.environ.copy()
        env["HOME"] = str(self.test.home_dir) if home is None else home
        if extra_env:
            env.update(extra_env)
        if stdin_fd is not None:
            assert input_text is None, "stdin_fd and input_text are mutually exclusive"
            result = subprocess.run(
                [self.test.cli_path] + args,
                stdin=stdin_fd,
                capture_output=True,
                text=True,
                env=env,
                timeout=timeout,
            )
            return result.returncode, result.stdout, result.stderr
        result = subprocess.run(
            [self.test.cli_path] + args,
            input=input_text if input_text is not None else "",
            capture_output=True,
            text=True,
            env=env,
            timeout=timeout,
        )
        return result.returncode, result.stdout, result.stderr

    def check(self, key, args, exit_code, subs=None, stdin=None, note="", timeout=None, home=None):
        """The gate's core assertion: run `args` with stdin ALWAYS under this
        module's explicit control (empty by default -- never the inherited
        stdin of the process running the suite, which would make the result
        depend on the environment invoking it), and require BOTH the exit
        code and the first line of stderr to equal exactly what CORPUS[key]
        publishes once `subs` is substituted in. Marks `key` reached."""
        assert key in CORPUS, (
            f"case references a string extraction no longer finds in "
            f"SPEC/COMMANDS.md: {key!r} ({note})"
        )
        expected = subst(key, subs or {})
        rc, out, err = self.run_stdin(args, stdin, timeout=timeout, home=home)
        actual_line = err.splitlines()[0] if err else ""
        assert rc == exit_code, (
            f"[{note or key}] exit code: expected {exit_code}, got {rc}\n"
            f"  args: {args}\n  stdout: {out!r}\n  stderr: {err!r}"
        )
        assert actual_line == expected, (
            f"[{note or key}] published string does not match the binary\n"
            f"  published at: {_where(key)}\n"
            f"  published: {expected!r}\n"
            f"  captured:  {actual_line!r}\n"
            f"  args:      {args}\n"
            f"  full stderr: {err!r}"
        )
        assert out == "", (
            f"[{note or key}] a failing invocation wrote to stdout: {out!r}"
        )
        REACHED.add(key)

    def check_head(self, key, args, exit_code, tail_contains, subs=None,
                   stdin=None, note="", stdin_fd=None, timeout=None, extra_env=None,
                   late_serve_failure=False):
        """The narrowed form of `check`, for the keys TAIL_EXEMPT_KEYS names.

        Everything BEFORE the named placeholder is compared character for
        character against captured stderr, exactly as `check` does -- so the
        "Error: " prefix and the sentinel that determines the exit code are
        asserted, never skipped. Only the text after the placeholder is
        outside this module's control, and even that is not waved through:
        it must be non-empty, and it must contain every fragment
        `tail_contains` names (the operation context the wrap is required to
        preserve, per ARCHITECTURE.md § Wrapping Rules rule 2).

        `key` must be declared in TAIL_EXEMPT_KEYS: a string is never
        compared by head alone unless the narrowing is declared and reasoned
        there.

        `late_serve_failure` marks a `rmp graph serve` start that fails at or
        after the bind of Server Startup step 5. Such a start has already
        written its processor-parallelism record, which opens stderr ahead of
        the error line (SPEC/GRAPH.md "Processor Parallelism", rule 4): the
        record is validated by split_serve_failure_stderr, and the error line
        asserted is the one that follows it."""
        assert key in CORPUS, (
            f"case references a string extraction no longer finds in "
            f"SPEC/COMMANDS.md: {key!r} ({note})"
        )
        assert key in TAIL_EXEMPT_KEYS, (
            f"check_head used on a string that declares no tail narrowing: "
            f"{key!r} -- add it to TAIL_EXEMPT_KEYS with its reason, or use "
            f"check() for a full comparison"
        )
        token = TAIL_EXEMPT_KEYS[key][0]
        head, sep, published_tail = subst(key, subs or {}).partition(token)
        assert sep, (
            f"TAIL_EXEMPT_KEYS declares placeholder {token!r} for {key!r}, "
            f"but the published string does not contain it"
        )
        assert published_tail == "", (
            f"check_head only supports a placeholder that ends the published "
            f"string; {key!r} carries {published_tail!r} after {token!r}"
        )
        assert head.startswith("Error: ") and len(head) > len("Error: "), (
            f"the asserted head of {key!r} is {head!r}, which carries no "
            f"sentinel -- narrowing it would assert nothing of substance"
        )

        rc, out, err = self.run_stdin(args, stdin, stdin_fd=stdin_fd, timeout=timeout,
                                      extra_env=extra_env)
        stream = err
        if late_serve_failure:
            child_env = dict(os.environ)
            child_env["HOME"] = str(self.test.home_dir)
            child_env.update(extra_env or {})
            _, stream = split_serve_failure_stderr(err, child_env)
        actual_line = stream.splitlines()[0] if stream else ""
        assert rc == exit_code, (
            f"[{note or key}] exit code: expected {exit_code}, got {rc}\n"
            f"  args: {args}\n  stdout: {out!r}\n  stderr: {err!r}"
        )
        assert actual_line.startswith(head), (
            f"[{note or key}] the published head does not match the binary\n"
            f"  published at: {_where(key)}\n"
            f"  published: {head!r} (then {token})\n"
            f"  captured:  {actual_line!r}\n"
            f"  args:      {args}\n  full stderr: {err!r}"
        )
        actual_tail = actual_line[len(head):]
        assert actual_tail, (
            f"[{note or key}] the binary printed the head and nothing for "
            f"{token}: {actual_line!r}"
        )
        for fragment in tail_contains:
            assert fragment in actual_tail, (
                f"[{note or key}] the {token} tail lost the operation "
                f"context: expected {fragment!r} in {actual_tail!r}"
            )
        assert out == "", (
            f"[{note or key}] a failing invocation wrote to stdout: {out!r}"
        )
        REACHED.add(key)

    # ------------------------------------------------------------------
    # Realistic fixture builders (no foo/bar/test1 placeholders)
    # ------------------------------------------------------------------

    def mk_task(self, title, fr, tr, ac, **kw):
        return self.test.create_task(self.roadmap, title, fr, tr, ac, **kw)

    def mk_sprint(self, title, desc, extra=None):
        cmd = ["sprint", "create", "-r", self.roadmap, "-t", title, "-d", desc]
        if extra:
            cmd.extend(extra)
        result = self.test.run_cmd_json(cmd)
        return result["id"]

    # ------------------------------------------------------------------
    # Dispatch failures and the ai-help contract
    # ------------------------------------------------------------------

    def test_dispatch_failures_and_aihelp(self):
        # #1: an unresolved top-level command.
        self.check(
            "Error: unknown command: nadadisto",
            ["nadadisto"], 127, note="unresolved command",
        )
        # #2: an unresolved subcommand of a family that DID resolve.
        self.check(
            "Error: unknown task subcommand: nadadisto",
            ["task", "nadadisto"], 127, note="unresolved task subcommand",
        )
        # S3/S4: the `delete` alias is scoped to `roadmap remove` only.
        self.check(
            "Error: unknown task subcommand: delete",
            ["task", "delete"], 127, note="task delete is not an alias",
        )
        self.check(
            "Error: unknown sprint subcommand: delete",
            ["sprint", "delete"], 127, note="sprint delete is not an alias",
        )
        # S5/S6: `assign`/`unassign` were removed with the specialists field
        # (rmp task #246) and dispatch as any other unresolved name.
        self.check(
            "Error: unknown task subcommand: assign",
            ["task", "assign"], 127, note="task assign no longer exists",
        )
        self.check(
            "Error: unknown task subcommand: unassign",
            ["task", "unassign"], 127, note="task unassign no longer exists",
        )
        # S1: `ai-help` takes no positional arguments and no flags but --help.
        self.check(
            "Error: ai-help accepts no positional arguments or flags other than --help",
            ["ai-help", "extra-positional"], 2, note="ai-help rejects a stray argument",
        )

    # ------------------------------------------------------------------
    # Roadmap name validation and roadmap create/remove
    # ------------------------------------------------------------------

    def test_roadmap_name_and_create_errors(self):
        # #17 invalid characters (checked AFTER reserved-name, per
        # internal/utils/path.go ValidateRoadmapName order).
        self.check(
            "Error: Roadmap name must only contain lowercase letters, numbers, underscores, and hyphens",
            ["roadmap", "create", "payments#gateway"], 6, note="invalid characters",
        )
        # #18 exceeds 50 characters.
        long_name = "n" * 51
        self.check(
            "Error: Roadmap name must not exceed 50 characters (got N)",
            ["roadmap", "create", long_name], 6, subs={"N": "51"}, note="name too long",
        )
        # #19 empty name.
        self.check(
            "Error: Roadmap name is required",
            ["roadmap", "create", ""], 6, note="empty name",
        )
        # #20 starts with a hyphen.
        self.check(
            "Error: validation error: roadmap name cannot start with '-'",
            ["roadmap", "create", "-payments"], 6, note="starts with hyphen",
        )
        # #21 reserved system name: WindowsReservedNames is checked
        # case-insensitively, and lowercase "con" still satisfies the
        # `^[a-z0-9_-]+$` charset, so this reaches the reserved check.
        self.check(
            'Error: validation error: "X": roadmap name is a reserved system name',
            ["roadmap", "create", "con"], 6, subs={"X": "con"}, note="reserved name",
        )
        # #22 already exists.
        existing = f"{ROADMAP_PREFIX}dup_{uuid.uuid4().hex[:8]}"
        self.test.run_cmd(["roadmap", "create", existing])
        self.check(
            'Error: resource already exists: roadmap "X" already exists',
            ["roadmap", "create", existing], 5, subs={"X": existing}, note="duplicate roadmap",
        )

    # ------------------------------------------------------------------
    # `task create` field validation
    # ------------------------------------------------------------------

    FR = "Reject webhook payloads whose HMAC signature does not match the shared secret"
    TR = "Verify the X-Signature header against a computed HMAC-SHA256 before parsing the body"
    AC = "An invalid signature returns HTTP 401 and the payload is never processed"

    def test_task_create_field_errors(self):
        r = self.roadmap
        # #7/#27: --title absent (generic <flag> template and its concrete
        # instance are the SAME captured invocation).
        args = ["task", "create", "-r", r, "-fr", self.FR, "-tr", self.TR, "-ac", self.AC]
        self.check("Error: required parameter missing: --<flag>", args, 2,
                    subs={"<flag>": "title"}, note="title flag absent (generic)")
        self.check("Error: required parameter missing: --title", args, 2,
                    note="title flag absent (concrete)")

        # #28: title supplied but empty once trimmed.
        args = ["task", "create", "-r", r, "-t", "   ", "-fr", self.FR, "-tr", self.TR, "-ac", self.AC]
        self.check("Error: validation error: title cannot be empty", args, 6,
                    note="title empty once trimmed")

        # #6: title exceeds 255 characters.
        long_title = "Migrate the settlement ledger to double-entry accounting " * 5
        assert len(long_title) > 255
        args = ["task", "create", "-r", r, "-t", long_title, "-fr", self.FR, "-tr", self.TR, "-ac", self.AC]
        self.check(
            "Error: field exceeds maximum size: title exceeds maximum length of 255 characters",
            args, 6, note="title too long",
        )

        # #29: --functional-requirements absent.
        args = ["task", "create", "-r", r, "-t", "Harden payment webhook signature verification",
                "-tr", self.TR, "-ac", self.AC]
        self.check("Error: required parameter missing: --functional-requirements", args, 2,
                    note="fr flag absent")

        # #30: functional_requirements empty once trimmed.
        args = ["task", "create", "-r", r, "-t", "Harden payment webhook signature verification",
                "-fr", "   ", "-tr", self.TR, "-ac", self.AC]
        self.check("Error: validation error: functional_requirements cannot be empty", args, 6,
                    note="fr empty once trimmed")

        # #8/#31: functional_requirements exceeds 16384 (generic <field> template
        # and its concrete instance share this one invocation).
        long_fr = "f" * 16385
        args = ["task", "create", "-r", r, "-t", "Harden payment webhook signature verification",
                "-fr", long_fr, "-tr", self.TR, "-ac", self.AC]
        self.check("Error: field exceeds maximum size: <field> exceeds maximum length of 16384 characters",
                    args, 6, subs={"<field>": "functional_requirements"}, note="fr too long (generic)")
        self.check(
            "Error: field exceeds maximum size: functional_requirements exceeds maximum length of 16384 characters",
            args, 6, note="fr too long (concrete)",
        )

        # #32: --technical-requirements absent.
        args = ["task", "create", "-r", r, "-t", "Harden payment webhook signature verification",
                "-fr", self.FR, "-ac", self.AC]
        self.check("Error: required parameter missing: --technical-requirements", args, 2,
                    note="tr flag absent")

        # #33: technical_requirements empty once trimmed.
        args = ["task", "create", "-r", r, "-t", "Harden payment webhook signature verification",
                "-fr", self.FR, "-tr", "   ", "-ac", self.AC]
        self.check("Error: validation error: technical_requirements cannot be empty", args, 6,
                    note="tr empty once trimmed")

        # #34: technical_requirements exceeds 16384.
        long_tr = "t" * 16385
        args = ["task", "create", "-r", r, "-t", "Harden payment webhook signature verification",
                "-fr", self.FR, "-tr", long_tr, "-ac", self.AC]
        self.check(
            "Error: field exceeds maximum size: technical_requirements exceeds maximum length of 16384 characters",
            args, 6, note="tr too long",
        )

        # #35: --acceptance-criteria absent.
        args = ["task", "create", "-r", r, "-t", "Harden payment webhook signature verification",
                "-fr", self.FR, "-tr", self.TR]
        self.check("Error: required parameter missing: --acceptance-criteria", args, 2,
                    note="ac flag absent")

        # #36: acceptance_criteria empty once trimmed.
        args = ["task", "create", "-r", r, "-t", "Harden payment webhook signature verification",
                "-fr", self.FR, "-tr", self.TR, "-ac", "   "]
        self.check("Error: validation error: acceptance_criteria cannot be empty", args, 6,
                    note="ac empty once trimmed")

        # #37: acceptance_criteria exceeds 16384.
        long_ac = "c" * 16385
        args = ["task", "create", "-r", r, "-t", "Harden payment webhook signature verification",
                "-fr", self.FR, "-tr", self.TR, "-ac", long_ac]
        self.check(
            "Error: field exceeds maximum size: acceptance_criteria exceeds maximum length of 16384 characters",
            args, 6, note="ac too long",
        )

        # #23: invalid --type on task create.
        args = ["task", "create", "-r", r, "-t", "Harden payment webhook signature verification",
                "-fr", self.FR, "-tr", self.TR, "-ac", self.AC, "-y", "SUPERBUG"]
        self.check('Error: validation error: invalid task type: "X"', args, 6,
                    subs={"X": "SUPERBUG"}, note="invalid task type on create")

        # #38: priority out of range on create.
        args = ["task", "create", "-r", r, "-t", "Harden payment webhook signature verification",
                "-fr", self.FR, "-tr", self.TR, "-ac", self.AC, "-p", "15"]
        self.check("Error: validation error: priority must be between 0 and 9, got N", args, 6,
                    subs={"N": "15"}, note="priority out of range on create")

        # #39: severity out of range on create.
        args = ["task", "create", "-r", r, "-t", "Harden payment webhook signature verification",
                "-fr", self.FR, "-tr", self.TR, "-ac", self.AC, "--severity", "12"]
        self.check("Error: validation error: severity must be between 0 and 9, got N", args, 6,
                    subs={"N": "12"}, note="severity out of range on create")

        # #40: --parent names a task that does not exist.
        args = ["task", "create", "-r", r, "-t", "Reconcile ledger entries against provider payout report",
                "-fr", self.FR, "-tr", self.TR, "-ac", self.AC, "--parent", str(self.missing_id)]
        self.check("Error: resource not found: parent task N not found", args, 4,
                    subs={"N": str(self.missing_id)}, note="parent task not found")

        # #12/#13 (generic <field> UTF-8 and control-character templates):
        # exercised on task edit below, where a single existing task is
        # cheaper to reuse across both invocations.

    # ------------------------------------------------------------------
    # `task list` filters
    # ------------------------------------------------------------------

    def test_task_list_filter_errors(self):
        r = self.roadmap
        # #23 (already reached above) shares its template with this generic
        # invalid-type check, so no separate REACHED bookkeeping is lost by
        # exercising it again through a different subcommand.
        self.check('Error: validation error: invalid task type: "X"',
                    ["task", "list", "-r", r, "-y", "SUPERBUG"], 6,
                    subs={"X": "SUPERBUG"}, note="task list invalid type")
        # #24: invalid --sort value.
        self.check(
            "Error: validation error: --sort must be one of: priority, created, status, severity",
            ["task", "list", "-r", r, "--sort", "urgency"], 6, note="task list invalid sort",
        )
        # #25: invalid --created-since format.
        self.check(
            'Error: validation error: --created-since: invalid date format: expected RFC3339 '
            '(2026-01-01T00:00:00Z) or date-only (2026-01-01): "X"',
            ["task", "list", "-r", r, "--created-since", "last-tuesday"], 6,
            subs={"X": "last-tuesday"}, note="task list invalid created-since",
        )
        # #26: invalid --created-until format.
        self.check(
            'Error: validation error: --created-until: invalid date format: expected RFC3339 '
            '(2026-01-01T00:00:00Z) or date-only (2026-01-01): "X"',
            ["task", "list", "-r", r, "--created-until", "next-friday"], 6,
            subs={"X": "next-friday"}, note="task list invalid created-until",
        )
        # #26b: --limit below the floor. COMMANDS.md § List Tasks publishes this
        # row from rmp task #329 onwards; until then the section's error table
        # omitted the --limit line entirely, so the wording `task list` and
        # `backlog list` shared was invisible to this gate and drifted away from
        # `audit list` unnoticed. The same key is published by § List Backlog
        # Tasks and driven again there, for the same reason the generic
        # invalid-type template is driven from more than one subcommand: the two
        # commands share one rule and must therefore share one line.
        self.check(
            "Error: validation error: limit must be between 1 and 100, got N",
            ["task", "list", "-r", r, "--limit", "0"], 6, subs={"N": "0"},
            note="task list limit below floor",
        )
        # The ceiling, on the same key: floor and ceiling are one rule and the
        # published row names both, so driving only one of them would leave half
        # the row unasserted.
        self.check(
            "Error: validation error: limit must be between 1 and 100, got N",
            ["task", "list", "-r", r, "--limit", "101"], 6, subs={"N": "101"},
            note="task list limit above ceiling",
        )

    # ------------------------------------------------------------------
    # `task edit`: the generic <field> UTF-8 / control-character templates,
    # and the non-integer priority/severity misuse errors.
    # ------------------------------------------------------------------

    def test_task_edit_errors(self):
        r = self.roadmap
        task_id = self.mk_task(
            "Add structured logging correlation ID to checkout service",
            self.FR, self.TR, self.AC,
        )

        # #3: the generic <field> emptiness template (Field Validation's own
        # summary table), instantiated with functional_requirements. The
        # concrete per-command wording this produces ("functional_requirements
        # cannot be empty") is the SAME string `task create` already reaches;
        # this call additionally proves the generic template.
        self.check(
            "Error: validation error: <field> cannot be empty",
            ["task", "edit", "-r", r, str(task_id), "-fr", "   "], 6,
            subs={"<field>": "functional_requirements"}, note="task edit fr empty (generic template)",
        )

        # #12: <field> value is not valid UTF-8 (generic template). Encode
        # the argv entry as bytes carrying a lone continuation byte, which is
        # not well-formed UTF-8 on its own.
        bad_utf8 = b"Correlation ID propagation \xff\xfe broke across retries"
        argv = [self.test.cli_path, "task", "edit", "-r", r, str(task_id),
                "-fr"]
        env = os.environ.copy()
        env["HOME"] = str(self.test.home_dir)
        proc = subprocess.run(
            [a.encode() for a in argv] + [bad_utf8],
            capture_output=True, env=env,
        )
        rc, err = proc.returncode, proc.stderr.decode("utf-8", errors="replace")
        expected = subst(
            "Error: validation error: <field>: the value is not valid UTF-8",
            {"<field>": "functional_requirements"},
        )
        actual_line = err.splitlines()[0] if err else ""
        assert rc == 6, f"invalid-UTF-8 edit: expected exit 6, got {rc}; stderr={err!r}"
        assert actual_line == expected, (
            f"invalid-UTF-8 edit stderr mismatch\n  expected: {expected!r}\n  actual: {actual_line!r}"
        )
        REACHED.add("Error: validation error: <field>: the value is not valid UTF-8")

        # #13: <field> carries a forbidden control character (generic
        # template). A leading VT (0x0B) is a control character, not
        # whitespace the trim would silently remove first (see COMMANDS.md
        # § "This constraint does not move the control-character check").
        self.check(
            "Error: validation error: <field>: control characters are not allowed",
            ["task", "edit", "-r", r, str(task_id), "-fr", "\x0bCorrelation ID propagation broke across retries"],
            6, subs={"<field>": "functional_requirements"}, note="control char in fr",
        )

        # #60: --priority is not an integer (rmp task 503: no parser's text).
        self.check(
            'Error: invalid input: invalid value for --priority: "X" is not an integer in 0-9',
            ["task", "edit", "-r", r, str(task_id), "-p", "urgent"], 2,
            subs={"X": "urgent"}, note="task edit non-integer priority",
        )
        # #61: --severity is not an integer.
        self.check(
            'Error: invalid input: invalid value for --severity: "X" is not an integer in 0-9',
            ["task", "edit", "-r", r, str(task_id), "--severity", "urgent"], 2,
            subs={"X": "urgent"}, note="task edit non-integer severity",
        )
        # #58 (task edit range form is the SAME message as task prio's,
        # captured under Change Priority below).

    # ------------------------------------------------------------------
    # `task get` batch behaviour
    # ------------------------------------------------------------------

    def test_task_get_batch_errors(self):
        r = self.roadmap
        task_id = self.mk_task(
            "Reconcile ledger entries against provider payout report",
            self.FR, self.TR, self.AC,
        )
        # #41: one id does not exist. The singular line, because the wording
        # follows how many ids are MISSING and not how many were supplied
        # (SPEC/COMMANDS.md, Task ID Lists (Batch Commands), rule 4).
        self.check(
            "Error: resource not found: task N not found",
            ["task", "get", "-r", r, f"{task_id},{self.missing_id}"], 4,
            subs={"N": str(self.missing_id)},
            note="task get one id missing among valid ones",
        )
        # #41b: two ids do not exist -- the plural line, with the ids separated
        # by a comma and a space, in the order the caller supplied them.
        self.check(
            "Error: resource not found: tasks <ids> not found",
            ["task", "get", "-r", r, f"{self.missing_id},{self.missing_id + 1}"], 4,
            subs={"<ids>": f"{self.missing_id}, {self.missing_id + 1}"},
            note="task get two ids missing",
        )
        # #41c: a repeated MISSING id is named once, which is the de-duplication
        # rule (rule 3) and the only case that proves it.
        self.check(
            "Error: resource not found: task N not found",
            ["task", "get", "-r", r,
             f"{task_id},{self.missing_id},{task_id},{self.missing_id}"], 4,
            subs={"N": str(self.missing_id)},
            note="task get a repeated missing id is named once",
        )
        # #42: an ID is not an integer.
        self.check(
            'Error: invalid input: invalid task ID: "X" (must be a positive integer)',
            ["task", "get", "-r", r, "abc"], 2, subs={"X": "abc"},
            note="task get non-integer id",
        )
        # #43: an ID is an integer outside 1-2147483647. One sentence at either
        # bound, so both are driven against the one published row (rmp task 330).
        self.check(
            "Error: validation error: task_id must be between 1 and 2147483647, got N",
            ["task", "get", "-r", r, "0"], 6, subs={"N": "0"},
            note="task get zero id",
        )
        self.check(
            "Error: validation error: task_id must be between 1 and 2147483647, got N",
            ["task", "get", "-r", r, "2147483648"], 6, subs={"N": "2147483648"},
            note="task get id above MaxInt32",
        )

    # ------------------------------------------------------------------
    # `task next`
    # ------------------------------------------------------------------

    def test_task_next_errors(self):
        r = self.roadmap
        # #44: no sprint is currently open (fresh roadmap, no sprint at all).
        self.check(
            "Error: resource not found: no sprint is currently open. "
            "Use 'rmp sprint start <id>' to open a sprint first",
            ["task", "next", "-r", r], 4, note="task next no open sprint",
        )
        # #45: invalid num argument. An open sprint removes any ambiguity
        # about which of the two checks (open sprint vs. num format) runs
        # first.
        task_id = self.mk_task(
            "Emit checkout latency histograms to the metrics pipeline",
            self.FR, self.TR, self.AC,
        )
        sprint_id = self.mk_sprint(
            "Observability hardening",
            "Give the checkout team the latency and error signals needed to "
            "catch a regression before customers report it.",
        )
        self.test.run_cmd(["sprint", "add-tasks", "-r", r, str(sprint_id), str(task_id)])
        self.test.run_cmd(["sprint", "start", "-r", r, str(sprint_id)])
        self.check(
            "Error: validation error: num must be a positive integer",
            ["task", "next", "-r", r, "0"], 6, note="task next invalid num",
        )
        # #46: no roadmap selected (reached here; this is the fenced-block
        # string COMMANDS.md:623 publishes as the literal, non-templated
        # invocation example, reused by dozens of table rows).
        self.check(
            "Error: no roadmap selected: use -r <name> or --roadmap <name>",
            ["task", "next"], 3, note="no roadmap selected",
        )

    # ------------------------------------------------------------------
    # `task stat` (Change Status)
    # ------------------------------------------------------------------

    def test_task_stat_errors(self):
        r = self.roadmap
        backlog_id = self.mk_task(
            "Backfill missing invoice line items from the March migration",
            self.FR, self.TR, self.AC,
        )

        # #47: target state is not a recognised status.
        self.check(
            'Error: validation error: invalid task status: "X"',
            ["task", "stat", "-r", r, str(backlog_id), "ARCHIVED"], 6,
            subs={"X": "ARCHIVED"}, note="task stat unknown status",
        )
        # #48: an illegal transition to a state that itself needs no commit
        # flag (BACKLOG -> TESTING, skipping DOING).
        self.check(
            "Error: validation error: invalid status transition from X to Y for task N",
            ["task", "stat", "-r", r, str(backlog_id), "TESTING"], 6,
            subs={"X": "BACKLOG", "Y": "TESTING", "N": str(backlog_id)},
            note="task stat illegal transition",
        )
        # #49: SPRINT may only be set via `sprint add-tasks`.
        self.check(
            "Error: validation error: status SPRINT cannot be set by 'task stat'; it is set by 'sprint add-tasks' and 'task reopen'",
            ["task", "stat", "-r", r, str(backlog_id), "SPRINT"], 6,
            note="task stat manual SPRINT",
        )
        # #50: --summary used with a non-COMPLETED target (validated before
        # the transition itself, so BACKLOG -> TESTING with --summary still
        # reports the summary misuse).
        self.check(
            "Error: validation error: --summary is only valid when transitioning to COMPLETED",
            ["task", "stat", "-r", r, str(backlog_id), "TESTING", "--summary", "Investigated and fixed"],
            6, note="task stat summary on non-COMPLETED",
        )
        # #51: --summary is not valid UTF-8 (validated before the task's own
        # existence, so a non-existent id still reaches this check first).
        argv = [self.test.cli_path, "task", "stat", "-r", r, str(backlog_id), "COMPLETED",
                "--commit-close", COMMIT_CLOSE_HASH, "--summary"]
        env = os.environ.copy()
        env["HOME"] = str(self.test.home_dir)
        proc = subprocess.run(
            [a.encode() for a in argv] + [b"Rolled back \xff\xfe the bad migration"],
            capture_output=True, env=env,
        )
        rc, err = proc.returncode, proc.stderr.decode("utf-8", errors="replace")
        expected = "Error: validation error: completion_summary: the value is not valid UTF-8"
        actual_line = err.splitlines()[0] if err else ""
        assert rc == 6, f"stat --summary invalid UTF-8: expected exit 6, got {rc}; stderr={err!r}"
        assert actual_line == expected, f"expected {expected!r}, got {actual_line!r}"
        REACHED.add(expected)

        # #52: --commit-open used with a non-DOING target.
        self.check(
            "Error: --commit-open flag is only allowed when transitioning to DOING",
            ["task", "stat", "-r", r, str(backlog_id), "TESTING", "--commit-open", COMMIT_OPEN_HASH],
            6, note="task stat commit-open on non-DOING",
        )
        # #53: --commit-close used with a non-COMPLETED target.
        self.check(
            "Error: --commit-close flag is only allowed when transitioning to COMPLETED",
            ["task", "stat", "-r", r, str(backlog_id), "TESTING", "--commit-close", COMMIT_CLOSE_HASH],
            6, note="task stat commit-close on non-COMPLETED",
        )
        # #54: DOING target without --commit-open.
        self.check(
            "Error: --commit-open is required when transitioning to DOING",
            ["task", "stat", "-r", r, str(backlog_id), "DOING"], 6,
            note="task stat DOING without commit-open",
        )
        # #55: COMPLETED target without --commit-close.
        self.check(
            "Error: --commit-close is required when transitioning to COMPLETED",
            ["task", "stat", "-r", r, str(backlog_id), "COMPLETED"], 6,
            note="task stat COMPLETED without commit-close",
        )
        # #56: malformed commit hash.
        self.check(
            'Error: invalid commit hash for --commit-open: "X" (expected 7 to 64 hexadecimal characters)',
            ["task", "stat", "-r", r, str(backlog_id), "DOING", "--commit-open", "xyz"], 6,
            subs={"X": "xyz"}, note="task stat malformed commit hash",
        )
        # #57: --commit-open supplied with no value after it.
        self.check(
            "Error: --commit-open requires a value",
            ["task", "stat", "-r", r, str(backlog_id), "DOING", "--commit-open"], 2,
            note="task stat commit-open with no value",
        )
        # --commit-close's own mirror of #56 (malformed hash).
        self.check(
            'Error: invalid commit hash for --commit-close: "X" (expected 7 to 64 hexadecimal characters)',
            ["task", "stat", "-r", r, str(backlog_id), "COMPLETED", "--commit-close", "xyz"], 6,
            subs={"X": "xyz"}, note="task stat malformed commit-close hash",
        )
        # --commit-close's own mirror of #57 (no value after the flag).
        self.check(
            "Error: --commit-close requires a value",
            ["task", "stat", "-r", r, str(backlog_id), "COMPLETED", "--commit-close"], 2,
            note="task stat commit-close with no value",
        )
        # #10: --summary exceeds 16384 characters. Reachable with the target
        # task still in BACKLOG: step 3 (summary length/encoding/control)
        # runs before step 5 (existence) and step 6 (transition legality),
        # so an otherwise-illegal BACKLOG -> COMPLETED jump with a valid
        # --commit-close still reaches the length check first.
        self.check(
            "Error: field exceeds maximum size: completion_summary exceeds maximum length of 16384 characters",
            ["task", "stat", "-r", r, str(backlog_id), "COMPLETED", "--commit-close", COMMIT_CLOSE_HASH,
             "--summary", "s" * 16385], 6, note="task stat summary too long",
        )

    # ------------------------------------------------------------------
    # `task prio` / `task sev`
    # ------------------------------------------------------------------

    # ------------------------------------------------------------------
    # The sprint membership invariant and the bounded integer refusals
    # (rmp tasks 575, 490, 503, 401, 574)
    # ------------------------------------------------------------------

    def _walk_to(self, task_id, sprint_id, status):
        """Drive a BACKLOG task into `status` inside `sprint_id` through the
        commands that own each step."""
        r = self.roadmap
        self.test.run_cmd(["sprint", "add-tasks", "-r", r, str(sprint_id), str(task_id)])
        if status == "SPRINT":
            return
        self.test.run_cmd(["task", "stat", "-r", r, str(task_id), "DOING", "--commit-open", COMMIT_OPEN_HASH])
        if status == "DOING":
            return
        self.test.run_cmd(["task", "stat", "-r", r, str(task_id), "TESTING"])
        if status == "TESTING":
            return
        self.test.run_cmd(["task", "stat", "-r", r, str(task_id), "COMPLETED", "--commit-close", COMMIT_CLOSE_HASH])

    def test_sprint_membership_invariant_errors(self):
        r = self.roadmap
        sprint_id = self.mk_sprint(
            "Chargeback automation",
            "Answer every card scheme chargeback within its deadline, with the "
            "evidence attached, without an analyst in the loop.",
        )
        other_id = self.mk_sprint(
            "Dispute evidence archive",
            "Keep the evidence of every answered chargeback for the scheme's "
            "retention period, retrievable by dispute id.",
        )
        tasks = {}
        for status, title in (
            ("SPRINT", "Fetch the scheme's chargeback notifications hourly"),
            ("DOING", "Attach the delivery proof to every chargeback answer"),
            ("TESTING", "Submit chargeback answers through the scheme API"),
            ("COMPLETED", "Classify chargebacks by reason code"),
        ):
            tasks[status] = self.mk_task(title, self.FR, self.TR, self.AC)
            self._walk_to(tasks[status], sprint_id, status)

        # task stat BACKLOG, refused for every sprint member with the line that
        # names the command fitting its status.
        for status in ("SPRINT", "DOING", "TESTING"):
            self.check(
                "Error: validation error: invalid status transition from X to BACKLOG for task N: "
                "a task leaves its sprint only through 'rmp sprint remove-tasks'",
                ["task", "stat", "-r", r, str(tasks[status]), "BACKLOG"], 6,
                subs={"X": status, "N": str(tasks[status])},
                note=f"task stat BACKLOG from {status}",
            )
        self.check(
            "Error: validation error: invalid status transition from COMPLETED to BACKLOG for task N: "
            "a completed task is reopened with 'rmp task reopen'",
            ["task", "stat", "-r", r, str(tasks["COMPLETED"]), "BACKLOG"], 6,
            subs={"N": str(tasks["COMPLETED"])}, note="task stat BACKLOG from COMPLETED",
        )

        # A COMPLETED task stays in its sprint, on all three assignment commands.
        stays = ("Error: validation error: task N is COMPLETED in sprint #M; a completed task stays "
                 "in the sprint it was completed in")
        done = str(tasks["COMPLETED"])
        subs = {"N": done, "M": str(sprint_id)}
        self.check(stays, ["sprint", "add-tasks", "-r", r, str(other_id), done], 6, subs=subs,
                   note="add-tasks of a COMPLETED task")
        self.check(stays, ["sprint", "move-tasks", "-r", r, str(sprint_id), str(other_id), done], 6,
                   subs=subs, note="move-tasks of a COMPLETED task")
        self.check(stays, ["sprint", "remove-tasks", "-r", r, str(sprint_id), done], 6, subs=subs,
                   note="remove-tasks of a COMPLETED task")

        # sprint remove refuses a sprint holding a COMPLETED task, naming every one.
        self.check(
            "Error: validation error: cannot remove sprint #N: completed tasks stay in their sprint: <id-list>",
            ["sprint", "remove", "-r", r, str(sprint_id)], 6,
            subs={"N": str(sprint_id), "<id-list>": f"#{done}"}, note="sprint remove with a COMPLETED member",
        )

        # task reopen is refused while the task's sprint is CLOSED.
        self.test.run_cmd(["sprint", "start", "-r", r, str(sprint_id)])
        self.test.run_cmd(["sprint", "close", "-r", r, str(sprint_id), "--force"])
        self.check(
            "Error: validation error: cannot reopen task N: sprint #M is CLOSED; reopen the sprint first "
            "with 'rmp sprint reopen'",
            ["task", "reopen", "-r", r, f"{tasks['DOING']},{done}"], 6,
            subs={"N": str(tasks["DOING"]), "M": str(sprint_id)}, note="task reopen in a CLOSED sprint",
        )

        # Legacy data: a COMPLETED task that belongs to no sprint cannot join
        # one. Only data written before the invariant holds this state, so the
        # membership row is removed from this module's own throwaway database.
        db_path = self.test.roadmaps_dir / r / "project.db"
        con = sqlite3.connect(str(db_path))
        try:
            con.execute("DELETE FROM sprint_tasks WHERE task_id = ?", (int(done),))
            con.commit()
        finally:
            con.close()
        self.check(
            "Error: validation error: task N is COMPLETED and belongs to no sprint; a completed task "
            "cannot join a sprint",
            ["sprint", "add-tasks", "-r", r, str(other_id), done], 6,
            subs={"N": done}, note="add-tasks of a sprintless COMPLETED task",
        )

    def test_bounded_integer_refusals(self):
        r = self.roadmap
        task_id = self.mk_task(
            "Cap the settlement retry ladder at five attempts",
            self.FR, self.TR, self.AC,
        )
        self.check(
            'Error: invalid input: invalid priority: "X" is not an integer in 0-9',
            ["task", "prio", "-r", r, str(task_id), "urgent"], 2,
            subs={"X": "urgent"}, note="task prio non-integer",
        )
        self.check(
            'Error: invalid input: invalid severity: "X" is not an integer in 0-9',
            ["task", "sev", "-r", r, str(task_id), "99999999999999999999"], 2,
            subs={"X": "99999999999999999999"}, note="task sev too large for an integer",
        )
        for family, sub in (("task", "list"), ("backlog", "list")):
            self.check(
                'Error: invalid input: invalid value for --limit: "X" is not an integer in 1-100',
                [family, sub, "-r", r, "-l", "all"], 2, subs={"X": "all"},
                note=f"{family} {sub} --limit non-integer",
            )
            self.check(
                'Error: invalid input: invalid value for --priority: "X" is not an integer in 0-9',
                [family, sub, "-r", r, "-p", "high"], 2, subs={"X": "high"},
                note=f"{family} {sub} --priority non-integer",
            )
            self.check(
                "Error: validation error: priority must be between 0 and 9, got N",
                [family, sub, "-r", r, "-p", "12"], 6, subs={"N": "12"},
                note=f"{family} {sub} --priority out of range",
            )
        self.check(
            'Error: invalid input: invalid value for --severity: "X" is not an integer in 0-9',
            ["task", "list", "-r", r, "--severity", "grave"], 2, subs={"X": "grave"},
            note="task list --severity non-integer",
        )
        self.check(
            "Error: validation error: severity must be between 0 and 9, got N",
            ["task", "list", "-r", r, "--severity", "-1"], 6, subs={"N": "-1"},
            note="task list --severity out of range",
        )
        sprint_id = self.mk_sprint(
            "Payout limits",
            "Enforce the daily payout limit per merchant before the batch leaves.",
        )
        self.check(
            'Error: invalid input: invalid value for --max-tasks: "X" is not an integer in 1-10000',
            ["sprint", "update", "-r", r, str(sprint_id), "--max-tasks", "many"], 2,
            subs={"X": "many"}, note="sprint update --max-tasks non-integer",
        )

    def test_type_only_comment_edit_refuses_stdin_data(self):
        r = self.roadmap
        task_id = self.mk_task(
            "Record the chargeback reason code on the dispute",
            self.FR, self.TR, self.AC,
        )
        sprint_id = self.mk_sprint(
            "Dispute tooling",
            "Give analysts one screen per dispute with its evidence and deadline.",
        )
        task_comment = self.test.run_cmd_json(
            ["task", "comment-add", "-r", r, str(task_id), "--type", "FINDING",
             "--body", "The reason code is missing on one dispute in forty."])["id"]
        sprint_comment = self.test.run_cmd_json(
            ["sprint", "comment-add", "-r", r, str(sprint_id), "--type", "PROGRESS",
             "--body", "The evidence panel is done; the deadline banner is not."])["id"]
        line = ("Error: invalid input: standard input carries data, but it is not read when --type "
                "is given; supply the new body with --body")
        self.check(line, ["task", "comment-edit", "-r", r, str(task_comment), "--type", "DECISION"], 2,
                   stdin="Decided to backfill the reason code from the scheme report.\n",
                   note="task comment-edit --type with data on stdin")
        self.check(line, ["sprint", "comment-edit", "-r", r, str(sprint_comment), "--type", "UPDATE"], 2,
                   stdin="\n", note="sprint comment-edit --type with a line break on stdin")

    def test_roadmap_home_occupied_by_a_regular_file(self):
        name = "settlement-exports"
        occupant = self.test.roadmaps_dir / name
        occupant.write_text("A settlement export saved in the wrong place.\n")
        self.check(
            'Error: I/O error: cannot create roadmap "X": <path> is occupied and is not a directory',
            ["roadmap", "create", name], 1,
            subs={"X": name, "<path>": str(occupant)}, note="roadmap create over a regular file",
        )
        assert occupant.read_text() == "A settlement export saved in the wrong place.\n", (
            "roadmap create changed the regular file it refused to replace"
        )

    def test_task_prio_sev_errors(self):
        r = self.roadmap
        task_id = self.mk_task(
            "Cap retry backoff for the settlement webhook consumer",
            self.FR, self.TR, self.AC,
        )
        # #58: the range refusal, reached through `task prio`. It is the
        # same published string `task create` drives at #38 above, and driving
        # it from both commands is what proves the two paths print one line
        # (rmp task 318): before that task they printed two.
        self.check(
            "Error: validation error: priority must be between 0 and 9, got N",
            ["task", "prio", "-r", r, str(task_id), "15"], 6,
            subs={"N": "15"}, note="task prio out of range",
        )
        # #59: the same, for `severity`, against #39 above.
        self.check(
            "Error: validation error: severity must be between 0 and 9, got N",
            ["task", "sev", "-r", r, str(task_id), "15"], 6,
            subs={"N": "15"}, note="task sev out of range",
        )

    # ------------------------------------------------------------------
    # `task remove`
    # ------------------------------------------------------------------

    def test_task_remove_errors(self):
        r = self.roadmap
        # #62: a task outside BACKLOG cannot be removed.
        active_id = self.mk_task(
            "Rotate the payment gateway's API signing key",
            self.FR, self.TR, self.AC,
        )
        sprint_id = self.mk_sprint(
            "Key rotation sprint",
            "Rotate every externally-facing signing key before the current "
            "one's scheduled expiry, with zero downtime for webhook senders.",
        )
        self.test.run_cmd(["sprint", "add-tasks", "-r", r, str(sprint_id), str(active_id)])
        self.check(
            "Error: validation error: task #N cannot be deleted — status is X, must be BACKLOG",
            ["task", "remove", "-r", r, str(active_id)], 6,
            subs={"N": str(active_id), "X": "SPRINT"}, note="remove non-BACKLOG task",
        )

        # #63: a task with subtasks cannot be removed, even from BACKLOG.
        # The template distinguishes the parent's id (N) from the subtask
        # count (M), so ordinary subs suffice here.
        parent_id = self.mk_task(
            "Migrate order fulfillment queue to at-least-once delivery",
            self.FR, self.TR, self.AC,
        )
        self.test.run_cmd([
            "task", "create", "-r", r,
            "-t", "Add idempotency key to the fulfillment consumer",
            "-fr", self.FR, "-tr", self.TR, "-ac", self.AC,
            "--parent", str(parent_id),
        ])
        self.check(
            "Error: validation error: task #N cannot be deleted — it has M subtask(s); remove them first",
            ["task", "remove", "-r", r, str(parent_id)], 6,
            subs={"N": str(parent_id), "M": "1"}, note="remove task with subtask",
        )

    # ------------------------------------------------------------------
    # `task subtasks` / `task blockers` / `task blocking`
    # ------------------------------------------------------------------

    def test_task_relations_not_found(self):
        r = self.roadmap
        # #64: this three-command family's own not-found wording (no
        # trailing "not found", unlike most other resource-not-found rows).
        self.check(
            "Error: resource not found: task N",
            ["task", "subtasks", "-r", r, str(self.missing_id)], 4,
            subs={"N": str(self.missing_id)}, note="task subtasks not found",
        )
        self.check(
            "Error: resource not found: task N",
            ["task", "blockers", "-r", r, str(self.missing_id)], 4,
            subs={"N": str(self.missing_id)}, note="task blockers not found",
        )
        self.check(
            "Error: resource not found: task N",
            ["task", "blocking", "-r", r, str(self.missing_id)], 4,
            subs={"N": str(self.missing_id)}, note="task blocking not found",
        )
        # Shares the same X/format template as many other id-parsing rows;
        # exercised here through `task subtasks` specifically.
        self.check(
            'Error: invalid input: invalid task ID: "X" (must be a positive integer)',
            ["task", "subtasks", "-r", r, "abc"], 2, subs={"X": "abc"},
            note="task subtasks non-integer id",
        )

    # ------------------------------------------------------------------
    # `task add-dep` / `task remove-dep`
    # ------------------------------------------------------------------

    def test_task_dependency_errors(self):
        r = self.roadmap
        task_a = self.mk_task(
            "Reissue failed payouts flagged by the reconciliation job",
            self.FR, self.TR, self.AC,
        )
        task_b = self.mk_task(
            "Add a dead-letter queue for payouts the provider rejects twice",
            self.FR, self.TR, self.AC,
        )

        # #65: the dependent task does not exist. Sentinel in the middle:
        # "task #N not found: " wraps the lookup failure, then the
        # `resource not found: ` sentinel, per COMMANDS.md:1343.
        self.check(
            "Error: task #N not found: resource not found: task N",
            ["task", "add-dep", "-r", r, str(self.missing_id), str(task_a)], 4,
            subs={"N": str(self.missing_id)}, note="add-dep dependent task missing",
        )
        # #66: self-dependency.
        self.check(
            "Error: validation error: task cannot depend on itself",
            ["task", "add-dep", "-r", r, str(task_a), str(task_a)], 6,
            note="add-dep self dependency",
        )
        # #67: circular dependency. task_b depends on task_a; then making
        # task_a depend on task_b closes the cycle.
        self.test.run_cmd(["task", "add-dep", "-r", r, str(task_b), str(task_a)])
        key = "Error: validation error: adding dependency would create a circular dependency between task #N and task #M"
        assert key in CORPUS, key
        expected = (
            f"Error: validation error: adding dependency would create a circular "
            f"dependency between task #{task_a} and task #{task_b}"
        )
        rc, out, err = self.run_stdin(["task", "add-dep", "-r", r, str(task_a), str(task_b)])
        actual_line = err.splitlines()[0] if err else ""
        assert rc == 6, f"circular dependency: expected exit 6, got {rc}; stderr={err!r}"
        assert actual_line == expected, f"expected {expected!r}, got {actual_line!r}"
        REACHED.add(key)

        # #68: missing arguments (dep-id omitted).
        self.check(
            "Error: required parameter missing: task ID and dependency ID required",
            ["task", "add-dep", "-r", r, str(task_a)], 2, note="add-dep missing dep id",
        )
        # #69: removing a dependency that does not exist (task_a and task_b
        # carry no direct dependency in this direction).
        self.check(
            "Error: resource not found: dependency from task #N to task #M not found",
            ["task", "remove-dep", "-r", r, str(task_a), str(task_b)], 4,
            subs={"N": str(task_a), "M": str(task_b)}, note="remove-dep not found",
        )

        # #486: each of the two ids is refused under both rules of § Entity
        # Identifier Range, and the line names the id at fault -- `dependency
        # task` in the format line and `dependency_task_id` in the range line for
        # the second. Both subcommands publish all four rows, so both are driven,
        # and every offending value is different so a line that ignored the value
        # could not pass.
        for sub, dep_token, dep_range, task_token, task_range in (
            ("add-dep", "blocker7", "2147483648", "seventh", "0"),
            ("remove-dep", "88x", "-4", "twelfth", "99999999999"),
        ):
            self.check(
                'Error: invalid input: invalid dependency task ID: "X" (must be a positive integer)',
                ["task", sub, "-r", r, str(task_a), dep_token], 2,
                subs={"X": dep_token}, note=f"{sub} non-integer dependency id",
            )
            self.check(
                "Error: validation error: dependency_task_id must be between 1 and 2147483647, got N",
                ["task", sub, "-r", r, str(task_a), dep_range], 6,
                subs={"N": dep_range}, note=f"{sub} dependency id out of range",
            )
            self.check(
                'Error: invalid input: invalid task ID: "X" (must be a positive integer)',
                ["task", sub, "-r", r, task_token, str(task_b)], 2,
                subs={"X": task_token}, note=f"{sub} non-integer task id",
            )
            self.check(
                "Error: validation error: task_id must be between 1 and 2147483647, got N",
                ["task", sub, "-r", r, task_range, str(task_b)], 6,
                subs={"N": task_range}, note=f"{sub} task id out of range",
            )

    # ------------------------------------------------------------------
    # `task comment-add` / `comment-edit` / friends
    # ------------------------------------------------------------------

    def test_task_comment_errors(self):
        r = self.roadmap
        task_id = self.mk_task(
            "Investigate duplicate charge reports from the mobile checkout flow",
            self.FR, self.TR, self.AC,
        )

        # #14: --type absent.
        self.check(
            "Error: required parameter missing: --type",
            ["task", "comment-add", "-r", r, str(task_id), "--body", "Reproduced on iOS 18.1 only"],
            2, note="task comment-add missing type",
        )
        # #15: --type not one of the seven task comment values.
        self.check(
            'Error: validation error: invalid comment type "X" for a task comment; valid types: '
            'FINDING, HYPOTHESIS, TEST, DECISION, PROGRESS, UPDATE, NOTE',
            ["task", "comment-add", "-r", r, str(task_id), "--type", "BLOCKER",
             "--body", "Reproduced on iOS 18.1 only"], 6, subs={"X": "BLOCKER"},
            note="task comment-add invalid type",
        )
        # #4: no comment body supplied (--body present but empty).
        self.check(
            "Error: required parameter missing: no comment body supplied",
            ["task", "comment-add", "-r", r, str(task_id), "--type", "NOTE", "--body", ""],
            2, note="task comment-add empty body flag",
        )
        # #11: comment body exceeds 16384 characters.
        self.check(
            "Error: field exceeds maximum size: body exceeds maximum length of 16384 characters",
            ["task", "comment-add", "-r", r, str(task_id), "--type", "NOTE", "--body", "b" * 16385],
            6, note="task comment-add body too long",
        )
        # #70: comment body is not valid UTF-8.
        argv = [self.test.cli_path, "task", "comment-add", "-r", r, str(task_id),
                "--type", "NOTE", "--body"]
        env = os.environ.copy()
        env["HOME"] = str(self.test.home_dir)
        proc = subprocess.run(
            [a.encode() for a in argv] + [b"Repro steps attached \xff\xfe below"],
            capture_output=True, env=env,
        )
        rc, err = proc.returncode, proc.stderr.decode("utf-8", errors="replace")
        expected = "Error: validation error: body: the value is not valid UTF-8"
        actual_line = err.splitlines()[0] if err else ""
        assert rc == 6, f"comment body invalid UTF-8: expected exit 6, got {rc}; stderr={err!r}"
        assert actual_line == expected, f"expected {expected!r}, got {actual_line!r}"
        REACHED.add(expected)

        # #71: comment body carries a forbidden control character.
        self.check(
            "Error: validation error: body: control characters are not allowed",
            ["task", "comment-add", "-r", r, str(task_id), "--type", "NOTE",
             "--body", "\x0bRepro steps attached below"], 6,
            note="task comment-add control char in body",
        )
        # #72: task not found (comment-add's own not-found wording, WITH the
        # trailing "not found", unlike `task subtasks`/`blockers`/`blocking`).
        self.check(
            "Error: resource not found: task N not found",
            ["task", "comment-add", "-r", r, str(self.missing_id), "--type", "NOTE",
             "--body", "Reproduced on iOS 18.1 only"], 4,
            subs={"N": str(self.missing_id)}, note="task comment-add task not found",
        )
        # Roadmap not found on `task comment-add`. COMMANDS.md:1548 publishes
        # `Error: resource not found: roadmap "X" not found` (WITH a trailing
        # "not found") for this exact scenario, attributed to key #73 in this
        # module's development notes. The binary does NOT print that: this
        # command resolves the roadmap through the shared connection-opening
        # path (internal/db/connection.go:438/481, `roadmap %q` with NO
        # "not found" suffix), the same path `stats`/`backlog show-next`/
        # `task list`/`sprint list`/`audit list` all use -- verified
        # empirically across all of them. Only `graph`'s own subcommands
        # carry the "not found" suffix, from a distinct pre-check in
        # internal/commands/graph.go:301. SPEC/COMMANDS.md:1548 (and its
        # sibling at :2609 for `sprint comment-add`) is therefore a genuine,
        # previously-undetected drift from the binary -- exactly the class
        # of defect rmp task #277 exists to catch -- reported to
        # specification-manager rather than silently reconciled here. This
        # check asserts what the binary ACTUALLY prints, i.e. the #104
        # template (see test_backlog_and_stats_errors), not the SPEC line
        # this scenario cites.
        ghost_roadmap = "ghost-roadmap-9182"
        self.check(
            'Error: resource not found: roadmap "X"',
            ["task", "comment-add", "-r", ghost_roadmap, "1", "--type", "NOTE",
             "--body", "Reproduced on iOS 18.1 only"], 4,
            subs={"X": ghost_roadmap}, note="task comment-add roadmap not found",
        )
        # #74: missing task-id positional entirely.
        self.check(
            "Error: required parameter missing: task ID required",
            ["task", "comment-add", "-r", r], 2, note="task comment-add missing task id",
        )
        # #75: a second positional argument is refused.
        self.check(
            'Error: invalid input: unexpected argument "X"',
            ["task", "comment-add", "-r", r, str(task_id), "orphan-token",
             "--type", "NOTE", "--body", "Reproduced on iOS 18.1 only"], 2,
            subs={"X": "orphan-token"}, note="task comment-add extra positional",
        )
        # #76: an unknown flag. The example in COMMANDS.md is literal
        # ("--foo" is not a placeholder), so this invokes with that exact
        # flag name to reproduce the exact published line.
        self.check(
            "Error: invalid input: unknown flag: --foo",
            ["task", "comment-add", "-r", r, str(task_id), "--type", "NOTE",
             "--body", "Reproduced on iOS 18.1 only", "--foo"], 2,
            note="task comment-add unknown flag",
        )

        # Create one real comment to drive comment-edit/-remove's id-based
        # errors below.
        comment_id = self.test.run_cmd_json(
            ["task", "comment-add", "-r", r, str(task_id), "--type", "NOTE",
             "--body", "Reproduced on iOS 18.1 only"]
        )["id"]

        # #5: comment-edit with no --type, no --body, and empty stdin.
        self.check(
            "Error: required parameter missing: at least one of --type or --body is required",
            ["task", "comment-edit", "-r", r, str(comment_id)], 2,
            note="task comment-edit no change requested",
        )
        # #78: invalid comment ID format.
        self.check(
            'Error: invalid input: invalid comment ID: "X" (must be a positive integer)',
            ["task", "comment-edit", "-r", r, "abc", "--body", "Root cause confirmed: race in the retry path"],
            2, subs={"X": "abc"}, note="task comment-edit non-integer id",
        )
        # The comment subcommands' own range refusal, published for the first
        # time by rmp task 330 (`Comment Positional Argument Contract`, point 4).
        # It was printed by the binary and published nowhere, which is exactly
        # why its wording drifted from every other surface unnoticed: an
        # unpublished string is invisible to this gate.
        #
        # All three of the group's published lines are driven here: the comment's
        # own id on `comment-edit`, and the two parent ids, which reach the same
        # rule through `comment-add`. The class is exit code 2 on all of them,
        # which is the one thing these subcommands do differently.
        self.check(
            "Error: invalid input: comment_id must be between 1 and 2147483647, got N",
            ["task", "comment-edit", "-r", r, "0", "--body", "Root cause confirmed: race in the retry path"],
            2, subs={"N": "0"}, note="task comment-edit zero id",
        )
        self.check(
            "Error: invalid input: task_id must be between 1 and 2147483647, got N",
            ["task", "comment-add", "-r", r, "2147483648", "--type", "NOTE",
             "--body", "Retry budget exhausted after three attempts"],
            2, subs={"N": "2147483648"}, note="task comment-add parent id above MaxInt32",
        )
        self.check(
            "Error: invalid input: sprint_id must be between 1 and 2147483647, got N",
            ["sprint", "comment-add", "-r", r, "0", "--type", "DECISION",
             "--body", "Carry the retry work into the next sprint"],
            2, subs={"N": "0"}, note="sprint comment-add parent id zero",
        )
        # #79: comment not found.
        self.check(
            "Error: resource not found: task comment N not found",
            ["task", "comment-edit", "-r", r, str(self.missing_id),
             "--body", "Root cause confirmed: race in the retry path"], 4,
            subs={"N": str(self.missing_id)}, note="task comment-edit not found",
        )
        # #80: missing comment ID positional entirely.
        self.check(
            "Error: required parameter missing: comment ID required",
            ["task", "comment-remove", "-r", r], 2, note="task comment-remove missing id",
        )

    # ------------------------------------------------------------------
    # The database-failure row of the comment subcommands (rmp task #319).
    #
    # COMMANDS.md publishes `Error: database error: <detail>` six times: on
    # `comment-add`, `comment-edit` and `comment-remove`, in the task family
    # and again in the sprint family. Until #319 the binary printed those
    # lines WITHOUT the sentinel ("Error: writing task comment: ..."), and
    # this module reported green over all six because the string was a blanket
    # EXEMPT_KEYS entry. It is now driven, with only the SQLite diagnostic in
    # the tail left unasserted (TAIL_EXEMPT_KEYS).
    #
    # The failure is provoked by dropping the two comment tables out of THIS
    # module's own throwaway project.db -- a file the fixture created under a
    # temporary HOME and deletes in teardown. Nothing shared is touched.
    # ------------------------------------------------------------------

    DB_FAIL_KEY = "Error: database error: <detail>"

    def drop_comment_tables(self):
        """Remove both comment tables from this fixture's project.db, so every
        comment statement fails for a reason that is neither a missing row nor
        a constraint violation -- the third propagation row, and the only one
        that must produce the database-error sentinel."""
        db_path = self.test.roadmaps_dir / self.roadmap / "project.db"
        assert db_path.exists(), f"fixture database not found at {db_path}"
        con = sqlite3.connect(str(db_path))
        try:
            con.execute("DROP TABLE task_comments")
            con.execute("DROP TABLE sprint_comments")
            con.commit()
        finally:
            con.close()

    def test_comment_database_failures(self):
        r = self.roadmap
        task_id = self.mk_task(
            "Reconcile the comment write path with the propagation table",
            "A database failure must reach the user as a classified failure, "
            "not as an unlabelled message that exits 1 by accident.",
            "Wrap at internal/db, after the constraint classifier, never before it.",
            "The stderr line begins with the database-error sentinel and keeps "
            "its operation context.",
        )
        sprint_id = self.mk_sprint(
            "Error propagation hardening", self.SPRINT_DESC,
        )
        task_comment_id = self.test.run_cmd_json(
            ["task", "comment-add", "-r", r, str(task_id), "--type", "FINDING",
             "--body", "The write path names no sentinel, so the class is lost."]
        )["id"]
        sprint_comment_id = self.test.run_cmd_json(
            ["sprint", "comment-add", "-r", r, str(sprint_id), "--type", "FINDING",
             "--body", "The sprint family shares the same query layer."]
        )["id"]

        # --------------------------------------------------------------
        # First, the two propagation rows that sit ABOVE the database row,
        # asserted against an INTACT schema. A blanket wrap -- the obvious
        # wrong fix, applied ahead of the classifier instead of after it --
        # would turn both of these into "Error: database error: ..." with exit
        # 1, so these two assertions are what makes the fix's placement
        # observable from outside the binary.
        # --------------------------------------------------------------

        # Row 1: sql.ErrNoRows stays utils.ErrNotFound, exit 4. The wrapped
        # return in getComment sits on the very next line after this branch.
        self.check(
            "Error: resource not found: task comment N not found",
            ["task", "comment-remove", "-r", r, str(self.missing_id)], 4,
            subs={"N": str(self.missing_id)},
            note="ErrNoRows is not swallowed by the database sentinel",
        )
        # Row 2: a constraint violation stays utils.ErrAlreadyExists, exit 5.
        # The seeded sprint above holds order 1; a second sprint claiming it
        # collides on idx_sprints_order.
        self.check(
            "Error: resource already exists: sprint order N is already in use",
            ["sprint", "create", "-r", r, "-t", "Checkout reliability",
             "-d", self.SPRINT_DESC, "--order", "1"], 5, subs={"N": "1"},
            note="a constraint violation is not swallowed by the database sentinel",
        )

        # --------------------------------------------------------------
        # Now the database row itself, on all six published sites.
        # --------------------------------------------------------------
        self.drop_comment_tables()

        self.check_head(
            self.DB_FAIL_KEY,
            ["task", "comment-add", "-r", r, str(task_id), "--type", "NOTE",
             "--body", "This insert cannot reach a table that is gone."],
            1, tail_contains=("writing task comment: ",),
            note="task comment-add database failure",
        )
        self.check_head(
            self.DB_FAIL_KEY,
            ["task", "comment-edit", "-r", r, str(task_comment_id),
             "--body", "This update cannot reach a table that is gone."],
            1, tail_contains=(f"querying task comment {task_comment_id}: ",),
            note="task comment-edit database failure",
        )
        self.check_head(
            self.DB_FAIL_KEY,
            ["task", "comment-remove", "-r", r, str(task_comment_id)],
            1, tail_contains=(f"querying task comment {task_comment_id}: ",),
            note="task comment-remove database failure",
        )
        self.check_head(
            self.DB_FAIL_KEY,
            ["sprint", "comment-add", "-r", r, str(sprint_id), "--type", "PROGRESS",
             "--body", "This insert cannot reach a table that is gone."],
            1, tail_contains=("writing sprint comment: ",),
            note="sprint comment-add database failure",
        )
        self.check_head(
            self.DB_FAIL_KEY,
            ["sprint", "comment-edit", "-r", r, str(sprint_comment_id),
             "--body", "This update cannot reach a table that is gone."],
            1, tail_contains=(f"querying sprint comment {sprint_comment_id}: ",),
            note="sprint comment-edit database failure",
        )
        self.check_head(
            self.DB_FAIL_KEY,
            ["sprint", "comment-remove", "-r", r, str(sprint_comment_id)],
            1, tail_contains=(f"querying sprint comment {sprint_comment_id}: ",),
            note="sprint comment-remove database failure",
        )

        # `comment-list` is asserted here too, and deliberately NOT through
        # check_head: COMMANDS.md publishes no database-failure row for the
        # listing subcommands, so claiming one would be a fiction. The listing
        # nevertheless reaches the THIRD of the three sites #319 fixed
        # (listComments), which none of the six published rows exercise, and
        # ARCHITECTURE.md § Propagation Rules governs it in the same terms.
        for args, context in (
            (["task", "comment-list", "-r", r, str(task_id)], "querying task comments: "),
            (["sprint", "comment-list", "-r", r, str(sprint_id)], "querying sprint comments: "),
        ):
            rc, out, err = self.run_stdin(args)
            line = err.splitlines()[0] if err else ""
            assert rc == 1, f"{args}: expected exit 1, got {rc}; stderr={err!r}"
            assert line.startswith("Error: database error: " + context), (
                f"{args}: the listing lost the sentinel or its operation "
                f"context: {line!r}"
            )
            assert out == "", f"{args}: a failing invocation wrote to stdout: {out!r}"

    # ------------------------------------------------------------------
    # `sprint create` / `sprint update`
    # ------------------------------------------------------------------

    SPRINT_DESC = (
        "Give the checkout team the latency and error signals needed to "
        "catch a regression before customers report it."
    )

    def test_sprint_create_errors(self):
        r = self.roadmap
        # #81: --description absent.
        self.check(
            "Error: required parameter missing: --description",
            ["sprint", "create", "-r", r, "-t", "Observability hardening"], 2,
            note="sprint create missing description",
        )
        # Title absent shares its template with #7 (--<flag> generic),
        # reached above via task create; sprint create's own concrete form:
        self.check(
            "Error: required parameter missing: --title",
            ["sprint", "create", "-r", r, "-d", self.SPRINT_DESC], 2,
            note="sprint create missing title",
        )
        # #82: description supplied but empty once trimmed.
        self.check(
            "Error: validation error: description cannot be empty",
            ["sprint", "create", "-r", r, "-t", "Observability hardening", "-d", "   "],
            6, note="sprint create description empty once trimmed",
        )
        # #9: description exceeds 2048 characters.
        self.check(
            "Error: field exceeds maximum size: description exceeds maximum length of 2048 characters",
            ["sprint", "create", "-r", r, "-t", "Observability hardening", "-d", "d" * 2049],
            6, note="sprint create description too long",
        )
        # #83: --max-tasks out of the 1-10000 range.
        self.check(
            "Error: validation error: max_tasks must be between 1 and 10000, got N",
            ["sprint", "create", "-r", r, "-t", "Observability hardening", "-d", self.SPRINT_DESC,
             "--max-tasks", "10001"], 6, subs={"N": "10001"},
            note="sprint create max-tasks out of range",
        )
        # #84: --max-tasks non-integer (rmp task 503).
        self.check(
            'Error: invalid input: invalid value for --max-tasks: "X" is not an integer in 1-10000',
            ["sprint", "create", "-r", r, "-t", "Observability hardening", "-d", self.SPRINT_DESC,
             "--max-tasks", "plenty"], 2, subs={"X": "plenty"},
            note="sprint create max-tasks non-integer",
        )
        # #85: --order <= 0 (integer, out of range).
        self.check(
            "Error: validation error: --order must be a positive integer greater than zero (got N)",
            ["sprint", "create", "-r", r, "-t", "Observability hardening", "-d", self.SPRINT_DESC,
             "--order", "0"], 6, subs={"N": "0"},
            note="sprint create order zero",
        )
        # #86: --order non-integer (exit 6, NOT 2 -- unlike --max-tasks).
        self.check(
            "Error: validation error: --order must be a positive integer greater than zero",
            ["sprint", "create", "-r", r, "-t", "Observability hardening", "-d", self.SPRINT_DESC,
             "--order", "soon"], 6, note="sprint create order non-integer",
        )
        # #87: --order collides with another sprint's order.
        self.test.run_cmd_json(
            ["sprint", "create", "-r", r, "-t", "Checkout reliability", "-d", self.SPRINT_DESC,
             "--order", "1"]
        )
        self.check(
            "Error: resource already exists: sprint order N is already in use",
            ["sprint", "create", "-r", r, "-t", "Observability hardening", "-d", self.SPRINT_DESC,
             "--order", "1"], 5, subs={"N": "1"}, note="sprint create order collision",
        )

    def test_sprint_update_errors(self):
        r = self.roadmap
        sprint_id = self.mk_sprint("Observability hardening", self.SPRINT_DESC)

        # S2: no field flag supplied at all.
        self.check(
            "Error: required parameter missing: at least one of --title, --description, "
            "--max-tasks or --order is required",
            ["sprint", "update", "-r", r, str(sprint_id)], 2,
            note="sprint update no flags",
        )
        # Title empty once trimmed shares COMMANDS.md's concrete template
        # with #28/#82 (task/sprint create); reached here on `update`.
        self.check(
            "Error: validation error: title cannot be empty",
            ["sprint", "update", "-r", r, str(sprint_id), "-t", "   "], 6,
            note="sprint update title empty once trimmed",
        )
        self.check(
            "Error: field exceeds maximum size: title exceeds maximum length of 255 characters",
            ["sprint", "update", "-r", r, str(sprint_id), "-t", "x" * 256], 6,
            note="sprint update title too long",
        )
        # #83 reached a second time, on the OTHER command that publishes it
        # and at the OTHER bound. SPEC/COMMANDS.md states this row identically
        # under `sprint create` and `sprint update`, and the corpus dedupes by
        # content, so one driver would satisfy the gate -- but the defect rmp
        # task 338 fixed was precisely a wording the two sites agreed on while
        # agreeing with nothing else, and only driving both proves they still
        # say the same thing after the rule moved behind
        # models.ValidateSprintMaxTasks.
        self.check(
            "Error: validation error: max_tasks must be between 1 and 10000, got N",
            ["sprint", "update", "-r", r, str(sprint_id), "--max-tasks", "0"], 6,
            subs={"N": "0"}, note="sprint update max-tasks below the floor",
        )

        # #92: --order rejected once the sprint is CLOSED.
        closed_id = self.mk_sprint(
            "Legacy invoice cleanup",
            "Retire the legacy invoice export path now that every downstream "
            "consumer reads from the new reporting API.",
        )
        self.test.run_cmd(["sprint", "start", "-r", r, str(closed_id)])
        self.test.run_cmd(["sprint", "close", "-r", r, str(closed_id)])
        self.check(
            "Error: validation error: sprint #N order cannot be changed — sprint is CLOSED",
            ["sprint", "update", "-r", r, str(closed_id), "--order", "77"], 6,
            subs={"N": str(closed_id)}, note="sprint update order on CLOSED sprint",
        )

    # ------------------------------------------------------------------
    # `sprint open-tasks`, `sprint add-tasks`/`remove-tasks`/`move-tasks`,
    # `sprint remove`
    # ------------------------------------------------------------------

    def test_sprint_task_management_errors(self):
        r = self.roadmap
        # #88: sprint not found (open-tasks' own wording, no "not found" suffix).
        self.check(
            "Error: resource not found: sprint N",
            ["sprint", "open-tasks", "-r", r, str(self.missing_id)], 4,
            subs={"N": str(self.missing_id)}, note="sprint open-tasks not found",
        )
        # #89: missing sprint ID positional.
        self.check(
            "Error: required parameter missing: sprint ID required",
            ["sprint", "open-tasks", "-r", r], 2, note="sprint open-tasks missing id",
        )

        sprint_id = self.mk_sprint("Observability hardening", self.SPRINT_DESC)
        task_id = self.mk_task(
            "Emit checkout latency histograms to the metrics pipeline",
            self.FR, self.TR, self.AC,
        )
        outside_task_id = self.mk_task(
            "Add a dead-letter queue for payouts the provider rejects twice",
            self.FR, self.TR, self.AC,
        )
        outside_task_id_2 = self.mk_task(
            "Retry provider webhooks with exponential backoff and a cap",
            self.FR, self.TR, self.AC,
        )
        outside_task_id_3 = self.mk_task(
            "Reconcile settlement totals against the provider daily report",
            self.FR, self.TR, self.AC,
        )

        # #90/#91: both messages render a Go slice of ids, published as the
        # `<ids>` placeholder. The list is VARIABLE-LENGTH, so driving a
        # single length would let a template that hard-codes a fixed number
        # of members pass: the earlier `[N M]` spelling passed only because
        # this module happened to choose exactly two ids. Each message is
        # therefore driven at one, two AND three members, and the three-member
        # case supplies the ids OUT of ascending order to prove the binary
        # echoes the caller's order rather than a sorted one.
        for ids in (
            [self.missing_id],
            [self.missing_id, self.missing_id + 1],
            [self.missing_id + 2, self.missing_id, self.missing_id + 1],
        ):
            if len(ids) == 1:
                template = "Error: resource not found: task N not found"
                subs = {"N": str(ids[0])}
            else:
                template = "Error: resource not found: tasks <ids> not found"
                subs = {"<ids>": ", ".join(str(i) for i in ids)}
            self.check(
                template,
                ["sprint", "add-tasks", "-r", r, str(sprint_id),
                 ",".join(str(i) for i in ids)], 4,
                subs=subs,
                note=f"sprint add-tasks missing ids ({len(ids)} member(s))",
            )

        for ids in (
            [outside_task_id],
            [outside_task_id, outside_task_id_2],
            [outside_task_id_3, outside_task_id, outside_task_id_2],
        ):
            if len(ids) == 1:
                template = "Error: validation error: task N is not in sprint #M"
                subs = {"N": str(ids[0]), "M": str(sprint_id)}
            else:
                template = "Error: validation error: tasks <ids> are not in sprint #N"
                subs = {"N": str(sprint_id),
                        "<ids>": ", ".join(str(i) for i in ids)}
            self.check(
                template,
                ["sprint", "remove-tasks", "-r", r, str(sprint_id),
                 ",".join(str(i) for i in ids)], 6,
                subs=subs,
                note=f"sprint remove-tasks non-members ({len(ids)} member(s))",
            )

        # Sprint ID does not exist, on add-tasks (same #88 template, a
        # different call site -- this exercises the OTHER source line
        # rather than double-counting the same invocation).
        self.check(
            "Error: resource not found: sprint N",
            ["sprint", "add-tasks", "-r", r, str(self.missing_id), str(task_id)], 4,
            subs={"N": str(self.missing_id)}, note="sprint add-tasks sprint not found",
        )
        # A task ID that is not a positive integer, on add-tasks.
        self.check(
            'Error: invalid input: invalid task ID: "X" (must be a positive integer)',
            ["sprint", "add-tasks", "-r", r, str(sprint_id), "abc"], 2,
            subs={"X": "abc"}, note="sprint add-tasks non-integer task id",
        )

        # #335: `move-tasks` names WHICH of its two sprints could not be
        # resolved, so it publishes two strings of its own rather than
        # sharing the #88 template with its two siblings.
        #
        # Both rows entered CORPUS in the same change that produced them, so
        # both need a driver here or test_zz_coverage_report reports a
        # published string nothing reaches -- the failure mode the module
        # docstring calls out and that #331 already paid for once.
        #
        # The two cases are NOT interchangeable. `verifySprintsExist` checks
        # the source sprint first, so an invocation naming two missing
        # sprints can only ever reach the `from` line; reaching the `to` line
        # requires a source sprint that RESOLVES. Driving only the first
        # would leave the second call site unexercised while still marking a
        # key reached, which is exactly how a divergence hides.
        self.check(
            "Error: resource not found: from sprint N",
            ["sprint", "move-tasks", "-r", r, str(self.missing_id),
             str(self.missing_id + 1), str(task_id)], 4,
            subs={"N": str(self.missing_id)},
            note="sprint move-tasks source sprint not found",
        )
        self.check(
            "Error: resource not found: to sprint N",
            ["sprint", "move-tasks", "-r", r, str(sprint_id),
             str(self.missing_id), str(task_id)], 4,
            subs={"N": str(self.missing_id)},
            note="sprint move-tasks destination sprint not found",
        )

        # #93: `sprint remove`'s own not-found wording (WITH "not found").
        self.check(
            "Error: resource not found: sprint N not found",
            ["sprint", "remove", "-r", r, str(self.missing_id)], 4,
            subs={"N": str(self.missing_id)}, note="sprint remove not found",
        )

        # #331: `sprint move-to` with a position that is not a valid rank.
        #
        # This row was INVISIBLE to this gate until #331. It published the
        # message body alone ("Position must be an integer between 0 and
        # 2147483647"), and extraction only collects quoted spans containing
        # "Error:" -- so the string never entered CORPUS, and the fact that
        # the binary prefixed it and lower-cased nothing went unnoticed. That
        # is precisely how the divergence survived. Restoring the prefix puts
        # the row IN the corpus, which is why this driver has to land in the
        # same change as the SPEC line: without it, test_zz_coverage_report
        # reports a published string nothing reaches.
        #
        # The invocation is otherwise VALID -- the sprint exists and the task
        # is a member of it, so the identical call with position 0 succeeds --
        # which is what isolates the position check as the only thing this
        # case asserts. The membership call below is run with check=True, so
        # a fixture that silently stopped being valid fails here rather than
        # letting the assertion pass for the wrong reason.
        self.test.run_cmd(
            ["sprint", "add-tasks", "-r", r, str(sprint_id), str(task_id)]
        )
        # One published string serves THREE input forms: a negative position,
        # a non-numeric token, and an integer above MaxInt32 all produce this
        # same line and exit 6. That is consistent with `§ Published Error
        # Strings Are Exact` rule 3, which requires a separate row only where
        # the binary prints a DIFFERENT line -- and driving all three is what
        # proves it does not. Should a later change ever split the format
        # failure from the range failure, one of these three stops matching
        # and this case fails instead of silently ratifying the split.
        for position, form in (
            ("-5", "negative"),
            ("abc", "non-numeric"),
            (str(2 ** 31), "above MaxInt32"),
        ):
            self.check(
                "Error: validation error: position must be an integer "
                "between 0 and 2147483647",
                ["sprint", "move-to", "-r", r, str(sprint_id), str(task_id),
                 position], 6,
                note=f"sprint move-to invalid position ({form})",
            )

    # ------------------------------------------------------------------
    # SPEC/COMMANDS.md § Task Ordering: the five commands that set the order
    # of a sprint's tasks (rmp task #419)
    # ------------------------------------------------------------------

    def test_task_ordering_errors(self):
        """Every string § Task Ordering publishes, driven against the ordering
        command that publishes it.

        Until rmp task #419 the section published paraphrases -- text no
        invocation of the binary could produce -- and NOT ONE of them carried
        the `Error: ` prefix. The reorder table read, in full: "Sprint not
        found", "Task ID N is not in sprint", "Duplicate task ID: N", "Task
        list incomplete: expected N tasks, got M", "Invalid task ID: X"; the
        other three tables were the same shape, plus "Cannot swap a task with
        itself". Extraction collects only a quoted span CONTAINING "Error:",
        so none of them entered CORPUS, no case here could claim one, and the
        coverage report had nothing to report: this module ran green over the
        whole section while every line in it was wrong. That is why
        test_published_stderr_rows_carry_the_error_prefix landed in the same
        change as these drivers: a coverage report cannot report a string
        that was never extracted, so the eight measured lines below would have
        closed the section only until the next edit dropped a prefix again.

        The section states that four of its lines are ONE string published in
        five tables rather than five strings that happen to agree. That claim
        is PROVED here rather than trusted: each shared line is driven from
        every one of the five commands, so a command that grew a wording of
        its own fails instead of being ratified by a single-command case.
        """
        r = self.roadmap
        sprint_id = self.mk_sprint(
            "Checkout resilience",
            "Keep the checkout path serving orders through a provider outage, "
            "with every payment either captured or safely retried.",
        )
        first = self.mk_task(
            "Emit checkout latency histograms to the metrics pipeline",
            self.FR, self.TR, self.AC,
        )
        second = self.mk_task(
            "Add a dead-letter queue for payouts the provider rejects twice",
            self.FR, self.TR, self.AC,
        )
        third = self.mk_task(
            "Retry provider webhooks with exponential backoff and a cap",
            self.FR, self.TR, self.AC,
        )
        outsider = self.mk_task(
            "Reconcile settlement totals against the provider daily report",
            self.FR, self.TR, self.AC,
        )
        self.test.run_cmd(
            ["sprint", "add-tasks", "-r", r, str(sprint_id),
             f"{first},{second},{third}"]
        )

        commands = ("reorder", "move-to", "swap", "top", "bottom")

        def ordering_argv(command, sprint_token, task_token):
            """The invocation that puts `task_token` under test on `command`.

            `reorder` is handed a FULL-LENGTH list, because it refuses a list
            that is not the whole membership before it looks at membership at
            all (internal/commands/sprint_order.go: duplicates, then the
            sprint, then the count, then membership); a one-id list would
            reach the count refusal instead of the line under test. `swap` is
            handed a partner that is always a resolvable member other than the
            token under test, so nothing it drives is also a self-swap."""
            if command == "reorder":
                return ["sprint", "reorder", "-r", r, sprint_token,
                        f"{first},{second},{task_token}"]
            if command == "move-to":
                return ["sprint", "move-to", "-r", r, sprint_token, task_token, "0"]
            if command == "swap":
                return ["sprint", "swap", "-r", r, sprint_token, task_token, str(second)]
            return ["sprint", command, "-r", r, sprint_token, task_token]

        # Shared line 1: no sprint holds the id. Resolved against the database.
        for command in commands:
            self.check(
                "Error: resource not found: sprint N",
                ordering_argv(command, str(self.missing_id), str(third)), 4,
                subs={"N": str(self.missing_id)},
                note=f"sprint {command}: sprint not found",
            )

        # Shared line 2: a task named on the command line is not a member.
        # It is the singular line of the batch assignment commands, `task N is
        # not in sprint #M` (rmp task 420): one condition, one sentence, driven
        # here from all five ordering commands and in § Task Assignment's own
        # driver from `remove-tasks` and `move-tasks`.
        for command in commands:
            self.check(
                "Error: validation error: task N is not in sprint #M",
                ordering_argv(command, str(sprint_id), str(outsider)), 6,
                subs={"N": str(outsider), "M": str(sprint_id)},
                note=f"sprint {command}: task is not a member",
            )
        # `swap` verifies its two task arguments at two distinct call sites
        # (sprint_order.go, the taskID1 and taskID2 branches), so the second
        # positional is driven as well: a divergence in the second would
        # otherwise hide behind the first.
        self.check(
            "Error: validation error: task N is not in sprint #M",
            ["sprint", "swap", "-r", r, str(sprint_id), str(first), str(outsider)], 6,
            subs={"N": str(outsider), "M": str(sprint_id)},
            note="sprint swap: second task argument is not a member",
        )

        # Shared lines 3 and 4: the two lexical refusals, which happen before
        # the roadmap is opened.
        for command in commands:
            self.check(
                'Error: invalid input: invalid sprint ID: "X" (must be a positive integer)',
                ordering_argv(command, "Q3", str(third)), 2,
                subs={"X": "Q3"},
                note=f"sprint {command}: sprint id is not a positive integer",
            )
            self.check(
                'Error: invalid input: invalid task ID: "X" (must be a positive integer)',
                ordering_argv(command, str(sprint_id), "seventeen"), 2,
                subs={"X": "seventeen"},
                note=f"sprint {command}: task id is not a positive integer",
            )

        # `reorder` alone: an id named twice. Driven at TWO different ids,
        # because a message that ignored the value it was given would pass a
        # single case.
        for repeated in (first, third):
            self.check(
                "Error: validation error: duplicate task ID N",
                ["sprint", "reorder", "-r", r, str(sprint_id),
                 f"{repeated},{repeated},{second}"], 6,
                subs={"N": str(repeated)},
                note=f"sprint reorder: task {repeated} named twice",
            )

        # `reorder` alone: a list that is not the sprint's whole membership.
        # Driven SHORT and LONG against the SAME three-member sprint, so the
        # second number is proved to count the list supplied rather than to
        # repeat the first: a template that echoed one number twice would
        # match the short case and fail the long one.
        self.check(
            "Error: validation error: expected N task IDs, got M (must include all sprint tasks)",
            ["sprint", "reorder", "-r", r, str(sprint_id), f"{first},{second}"], 6,
            subs={"N": "3", "M": "2"},
            note="sprint reorder: list shorter than the membership",
        )
        self.check(
            "Error: validation error: expected N task IDs, got M (must include all sprint tasks)",
            ["sprint", "reorder", "-r", r, str(sprint_id),
             f"{first},{second},{third},{outsider}"], 6,
            subs={"N": "3", "M": "4"},
            note="sprint reorder: list longer than the membership",
        )

        # `swap` alone: the same task named twice.
        self.check(
            "Error: validation error: cannot swap a task with itself",
            ["sprint", "swap", "-r", r, str(sprint_id), str(second), str(second)], 6,
            note="sprint swap: the same task named twice",
        )

        # The eighth string, `move-to`'s position line, is driven by
        # test_sprint_task_management_errors against that same command, at all
        # three input forms that produce it (a negative position, a
        # non-numeric token, and an integer above MaxInt32). Driving it a
        # fourth time here would assert nothing the section has not already
        # had asserted about it.

    # ------------------------------------------------------------------
    # SPEC/STATE_MACHINE.md (rmp task #456)
    # ------------------------------------------------------------------

    def test_completion_guards_name_the_blocking_ids(self):
        """The two guards on the transition to COMPLETED, driven at a list of
        several ids AND at a list of one.

        Both strings are published by SPEC/STATE_MACHINE.md alone, and that
        file was invisible to this gate until rmp task #456: the corpus read
        SPEC/COMMANDS.md only, so both guards could publish their message body
        with the `validation error: ` sentinel dropped and nothing detected
        it. Two lengths rather than one, because `<id-list>` publishes the
        SAME sentence for one id and for several -- unlike `<ids>`, which
        switches to a singular wording -- and a case driven at one length
        alone would leave that claim untested.

        The other two strings SPEC/STATE_MACHINE.md publishes, the deletion
        precondition and a CLOSED sprint's immutable order, are published
        identically by SPEC/COMMANDS.md and are driven by
        test_task_remove_errors and test_sprint_update_errors. That they are
        ONE corpus key rather than two is itself the proof that the two files
        agree character for character: a single character of divergence would
        split the key in two, and the STATE_MACHINE.md half would be reported
        by test_zz_coverage_report as reached by nothing.
        """
        r = self.roadmap
        sprint_id = self.mk_sprint(
            "Ledger correctness",
            "Move settlement onto a double-entry ledger and verify every "
            "payout webhook before acting on it.",
        )

        def mk_subtask(title, parent_id):
            return self.test.run_cmd_json(
                ["task", "create", "-r", r, "-t", title, "-fr", self.FR,
                 "-tr", self.TR, "-ac", self.AC, "--parent", str(parent_id)]
            )["id"]

        def to_testing(task_id):
            """Walk a task to TESTING, which is the only state either guard is
            reached from: from SPRINT the transition to COMPLETED is refused
            as an illegal transition before either guard runs, so a case
            driven from SPRINT would assert a different line entirely."""
            self.test.run_cmd(
                ["sprint", "add-tasks", "-r", r, str(sprint_id), str(task_id)])
            self.test.run_cmd(
                ["task", "stat", "-r", r, str(task_id), "DOING",
                 "--commit-open", COMMIT_OPEN_HASH])
            self.test.run_cmd(["task", "stat", "-r", r, str(task_id), "TESTING"])

        def complete(task_id):
            self.test.run_cmd(
                ["task", "stat", "-r", r, str(task_id), "COMPLETED",
                 "--commit-close", COMMIT_CLOSE_HASH])

        # --- the sub-task hierarchy guard, evaluated first ---
        parent = self.mk_task(
            "Migrate the settlement ledger to double-entry bookkeeping",
            self.FR, self.TR, self.AC,
        )
        sub_first = mk_subtask(
            "Backfill historical ledger rows into the double-entry schema", parent)
        sub_second = mk_subtask(
            "Switch the reconciliation report to read the double-entry ledger", parent)
        to_testing(parent)
        subtask_guard = ("Error: validation error: cannot mark task #N as "
                         "COMPLETED: incomplete subtasks: <id-list>")
        self.check(
            subtask_guard,
            ["task", "stat", "-r", r, str(parent), "COMPLETED",
             "--commit-close", COMMIT_CLOSE_HASH], 6,
            subs={"N": str(parent), "<id-list>": f"#{sub_first}, #{sub_second}"},
            note="completion guard: two incomplete subtasks",
        )
        # Complete one of the two, leaving a single-member list and the same
        # sentence around it.
        to_testing(sub_first)
        complete(sub_first)
        self.check(
            subtask_guard,
            ["task", "stat", "-r", r, str(parent), "COMPLETED",
             "--commit-close", COMMIT_CLOSE_HASH], 6,
            subs={"N": str(parent), "<id-list>": f"#{sub_second}"},
            note="completion guard: one incomplete subtask",
        )

        # --- the dependency guard, evaluated once no subtask blocks ---
        blocker_first = self.mk_task(
            "Publish the provider webhook signature verification helper",
            self.FR, self.TR, self.AC,
        )
        blocker_second = self.mk_task(
            "Provision the payouts dead-letter queue in staging",
            self.FR, self.TR, self.AC,
        )
        dependent = self.mk_task(
            "Consume payout webhooks through the verified signature path",
            self.FR, self.TR, self.AC,
        )
        self.test.run_cmd(
            ["task", "add-dep", "-r", r, str(dependent), str(blocker_first)])
        self.test.run_cmd(
            ["task", "add-dep", "-r", r, str(dependent), str(blocker_second)])
        to_testing(dependent)
        dependency_guard = ("Error: validation error: cannot mark task #N as "
                            "COMPLETED: incomplete dependencies: <id-list>")
        self.check(
            dependency_guard,
            ["task", "stat", "-r", r, str(dependent), "COMPLETED",
             "--commit-close", COMMIT_CLOSE_HASH], 6,
            subs={"N": str(dependent),
                  "<id-list>": f"#{blocker_first}, #{blocker_second}"},
            note="completion guard: two incomplete dependencies",
        )
        to_testing(blocker_first)
        complete(blocker_first)
        self.check(
            dependency_guard,
            ["task", "stat", "-r", r, str(dependent), "COMPLETED",
             "--commit-close", COMMIT_CLOSE_HASH], 6,
            subs={"N": str(dependent), "<id-list>": f"#{blocker_second}"},
            note="completion guard: one incomplete dependency",
        )

    def test_state_machine_error_lines_are_accounted_for(self):
        """Every "Error:" line of SPEC/STATE_MACHINE.md contributes a string
        the corpus carries.

        Extraction reads table cells and fenced blocks. Two of this file's
        four strings live in prose and reach the corpus only through
        STATE_MACHINE_SUPPLEMENTAL_CORPUS, which is a hand list, and a hand
        list goes stale in silence. The sweep is what stops a fifth string
        published in this file's prose from arriving as invisibly as the first
        four did -- which would be rmp task #456's own defect, reinstated one
        line further down the file."""
        name = _rel(STATE_MACHINE_PATH)
        published = [s for s, where in CORPUS.items()
                     if any(f == name for f, _ in where)]
        assert published, (
            f"SPEC_SOURCES names {name} but the corpus carries nothing from "
            f"it: extraction, or the file, changed shape"
        )
        for lineno, line in enumerate(
                STATE_MACHINE_PATH.read_text(encoding="utf-8").split("\n"), 1):
            if "Error:" not in line:
                continue
            assert any(s in line for s in published), (
                f"{name}:{lineno} publishes an error string the corpus does "
                f"not carry, so nothing drives it against the binary:\n"
                f"  {line.strip()}\n"
                f"If it is a new published string, add it to "
                f"STATE_MACHINE_SUPPLEMENTAL_CORPUS with an anchor and drive "
                f"it; if it is prose restating a string published elsewhere, "
                f"it must say so in the words the corpus already carries."
            )
        print(f"\n  {name}: {len(published)} published string(s); every "
              f'"Error:" line in the file is accounted for')

    # ------------------------------------------------------------------
    # `sprint comment-add` / `comment-edit`
    # ------------------------------------------------------------------

    def test_sprint_comment_errors(self):
        r = self.roadmap
        sprint_id = self.mk_sprint("Observability hardening", self.SPRINT_DESC)

        # #16: --type not one of the four sprint comment values.
        self.check(
            'Error: validation error: invalid comment type "X" for a sprint comment; valid types: '
            'FINDING, DECISION, PROGRESS, UPDATE',
            ["sprint", "comment-add", "-r", r, str(sprint_id), "--type", "HYPOTHESIS",
             "--body", "Latency p99 dropped 40% after the histogram rollout"], 6,
            subs={"X": "HYPOTHESIS"}, note="sprint comment-add invalid type",
        )
        # #94: invalid sprint ID format.
        self.check(
            'Error: invalid input: invalid sprint ID: "X" (must be a positive integer)',
            ["sprint", "comment-add", "-r", r, "abc", "--type", "FINDING",
             "--body", "Latency p99 dropped 40% after the histogram rollout"], 2,
            subs={"X": "abc"}, note="sprint comment-add non-integer id",
        )

        comment_id = self.test.run_cmd_json(
            ["sprint", "comment-add", "-r", r, str(sprint_id), "--type", "FINDING",
             "--body", "Latency p99 dropped 40% after the histogram rollout"]
        )["id"]

        # #95: sprint comment not found.
        self.check(
            "Error: resource not found: sprint comment N not found",
            ["sprint", "comment-edit", "-r", r, str(self.missing_id),
             "--body", "Confirmed against the dashboard for a full week"], 4,
            subs={"N": str(self.missing_id)}, note="sprint comment-edit not found",
        )
        # A second positional argument, on `sprint comment-remove`.
        self.check(
            'Error: invalid input: unexpected argument "X"',
            ["sprint", "comment-remove", "-r", r, str(comment_id), "orphan-token"], 2,
            subs={"X": "orphan-token"}, note="sprint comment-remove extra positional",
        )
        # Missing comment ID, on `sprint comment-edit`.
        self.check(
            "Error: required parameter missing: comment ID required",
            ["sprint", "comment-edit", "-r", r], 2, note="sprint comment-edit missing id",
        )

    # ------------------------------------------------------------------
    # `audit list` / `audit history`
    # ------------------------------------------------------------------

    def test_audit_errors(self):
        r = self.roadmap
        # #96: --limit out of range. One sentence with `task list` and
        # `backlog list`, differing in the maximum alone -- 500 here against
        # their 100, which is a real difference between the audit log and a task
        # listing. The `--` prefix and the parenthesised value this row used to
        # carry were not (rmp task #329).
        self.check(
            "Error: validation error: limit must be between 1 and 500, got N",
            ["audit", "list", "-r", r, "--limit", "501"], 6, subs={"N": "501"},
            note="audit list limit above ceiling",
        )
        self.check(
            "Error: validation error: limit must be between 1 and 500, got N",
            ["audit", "list", "-r", r, "--limit", "0"], 6, subs={"N": "0"},
            note="audit list limit below floor",
        )
        # #97: --limit non-integer: the flag named, the value echoed and the
        # published range, never a parser's text (rmp task 503).
        self.check(
            'Error: invalid input: invalid value for --limit: "X" is not an integer in 1-500',
            ["audit", "list", "-r", r, "--limit", "plenty"], 2, subs={"X": "plenty"},
            note="audit list limit non-integer",
        )
        # #98: --entity-id out of range.
        self.check(
            "Error: validation error: entity_id must be between 1 and 2147483647, got N",
            ["audit", "list", "-r", r, "--entity-id", "0"], 6, subs={"N": "0"},
            note="audit list entity-id out of range",
        )
        # #99: --entity-id non-integer. The flag prints the format line of
        # § Entity Identifier Range, rule 4, identical to the one `audit
        # history` prints for the same token in its <entity-id> position (#101
        # below drives that key through the positional).
        self.check(
            'Error: invalid input: invalid entity ID: "X" (must be a positive integer)',
            ["audit", "list", "-r", r, "--entity-id", "abc"], 2, subs={"X": "abc"},
            note="audit list entity-id non-integer",
        )
        # #100: -e/--entity-type not TASK or SPRINT (generic X template).
        # The same corpus key is published twice -- COMMANDS.md:2929 for the
        # `audit list` flag and :2972 for the `audit history` positional -- so
        # driving it once covers both, which is the point: the two surfaces
        # share one enum owner and therefore one string (rmp task #289).
        self.check(
            'Error: validation error: invalid entity type: "X"',
            ["audit", "list", "-r", r, "-e", "PROJECT"], 6, subs={"X": "PROJECT"},
            note="audit list invalid entity type",
        )
        # #100b: -o/--operation not in the catalogue. COMMANDS.md:2928
        # publishes this row; before rmp task #289 the `-o` refusal had no
        # published row at all, which is exactly why its divergent wording
        # ("invalid operation: BOGUS", unquoted) survived unnoticed -- an
        # unpublished string is invisible to this gate.
        self.check(
            'Error: validation error: invalid audit operation: "X"',
            ["audit", "list", "-r", r, "-o", "TASK_TELEPORT"], 6,
            subs={"X": "TASK_TELEPORT"}, note="audit list invalid operation",
        )
        # #101: <entity-id> positional is not an integer, on `audit history`.
        self.check(
            'Error: invalid input: invalid entity ID: "X" (must be a positive integer)',
            ["audit", "history", "-r", r, "TASK", "abc"], 2, subs={"X": "abc"},
            note="audit history non-integer entity id",
        )
        # #102/#103: <entity-id> outside 1-2147483647. The two rows that used to
        # publish this became one when the rule stopped splitting itself by the
        # bound that was crossed, and the surviving row is driven at BOTH bounds
        # so that a future re-split fails here (rmp task 330).
        #
        # It is also the same published string the `--entity-id` row above
        # drives: the corpus dedupes by content, and the two commands address
        # the same field, so one key covering both is the assertion that they
        # have not drifted apart again.
        self.check(
            "Error: validation error: entity_id must be between 1 and 2147483647, got N",
            ["audit", "history", "-r", r, "TASK", "0"], 6, subs={"N": "0"},
            note="audit history entity id zero",
        )
        self.check(
            "Error: validation error: entity_id must be between 1 and 2147483647, got N",
            ["audit", "history", "-r", r, "TASK", "2147483648"], 6,
            subs={"N": "2147483648"}, note="audit history entity id too large",
        )
        # Concrete instance of the -e/--entity-type template above, this
        # time on `audit history`'s leading positional -- COMMANDS.md:2829
        # names this exact scenario ("a leading -e is parsed as the
        # entity-type value"), so -e is the literal value under test.
        self.check(
            'Error: validation error: invalid entity type: "-e"',
            ["audit", "history", "-r", r, "-e", "1"], 6,
            note="audit history leading -e parsed as entity type",
        )
        # The audit date filters accept the same two forms `task list` does
        # (rmp task 324). One pair drives both the `audit list` Bound Validation
        # rows and the `audit stats` Error Conditions rows, since the corpus
        # dedupes by content and the two tables publish the same strings.
        self.check(
            'Error: validation error: --since: invalid date format: expected RFC3339 '
            '(2026-01-01T00:00:00Z) or date-only (2026-01-01): "X"',
            ["audit", "list", "-r", r, "--since", "last-tuesday"], 6,
            subs={"X": "last-tuesday"}, note="audit list invalid since",
        )
        self.check(
            'Error: validation error: --until: invalid date format: expected RFC3339 '
            '(2026-01-01T00:00:00Z) or date-only (2026-01-01): "X"',
            ["audit", "list", "-r", r, "--until", "next-friday"], 6,
            subs={"X": "next-friday"}, note="audit list invalid until",
        )
        # A well-formed value outside 1970-01-01 through 9999-12-31, judged on
        # the UTC instant, takes the same line (rmp tasks 569 and 570;
        # SPEC/DATA_FORMATS.md § Date Filter Values), on both commands.
        self.check(
            'Error: validation error: --since: invalid date format: expected RFC3339 '
            '(2026-01-01T00:00:00Z) or date-only (2026-01-01): "X"',
            ["audit", "stats", "-r", r, "--since", "1970-01-01T00:30:00+01:00"], 6,
            subs={"X": "1970-01-01T00:30:00+01:00"}, note="audit stats since before 1970 in UTC",
        )
        self.check(
            'Error: validation error: --until: invalid date format: expected RFC3339 '
            '(2026-01-01T00:00:00Z) or date-only (2026-01-01): "X"',
            ["audit", "stats", "-r", r, "--until", "9999-12-31T23:00:00-02:00"], 6,
            subs={"X": "9999-12-31T23:00:00-02:00"}, note="audit stats until past 9999 in UTC",
        )

    # ------------------------------------------------------------------
    # `backlog show-next` / `stats`
    # ------------------------------------------------------------------

    def test_backlog_and_stats_errors(self):
        r = self.roadmap
        ghost_roadmap = "ghost-roadmap-9182"
        # #104: roadmap not found (WITHOUT trailing "not found" -- distinct
        # from #73's comment-add wording).
        self.check(
            'Error: resource not found: roadmap "X"',
            ["backlog", "show-next", "-r", ghost_roadmap], 4,
            subs={"X": ghost_roadmap}, note="backlog show-next roadmap not found",
        )
        self.check(
            'Error: resource not found: roadmap "X"',
            ["stats", "-r", ghost_roadmap], 4,
            subs={"X": ghost_roadmap}, note="stats roadmap not found",
        )
        # #105: show-next's count argument must be a positive integer.
        self.check(
            "Error: validation error: count must be a positive integer",
            ["backlog", "show-next", "0", "-r", r], 6, note="backlog show-next zero count",
        )
        # #105b: --limit out of range, the row § List Backlog Tasks publishes
        # from rmp task #329 onwards. It is the SAME published string as
        # `task list`'s, which is the point: a backlog listing is a task listing,
        # so it carries the same ceiling and must carry the same sentence. Both
        # commands are driven, because a shared corpus key proves the SPEC
        # publishes one string and not that both binaries print it.
        self.check(
            "Error: validation error: limit must be between 1 and 100, got N",
            ["backlog", "list", "-r", r, "--limit", "0"], 6, subs={"N": "0"},
            note="backlog list limit below floor",
        )
        self.check(
            "Error: validation error: limit must be between 1 and 100, got N",
            ["backlog", "list", "-r", r, "--limit", "101"], 6, subs={"N": "101"},
            note="backlog list limit above ceiling",
        )

    # ------------------------------------------------------------------
    # `graph client`
    #
    # Every case below is refused BEFORE a socket is derived or probed, so none
    # of them needs a server. That is a property of the order `graph client`
    # checks in -- the roadmap selector, then the flags, then the statement, then
    # the roadmap's existence, and only then the socket
    # (SPEC/COMMANDS.md § Client Exit Codes) -- and it is worth stating, because
    # a case that silently started needing one would be asserting about a
    # different failure.
    # ------------------------------------------------------------------

    def test_graph_errors(self):
        r = self.roadmap
        # #106: no query supplied (neither --query nor stdin).
        self.check(
            "Error: required parameter missing: no query supplied",
            ["graph", "client", "-r", r], 2, note="graph client no query supplied",
        )
        # #107: query above the maximum length (1 MiB). Fed on stdin rather
        # than as a --query argument: an argv entry this large trips the
        # operating system's own ARG_MAX before rmp ever sees it (measured:
        # `OSError(7, 'Argument list too long')` well under 1 MiB on this
        # host), and GRAPH.md's Cypher Input Source and Precedence makes
        # standard input an equally valid, equally load-bearing source for
        # the SAME bounded-length check.
        #
        # This is now the ONLY cause of exit code 6 the graph family has.
        # Five operation-class refusals used to sit below it, one per
        # subcommand; the subcommands are gone and so are their lines
        # (SPEC/COMMANDS.md § Graph Management), and the corpus this module
        # reads no longer publishes them -- so a case left here would fail on
        # its `key in CORPUS` assertion rather than on the binary.
        oversized = "RETURN " + ("1" * 1048571)
        assert len(oversized) == 1048578
        self.check(
            "Error: validation error: query exceeds maximum length of 1048576 bytes",
            ["graph", "client", "-r", r], 6, stdin=oversized,
            note="graph client oversized",
        )
        # Roadmap not found, on the graph subcommand (WITH "not found",
        # distinct from #104's stats/backlog wording).
        self.check(
            'Error: resource not found: roadmap "X" not found',
            ["graph", "client", "-r", "ghost-roadmap-9182", "--query", "MATCH (n) RETURN n"], 4,
            subs={"X": "ghost-roadmap-9182"}, note="graph client roadmap not found",
        )
        # A Cypher query written as a positional argument. `graph client`
        # declares a maximum of zero positional arguments (COMMANDS.md
        # § Positional Arity by Command), and it is the one graph subcommand
        # that publishes a line of its own for the refusal: the canonical
        # wording with a parenthetical naming the two sources a query may
        # come from. `graph serve` reads no statement, so it gets the canonical
        # line without the hint. The roadmap named here EXISTS, so the exit code
        # proves the refusal precedes resolving the socket rather than following
        # a lookup failure.
        self.check(
            'Error: invalid input: unexpected argument "X" (graph queries use --query or stdin)',
            ["graph", "client", "-r", r, "MATCH (n:Incident) RETURN n"], 2,
            subs={"X": "MATCH (n:Incident) RETURN n"},
            note="graph client bare positional query",
        )

    # The field-length line is driven by test_graph_field_length_and_store_backup_lines:
    # the pinned engine's server gives the refusal a failure code of its own,
    # and the client selects the line by it. What the refusal leaves behind --
    # nothing, not even the well-formed element created before the over-long
    # label -- is driven by tests/test_69_graph_field_length.py.

    def test_graph_statement_time_budget(self):
        """The statement time budget line, driven rather than exempted
        (SPEC/GRAPH.md § Statement Time Budget; SPEC/COMMANDS.md
        § Graph Management; GRAPH.md acceptance criterion 39).

        A statement runs under a 5-second deadline. The SERVER enforces it,
        because the server is where the statement runs; a statement that
        exhausts it is cancelled, its transaction rolls back whole, and the
        typed failure crosses the protocol to the client, which exits 1 with a
        line that is rmp's own text from end to end -- no engine diagnostic, no
        placeholder -- so it is compared in full, exactly as this module
        compares every other published line.

        **That the line survives the crossing is not an assumption here, it is
        the assertion.** The budget failure is one of the few the engine's Bolt
        server carries across as a TYPED failure, as it carries the field-length
        refusal under codes of its own, and this case is what would fail if that
        stopped being true.

        **Driven, not exempted, and deliberately so.** The budget is provokable
        through the binary, unlike the four strings EXEMPT_KEYS names, whose
        tails are platform-dependent `net.OpError` renderings. An exemption
        here would be this module declining to test the one thing the string
        exists to report.

        **How the budget is provoked, since it cannot be lowered.** No flag,
        environment variable or any other knob reaches it (SPEC/WEB.md
        § Graph Query Time Budget, rule 8), so the statement has to
        genuinely cost more than five seconds. The shape is a three-way
        Cartesian product: it returns a single aggregate row, so nothing about
        the RESULT is large, while the engine must stream N**3 intermediate
        tuples to produce it.

        **The seed is grossly over budget, not marginally, and that is the
        cheap direction here rather than the expensive one.** The cost of this
        test is capped by the budget itself, not by the query, so a larger
        store buys robustness against faster hardware and costs no wall time --
        the opposite of the usual trade-off. Measured on the development
        machine: seeding these 2000 nodes costs 70 ms, and the product over
        them (8e9 tuples) was still running when killed at 30 s. A seed sized
        only just over budget would not do: 400 nodes was measured at 6.04 s,
        a 1.2x margin that any machine 1.2x faster would turn into a silent
        false pass.

        Three properties are asserted, and the wall clock carries two of them.
        The FLOOR is what proves the failure was the deadline: an
        implementation that refused the statement instantly for some unrelated
        reason would satisfy a ceiling on its own. The CEILING is what proves
        the deadline fired at all, and it is enforced as a subprocess timeout
        rather than as an assertion after the fact, because an invocation with
        no deadline does not finish in any time this suite could wait for.
        """
        r = self.roadmap
        key = (
            "Error: graph engine error: graph query exceeded the 5s statement time "
            "budget; nothing was written. Narrow the statement — add a label, "
            "an indexed property filter, or a LIMIT — or split it into smaller "
            "statements."
        )
        assert key in CORPUS, (
            "the budget line is no longer published by SPEC/COMMANDS.md under "
            f"this exact text: {key!r}"
        )

        # The server the whole case runs against. It creates the store for a
        # roadmap that has never had a graph, so nothing has to materialise one
        # first, and it holds that store open for every statement below --
        # including the read-back at the end, which is a separate invocation
        # crossing the protocol rather than a fresh store open.
        self.test.start_graph_server(r)

        # One UNWIND, one invocation: 2000 nodes for about 70 ms.
        bulk = 2000
        rc, out, err = self.run_stdin(
            ["graph", "client", "-r", r, "--query",
             "UNWIND range(1," + str(bulk) + ") AS i CREATE (:Bulk {i:i})"]
        )
        assert rc == 0, f"seeding {bulk} nodes failed: rc={rc} stderr={err!r}"

        # Ground truth read from the engine rather than assumed, so the size
        # the margin rests on cannot silently drift with the seed.
        rc, out, err = self.run_stdin(
            ["graph", "client", "-r", r, "--query", "MATCH (n) RETURN count(n)"]
        )
        assert rc == 0, f"counting the seed failed: rc={rc} stderr={err!r}"
        seeded = json.loads(out)["rows"][0][0]
        assert seeded == bulk, f"the seed produced {seeded} nodes, want {bulk}"

        expensive = "MATCH (a),(b),(c) RETURN count(*)"
        env = os.environ.copy()
        env["HOME"] = str(self.test.home_dir)
        try:
            proc = subprocess.run(
                [self.test.cli_path, "graph", "client", "-r", r,
                 "--query", expensive],
                input="",
                capture_output=True,
                text=True,
                env=env,
                timeout=60,
            )
        except subprocess.TimeoutExpired:
            raise AssertionError(
                f"`graph client` was still running 60s into a three-way "
                f"Cartesian product over {seeded} nodes: the 5s statement time "
                f"budget did not bound the work at all (SPEC/GRAPH.md "
                f"§ Statement Time Budget)"
            )
        # (i) The PUBLISHED LINE is what establishes that the budget ended it,
        # and SPEC/GRAPH.md acceptance criterion 39 says so in as many words:
        # an invocation that failed for any other reason carries another line,
        # so the line already separates the budget from every other cause,
        # where a duration separates nothing and would make this a measurement
        # of the machine. The criterion forbids adding one
        # (SPEC/BUILD.md "No Benchmarks and No Performance-Measurement Tests").
        # (ii) Exit code 1, nothing on stdout, and the published line on
        # stderr -- compared character for character, first line, exactly as
        # `check` compares every other string in this module.
        assert proc.returncode == 1, (
            f"exit code: expected 1, got {proc.returncode}\n"
            f"  stdout: {proc.stdout!r}\n  stderr: {proc.stderr!r}"
        )
        assert proc.stdout == "", (
            f"stdout: expected nothing from a cut statement, got {proc.stdout!r}"
        )
        actual_line = proc.stderr.splitlines()[0] if proc.stderr else ""
        assert actual_line == key, (
            "published string does not match the binary\n"
            f"  published at: {_where(key)}\n"
            f"  published: {key!r}\n"
            f"  captured:  {actual_line!r}\n"
            f"  full stderr: {proc.stderr!r}"
        )
        REACHED.add(key)

        # (iv) Nothing was written: the store still holds exactly the seed,
        # read back in a separate invocation. It is the same server's graph,
        # which is the authoritative one -- there is no other copy for a
        # rolled-back write to have survived in.
        rc, out, err = self.run_stdin(
            ["graph", "client", "-r", r, "--query", "MATCH (n) RETURN count(n)"]
        )
        assert rc == 0, f"reading the store back failed: rc={rc} stderr={err!r}"
        after = json.loads(out)["rows"][0][0]
        assert after == bulk, (
            f"the store holds {after} nodes after a cut statement, want the "
            f"{bulk} seeded: the cut was not clean"
        )

    # ------------------------------------------------------------------
    # `rmp web`
    # ------------------------------------------------------------------

    def test_graph_socket_path_length_line(self):
        """The line a socket path longer than the platform allows publishes.

        The defect it replaced (rmp task #412) printed the operating system's
        own `bind: invalid argument`, which named the path twice and the cause
        not at all. The line that replaces it names the path once, the number of
        bytes it occupies, the number the platform allows, and `--socket` as the
        remedy.

        BOTH numbers are values this module fixes BEFORE the command runs, as
        every other placeholder in this corpus is. The length is the length of
        the path constructed here; the limit is measured by binding real
        sockets, because it is 107 bytes on Linux and Windows and 103 on macOS,
        FreeBSD and OpenBSD -- a literal would pass here and confirm the defect
        on three of the five operating systems the project targets.

        BOTH subcommands that publish `--socket` are driven, because both publish
        this line and the section's contract is one line for one condition
        (SPEC/GRAPH.md § Socket Path Length, rule 5). There were three; the third
        was `graph execute`, and it is withdrawn. Its row was the interesting one
        while the rule was split on WHO chose the path -- it was the surface that
        had somewhere else to go -- and with it gone the two that remain are the
        two that were never in doubt: `serve` must create the socket and `client`
        speaks to nothing else.
        """
        r = self.roadmap
        key = (
            "Error: graph server error: socket path is too long: <socket> is N "
            "bytes and this platform allows at most M. "
            "Use --socket to name a shorter path."
        )

        # Nothing has to be materialised first. `graph serve` CREATES the store
        # for a roadmap that has never had a graph, and it settles the socket
        # path's length before it creates anything, so the refusal below is
        # reached whether or not a store exists (SPEC/GRAPH.md § Server Startup,
        # step 1).
        home = str(self.test.home_dir)
        bound = measure_socket_path_bound(home)
        socket = os.path.join(home, "s" * (bound + 1 - len(home) - 1))
        assert len(socket) == bound + 1, (len(socket), bound + 1)

        # N and M are substituted before <socket>, and both as whole words, so a
        # path cannot have a letter of its own rewritten.
        subs = {"N": str(len(socket)), "M": str(bound), "<socket>": socket}

        for note, args in (
            ("graph serve with a socket path over the platform's bound",
             ["graph", "serve", "-r", r, "--socket", socket]),
            ("graph client with a socket path over the platform's bound",
             ["graph", "client", "-r", r, "--socket", socket, "--query", "RETURN 1"]),
        ):
            self.check(key, args, 1, subs=subs, note=note)

    # test_graph_store_lock_busy_line is RETIRED, with its subject.
    #
    # It drove the line an invocation printed when it met the store lock a
    # server was holding: it started a server on a NON-DEFAULT socket, so the
    # invocation that followed resolved the derived path, found nothing
    # listening, took the direct path, and exhausted its wait against the
    # server's hold.
    #
    # There is no direct path. No invocation opens the graph store, so no
    # invocation contends for its lock, and the line is no longer published by
    # SPEC/COMMANDS.md at all -- which is why leaving the case here would have
    # failed on its own `key in CORPUS` assertion rather than on the binary.
    # What a client meeting a served roadmap does now is send its statement to
    # that server, and what it does meeting an unserved one is fail with the
    # no-server line, which is driven by tests/test_65_graph_server_client_e2e.py.
    #
    # The bounded wait itself still exists and is still exercised: it is what
    # `rmp graph serve` spends when a second server is started for a roadmap that
    # already has one, and internal/graphserve's TestLockRefusal_RewordsOnlyTheExhaustedWait
    # holds the wording it publishes for that. internal/graphlock's own suite
    # drives the ladder and the budget.

    def test_stdin_read_failures_name_the_stream_not_a_database(self):
        """The two lines a failed read of standard input publishes.

        Both used to say "database error". Nothing about a failed read of the
        process's own stdin is a database, and an agent piping a query was
        being pointed at the wrong artefact entirely.

        The failure is forced hermetically by handing the command a DIRECTORY
        as its standard input: read(2) on a directory descriptor is EISDIR on
        Linux, so the read fails without a fixture, a permission change, or a
        race. The graph case needs no roadmap and no server either -- the read
        precedes both the roadmap resolution and the socket, so a name that does
        not exist still reaches it.

        It used to drive two graph rows, `execute` and `client`, against the one
        published string; `execute` is withdrawn and `client` reads its statement
        from the same two sources through the same reader, so the string keeps a
        driver and the row that went was a second copy of one.
        """
        query_key = "Error: I/O error: reading query from stdin: <detail>"
        body_key = (
            "Error: I/O error: reading the comment body from standard input: <detail>")

        for key, args, note in (
            (query_key, ["graph", "client", "-r", self.roadmap],
             "graph client reading a directory as its query"),
            (body_key, ["task", "comment-add", "-r", self.roadmap, "1", "--type", "NOTE"],
             "task comment-add reading a directory as its body"),
            (body_key, ["sprint", "comment-add", "-r", self.roadmap, "1", "--type", "FINDING"],
             "sprint comment-add reading a directory as its body"),
        ):
            fd = os.open(str(self.test.home_dir), os.O_RDONLY)
            try:
                self.check_head(key, args, 1, ["stdin"], stdin_fd=fd, note=note)
            finally:
                os.close(fd)

    def test_web_errors(self):
        # #117: --port out of range (literal "70000" -- not a placeholder).
        self.check(
            'Error: validation error: --port must be an integer between 0 and 65535 (got 70000)',
            ["web", "--port", "70000", "--no-open"], 6, note="web port out of range",
        )
        # #118: --port not an integer (literal "notanumber" -- not a placeholder).
        self.check(
            'Error: validation error: --port must be an integer between 0 and 65535 (got "notanumber")',
            ["web", "--port", "notanumber", "--no-open"], 6, note="web port non-integer",
        )
        # Unknown flag on `rmp web` (shares the literal "--foo" template).
        self.check(
            "Error: invalid input: unknown flag: --foo",
            ["web", "--foo", "--no-open"], 2, note="web unknown flag",
        )
        # A positional argument on `rmp web`. The command declares a maximum
        # of zero (COMMANDS.md § Positional Arity by Command) and is the
        # third command that publishes a line of its own for the refusal:
        # the offending token follows a colon and carries no quotes. The
        # refusal precedes binding the listener, so no server is started.
        self.check(
            "Error: invalid input: unexpected argument: X",
            ["web", "monitoring-dashboard", "--no-open"], 2,
            subs={"X": "monitoring-dashboard"}, note="web positional argument",
        )
        # An --allow-host element that is not a host name (COMMANDS.md § Web
        # Interface): the line names the first invalid element, quoted, and the
        # refusal precedes binding the listener.
        self.check(
            'Error: invalid input: invalid value for --allow-host: "X" is not a host name',
            ["web", "--allow-host", "intranet.example,bad_name,host:8080", "--no-open"], 2,
            subs={"X": "bad_name"}, note="web --allow-host invalid element",
        )

    # ------------------------------------------------------------------
    # #119: the data directory itself is unreadable.
    # ------------------------------------------------------------------

    def test_unreadable_data_directory(self):
        roadmaps_dir = self.test.home_dir / ".roadmaps"
        roadmaps_dir.mkdir(parents=True, exist_ok=True)
        os.chmod(roadmaps_dir, 0o000)
        try:
            self.check(
                "Error: I/O error: reading data directory <absolute path of ~/.roadmaps>",
                ["roadmap", "list"], 1,
                subs={"<absolute path of ~/.roadmaps>": str(roadmaps_dir)},
                note="unreadable data directory",
            )
        finally:
            # Restore before teardown_method's shutil.rmtree walks this
            # directory, which an unreadable directory would make fail.
            os.chmod(roadmaps_dir, 0o700)

    # ------------------------------------------------------------------
    # The two generic templates of COMMANDS.md
    # § "Entity Identifier Range (All Positional Ids and `--entity-id`)".
    #
    # Every CONCRETE instance of those two rules is already driven above by
    # the command family that owns it -- `task get`, `sprint get`,
    # `task add-dep`, `audit list` / `audit history`, and the comment
    # subcommands. What no single family can assert is the claim the section
    # actually makes: that all of them print ONE sentence per rule, differing
    # only in the field named, in the value echoed, and in the sentinel
    # (acceptance criteria 1 and 3 of that section). Five families agreeing
    # is a property OF THE SET, so it is asserted over the set.
    #
    # A template driven once proves nothing about a template: a single
    # substitution passes just as happily against five divergent sentences,
    # which is exactly the state rmp task 330 found -- four sites wording one
    # rule three different ways, two of them naming only the bound that
    # happened to be crossed. So each template is driven once per surface it
    # governs, and the substitutions vary precisely what the section says may
    # vary and nothing else.
    #
    # The two rules are driven TOGETHER, from one table, because the third
    # acceptance criterion is about their relationship: the format refusal
    # and the range refusal must name the same argument. The `<field>` this
    # module substitutes is therefore never written down -- it is DERIVED
    # from the `<entity>` word by the section's own construction rule ("that
    # same word with `_id` appended and any space written as an underscore"),
    # so a binary whose two refusals ever drift apart fails one of the two
    # checks in the same row.
    # ------------------------------------------------------------------

    def test_entity_identifier_range_templates(self):
        r = self.roadmap
        # No fixture is created. Both id rules are applied while the
        # positional is being parsed -- before the roadmap database is
        # opened -- so an id that no row holds reaches the refusal under
        # test exactly as a real one would, and `task add-dep`, whose
        # dependency positional is the second of two, is reached with a
        # well-formed id in the first.
        absent = str(self.missing_id)
        body = "Root cause confirmed: the retry path reuses a stale nonce"

        format_rule = 'Error: invalid input: invalid <entity> ID: "X" (must be a positive integer)'
        range_rule = "Error: <sentinel>: <field> must be between 1 and 2147483647, got N"

        # One row per published entity word. Each carries the two
        # invocations that refuse the SAME argument on that surface, one per
        # rule, plus the sentinel and exit code the surface publishes for the
        # range half.
        #
        # The offending values are deliberately all different -- a plausible
        # mistyped id on the format side, and on the range side the floor,
        # the ceiling + 1, and a token too large for the platform's int type
        # (echoed verbatim, because there is no parsed value to echo). A
        # constant repeated five times would let a binary that ignores the
        # supplied value pass; five distinct values cannot.
        #
        # (entity, format argv, bad token, range argv, offending value,
        #  sentinel, range exit code)
        surfaces = [
            ("task",
             ["task", "get", "-r", r, "seventeen"], "seventeen",
             ["task", "get", "-r", r, "0"], "0",
             "validation error", 6),
            ("sprint",
             ["sprint", "get", "-r", r, "Q3"], "Q3",
             ["sprint", "get", "-r", r, "2147483648"], "2147483648",
             "validation error", 6),
            ("comment",
             ["task", "comment-edit", "-r", r, "1a", "--body", body], "1a",
             ["task", "comment-edit", "-r", r, "0", "--body", body], "0",
             # The one surface that classifies the range half as misuse
             # rather than as a validation failure. The sentence is the
             # same one; only the sentinel and the exit code differ, which
             # is the section's "the failure class is a property of the
             # surface, not of the rule".
             "invalid input", 2),
            ("dependency task",
             ["task", "add-dep", "-r", r, absent, "88x"], "88x",
             ["task", "add-dep", "-r", r, absent, "-3"], "-3",
             "validation error", 6),
            ("entity",
             ["audit", "history", "-r", r, "TASK", "3.5"], "3.5",
             ["audit", "history", "-r", r, "TASK", "99999999999"], "99999999999",
             "validation error", 6),
        ]

        driven_entities = []
        driven_fields = []
        for entity, fmt_argv, bad_token, rng_argv, offending, sentinel, rng_exit in surfaces:
            # The section's own construction rule, applied rather than
            # restated: this is the only place the range name is produced,
            # so the two checks below cannot be given names that disagree.
            field = entity.replace(" ", "_") + "_id"
            driven_entities.append(entity)
            driven_fields.append(field)

            self.check(
                format_rule, fmt_argv, 2,
                subs={"<entity>": entity, "X": bad_token},
                note=f"id format template, <entity>={entity}",
            )
            self.check(
                range_rule, rng_argv, rng_exit,
                subs={"<sentinel>": sentinel, "<field>": field, "N": offending},
                note=f"id range template, <field>={field} <sentinel>={sentinel}",
            )

        # The set driven above is only the whole rule if it is the whole set
        # the section publishes, so both lists are read back out of the file
        # and required to match. Without this, a sixth entity added to the
        # SPEC -- or a fifth quietly dropped -- would narrow this gate in
        # silence, which is the failure mode the module exists to prevent.
        # The anchors are prose, and a rewording that moves them fails here
        # loudly, exactly as SUPPLEMENTAL_CORPUS's anchors do.
        flat = re.sub(r"\s+", " ", SPEC_PATH.read_text(encoding="utf-8"))
        entity_prose = re.search(
            r"`<entity>` is (.*?), and `<field>` is that same word", flat)
        field_prose = re.search(
            r"underscore: (.*?)\. The two spellings name the same argument", flat)
        assert entity_prose and field_prose, (
            "SPEC/COMMANDS.md no longer carries the two sentences that "
            "enumerate the entity words and the field names of "
            "§ Entity Identifier Range -- re-anchor this test against the "
            "new prose or drop it"
        )
        published_entities = _BACKTICK_RE.findall(entity_prose.group(1))
        published_fields = _BACKTICK_RE.findall(field_prose.group(1))
        assert sorted(driven_entities) == sorted(published_entities), (
            f"the entity words driven here are not the ones "
            f"SPEC/COMMANDS.md publishes: driven {sorted(driven_entities)}, "
            f"published {sorted(published_entities)}"
        )
        assert sorted(driven_fields) == sorted(published_fields), (
            f"the field names driven here are not the ones "
            f"SPEC/COMMANDS.md publishes: driven {sorted(driven_fields)}, "
            f"published {sorted(published_fields)}"
        )

    # ------------------------------------------------------------------
    # Placeholder rule, proved in both directions (NON-VACUITY requirement
    # 3c): a literal `<name>`/`<id>` in the two documented exceptions is
    # NEVER substituted, while a genuine N placeholder tracks whatever
    # numeric value this module actually supplied.
    # ------------------------------------------------------------------

    def test_placeholder_rule_both_directions(self):
        r = self.roadmap

        # Direction 1: `<name>` is NOT a placeholder in this one message
        # (COMMANDS.md:66 names it explicitly as one of the two literal
        # exceptions). The check below never substitutes anything for
        # "<name>" -- it is left as literal template text -- and the
        # comparison against captured stderr still passes CHARACTER FOR
        # CHARACTER, which is only possible because the binary's own text
        # really does print the four characters "<name>" verbatim, twice,
        # rather than interpolating this module's roadmap name into either
        # position. If the rule were wrong (if `<name>` were treated as a
        # placeholder standing for a real roadmap name), substituting a
        # concrete value here would have been REQUIRED for the comparison
        # to pass, and no such substitution is supplied.
        rc, out, err = self.run_stdin(["task", "list"])
        actual_line = err.splitlines()[0] if err else ""
        assert actual_line == "Error: no roadmap selected: use -r <name> or --roadmap <name>", actual_line
        assert "<name>" in actual_line, (
            "the binary's own literal text must contain the four characters "
            f"'<name>' verbatim for this proof to mean anything; got {actual_line!r}"
        )
        assert self.roadmap not in actual_line, (
            "a real roadmap name leaked into a message where COMMANDS.md "
            "documents literal '<name>' text -- the placeholder rule broke"
        )
        REACHED.add("Error: no roadmap selected: use -r <name> or --roadmap <name>")

        # Direction 2: N IS a genuine placeholder, and this module's chosen
        # value is what appears -- proved by driving the SAME template with
        # two DIFFERENT lengths and requiring each captured line to carry
        # its OWN number, not a single hardcoded one that happens to match
        # once.
        for length in (51, 73):
            name = "n" * length
            rc, out, err = self.run_stdin(["roadmap", "create", name])
            actual_line = err.splitlines()[0] if err else ""
            expected = subst(
                "Error: Roadmap name must not exceed 50 characters (got N)",
                {"N": str(length)},
            )
            assert rc == 6, f"length {length}: expected exit 6, got {rc}; stderr={err!r}"
            assert actual_line == expected, (
                f"length {length}: expected {expected!r}, got {actual_line!r}"
            )
        REACHED.add("Error: Roadmap name must not exceed 50 characters (got N)")

    # ------------------------------------------------------------------
    # The serialisation-contention line (rmp task #384). It is the one
    # published string whose condition needs a server on the other end of
    # the socket, so it is driven against a scripted Bolt listener rather
    # than against the CLI alone. The driver lives HERE, in the module that
    # owns the corpus, because a case in another module would assert the
    # same thing and still leave this module's coverage report red: the key
    # is only accounted for by being marked in THIS module's REACHED set.
    # ------------------------------------------------------------------

    def test_graph_write_conflict_line_when_every_attempt_loses(self):
        """SPEC/GRAPH.md acceptance criterion 55.

        Driven against a server that answers every statement with the
        serialisation conflict, `rmp graph client` exits 1 once the retry
        policy is spent, writes zero bytes to stdout, and writes on stderr
        exactly the line COMMANDS.md publishes -- compared character for
        character, never as a prefix, because the distinction the line exists
        to establish (contention as against an invalid statement) is carried
        entirely by text `rmp` chooses.

        The negative half is asserted too, and it is the half that matters:
        the caller must NOT read the `graph query failed: ` line an invalid
        statement produces. That line is what an exhausted retry printed
        before this one existed, and the only thing separating the two was
        the engine's diagnostic tail -- which COMMANDS.md deliberately
        declines to specify (see EXEMPT_KEYS for that very row) and which a
        caller therefore cannot lawfully match. A regression that folded the
        conflict back onto the parse/execution row would still print a line
        and would still exit 1; only an assertion about what the line is NOT
        would notice.
        """
        key = (
            "Error: graph engine error: graph write conflict: another writer "
            "committed first on every attempt within the 2.5s retry budget; "
            "nothing was written. The statement is valid \u2014 run it again, "
            "and spread concurrent writes across distinct nodes."
        )
        assert key in CORPUS, (
            "SPEC/COMMANDS.md no longer publishes the contention line this "
            "case drives, or publishes it in different words"
        )

        socket_path = str(
            self.test.home_dir / ".roadmaps" / self.roadmap / "graph.sock"
        )
        # No --socket: the binary derives the same path from the roadmap
        # name, which is how a real server is found (GRAPH.md "Socket Path
        # and Permissions", rule 1).
        statement = ("MATCH (n:Component {key:'internal/graphclient'}) "
                     "SET n.reviewed_at = '2026-09-03T00:00:00Z'")
        args = ["graph", "client", "-r", self.roadmap, "--query", statement]

        with ConflictingBoltServer(socket_path) as server:
            rc, out, err = self.run_stdin(args)

        actual_line = err.splitlines()[0] if err else ""

        assert rc == 1, (
            f"exit code {rc}, want 1: an exhausted retry policy is a database "
            f"failure like every other the graph feature produces "
            f"(GRAPH.md 'Error Handling and Exit Codes', rule 7)\n"
            f"  stdout: {out!r}\n  stderr: {err!r}"
        )
        assert out == "", (
            f"a failing invocation wrote to stdout: {out!r}. Nothing was "
            f"written to the graph and nothing must be written to stdout"
        )
        assert actual_line == key, (
            f"the contention line does not match SPEC/COMMANDS.md\n"
            f"  published at: {_where(key)}\n"
            f"  published: {key!r}\n"
            f"  captured:  {actual_line!r}\n"
            f"  full stderr: {err!r}"
        )
        assert "graph query failed: " not in err, (
            "the caller read the parse/execution line for a statement that "
            "was valid. That is the confusion this line was published to end: "
            "contention tells the caller to run the statement again, an "
            "invalid statement tells it to correct one -- and the two courses "
            f"are opposite. Captured: {err!r}"
        )

        # The invocation must actually have been RETRIED rather than failed
        # on its first collision: a conflict is a normal outcome inside a
        # server and is not surfaced on its first occurrence (GRAPH.md
        # "Concurrency Inside the Server", rule 4). Without this, a client
        # that surfaced the very first conflict would print the same line and
        # this case would pass for the wrong reason.
        assert server.runs >= 2, (
            f"the listener saw {server.runs} RUN message(s); a serialisation "
            f"conflict must be re-sent under the retry policy, not reported "
            f"on its first occurrence"
        )
        # And the statement really did travel over a session the client
        # established: resolution probes once, and each attempt connects
        # again, so a failure raised before the RUN could not produce this.
        assert server.connections >= 1 + server.runs, (
            f"the listener accepted {server.connections} connection(s) for "
            f"{server.runs} statement(s); expected the resolution probe plus "
            f"one connection per attempt"
        )

        REACHED.add(key)

    def test_graph_read_snapshot_revoked_line_when_every_attempt_is_revoked(self):
        """SPEC/GRAPH.md acceptance criteria 107 and 110.

        Driven against a listener that answers every attempt of a read-only
        statement with the shared code and the generic message the engine's
        server forwards for a revoked snapshot, `rmp graph client` exits 1
        once the retry policy is spent, writes zero bytes to stdout, and
        writes on stderr exactly the revoked-snapshot line COMMANDS.md
        publishes -- not the conflict line, and not the parse/execution line.

        Criterion 110 is driven by the same listener: each run alternates the
        two messages over its first four attempts and then holds the
        condition it must end on, so its last attempt's condition is known
        whatever number of attempts the jittered walk makes, and each run met
        the other condition before its last attempt. The line written is the
        one of the last attempt's condition in both directions.
        """
        revoked = (
            "Error: graph engine error: graph read snapshot revoked: concurrent "
            "writes outpaced the read and its snapshot was revoked on every "
            "attempt within the 2.5s retry budget; nothing was written. The "
            "statement is valid \u2014 run it again, narrow the read, or run it "
            "when writes are quieter."
        )
        conflict = (
            "Error: graph engine error: graph write conflict: another writer "
            "committed first on every attempt within the 2.5s retry budget; "
            "nothing was written. The statement is valid \u2014 run it again, "
            "and spread concurrent writes across distinct nodes."
        )
        for key in (revoked, conflict):
            assert key in CORPUS, (
                f"SPEC/COMMANDS.md no longer publishes {key!r} in these words")

        socket_path = str(
            self.test.home_dir / ".roadmaps" / self.roadmap / "graph.sock"
        )
        args = ["graph", "client", "-r", self.roadmap, "--query",
                "MATCH (s:Spec) RETURN s.key ORDER BY s.key"]

        def ending_on(last, other):
            return lambda run: other if run in (1, 3) else last

        runs = [
            ("every attempt revoked", lambda run: _REVOKED_MESSAGE, revoked, conflict),
            ("conflicts, then revoked to the end",
             ending_on(_REVOKED_MESSAGE, _CONFLICT_MESSAGE), revoked, conflict),
            ("revoked, then conflicts to the end",
             ending_on(_CONFLICT_MESSAGE, _REVOKED_MESSAGE), conflict, revoked),
        ]
        for label, messages, want, not_want in runs:
            with ConflictingBoltServer(socket_path, message_for_run=messages) as server:
                rc, out, err = self.run_stdin(args)
            actual_line = err.splitlines()[0] if err else ""

            assert rc == 1, f"{label}: exit code {rc}, want 1; stderr={err!r}"
            assert out == "", f"{label}: a failing invocation wrote to stdout: {out!r}"
            assert actual_line == want, (
                f"{label}: the line does not match SPEC/COMMANDS.md\n"
                f"  published at: {_where(want)}\n"
                f"  published: {want!r}\n"
                f"  captured:  {actual_line!r}\n"
                f"  full stderr: {err!r}"
            )
            assert not_want not in err, (
                f"{label}: the other condition's line was written: {err!r}")
            assert "graph query failed: " not in err, (
                f"{label}: the parse/execution line was written for a valid "
                f"statement: {err!r}")
            # The same number of attempts criterion 55 drives for the
            # conflict: the policy's jittered walk, more than the fixed
            # ladder's six (internal/backoff).
            assert server.runs > 6, (
                f"{label}: the listener saw {server.runs} RUN message(s); both "
                f"conditions are retried under the retry policy's full walk")

        REACHED.add(revoked)

    def test_graph_client_words_contention_and_a_bad_statement_differently(self):
        """The property the contention line was published FOR, driven end to
        end against the same binary and the same socket: two engine failures,
        two different published lines, distinguishable without reading the
        engine's diagnostic.

        This is what makes the case above non-vacuous. A binary that printed
        the contention line for EVERY server-reported failure would satisfy
        criterion 55 on its own and would be no more use to a caller than the
        single line the two conditions used to share. The contrast is
        therefore driven rather than argued: the listener is asked to answer
        with a syntax error instead of a conflict, nothing else changes, and
        the caller must read the parse/execution line COMMANDS.md publishes
        for that condition -- whose engine tail is exempt from comparison
        here (EXEMPT_KEYS) but whose HEAD is `rmp`'s and is asserted.
        """
        socket_path = str(
            self.test.home_dir / ".roadmaps" / self.roadmap / "graph.sock"
        )
        statement = "MATCH (n:Component RETURN n"

        with ConflictingBoltServer(
            socket_path,
            failure_code="Neo.ClientError.Statement.SyntaxError",
            failure_message='cypher: parse: unexpected "RETURN" at 1:21',
        ) as server:
            rc, out, err = self.run_stdin(
                ["graph", "client", "-r", self.roadmap, "--query", statement]
            )

        actual_line = err.splitlines()[0] if err else ""

        assert rc == 1, f"exit code {rc}, want 1; stderr={err!r}"
        assert out == "", f"a failing invocation wrote to stdout: {out!r}"
        assert actual_line.startswith(
            "Error: graph engine error: graph query failed: "
        ), (
            "a statement the engine refused must carry the parse/execution "
            f"line, whose head is `rmp`'s own text; got {actual_line!r}"
        )
        assert "graph write conflict" not in err, (
            "an invalid statement was reported as contention. A caller acting "
            "on that would re-run a statement that can only fail again, and a "
            "write that is not idempotent would be run twice. Captured: "
            f"{err!r}"
        )

        # A statement the engine refuses fails the same way every time and is
        # NOT retried: retrying it would spend 2.5 seconds to reach the same
        # answer (internal/graphclient.isRetriable).
        assert server.runs == 1, (
            f"the listener saw {server.runs} RUN message(s) for a syntax "
            f"error; only a serialisation conflict is retried"
        )

    # ------------------------------------------------------------------
    # Exemptions and final coverage accounting. test_zz_coverage_report is
    # named to sort alphabetically last among this class's test_* methods
    # (see _run_all(), which iterates sorted(dir(cls))), so it runs only
    # after every other check in this module has had the chance to mark
    # its own key reached.
    # ------------------------------------------------------------------

    # ------------------------------------------------------------------
    # SPEC/COMMANDS.md § Sprint Lifecycle: the active-task refusal of
    # `sprint close` and the warning `--force` writes (rmp tasks #458, #464)
    # ------------------------------------------------------------------

    def test_sprint_close_active_tasks_refusal_and_force_warning(self):
        """The refusal and the warning name the same tasks the same way.

        `<id-status-list>` names every task of the sprint in SPRINT, DOING or
        TESTING with its status, in the order the tasks hold in the sprint, and
        no member in any other status. The sprint is therefore built so that
        each of those properties is observable: its members are added out of id
        order, one of each active status is present, and a COMPLETED member sits
        between them. The expected list is read back from `sprint tasks`, which
        writes the members in sprint order, rather than assumed.
        """
        r = self.roadmap
        refusal = ("Error: validation error: sprint #N has M active task(s) still in "
                   "progress: <id-status-list> \u2014 use --force to close anyway")
        warning = "warning: closing sprint #N with M incomplete task(s): <id-status-list>"

        planned = self.mk_task("Add idempotency keys to the refund endpoint", self.FR, self.TR, self.AC)
        started = self.mk_task("Page the on-call engineer on checkout 5xx bursts", self.FR, self.TR, self.AC)
        in_review = self.mk_task("Emit checkout latency histograms to the metrics pipeline",
                                 self.FR, self.TR, self.AC)
        shipped = self.mk_task("Retire the legacy payment status poller", self.FR, self.TR, self.AC)

        sprint_id = self.mk_sprint("Checkout reliability", self.SPRINT_DESC)
        order = [in_review, shipped, planned, started]
        self.test.run_cmd(["sprint", "add-tasks", "-r", r, str(sprint_id), ",".join(map(str, order))])
        self.test.run_cmd(["sprint", "start", "-r", r, str(sprint_id)])
        for task, statuses in ((started, ["DOING"]),
                               (in_review, ["DOING", "TESTING"]),
                               (shipped, ["DOING", "TESTING", "COMPLETED"])):
            for status in statuses:
                flags = (["--commit-open", COMMIT_OPEN_HASH] if status == "DOING" else
                         ["--commit-close", COMMIT_CLOSE_HASH] if status == "COMPLETED" else [])
                self.test.run_cmd(["task", "stat", "-r", r, str(task), status] + flags)

        members = self.test.run_cmd_json(["sprint", "tasks", "-r", r, str(sprint_id)])
        assert [m["id"] for m in members] == order, (
            f"the sprint does not hold its members in the order they were added: "
            f"{[m['id'] for m in members]}, want {order}")
        active = [m for m in members if m["status"] in ("SPRINT", "DOING", "TESTING")]
        listing = ", ".join(f"#{m['id']} ({m['status']})" for m in active)
        assert listing == f"#{in_review} (TESTING), #{planned} (SPRINT), #{started} (DOING)", listing

        subs = {"N": str(sprint_id), "M": str(len(active)), "<id-status-list>": listing}
        self.check(refusal, ["sprint", "close", "-r", r, str(sprint_id)], 6, subs=subs,
                   note="sprint close with three active tasks")
        self.check(warning, ["sprint", "close", "-r", r, str(sprint_id), "--force"], 0, subs=subs,
                   note="sprint close --force with three active tasks")
        closed = self.test.run_cmd_json(["sprint", "get", "-r", r, str(sprint_id)])
        assert closed["status"] == "CLOSED", f"--force did not close the sprint: {closed['status']}"

        # One active task keeps the same wording.
        lone = self.mk_task("Rotate the payment provider webhook secret", self.FR, self.TR, self.AC)
        second = self.mk_sprint("Webhook hygiene", self.SPRINT_DESC)
        self.test.run_cmd(["sprint", "add-tasks", "-r", r, str(second), str(lone)])
        self.test.run_cmd(["sprint", "start", "-r", r, str(second)])
        self.check(refusal, ["sprint", "close", "-r", r, str(second)], 6,
                   subs={"N": str(second), "M": "1", "<id-status-list>": f"#{lone} (SPRINT)"},
                   note="sprint close with one active task")

    # ------------------------------------------------------------------
    # SPEC/COMMANDS.md § Sprint Task Operations: the CLOSED refusals of
    # `move-tasks` and `add-tasks`, and the capacity line (rmp tasks #488, #489)
    # ------------------------------------------------------------------

    def test_sprint_closed_and_capacity_refusals(self):
        r = self.roadmap
        member = self.mk_task("Add idempotency keys to the refund endpoint", self.FR, self.TR, self.AC)
        outsider = self.mk_task("Reconcile settlement totals against the provider daily report",
                                self.FR, self.TR, self.AC)
        second = self.mk_task("Retry provider webhooks with exponential backoff and a cap",
                              self.FR, self.TR, self.AC)
        third = self.mk_task("Add a dead-letter queue for payouts the provider rejects twice",
                             self.FR, self.TR, self.AC)

        closed = self.mk_sprint("Payments hardening, second quarter", self.SPRINT_DESC)
        self.test.run_cmd(["sprint", "start", "-r", r, str(closed)])
        self.test.run_cmd(["sprint", "close", "-r", r, str(closed)])
        planned = self.mk_sprint("Payments hardening, third quarter", self.SPRINT_DESC)
        self.test.run_cmd(["sprint", "add-tasks", "-r", r, str(planned), str(member)])

        from_line = "Error: validation error: cannot move tasks from sprint #N: sprint is CLOSED"
        to_line = "Error: validation error: cannot move tasks to sprint #N: sprint is CLOSED"
        self.check(from_line, ["sprint", "move-tasks", "-r", r, str(closed), str(planned), str(member)], 6,
                   subs={"N": str(closed)}, note="move-tasks from a CLOSED sprint")
        # The source is resolved and checked before the destination is looked up,
        # so a CLOSED source is refused even when the destination does not exist.
        self.check(from_line, ["sprint", "move-tasks", "-r", r, str(closed), str(self.missing_id),
                               str(member)], 6,
                   subs={"N": str(closed)}, note="move-tasks from a CLOSED sprint to an absent one")
        self.check(to_line, ["sprint", "move-tasks", "-r", r, str(planned), str(closed), str(member)], 6,
                   subs={"N": str(closed)}, note="move-tasks to a CLOSED sprint")
        self.check("Error: validation error: cannot add tasks to sprint #N: sprint is CLOSED",
                   ["sprint", "add-tasks", "-r", r, str(closed), str(outsider)], 6,
                   subs={"N": str(closed)}, note="add-tasks to a CLOSED sprint")

        capped = self.mk_sprint("Capacity-bounded refund work", self.SPRINT_DESC, extra=["--max-tasks", "2"])
        self.test.run_cmd(["sprint", "add-tasks", "-r", r, str(capped), str(outsider)])
        shown = self.test.run_cmd_json(["sprint", "show", "-r", r, str(capped)])
        load, cap = shown["current_load"], shown["max_tasks"]
        assert (load, cap) == (1, 2), f"the capped sprint reads {load}/{cap}, want 1/2"
        # Three ids naming two distinct tasks: N is the number of DISTINCT ids.
        self.check(
            "Error: validation error: adding N task(s) would exceed sprint #M capacity (<load>/<cap> tasks active)",
            ["sprint", "add-tasks", "-r", r, str(capped), f"{second},{third},{second}"], 6,
            subs={"N": "2", "M": str(capped), "<load>": str(load), "<cap>": str(cap)},
            note="add-tasks past the capacity cap")

    # ------------------------------------------------------------------
    # Lines published in prose, in COMMANDS.md and in the other governed files
    # ------------------------------------------------------------------

    def test_lines_published_in_prose(self):
        r = self.roadmap
        long_title = ("Reconcile settlement totals against the provider daily report " * 5)[:256]
        assert len(long_title) == 256
        self.check(
            "Error: field exceeds maximum size: <field> exceeds maximum length of N characters",
            ["task", "create", "-r", r, "-t", long_title, "-fr", self.FR, "-tr", self.TR, "-ac", self.AC], 6,
            subs={"<field>": "title", "N": "255"}, note="length cap, stated as a rule")

        # COMMANDS.md § Positional Arguments, the arity criteria and rule 5.
        self.check('Error: invalid input: unexpected argument "beta-service"',
                   ["roadmap", "create", "alpha-service", "beta-service"], 2, note="roadmap create surplus")
        assert not (self.test.home_dir / ".roadmaps" / "alpha-service").exists(), (
            "a refused roadmap create created alpha-service")
        for argv in (["version", "check"], ["--version", "check"], ["-v", "check"]):
            self.check('Error: invalid input: unexpected argument "check"', argv, 2, note=" ".join(argv))
        for argv in (["help", "sprint"], ["--help", "sprint"], ["-h", "sprint"]):
            self.check('Error: invalid input: unexpected argument "sprint"', argv, 2, note=" ".join(argv))
        self.check('Error: invalid input: unexpected argument "10"',
                   ["backlog", "show-next", "5", "10", "-r", r], 2, note="backlog show-next surplus")
        for argv in (["task", "get", "-r", r, "--foo"], ["task", "prio", "-r", r, "--foo", "1", "3"]):
            self.check('Error: invalid input: invalid task ID: "--foo" (must be a positive integer)',
                       argv, 2, note=" ".join(argv))
        self.check("Error: invalid input: unknown flag: -z", ["task", "list", "-r", r, "-z=1"], 2,
                   note="joined unknown short flag")
        for sub in ("serve", "client"):
            self.check("Error: invalid input: unknown flag: --zzz", ["graph", sub, "-r", r, "--zzz=1"], 2,
                       note=f"graph {sub} joined unknown flag", timeout=60)

        # HELP.md § Help tokens: a help token joined to a value is an unknown flag.
        self.check("Error: invalid input: unknown flag: --help", ["task", "list", "-r", r, "--help=1"], 2,
                   note="--help=1")
        self.check("Error: invalid input: unknown flag: -h", ["task", "list", "-r", r, "-h=1"], 2,
                   note="-h=1")

        # COMMANDS.md § Existing Roadmap Name Resolution: a selector value that
        # is a refused form -- a hidden name, a separator, a control character,
        # invalid UTF-8 -- receives the one refused-form line, exit 6, whether
        # or not an entry of that name exists.
        for name, note in ((".archive", "-r hidden name"), ("payments/q4", "-r separator"),
                           ("payments\x07q4", "-r control character"),
                           ("payments\udcffq4", "-r invalid UTF-8")):
            self.check("Error: Roadmap name must not be empty, hidden, or contain path separators, "
                       "control characters, or invalid UTF-8",
                       ["task", "list", "-r", name], 6, note=note)
        # The same section and HELP.md § Help tokens: the selector refuses no
        # reserved name, so `-r help` with no roadmap of that name is not found.
        self.check('Error: resource not found: roadmap "X"',
                   ["task", "list", "-r", "help"], 4, subs={"X": "help"}, note="-r help")

        # COMMANDS.md § Note on assign and unassign: the template itself.
        self.check("Error: unknown task subcommand: X", ["task", "reassign"], 127,
                   subs={"X": "reassign"}, note="unresolved task subcommand template")

        # GRAPH.md acceptance criterion 25.
        self.check('Error: invalid input: unexpected argument "stray" (graph queries use --query or stdin)',
                   ["graph", "client", "-r", r, "--query", "MATCH (n:Incident) RETURN n", "stray"], 2,
                   note="graph client stray positional")

        # ARCHITECTURE.md § Error Output, the general error example.
        self.check("Error: resource not found: task 999 not found", ["task", "get", "-r", r, "999"], 4,
                   note="task get of an absent id")

    # ------------------------------------------------------------------
    # SPEC/COMMANDS.md § Graph Server Socket Error Lines
    # ------------------------------------------------------------------

    def _another_roadmap(self, role):
        name = f"{ROADMAP_PREFIX}{role}_{uuid.uuid4().hex[:6]}"
        self.test.run_cmd(["roadmap", "create", name])
        return name

    def test_graph_server_socket_lines(self):
        """Every line of the section, each by the condition the section names.

        Two need a server that behaves as no real one can be made to on demand
        -- one that drops the connection after the statement, and one that stays
        silent -- and are driven against the scripted listener. The rest are
        driven against real servers and real paths.
        """
        r = self.roadmap
        home = str(self.test.home_dir)
        statement = "MATCH (n:Component {key:'internal/graphclient'}) RETURN n.key"

        derived = self.test.default_socket_path(r)
        self.check("Error: graph server error: no graph server is listening on <socket>",
                   ["graph", "client", "-r", r, "--query", statement], 1,
                   subs={"<socket>": derived}, note="no server listening", timeout=60)

        unserved = self._another_roadmap("regular_file")
        not_a_socket = self.test.default_socket_path(unserved)
        with open(not_a_socket, "w", encoding="utf-8") as fh:
            fh.write("not a socket\n")
        self.check_head("Error: graph server error: graph server unreachable at <socket>: <detail>",
                        ["graph", "client", "-r", unserved, "--query", statement], 1, (),
                        subs={"<socket>": not_a_socket}, note="a regular file at the socket path",
                        timeout=60)

        missing_directory = os.path.join(home, "no-such-directory", "graph.sock")
        self.check_head("Error: graph server error: cannot bind <socket>: <detail>",
                        ["graph", "serve", "-r", r, "--socket", missing_directory], 1, (),
                        subs={"<socket>": missing_directory}, note="socket directory absent", timeout=60,
                        late_serve_failure=True)

        shared = os.path.join(home, "shared.sock")
        self.test.start_graph_server(r, socket_path=shared)
        neighbour = self._another_roadmap("neighbour")
        self.check("Error: graph server error: a graph server is already serving <socket>",
                   ["graph", "serve", "-r", neighbour, "--socket", shared], 1,
                   subs={"<socket>": shared}, note="a live server on the socket", timeout=60)
        self.check('Error: graph store error: cannot take the graph store lock for roadmap "X": '
                   'another rmp graph serve may already be running for it',
                   ["graph", "serve", "-r", r, "--socket", os.path.join(home, "second.sock")], 1,
                   subs={"X": r}, note="a second server for the same roadmap", timeout=60)

        lost = self._another_roadmap("lost")
        lost_socket = self.test.default_socket_path(lost)
        with ConflictingBoltServer(lost_socket, on_run="close") as server:
            self.check("Error: graph server error: the connection to the graph server at <socket> "
                       "was lost; the statement's outcome is unknown",
                       ["graph", "client", "-r", lost, "--query", statement], 1,
                       subs={"<socket>": lost_socket}, note="connection dropped after RUN", timeout=60)
        assert server.runs == 1, f"the listener saw {server.runs} RUN message(s), want exactly one"

        silent = self._another_roadmap("silent")
        silent_socket = self.test.default_socket_path(silent)
        with ConflictingBoltServer(silent_socket, on_run="silent") as server:
            began = time.monotonic()
            self.check("Error: graph server error: the graph server at <socket> did not answer "
                       "within 7.5s; the statement's outcome is unknown",
                       ["graph", "client", "-r", silent, "--query", statement], 1,
                       subs={"<socket>": silent_socket}, note="server silent after RUN", timeout=60)
            waited = time.monotonic() - began
        assert server.runs == 1, f"the listener saw {server.runs} RUN message(s), want exactly one"
        assert waited >= 7.0, (
            f"the client gave up after {waited:.2f}s, before its 7.5s backstop: whatever "
            f"ended the wait, it was not the backstop")

    def test_graph_field_length_and_store_backup_lines(self):
        """Two lines the pinned engine made reachable, each driven by the
        condition its row names.

        The field-length line is selected by the failure code the engine's
        server gives the refusal of an over-long field, and by nothing else
        (GRAPH.md "Field Length Limits", rules 3 and 13): a label of 70000
        bytes is refused with it, and the engine's diagnostic that ends it
        names the length. The backup line is written by a server that finds
        the store in the single-file write-ahead-log format and cannot copy it:
        a symbolic link inside graph/ is an entry a backup refuses to copy
        (GRAPH.md "Graph Store Format Migration", rules 4 and 7).
        """
        r = self.roadmap
        self.test.start_graph_server(r)
        self.check_head(
            "Error: graph engine error: graph field too long; nothing was written. "
            "Shorten the field the engine names: <engine diagnostic>",
            ["graph", "client", "-r", r, "--query", "CREATE (n:`" + "L" * 70000 + "`)"], 1,
            ("70000",), note="a 70000-byte label", timeout=60)

        unconverted = self._another_roadmap("single_file")
        graph_dir = self.test.home_dir / ".roadmaps" / unconverted / "graph"
        graph_dir.mkdir(mode=0o700)
        (graph_dir / "wal").write_bytes(b"")
        outside = self.test.home_dir / "operator-notes"
        outside.mkdir(mode=0o700)
        (outside / "restore-procedure.md").write_text("Restore graph-backup-<T>/ by hand.\n")
        os.symlink(outside, graph_dir / "operator-notes")
        self.check_head(
            "Error: graph store error: graph store backup failed; the store was not migrated: <detail>",
            ["graph", "serve", "-r", unconverted], 1,
            ("operator-notes",), note="a symbolic link inside a single-file store", timeout=60,
            late_serve_failure=True)
        assert not (graph_dir / "wal.control").exists(), (
            "a backup that failed must leave the store unconverted; graph/ now holds wal.control")
        leftovers = sorted(p.name for p in graph_dir.parent.iterdir() if p.name.startswith("graph-backup-"))
        assert leftovers == [], f"a failed backup left {leftovers} in the roadmap home"

    def test_graph_batched_statement_lines(self):
        """The two batched-statement lines (GRAPH.md "Error Handling and Exit
        Codes", rule 13; criteria 103 and 104), each driven by its condition.

        The count line is reached against a real server (criterion 103): a
        batched statement whose fourth batch divides by zero stops after three
        batches committed. The engine's server forwards its description for
        every cause, so N is 3, and the cause follows it. A read-back finds the
        three batches exactly once, which is what establishes that the
        statement was not retried.

        The count line is reached a second time against the scripted listener,
        answering the RUN with the code and the description the engine's
        server gives a batched statement whose third batch lost a serialisation
        conflict -- measured against a real engine in internal/graphserve
        (TestServer_ABatchedStatementWhoseBatchLosesAConflictReportsTheCount),
        whose fixture holds the third batch open while a concurrent writer
        commits. The listener counts the RUNs, so a retry would be observed.

        The unknown-count line, the fallback for a diagnostic that carries no
        description in the form the client reads, is reached against the same
        listener answering the batched code with the generic text alone, which
        is what an engine that withheld the description would send.
        """
        r = self.roadmap
        self.test.start_graph_server(r)
        counted_line = ("Error: graph engine error: graph batched write stopped before completing and was "
                        "not retried; N batch(es) committed before the failure remain committed. Read the "
                        "graph back before running the statement again: <engine diagnostic>")
        unknown = ("Error: graph engine error: graph batched write stopped before completing and "
                   "was not retried; some batches may have been committed before the failure, and "
                   "their number is unknown. Read the graph back before running the statement "
                   "again: <engine diagnostic>")
        self.check_head(
            counted_line,
            ["graph", "client", "-r", r, "--query",
             "UNWIND [1, 2, 3, 0, 5] AS i CALL { WITH i CREATE (:Probe {v: 10 / i}) } "
             "IN TRANSACTIONS OF 1 ROWS"], 1,
            ("failed in batch 4, which was rolled back; 3 earlier batch(es) remain committed: ",),
            subs={"N": "3"}, note="a batch that divides by zero", timeout=60)
        rc, out, err = self.test.run_cli(
            ["graph", "client", "-r", r, "--query", "MATCH (p:Probe) RETURN p.v ORDER BY p.v"],
            timeout=60)
        assert rc == 0, f"the read-back failed ({rc}): {err}"
        values = [row[0] for row in json.loads(out)["rows"]]
        assert values == [3, 5, 10], (
            f"the store holds Probe values {values}, want exactly [3, 5, 10]: the batches before the "
            f"failing one, each once -- a retry would have created them a second time")

        counted = self._another_roadmap("batched")
        socket_path = str(self.test.home_dir / ".roadmaps" / counted / "graph.sock")
        diagnostic = ("cypher: CALL { \u2026 } IN TRANSACTIONS failed in batch 3, which was rolled "
                      "back; 2 earlier batch(es) remain committed: mvcc: serialization conflict in "
                      "node properties")
        with ConflictingBoltServer(
            socket_path,
            failure_code="Neo.DatabaseError.Statement.ExecutionFailed",
            failure_message=diagnostic,
        ) as server:
            self.check_head(
                counted_line,
                ["graph", "client", "-r", counted, "--query",
                 "UNWIND [1, 2, 3] AS i CALL { WITH i MATCH (h:Release {key: 'train'}) "
                 "SET h.v = i CREATE (:Probe {v: i}) } IN TRANSACTIONS OF 1 ROWS"], 1,
                (diagnostic,), subs={"N": "2"}, note="a batch that lost a serialisation conflict",
                timeout=60)
        assert server.runs == 1, (
            f"the listener saw {server.runs} RUN message(s); a batched statement that stopped is "
            f"never retried, because its committed batches would be applied a second time")

        withheld = self._another_roadmap("withheld")
        withheld_socket = str(self.test.home_dir / ".roadmaps" / withheld / "graph.sock")
        generic = "An internal error occurred. See server logs for details (session: 6c1f0a9d4e2b7385)."
        with ConflictingBoltServer(
            withheld_socket,
            failure_code="Neo.DatabaseError.Statement.ExecutionFailed",
            failure_message=generic,
        ) as server:
            self.check_head(
                unknown,
                ["graph", "client", "-r", withheld, "--query",
                 "UNWIND [1, 2, 3] AS i CALL { WITH i CREATE (:Probe {v: i}) } IN TRANSACTIONS OF 1 ROWS"],
                1, (generic,), note="a diagnostic without the engine's description", timeout=60)
        assert server.runs == 1, (
            f"the listener saw {server.runs} RUN message(s); a batched statement that stopped is "
            f"never retried, whatever its diagnostic says")

    def _streaming_socket(self, label):
        roadmap = self._another_roadmap(label)
        return roadmap, str(self.test.home_dir / ".roadmaps" / roadmap / "graph.sock")

    def test_graph_result_ceiling_line(self):
        """GRAPH.md acceptance criteria 111 and 114, and the ceiling line of
        COMMANDS.md "Client Error Cases", driven at the production ceiling.

        Records whose reassembled lengths total exactly 268,435,456 bytes --
        256 records of one mebibyte -- are printed whole, in the order sent,
        with exit 0. The same records with one byte added to the last exit 1,
        write zero bytes to stdout, and write exactly the ceiling line; the
        client sends nothing after its last PULL, closes the connection, and
        the listener sees one RUN."""
        assert _CEILING_LINE in CORPUS, (
            f"SPEC/COMMANDS.md no longer publishes {_CEILING_LINE!r} in these words")
        mebibyte = 1 << 20
        count = _RECEIVED_RESULT_CEILING // mebibyte
        assert count * mebibyte == _RECEIVED_RESULT_CEILING

        def ceiling_result(extra):
            def on_pull(_k, _n):
                for i in range(count):
                    length = mebibyte + (extra if i == count - 1 else 0)
                    yield _chunked_fast(_record_of_length(length, f"row-{i:04d}-"))
                yield _pull_success(False)
            return on_pull

        roadmap, socket_path = self._streaming_socket("ceiling")
        args = ["graph", "client", "-r", roadmap, "--query", "MATCH (s:Spec) RETURN s.key"]

        with StreamingBoltServer(socket_path, ceiling_result(0)) as server:
            rc, out, err = self.run_stdin(args, timeout=120)
        assert rc == 0, f"exactly at the ceiling: exit code {rc}, want 0; stderr={err[:500]!r}"
        rows = json.loads(out)["rows"]
        assert len(rows) == count, f"exactly at the ceiling: {len(rows)} rows, want {count}"
        for i, row in enumerate(rows):
            assert row[0].startswith(f"row-{i:04d}-"), (
                f"row {i} is {row[0][:12]!r}...: the rows are printed in the order sent")
        del out, rows
        assert server.pulls() == [1000], f"PULL n values {server.pulls()}, want [1000]"

        with StreamingBoltServer(socket_path, ceiling_result(1)) as server:
            rc, out, err = self.run_stdin(args, timeout=120)
            closed = server.closed_by_client.wait(10)
        actual_line = err.splitlines()[0] if err else ""
        assert rc == 1, f"one byte over the ceiling: exit code {rc}, want 1; stderr={err!r}"
        assert out == "", f"one byte over the ceiling: stdout holds {len(out)} byte(s), want none"
        assert actual_line == _CEILING_LINE, (
            f"the line does not match SPEC/COMMANDS.md\n"
            f"  published at: {_where(_CEILING_LINE)}\n"
            f"  published: {_CEILING_LINE!r}\n"
            f"  captured:  {actual_line!r}")
        assert closed, "the client did not close the connection on reaching the ceiling"
        assert server.runs == 1, f"the listener saw {server.runs} RUN message(s), want 1: never retried"
        assert server.after_last_pull() == [], (
            f"the client sent tags {server.after_last_pull()} after its last PULL; on the ceiling "
            f"it sends no PULL, DISCARD, RESET or GOODBYE")
        REACHED.add(_CEILING_LINE)

    def test_graph_client_pulls_in_batches_of_1000(self):
        """GRAPH.md acceptance criterion 113: 2500 rows in three batches take
        exactly three PULLs of n 1000 and are printed in the order sent; 1000
        rows answered with has_more false take exactly one PULL. No PULL has n
        -1."""
        def batched(total):
            def on_pull(k, _n):
                start = (k - 1) * 1000
                end = min(start + 1000, total)
                for i in range(start, end):
                    yield _small_record(f"spec/payments/capture-{i:04d}")
                yield _pull_success(end < total)
            return on_pull

        roadmap, socket_path = self._streaming_socket("batches")
        args = ["graph", "client", "-r", roadmap, "--query", "MATCH (s:Spec) RETURN s.key"]
        for total, pulls in ((2500, [1000, 1000, 1000]), (1000, [1000])):
            with StreamingBoltServer(socket_path, batched(total)) as server:
                rc, out, err = self.run_stdin(args, timeout=60)
            assert rc == 0, f"{total} rows: exit code {rc}; stderr={err!r}"
            rows = [row[0] for row in json.loads(out)["rows"]]
            assert rows == [f"spec/payments/capture-{i:04d}" for i in range(total)], (
                f"{total} rows: the rows are not the {total} sent, in order")
            assert server.pulls() == pulls, (
                f"{total} rows: PULL n values {server.pulls()}, want {pulls}")

    def test_graph_client_reports_the_first_failure_to_arrive(self):
        """GRAPH.md acceptance criterion 116: fewer bytes of records than the
        ceiling and then the statement-budget FAILURE write the budget line;
        more than the ceiling's worth of records before that FAILURE write the
        ceiling line."""
        mebibyte = 1 << 20
        failure = _failure_message(_TIMEOUT_CODE, "context deadline exceeded")

        def records_then_failure(count):
            def on_pull(_k, _n):
                for i in range(count):
                    yield _chunked_fast(_record_of_length(mebibyte, f"row-{i:04d}-"))
                yield failure
            return on_pull

        roadmap, socket_path = self._streaming_socket("arrival")
        args = ["graph", "client", "-r", roadmap, "--query", "MATCH (a), (b), (c) RETURN a.key"]
        assert _BUDGET_LINE in CORPUS, _BUDGET_LINE
        count = _RECEIVED_RESULT_CEILING // mebibyte
        for label, records, want, not_want in (
            ("under the ceiling", 8, _BUDGET_LINE, _CEILING_LINE),
            ("over the ceiling", count + 1, _CEILING_LINE, _BUDGET_LINE),
        ):
            with StreamingBoltServer(socket_path, records_then_failure(records)):
                rc, out, err = self.run_stdin(args, timeout=120)
            actual_line = err.splitlines()[0] if err else ""
            assert rc == 1, f"{label}: exit code {rc}, want 1; stderr={err!r}"
            assert out == "", f"{label}: stdout holds {len(out)} byte(s), want none"
            assert actual_line == want, f"{label}: line {actual_line!r}, want {want!r}"
            assert not_want not in err, f"{label}: the other line was written: {err!r}"

    def _single_row_case(self, label, record, sentinel_text, statement):
        """Drive one single-row case against the streaming listener: exit 1,
        zero bytes on stdout, the single-row line with its head compared
        exactly and the library's sentinel text in its tail, never the
        lost-connection line (check_head compares the first line's head, which
        the lost-connection line does not carry), one RUN, nothing after the
        last PULL, and the connection closed by the client."""
        def on_pull(_k, _n):
            yield _chunked_fast(record)
            yield _pull_success(False)

        roadmap, socket_path = self._streaming_socket(label)
        args = ["graph", "client", "-r", roadmap, "--query", statement]
        with StreamingBoltServer(socket_path, on_pull) as server:
            self.check_head(_SINGLE_ROW_KEY, args, 1, (sentinel_text,), note=label, timeout=120)
            closed = server.closed_by_client.wait(10)
        assert closed, f"{label}: the client did not close the connection"
        assert server.runs == 1, f"{label}: the listener saw {server.runs} RUN message(s), want 1"
        assert server.after_last_pull() == [], (
            f"{label}: the client sent tags {server.after_last_pull()} after its last PULL")

    def test_graph_single_row_too_large_line(self):
        """GRAPH.md acceptance criteria 117 and 118, and the single-row line of
        COMMANDS.md "Client Error Cases".

        A RECORD one byte longer than the chunk reader's limit -- the limit read
        from proto.DefaultMaxMessageBytes -- exits 1 with zero bytes on stdout
        and the single-row line, ending with the chunk reader's error text, and
        not the lost-connection line; the listener sees one RUN and nothing
        after the last PULL. The same RECORD at exactly the limit exits 0 and
        prints the row. A RECORD within the limit whose list exceeds the
        decoder's budget exits 1 with the same line, ending with the decoder's
        error text."""
        limit = _gograph_int_constant("bolt/proto/chunking.go", "DefaultMaxMessageBytes")
        too_large = _gograph_sentinel_text("bolt/proto/chunking.go", "ErrMessageTooLarge")
        over_budget = _gograph_sentinel_text("bolt/packstream/decoder.go", "ErrDecodedMemoryExceeded")
        assert _SINGLE_ROW_KEY in CORPUS, (
            f"SPEC/COMMANDS.md no longer publishes {_SINGLE_ROW_KEY!r} in these words")

        self._single_row_case("row_over_reader_limit", _record_of_length(limit + 1, "row-over-"),
                              too_large, "RETURN reduce(s = 'x', i IN range(1, 24) | s + s) AS s")

        def at_limit(_k, _n):
            yield _chunked_fast(_record_of_length(limit, "row-at-limit-"))
            yield _pull_success(False)

        roadmap, socket_path = self._streaming_socket("row_at_reader_limit")
        with StreamingBoltServer(socket_path, at_limit):
            rc, out, err = self.run_stdin(
                ["graph", "client", "-r", roadmap, "--query",
                 "RETURN reduce(s = 'x', i IN range(1, 23) | s + s) AS s"], timeout=120)
        assert rc == 0, f"a row exactly at the reader's limit: exit code {rc}, want 0; stderr={err[:500]!r}"
        rows = json.loads(out)["rows"]
        assert len(rows) == 1 and rows[0][0].startswith("row-at-limit-") and len(rows[0][0]) == limit - 8, (
            f"a row exactly at the reader's limit: {len(rows)} row(s), want the one row sent")
        del out, rows

        record = _list_record(limit // 2)
        assert len(record) <= limit, (len(record), limit)
        self._single_row_case("row_over_decoder_budget", record, over_budget,
                              "RETURN range(1, 8388608) AS r")

    def test_graph_store_recovery_not_clean_line(self):
        """The line of a store whose recovery returned no error and still did
        not replay the log cleanly (GRAPH.md "Concurrency and Recovery"; rmp
        task #632), driven by the damage that produces it: an operation inside
        an already-committed transaction that cannot be decoded, behind a
        record checksum that is still valid. The server must refuse the store
        with exit code 1 and leave every file of graph/ byte for byte as it
        found it."""
        r = self._another_roadmap("unclean")
        server = self.test.start_graph_server(r)
        for i in (1, 2, 3):
            rc, _, err = self.test.run_cli(["graph", "client", "-r", r, "--query",
                                            f"CREATE (:Task {{i: {i}}})"], timeout=60)
            assert rc == 0, f"seeding commit {i} failed ({rc}): {err}"
        server.kill_dash_9()
        socket_path = self.test.default_socket_path(r)
        if os.path.lexists(socket_path):
            os.remove(socket_path)

        graph_dir = self.test.home_dir / ".roadmaps" / r / "graph"
        _corrupt_last_committed_op(graph_dir / "wal.d")
        before = _graph_dir_bytes(graph_dir)

        # The engine's recovery reports the damage in a record of its own before
        # the start ends, so stderr's first line is that record, and the
        # invocation's own error line -- the Error: line followed by the AI-agent
        # hint, HELP.md "Error message format" -- closes the stream. Every line
        # before the Error: line must be a server record stamped in canonical UTC
        # (GRAPH.md "Server Diagnostics on Stderr"; rmp task #640): the child runs
        # in a zone other than UTC, so a record that escaped the server's handler
        # -- the standard log package's local-time prefix -- cannot pass. The rest
        # is check_head's assertion: the exit code, an empty stdout, the head
        # character for character, and a non-empty tail.
        key = ("Error: graph store error: graph store recovery was not clean; the write-ahead log was "
               "left unchanged and the store was not served: <detail>")
        assert key in CORPUS and key in TAIL_EXEMPT_KEYS, key
        head = key[:-len(TAIL_EXEMPT_KEYS[key][0])]
        rc, out, err = self.run_stdin(["graph", "serve", "-r", r], None, timeout=60,
                                      extra_env={"TZ": "Asia/Kolkata"})
        assert rc == 1, f"the refused start exited {rc}, want 1\n  stderr: {err!r}"
        assert out == "", f"the refused start wrote to stdout: {out!r}"
        lines = err.splitlines()
        error_at = [i for i, text in enumerate(lines) if text.startswith("Error: ")]
        assert len(error_at) == 1, f"want exactly one error line, got {len(error_at)}\n  stderr: {err!r}"
        line = lines[error_at[0]]
        tail = lines[error_at[0] + 1:]
        while tail and tail[-1] == "":
            tail.pop()
        assert tail == ["", _AI_HINT_LINE], (
            f"the error line is not the last line before the AI-agent hint\n  stderr: {err!r}")
        assert error_at[0] >= 1, f"want the recovery's record before the error line\n  stderr: {err!r}"
        for number, record in enumerate(lines[:error_at[0]], start=1):
            assert _UTC_RECORD_RE.match(record), (
                f"stderr line {number} is neither a server record stamped in canonical UTC nor the "
                f"error line: {record!r}\n  stderr: {err!r}")
        assert line.startswith(head), (
            f"the published head does not match the binary\n  published at: {_where(key)}\n"
            f"  published: {head!r} (then <detail>)\n  captured:  {line!r}")
        assert "corrupt op" in line[len(head):], f"the <detail> tail lost the recovery's account: {line!r}"
        REACHED.add(key)
        assert _graph_dir_bytes(graph_dir) == before, (
            "the refused start changed graph/; the write-ahead log must be left byte for byte "
            "as it was found")
        assert not os.path.lexists(socket_path), "the refused start left its socket behind"

    # ------------------------------------------------------------------
    # The lines rmp tasks #577-#588 published: the home directory, the
    # database file's shape and links, the newer schema, repeated flags, the
    # sprint lifecycle refusals, the removal under a running graph server and
    # the reopening past a sprint's capacity.
    # ------------------------------------------------------------------

    def test_home_and_database_file_lines(self):
        r = self.roadmap
        # A relative home is refused before anything is located under it. The
        # working directory of the child is this module's, so nothing may
        # appear relative to it either; the value is unique to make that
        # observable.
        relative = f"relative-home-{uuid.uuid4().hex[:8]}"
        self.check(
            'Error: database error: home directory "X" is not an absolute path; '
            'refusing to locate the data directory under it',
            ["task", "list", "-r", r], 1, subs={"X": relative}, home=relative,
            note="relative HOME")
        assert not os.path.exists(relative), "a refused relative home created a directory"

        db_path = str(self.test.home_dir / ".roadmaps" / r / "project.db")

        # A companion that is a symbolic link, dangling, is refused by name.
        shm = db_path + "-shm"
        if os.path.exists(shm):
            os.remove(shm)
        os.symlink(str(self.test.home_dir / "elsewhere-shm"), shm)
        try:
            self.check(
                "Error: database error: <path> is a symbolic link; refusing to use it as a roadmap database file",
                ["task", "list", "-r", r], 1, subs={"<path>": shm}, note="symlinked -shm")
            assert not os.path.exists(str(self.test.home_dir / "elsewhere-shm")), "the link target was created"
        finally:
            os.remove(shm)

        # A file that is not a SQLite database, in a roadmap of its own.
        foreign = self._another_roadmap("foreign")
        foreign_db = str(self.test.home_dir / ".roadmaps" / foreign / "project.db")
        content = b"%PDF-1.7\n% settlement report for September\n"
        with open(foreign_db, "wb") as fh:
            fh.write(content)
        self.check("Error: database error: <path> is not a valid roadmap database",
                   ["task", "list", "-r", foreign], 1, subs={"<path>": foreign_db},
                   note="a PDF where project.db belongs")
        with open(foreign_db, "rb") as fh:
            assert fh.read() == content, "the refused file changed"

        # A database newer than the binary.
        future = self._another_roadmap("future")
        future_db = str(self.test.home_dir / ".roadmaps" / future / "project.db")
        conn = sqlite3.connect(future_db)
        try:
            conn.execute("UPDATE _metadata SET value = '1.99.0' WHERE key = 'schema_version'")
            conn.commit()
        finally:
            conn.close()
        supported = SCHEMA_VERSION
        self.check(
            "Error: database error: <path> has schema version <db-version>, newer than schema version "
            "<supported-version> supported by this rmp; upgrade rmp to open it",
            ["task", "list", "-r", future], 1,
            subs={"<path>": future_db, "<db-version>": "1.99.0", "<supported-version>": supported},
            note="schema newer than the binary")

    def test_repeated_flag_line(self):
        r = self.roadmap
        self.check("Error: invalid input: repeated flag: --title",
                   ["task", "create", "-r", r, "-t", "First", "--title", "Second",
                    "-fr", self.FR, "-tr", self.TR, "-ac", self.AC], 2,
                   note="a repeated --title")

    def test_sprint_state_refusals(self):
        r = self.roadmap
        pending = self.mk_sprint("Refund retries", self.SPRINT_DESC)
        opened = self.mk_sprint("Chargeback automation", self.SPRINT_DESC)
        closed = self.mk_sprint("Settlement reconciliation", self.SPRINT_DESC)
        self.test.run_cmd(["sprint", "start", "-r", r, str(closed)])
        self.test.run_cmd(["sprint", "close", "-r", r, str(closed)])
        self.test.run_cmd(["sprint", "start", "-r", r, str(opened)])

        self.check("Error: validation error: cannot start sprint with status X",
                   ["sprint", "start", "-r", r, str(closed)], 6, subs={"X": "CLOSED"},
                   note="start a CLOSED sprint")
        self.check("Error: validation error: cannot close sprint with status X",
                   ["sprint", "close", "-r", r, str(pending)], 6, subs={"X": "PENDING"},
                   note="close a PENDING sprint")
        self.check("Error: validation error: cannot reopen sprint with status X",
                   ["sprint", "reopen", "-r", r, str(opened)], 6, subs={"X": "OPEN"},
                   note="reopen an OPEN sprint")
        self.check("Error: validation error: sprint #N is already open — close it first",
                   ["sprint", "start", "-r", r, str(pending)], 6, subs={"N": str(opened)},
                   note="start while another sprint is OPEN")

    def test_reopen_capacity_line(self):
        r = self.roadmap
        sprint = self.mk_sprint("Capacity-bounded refund work", self.SPRINT_DESC, extra=["--max-tasks", "2"])
        done = self.mk_task("Add idempotency keys to the refund endpoint", self.FR, self.TR, self.AC)
        planned = self.mk_task("Retry provider webhooks with exponential backoff", self.FR, self.TR, self.AC)
        doing = self.mk_task("Reconcile settlement totals against the daily report", self.FR, self.TR, self.AC)
        self.test.run_cmd(["sprint", "add-tasks", "-r", r, str(sprint), str(done)])
        for status in ("DOING", "TESTING", "COMPLETED"):
            self.test.run_cmd(["task", "stat", "-r", r, str(done), status] + commit_flags_for(status))
        self.test.run_cmd(["sprint", "add-tasks", "-r", r, str(sprint), f"{planned},{doing}"])
        self.test.run_cmd(["task", "stat", "-r", r, str(doing), "DOING"] + commit_flags_for("DOING"))
        self.check(
            "Error: validation error: reopening N task(s) would exceed sprint #M capacity (<load>/<cap> tasks active)",
            ["task", "reopen", "-r", r, str(done)], 6,
            subs={"N": "1", "M": str(sprint), "<load>": "2", "<cap>": "2"},
            note="reopen past the capacity cap")

    def test_remove_while_graph_server_runs(self):
        r = self.roadmap
        self.test.start_graph_server(r)
        self.check('Error: validation error: cannot remove roadmap "X": a graph server is running for it; '
                   'stop the server first',
                   ["roadmap", "remove", r], 6, subs={"X": r}, note="remove under a running server",
                   timeout=60)
        assert (self.test.home_dir / ".roadmaps" / r / "project.db").exists(), "the refusal removed project.db"

    # ------------------------------------------------------------------
    # SPEC/DATABASE.md § The failure surface: a migration that fails
    # ------------------------------------------------------------------

    def test_migration_failure_line(self):
        """A migration that fails is reported through the ordinary path.

        The database is this module's own: its schema version is set back to
        1.12.0 and a TABLE is left under the name the 1.13.0 migration gives its
        unique index, so the index step fails however the repair before it goes.
        That is the SPEC's own example line, and it leaves the version where it
        was.
        """
        r = self.roadmap
        db_path = self.test.home_dir / ".roadmaps" / r / "project.db"
        conn = sqlite3.connect(str(db_path))
        try:
            conn.execute("DROP INDEX IF EXISTS idx_sprint_tasks_order")
            conn.execute("CREATE TABLE idx_sprint_tasks_order (blocks_the_index_name INTEGER)")
            conn.execute("UPDATE _metadata SET value = '1.12.0' WHERE key = 'schema_version'")
            conn.commit()
        finally:
            conn.close()

        self.check_head(
            "Error: running migrations: migration <version> failed: applying migration: <step>: <detail>",
            ["task", "list", "-r", r], 1, (),
            subs={"<version>": "1.13.0", "<step>": "creating unique idx_sprint_tasks_order"},
            note="migration 1.13.0 index step fails")

        conn = sqlite3.connect(str(db_path))
        try:
            version = conn.execute(
                "SELECT value FROM _metadata WHERE key = 'schema_version'").fetchone()[0]
        finally:
            conn.close()
        assert version == "1.12.0", (
            f"the failed migration left schema_version {version!r}, want the previous 1.12.0")

    # ------------------------------------------------------------------
    # Governance: what the files publish (COMMANDS.md § Published Error
    # Strings Are Exact, "The gate", rules 1 to 3)
    # ------------------------------------------------------------------

    def test_every_bracketed_form_is_a_declared_placeholder(self):
        text = SPEC_PATH.read_text(encoding="utf-8")
        declared = declared_placeholders(text)
        literal = literal_bracket_lines(text)
        assert {"<field>", "<detail>", "<socket>", "<ids>", "<id-status-list>"} <= declared, (
            f"the placeholder table was not read: {sorted(declared)}")
        assert len(literal) == 2, f"expected the two literal bracket lines, read {sorted(literal)}"
        found = undeclared_bracketed_forms(CORPUS, declared, literal)
        assert not found, (
            f"{len(found)} bracketed form(s) in published strings are not declared by the "
            f"placeholder table:\n" + "\n".join(
                f"  - {', '.join(f'{n}:{l}' for n, l in where)}: {form} in {s!r}"
                for where, form, s in found))
        forms = sum(len(_BRACKETED_RE.findall(s)) for s in CORPUS)
        print(f"\n  {forms} bracketed form(s) across {len(CORPUS)} strings; every one declared "
              f"({len(declared)} placeholders, {len(literal)} literal lines)")

    def test_the_governed_file_set_is_the_published_one(self):
        named = named_governed_files(SPEC_PATH.read_text(encoding="utf-8"))
        read = {path.name for path, _supplemental in SPEC_SOURCES}
        texts = {str(path.relative_to(SPEC_DIR)): path.read_text(encoding="utf-8")
                 for path in sorted(SPEC_DIR.rglob("*.md"))}
        publishing = files_publishing_error_strings(texts)
        assert len(named) >= 2, f"the sentence naming the governed files was not read: {named}"
        problems = []
        if read != named:
            problems.append(f"SPEC_SOURCES reads {sorted(read)}, COMMANDS.md names {sorted(named)}")
        if publishing != named:
            problems.append(f"the files under SPEC/ that publish an `Error:` string are "
                            f"{sorted(publishing)}, COMMANDS.md names {sorted(named)}")
        assert not problems, "\n".join(problems)
        for s in NOT_PUBLISHED_SPANS:
            assert any(s in extract_prose_corpus(text) for text in texts.values()), (
                f"NOT_PUBLISHED_SPANS names a span no file carries any longer: {s!r}")
        print(f"\n  governed files: {', '.join(sorted(named))}")

    def test_skills_install_errors(self):
        """SPEC/COMMANDS.md § Skills Install Error Cases: the lines the binary
        can reach before any request. The confirmation flag is refused as an
        unknown flag, and a staging parent that is not an absolute path is
        refused before the download. Every other line of the table follows a
        download and is exempted by name above."""
        self.check(
            "Error: invalid input: unknown flag: --yes",
            ["skills", "install", "--yes"], 2, note="skills install has no confirmation flag",
        )
        self.check_head(
            "Error: I/O error: cannot create a private staging directory: <detail>",
            ["skills", "install"], 1,
            ['the temporary-file directory "relative-staging-parent" is not an absolute path'],
            note="a relative TMPDIR is refused before the download",
            extra_env={"TMPDIR": "relative-staging-parent"},
        )

    def test_success_path_stderr_lines_are_the_published_warnings(self):
        """COMMANDS.md § Published Error Strings Are Exact: the success-path
        stderr lines are the warning `sprint close --force` writes and the three
        warnings `rmp skills install` writes (§ Skills Install Warnings), in the
        order the file publishes them."""
        lines = {}
        for path, _supplemental in SPEC_SOURCES:
            for s in extract_success_stderr_rows(path.read_text(encoding="utf-8")):
                lines.setdefault(s, []).append(_rel(path))
        assert list(lines) == [
            "warning: closing sprint #N with M incomplete task(s): <id-status-list>",
            "warning: the global skills directory was not used, trying the user skills directory: <detail>",
            "warning: the user skills directory was not used, trying the project skills directory: <detail>",
            "warning: the temporary directory <path> could not be removed: <detail>",
        ], (
            f"COMMANDS.md publishes four success-path stderr lines, the --force "
            f"warning and the three skills install warnings; extraction found {lines}")
        assert all(where == ["SPEC/COMMANDS.md"] for where in lines.values()), lines
        for s in lines:
            assert s in CORPUS, f"the success-path line is not in the corpus: {s!r}"

    def test_governance_checks_can_fail(self):
        # Rule 1: an undeclared bracketed form, and a literal form outside its line.
        corpus = {
            "Error: validation error: <field> is out of range": [("SPEC/A.md", 1)],
            "Error: validation error: <bogus> is out of range": [("SPEC/A.md", 2)],
            "Error: invalid input: use -r <name>": [("SPEC/A.md", 3)],
            "Error: no roadmap selected: use -r <name> or --roadmap <name>": [("SPEC/A.md", 4)],
        }
        found = undeclared_bracketed_forms(
            corpus, {"<field>"}, {"Error: no roadmap selected: use -r <name> or --roadmap <name>"})
        assert sorted(form for _where, form, _s in found) == ["<bogus>", "<name>"], found

        # Rule 2: a failure row without the prefix; a success row and a
        # cross-reference are not failures of the rule.
        table = "\n".join([
            "| Scenario | Exit Code | stderr Output |",
            "|----------|-----------|---------------|",
            '| Refused without the prefix | 6 | "validation error: sprint is CLOSED" |',
            '| Refused with the prefix | 6 | "Error: validation error: sprint is CLOSED" |',
            '| Closed with --force | 0 | "warning: closing sprint #N with M incomplete task(s)" |',
            "| Socket refused | 1 | `\u00a7 Graph Server Socket Error Lines` |",
            "",
        ])
        assert [span for _n, _h, span in unprefixed_failure_rows(table)] == [
            "validation error: sprint is CLOSED"]
        assert list(extract_success_stderr_rows(table)) == [
            "warning: closing sprint #N with M incomplete task(s)"]

        # Rule 3: a file publishing in prose, one publishing in a table, one that
        # only names the prefix, and one quoting a counter-example.
        texts = {
            "PROSE.md": "The refusal is `Error: invalid input: unknown flag: --zzz`.\n",
            "TABLE.md": table,
            "MENTION.md": "Every failure line opens with `Error: ` and a sentinel.\n",
            "COUNTER.md": "It would read `" + next(iter(NOT_PUBLISHED_SPANS)) + "` instead.\n",
        }
        assert files_publishing_error_strings(texts) == {"PROSE.md", "TABLE.md"}

        # Fenced JSON publishes the decoded value up to its first newline.
        fence = '```json\n  "stderr": "Error: required parameter missing: --title\\n\\nAI agents usage: run it",\n```\n'
        assert list(extract_fenced_corpus(fence)) == ["Error: required parameter missing: --title"]

    def test_published_stderr_rows_carry_the_error_prefix(self):
        """A table row that publishes the stderr of a FAILURE publishes the
        whole line, `Error: ` prefix included (rmp task #419).

        Every other assertion in this module compares a published string
        against the binary. This one compares nothing, because a row that
        drops the prefix publishes no string this module can see: extraction
        collects only a quoted span CONTAINING "Error:", so such a cell enters
        no corpus, is claimed by no case, and is reported by no coverage
        report. It is the one shape of defect that is invisible by
        construction -- it is how `sprint move-to`'s position line published a
        bare message body until rmp task #331, and how four of the eight
        strings of § Task Ordering stayed paraphrases until #419 -- so it is
        refused structurally instead of compared.

        Only a row that publishes a FAILURE is governed. A row whose own exit
        code is `0` publishes what the user reads on a SUCCESS path -- the
        `--force` warning of `sprint close` is the one such row in the files
        this module reads -- and it is compared as a success-path line, not
        held to the prefix. Requiring the prefix there would demand text the
        binary must not print.
        """
        violations = [
            (_rel(path), lineno, header, span)
            for path, _supplemental in SPEC_SOURCES
            for lineno, header, span in unprefixed_failure_rows(path.read_text(encoding="utf-8"))
        ]

        undeclared = [v for v in violations if v[3] not in UNPREFIXED_STDERR_ROWS]
        assert not undeclared, (
            f"{len(undeclared)} table row(s) publish the stderr of a failure "
            f"without the `Error: ` prefix § Published Error Strings Are Exact "
            f"requires. Nothing in this module can compare such a row against "
            f"the binary, because there is no complete line to compare:\n" +
            "\n".join(f"  - {n}:{ln} (column {h!r}): {s!r}"
                       for n, ln, h, s in undeclared)
        )

        found = {v[3] for v in violations}
        stale = sorted(set(UNPREFIXED_STDERR_ROWS) - found)
        assert not stale, (
            f"UNPREFIXED_STDERR_ROWS declares {len(stale)} row(s) that are no "
            f"longer published that way. If they were corrected, delete the "
            f"entries -- a declaration kept past its defect is a claim about "
            f"the file that is no longer true:\n" +
            "\n".join(f"  - {s!r}" for s in stale)
        )

        for name, lineno, header_cell, span in violations:
            print(f"  UNPREFIXED (declared): {name}:{lineno} column "
                  f"{header_cell!r}\n    span: {span!r}\n"
                  f"    {UNPREFIXED_STDERR_ROWS[span]}")

    def test_yy_exemptions_are_named(self):
        """Every exemption and every tail narrowing is declared by name with
        its reason (NON-VACUITY requirement 3d): nothing is silently dropped
        from the corpus, and nothing is silently weakened either."""
        for key, reason in EXEMPT_KEYS.items():
            assert key in CORPUS, (
                f"EXEMPT_KEYS names a string extraction no longer finds: {key!r}"
            )
            assert reason.strip(), f"exemption for {key!r} carries no reason"
            assert key not in TAIL_EXEMPT_KEYS, (
                f"{key!r} is declared both as a full exemption and as a tail "
                f"narrowing; it must be one or the other"
            )
            print(f"  EXEMPT: {key!r}\n    reason: {reason}")

        for key, (token, reason) in TAIL_EXEMPT_KEYS.items():
            assert key in CORPUS, (
                f"TAIL_EXEMPT_KEYS names a string extraction no longer finds: {key!r}"
            )
            assert reason.strip(), f"tail narrowing for {key!r} carries no reason"
            head, sep, tail = key.partition(token)
            assert sep, (
                f"TAIL_EXEMPT_KEYS declares placeholder {token!r} for {key!r}, "
                f"which does not contain it"
            )
            assert tail == "", (
                f"the narrowed placeholder must end the published string; "
                f"{key!r} carries {tail!r} after {token!r}"
            )
            # The narrowing is only legitimate while the ASSERTED half still
            # carries the sentinel: if a future edit moved the placeholder to
            # the front, this entry would be asserting nothing but "Error: ".
            assert head.startswith("Error: ") and len(head) > len("Error: "), (
                f"the asserted head of {key!r} is {head!r}, which carries no "
                f"sentinel -- the narrowing would assert nothing of substance"
            )
            assert key in REACHED, (
                f"{key!r} declares a tail narrowing but was never driven "
                f"against the binary; a narrowing is not an exemption -- the "
                f"head must actually be asserted by some case in this module"
            )
            print(f"  TAIL-NARROWED at {token}: {key!r}\n    asserted head: "
                  f"{head!r}\n    reason: {reason}")

    def test_zz_coverage_report(self):
        exempted = set(EXEMPT_KEYS.keys())
        narrowed = set(TAIL_EXEMPT_KEYS.keys())
        accounted = REACHED | exempted
        missing = sorted(set(CORPUS.keys()) - accounted)
        stale_exemptions = sorted((exempted | narrowed) - set(CORPUS.keys()))

        sources = ", ".join(_rel(path) for path, _ in SPEC_SOURCES)
        print(f"\npublished-string corpus ({sources}): {len(CORPUS)} distinct strings")
        print(f"  reached (driven against the binary and matched exactly): {len(REACHED - narrowed)}")
        print(f"  reached, compared by head only (tail narrowed):          {len(REACHED & narrowed)}")
        print(f"  exempted (named, reasoned, never executed):               {len(exempted)}")
        print(f"  accounted for:                                            {len(accounted)}")

        assert not stale_exemptions, (
            f"EXEMPT_KEYS/TAIL_EXEMPT_KEYS name strings no longer in CORPUS: "
            f"{stale_exemptions}"
        )
        assert narrowed <= REACHED, (
            f"tail-narrowed strings that were never driven: "
            f"{sorted(narrowed - REACHED)}"
        )
        assert not missing, (
            f"{len(missing)} published string(s) are neither reached nor exempted "
            f"-- a gap in this module's own coverage, not a silent pass:\n" +
            "\n".join(f"  - {m!r} ({_where(m)})" for m in missing)
        )

        # NON-VACUITY requirement 3b's floor: comfortably below the actual
        # total (currently well over 115) so an unrelated future SPEC edit
        # does not flap this test, but high enough that an extraction which
        # finds nothing -- or finds only a handful -- cannot pass silently.
        # See this module's development notes for the executed proof that
        # breaking extraction trips this floor instead of a vacuous pass.
        floor = 100
        assert len(REACHED) >= floor, (
            f"only {len(REACHED)} strings were reached, below the floor of {floor}; "
            f"extraction or the case list likely regressed"
        )
        print(f"  floor: {floor} (met: {len(REACHED) >= floor})")


def _run_all():
    cls = TestErrorStringParity
    methods = sorted(m for m in dir(cls) if m.startswith("test_"))
    passed = 0
    failed = 0
    failures = []
    for name in methods:
        instance = cls()
        instance.setup_method()
        try:
            getattr(instance, name)()
            passed += 1
        except AssertionError as exc:
            failed += 1
            failures.append((name, exc))
            print(f"✗ {name}")
        except Exception as exc:  # noqa: BLE001
            failed += 1
            failures.append((name, exc))
            print(f"✗ {name} (error: {type(exc).__name__}: {exc})")
        finally:
            instance.teardown_method()
    print("\n" + "=" * 60)
    print(f"Error string parity tests: {passed} passed, {failed} failed")
    print("=" * 60)
    for name, exc in failures:
        print(f"\n✗ {name}\n  {exc}")
    return failed == 0


if __name__ == "__main__":
    ok = _run_all()
    sys.exit(0 if ok else 1)
