// Package commands — registry data declarations.
//
// This file builds the singleton Registry instance returned by
// AppRegistry(). Adding a new flag, alias, exit code, or example to
// any command means editing exactly one entry in this file; both the
// runtime dispatch (via registry.go) and the future AI-contract
// emitter pick the change up automatically.
package commands

import (
	"sync"

	"github.com/FlavioCFOliveira/Groadmap/internal/utils"
)

var (
	registryOnce sync.Once
	registry     *Registry
)

// AppRegistry returns the singleton CLI registry, built on first call.
// The registry is process-wide and immutable after construction.
func AppRegistry() *Registry {
	registryOnce.Do(func() {
		registry = buildRegistry()
	})
	return registry
}

// buildRegistry assembles every Command in declaration order. Adding a
// new command family is one extra entry here plus the corresponding
// build* function.
func buildRegistry() *Registry {
	return withRepeatedFlagCondition(withRoadmapNameCondition(&Registry{
		Globals: buildGlobalFlags(),
		Commands: []Command{
			buildRoadmapCommand(),
			buildTaskCommand(),
			buildSprintCommand(),
			buildBacklogCommand(),
			buildAuditCommand(),
			buildStatsCommand(),
			buildGraphCommand(),
			buildWebCommand(),
			buildSkillsCommand(),
			buildAIHelpCommand(),
		},
	}))
}

// buildGlobalFlags lists every flag the binary recognises at the top
// level. --ai-help is wired by an early-pass scan in cmd/rmp/main.go
// that intercepts the flag at every nesting level (root, command,
// subcommand) before family dispatch. The entry here is the metadata
// source that the AI contract emitter (internal/aihelp) projects into
// the contract's global_flags array. SPEC/COMMANDS.md § AI Help is
// the canonical description of the flag's behaviour.
func buildGlobalFlags() []Flag {
	return []Flag{
		{
			Long:        "--help",
			Short:       "-h",
			Type:        "boolean",
			Description: "Show the global help message and exit.",
		},
		{
			Long:        "--version",
			Short:       "-v",
			Type:        "boolean",
			Description: "Print the application version and exit.",
		},
		{
			Long:        "--ai-help",
			Type:        "boolean",
			Description: "Emit a machine-readable JSON contract describing the entire CLI surface (commands, subcommands, flags, exit codes, enums, examples). Intended for AI agents; takes precedence over any other action when combined.",
		},
	}
}

// sharedRoadmapFlag is the -r / --roadmap flag attached to every
// subcommand except those under the `roadmap` family. It is duplicated
// into each subcommand's Flags slice (rather than living once on the
// Command level) so the AI contract emitter can render a complete
// per-subcommand flag list in a single pass.
func sharedRoadmapFlag() Flag {
	return Flag{
		Long:        "--roadmap",
		Short:       "-r",
		Type:        "string",
		Required:    true,
		MinLength:   1,
		Description: "Name of an existing roadmap, matched byte for byte, letter case significant, against the directories under ~/.roadmaps/; no character set or length limit applies.",
	}
}

// helpFlag is the -h / --help flag attached to every subcommand. It is
// handled by the dispatcher (Command.DispatchFamily) before any
// validation runs.
func helpFlag() Flag {
	return Flag{
		Long:        "--help",
		Short:       "-h",
		Type:        "boolean",
		Description: "Show help for this subcommand and exit.",
	}
}

// =====================================================================
// roadmap
// =====================================================================

func buildRoadmapCommand() Command {
	return Command{
		Name:          "roadmap",
		Aliases:       []string{"road"},
		Summary:       "Create, list, and remove roadmaps (~/.roadmaps/<name>/project.db).",
		Description:   "Manages roadmaps, each stored in its own home directory ~/.roadmaps/<name>/ with the SQLite database at ~/.roadmaps/<name>/project.db.",
		HelpPrinter:   printRoadmapHelp,
		HasSubcommand: true,
		Subcommands: []Subcommand{
			{
				Name:        "list",
				Aliases:     []string{"ls"},
				Summary:     "List all roadmaps.",
				Description: "Lists every roadmap under ~/.roadmaps/. Each roadmap is the immediate subdirectory of ~/.roadmaps/ whose name is not empty, hidden, or holding a path separator, a control character, or invalid UTF-8, and that contains a project.db database that is not a directory; the name is listed exactly as the directory holds it, whether or not 'roadmap create' would accept it, and any other entry is skipped silently.",
				Usage:       "rmp roadmap list",
				HelpPrinter: printRoadmapListHelp,
				Handler:     roadmapList,
				Flags:       []Flag{helpFlag()},
				Output: SuccessOutput{
					Kind:    "array",
					Schema:  "Array of {name, path, size} objects.",
					Example: `[{"name":"project1","path":"~/.roadmaps/project1/project.db","size":24576}]`,
				},
				SideEffects: SideEffects{Database: "Read-only.", Filesystem: "Read-only.", Network: "None."},
				Idempotent:  true,
				ExitCodes: []ExitCodeEntry{
					ec(0, "Every roadmap under ~/.roadmaps/ was written to stdout as a JSON array; an empty array when the directory holds none."),
					ec(2, condUnknownFlag, condExcessPositional),
				},
				Examples: []Example{
					{Title: "List all roadmaps", Cmd: "rmp roadmap list", Exit: 0},
					{Title: "Same, via alias", Cmd: "rmp roadmap ls", Exit: 0},
					{Title: "Unrecognised flag", Cmd: "rmp roadmap list --foo", Stderr: "Error: invalid input: unknown flag: --foo", Exit: 2},
				},
			},
			{
				Name:        "create",
				Aliases:     []string{"new"},
				Summary:     "Create a new roadmap.",
				Description: "Creates the roadmap home directory ~/.roadmaps/<name>/ (mode 0700) and the SQLite database ~/.roadmaps/<name>/project.db (mode 0600) inside it.",
				Usage:       "rmp roadmap create <name>",
				HelpPrinter: printRoadmapCreateHelp,
				Handler:     roadmapCreate,
				Positional: []Argument{
					{Name: "name", Type: "string", Required: true, Description: "Roadmap name (regex ^[a-z0-9_-]+$, max 50 chars)."},
				},
				Flags: []Flag{helpFlag()},
				Output: SuccessOutput{
					Kind:    "object",
					Schema:  `{"name": "<name>"}`,
					Example: `{"name":"mobile-app"}`,
				},
				SideEffects: SideEffects{
					Database:   "Creates a new SQLite database and initialises its schema.",
					Filesystem: "Creates the roadmap home directory ~/.roadmaps/<name>/ (mode 0700) and ~/.roadmaps/<name>/project.db (mode 0600) inside it.",
					Network:    "None.",
				},
				Idempotent: false,
				Prerequisites: []string{
					"No roadmap of the chosen name exists yet; a roadmap is never replaced by a second create.",
				},
				ExitCodes: []ExitCodeEntry{
					ec(0, "The roadmap home directory and its database were created, and the roadmap name was written to stdout."),
					ec(1,
						"~/.roadmaps/<name> is occupied by an entry that is neither a directory nor a symbolic link, such as a regular file.",
						"~/.roadmaps/<name>/project.db is a symbolic link.",
					),
					ec(2,
						condUnknownFlag,
						"The roadmap name was omitted.",
						"A second positional argument was supplied; this subcommand takes exactly one.",
					),
					ec(5, "A roadmap of that name already exists under ~/.roadmaps/, including one a concurrent invocation of this subcommand created first."),
					ec(6,
						"The name carries a character outside ^[a-z0-9_-]+$.",
						"The name is longer than 50 characters.",
						"The name is empty once trimmed, or begins with a hyphen.",
						"The name is one of the reserved system names.",
					),
				},
				Examples: []Example{
					{Title: "Create a roadmap", Cmd: "rmp roadmap create mobile-app", Stdout: `{"name":"mobile-app"}`, Exit: 0},
					{Title: "Roadmap already exists", Cmd: "rmp roadmap create existing", Stderr: "Error: resource already exists: roadmap \"existing\" already exists", Exit: 5},
				},
			},
			{
				Name:        "remove",
				Aliases:     []string{"rm", "delete"},
				Summary:     "Remove a roadmap (irreversible).",
				Description: "Deletes the entire roadmap home directory ~/.roadmaps/<name>/ recursively, including project.db and its SQLite sidecars.",
				Usage:       "rmp roadmap remove <name>",
				HelpPrinter: printRoadmapRemoveHelp,
				Handler:     roadmapRemove,
				Positional: []Argument{
					{Name: "name", Type: "string", Required: true, Description: "Roadmap to remove. Must exist."},
				},
				Flags: []Flag{helpFlag()},
				Output: SuccessOutput{
					Kind:   "empty",
					Schema: "Empty stdout on success.",
				},
				SideEffects: SideEffects{
					Database:   "Deletes the SQLite database file.",
					Filesystem: "Removes the entire ~/.roadmaps/<name>/ directory recursively, including project.db and its -wal/-shm sidecars.",
					Network:    "None.",
				},
				Idempotent: false,
				Prerequisites: []string{
					"The roadmap named on the command line exists.",
				},
				ExitCodes: []ExitCodeEntry{
					ec(0, "The roadmap home directory was removed recursively; stdout is empty."),
					ec(1, "The roadmap's graph store lock could not be taken for a reason other than another process holding it; nothing is removed."),
					ec(2,
						condUnknownFlag,
						"The roadmap name was omitted.",
						"A second positional argument was supplied; this subcommand takes exactly one.",
					),
					ec(4, "No roadmap of exactly that name, letter case significant, exists under ~/.roadmaps/."),
					ec(6,
						"The name is empty (\"Roadmap name is required\" is printed), or is . or .., begins with ., or holds /, \\, NUL, a control character, or invalid UTF-8 (\""+utils.RoadmapNameRefusedFormMessage+"\" is printed); nothing is removed.",
						"A graph server holds the roadmap's graph store lock; nothing is removed.",
					),
				},
				Examples: []Example{
					{Title: "Remove a roadmap", Cmd: "rmp roadmap remove mobile-app", Exit: 0},
					{Title: "Roadmap not found", Cmd: "rmp roadmap remove missing", Stderr: "Error: resource not found: roadmap \"missing\" not found", Exit: 4},
				},
			},
		},
	}
}

// =====================================================================
// stats — leaf command, no subcommand
// =====================================================================

func buildStatsCommand() Command {
	return Command{
		Name:          "stats",
		Summary:       "Roadmap-wide statistics (sprint counts, task distribution, velocity).",
		Description:   "Provides comprehensive statistics about a roadmap.",
		HasSubcommand: false,
		HelpPrinter:   printStatsHelp,
		Prerequisites: []string{"An existing roadmap selected via -r/--roadmap."},
		Subcommands: []Subcommand{
			{
				Name:        "",
				Summary:     "Show roadmap statistics.",
				Description: "Returns sprint counts, per-status task counts, and average velocity across the last 5 closed sprints.",
				Usage:       "rmp stats -r <roadmap>",
				HelpPrinter: printStatsHelp,
				Handler:     HandleStats,
				Flags:       []Flag{sharedRoadmapFlag(), helpFlag()},
				Output: SuccessOutput{
					Kind:    "object",
					Schema:  "{roadmap, sprints:{current=OPEN sprint id or null, total, completed=CLOSED count, pending=PENDING count}, tasks:{backlog,sprint,doing,testing,completed}, average_velocity}",
					Example: `{"roadmap":"myproject","sprints":{"current":5,"total":12,"completed":9,"pending":2},"tasks":{"backlog":15,"sprint":8,"doing":5,"testing":3,"completed":42},"average_velocity":2.5}`,
				},
				SideEffects: SideEffects{Database: "Read-only.", Filesystem: "Read-only.", Network: "None."},
				Idempotent:  true,
				ExitCodes: []ExitCodeEntry{
					ec(0, "The roadmap's sprint counts, per-status task counts and average velocity were written to stdout as a JSON object."),
					ec(2,
						condUnknownFlag,
						condExcessPositional,
					),
					ec(3, condNoRoadmap),
					ec(4, condRoadmapNotFound),
				},
				Examples: []Example{
					{Title: "Show stats", Cmd: "rmp stats -r myproject", Exit: 0},
					{Title: "Roadmap not found", Cmd: "rmp stats -r missing", Stderr: "Error: resource not found: roadmap \"missing\"", Exit: 4},
				},
			},
		},
	}
}

// =====================================================================
// backlog
// =====================================================================

func buildBacklogCommand() Command {
	return Command{
		Name:          "backlog",
		Aliases:       []string{"bl"},
		Summary:       "Query BACKLOG-status tasks. Both subcommands filter on the status alone, and a BACKLOG task belongs to no sprint.",
		Description:   "Dedicated commands for managing and querying tasks with status BACKLOG.",
		HelpPrinter:   printBacklogHelp,
		HasSubcommand: true,
		Prerequisites: []string{"An existing roadmap selected via -r/--roadmap."},
		Subcommands: []Subcommand{
			{
				Name:        "list",
				Aliases:     []string{"ls"},
				Summary:     "List all tasks in the backlog.",
				Description: "Returns every task with status BACKLOG, with optional filters and sorting.",
				Usage:       "rmp backlog list -r <roadmap> [filters]",
				HelpPrinter: printBacklogListHelp,
				Handler:     backlogList,
				Flags: []Flag{
					sharedRoadmapFlag(),
					{Long: "--priority", Short: "-p", Type: "integer", HasRange: true, RangeMin: 0, RangeMax: 9, Description: "Filter: priority >= <min> (0-9)."},
					{Long: "--type", Short: "-y", Type: "enum", Enum: "TaskType", Description: "Filter by task type."},
					{Long: "--sort", Type: "enum", Enum: "TaskSort", Default: "priority", Description: "Sort order."},
					{Long: "--limit", Short: "-l", Type: "integer", HasRange: true, RangeMin: 1, RangeMax: 100, Default: "100", Description: "Maximum tasks returned."},
					helpFlag(),
				},
				Output: SuccessOutput{
					Kind:   "array",
					Schema: "Array of task objects (status BACKLOG).",
				},
				SideEffects: SideEffects{Database: "Read-only.", Filesystem: "None.", Network: "None."},
				Idempotent:  true,
				ExitCodes: []ExitCodeEntry{
					ec(0, "The matching BACKLOG tasks were written to stdout as a JSON array; an empty array when the filters match none."),
					ec(2,
						condUnknownFlag,
						condFlagWithoutValue,
						condNonIntegerFlagValue,
						condExcessPositional,
					),
					ec(3, condNoRoadmap),
					ec(4, condRoadmapNotFound),
					ec(6,
						"--limit falls outside 1-100.",
						"--type carries a value that is not a member of TaskType.",
						"--sort carries a value that is not a member of TaskSort.",
						"--priority falls outside 0-9.",
					),
				},
				Examples: []Example{
					{Title: "List backlog", Cmd: "rmp backlog list -r myproject", Exit: 0},
					{Title: "Filter by priority", Cmd: "rmp backlog list -r myproject --priority 7", Exit: 0},
					{Title: "Invalid type", Cmd: "rmp backlog list -r myproject --type FOO", Stderr: "Error: validation error: invalid task type: \"FOO\"", Exit: 6},
				},
			},
			{
				Name:        "show-next",
				Summary:     "Show top N backlog tasks by priority for sprint planning.",
				Description: "Returns the top-<count> BACKLOG tasks by priority DESC, then created_at ASC for ties.",
				Usage:       "rmp backlog show-next -r <roadmap> [count]",
				HelpPrinter: printBacklogShowNextHelp,
				Handler:     backlogShowNext,
				Positional: []Argument{
					{Name: "count", Type: "integer", Required: false, Description: "Maximum tasks to return (default 5, clamped to 100)."},
				},
				Flags: []Flag{sharedRoadmapFlag(), helpFlag()},
				Output: SuccessOutput{
					Kind:   "array",
					Schema: "Array of task objects (status BACKLOG, ordered priority DESC).",
				},
				SideEffects: SideEffects{Database: "Read-only.", Filesystem: "None.", Network: "None."},
				Idempotent:  true,
				ExitCodes: []ExitCodeEntry{
					ec(0, "The top-<count> BACKLOG tasks by priority were written to stdout as a JSON array; an empty array when the backlog is empty."),
					ec(2, condUnknownFlag, condExcessPositional),
					ec(3, condNoRoadmap),
					ec(4, condRoadmapNotFound),
					ec(6, "The count positional argument is not a positive integer."),
				},
				Examples: []Example{
					{Title: "Top 5 backlog tasks", Cmd: "rmp backlog show-next -r myproject", Exit: 0},
					{Title: "Top 10", Cmd: "rmp backlog show-next -r myproject 10", Exit: 0},
					{Title: "Non-numeric count", Cmd: "rmp backlog show-next -r myproject abc", Stderr: "Error: validation error: count must be a positive integer", Exit: 6},
				},
			},
		},
	}
}

// =====================================================================
// audit
// =====================================================================

func buildAuditCommand() Command {
	return Command{
		Name:          "audit",
		Aliases:       []string{"aud"},
		Summary:       "Query the per-roadmap audit log.",
		Description:   "Lists and aggregates audit-log entries recorded for tasks and sprints in a roadmap.",
		HelpPrinter:   printAuditHelp,
		HasSubcommand: true,
		Prerequisites: []string{"An existing roadmap selected via -r/--roadmap."},
		Subcommands: []Subcommand{
			{
				Name:        "list",
				Aliases:     []string{"ls"},
				Summary:     "List audit entries (newest first).",
				Description: "Returns audit-log entries for the roadmap, newest first; filters compose with AND.",
				Usage:       "rmp audit list -r <roadmap> [filters]",
				HelpPrinter: printAuditListHelp,
				Handler:     auditList,
				Flags: []Flag{
					sharedRoadmapFlag(),
					{Long: "--operation", Short: "-o", Type: "enum", Enum: "AuditOperation", Description: "Filter by operation."},
					{Long: "--entity-type", Short: "-e", Type: "enum", Enum: "AuditEntityType", Description: "Filter by entity type (TASK or SPRINT)."},
					{Long: "--entity-id", Type: "integer", Description: "Filter by specific entity numeric id."},
					{Long: "--since", Type: "date", Description: "Lower bound on performed_at (inclusive, ISO 8601)."},
					{Long: "--until", Type: "date", Description: "Upper bound on performed_at (inclusive, ISO 8601)."},
					{Long: "--limit", Short: "-l", Type: "integer", Default: "100", Description: "Maximum rows returned."},
					helpFlag(),
				},
				Output: SuccessOutput{
					Kind:   "array",
					Schema: "Array of audit entries: {id, operation, entity_type, entity_id, performed_at, related_entity_id, commit_hash}. All seven keys are always present and never omitted. related_entity_id is the counterpart entity of the operation that produced the entry, and is null when the operation has no counterpart; commit_hash is set on TASK_STATUS_DOING and TASK_STATUS_COMPLETED alone and is null otherwise. Neither can be filtered on.",
				},
				SideEffects: SideEffects{Database: "Read-only.", Filesystem: "None.", Network: "None."},
				Idempotent:  true,
				ExitCodes: []ExitCodeEntry{
					ec(0, "The matching audit entries were written to stdout as a JSON array, newest first; an empty array when the filters match none."),
					ec(2,
						condUnknownFlag,
						condFlagWithoutValue,
						condNonIntegerFlagValue,
						condExcessPositional,
					),
					ec(3, condNoRoadmap),
					ec(4, condRoadmapNotFound),
					ec(6,
						"--limit falls outside 1-500.",
						"--entity-id falls outside 1-2147483647.",
						"--operation carries a value that is not a member of AuditOperation.",
						"--entity-type carries a value that is neither TASK nor SPRINT.",
						"--since or --until is neither RFC3339 nor a bare YYYY-MM-DD date.",
					),
				},
				Examples: []Example{
					{Title: "All audit entries", Cmd: "rmp audit list -r myproject", Exit: 0},
					{Title: "Filter by operation", Cmd: "rmp audit list -r myproject -o TASK_STATUS_DOING -e TASK", Exit: 0},
					{Title: "Invalid operation filter", Cmd: "rmp audit list -r myproject -o BOGUS_OP", Stderr: `Error: validation error: invalid audit operation: "BOGUS_OP"`, Exit: 6},
				},
			},
			{
				Name:        "history",
				Aliases:     []string{"hist"},
				Summary:     "Show full history for one entity (TASK or SPRINT).",
				Description: "Returns every audit entry recorded for a single entity, newest first.",
				Usage:       "rmp audit history -r <roadmap> <entity-type> <entity-id>",
				HelpPrinter: printAuditHistoryHelp,
				Handler:     auditHistory,
				Positional: []Argument{
					{Name: "entity-type", Type: "enum", Enum: "AuditEntityType", Required: true, Description: "TASK or SPRINT."},
					{Name: "entity-id", Type: "integer", Required: true, Description: "Integer id within the entity type."},
				},
				Flags: []Flag{sharedRoadmapFlag(), helpFlag()},
				Output: SuccessOutput{
					Kind:   "array",
					Schema: "Array of audit entries (same shape as audit list).",
				},
				SideEffects: SideEffects{Database: "Read-only.", Filesystem: "None.", Network: "None."},
				Idempotent:  true,
				ExitCodes: []ExitCodeEntry{
					ec(0, "Every audit entry recorded for the named entity was written to stdout as a JSON array, newest first; an empty array when the entity has no history, including when no such entity exists."),
					ec(2,
						condUnknownFlag,
						condMissingPositional,
						condExcessPositional,
					),
					ec(3, condNoRoadmap),
					ec(4, condRoadmapNotFound),
					ec(6,
						"The entity-type positional argument is neither TASK nor SPRINT.",
						"The entity-id positional argument falls outside 1-2147483647.",
					),
				},
				Examples: []Example{
					{Title: "Task history", Cmd: "rmp audit history -r myproject TASK 1", Exit: 0},
					{Title: "Sprint history", Cmd: "rmp audit history -r myproject SPRINT 3", Exit: 0},
					{Title: "Invalid entity type", Cmd: "rmp audit history -r myproject BOGUS 1", Stderr: `Error: validation error: invalid entity type: "BOGUS"`, Exit: 6},
				},
			},
			{
				Name:        "stats",
				Summary:     "Show aggregate audit counts.",
				Description: "Aggregates the audit log over an optional time window.",
				Usage:       "rmp audit stats -r <roadmap> [--since <date>] [--until <date>]",
				HelpPrinter: printAuditStatsHelp,
				Handler:     auditStats,
				Flags: []Flag{
					sharedRoadmapFlag(),
					{Long: "--since", Type: "date", Description: "Aggregation window start (inclusive)."},
					{Long: "--until", Type: "date", Description: "Aggregation window end (inclusive)."},
					helpFlag(),
				},
				Output: SuccessOutput{
					Kind:   "object",
					Schema: "{total_entries, first_entry_at, last_entry_at, by_operation, by_entity_type}",
				},
				SideEffects: SideEffects{Database: "Read-only.", Filesystem: "None.", Network: "None."},
				Idempotent:  true,
				ExitCodes: []ExitCodeEntry{
					ec(0, "The aggregate counts over the requested window were written to stdout as a JSON object; the counts are zero when the window holds no entry."),
					ec(2,
						condUnknownFlag,
						condFlagWithoutValue,
						condExcessPositional,
					),
					ec(3, condNoRoadmap),
					ec(4, condRoadmapNotFound),
					ec(6, "--since or --until is neither RFC3339 nor a bare YYYY-MM-DD date."),
				},
				Examples: []Example{
					{Title: "Aggregate stats", Cmd: "rmp audit stats -r myproject", Exit: 0},
					{Title: "Bounded window", Cmd: "rmp audit stats -r myproject --since 2026-01-01 --until 2026-01-31", Exit: 0},
					{Title: "Invalid date", Cmd: "rmp audit stats -r myproject --since not-a-date", Stderr: `Error: validation error: --since: invalid date format: expected RFC3339 (2026-01-01T00:00:00Z) or date-only (2026-01-01): "not-a-date"`, Exit: 6},
				},
			},
		},
	}
}
