# ShipYard

**ShipYard** (`sy`) is a CLI toolchain designed to store and manage the operational state of your work—status, version, sprint, and assignee—in one fast, queryable place. 

Built for both developers and AI agents in mind.

> `v0.6.0` released — see the [roadmap](SHIPYARD.md#6-roadmap).

## Features

- **Issues, specs, and sprints** as linked objects with a full activity log.
- **Boards and reports** generated from current state, not edited by hand.
- **QA tracking** with test cases and suites tied to specs and sprints.
- **Skills and profiles** you can save, load, and share across projects.
- **Local-first:** a single binary and a local data file. No server or account needed.
- **Built for people and agents:** readable output by default, `--json` everywhere, MCP planned.
- **Markdown import/export** so you are never locked in.

## Install

Requires **Go 1.27+** (zero CGO; SQLite is embedded via `modernc.org/sqlite`).

Install `sy` into your `$PATH` (`$GOBIN` / `$(go env GOPATH)/bin`):

```bash
go install ./cmd/sy
```

If `sy` is not found in your shell (`zsh: command not found: sy`), add `$(go env GOPATH)/bin` to your shell profile (`~/.zshrc` or `~/.bashrc`):

```bash
export PATH="$(go env GOPATH)/bin:$PATH"
```

Or build and install into a system `PATH` directory (recommended on remote SSH hosts, since non-interactive `ssh` shells do not source `~/.zshrc` or `~/.bashrc`):

```bash
CGO_ENABLED=0 go build -o ./bin/sy ./cmd/sy
sudo install -m 0755 ./bin/sy /usr/local/bin/sy
```

Verify the binary:

```bash
sy --help
```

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

> Tip: run inside a temporary directory (`cd "$(mktemp -d)"`) if you want to try the quick look without creating `.shipyard/` in your repo.

## Documentation

- [SHIPYARD.md](SHIPYARD.md) — design overview and roadmap.
- [docs/api/openapi.yaml](docs/api/openapi.yaml) — OpenAPI 3.1 contract (served by `sy server` at `/api/v1/openapi.yaml` and `/api/v1/openapi.json`).
- [docs/specs/](docs/specs/) — approved specifications (`SPEC-001`..`SPEC-028`).
- [docs/qa/QA-SUITE-v0.1.md](docs/qa/QA-SUITE-v0.1.md) — `v0.1.0` acceptance QA suite.

## License

Apache 2.0 — see [LICENSE](LICENSE).
