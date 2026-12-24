# ShipYard (`sy`) — Design Overview

> **Status:** Approved · **License:** Apache 2.0 · **Language:** Go
>
> This document covers *what* ShipYard is and *why*. Schemas, file lists, and contracts belong in SPECs.

## 1. Problem

Developers and agents track their work in three kinds of artifacts:

- **Issues** — what needs to happen and why.
- **Specs** — the agreed design that answers an issue.
- **Knowledge** — wiki pages, runbooks, decisions, and reusable agent instructions.

Spec-driven development (SDD) protocols and in-house workflows usually keep these as Markdown in a Git repository, and route every change through worktrees, branches, pull requests, reviews, and merges. Moving ten specs to "done" can mean editing a dozen files (the specs, an index, a sprint log, a roadmap) and keeping them consistent by hand.

The result is a pattern we call **wiki hell**:

- Status, version, sprint, and assignee are mixed with long-lived content.
- Indexes and reports are maintained by hand and drift.
- A trivial state change costs a full pull request.
- Simple questions ("what is open in this sprint?") require parsing files.
- History is per file, not per item.

## 2. Goal

ShipYard is a command-line tool that keeps the operational state of development work (status, version, sprint, assignee) in one fast, queryable place. It is tooling-agnostic: it works alongside Git or any other version control or hosting tool, without depending on it.

A person or an agent can:

- Create, link, and update issues, goals, and specs.
- See a board for a project or sprint without maintaining a report by hand.
- Plan sprints and record QA runs against specs.
- Search knowledge and reuse skills and profiles across projects.
- Trust an automatic activity log.
- Move existing Markdown content in and out without lock-in; re-importing updates items rather than duplicating them.

**Non-goals**

- Hosting or replacing source control, code review, or CI.
- Being a general-purpose note-taking app.
- Being a hosted product.
- Enforcing a single team's process.

## 3. Principles

- **Everything is an object.** One identity model; objects link to each other.
- **Local-first.** One binary, one local data file, no server or account to start.
- **CLI first.** Other entry points (MCP, API) come later and reuse the same core.
- **Human and agent friendly.** Readable output by default, `--json` everywhere.
- **Simple over clever.** Smallest design that works; add when a real need appears.
- **Open and neutral.** English throughout; team conventions are presets, not core.
- **Tooling-agnostic and interoperable.** Markdown import/export; skills use the `SKILL.md` format.

## 4. Concepts

**Objects and links.** Every primary work or knowledge entity is an `Object` with a stable ID, a workspace-unique readable key (`<TYPE>-<SEQ>`, e.g. `ISSUE-001`, `SPEC-101`), a `title`, a `namespace` (to separate areas/domains), a type, an author, timestamps, and optional `metadata` for untyped user properties. **Work** and **Knowledge** types extend `Object` with their own typed attributes, whereas `User` (core identity/ownership), **Execution** (`Testrun`, `Worker`), and **Collab** (`Comment`) are non-`Object` records tied to objects. Versioned text bodies live in `contents` (`oid`, `version`, `content_type`), and binary files will live separately in `attachments`. Objects connect through directional, typed links (`links_to`, `blocks`, `duplicates`, `supersedes`), so a sprint or goal can span projects. Use a link between objects; use a tag for a plain label.

| Area | Type | Purpose |
| :--- | :--- | :--- |
| **Core** | `Object` | Base entity (stable ID, key, title, namespace, timestamps, optional metadata) |
| | `User` | Accountable person or account |
| **Work** | `Project` | Product or repository work belongs to |
| | `Goal` | Milestone or objective grouping work |
| | `Issue` | Need, bug, or problem (`issue_type`, e.g. `feature`, `bug`, `chore`) |
| | `Task` | Atomic unit of work (`task_type`, e.g. `triage`, `build`, `review`, `chore`) governing its external reference (PR/branch) and `claim`/`release` |
| | `Spec` | Agreed design for an issue |
| | `Sprint` | Time-boxed group of work |
| | `Testcase` | Reusable QA check |
| | `Testsuite` | Grouped collection of test cases |
| **Knowledge** | `Wiki` | Long-lived knowledge pages |
| | `Skill` | Reusable instructions (`SKILL.md`) |
| | `Profile` | Saved bundle of agent context and skills |
| | `Memory` | Persistent decisions and context |
| **Execution** | `Testrun` | Execution of a suite or case with results |
| | `Worker` | Execution instance with a type (e.g. `agent`, `human`, `runner`) that runs tasks |
| **Collab** | `Comment` | Discussion attached to an object |

**Users, workers, and profiles.** A *user* is an accountable person or account (who owns or approves); initially, identity and assignment are stamped via config or `--user` without a formal auth scheme. A *worker* is the execution instance that runs a task (for example, an `agent` worker running a specific tool/model with a loaded profile, or a `human` developer). A *profile* is not a permission model: it is a named bundle of agent context and skills.

## 5. Architecture

A single binary with a transport-independent core; every entry point calls the same use cases.

```text
CLI ──────┐
MCP ──────┼──►  Core modules  ──►  Storage
HTTP API ─┘
```

- **Storage:** embedded local database by default (database as SSoT, no dependency on files in Git); a server database is optional for shared instances.
- **Local mode:** `sy init` creates a `.shipyard/` workspace discovered upward (like `.git`), so one database can cover a single repo or a multi-project workspace.
- **Remote mode:** configured via a remote URL, the same commands go through the server API.
- **MCP (future):** the same operations as tools, objects as resources, profiles and skills as prompts.

```text
shipyard/
├── cmd/sy/                 # CLI entry point
├── internal/
│   ├── cli/                # Cobra commands, formatters & CLI tests (*_test.go)
│   ├── core/               # Domain contracts, workspace, use cases & unit tests (*_test.go)
│   └── store/sqlite/       # SQLite adapter, migrations/, queries/, sqlcdb/ & store tests (*_test.go)
├── docs/
│   ├── issues/             # Problem statements (ISSUE-*)
│   ├── specs/              # Atomic implementation specs (SPEC-*)
│   └── qa/                 # Acceptance QA suites (QA-SUITE-*)
├── go.mod
├── sqlc.yaml
├── README.md
└── SHIPYARD.md
```

## 6. Roadmap

SemVer; each `0.x` release is useful on its own.

| Version | Theme | Highlights |
| :-- | :-- | :-- |
| **0.1** | SDD core & board | Objects, `contents` (versioned bodies, `--md`), `links`, `users` (`--user`), projects, issues, specs, tasks (`claim`/`release`), sprints, `release`, board, `sy review`, type-aware statuses, general activity log, `--json` |
| **0.2** | Shared delegation | `--remote` mode over `ssh://`, `sy backup` (hot SQLite copy) |
| **0.3** | QA & reporting | `testcase`, `testsuite`, `testrun`, generated sprint reports |
| **0.4** | AI-native & knowledge | `wiki`, `skill`, `profile`, `memory`, `spec --assignee` |
| **0.5** | Enrichment & collaboration | `tag`, `goal`, `comment` |
| **0.6** | Migration | Idempotent Markdown import/export and link resolution; `attachments` |
| **1.0** | Stable | Frozen CLI, API, and data contracts; docs |

**Deferred on demand:** Postgres adapter and auth (shared-instance concerns), plus backlog items tracked in triage (`ISSUE-003` `sy serve`, `ISSUE-022` MCP server, `ISSUE-023` `worker`).

**0.1 success:** creating, linking, and updating issues, specs, and tasks across projects and sprints—plus rendering a board and activity log—works end-to-end from a single local binary with `--json`.
