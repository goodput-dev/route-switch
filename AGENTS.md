# AGENTS.md

route-switch is an OpenAI-compatible LLM router with MIPROv2 prompt optimisation, a prompt registry and per-route analytics, written in Go.

## Commands

These match `.github/workflows/ci.yml`. Go comes from `go.mod` (Go 1.26, toolchain go1.26.12). DuckDB needs cgo, so a C compiler must be available.

```sh
gofmt -l .        # must print nothing; fix with gofmt -w <file>
go build ./...
go vet ./...
go test ./...
```

`make build` produces a `./route-switch` binary; `make test-coverage` runs `go test -cover ./...`.

## Project layout

- `main.go`: entry point; calls into `internal/cli`.
- `internal/cli/`: Cobra commands (root flags, gateway, template, package, version).
- `internal/gateway/`: the HTTP server (`proxy_server.go`), prompt registry, load balancer and background optimiser.
- `internal/core/`: the service that ties provider, evaluator, optimiser and dataset store together.
- `internal/models/`: the `ModelProvider` interface, the gollm and OpenAI-compatible (`base_url`) providers, the mock provider and evaluation strategies.
- `internal/optimizer/`: MIPROv2 and the Bayesian optimiser.
- `internal/config/`: config structs, defaults and validation.
- `internal/analytics/`: DuckDB analytics store.
- `internal/storage/dataset/`: SQLite dataset store.
- `internal/templates/`: prompt template manifests on disk.
- `internal/packaging/`: `package export` / `package import`.
- `internal/utils/`: logging and cost tables.
- `documentation/`: MkDocs source for the docs site (`documentation/docs/`).
- `docs/assets/`: README screenshots, produced by `scripts/screenshots/`.
- `example-config.yaml`, `example.sh`, `install.sh`, `Dockerfile`.

## Conventions

- Tests sit next to the code (`*_test.go`). Use the `mock` provider or an `httptest` server instead of real model APIs; tests must not need network access or API keys.
- Wrap errors with context: `fmt.Errorf("doing x: %w", err)`. Shared sentinel errors live in `internal/models/models.go`.
- Log through `internal/utils` (`utils.Info`, `utils.Warn`), not `fmt.Println`, in server code.
- When you change behaviour, config keys or endpoints, update the matching page under `documentation/docs/` (for example `reference/configuration.md`, `reference/api.md`) in the same PR.
- Use British spelling in prose and docs; keep existing identifiers and flags (for example `--optimize-prompt`) as they are.
- There is no CONTRIBUTING.md yet; write clear, imperative commit messages.

## What not to touch

- The publishing jobs in `.github/workflows/release.yml` (GitHub release, ghcr.io image) and the download URLs in `install.sh`: releases are cut by maintainers from tags. Build-matrix changes are fine, since the workflow also runs on pull requests without publishing.
- `go.sum`: only change it when your PR genuinely adds or bumps a dependency.
- `docs/assets/*.png`: regenerate with `scripts/screenshots/run.sh`, do not edit by hand.
- README claims and positioning: open an issue instead.
- Runtime data (`data/`, `packages/`) is gitignored; never commit it.

## Picking work

- Start with issues labelled `agent-ready`: https://github.com/goodput-dev/route-switch/issues?q=is%3Aissue+is%3Aopen+label%3Aagent-ready
- The project board: https://github.com/orgs/goodput-dev/projects/1
- Comment on the issue to claim it before you start. One issue per PR.
- Run `gofmt -l .`, `go vet ./...` and `go test ./...` before opening a PR.
