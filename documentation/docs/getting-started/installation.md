# Installation

This guide covers how to install and set up Route-Switch on your system.

## Prerequisites

- **Go 1.24+** - the module declares `go 1.24` (see `go.mod`)
- **API Keys** - At least one provider API key (OpenAI, Anthropic, etc.)
- **C toolchain** - DuckDB analytics requires cgo; ensure a working `gcc`/`clang` on the host

## Install

Prebuilt binaries (Linux glibc and macOS, amd64 and arm64), checked against the release's `.sha256`:

```bash
curl -fsSL https://raw.githubusercontent.com/goodput-dev/route-switch/main/install.sh | sh
```

It installs to `~/.local/bin` (override with `INSTALL_DIR`); pin a release with `VERSION=v0.1.0`.

With Go 1.24+ and a C toolchain:

```bash
go install github.com/goodput-dev/route-switch@latest
```

With Docker:

```bash
docker run --rm ghcr.io/goodput-dev/route-switch:latest --help
```

From a clone:

```bash
git clone https://github.com/goodput-dev/route-switch.git
cd route-switch
go build -o route-switch .
./route-switch --version
```

## Configuration

Create a configuration file named `config.yaml`:

```yaml
model_providers:
  openai:
    api_key: "your-openai-api-key"
    models: ["gpt-4o", "gpt-4", "gpt-3.5-turbo"]

mipro_v2:
  num_candidates: 5
  max_bootstrapped_demos: 3
  max_labeled_demos: 2
  num_trials: 20
  minibatch_size: 5
  minibatch_full_eval_steps: 3
  num_instruction_candidates: 4
  evaluation_strategy: "Similarity"

evaluation:
  default_strategy: "Similarity"
  threshold: 0.7
  max_retries: 3

api:
  timeout_seconds: 30
  max_retries: 3

dataset:
  base_path: "data/prompts"
  max_records: 1000

gateway:
  addr: ":8080"
  strategy: "round_robin"
  optimization:
    enabled: true
    interval_seconds: 3600
```

## Environment Variables

The config manager (`internal/config/manager.go`) overlays the following environment variables on top of `config.yaml`. Provider keys are checked in order — the `ROUTE_SWITCH_*` form wins over the standard form, which wins over whatever is in the file.

| Variable | Description |
|----------|-------------|
| `ROUTE_SWITCH_<PROVIDER>_API_KEY` | Provider-scoped override, e.g. `ROUTE_SWITCH_OPENAI_API_KEY` |
| `OPENAI_API_KEY` | Standard OpenAI key fallback |
| `ANTHROPIC_API_KEY` | Standard Anthropic key fallback |
| `GOOGLE_API_KEY` / `GEMINI_API_KEY` | Google / Gemini key fallback |
| `COHERE_API_KEY` | Cohere key fallback |
| `MISTRAL_API_KEY` | Mistral key fallback |
| `GROQ_API_KEY` | Groq key fallback |
| `ROUTE_SWITCH_ANALYTICS_PATH` | Override DuckDB analytics file path |
| `ROUTE_SWITCH_DATASET_PATH` | Override dataset base path |

This matches the [`env_only`](https://github.com/goodput-dev/route-switch/blob/main/internal/config/manager.go) secrets posture: nothing is read from a keyring or encrypted file.

## Makefile Targets

The repository ships a `Makefile` for common workflows:

| Target | Description |
|--------|-------------|
| `make build` | `go build -o route-switch` |
| `make test` | `go test ./...` |
| `make test-coverage` | `go test -cover ./...` |
| `make example` | Run `./example.sh` |
| `make clean` | Remove the binary |
| `make deps` | `go mod tidy` |
| `make run` | Build then run the binary |

## Directory Structure

After installation, Route-Switch expects the following structure:

```
project/
├── route-switch          # Binary
├── config.yaml           # Configuration
└── data/
    └── prompts/          # Per-prompt datasets
```

The `data/prompts/` directory is created automatically when you first use Route-Switch.

## Next Steps

Once installed, proceed to the [Quick Start](quickstart.md) guide to run your first optimization.
