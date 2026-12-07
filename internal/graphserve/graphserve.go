// Package graphserve owns the lifecycle of the server `rmp graph serve` runs:
// the Unix domain socket listener, the options the engine's Bolt server is
// constructed with, the drain that precedes shutdown, and the ordered teardown.
// SPEC/GRAPH.md § The Dedicated Graph Server is canonical for all of it.
//
// # What it does not own
//
// It constructs no engine. It calls internal/graphstore for the store, the lock,
// the engine and the checkpoint, exactly as the other two surfaces do, so the
// single construction SPEC/GRAPH.md § Engine Constructor by Path fixes stays
// single. It reads no statement, serialises no result, and chooses no exit code:
// those are the CLI's, and internal/commands keeps them. And it is not a client
// of itself — the startup probe of step 3 below is internal/graphclient's, the
// one resolution rule every surface follows.
//
// # Three facts about the engine's server that shape this package
//
// All three were measured on rmp task #360 against the pinned release, and none
// of them is inferable from the engine's documentation:
//
//  1. The convenience entry point that both listens and serves binds a TCP
//     address and cannot be told otherwise, so this package builds the `unix`
//     listener itself and hands it to Serve.
//  2. Serve CLOSES that listener itself, on its own exit path and on Shutdown's.
//     This package must therefore not treat itself as the listener's owner, and
//     the wrapper below is written so that a close from either side is safe.
//  3. Serve and Shutdown CUT sessions rather than draining them. Every
//     connection's context derives from the accept context, and both stop
//     mechanisms cancel that context BEFORE waiting, so an idle authenticated
//     session's client sees a broken connection rather than an answer. The drain
//     SPEC/GRAPH.md § Server Shutdown and the Drain requires is therefore this
//     package's own work, and [serverListener] is what makes it possible: it
//     separates "stop accepting" from "cut the sessions", which the engine's own
//     stop mechanisms fuse.
package graphserve

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/FlavioCFOliveira/GoGraph/bolt/server"
	"github.com/FlavioCFOliveira/GoGraph/store"
	"github.com/FlavioCFOliveira/GoGraph/store/checkpoint"
	"github.com/FlavioCFOliveira/GoGraph/store/wal"
	"github.com/FlavioCFOliveira/Groadmap/internal/backoff"
	"github.com/FlavioCFOliveira/Groadmap/internal/graphclient"
	"github.com/FlavioCFOliveira/Groadmap/internal/graphlock"
	"github.com/FlavioCFOliveira/Groadmap/internal/graphstore"
	"github.com/FlavioCFOliveira/Groadmap/internal/signals"
	"github.com/FlavioCFOliveira/Groadmap/internal/utils"
)

// maxConnections is the ceiling on the connections the server accepts at once,
// and it is the ONE count that bounds every per-statement and per-transaction
// resource the server holds (SPEC/GRAPH.md § Server Options).
//
// The engine's default is 1024 (server.Options.MaxConnections, whose zero and
// negative values both take that default). Groadmap does not leave it there.
//
// # What a connection ceiling actually bounds here
//
// A connection carries at most ONE autocommit statement in flight — the Bolt v5
// state machine admits no second concurrent autocommit stream on one connection —
// and at most ONE open explicit transaction. Every other count the engine caps is
// therefore reached through a connection first, which is what makes this single
// number the bound on statements in flight, on open transactions, and on the undo
// log each writing statement accumulates. There is no second lever, and this one
// is not a tuning knob among several: it is the whole of the capacity decision.
//
// # The one cost it bounds in bytes, and the one it does not
//
// Only the inbound REASSEMBLY buffers scale with this ceiling. A connection's
// chunked reader accumulates one message up to MaxMessageBytes, whose default is
// 16 MiB, and there is one such reader per connection: the product is 16 GiB at
// the engine's own 1024 and 2 GiB at this 128. It is reachable
// PRE-AUTHENTICATION, because a HELLO must be decoded before it can be
// authenticated, which is what makes it a bound on what an unauthenticated caller
// can make this process allocate.
//
// The decoded-collection half does NOT scale with it, and saying that it did
// would overstate what this number buys. DefaultMaxInboundDecodeBytes is 1 GiB
// and resolveMaxInboundDecodeBytes applies it ENGINE-WIDE — one budget shared
// across every connection, not one per connection — whenever the option is left
// at zero and the process has no Go soft memory limit to derive a smaller
// fraction from, which is exactly this server's state: nothing here sets
// MaxInboundDecodeBytes and nothing here sets GOMEMLIMIT. Lowering the connection
// ceiling does not lower that 1 GiB, and does not need to.
//
// The engine's own comment on that constant is worth carrying across rather than
// paraphrasing: the branch that now returns it "used to return 0, i.e. no ceiling
// at all". A default is not a bound until something has checked which branch the
// process takes, and this is the record of that check.
//
// # The honest limit, stated rather than glossed
//
// It bounds a COUNT and not a COST, and it is NOT a lever over peak resident
// memory. Peak resident memory is that count multiplied by what one statement
// costs, and this number reaches only the first factor. Everything below was
// measured on rmp task #380, on an AMD Ryzen 9 5900HX with 30 GB of RAM, against
// this server over a store of 80 KB holding 600 nodes.
//
// One statement the budget cuts while it is writing —
// `MATCH (a),(b),(c) CREATE ()` at the 5-second budget — costs this server
// 3618 to 3734 MB. The memory is not the graph's: the same statement over seeds
// of 150, 600 and 2400 nodes costs 1892, 1900 and 1907 MB at a 3-second budget.
// It is linear in how many rows the statement managed to apply, which is what the
// budget decides.
//
// # What that memory actually is, because the attribution decides what can bound it
//
// FOUR accumulators, not one. Heap-profiled at the deadline with a forced
// collection, on the statement above: the transactional store's in-memory
// write-ahead-log op buffer 39%, the applied in-memory graph state 38%, THE UNDO
// LOG 20%, everything else 3%. Across four statement shapes the undo log ranges
// from 18% to 34% and cypher's exec.IndexBuffer reaches 19%.
//
// This matters here for one reason: the undo log is the accumulator a rollback
// unwinds, and it is the minority. A repair that cancelled the unwinding — the fix
// proposed for the LOCK HOLD on rmp task #378 — would not touch four fifths of
// this memory, because four fifths of it is spent before the rollback begins.
//
// A pure READ makes the same point from the other side. `MATCH (a),(b),(c) RETURN a`
// materialises 6.48 M node values, costs 3143 MB served, has no undo log, no
// rollback and no overrun at all, and is honoured at 1.000x its deadline. Memory
// and availability are two defects that overlap; neither contains the other.
//
// # What DOES bound it, and why none of the three is applied here
//
// There are three levers, and this option is none of them:
//
//  1. cypher.EngineOptions.MaxResultRows. It cuts during the FORWARD pass, so
//     none of the four accumulators grows past it. It is already finite at
//     10,000,000 and it already binds — see the ceiling below — and lowering it
//     lowers peak resident memory in proportion on every shape measured: at a cap
//     of 10,000 every write shape peaks under 80 MB and finishes under 3 s.
//     DECLINED for this server on rmp task #380. The ground given at the time was
//     coherence rather than cost: `rmp graph execute` routed through a running
//     server automatically and with byte-identical output (rmp task #368), so a
//     ceiling that differed behind that routing would have made the same statement
//     pass or fail depending on whether a server happened to be running. THAT
//     GROUND IS GONE with the subcommand — a server is now the only way to reach a
//     graph, so there is no second path left to stay coherent with. The decision
//     stands on the measurement above alone, which is a narrower base than it had
//     and worth revisiting on its own terms rather than by inheritance.
//  2. GOMEMLIMIT. Measured 16,149 MB down to 3,429 MB at 1 GiB on eight concurrent
//     served reads. DECLINED: on the WRITE path it buys memory with availability —
//     the same cut write's hold rises from 35.6 s to 172.8 s, 4.9x — it still
//     overshoots its own limit by 37% to 167%, and it silently narrows two engine
//     budgets derived from it (GlobalMaxResultBytes to half, MaxInboundDecodeBytes
//     to an eighth).
//  3. The statement budget itself, which peak resident memory is linear in: 754,
//     1456, 1966, 2481 and 3293 MB in process at 1, 2, 3, 4 and 5 seconds. It is
//     fixed elsewhere and for other reasons (graphlock.StatementBudget).
//
// # The ceiling, which exists and is not a useful bound
//
// Given a budget long enough to reach it, cypher.DefaultMaxResultRows BINDS: over
// the same 600-node store, `MATCH (a),(b),(c) CREATE ()` was cut by the row cap at
// 20,000,002 mutations and 20,419 MB, holding the lock 470 s, and
// `... SET a.touched = 1` at 20,000,002 mutations and 13,662 MB. So one statement
// is bounded at roughly 20 GB rather than unbounded — two thirds of this machine's
// memory, which is a published limit rather than a useful one.
//
// The cap is charged HALF of what a write with no RETURN applies. At an explicit
// cap of N such a write applies 2N+2 mutations, while the same write with a RETURN
// applies N+1; measured exactly at four caps on four shapes, with memory scaling
// alongside. Groadmap's own writes carry no RETURN, so the form this product
// produces is the form that costs twice the cap it is given. It is the engine's and
// is recorded upstream.
//
// # Why the ceiling cannot be lowered to bound the product either
//
// The smallest connection ceiling that costs no throughput is 16 — the knee
// measured below — and a quota bounds a count, so a quota of 16 admits sixteen
// statements of an unbounded cost apiece. What it does NOT do is multiply, and an
// earlier version of this comment asserted that it did: concurrent cut WRITES cost
// 3618 MB at one client, 5515 MB at two and 5102 MB at four — lower at four than at
// two — so the 48.6 GB this paragraph used to publish is a figure this product
// cannot reach. Concurrent heavy READS do multiply, to a plateau of about
// 16,100 MB at eight clients that sixteen does not exceed; the plateau is
// repeatable and its cause is not established.
//
// The conclusion survives the arithmetic that was offered for it: no value of this
// option both preserves throughput and bounds peak resident memory, because it
// bounds a count and the cost it would multiply has a ceiling of 20 GB per
// statement. This option is therefore set on what it CAN bound, and the claim made
// for it is only that.
//
// # And the memory is not returned when the statement ends
//
// A short-lived invocation returned it by exiting, which is how the withdrawn
// `rmp graph execute` disposed of it. Neither long-lived surface can: this
// server reached 3618 MB, held it for 38 seconds after the
// response was written, and settled at a floor of 1064 MB — 58x its 18 MB
// baseline — where it stayed for the remaining 105 seconds of observation. `rmp
// web` is worse: 3088 MB reached, and 3088 MB still resident 130 seconds later,
// because an idle process triggers no collection.
//
// # Why it does not cost throughput
//
// It sits well above the concurrency at which read throughput stops rising, and
// rmp task #370 MEASURES where that is rather than assuming it: the ladder is 1,
// 2, 4, 8, 16, 32, 64 clients against a served store of the shape the real
// knowledge graph has, on a point lookup and on a whole-graph scan, on an AMD
// Ryzen 9 5900HX — 8 physical cores, two threads per core, 16 logical CPUs, 30 GB
// of RAM.
//
// Read throughput rises to 16 and then flattens. In process, on the point read:
// 2563 ops/s at one client, 4830 at two, 8191 at four, 13292 at eight, 17533 at
// sixteen, 18105 at thirty-two, 18359 at sixty-four. From 16 to 64 throughput
// gains 4.7% while p99 grows from 2.03 ms to 9.80 ms — nearly fivefold. Past the
// knee another concurrent reader buys no throughput and only lengthens the tail.
//
// The two ladders' knees have ONE physical explanation, and it is worth stating
// because it says where each of them moves if the machine changes. Work dominated by the
// transport and the client process saturates the 16 LOGICAL CPUs; work dominated
// by the engine saturates the 8 PHYSICAL cores — an engine-dominated full scan of
// a 150,001-node store peaked at 8.11x — because SMT buys a CPU-bound scan almost
// nothing: the two hardware threads of a core contend for the same execution
// units, and a scan keeps them busy. Neither knee is anywhere near this ceiling.
//
// 128 sits above 64, the widest rung either ladder measured, and at every rung
// including 64 not one connection was refused and not one statement failed. No
// client Groadmap's own surfaces produce can approach it either: `rmp graph
// execute` and the web graph data endpoint each hold one connection for the
// length of one statement.
//
// # Why the ceiling must never bind
//
// Because the engine applies NO backpressure when the semaphore is full. Serve
// logs `bolt: max connections reached, rejecting` at WARN and calls conn.Close()
// immediately, with no protocol answer at all — no failure message, no queue, no
// wait. The client sees the connection dropped during the handshake,
// internal/graphclient classifies that as unreachable, and isRetriable does not
// retry it: the one failure the policy re-sends is a serialisation conflict.
//
// A ceiling that binds therefore converts a load spike into hard client failures
// rather than into queueing, which is why this one is set well above every
// measured knee rather than near one. A ceiling near the working range would buy
// no throughput — the ladder above says the throughput is already flat there —
// and would pay for it in refusals the client cannot recover from.
const maxConnections = 128

// maxOpenTxPerPrincipal is how many explicit transactions the server admits open
// at once, and it is set EQUAL to the connection ceiling deliberately.
//
// # Why the engine's default is replaced even though it cannot bind
//
// The engine's default is 2048 (server.DefaultMaxOpenTxPerPrincipal), sixteen
// times this connection ceiling and therefore incapable of binding: a connection
// holds at most one open transaction, so the ceiling is reached first and it is
// the ceiling that bounds the resource. What is replaced is not a bound but the
// APPEARANCE of one — a number in the configuration that reads as a limit and is
// not one, which is a fact every later reader would have to rediscover.
//
// # Why equal to the ceiling, and not lower
//
// There is exactly one principal. Auth is server.NoAuthHandler, so every
// connection authenticates as the same principal and this quota isolates nobody
// from anybody. A quota BELOW the connection ceiling would therefore refuse a
// BEGIN from a client the ceiling had already admitted, converting a resource
// bound into an arbitrary refusal on a surface with no second principal to
// isolate from. Equal is the value at which the quota is exactly as tight as the
// resource bound and no tighter.
//
// # What an open transaction costs, and what actually bounds it
//
// From the engine's own documentation: an open transaction pins an MVCC read
// snapshot and holds the reclamation horizon back for its whole lifetime, in read
// mode and in write mode alike. That lifetime is bounded HERE at the statement
// budget, because MaxStatementTimeout clamps an explicit transaction's TOTAL life
// and serverOptions sets it to the graph store's 5 seconds. The engine's own
// default for a transaction's total life is neither restated here nor relied on:
// the clamp is what bounds this, and it binds whatever that default is. Measured
// on rmp task #454 against this server's own configuration, a BEGIN that asks for
// no timeout and a BEGIN that asks for an hour are both terminated at 5.0 seconds
// with Neo.ClientError.Transaction.TransactionTimedOut, which is the clamp
// overriding a value the client supplied rather than a default filling one it
// omitted. That clamp, and not this quota, is what bounds the resource; the quota
// bounds only how many may be held at once.
//
// # Who it binds
//
// Not Groadmap. internal/graphclient.Send sends autocommit statements and opens
// no explicit transaction, so neither `rmp graph client` nor the web graph data
// endpoint ever counts against this. It binds a foreign Bolt client connecting to
// the socket, which is the only party that issues a BEGIN here.
const maxOpenTxPerPrincipal = maxConnections

// checkpointCadence is the pair of durations the in-flight fold runs under: how
// long after the last fold another one becomes due, and how often the cadence
// looks.
//
// # Why a parameter and not a package constant
//
// At a five-minute cadence fixed in a constant, NOTHING can drive the in-flight
// fold in a test: it is unreachable inside any run a test may take, so every
// assertion about what an in-flight checkpoint does would have to be made about a
// code path that never executes (rmp task #369, FINDING #282). The value and the
// seam are therefore the same question, and this type takes both.
//
// # Who reads it
//
// Groadmap, and not the engine. The engine's checkpointer is constructed with no
// cadence at all, so its own loop never folds on a timer; [inFlightCheckpoint]
// ticks at interval, and at each tick on which maxAge has elapsed since the last
// fold it consults the gate and asks the checkpointer to fold only when the gate
// finds the write-ahead log grown (SPEC/GRAPH.md § Durability and Checkpointing
// in a Long-Lived Process, rules 9 and 10). The two durations mean what they
// meant when the engine's loop read them, because the driver reproduces that
// loop's timing exactly:
//
//   - interval is the real granularity: a fold becomes due at maxAge and is
//     taken at the first tick after it, so the effective staleness bound is
//     maxAge + interval and not maxAge.
//   - The last fold starts at the zero time, so the very first tick finds a fold
//     due: the first fold is consulted one INTERVAL into the process, not one
//     maxAge in.
//   - A due fold the gate withholds is not a fold. The last-fold time does not
//     move, so the cadence stays due and the gate is consulted again at the next
//     tick, and a write that arrives after any idle interval is folded no later
//     than the cadence would have folded it on a server that had never been idle.
//
// Leaving interval derived makes one of the two numbers a surprise rather than a
// decision, and it is the number that governs all three behaviours above.
//
// # What the cadence can and cannot bound
//
// It can only be a TIME. There is no size trigger and no operation-count trigger,
// so the write-ahead log's growth between folds is bounded by the write rate
// alone. A burst inside one window grows the log without limit, and the next open
// replays all of it. That is the residual SPEC/GRAPH.md § Durability and
// Checkpointing in a Long-Lived Process, rule 6, leaves open by fixing that a
// cadence exists rather than what it bounds.
//
// # The zero value disables the in-flight fold altogether
//
// A maxAge of zero means no fold is ever due, and [build] then starts no
// [inFlightCheckpoint] at all: no ticker, no goroutine, no periodic wake-up. That
// is what a test of the fold's EFFECTS wants — nothing the server does on its own
// can change the store under the assertion — and it is what a test of the log
// itself uses to hold the write-ahead log still, since a fold mid-assertion would
// move the very covered position the assertion is about. The
// shutdown checkpoint is unaffected by it.
type checkpointCadence struct {
	maxAge   time.Duration
	interval time.Duration
}

// productionCadence is the cadence a real `rmp graph serve` runs under.
//
// SPEC/GRAPH.md § Durability and Checkpointing in a Long-Lived Process, rule 6,
// requires that a cadence EXIST and that it be bounded by something other than
// the process's lifetime, and deliberately fixes no value: the cost of a
// checkpoint is proportional to the live graph and its benefit is proportional to
// how fast the log is growing, which is a property of the workload. Neither
// quantity is knowable from a specification, and this project publishes no figure
// for either (SPEC/BUILD.md § No Benchmarks and No Performance-Measurement
// Tests).
//
// Five minutes was chosen provisionally, by analogy with the interval PostgreSQL
// has defaulted its own checkpoint timeout to for two decades. What keeps it is
// stated below; the analogy is not part of it.
//
// # The idle cost no longer enters the decision
//
// The value used to be defended by what an IDLE server cost: the engine's own
// loop folded unconditionally, rewriting the whole snapshot at every tick whether
// or not anything had been written, so a shorter cadence meant more disk traffic
// from a server doing nothing. That argument is gone. Groadmap drives the fold
// itself, and the gate withholds every fold that would fold nothing (rules 9 and
// 10), so an idle server writes nothing at ANY cadence, and a server that is
// written to folds once per window however short the window is.
//
// # What decides it now
//
// Two costs remain, and they are both the cost of a fold that is owed.
//
// The benefit of a shorter cadence is recovery. The write-ahead log grows by a
// roughly constant amount per write, and recovery is linear in the log, so the
// log a kill leaves behind and the time to recover it are both bounded by the
// cadence times the write rate. A shorter cadence buys that bound down, and that
// is the whole of what it buys.
//
// The cost of a shorter cadence is the fold itself, paid once per window in which
// anything was written: a serialisation of the whole graph and a rewrite of the
// whole snapshot, proportional to the live graph and not to what changed. It does
// not stall writers — only the capture holds the commit lock, and the discarding
// of whole folded segments takes none, while the serialisation and the disk write run
// with the lock released (rmp task #370) — so it is paid in I/O and CPU rather
// than in latency. A knowledge graph is written in bursts, at a commit, so a
// shorter window buys little recovery bound between bursts and turns one burst
// into several whole-graph rewrites.
//
// Five minutes sits between the two: a kill leaves the next open at most one
// window of write-ahead log to replay beyond the snapshot, and a burst of writes
// inside one window is folded once rather than once per statement. The value is unchanged by the gate; what changed is that the
// reason for it no longer includes a cost that is now zero.
//
// Seventy-five seconds is its quarter, which is the interval the engine's own
// loop would have derived; it is stated rather than derived for the reasons
// [checkpointCadence] gives.
func productionCadence() checkpointCadence {
	return checkpointCadence{maxAge: 5 * time.Minute, interval: 75 * time.Second}
}

// stderrSink is the destination every record on this server's stderr passes
// through, and the reason it is not os.Stderr directly is rmp task #389: a write
// to a stderr that has stopped being read BLOCKS, and it was blocking the
// goroutines serving the sessions. See [dropSink].
//
// It is a package-level value for the same reason [logger] is, and it starts no
// goroutine until something is actually logged, so a short-lived `rmp` command
// that merely links this package pays nothing for it.
// logger is the server's diagnostic channel, and stderrSink is the non-blocking
// buffer standing between it and the file descriptor.
//
// The logger writes to stderr, never stdout: stdout carries the single startup
// object naming the bound socket, so a caller that reads stdout for the path is
// never disturbed by a log record (SPEC/COMMANDS.md § Serve Output).
//
// It is handed to the engine as well as used here, so the two warnings the engine
// emits at construction — one for a server running without transport security and
// one for a server running without authentication — arrive on the same stream in
// the same shape. Both are expected, both are accurate, and neither is a failure
// (SPEC/GRAPH.md § Socket Path and Permissions, rule 6).
//
// They are package-level variables rather than constant constructions so a test
// can redirect them and assert what was recorded, not merely that something was,
// exactly as internal/web's logger is. They are declared TOGETHER, from the one
// constructor below, so a test drives the assembly production runs rather than a
// re-assembly of it: a change that took the sink back out of the path — rmp task
// #389's defect returning — is therefore a change a test can object to.
var logger, stderrSink = stderrLogger(os.Stderr)

// stderrLogger builds what this server logs through: the canonical text handler
// over the non-blocking sink, and the sink itself so the process can flush it
// before it exits.
//
// The two are returned together because they are one decision. A logger built
// over anything else would put a diagnostic write back on the serving path,
// which is rmp task #389's defect; a sink nobody can reach could never be
// flushed, which would lose the teardown's own last records.
func stderrLogger(w io.Writer) (*slog.Logger, *dropSink) {
	sink := newDropSink(w)
	return newLogger(sink), sink
}

// newLogger builds the server's logger over w: a slog.TextHandler emitting one
// line of key=value pairs per record, with DEBUG suppressed and every timestamp
// rewritten to the project's canonical ISO 8601 UTC.
//
// # Why the level is part of the configuration and not an afterthought
//
// MEASURED (rmp task #389): at DEBUG the engine emits two records per statement
// even with no contention at all — one when a connection is accepted and one
// when it closes, and `rmp graph client` opens a connection per statement — so an
// IDLE server would produce 93 KiB of log per 500 statements. At INFO the same
// 500 statements produce two records in total, both of them the startup
// warnings. The level is what keeps an uncontended server quiet.
//
// # Why the timestamp is replaced
//
// slog.TextHandler stamps records in the machine's LOCAL zone with a numeric
// offset, which is neither UTC nor Z-suffixed and therefore not the format
// SPEC/DATA_FORMATS.md § Dates - ISO 8601 with UTC requires of every Groadmap
// timestamp. The hook is internal/utils' — the same one internal/web installs —
// so the two long-lived surfaces stamp their records identically and neither
// owns a private copy of the format (rmp task #386).
//
// The engine's own records pass through this handler too, and the handler builds
// the time attribute rather than the caller, so they are stamped by this rule as
// well: `rmp` does not merely relay those lines, it writes them.
func newLogger(w io.Writer) *slog.Logger {
	return slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{
		Level:       slog.LevelInfo,
		ReplaceAttr: utils.SlogTimestampUTC,
	}))
}

// Options is everything Run needs, resolved by the caller.
//
// Resolving the roadmap and the socket path is the CLI's half of the work and is
// done before anything is opened, created, or removed (SPEC/GRAPH.md § Server
// Startup, step 1), which is why this package receives the results rather than
// the roadmap name alone.
type Options struct {
	// Announce reports the bound socket to whatever surface started the server,
	// after the store is open and before the first connection is served. It is a
	// callback rather than a print because the OUTPUT is the CLI's: this package
	// serialises nothing (SPEC/ARCHITECTURE.md module 10).
	Announce func(socket string) error

	// ConfirmRoadmap is called once the store lock is held, before anything
	// else is probed, removed, bound or opened, and a non-nil result stops the
	// startup with that error. `rmp graph serve` passes the check that the
	// roadmap still exists: `rmp roadmap remove` takes the same lock while it
	// deletes the roadmap, so a server that takes it after such a removal must
	// find the roadmap gone and serve nothing (SPEC/GRAPH.md § Concurrency and
	// Recovery, obligation 1). It is a callback because resolving a roadmap is
	// the CLI's half of the work; nil skips the check.
	ConfirmRoadmap func() error

	// RoadmapName is the roadmap whose graph is served. It appears in the lock
	// failure's published line, which names the roadmap rather than the
	// directory.
	RoadmapName string

	// GraphDir is that roadmap's graph store directory. It MUST already exist
	// when Run is called: `rmp graph serve` creates it, and the creation is the
	// last action of step 1 of the startup sequence, which the CLI performs
	// before it reaches this package (SPEC/GRAPH.md § Server Startup, step 1).
	// The order matters to this package because the advisory lock step 2 takes
	// lives inside this directory.
	GraphDir string

	// SocketPath is the absolute path of the socket to bind: the default derived
	// from the roadmap, or the value of --socket.
	SocketPath string
}

// Run performs the whole of `rmp graph serve`: the startup sequence, the serve,
// and the ordered teardown. It returns nil when the server was stopped by SIGINT
// or SIGTERM, and a classified error otherwise.
//
// The order below is SPEC/GRAPH.md § Server Startup's, and it is load-bearing at
// every step: each one is what makes a later one safe.
//
//   - The lock is taken BEFORE the socket is probed, so a second server against
//     the same roadmap is refused by the lock without the incumbent's socket
//     being touched. The probe catches the case the lock cannot: a --socket path
//     some OTHER roadmap's server owns. The two interlocks are different and
//     neither is relied on to do the other's work.
//   - The listener is bound BEFORE the store is opened. The open costs up to
//     about a second on a large graph, and a caller that resolved the roadmap
//     during that second would find no socket, conclude that nothing is
//     listening, and fail — against a server that was, at that moment, starting
//     for it. Binding first spends that second with the socket already
//     accepting: a caller that arrives connects, waits for the handshake, and is
//     served.
//
// One window remains and is stated rather than hidden: between the lock and the
// bind no socket answers, so a caller that resolves inside it takes the direct
// path, waits the whole wait budget, and fails. The window is a probe, an unlink
// and a bind — microseconds, not the store open — and the failure is loud,
// deterministic, and cleared by retrying (SPEC/GRAPH.md § Lock Contention, the
// first of the three residual cases).
func Run(opts Options) error {
	// The diagnostic queue is emptied before this function returns, whatever it
	// returns and by whichever path. It is registered FIRST so that it runs
	// LAST: the final records this process writes are the teardown's own — a
	// store that failed to close, a shutdown checkpoint that failed — and they
	// are written after everything else has finished. Without this they could
	// still be queued when the process exits, and a mechanism introduced to
	// protect the server from a blocked stderr would have started losing the
	// very diagnostics that say something went wrong. The flush is bounded; see
	// [dropSink.Flush] for why it must be.
	defer stderrSink.Flush()

	// The engine's recovery reports what it finds through slog.Default() and
	// accepts no logger of its own: neither recovery.Options nor recovery.Open
	// takes one in the pinned engine. Left as it is, the process default hands
	// those records to the standard log package, which writes them to stderr in
	// its own format and in local time, outside the handler SPEC/GRAPH.md
	// § Server Diagnostics on Stderr requires of every line (rmp task #640).
	// Among them is the record the engine emits while it converts a store from
	// the earlier relationship-property format during the open, at INFO or at
	// WARN: it is one of this server's records, forwarded with the engine's level,
	// message and attributes unchanged, and its level decides nothing
	// (SPEC/GRAPH.md § Graph Store Format Migration, rule 11). The default is
	// therefore made this server's logger, before the store is opened at step 6,
	// and for the life of the process: this process is the server, its stderr
	// carries this logger's records and the error line and nothing else, and
	// restoring the previous default would not undo the redirection of the log
	// package that slog.SetDefault performs. Being emitted during step 6, the
	// conversion's record is queued, and the flush before the announcement puts
	// it on stderr before the socket reaches stdout.
	slog.SetDefault(logger)

	// Step 2. The exclusive advisory hold, under the ordinary bounded wait. The
	// only holder that can be met here is another server, since no other surface
	// opens the store: a server starting while an outgoing one is still draining
	// waits for it rather than failing on the first collision.
	hold, err := graphstore.Acquire(opts.GraphDir)
	if err != nil {
		return lockRefusal(opts.RoadmapName, err)
	}

	// The lock is also what `rmp roadmap remove` takes while it deletes the
	// roadmap, so a server that takes it only after such a removal must find
	// the roadmap gone and serve nothing. Existence is therefore confirmed
	// again here, once the lock is held and before anything is probed,
	// removed, bound or opened (SPEC/GRAPH.md § Concurrency and Recovery,
	// obligation 1).
	if opts.ConfirmRoadmap != nil {
		if err := opts.ConfirmRoadmap(); err != nil {
			hold.Release()
			return err
		}
	}

	// Step 3. Refuse to start when a live server already answers there, and leave
	// its socket exactly as it was found.
	if state, _ := graphclient.Resolve(context.Background(), opts.SocketPath); state.Served() {
		hold.Release()
		return fmt.Errorf("%w: a graph server is already serving %s", utils.ErrGraphServer, opts.SocketPath)
	}

	// Step 4. Replace a stale socket file: nothing answers there, so a file at
	// the path is a leftover from a process that was killed, and removing it is
	// what lets a relaunch after a kill succeed instead of failing on a name that
	// is already taken.
	removeStaleSocket(opts.SocketPath)
	// The same step removes the staging residue a server killed while it was
	// binding left beside the socket, and nothing else that carries the
	// reserved prefix (SPEC/GRAPH.md § Socket Path and Permissions, rule 9).
	removeStagingResidue(filepath.Dir(opts.SocketPath))

	// Step 5. Settle the processor parallelism first: every refusal of steps 1
	// to 4 has been passed, so a start that cannot proceed writes no record of
	// it, and the setting precedes the first accepted connection and the store
	// open, so no engine work runs under any other value (SPEC/GRAPH.md
	// § Processor Parallelism, rule 1).
	settleProcessorParallelism(logger)

	// Then bind, with the socket at mode 0600 from its first instant at the
	// path (see bind).
	ln, err := bind(opts.SocketPath)
	if err != nil {
		hold.Release()
		return err
	}

	// Step 6. Bring graph/ to owner-only modes, back the store up when it is
	// still in an earlier on-disk format, then open it — the engine converts
	// such a store during the open — and construct the engine, through the one lifecycle
	// internal/graphstore owns. A failure here closes the listener — which
	// unlinks the socket — so a caller waiting on the handshake sees the
	// connection dropped and fails, rather than falling back onto a lock this
	// process was about to hold (SPEC/GRAPH.md § Server Startup; § Graph Store
	// Format Migration, rules 1, 5, 7 and 9).
	st, err := openMigrating(hold)
	if err != nil {
		_ = ln.Close() //nolint:errcheck // the store never opened; the close error cannot be acted on
		return err
	}

	closer, srv, err := build(st, opts.GraphDir, productionCadence(), logger, ln.releaser)
	if err != nil {
		_ = closer.Close() //nolint:errcheck // tearing down a server that never served; the close error cannot be acted on
		_ = st.Close()     //nolint:errcheck // idem: the lock is released by this call whatever it returns
		_ = ln.Close()     //nolint:errcheck // idem
		return err
	}

	// Step 7. Take the signals over, and only then report the socket.
	//
	// The order is the load-bearing half of the repair for the defect rmp task
	// #388 records, and it is stated here rather than left to the reader: what a
	// SIGINT or a SIGTERM means to this process changes at this line, from the
	// exit-130 that cmd/rmp/main.go declares for a short-lived invocation to the
	// drain below. A caller learns this server exists from the announcement, so
	// taking over AFTER it would publish a process that can still be stopped the
	// wrong way, for as long as the take-over takes. Taking over first makes the
	// announcement mean what it says: a server that is ready is a server that
	// drains.
	//
	// Nothing is unprotected in between. internal/signals never unregisters, so
	// this is a change of owner rather than a re-registration; a signal that
	// arrives before this line runs the default action and exits 130, which is
	// the right answer for a server that has not announced itself yet.
	//
	// The release restores that default for the teardown that follows serve.
	sigCh, releaseSignals := signals.TakeOver()
	defer releaseSignals()

	// The announcement precedes the accept loop, so a caller that reads stdout
	// for the path has it before the first session can produce a diagnostic.
	//
	// The startup records are flushed FIRST, and that ordering is a guarantee
	// rather than a tidiness. The engine emits its two warnings — no
	// authentication, no transport security — while the server is being
	// constructed, several steps above this line, and SPEC/GRAPH.md
	// § Socket Path and Permissions rules 5 and 6 publish them as part of
	// startup. Queued, they arrive a few milliseconds AFTER the announcement,
	// so a caller that reads the path off stdout and then reads stderr sees no
	// warnings and concludes there are none. Those two warnings are the ones
	// that say every client is admitted without credentials and that Bolt
	// credentials travel in cleartext, so a deployment gated on their presence
	// would proceed on their absence. Measured before this flush existed: the
	// first complete line reached a line-oriented reader 5.1 ms after the
	// announcement, and the E2E case for those rules failed deterministically.
	//
	// The processor-parallelism record of step 5 is queued ahead of those
	// warnings and is flushed by the same call, for the same reason
	// (SPEC/GRAPH.md § Processor Parallelism, rule 4).
	//
	// This is the one place the sink's non-blocking property is deliberately
	// suspended, and it is safe here for a reason that does not hold later: at
	// this instant no session exists, so nothing the flush waits on is a
	// statement being served. The wait is bounded either way.
	stderrSink.Flush()

	if err := opts.Announce(opts.SocketPath); err != nil {
		_ = closer.Close() //nolint:errcheck // the announcement failed, so nothing was served; the close error cannot be acted on
		_ = st.Close()     //nolint:errcheck // idem
		_ = ln.Close()     //nolint:errcheck // idem
		return err
	}

	return serve(srv, ln, st, opts.SocketPath, sigCh, closer.failStop.stopped())
}

// backupClock is the clock a store backup is named by. It is a variable so a
// test can fix the instant a backup's name carries; production never reassigns
// it.
var backupClock = time.Now

// openMigrating is step 6 of SPEC/GRAPH.md § Server Startup: it backs the store
// up when it is still in an earlier on-disk format — the single-file
// write-ahead-log format or the earlier relationship-property format — opens it
// inside the hold, where the engine converts it, and removes the backup once the
// conversion has succeeded.
//
// It spends the hold either way, as [graphstore.Hold.Open] does. On success the
// returned Store owns the hold; on failure the hold is released and the error is
// the line the start ends with.
//
// # The order, and what each failure leaves
//
//   - On a platform with POSIX file modes the step begins with
//     [graphstore.SecureModes]: an entry of graph/ that cannot be brought to its
//     mode ends the start before the backup and the open, so graph/ is left as
//     the server found it, write.lock and any mode already narrowed aside.
//   - A store that owes no backup — never in an earlier format, already
//     converted, or not yet holding a store — is opened as on every start, and
//     nothing in this function writes a record (rules 1 and 2).
//   - A backup that fails ends the start BEFORE the store is opened, so the
//     engine converts nothing and graph/ is byte for byte what the server found,
//     write.lock aside (rule 7).
//   - An open that fails after the backup, and an open after which the readings
//     of rule 2 still find the store in an earlier format, keep the backup and
//     report its path at WARN before the open-or-recovery line (rule 9).
//   - A conversion that succeeded removes the backup it took, and only that one,
//     and reports the removal at INFO; a removal that fails is reported at WARN
//     naming what remains, and the server starts all the same (rule 9).
//
// Every record is queued here, before the socket is announced, and the caller
// flushes the queue before the announcement or the error line (rule 10).
func openMigrating(hold *graphstore.Hold) (*graphstore.Store, error) {
	// The step begins by bringing graph/ and every entry below it to 0700 and
	// 0600, under the lock and before the backup and the open: the umask covers
	// only what this process creates, and a store can carry a wider entry that
	// it did not create (SPEC/GRAPH.md § Persistence Layout, rule 4). An entry
	// that cannot be made private ends the start as a store that cannot be
	// opened, with nothing backed up and nothing converted.
	if err := graphstore.SecureModes(hold.Dir()); err != nil {
		hold.Release()
		return nil, err
	}

	due, err := graphstore.NeedsBackup(hold.Dir())
	if err != nil {
		hold.Release()
		return nil, err
	}
	if !due {
		return hold.Open()
	}

	backup, err := graphstore.TakeBackup(hold.Dir(), backupClock())
	if err != nil {
		hold.Release()
		return nil, err
	}
	logger.Info("graph store backed up before its conversion from an earlier on-disk format",
		slog.String("backup", backup.Path()))

	st, err := hold.Open()
	if err != nil {
		logBackupKept(backup)
		return nil, err
	}
	converted, err := graphstore.Converted(hold.Dir())
	if err == nil && !converted {
		err = fmt.Errorf("%w: graph store unavailable: the store is still in an earlier on-disk format after "+
			"the open, so it was not converted", utils.ErrGraphStore)
	}
	if err != nil {
		logBackupKept(backup)
		_ = st.Close() //nolint:errcheck // the start is failing on the conversion; the close releases the hold whatever it reports
		return nil, err
	}

	if remaining, err := backup.Remove(); err != nil {
		logger.Warn("graph store converted, but its backup could not be removed; remove it by hand",
			slog.String("backup", remaining), slog.String("err", err.Error()))
	} else {
		logger.Info("graph store converted; the backup taken before the conversion was removed",
			slog.String("backup", backup.Path()))
	}
	return st, nil
}

// logBackupKept reports a backup kept because the conversion it protected did
// not succeed (SPEC/GRAPH.md § Graph Store Format Migration, rule 9).
func logBackupKept(backup *graphstore.Backup) {
	logger.Warn("graph store open failed after its backup; the backup is kept, and the store may already "+
		"have been partly converted by the engine",
		slog.String("backup", backup.Path()))
}

// lockRefusal words an exhausted wait for the graph store lock in the terms the
// reader can act on (SPEC/COMMANDS.md § Graph Server Socket Error Lines).
//
// internal/graphlock reports a busy store, which is the right wording for a
// short-lived invocation contending with another. It is the wrong wording here: a
// server holds the lock for its whole process lifetime, so a second
// `rmp graph serve` against the same roadmap is the overwhelmingly likely cause
// and the line says so. It says "may" because the lock records no holder — the
// invocation reports the likely cause and does not assert it.
//
// Only the exhausted wait is reworded. Every other way the acquisition can fail —
// a lock file that cannot be opened at all — arrives already classified and is
// returned untouched, because a second server is not a plausible cause of it.
func lockRefusal(roadmapName string, err error) error {
	if !errors.Is(err, graphlock.ErrBusy) {
		return err
	}
	return fmt.Errorf("%w: cannot take the graph store lock for roadmap %q: "+
		"another rmp graph serve may already be running for it", utils.ErrGraphStore, roadmapName)
}

// removeStaleSocket removes the socket file at path when one is there and nothing
// is listening behind it.
//
// It removes a SOCKET and nothing else. `--socket` is a caller-supplied path, and
// a step that removed "any file at the path" would delete whatever the caller
// mistyped. A path occupied by something that is not a socket is left exactly as
// it was, and the bind that follows fails with the published bind line instead —
// which is the outcome a reader can act on, and the one that destroys nothing.
//
// A removal that fails is not reported here either: what matters is whether the
// bind succeeds, and the bind's own failure is the published line for it.
func removeStaleSocket(path string) {
	info, err := os.Lstat(path)
	if err != nil || info.Mode()&os.ModeSocket == 0 {
		return
	}
	_ = os.Remove(path) //nolint:errcheck // a removal that fails surfaces as the bind failure below, with its own published line
}

// build assembles the durability stack and the Bolt server over an open store.
//
// The checkpointer is what folds the write-ahead log into the snapshot, at the
// two moments SPEC/GRAPH.md § Durability and Checkpointing in a Long-Lived
// Process fixes: at a due instant of the cadence while the server runs (rules 5,
// 9 and 10), and at shutdown (rule 4). The server does not checkpoint per write,
// but the log would otherwise grow for the whole process lifetime and the cost of
// recovering from a kill would grow with it.
//
// Three of the options are what make the snapshot it writes correct, and none is
// optional:
//
//   - WithCommitSerialiser hands it the store's commit lock. The engine's own
//     commit mutex is private, so the mutex a checkpointer is constructed with can
//     never be it; without the serialiser the capture is not a transaction
//     boundary and the snapshot can carry a transaction's two new nodes without
//     its edge.
//   - WithConstraintSpecs and WithIndexSpecs make the snapshot carry the
//     registered schema. Without them the checkpointer writes a schemaless
//     snapshot and truncates the log after it, which destroys every CREATE INDEX
//     and CREATE CONSTRAINT the graph has seen — the defect of release 1.15.2,
//     arriving through the engine instead of through our own snapshot call.
//
// # Why the checkpointer is given no cadence
//
// Its Config carries the directory and nothing else. A zero MaxAge disables the
// engine's age trigger and a zero Interval builds no ticker, so the engine's loop
// folds only when it is asked to. It is asked by exactly two parties, both in
// this package and both through one [foldGate]: [inFlightCheckpoint], at the
// instants the cadence makes a fold due, and [shutdownCloser], at shutdown.
//
// That is the whole point of the arrangement. The engine's loop folds
// unconditionally — it serialises the whole graph and rewrites the whole snapshot
// at every fold it takes, whether or not anything was appended since the last
// one — so a server left to it rewrote its snapshot at every tick while no client
// was connected, and, under the engine pinned before GoGraph v0.17.1, published
// at the first tick after a cut write the residue that write then left behind
// (see [foldGate]). Driving the fold from here puts both
// folds behind the gate the store lifecycle owns (rules 9 and 10).
//
// A [shutdownCloser] over the composed store.DB is handed to the server as its
// Closer, which is what puts the shutdown checkpoint and the write-ahead log's
// close AFTER the drain rather than beside it: the server closes it only once no
// connection can still be writing. WithQuiesce runs that close inside the same
// commit lock, so an in-flight commit finishes before the writer is flushed and
// closed.
//
// WithFinalCheckpoint is deliberately NOT set, and [shutdownCloser] takes that
// checkpoint instead. The two run at the same instant and in the same order; what
// differs is that the composed store discards the checkpoint's error into a
// metric this project does not read, and shutdownCloser reports it — and that the
// composed store's would be ungated. See there.
//
// The cadence is a PARAMETER rather than a constant read from here, for the
// reason [checkpointCadence] gives. Production passes [productionCadence]; a
// disabled cadence starts no in-flight fold at all.
//
// memory, which may be nil, is told when every fold starts and when a fold
// that ran ends: the server passes its memory releaser, so the memory a fold
// used is returned to the operating system when the fold ends (see
// [foldGate.foldIfOwed]).
func build(st *graphstore.Store, graphDir string, cadence checkpointCadence, log *slog.Logger, memory memoryLedger) (*shutdownCloser, *server.Server, error) {
	txnStore := st.Txn()
	engine := st.Engine()

	// The mutex is unused: WithCommitSerialiser supersedes it, and the engine's
	// own commit lock is what the checkpointer must actually hold. The engine
	// requires the parameter all the same, so a throwaway is what is passed.
	var unused sync.Mutex

	cp := checkpoint.New[string, float64](
		checkpoint.Config{Dir: graphDir},
		st.Graph(), st.WAL(), &unused,
		checkpoint.WithCommitSerialiser[string, float64](txnStore.RunUnderCommitLock),
		checkpoint.WithMapperCodec[string, float64](txnStore.Codec()),
		checkpoint.WithWeightCodec[string, float64](txnStore.WeightCodec()),
		checkpoint.WithConstraintSpecs[string, float64](engine.ConstraintSpecsForSnapshot),
		checkpoint.WithIndexSpecs[string, float64](engine.IndexSpecsForSnapshot),
	)
	// The loop is what answers a fold request, so it runs even though it never
	// folds on its own. Its lifetime is bounded by store.DB.Close, which stops
	// it, and not by this context: a context cancelled from here would stop the
	// loop before the shutdown checkpoint could be requested of it.
	cp.Start(context.Background())

	db := store.New(st.WAL(),
		store.WithCheckpointer(cp),
		store.WithQuiesce(txnStore.RunUnderCommitLock))

	gate := &foldGate{st: st, cp: cp, memory: memory}
	// The engine's index state is read through the graph on every confirmation
	// rather than captured once, because the engine reads it the same way.
	graph := st.Graph()
	watch := newFailStopWatch(func() error { return graph.IndexManager().Undefined() }, gate)
	closer := &shutdownCloser{db: db, gate: gate, failStop: watch}

	if cadence.maxAge > 0 {
		closer.inFlight = newInFlightCheckpoint(gate.foldIfOwed, cadence, log)
		closer.inFlight.start()
	}

	// The server's logger is the one place a statement's fail-stop refusal stays
	// recognisable inside this process; see failstop.go.
	srv, err := server.NewServer(engine, serverOptions(closer, watchedLogger(log, watch)))
	if err != nil {
		return closer, nil, fmt.Errorf("%w: graph server unavailable: %v", utils.ErrGraphServer, err)
	}
	return closer, srv, nil
}

// foldGate is the ONE place either of the server's checkpoints folds through,
// and it is what puts both behind the store lifecycle's gate.
//
// # The gate, and why it is the store's and not this package's
//
// Every fold passes through graphstore.Store.CheckpointIfAppended, which folds
// only when the write-ahead log holds a durable record no fold has covered —
// including records the store already held when it was opened — and records a
// position the fold is proven to have covered as the mark the next call compares
// against. SPEC/GRAPH.md
// § Durability and Checkpointing in a Long-Lived Process, rules 4 and 5, require
// ONE comparison and ONE mark for both folds, so neither fold carries a copy of
// the rule; this type is how both reach the single realisation of it.
//
// # What an ungated fold costs
//
// A fold serialises the whole live graph and rewrites the whole snapshot, so a
// fold nothing owes is a write that grows with the graph and changes files an
// idle server must leave byte for byte (rules 8 and 10). That is why the gate is
// a requirement and not an optimisation.
//
// A cut write no longer adds a residue for such a fold to publish. Under the
// engine pinned before GoGraph v0.17.1 the rollback of a write the budget cut
// restored the logical graph but kept a physical place for every node
// identifier the statement had reserved, and a fold serialised that residue:
// rmp task #380 measured one cut `MATCH (a),(b),(c) CREATE ()` over a store of
// 600 nodes growing the snapshot by orders of magnitude. The pinned engine's
// rollback releases the node keys the statement minted and leaves only holes
// that cost no memory; what survives is the reservation of those identifiers,
// which the statement leaves in the log, which recovery replays, and which no
// later fold turns into stored state. A cut statement commits nothing, so the
// gate owes no fold on its account; the reservations change no element of the
// graph, and Groadmap accepts them as the engine's behaviour (rule 8).
//
// # Why the gate also refuses after a fail-stop
//
// A fold serialises the engine's secondary indexes as they stand in memory. Once
// the server has recognised that the engine fail-stopped, their state is
// undefined, so from that moment no fold starts — neither in flight nor at
// shutdown — and the unfolded tail is left for the next open to replay, which
// rebuilds the indexes from the recovered graph. A fold that had already started
// is not interrupted (SPEC/GRAPH.md § Server Diagnostics on Stderr; § Durability
// and Checkpointing in a Long-Lived Process, rule 4).
//
// # Why the mutex
//
// The in-flight fold and the shutdown checkpoint must never run at the same time
// (rule 10), and the Store's mark is unsynchronised bookkeeping (see
// graphstore.Store). The shutdown also stops the in-flight fold before it
// checkpoints, which already keeps the two apart; the mutex is what makes that a
// property of this type rather than of the order in which its callers happen to
// run.
type foldGate struct {
	st *graphstore.Store
	cp *checkpoint.Checkpointer[string, float64]
	// memory, when set, is told when a fold starts and when a fold that ran
	// ends; see foldIfOwed. It is fixed at construction, before any fold can
	// run.
	memory memoryLedger
	mu     sync.Mutex
	// failStopped is set once the server has recognised that the engine
	// fail-stopped; from then on no fold starts. It is read under mu, so a fold
	// already holding the mutex when it is set runs to its end.
	failStopped atomic.Bool
}

// refuseFolds makes every later fold a no-op, because the engine fail-stopped.
// It does not wait for a fold in progress, which is allowed to finish.
func (g *foldGate) refuseFolds() { g.failStopped.Store(true) }

// foldIfOwed folds the write-ahead log into the snapshot when, and only when, the
// log has grown since it was last folded, and reports whether a fold ran.
//
// The request is unbounded on purpose: SPEC/GRAPH.md § Server Shutdown and the
// Drain does not bound the shutdown, and a deadline here would abandon a capture
// that is quiescing behind an undo replay rather than shorten it. The in-flight
// fold inherits the same property, which is why stopping the in-flight fold waits
// for one in progress rather than abandoning it.
//
// A fold that ran serialised the whole graph, and the memory that took is
// garbage once it returns. It is handed back to the operating system through
// memory, outside the gate's mutex, for the reason [memoryReleaser] gives:
// an idle server triggers no collection of its own, and the runtime's
// background scavenger returns such memory over minutes. Measured on rmp task
// #589: an in-flight fold after a cut write took an idle server from 0.38 GB
// to 1.1 GB, where it stayed for more than two minutes without this release.
//
// The fold is owed on a statement's terms (SPEC/GRAPH.md § Statement-Scoped
// Memory Release, rule 3): its start is taken before the gate's mutex, earlier
// than the fold's first allocation, so a release made while the fold runs
// makes its end release unconditionally.
func (g *foldGate) foldIfOwed() (bool, error) {
	var start uint64
	if g.memory != nil {
		start = g.memory.statementStarted()
	}
	ran, err := g.fold()
	if ran && g.memory != nil {
		g.memory.statementEnded(start)
	}
	return ran, err
}

// fold is foldIfOwed's fold, under the gate's mutex.
func (g *foldGate) fold() (bool, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.failStopped.Load() {
		return false, nil
	}
	return g.st.CheckpointIfAppended(func() error {
		return g.cp.TriggerCtx(context.Background())
	})
}

// shutdownCloser is what the engine's server closes once its connections have
// drained, and it is steps 4 and 5 of SPEC/GRAPH.md § Server Shutdown and the
// Drain: checkpoint and truncate the write-ahead log, then close the store's
// durability stack.
//
// # Why it exists rather than the composed store alone
//
// The composed store takes that checkpoint itself when it is constructed with a
// final-checkpoint option, in the same place and in the same order. What it does
// NOT do is gate it or report the outcome: its own documentation makes the final
// checkpoint best-effort and its error is deliberately dropped into a metric, on
// the ground that durability does not depend on it. That ground is correct —
// every acknowledged commit is already durable in the write-ahead log, which is
// why step 7 still exits 0 — and the conclusion drawn from it is not ours to
// draw: SPEC/GRAPH.md § Durability and Checkpointing in a Long-Lived Process,
// rule 7, and § Synchronous Checkpoint on Write's failure policy both require a
// checkpoint failure to reach the reader as a diagnostic without changing the
// exit code. A server that silently skipped its shutdown checkpoint left a
// write-ahead log the next open replays in full and a snapshot older than the
// graph, and nothing anywhere said so.
//
// So the checkpoint is requested here, through the same [foldGate] the in-flight
// fold uses, where the error is in hand, and the composed store is then closed
// for the two steps whose ordering it exists to own: stop the checkpoint loop,
// then close the write-ahead log under the commit lock. Requesting it before that
// close is not a choice either — a stopped checkpointer refuses the request — and
// it is the same order the composed store performs internally.
//
// # Why no error is exempted
//
// Every way this checkpoint can fail is worth a line. A refusal from a stopped
// checkpointer cannot happen from here — the loop is stopped only by the close
// below, after this request — so treating one as benign would silence the one
// message that would tell us the assumption had broken. The remaining failures
// are a write-ahead log the engine has poisoned, a capture that could not reach a
// transaction boundary, and a snapshot the filesystem refused; a reader can act
// on each of them and on none of them silently.
//
// Close is idempotent and returns the same result to every caller, which is what
// the engine requires of it: the server closes it from whichever of its two
// drained exit paths reaches the once-guard first, and Run closes it directly on
// the startup paths where nothing was ever served.
type shutdownCloser struct {
	db *store.DB
	// gate is the one path either checkpoint folds through; see [foldGate]. The
	// store's own Close stays with Run, which took the hold.
	gate *foldGate
	// inFlight is the in-flight fold, or nil when the cadence is disabled. Close
	// stops it before anything else; see there for why.
	inFlight *inFlightCheckpoint
	// failStop recognises a fail-stopped engine from a statement's failure. Once
	// it has, the gate refuses every fold, so Close takes no shutdown checkpoint;
	// serve waits on it beside the signals.
	failStop *failStopWatch
	err      error
	once     sync.Once
}

// Close performs the shutdown checkpoint and then closes the durability stack.
//
// The returned error is the composed store's — in practice the write-ahead log's
// close — and never the checkpoint's, which is reported instead. That is the
// division SPEC/GRAPH.md fixes: a failed close of the log is a teardown failure,
// and a failed checkpoint after commits that are already durable is a diagnostic.
//
// # Why the in-flight fold is stopped FIRST
//
// The in-flight fold and the shutdown checkpoint never run at the same time, and
// they share one mark (SPEC/GRAPH.md § Durability and Checkpointing in a
// Long-Lived Process, rule 10). Stopping the in-flight fold joins its goroutine,
// waiting for a fold already in progress to finish rather than abandoning it, so
// by the time the shutdown checkpoint consults the gate, the mark already records
// whatever that fold covered, and no in-flight fold can begin behind it. It also
// means no goroutine of this package outlives the server.
func (c *shutdownCloser) Close() error {
	c.once.Do(func() {
		if c.inFlight != nil {
			c.inFlight.stop()
		}

		// Step 4, under the gate: fold ONLY if the write-ahead log has grown since
		// it was last folded, and never once the engine has been recognised as
		// fail-stopped, when the gate refuses and this step is skipped. See
		// [foldGate] for both.
		if _, err := c.gate.foldIfOwed(); err != nil {
			logger.Error(shutdownCheckpointMessage(err), slog.String("err", err.Error()))
		}
		// Step 5, the store's half: stop the checkpoint loop, then close the
		// write-ahead log inside the commit lock. Releasing the exclusive
		// advisory hold is the other half and stays with the caller that took it.
		c.err = c.db.Close()
	})
	return c.err
}

// shutdownCheckpointMessage words the shutdown checkpoint's failure, and chooses
// between the two conditions a checkpoint can be in.
//
// Both branches name THIS checkpoint rather than checkpoints in general, and that
// is load-bearing rather than tidy: the in-flight fold reports on the same stderr
// stream of the same process, and a reader must be able to tell which of the two
// failed (see checkpointwatch.go, which owns the other subject line).
//
// The general branch says what is safe and what did not happen, which is the
// whole of what an operator can act on for a condition that may clear the next
// time a checkpoint runs. The other branch is the one case where it cannot clear:
// the field the snapshot format refuses is committed graph state, so it refuses
// every later checkpoint too — including this one, on every later shutdown of
// this store — until a statement removes or shortens it. Its wording is
// graphstore's, shared with the in-flight fold's report so the four things
// SPEC/GRAPH.md § Field Length Limits, rule 9, requires are said once rather than
// twice.
//
// Neither branch folds in the engine's own error: the caller logs it as the "err"
// attribute, which is where a reader of structured output finds which field is at
// fault.
func shutdownCheckpointMessage(err error) string {
	if graphstore.CheckpointRefusedFieldTooLong(err) {
		return graphstore.FieldTooLongCheckpointDiagnostic("the graph server's shutdown checkpoint")
	}
	return "the graph server's shutdown checkpoint failed; every acknowledged commit is still " +
		"durable in the write-ahead log and the next open recovers it, but the log was not folded " +
		"into the snapshot and the next open replays it in full"
}

// serverOptions is every option Groadmap fixes on the engine's Bolt server, and
// nothing else: an option the engine owns is left at the engine's own default
// rather than restated, because restating one would give this project a fact a
// dependency bump can falsify in silence (SPEC/GRAPH.md § Server Options).
//
// What is fixed, and why each:
//
//   - Auth is set explicitly to the handler that admits everyone. The engine
//     refuses to construct a server with no handler at all, so "no
//     authentication" here is a declaration and never an oversight. A caller that
//     can open the socket can read, write, delete and change the schema of that
//     roadmap's graph; the filesystem is the access control and it is the whole of
//     the access control there is.
//   - Closer is the composed durability stack, torn down after the drain.
//   - The statement bound is the graph store's, read from the one declaration the
//     other two surfaces already read, so a change to it changes all three
//     together. The MAXIMUM alone carries it, and that is enough: the engine
//     clamps a client-supplied timeout to the maximum and applies the maximum
//     unconditionally to a statement that supplies none, so a client can neither
//     raise its own statement timeout above the bound `rmp graph client` and the
//     web graph data endpoint obey nor escape that bound by naming no timeout at
//     all. A DEFAULT equal to the maximum is therefore one bound written twice: it
//     adds no bound and adds a second copy of the budget to this configuration —
//     a second thing that can be changed alone, and so a second thing that can
//     disagree with the first. The consequence of capping the maximum is stated
//     rather than left to be discovered: the engine clamps an explicit
//     transaction's total life by that same maximum, so a BEGIN-to-COMMIT sequence
//     has the same 5 seconds in total that a single statement has, however many
//     statements it carries.
//   - MaxConnections is the capacity decision, and it is the only one: every
//     other count the engine caps is reached through a connection first. See
//     maxConnections, which states both what it bounds and what it cannot.
//   - MaxOpenTxPerPrincipal is fixed EQUAL to that ceiling. It cannot bind — a
//     connection holds at most one open transaction — and it is set anyway, so
//     that the configuration carries no number that reads as a bound and is not
//     one. See maxOpenTxPerPrincipal.
//
// What is deliberately NOT fixed:
//
//   - The connection timeout, and of everything left at the engine's own default
//     this is the one whose absence has consequences worth naming here. The engine
//     documents it as the silent gap between messages, but it reaches both
//     directions of the socket and it reaches them while a statement is running:
//     on the read side it is armed as a read deadline that stays in force while
//     the message loop executes the previous statement, and on the write side it
//     is armed afresh before every response the server writes, every record of a
//     streamed result included. One value would therefore govern a statement, an
//     idle session and a parked write, because all three are the same deadline.
//     Three bounds are absent in consequence, and each is stated rather than left
//     to be discovered. FIRST, no second, unrelated deadline sits over a
//     statement, which is the one absence that is a benefit: a statement that
//     overruns the budget is answered whenever the engine returns rather than
//     losing its connection first, so the statement bound above is the only
//     deadline over a statement. SECOND, a session that sends nothing is not
//     reclaimed — it keeps that session, and the connection slot it occupies,
//     until it disconnects or the server stops; `rmp graph client` sends one
//     statement per invocation and then disconnects, so this product's own client
//     never reaches the case and a longer-lived Bolt client is what does. What
//     that absence does NOT reach is the unauthenticated version-negotiation
//     handshake, which the engine bounds separately, unconditionally, and with a
//     deadline this option does not configure and Groadmap cannot set: MEASURED
//     against this server, a peer that connected and then said nothing at all was
//     dropped by the engine, so the absence above begins once a peer has spoken
//     Bolt. THIRD, and this is the consequential one, a write to a peer that has
//     stopped reading never fails on a deadline, and that parked write holds the
//     server's shutdown: step 3 of the shutdown closes the socket of a peer that
//     was already parked when the drain began, but a peer that parks AFTER that
//     mark is not selected and nothing else releases it, so a signalled server
//     may never exit at all and `SIGKILL` is then the only remedy left. See
//     [serverListener.cutBlockedWrites] for exactly what the cut reaches, and
//     SPEC/GRAPH.md § Server Options for why replacing the lost bound with a
//     Groadmap-owned one is deliberately not specified.
//   - The inbound message and decode bounds. The requirement on them is a floor,
//     not a value: a statement `rmp graph client` accepts is a statement this
//     server must accept, so they must leave room for a query of the maximum
//     length together with the protocol framing around it. The engine's defaults
//     already do, and lowering either would be a narrowing of the statement
//     surface rather than a tuning change.
//   - The database name. A server serves one roadmap's graph and exposes exactly
//     one database, under the engine's own default name.
func serverOptions(closer io.Closer, log *slog.Logger) server.Options {
	return server.Options{
		Auth:                  server.NoAuthHandler{},
		Closer:                closer,
		Logger:                log,
		MaxStatementTimeout:   graphlock.StatementBudget,
		MaxConnections:        maxConnections,
		MaxOpenTxPerPrincipal: maxOpenTxPerPrincipal,
	}
}

// serve runs the accept loop until a signal arrives, then performs the shutdown
// sequence of SPEC/GRAPH.md § Server Shutdown and the Drain.
//
// sigCh is the channel [Run] took the signals over on, one step before the
// announcement. This command interprets a signal as an instruction to stop
// rather than as an interruption of unfinished work, so it drains, checkpoints
// and exits 0 where cmd/rmp/main.go's default action would exit 130 and skip the
// drain and the checkpoint. The lock is deliberately absent from that list: exit
// 130 does skip the explicit release, but the lock is flock(2) held by the open
// file description, so the kernel drops it however the process exits. Naming it
// as a cost reads as a lock left stranded, which does not happen — see
// internal/graphlock and SPEC/GRAPH.md § Concurrency and Recovery. `rmp web`
// takes the same signals over, through the same package, for the same reason.
//
// The channel arrives as a parameter rather than being registered here because
// the take-over has to happen before the announcement and the announcement
// happens in [Run]; see the comment at that line, and internal/signals for why
// re-registering is what the defect was.
//
// failStop closes once a statement's failure has shown that the engine
// fail-stopped (see failstop.go). It starts the same shutdown a signal does,
// without the shutdown checkpoint, and the server then ends with its own line
// and exit code 1 rather than 0.
func serve(srv *server.Server, ln *serverListener, st *graphstore.Store, socketPath string,
	sigCh <-chan os.Signal, failStop <-chan struct{}) error {
	// The context is never cancelled. Cancelling it is one of the two ways to
	// stop the engine's server, and both of them CUT: every connection's context
	// derives from this one. The drain below is what stops it instead.
	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(context.Background(), ln) }()

	var signalled bool
	var runErr error
	select {
	case <-sigCh:
		signalled = true
		runErr = stop(srv, ln, serveErr)
	case <-failStop:
		// The engine fail-stopped. The shutdown is the signal's, from its first
		// step: the gate already refuses every fold, so step 4 is skipped, and
		// the line and the exit code are decided below (SPEC/GRAPH.md § Server
		// Shutdown and the Drain).
		runErr = stop(srv, ln, serveErr)
	case runErr = <-serveErr:
		// The accept loop failed on its own, which is not a stop this command
		// asked for. The durability stack is already torn down: the engine closes
		// it on its own exit path, after its connection drain.
	}

	// Steps 4 and 5 completed inside the engine's post-drain close, which is where
	// [shutdownCloser] runs: it took the checkpoint that folds the write-ahead log
	// into the snapshot and truncates it, reported that checkpoint if it failed,
	// stopped the checkpoint loop, and closed the write-ahead log. What is left is
	// this package's half of step 5 — releasing the exclusive advisory hold —
	// which Close performs whatever the write-ahead log reports.
	// wal.ErrWriterClosed is that report's expected value here and is not a
	// failure: the log was closed by the composed store a moment ago,
	// deliberately, and this call is what releases the lock behind it.
	if err := st.Close(); err != nil && !errors.Is(err, wal.ErrWriterClosed) {
		logger.Error("graph store close failed", slog.String("err", err.Error()))
	}

	// Step 6.
	removeSocketIfStale(socketPath)

	// A fail-stopped engine ends the server with its own line and exit code 1,
	// whichever way the shutdown began: a fail-stop recognised during a
	// signalled drain is still the condition the operator must act on. The line
	// is written once, by the caller, after this function and the diagnostic
	// queue have finished (SPEC/GRAPH.md § Server Diagnostics on Stderr).
	select {
	case <-failStop:
		if runErr != nil {
			logger.Error("graph server teardown reported a failure", slog.String("err", runErr.Error()))
		}
		return errFailStopped
	default:
	}

	if !signalled {
		if runErr == nil {
			// Serve returned without an error and without a signal. Nothing is
			// listening any more, so reporting success would tell a caller the
			// server had been stopped on purpose.
			return fmt.Errorf("%w: the graph server stopped accepting connections", utils.ErrGraphServer)
		}
		return fmt.Errorf("%w: graph server failed: %v", utils.ErrGraphServer, runErr)
	}

	// A teardown failure after a signal is a diagnostic and not an exit code. The
	// exit-code table of SPEC/COMMANDS.md § Serve Exit Codes admits no code for
	// one, and it is right not to: every acknowledged commit was made durable
	// before it was acknowledged, so a failure of the shutdown's own bookkeeping
	// costs no committed data.
	if runErr != nil {
		logger.Error("graph server teardown reported a failure", slog.String("err", runErr.Error()))
	}
	return nil
}

// stop performs steps 1 to 3 of the shutdown sequence and waits for the engine's
// server to return.
//
//  1. Stop accepting new connections. Closing the listener is what does it, and
//     it also unlinks the socket file, so a caller that resolves the roadmap from
//     this moment on reads no socket and takes the direct path — which is the
//     second of the three residual cases SPEC/GRAPH.md § Lock Contention records.
//     The in-flight sessions are untouched: the wrapper keeps the engine inside
//     its accept call, so the engine has not yet reached the cancellation its own
//     exit path performs.
//  2. Wait, bounded, for what is in flight to reach a quiescent point.
//  3. Cut what the drain could not finish, and shut the engine's server down.
//     The engine's shutdown cancels every connection's context, which is the
//     whole of the cut it can perform; the socket close beside it is this
//     package's half, and see [serverListener.cutBlockedWrites] for the one
//     session it reaches that a cancellation does not.
//
// Shutdown is given a context with NO deadline of its own, deliberately, and the
// final wait on Serve is unbounded for the same reason. A statement the budget
// cut while it was writing is inside an undo replay the engine takes no
// cancellation for, and the store cannot close until that call has returned, so
// the shutdown lasts as long as that replay lasts whatever any bound says — 35.6
// seconds is the longest measured, with no ceiling established, and an earlier
// run of the same shape measured 34.5 seconds. A deadline here would not shorten
// it; it would only abandon the connections and leave the composed store to be
// closed by the engine's other exit path, which is the same wait reached less
// directly.
//
// # Why a cut and not a bound
//
// That reasoning covers a session the ENGINE is still working for and covers
// nothing else, and until rmp task #396 this function drew no line between the
// two. A session goroutine parked on a socket whose peer has stopped reading is
// not slow, it is stopped, and waiting for it buys nothing — but the engine holds
// Serve behind BOTH, because Serve is a WaitGroup over the connection goroutines
// and cannot tell which is which.
//
// This package can. A blocked session is inside [drainConn.Write] and an engine
// call is not, so the two are separated by an observation rather than by a
// deadline, and only the first is cut. Nothing is abandoned: the store is still
// closed by the engine from a fully drained exit path, the shutdown checkpoint is
// still taken there, and a session the engine is still working for is still
// waited for without limit. Measured on rmp task #396, against a peer that
// stopped reading: Serve returned at 60.0 s without the cut and at 7.5 s with it,
// while the same cut applied to a server inside an undo replay moved nothing
// (34.3 s against 32.9 s, inside the spread of the replay itself).
func stop(srv *server.Server, ln *serverListener, serveErr <-chan error) error {
	ln.stopAccepting()
	ln.markWrites()
	drain(srv, ln)
	if cut := ln.cutBlockedWrites(); cut > 0 {
		// The record is the SHUTDOWN's and is emitted here rather than inside the
		// cut, because what an operator needs to know is that the server chose
		// this. The engine reports the same event from the other end — a
		// `bolt: write error ... use of closed network connection` per closed
		// socket — and on its own that line reads as a network fault a client
		// caused, which is the difference between an operator investigating and
		// an operator moving on.
		//
		// A COUNT and not an identity, because there is no identity to report: a
		// Unix domain socket carries no client address, and the engine's own
		// records of these same connections render it `remote=@`.
		//
		// It goes through the same queue every other record does, which is
		// acceptable here for a reason that would not hold on the serving path:
		// this is a shutdown event, it is emitted once, and Run empties the queue
		// before the process returns (SPEC/GRAPH.md § Server Diagnostics on
		// Stderr).
		logger.Warn("the graph server's shutdown closed connections whose peer had stopped "+
			"reading; each had held one socket write open for the whole drain, and no deadline "+
			"is armed on such a write, so nothing else would have ended those sessions at all",
			slog.Int("connections", cut))
	}

	shutdownErr := srv.Shutdown(context.Background())

	// Release a blocked Accept unconditionally. Shutdown closes the listener on
	// the way past, which releases it — but only if it found one to close, and it
	// finds none when the signal arrives before the goroutine above has entered
	// Serve. In that window Shutdown returns having cancelled nothing, Serve then
	// starts against a listener this shutdown has already stopped, and its Accept
	// would block for ever on a release nobody performs. Closing here is idempotent
	// and costs nothing on the ordinary path.
	_ = ln.Close() //nolint:errcheck // the wrapper's Close reports no error by construction

	serveReturn := <-serveErr

	// The listener was closed on purpose, so the accept failure that ended the
	// loop is this shutdown's own doing rather than a fault.
	if errors.Is(serveReturn, net.ErrClosed) {
		serveReturn = nil
	}
	return errors.Join(shutdownErr, serveReturn)
}

// drain waits for the work in flight to finish, bounded by the graph store's wait
// budget.
//
// The bound is REUSED rather than replaced by a figure of its own, so the project
// keeps one set of timing numbers. It is the right quantity because it is the one
// a waiter is already required to survive: the longest lawful hold of a statement
// that is a read or that runs to completion.
//
// # What quiescence is here, and what it is not
//
// It is two conditions together: no connection is live, and no explicit
// transaction is open. A connection that has closed has been answered — the
// engine writes a response before it reads the next message, and a client that
// has gone has nothing outstanding — and a transaction the engine still lists is
// in flight whatever its connection is doing.
//
// It is NOT "every connection is idle between messages", although that is the
// signal this drain wants and the one it was first written to use. MEASURED: the
// engine gives every connection a dedicated reader goroutine that reads the next
// message WHILE the message loop executes the previous one, so a connection is
// blocked in a read almost all of the time — including throughout a statement's
// execution. A drain keyed on "blocked in a read" is therefore vacuously
// satisfied, and it cut a statement that had been running for 1.5 seconds inside
// a shutdown that took 20 milliseconds. The same read-ahead is why an ARMED
// connection timeout would double as a statement bound — one goroutine's read
// deadline arms across another's execution — which is one of the reasons Groadmap
// leaves that option at the engine's own default (see serverOptions).
//
// The finer signal that WOULD distinguish the two — matching each message read
// against the terminal response written for it — is available only by telling a
// streamed record apart from a final summary, which means decoding the protocol
// at the transport. Groadmap defines no protocol and reads none: the whole of the
// Bolt layer is the engine's (SPEC/GRAPH.md § The Dedicated Graph Server), and a
// second, partial decoder here would be a second answer to what a message means.
//
// The cost of the coarser signal is stated rather than hidden: a client that
// holds a session open without using it keeps the drain running for its whole
// bound, because nothing outside the engine can tell that session apart from one
// whose statement is still executing. The cost is bounded, it is paid only at
// shutdown, and it is paid in the safe direction — waiting for a session that
// owed nothing, rather than cutting one that did.
//
// # What the drain does not guarantee
//
// It does not guarantee completion. The bound is finite, and past it the
// remaining sessions are cut by the shutdown that follows. A cut session's client
// sees a broken connection rather than a typed failure and cannot distinguish
// that from a crash; it does not have to, because the store is consistent either
// way. What it does buy over the engine's own shutdown is the one thing worth
// buying: a statement that completes during the drain is ANSWERED before the
// server stops, where without it a client that had just committed would be told
// nothing about a change that is already on disk.
func drain(srv *server.Server, ln *serverListener) {
	drainUntil(func() bool { return quiescent(ln.live.Load(), len(srv.Transactions())) })
}

// quiescent is the DECISION the drain waits for, separated from the waiting so
// that it can be read, and tested, on its own.
//
// It is a conjunction and each half is load-bearing. A connection that has closed
// has been answered — the engine writes a response before it reads the next
// message, and a client that has gone has nothing outstanding — while a
// transaction the engine still lists is in flight whatever its connection is
// doing. Neither implies the other.
//
// What it is NOT is the signal the drain was first written around, and the
// difference is the whole of FINDING #264 on rmp task #367: "every connection is
// idle between messages" is vacuously satisfied here, because the engine gives
// every connection a dedicated reader goroutine that reads the next message while
// the message loop executes the previous one. A live connection is therefore not
// quiescent even when it is blocked in a read, and that is exactly what this
// function says.
func quiescent(live int64, openTransactions int) bool {
	return live == 0 && openTransactions == 0
}

// drainUntil waits for quiet to hold, bounded by the graph store's wait budget.
//
// The waiting is internal/backoff's, and the budget is internal/graphlock's,
// exactly as they are when an invocation waits for the store lock. Neither the
// loop nor the ladder is written out here: this is a bounded wait on a condition,
// which is the shape that package owns, and a second one of those is defect #294
// with a different subject.
func drainUntil(quiet func() bool) {
	_, _ = backoff.RetryWithin(graphlock.WaitBudget(), func() (struct{}, error) {
		if quiet() {
			return struct{}{}, nil
		}
		return struct{}{}, errStillInFlight
	}, backoff.Always)
}

// errStillInFlight is the drain's "not yet" — the value that keeps the bounded
// wait climbing. It never reaches a caller: the drain's outcome is the shutdown
// that follows it, and an exhausted wait is a cut rather than a failure.
var errStillInFlight = errors.New("graph server: work still in flight")

// removeSocketIfStale is step 6 of the shutdown sequence: ensure the socket file
// is gone.
//
// Closing the listener already unlinked it, so in the ordinary case there is
// nothing here to do and this call is a single failed stat. What it must not do
// is remove a socket that is no longer this server's: the advisory lock was
// released one step earlier, so a new server may already have taken it and bound
// the same path, and an unconditional remove would unlink the incumbent's socket
// and leave a running server nobody can reach. The path is therefore probed
// first, and removed only when nothing answers on it — which is the same
// observation, made through the same resolver, that step 4 of the startup
// sequence makes about a socket a killed server left behind.
func removeSocketIfStale(path string) {
	state, _ := graphclient.Resolve(context.Background(), path)
	if state == graphclient.StateNoSocket || state.Served() {
		return
	}
	removeStaleSocket(path)
}

// serverListener is the listener Groadmap hands the engine's server, and it
// exists for one reason: the engine fuses "stop accepting" with "cut the
// sessions", and the drain needs them apart.
//
// The engine's accept loop exits when Accept returns an error, and its deferred
// exit cancels the accept context — from which every connection's context derives
// — before it waits for those connections. Closing the underlying listener
// therefore stops new connections AND cuts the live ones, in that order, with
// nothing in between for a drain to happen in.
//
// This wrapper puts the drain in between. stopAccepting closes the underlying
// listener, so the socket file is unlinked and no new connection is accepted, but
// Accept then BLOCKS instead of returning the error, which leaves the engine
// inside its accept call and its cancellation unreached. The live sessions run
// on. Accept is released when the listener is closed — by Shutdown, or by the
// engine's own close goroutine — at which point the engine proceeds exactly as it
// always would.
//
// It also counts what the drain has to observe. Every accepted connection is
// wrapped so that the listener knows how many are still live, which is the one
// thing about a session that is observable from outside the engine.
type serverListener struct {
	net.Listener

	// released is closed when Accept may finally return. Blocking on it is what
	// keeps the engine inside its accept call for the length of the drain.
	released chan struct{}
	// stopped is closed by stopAccepting, so Accept can tell an error it caused
	// from an error it did not.
	stopped chan struct{}

	// bound is the socket file this listener must remove when it stops
	// accepting, or nil when the underlying listener removes its own (see
	// [boundSocket]).
	bound *boundSocket

	// conns is every accepted connection that has not yet been closed, mapped to
	// the write-sequence value markWrites last recorded for it. It is bounded by
	// maxConnections, which is the one ceiling that bounds every per-connection
	// cost this server holds. It sits beside the two channels above rather than
	// beside the mutex that guards it because the pointer-bearing fields are kept
	// together, which is what govet's field alignment asks for.
	conns map[*drainConn]uint64

	// releaser returns a statement's memory to the operating system when one
	// of this listener's connections ends a statement (see memrelease.go).
	releaser *memoryReleaser

	// live counts connections accepted and not yet closed. It is what the drain
	// waits on; see drain for why nothing finer is observable from out here.
	live atomic.Int64

	// connsMu guards conns. It is taken once per accept, once per close, and
	// twice for the whole of a shutdown — never on the path a statement takes —
	// so it is a lock on the connection LIFECYCLE and not on the served work.
	connsMu sync.Mutex

	stopOnce    sync.Once
	releaseOnce sync.Once
}

// newServerListener wraps ln.
func newServerListener(ln net.Listener) *serverListener {
	return &serverListener{
		Listener: ln,
		released: make(chan struct{}),
		stopped:  make(chan struct{}),
		conns:    make(map[*drainConn]uint64),
		releaser: newMemoryReleaser(),
	}
}

// Accept returns the next connection, wrapped so the drain can observe it.
//
// Once stopAccepting has run, the underlying Accept fails immediately and this
// blocks until the listener is closed, holding the engine inside its accept loop
// so that its cancellation — which would cut every live session — is not reached
// while the drain is running.
func (l *serverListener) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err != nil {
		select {
		case <-l.stopped:
			<-l.released
		default:
		}
		return nil, err
	}
	l.live.Add(1)
	wrapped := &drainConn{Conn: conn, owner: l, summaries: newSummaryScanner()}
	// The connection's first statement starts no earlier than its acceptance
	// (SPEC/GRAPH.md § Statement-Scoped Memory Release, rule 3).
	accepted := l.releaser.statementStarted()
	wrapped.start.Store(accepted)
	wrapped.lastWrite = accepted
	l.connsMu.Lock()
	// Zero is the mark of a connection markWrites has never seen, and zero is
	// even, so a connection accepted after the mark is never a candidate for the
	// cut. That is the safe default and it is why the mark is not initialised
	// from the counter here.
	l.conns[wrapped] = 0
	l.connsMu.Unlock()
	return wrapped, nil
}

// markWrites records, for every connection now live, which write is outstanding
// on it. It is the first half of [serverListener.cutBlockedWrites]; see there.
func (l *serverListener) markWrites() {
	l.connsMu.Lock()
	defer l.connsMu.Unlock()
	for conn := range l.conns {
		l.conns[conn] = conn.writeSeq.Load()
	}
}

// cutBlockedWrites closes the socket under every session that has had ONE write
// outstanding since markWrites ran, and reports how many it closed.
//
// # What it separates, and why this is the line
//
// The engine's Serve returns only when every connection goroutine has, so
// whatever holds one holds the whole shutdown. Two things can:
//
//   - a session inside an engine call the engine takes no cancellation for — an
//     undo replay after a cut write, measured at 35.6 s with no ceiling
//     established (rmp task #380). The store genuinely cannot close until it
//     returns, so waiting is the only correct answer and stop waits.
//   - a session parked in a socket write because the peer stopped reading. It is
//     not slow, it is stopped, and NOTHING releases it: the engine arms its
//     per-message write deadline from the connection timeout, which Groadmap
//     leaves at the engine's own default (see serverOptions), so that write
//     carries no deadline at all and the peer holds it for as long as it declines
//     to read. Waiting for it buys nothing and may never end.
//
// The engine cannot tell them apart and neither can a deadline. This package can,
// because the socket is its own: a blocked session is inside [drainConn.Write]
// and a session inside an engine call is not.
//
// # The test, stated exactly, because "is writing" is not it
//
// [drainConn.writeSeq] is incremented once on entry to Write and once on return,
// so it is ODD exactly while a write is outstanding and its value identifies THAT
// write. A connection is cut only when the value is odd AND unchanged since the
// mark — the same write, outstanding for the whole of the drain. The drain's
// bound is the graph store's wait budget, which is longer than the longest lawful
// statement, and a write to a peer that is reading completes in microseconds, so
// a healthy connection cannot be caught by this test twice. Measured on rmp task
// #396: against a peer that stopped reading it selected exactly 1 of 10 live
// connections, and against a server inside an undo replay it selected 0 of 4
// while one of them held the shutdown open for another 25 seconds.
//
// # The interval is the drain's, and it is always the whole of it
//
// The mark is taken one instant after step 1 and read when the drain returns, so
// the interval is however long the drain ran. That is not a variable this test
// has to survive: the drain returns early only when no connection is live, and a
// connection leaves this registry before it stops being counted, so an early
// drain leaves nothing here to cut. A cut is therefore reachable ONLY from a
// drain that spent its whole budget — the graph store's wait budget, 7.5 s at the
// values in force — and never from a shorter interval.
//
// # What it does not reach, stated rather than left to be discovered
//
// A write that PARKED AFTER THE MARK is not selected, because its counter moved.
// So a peer that was reading when the signal arrived and stopped during the drain
// still holds the shutdown, and so does one that trickles — reading just enough
// that each individual write completes and the next one parks.
//
// That residual has NO upper bound, and the honest statement of it is that there
// is no worst case to name. The engine arms its per-message write deadline from
// the connection timeout, which Groadmap leaves at the engine's own default (see
// serverOptions), so nothing expires on such a write: the peer is under no
// obligation to read, it holds the write for as long as it declines to, and no
// timer, deadline or quota in this product or in the engine takes it away. A
// signalled server in that state may never exit at all, and `SIGKILL` is then the
// only remedy left. What the cut removes is the case where the peer had already
// stopped before the signal, which is the reachable one, and removing it is the
// difference between a shutdown bounded by the drain and one with no bound.
//
// Closing the residual would need a SECOND interval and a second constant of
// Groadmap's own, and a selector that cut on elapsed time rather than on observed
// parking would also cut a connection that was still making progress — the false
// positive this selector holds at zero. It is recorded rather than chased
// (rmp task #396, the owner's decision; SPEC/GRAPH.md § Server Options).
//
// # Why the underlying socket is closed rather than the wrapper
//
// [drainConn.Close] takes connsMu to unregister, and this runs under it. Closing
// the socket underneath is also the more honest operation: it releases the write
// and leaves the connection counted as live until the engine's own handler has
// finished with it, which it has not.
//
// # Why nothing is reported from here
//
// The count is RETURNED and the record is the caller's, because the fact worth
// publishing is that the SHUTDOWN closed those connections, and this function is
// the mechanism rather than the decision. See stop for the record itself and for
// why the engine's own `bolt: write error` is not a substitute for it.
func (l *serverListener) cutBlockedWrites() int {
	l.connsMu.Lock()
	defer l.connsMu.Unlock()

	cut := 0
	for conn, mark := range l.conns {
		if mark%2 == 1 && conn.writeSeq.Load() == mark {
			_ = conn.Conn.Close() //nolint:errcheck // the socket is going away either way; a close error cannot be acted on
			cut++
		}
	}
	return cut
}

// Close stops accepting and releases a blocked Accept.
//
// It is idempotent and reports no error, which is what the engine requires of it:
// Serve closes this listener from its own close goroutine and Shutdown closes it
// again, and Groadmap has closed it once already by the time either runs.
func (l *serverListener) Close() error {
	l.releaser.stop()
	l.stopAccepting()
	l.releaseOnce.Do(func() { close(l.released) })
	return nil
}

// stopAccepting closes the underlying listener — unlinking the socket file and
// refusing every new connection — without releasing a blocked Accept.
func (l *serverListener) stopAccepting() {
	l.stopOnce.Do(func() {
		close(l.stopped)
		_ = l.Listener.Close() //nolint:errcheck // the socket is going away either way; a close error cannot be acted on
		if l.bound != nil {
			l.bound.remove()
		}
	})
}

// boundSocket is the socket file a staged bind gave its final name, and the
// identity of the inode behind it.
//
// The standard library's Unix listener unlinks, on Close, the path it was bound
// to. A staged bind binds under a staging name and links the socket to its final
// path (see bind), so the listener's own unlink would reach only the staging
// name, which is already gone, and it is switched off. This is what removes the
// final name instead, at the moment the listener would have: when the server
// stops accepting.
//
// The identity is why it is a type and not a path. The file at the path is
// removed only while it is still this server's socket, which the inode settles
// and the name does not: a file some other party has since put at the path is
// left exactly as it is.
type boundSocket struct {
	info os.FileInfo
	path string
}

// remove unlinks the socket's final name if it still names this socket.
func (b *boundSocket) remove() { removeIfSame(b.path, b.info) }

// removeIfSame removes path when it names the file info describes, and leaves it
// alone otherwise. A removal that fails is not reported: the socket is going
// away either way, and step 6 of the shutdown sequence removes a stale socket
// file whoever left it.
func removeIfSame(path string, info os.FileInfo) {
	current, err := os.Lstat(path)
	if err != nil || !os.SameFile(current, info) {
		return
	}
	_ = os.Remove(path) //nolint:errcheck // see the function comment
}

// drainConn is one accepted connection, counted by its listener so the drain
// knows when the last of them has gone and instrumented so the shutdown can tell
// a session the peer has stopped reading from one the engine is still working
// for.
//
// READ is deliberately NOT instrumented, and the asymmetry is measured rather
// than aesthetic. An earlier version counted reads, on the premise that a
// connection inside one is a connection the server has finished answering; the
// engine's per-connection read-ahead makes that premise false, and drain records
// the measurement that established it. A blocked read cannot hold the shutdown
// either way: the engine's teardown closes the socket BEFORE it joins its reader
// goroutine, so the read is released by the connection's own exit path.
type drainConn struct {
	net.Conn
	owner *serverListener

	// summaries finds, in the bytes this connection writes, the summaries
	// that end a statement, so the statement's memory is returned to the
	// operating system as the statement ends (see memrelease.go). Like
	// writeSeq it is touched only by the connection's single writer.
	summaries *summaryScanner

	// start is the release epoch taken at an instant no later than the start
	// of any statement this connection has open or will open next; the
	// statements that end hand it to the releaser, which releases them
	// unconditionally when a release has been made since (SPEC/GRAPH.md
	// § Statement-Scoped Memory Release, rule 3). It is written by the
	// connection's single writer and read by Close, which may run on another
	// goroutine.
	start atomic.Uint64

	// lastWrite is the release epoch taken as the previous Write returned, or
	// at acceptance. Every byte of the current Write was produced after that
	// instant, by the same goroutine. Touched only by the single writer.
	lastWrite uint64

	// writeSeq is an even/odd sequence counter over this connection's writes: it
	// is incremented on entry to Write and again on return, so an ODD value means
	// a write is outstanding and the value itself identifies WHICH write. One
	// word, two atomic adds per write, no allocation and no lock — the write path
	// is where a served result is streamed and it carries no more than that.
	//
	// It is single-writer by construction: the engine writes every response from
	// the connection's own message loop, and its reader goroutine only reads.
	writeSeq atomic.Uint64

	closeOnce sync.Once
}

// Write records that a write is outstanding for as long as it is.
//
// See [serverListener.cutBlockedWrites] for what reads the counter and why the
// increment cannot be folded into a boolean: the shutdown has to tell one write
// from the next, not merely writing from not writing.
//
// Once the write has returned — so the client already holds what was written,
// and the write is no longer outstanding for the shutdown's selector — a write
// that completed a statement's summary returns that statement's memory to the
// operating system (SPEC/GRAPH.md § Statement-Scoped Memory Release).
//
// # Where the next statement's start is taken
//
// The engine buffers its responses and flushes them only when it is about to
// wait for the client or its buffer is full, so one write can carry a
// statement's summary followed by the first messages of the next statement,
// which then began before this write. The start therefore moves only to an
// instant the scanner proves earlier than any statement still open:
//
//   - the write ends with no statement open and no message begun: the next
//     statement starts after this write returns, so the start is taken now,
//     after this write's own release;
//   - a statement ended with none other open, but more bytes followed it: the
//     statement those bytes belong to began after that summary was produced,
//     which was after the previous write returned, so the start is the epoch
//     taken then;
//   - otherwise a statement that was open is still open, and the start stays.
func (c *drainConn) Write(b []byte) (int, error) {
	c.writeSeq.Add(1)
	n, err := c.Conn.Write(b)
	c.writeSeq.Add(1)
	// The whole buffer is scanned, written or not: a statement whose summary
	// could not be delivered — its client has gone — has ended all the same.
	releaser := c.owner.releaser
	if c.summaries.feed(b) > 0 {
		releaser.statementEnded(c.start.Load())
	}
	now := releaser.statementStarted()
	switch {
	case c.summaries.idle():
		c.start.Store(now)
	case c.summaries.quiesced:
		c.start.Store(c.lastWrite)
	}
	c.lastWrite = now
	return n, err
}

// Close drops this connection from its listener's count and registry, once
// however many times it is called.
func (c *drainConn) Close() error {
	err := c.Conn.Close()
	c.closeOnce.Do(func() {
		// A connection that closes ends whatever statement it was serving,
		// whether or not a summary was written for it, and is owed what that
		// statement would have been owed at its outcome.
		defer c.owner.releaser.statementEnded(c.start.Load())
		// The registry is left BEFORE the count is decremented, so that a drain
		// which observes live == 0 can never then find this connection still
		// registered. See [serverListener.cutBlockedWrites] for what that
		// ordering buys: a cut is reachable only from a drain that exhausted its
		// budget, never from one that finished early.
		c.owner.connsMu.Lock()
		delete(c.owner.conns, c)
		c.owner.connsMu.Unlock()
		c.owner.live.Add(-1)
	})
	return err
}
