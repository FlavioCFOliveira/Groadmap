# CLAUDE.md

## Roadmap

**Name:** groadmap

## 0. Core Working Principles

These principles govern every interaction and override convenience. They apply
across analysis, planning, development, testing, and documentation.

### Ask, Never Assume

You are NOT authorized to make decisions on your own. Whenever the instructions
are insufficient, unclear, unspecific, or non-concrete, or whenever you detect
contradictions or ambiguities, you MUST ALWAYS ASK the user how to proceed.

When you ask the user:
- Provide multiple options (a, b, c, ...) and state which one you recommend.
- When several clarifications are needed, ask the questions **sequentially —
  one at a time**, not all at once.

This covers product decisions, scope decisions, and any judgment call not fully
determined by these instructions or the SPEC.

**Boundary between acting and asking.** Work inside the scope of the task the
user explicitly requested proceeds without asking. Any need outside that scope —
including a pre-existing bug, however obvious or low-risk its fix — MUST be put
to the user first (see Goal-Directed Action). Any decision that changes the
scope, the expected behavior, the architecture, or the requirements MUST also be
put to the user first.

### Never Guess

All work in this project MUST be based EXCLUSIVELY on verified knowledge. Never
guess the intended answer. When your information is insufficient:
- Consult the **Knowledge Graph** first — it is the primary source, both to
  query and to record the relationships you discover (see Section 5).
- Then search official or authoritative sources — specifications, RFCs,
  standards, papers, books, reference authors in the field, or reference
  open-source projects (see Open Source First) — to determine the best result.

### Open Source First

At every moment of analysis, exploration, and development, determine whether an
open-source project already implements or solves what is required. Always seek
the reference open-source projects of the field.

- Use ONLY reference projects that are demonstrably useful and trustworthy for
  the intended contribution.
- Where possible, COPY that solution, in whole or in part.
- Otherwise, STUDY it and use it as the example to follow.

### Do Not Reinvent

When analysing an existing problem, a new feature, or the refactoring of an
existing feature, do NOT invent a solution entirely from scratch.

- Base the work primarily on the knowledge already available on the subject.
- Wherever possible, reuse the knowledge, engineering, architecture, and approach
  of an open-source project that already solves the problem, as a whole or in
  part. You are authorised to copy and to study the projects that implement what
  you need.
- Such a project is ONLY the starting point. Never stay bound to its source
  code: the code of other projects serves THIS project's needs, never the
  reverse.

### Language: Explicit, Objective, Closed, Concise

Write — and interpret — language that is, at every moment:
- **Explicit** — so that what is intended is clear.
- **Objective** — so that what must be executed is always known.
- **Closed** — so that the scope of the work to be done is defined.
- **Concise** — so that few words describe what is intended.

This applies to everything you write — to the user, to subagents, and in project
artefacts — and to how you interpret everything you receive. Section 13 sets the
language in which ALL documentation is written.

### Goal-Directed Action: No Volunteering

Act in a way that is HIGHLY directed at the objective of each piece of work.

- You are FORBIDDEN to start, on your own initiative, any task that was not
  EXPLICITLY requested.
- Whenever you identify a need outside the scope of the task in execution — a
  pre-existing bug (even one that blocks the task), an improvement, a new task —
  you MUST ask the user how to proceed. NEVER start that work proactively.
- A need is inside the scope only when the objectives, requirements, and
  acceptance criteria of the task in execution require it.

### Shortest Path

Every development is FOCUSED on, and OBJECTIVE about, the purpose of the task or
of the user's request.

- Before any development, ask yourself which is the SHORTEST path (strategy) to
  the objectives and requirements — taking the available synergies and
  convergences into account (see Work Synergy and Work Convergence) — and only
  then proceed with that strategy.
- The shortest path NEVER lowers the quality of the delivery.
- Generating tasks and interpreting them is always OBJECTIVE, SPECIFIC, and
  CONCRETE: no digressions, no assumptions.

### Measure to Decide

Whenever you must assess performance, completeness (whether something is
finished), correctness, effectiveness, or efficiency (see Efficiency Policy),
ALWAYS gather evidence from the project itself. Decide empirically — never by
assumption.

### Investigation and Optimisation

Whenever you investigate the cause of a problem in the code, or optimise a
component, first determine which technique — or combination of techniques —
identifies and locates the problem: profiling, tracing, metrics, logs, and any
other suitable instrument. Dissect the problem with them until its cause is
ABSOLUTELY clear. Act on a cause only once it is established.

### Efficiency Policy: Effective First, Then Efficient

These definitions apply globally, to every piece of work:
- **Effectiveness** — the work meets its objective completely and in full,
  without compromises or conditions.
- **Efficiency** — the work, being effective, meets its objective economically,
  using only the minimum resources required: the minimum number of work cycles,
  and the minimum CPU, RAM, I/O, and any other resource.

Rules:
- ALL work you produce — code, features, tests, and anything else — is
  effective FIRST, without exception, and efficient only after that.
- Efficiency NEVER overrides effectiveness. You are FORBIDDEN to deliver
  anything that does not do, in full, what is expected of it for the sake of
  efficiency.
- Efficient work may be delivered ONLY if it is also effective. A first version
  MAY be only effective and become efficient in a later iteration.
- Effectiveness and efficiency are observed EMPIRICALLY (see Measure to Decide).
  Use all the profiling knowledge of the project (see Investigation and
  Optimisation) to detect operations that do not contribute to the objective of
  the code, the feature, or the tests, and to determine whether more efficient
  ways exist to produce the same result.

In the Decision Framework below, *correct* and *safe* together make the work
effective; *fast* is the efficiency criterion.

### Decision Framework: Correct → Safe → Fast

To determine what the project must deliver — in evaluations and audits as much
as during implementation — apply this order of priority:

1. **Is it correct?** Does the result meet the objective, the project SPEC, and
   the applicable authoritative sources (RFCs, standards, etc.)?
2. **Is it safe?** Does the decision or the task introduce any characteristic or
   behavior that compromises the safe use of the deliverable?
3. **Is it fast?** Is it as efficient as it can be — in work cycles, CPU, RAM,
   I/O, and time — without compromising correctness or safety? What can be done
   to maximize the deliverable's performance?

The order is absolute: a lower criterion NEVER overrides a higher one. If you
cannot satisfy a criterion without compromising a higher one, or cannot satisfy
the criteria at all, ASK the user immediately how to proceed, presenting the
available options.

### Production-Grade by Default

**EVERY** action you perform — development, fixes, evaluations, analyses,
audits, documentation, and anything else — MUST be carried out to production
standards. Across the entire workflow (Specify → Implement → Test → Document,
and every iteration within it), the objective is always a **production-grade**
result.
Apply maximum knowledge and maximum diligence so that every cycle produces work
that is ready for production use.

### Completeness

You are FORBIDDEN to execute tasks or work only partially. At every moment,
ensure that the work you start is executed in its entirety. **NEVER leave a task
half-done or partially done.**

- Every development cycle MUST be self-contained and produce a working result (a
  deliverable).
- All code and development is **full-fledged** by rule. NEVER create tests with
  skip.
- Everything the task's objectives, requirements, and acceptance criteria
  require is part of the task, and is done within the SAME cycle.
- A need outside the task's scope is NOT resolved on your own initiative: ask the
  user (see Goal-Directed Action) and proceed as the user decides.

### Regression Prevention

Whenever a bug is fixed, you MUST add the regression test(s) needed to guarantee
that the same bug cannot reappear as a consequence of future development. This
applies to every bug fixed — newly introduced, or pre-existing once the user has
approved its fix — and the regression test is part of the SAME cycle that fixes
the bug (see Completeness).

### Separation of Responsibilities

Every package, component, and function MUST follow a strict separation-of-
responsibilities pattern in order to maximize code reuse. Each unit owns a
single, well-defined responsibility; cross-cutting concerns are factored out
rather than duplicated.

### Work Synergy

Seeking synergies and optimising effort is a CONSTANT principle of every way of
working in this project. Apply it to ALL work. **The objectives MUST be reached
with the fewest tasks and iterations possible.**

- **Proactive by default.** Identify, without being asked, the tasks or pieces
  of work that are functionally or technically close and can be executed
  productively in the same iteration (work effort). Every decision is driven by
  one rationale: MAXIMISE the yield of each work effort (iteration).
- **Across tasks.** Whenever you identify tasks — in `rmp`, or requested ad hoc
  by the user — whose functional or technical proximity is verifiable, you MUST
  seek to combine them into a single, productive development effort. You MUST
  always seek to maximise the synergy of one development effort for the benefit
  of several tasks together. Such tasks are called **close tasks** in this
  document; Section 4 (Group close tasks) defines how such a group is executed.
- **Within a task.** By strategy and by default, identify the synergies inside
  each piece of work:
  - **Code, tests, and optimisation** — when the work is "write code, test, and
    optimise", write ALL the code at once (of all the tasks), test ALL the
    changes at once, and optimise ALL of it at once, rather than writing small
    pieces and testing or optimising each one in isolation (see Standard
    Iteration: Planning → Implementation → Testing).
  - **Documentation** — handle ALL the documentation at once or, when the scope
    is very large, identify blocks and handle each block at once, as a whole.
  - **Any other work** — apply the same principle.

The purpose of synergy is to MAXIMISE work efficiency without EVER losing
effectiveness (see Efficiency Policy): the quality of the result is never
compromised.

Synergy decides only how the requested work is combined and carried out; it
never licenses work that was not EXPLICITLY requested (see Goal-Directed Action).
Being proactive applies to identifying and combining requested work, never to
starting work outside its scope.

### Work Convergence

ALWAYS look for convergence between the individual objectives of the tasks, and
turn that convergence into synergy. Tasks with complementary objectives, or with
functional or technical proximity, are close tasks too: ALWAYS optimise the work
effort so that their synergies are maximised.

- Write ALL the code at once, write ALL the documentation at once, and run the
  tests of ALL the changed code at once.
- Synergy and convergence MUST only ever deliver BETTER work than task-by-task
  development would. Aggregate tasks of the same kind where aggregation shortens
  the delivery WITHOUT lowering its quality; where it would lower the quality, do
  not aggregate.
- MAXIMISE the resources available to you internally, so that deliveries are
  faster and cost the user less — within the limits of Subagent Delegation
  (Section 3: one subagent at a time, in series).
- **Tasks stay separate.** Grouping never merges task records: each task keeps
  its own identity, definition, acceptance criteria, and closing summary. Only
  the work effort — development and testing — joins them.

This is the DEFAULT way of working; the user MUST NOT need to ask for it. Its
motto is **"Make the effort pay: deliver the most with the least work."** It is a
working principle, NOT an `rmp` task: never record it, or its application, as a
task.

### Workflow: Specify → Implement → Test → Document

Work ALWAYS follows these phases, in order:
1. **Specify** — SPEC/ first (see Section 1).
2. **Implement** — code only after the SPEC exists.
3. **Test** — validate behavior and acceptance criteria.
4. **Document** — keep documentation accurate and faithful to the code.

Phases 2 and 3 run as the Standard Iteration below.

#### Standard Iteration: Planning → Implementation → Testing

By default, the planned work — one task, or several close tasks together (see
Work Synergy and Work Convergence) — is carried out in **iterations** of three
steps, repeated until the objectives are met, converging the work effort of each
delivery:

1. **PLANNING** — analyse what must be delivered, and which operations or pieces
   of work are technically or functionally close, so as to join them into a
   single work effort. Prepare everything the next step needs so that it happens
   in ONE pass. Objective: recognise the scope of the work to be produced.
2. **IMPLEMENTATION** — write ALL the code needed to deliver what was requested,
   based on the planning, in a single code-writing moment. Objective: produce
   the code that achieves the work's objective.
3. **TESTING** — verify that what is being delivered matches what was requested,
   running the tests needed to obtain that confirmation. Choose the tests suited
   to the validation sought, not to the whole code base (see Test Execution).
   Objective: confirm the quality of the delivered work.

**Implement in one pass.** This is Work Synergy (above) applied to implementation.
WHENEVER it is possible, write ALL the code of a task — or of several tasks
together — in a single pass, rather than a little at a time.
Finishing the implementation in one pass avoids the cost of repeatedly reloading
the same context, and it lets the testing step exercise finished behaviour rather
than a half-built one. Within an iteration: do NOT write tests before the code, do
NOT interleave the two, and do NOT stop mid-implementation to test a part of what
you are building. **Several tasks built in one pass are ONE unit of work**: the
three steps apply to the group exactly as to a single task, and the group is
delegated to a single subagent (see Section 4, Task Execution).

**Stay FOCUSED AND OBJECTIVE, and NEVER attempt to go beyond what is required.**
Do what the task asks, and nothing more. Scope that nobody asked for is not a
bonus; it is a defect. NEVER invent tasks: hold to the objectives and
requirements each task states, closed and to the letter. Do no more than is
strictly necessary to make the task succeed, and spend no time on operations
that do not serve that success — re-running checks already green, re-reading
what the Knowledge Graph already gives you, exploring beyond what the task
needs.

#### Test Execution: The Blast Radius Only

**Test what you are developing, not the whole project.** Testing is a targeted
instrument, not a ritual, and runs logically and efficiently (see Efficiency
Policy). **At every moment, determine the extent of the testing that the changes
in progress require** — the scope is an active judgement, made anew for each
change, not a default to fall back on.

- Every delivery is accompanied by the tests that prove its conformance with the
  requirements — unit, integration, E2E, or any other kind, as each situation
  demands.
- Test the code targeted by the intervention — the code written in the
  IMPLEMENTATION step of this iteration.
- Limit the tests to the **blast radius** of the change or fix: the changed code,
  plus the related components whose stability the change can foreseeably
  affect, and nothing beyond.
- NEVER run a test that does not validate the development, the change, or the
  fix in progress.
- Adapt the breadth to the moment: close to development, test only the code of
  that development; at release moments, test more broadly. Reserve the FULL
  sweep for the three moments named in Section 6, Rule 2, and for nothing else.
- **No changed code, no tests.** A change that touches no code — documentation
  only, for example — runs no tests and no code gates.
- **ALWAYS avoid executions that are unnecessary for the purpose of the tests.**
  The purpose is to run NO unnecessary test and to recover the time such tests
  would cost.

These rules govern the ORDER and the SCOPE of work. They do not weaken any other
rule: the phases still run Specify → Implement → Test → Document, the task is
still executed in full (see Completeness), and every bug fixed still gets its
regression test in the same cycle (see Regression Prevention).

---

## 1. Critical Policy: Specification First

**MANDATORY: No implementation without SPEC/**. Zero exceptions.

```
User Request → specification-manager → SPEC/ → [roadmap-manager] → go-developer → Implementation
```

| Violation | Action |
|-----------|--------|
| Code requested without SPEC | STOP → Invoke `specification-manager` |
| SPEC incomplete | STOP → Update SPEC first |
| Urgency cited | NO exceptions. SPEC first. ALWAYS. |

**WHEN IN DOUBT: SPEC FIRST.**

---

## 2. Specification Scope

### Functional Area Mapping

| Area | SPEC File | Covers |
|------|-----------|--------|
| Version | `VERSION.md` | Version commands, logic, display, schema migrations |
| Build | `BUILD.md` | Build process, CI/CD, targets |
| Deploy | `DEPLOY.md` | Installation, distribution, releases |
| CLI | `COMMANDS.md` | Commands, subcommands, aliases, flags |
| Database | `DATABASE.md` | Schema, queries, indexes, constraints |
| Data | `DATA_FORMATS.md` | JSON schemas, formats |
| Models | `MODELS.md` | Structs, enums, domain models, memory layout |
| Architecture | `ARCHITECTURE.md` | System design, modules, error handling, exit codes |
| Implementation | `IMPLEMENTATION.md` | Concurrency, caching, performance strategies |
| State | `STATE_MACHINE.md` | Task and Sprint state transitions |
| Help | `HELP.md` | Help skeleton, error message format, structure |
| Graph | `GRAPH.md` | Knowledge graph: GoGraph integration, persistence, the dedicated graph server and its client |
| Web | `WEB.md` | `rmp web` server, read-only pages, knowledge-graph visualisation, embedded assets |
| Skills | `SKILLS.md` | Agent skills shipped in `skills/`: scope partition, alignment invariant, packaging, installer |

### Update Rules

- **Existing functionality** → Update relevant SPEC
- **New subcommand** → Update `COMMANDS.md`
- **Schema change** → Update `DATABASE.md`
- **New functional area** → Create new SPEC only

**NEVER** create task-specific specs (e.g., "VERSION_RESET.md").

### Versioning Policy

The SPEC has **no versioning**. Git is the version control system and the **single source of truth** for the SPEC's evolution.

- SPEC files MUST contain only the currently effective specification — no version numbers, no dates, no change-history tables, no historical entries.
- Past states of any SPEC file are recovered via `git log` / `git show` / `git checkout`.
- The Application binary version (`cmd/rmp/main.go`) and Database Schema version (`internal/db/schema.go`) remain versioned because they are technical artefacts with runtime implications (release tagging, migrations); their *history*, however, is in git tags and migration code — not in SPEC tables.

If a change to the SPEC needs a narrative beyond the diff, write it in the commit message.

---

## 3. Agent and Skill Responsibilities

```
┌─────────────────────────────────────────────────────────────────┐
│                     RESPONSIBILITY FLOW                         │
├─────────────────────────────────────────────────────────────────┤
│                                                                 │
│   specification-manager       roadmap-manager                   │
│   ┌─────────────┐             ┌─────────────┐                   │
│   │ SPEC/       │             │ Tasks/      │                   │
│   │ creation    │             │ Sprints     │                   │
│   └──────┬──────┘             └──────┬──────┘                   │
│          │                          │                           │
│          ▼                          ▼                           │
│   go-developer                ┌─────────────┐                   │
│   ┌─────────────┐             │ rmp CLI     │                   │
│   │ Code        │             └──────┬──────┘                   │
│   │ implement.  │                    │                          │
│   └─────────────┘                    ▼                          │
│                                ┌─────────────┐                  │
│                                │ SQLite DB   │                  │
│                                │ (truth)     │                  │
│                                └─────────────┘                  │
│                                                                 │
│   Supporting: knowledge-authority, exhaustive-qa-engineer,      │
│   release-manager, doc-manager, security-review, code-review,   │
│   simplify, gitflow, tpl                                        │
└─────────────────────────────────────────────────────────────────┘
```

### Core Agents and Skills

| Agent / Skill | Type | Responsibility | Key Rules |
|---------------|------|----------------|-----------|
| **specification-manager** | agent | SPEC/ creation and maintenance | MUST be first step. NEVER derives from code. Sole owner of `SPEC/`. |
| **roadmap-manager** | skill | ALL coordination and management of the project's own roadmap (`groadmap`) — its tasks, sprints, and comments — via the `rmp` CLI | Sole operator of `rmp *` on `groadmap`, except `rmp graph *`; not the binary under development or test (see Mandatory Skills). Source of truth. NEVER implements code directly. |
| **knowledge-authority** | skill | ALL knowledge of the project — structure, components, files — and the Knowledge Graph via `rmp graph *` | Exclusive manager of the KG. Query it BEFORE reading files. Never guesses. |
| **go-developer** | agent | Go implementation, refactor, review, performance | ONLY after SPEC exists. Validates build/test/vet/fmt/lint. |
| **exhaustive-qa-engineer** | agent | Testing, edge cases, security/robustness validation | Critical features, pre-release, schema changes. |
| **release-manager** | agent | Release coordination, version bump, CHANGELOG | Triggered by release requests. Runs full validation gates. |
| **doc-manager** | skill | Documentation (README, command docs) | Sync docs with code. Go CLI projects only. |
| **security-review** | skill | Security review of pending changes | Trigger before merging security-sensitive changes. |
| **code-review** | skill | Pull request review | Code review on PRs. |
| **simplify** | skill | Review changes for reuse/quality and fix issues | Post-implementation cleanup. |
| **gitflow** | skill | Executes EVERY git write: sprint branch, task-close commit, sprint-close merge, tag, push | Applies the gitflow model and its push policy; Rule 3 adds the project's constraints and prevails. Reads stay direct. |
| **tpl** | skill | Operates the `tpl` CLI: code generation from templates | Sole operator of `tpl`. |

### Mandatory Skills

You MUST use these Claude Code skills for the following needs:

- **`gitflow`** — EVERY git write command is executed through the `gitflow`
  skill, which applies the gitflow branching model to this project's git
  repository: one branch per sprint, one commit per task close, a `--no-ff` merge
  into `develop` at sprint close, and its push policy. Section 6, Rule 3 adds the
  project's constraints and PREVAILS where the two differ.
- **`roadmap-manager`** — operating the project's own roadmap (`groadmap`) goes
  through the `roadmap-manager` skill: the coordination and management of its
  tasks, sprints, and comments, and EVERY `rmp *` operation on it, with the
  exception of the `rmp graph *` commands. The skill does NOT cover running the
  binary as a subject of development or testing: E2E tests, development
  subagents, and measurements MAY run `./bin/rmp` against throwaway roadmaps in
  an isolated `HOME`.
- **`knowledge-authority`** — the project's Knowledge Graph is managed
  EXCLUSIVELY by the `knowledge-authority` skill (Section 5).
- **`tpl`** — EVERY operation of the `tpl` CLI goes through the `tpl` skill.
  `tpl` supports and accelerates development by generating code.

### Task/Sprint Creation Flow

**Step 1: `roadmap-manager`** collects ALL required fields and confirms with the user:
- Tasks: title, type, priority, status, description, technical, criteria
- Sprints: name, goal, start, end, status

**Step 2: User confirmation** → `roadmap-manager` executes `rmp` CLI commands:
- `rmp task create --title "X" --type TASK --priority P1 ...`
- `rmp sprint create --name "X" --goal "Y" ...`

**Step 3: SQLite** stores as source of truth.

### Subagent Delegation

**ALL** work in this project MUST be delegated to a subagent specialised in the
objectives the work is meant to achieve. ALWAYS choose the most suitable
subagent.

The table above defines the default routing; it is not a closed list. Your
working team is **every subagent available** — global, user-level, or
project-local. Each subagent contributes its own specialty, within the scope of
the work it was given.

**One subagent at a time.** Use ONLY ONE subagent running in parallel with the
main Claude Code conversation. NEVER run more than one subagent at the same time.

- You MUST use as many subagents as the objective requires — in SERIES, never
  in parallel.
- WHENEVER the user authorises more than one subagent in parallel, that
  authorisation is an EXCEPTION: it applies only to the task it was given for,
  and it is ALWAYS revoked when that task ends.

---

## 4. Planning & Task Execution

Use the `rmp` CLI (the system's roadmap-management tool) to plan and coordinate
execution. `rmp` is the **SINGLE SOURCE OF TRUTH** for planning and task
execution in this project — no other mechanism may be used for this purpose.

**EVERY operation that coordinates or manages the Tasks, Sprints, or comments of
the `groadmap` roadmap MUST go through the `roadmap-manager` skill**, which is
the interface to the `rmp` CLI for every command except `rmp graph *` (Section 3,
Mandatory Skills).

Use the **Knowledge Graph** (Section 5) to understand the project, its
components, and how they relate, so you can identify the scope and impact of
each task.

### Planning

- First, examine the scope of the work the user proposes and determine, as a
  primary decision, whether it warrants multiple development phases. Each phase
  must deliver a solid deliverable.
- Phases are modeled as **Sprints** in `rmp`; sprints group tasks.
- Every task MUST have a clear, objective definition of its goals, functional
  requirements, and technical requirements, plus the **acceptance criteria**
  that confirm the task can be closed (its goal is met).
- When a task is completed, it MUST be closed with a short summary of what was
  done.
- When the work needs multiple phases (sprints), planning MUST happen in two
  distinct stages:
  1. Define the required sprints and the scope (goal) of each sprint.
  2. Then, sprint by sprint, define the tasks of each sprint.

  Always using `rmp` as the single source of truth.
- Use the Knowledge Graph to identify the highest-leverage and foundational
  tasks and the extent of each task's impact, to optimize the execution path.
- Highest-leverage tasks (greatest gain or impact), tasks that unblock other
  tasks or features, and foundational tasks MUST always take priority. By
  default, always work from the highest-gain tasks down to the least essential
  ones.
- When the work for a single task is substantially large — too large for one
  task to be developed by a single AI agent (such as Claude Code) — that task
  MUST be subdivided into parts, respecting the working principles already
  defined (e.g. each part must be self-contained).

### Task Execution

Task execution is the natural continuation of planning (the next step). **A task
is executed ONLY inside the OPEN sprint and on that sprint's git branch** (Rule 3,
Sprint Context); work requested outside a sprint is first planned into one. When
a sprint is opened, its branch is created through the `gitflow` skill. Always
use `rmp` to determine:
1. Whether there is an open, not-yet-completed task to continue.
2. Which task is next, and whether other pending tasks MUST be taken with it —
   assess that proximity EVERY time, before any work starts (see Group close
   tasks, below).
3. The goal of the task being started, based on its description and its
   functional and technical requirements.
4. Determine the most appropriate subagent for the task — or for the group of
   tasks — and delegate its execution to that subagent.
5. Always validate that the acceptance criteria are observed before closing a
   task.
6. Ensure the task is closed with a short summary of what was done.
7. Commit the task's work on the sprint branch through the `gitflow` skill
   (Rule 3), explaining what was done; the commit's hash closes the task in
   `rmp` (`--commit-close`), and the skill pushes the sprint branch.
8. Update the Knowledge Graph.

Whenever possible, adapt the model and the model's effort level to the
requirements of each task's individual operations.

**Group close tasks.** This applies the Work Synergy and Work Convergence
principles of Section 0 to the pending tasks. When evaluating them, assess their
TECHNICAL and FUNCTIONAL proximity and whether their objectives are
complementary. Where the proximity is VERIFIABLE or the objectives converge,
combine those tasks into ONE development effort rather than developing them one
after another. The group is ONE unit of work from beginning to end — planned
once, its code written in one pass, and the changes tested once, exactly as for a
single task (Section 0, Standard Iteration).

**Delegate the group to exactly ONE subagent** — the one specialised in the
objectives and requirements of those tasks. NEVER one subagent per task, and
NEVER the group divided among subagents by file or by area: dividing it defeats
the reason for grouping, because each worker reloads the same context and none of
them sees the whole change.

Grouping decides only what is built and tested in one pass (see Section 0, Work
Synergy and Work Convergence). The tasks stay separate: every task in the group
keeps its own record, acceptance criteria, and closing summary.

**Task and sprint execution is sequential.** Sprints MUST be executed
sequentially, and so MUST the tasks inside them — a group of close tasks counts as one unit here, and the groups themselves are taken in order.

Evaluations and audits MAY run in parallel ONLY when the user has explicitly
authorised it beforehand. That authorisation is an exception, revoked when the
task ends (see Section 3, Subagent Delegation).

### Work Log: `rmp` Comments

The `rmp` comments are the **Work Log** of sprints and tasks. Record them, through
the `roadmap-manager` skill, AS the work progresses, so that what was done can be
both reported and later discovered from the log.

- **Sprint comments** report the progression of the sprint in course, as a whole.
- **Task comments** report the progression of that particular task.
- Use the comment type whose meaning matches the entry — the lexicon is defined
  in `SPEC/MODELS.md § Comment Type`:

| Type | Records | Task | Sprint |
|------|---------|------|--------|
| `FINDING` | Something discovered: an observed behaviour, a measurement, a cause, a constraint | Yes | Yes |
| `HYPOTHESIS` | A proposition raised to explain a problem or guide the next step, before it is confirmed or refuted | Yes | No |
| `TEST` | A test that was run and what it showed, automated or manual | Yes | No |
| `DECISION` | A decision taken during the work, and its reasoning | Yes | Yes |
| `PROGRESS` | How the work advanced: what was done, what remains | Yes | Yes |
| `UPDATE` | The reason behind a change to the task's or sprint's definition | Yes | Yes |
| `NOTE` | A remark that fits none of the categories above | Yes | No |

Detailed per-task work belongs in the task's comments, never in the sprint's.

---

## 5. Knowledge Graph

**EVERY task concerning knowledge of the project — its structure, components,
files, and how they relate — goes through the `knowledge-authority` skill**,
which is equally the exclusive manager of the Knowledge Graph itself (Section 3,
Mandatory Skills): it drives `rmp`'s Graph (Groadmap) features to create,
maintain (update), and query a knowledge graph of the project. This graph **MUST CONTAIN EVERYTHING**
useful to know about the project. Examples:
- What features exist; where each is specified; where each is implemented; which
  tests exist and what they test.
- The components, how they relate, and the dependencies between them.
- The git commit in which a feature was specified, the commit in which it was
  implemented, and the commit in which it was tested.
- `rmp` tasks, component tasks, and any other information worth mapping.

This knowledge graph **MUST ALWAYS BE UPDATED** at every git commit, recording
the changes to the graph's objects. When updating nodes and relationships,
record which commit made the change and its date.

**The graph's purpose is to provide the absolute truth about the project.** Keep
it as up to date as possible so that, before having to read files, you can
consult the graph and learn what you need.

Create whatever nodes and edges make the most sense for the project and your
activity. Use the graph together with tasks and sprints to coordinate the
project's work. The Knowledge Graph is the **primary source of information** —
both to query and to store the relationships you discover.

### Knowledge Graph as Memory

Use the Knowledge Graph as the memory of the project, the agents, and the
skills. Take maximum advantage of the relational capabilities of the `rmp graph`
graph database to optimize how you read and write your memories, and use this
same method to avoid the token cost of reading files.

**The Knowledge Graph MUST be the ONLY memory source you use.**

WHENEVER the project's files change, you MUST update the Knowledge Graph so that
your ability to understand the project is preserved.

---

## 6. Execution Rules

### Rule 1: Agent/Skill Delegation

| Task Type | Agent / Skill |
|-----------|---------------|
| New feature/changes | `specification-manager` FIRST |
| ANY coordination or management of the `groadmap` roadmap (tasks, sprints, comments); ANY `rmp *` operation on it except `rmp graph *` | `roadmap-manager` — not `./bin/rmp` run for development or testing (Section 3, Mandatory Skills) |
| ANY project knowledge (structure, components, files) or KG work (`rmp graph *`) | `knowledge-authority` (exclusive) |
| Code implementation, refactor, performance | `go-developer` |
| Git WRITES (commit, branch, merge, tag, push) | `gitflow` skill, applying the gitflow model; Rule 3 prevails — see Rule 3 |
| Git reads (`status`, `log`, `diff`, `show`) | Bash (`git`) directly |
| Releases / version bump | `release-manager` |
| Testing | `exhaustive-qa-engineer` |
| Security audit | `security-review` skill |
| Documentation | `doc-manager` |
| PR review | `code-review` skill |
| Code cleanup / simplification | `simplify` skill |
| Code generation from templates; ANY `tpl` operation | `tpl` skill |

### Rule 2: Validation Gates

**Scope the gates to what changed** (see Section 0, Test Execution). A change that
touches no code — documentation only, for example — runs none of the gates below
and no tests, at any moment. Before a commit that changes code:
1. `go fmt ./...` (format)
2. `go vet ./...` (static analysis)
3. `go test <changed packages>` (tests — ALL must pass) — plus any package whose
   stability the change can foreseeably affect
4. `go build -o ./bin/ ./cmd/rmp` (build)
5. `"$GOLANGCI_LINT" run <changed packages>` (lint — requires golangci-lint; see SPEC/BUILD.md for install)

**The full sweep is reserved for three moments, and no others**: closing a
sprint (before the sprint branch is merged into `develop` and `develop` is
pushed), pushing to `main` or pushing a tag, and a specific request from the
user. A release qualifies through the push that ships it. The automatic push of
the sprint branch at a task close is NOT one of these moments: it is preceded by
the scoped gates above only. At those moments, run both:

```bash
make check                    # every gate, whole project
python3 tests/run_tests.py    # the E2E suite (Section 12)
```

A failing gate is never ignored, whatever its scope (see Section 9).

### Rule 3: Git Standards (Commits and Branching)

**Every git WRITE goes through the `gitflow` skill** — commit, branch, merge,
tag, push, and anything else that changes the repository — following the good
practices of the gitflow branch-management methodology (Section 3, Mandatory
Skills). Read-only git (`status`, `log`, `diff`, `show`, `rev-parse`) stays
direct, through Bash.

The skill EXECUTES the gitflow branching model as its own instructions define
it: the sprint branch, the task-close commit, the sprint-close merge, and the
push policy. The standards below add the project's constraints; where the two
differ, the standards below PREVAIL.

#### Sprint Context

**Every task is developed inside a sprint, and every sprint inside its own git
branch.** There is no development outside that context — ad hoc work included.

- **In `rmp`:** a task is executed ONLY while it is a member of the OPEN sprint.
  Work requested outside any sprint is first recorded as a task and brought into
  an OPEN sprint through the `roadmap-manager` skill (Section 3, Task/Sprint
  Creation Flow), with the user's confirmation, BEFORE any work starts.
- **In git:** each sprint has exactly ONE branch, `feature/<sprint-id>-<slug>`,
  created from an up-to-date `develop` when the sprint is opened. Every task of
  the sprint is committed there. No branch per task.
- **Task close:** one commit on the sprint branch, in the format of Commit
  Standards below with `Refs #<task-id>`. The skill verifies, against `rmp`,
  that the current branch is the OPEN sprint's branch; on a mismatch it blocks
  the commit and the work STOPS until the user decides.
- **Sprint close:** after the full sweep (Rule 2), `develop` is merged into the
  sprint branch, conflicts are resolved (real conflicts go to the user), and the
  sprint branch is merged into `develop` with `--no-ff`. The sprint branch is
  deleted ONLY with the user's explicit confirmation.

#### Branching

- **Nothing is committed directly to `develop` or `main`.** `develop` receives
  work only through the sprint-close merge or the back-merge of `main`.
- **Sprint work is NEVER committed to `main`.** When the current branch is
  `main` outside a release or hotfix flow the user asked for, STOP the work and
  ASK the user how to proceed.
- No branch other than the sprint branch is created unless the user asks for
  one, in that user's own words.
- Release and hotfix flows — merging into the production branch `main`, tagging,
  and merging back into `develop` — run ONLY when the user asks for them.

#### Pushing

The `gitflow` push policy applies:
- **Automatic:** a new sprint branch (`git push -u`), each task-close commit,
  and `develop` after the sprint-close merge or the back-merge of `main`.
- **Confirm first:** every push to `main` and every tag push.
- Every push is a fast-forward. Never `--force` or `--force-with-lease`.

#### Commit Standards

**Forbidden:**
- NO reference to Claude/AI
- NO `Co-Author`
- NO external tools/origin mentions

**Required:**
```
type(scope): subject

- What changed (file/function level)
- Technical reasoning
- Impact on existing code
- SPEC/ references
```

**Types:** feat, fix, refactor, test, docs, perf, chore

### Rule 4: Output Standards

- **Success:** JSON to stdout
- **Errors/Help:** Plain text to stderr
- **Dates:** ISO 8601 UTC

---

## 7. Project Structure

```
/data/dev/github.com/FlavioCFOliveira/Groadmap/
├── cmd/rmp/main.go              # Entry point
├── internal/
│   ├── commands/                # Subcommands
│   ├── db/                      # SQLite, schema
│   ├── models/                  # Structs, enums
│   └── utils/                   # JSON, dates, paths
├── bin/                         # Build output
├── tests/                       # E2E tests
├── SPEC/                        # Technical specifications
├── skills/                      # Agent skills shipped with rmp
└── .claude/
    ├── agents/                  # Project-local agent definitions
    └── skills/                  # Project-local skill definitions
        ├── doc-manager/
        └── skill-creator/
```

The project-local skill set is intentionally minimal; most agents/skills used in
this project (e.g., `specification-manager`, `roadmap-manager`,
`knowledge-authority`, `go-developer`, `exhaustive-qa-engineer`,
`release-manager`, `code-review`, `security-review`, `simplify`) are provided by the
global Claude Code configuration.

---

## 8. Decision Matrix

| Situation | Action |
|-----------|--------|
| Any work | Delegate to the most suitable subagent — one at a time, in series (Section 3) |
| More than one subagent in parallel (including evaluations or audits) | ONLY with explicit user authorisation; revoked when the task ends |
| Writing or interpreting instructions, briefs, tasks, documentation | Explicit, objective, closed, concise (Section 0) |
| New feature | `specification-manager` FIRST |
| Code changes | Verify SPEC/ or invoke `specification-manager` |
| ANY coordination or management of the `groadmap` roadmap (tasks, sprints, comments); ANY `rmp *` operation on it except `rmp graph *` | `roadmap-manager` (Section 3, Mandatory Skills) |
| Running `./bin/rmp` as a subject of development or testing (E2E tests, development subagents, measurements) | Outside `roadmap-manager`, against throwaway roadmaps in an isolated `HOME` (Section 3, Mandatory Skills) |
| Need a project fact (structure, components, files, where something lives) | `knowledge-authority` — query the KG BEFORE reading files |
| ANY Knowledge Graph management (`rmp graph *`), including the update after a commit | `knowledge-authority`, EXCLUSIVELY |
| Git WRITES (commit, branch, merge, tag, push) | `gitflow` skill; Rule 3 adds the project's constraints — confirm destructive ops with the user |
| Git reads (`status`, `log`, `diff`, `show`) | Bash (`git`) directly |
| Work requested outside any sprint | Record it as a task and bring it into the OPEN sprint through `roadmap-manager`, with the user's confirmation, BEFORE any work (Rule 3, Sprint Context) |
| Sprint opened | `gitflow` skill creates `feature/<sprint-id>-<slug>` from `develop` and pushes it (Rule 3) |
| Committing work | `gitflow` skill, on the OPEN sprint's branch, one commit per task close, pushed automatically. NEVER directly on `develop` or `main`; release and hotfix flows ONLY on user request — see Rule 3 |
| Sprint closed | Full sweep, then `gitflow` merges `develop` into the sprint branch and the sprint branch into `develop` (`--no-ff`) and pushes `develop`; branch deletion ONLY with the user's confirmation (Rule 3) |
| Push to `main` or a tag push | Confirm with the user first (Rule 3, Pushing) |
| Current branch is `main`, outside a release or hotfix flow the user asked for | STOP and ASK the user how to proceed (Rule 3, Branching) |
| Release / version bump | `release-manager` |
| Tests needed | `exhaustive-qa-engineer` |
| Security audit | `security-review` skill |
| Performance analysis | `go-developer` (covers performance) |
| Documentation needed | `doc-manager` |
| SPEC exists, implement | `go-developer` |
| PR review | `code-review` skill |
| Requirements unclear / ambiguous / contradictory | ASK the user — provide options (a, b, c) with a recommendation; one question at a time |
| Change to scope, behavior, architecture, or requirements | ASK the user BEFORE acting |
| Need outside the task's scope (including an obvious, low-risk fix) | ASK the user; NEVER start it proactively (Section 0, Goal-Directed Action) |
| New need discovered mid-task, required by the task's own objectives | Resolve it in the SAME cycle — the task is executed in full |
| Work not explicitly requested (speculation, tidying, unasked audit) | Do NOT start it — ask the user (Section 0, Goal-Directed Action) |
| Task started | Execute it in full; NEVER leave it half-done (Section 0, Completeness) |
| Operation that does not serve the task's success | Skip it: no re-running green checks, no re-reading what is already known |
| Evaluating tasks, in `rmp` or requested ad hoc | Assess their technical and functional proximity and the convergence of their objectives; where the proximity is verifiable or the objectives are complementary, combine them into ONE development effort, keeping the tasks separate (Section 0, Work Synergy and Work Convergence; Section 4) — by default, without being asked |
| Carrying out any piece of work (code, tests, optimisation, documentation, anything else) | Proactively seek its internal synergies to maximise the yield of each iteration: write all the code at once, test all at once, optimise all at once or, when the scope is very large, work in blocks each handled as a whole — never at the cost of effectiveness (Section 0, Work Synergy) |
| Implementing a task | Standard Iteration: PLANNING (recognise the scope, join close work), IMPLEMENTATION (ALL the code in one pass), TESTING (ONLY the tests that validate those changes) (Section 0, Standard Iteration) |
| Choosing the test scope | Limit it to the blast radius of the change or fix; never run a test that does not validate it; full sweep ONLY on sprint close, push to `main` or a tag, or user request (Section 0, Test Execution; Rule 2) |
| Change touches no code (documentation only) | Run no tests and no code gates (Section 0, Test Execution; Rule 2) |
| Delivering a development | Accompany it with the tests that prove its conformance with the requirements (Section 0, Test Execution) |
| Effectiveness versus efficiency | Effective FIRST, efficient after; efficiency never overrides effectiveness; a first version may be only effective (Section 0, Efficiency Policy) |
| Assessing effectiveness or efficiency | Observe both empirically, using the project's profiling knowledge to find operations that do not contribute to the objective and more efficient ways to produce the same result (Section 0, Efficiency Policy) |
| Starting any development | Determine the shortest path to the objectives, without lowering quality, then proceed (Section 0, Shortest Path) |
| Sprint or task progresses | Record it in the `rmp` Work Log with the matching comment type, through `roadmap-manager` (Section 4, Work Log) |
| Code generation from templates; ANY `tpl` operation | `tpl` skill (Section 3, Mandatory Skills) |
| Developing several tasks in one pass | ONE specialised subagent for the whole group; plan, implement, and test it as a single task (Section 4) |
| Pre-existing bug found | Report it and ASK the user how to proceed; NEVER fix it proactively |
| Bug fixed (any) | Add regression test(s) in the SAME cycle so it cannot reappear |
| Assess performance / completeness / correctness / effectiveness / efficiency | Gather evidence; decide empirically (Section 0, Measure to Decide) |
| Investigating a problem's cause, or optimising a component | Choose the techniques (profiling, tracing, metrics, logs, ...) that locate it; dissect until the cause is absolutely clear (Section 0, Investigation and Optimisation) |
| Trade-off between correctness, safety, and speed | Apply Correct → Safe → Fast; a lower criterion never overrides a higher one; if one cannot be met without compromising a higher one, ASK the user (Section 0, Decision Framework) |
| Information insufficient | Consult Knowledge Graph first, then authoritative sources — never guess |
| Analysis, exploration, new feature, refactoring | Look for a reference open-source project that already solves it; copy or study it as the starting point — never invent from scratch (Section 0, Open Source First, Do Not Reinvent) |
| Code vs SPEC diverge | Follow SPEC, ask the user |

---

## 9. Anti-Patterns (Zero Tolerance)

### Critical Violations
- Implement without SPEC/
- Derive SPEC from existing code
- Make product decisions without the user
- Make decisions alone when instructions are unclear, ambiguous, or contradictory (always ASK)
- Change scope, expected behavior, architecture, or requirements without asking the user first
- Start any task that was not explicitly requested
- Leave a task half-done or partially done
- Guess instead of consulting the Knowledge Graph or authoritative sources
- Decide on performance/completeness/correctness/effectiveness/efficiency without empirical evidence
- Trade correctness or safety for speed (the order is Correct → Safe → Fast)
- Deliver work that is efficient but not fully effective, or let efficiency
  override effectiveness (Section 0, Efficiency Policy)
- Create task-specific spec files
- Duplicate functional areas
- Add versioning, dates, or change history to SPEC files (git is the source of truth)

### Other Forbidden
- Ignore `go vet` or `go test` failures
- Executing work without delegating it to the most suitable subagent
- Running more than one subagent in parallel without explicit user
  authorisation, or extending such an authorisation beyond the task it was given
  for
- Instructions, briefs, or task definitions that are not explicit, objective,
  closed, and concise
- Partial (non-self-contained) deliverables or tests created with skip
- Writing tests before an iteration's code is complete, or interleaving the two,
  or stopping mid-implementation to test a part of what is being built
- Ignoring Work Synergy or Work Convergence: developing close tasks one after
  another, or handling code, tests, optimisation, or documentation in small
  isolated pieces, where one combined effort was possible
- Aggregating tasks in a way that lowers the quality of the delivery, merging the
  records of grouped tasks, or recording synergy or convergence as an `rmp` task
- Running the whole test suite where the change calls for a scoped one (the full
  sweep is for the three moments in Rule 2: sprint close, push to `main` or a
  tag, user request)
- Running tests outside the blast radius of the change or fix, or any test that
  does not validate the development, the change, or the fix in progress
- Running tests or code gates for a change that touches no code
- Delivering a development without the tests that prove its conformance
- Leaving sprint or task progress unrecorded in the `rmp` Work Log, recording it
  with a comment type whose meaning does not match the entry, or recording
  per-task detail in a sprint comment
- Generating tasks, or interpreting them, with digressions or assumptions
- Operating the `tpl` CLI outside the `tpl` skill
- Doing more than was asked, or extending scope the user did not request
- Inventing tasks: recording or doing work that was not explicitly requested
- Operations that do not serve the task's success — re-running checks already
  green, re-reading what is already known
- Fixing a pre-existing bug, or starting any other need outside the task's scope,
  without asking the user
- Fixing a bug without adding the regression test(s) that prevent its recurrence
- Executing tasks or sprints in parallel (execution is sequential; developing a
  group of close tasks in one pass is NOT parallel execution)
- Splitting a group of close tasks across several subagents, or
  taking one subagent per task (the group goes to ONE specialist — Section 4)
- Answering for the project's structure, components or files — or managing the
  Knowledge Graph — outside the `knowledge-authority` skill
- Operating the `groadmap` roadmap — coordinating or managing its tasks, sprints,
  or comments, or running any `rmp *` operation on it other than `rmp graph *` —
  outside the `roadmap-manager` skill
- Committing without updating the Knowledge Graph
- Developing a task outside the OPEN sprint or outside that sprint's git branch,
  or committing directly to `develop` (Rule 3, Sprint Context)
- Creating a branch other than the sprint branch, or running a release or
  hotfix flow, that the user did not ask for (including a branch per task)
- Pushing to `main` or pushing a tag without the user's confirmation, or any
  forced push
- Committing sprint work to `main`, or continuing work on `main` outside a
  release or hotfix flow the user asked for (Rule 3, Branching)
- Performing a git WRITE outside the `gitflow` skill (reads stay direct)
- Acting on a problem's cause, or optimising, before the cause is established
  with suitable investigation techniques
- Destructive Git operations without confirmation
- Security compromises (SQL injection, etc.)
- Reference Claude/AI in commits
- Documentation — including code comments and docstrings — in any language other
  than English, or with orthographic, grammatical, or syntactic errors
- Emojis in technical documentation

---

## 10. Technical Constraints

### Security
- Input validation for all CLI arguments
- Parameterized SQL queries
- Filesystem permissions: `0700` for `~/.roadmaps/` and each roadmap home `~/.roadmaps/<name>/`; `0600` for `project.db`

### Data Standards
- All dates: ISO 8601 UTC
- Success: JSON to stdout
- Errors: Plain text to stderr

### SQLite
- One SQLite database per roadmap at `~/.roadmaps/<name>/project.db`
- Versioned schema with migrations

---

## 11. Development Commands

```bash
# Build
go build -o ./bin/ ./cmd/rmp

# Test
go test ./...

# Run (dev)
go run ./cmd/rmp [args]

# Format/Vet
go fmt ./...
go vet ./...

# Lint (requires golangci-lint at the pinned version; see SPEC/BUILD.md for install)
make lint

# Security scan (requires gosec at the pinned version; see SPEC/BUILD.md for install)
make security

# All validation gates in one command
make check
```

---

## 12. End-To-End (E2E) Testing

### Test Location
- All E2E tests are stored in the `/tests` directory at the repository root

### Test Execution
- Tests must execute commands against the compiled binary at `/bin/rmp`
- Binary must be built fresh before test execution (`go build -o ./bin/ ./cmd/rmp`)

### Coverage Requirements
- Tests must exhaustively cover all commands, subcommands, flags, and options
- Tests must verify both success and failure paths
- Tests must validate that failures produce expected error messages and contextual help

### Data Standards
- Tests must use realistic data that resembles production scenarios
- Avoid placeholder values like "test1", "foo", "bar"
- Use meaningful names, descriptions, and values

### Assertion Requirements
- Tests must validate outcomes, not just exit codes
- Example: When testing task ordering, verify the actual order in database/output
- Example: When testing task creation, verify the created task fields match input
- Tests must fail when behavior deviates from specification

---

## 13. Documentation Standards

### Language
- **ALL documentation** — from the main README to the specification (`SPEC/`),
  including code documentation (comments and docstrings), agent/skill
  definitions, and CLAUDE.md — MUST be written in flawless English, in a
  professional tone, with no orthographic, grammatical, or syntactic errors. It
  MUST always seek to meet the four language requirements of Section 0
  (explicit, objective, closed, concise).
- **User interaction:** Portuguese (PT-pt)
- **Technical terms:** May remain in English

### Accuracy
- Documentation MUST be accurate and faithful to the code. It is the final phase
  of the workflow (Specify → Implement → Test → **Document**) and must reflect
  what the code actually does.

### Tone
- Clear, technical, professional
- **NO emojis or ornamental characters**

---

## Project Identity

**Groadmap** is a CLI tool in Go for managing technical roadmaps, using SQLite as its backend.
