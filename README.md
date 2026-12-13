# ShipYard

**ShipYard** (`sy`) is a CLI toolchain designed to store and manage the operational state of your work—status, version, sprint, and assignee—in one fast, queryable place. 

Built for both developers and AI agents in mind.

> Design & `v0.1.0` SPECs approved — see the [roadmap](SHIPYARD.md#6-roadmap).

## Features

- **Issues, specs, and sprints** as linked objects with a full activity log.
- **Boards and reports** generated from current state, not edited by hand.
- **QA tracking** with test cases and suites tied to specs and sprints.
- **Skills and profiles** you can save, load, and share across projects.
- **Local-first:** a single binary and a local data file. No server or account needed.
- **Built for people and agents:** readable output by default, `--json` everywhere, MCP planned.
- **Markdown import/export** so you are never locked in.

## Quick look

```bash
sy init
sy project create acme-web --name "Acme Web"

sy issue create --project acme-web --type feature --title "Add contact form"
# => ISSUE-001

sy spec create --issue ISSUE-001 --title "Contact form design"
# => SPEC-001

sy task create --spec SPEC-001 --type build --title "Implement contact form"
# => TASK-001

sy task update TASK-001 --status done
sy board --project acme-web
sy log --last 5
```

> Planned interface; commands may change before the first release.

## Documentation

- [SHIPYARD.md](SHIPYARD.md) — design overview and roadmap.
- [docs/specs/](docs/specs/) — approved `v0.1.0` specifications (`SPEC-001`..`SPEC-007`).
- [docs/qa/QA-SUITE-v0.1.md](docs/qa/QA-SUITE-v0.1.md) — `v0.1.0` acceptance QA suite.

## License

Apache 2.0 — see [LICENSE](LICENSE).
