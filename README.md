<div align="center">

# route-switch

**Route LLM traffic across prompt and model combinations, and let the prompts improve themselves.**

[![CI](https://github.com/goodput-dev/route-switch/actions/workflows/ci.yml/badge.svg)](https://github.com/goodput-dev/route-switch/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](https://github.com/goodput-dev/route-switch/blob/main/LICENSE)
[![Go 1.26+](https://img.shields.io/badge/go-1.26%2B-00ADD8?logo=go&logoColor=white)](https://github.com/goodput-dev/route-switch/blob/main/go.mod)
[![Docs](https://img.shields.io/badge/docs-route--switch-informational)](https://github.com/goodput-dev/route-switch/tree/main/documentation/docs)

[Website](https://route-switch.goodput.dev) · [Docs](https://route-switch.goodput.dev/docs/) · [Quickstart](#quickstart-in-60-seconds) · [Part of Goodput OSS](#how-it-fits)

</div>

<p align="center">
  <img src="docs/assets/gateway.png" alt="route-switch gateway starting with two prompt+model combinations, then answering two OpenAI-style chat requests that are routed round-robin to gpt-3.5-turbo and gpt-4" width="900">
</p>

route-switch is a single Go binary that sits in front of your LLM providers. You describe each
**combination** (a prompt, a model and a provider) in YAML; the gateway serves them behind an
OpenAI-style `/v1/chat/completions` endpoint, spreads traffic with a load-balancing strategy, records
every call to a per-template SQLite dataset and a DuckDB analytics store, and re-optimises prompts with
MIPROv2 using that recorded traffic.

## Why route-switch

- **Swap prompts and models without touching app code.** Clients call one endpoint; which prompt and model answer is decided by config, a pinned `template_id`, or the load balancer.
- **Improve prompts from real traffic.** MIPROv2 (instruction candidates, bootstrapped demos, Bayesian search via goptuna) runs from the CLI, at gateway startup, and on a schedule.
- **Know which combination is earning its keep.** Per-prompt request counts, success rate, latency and cost come out of DuckDB over plain HTTP.
- **Demote a failing combination automatically.** When a combination's success rate drops below a threshold its weight is halved and its fallbacks are promoted.
- **Move a tuned prompt between environments.** Export a template, its dataset and an analytics snapshot as one package, and import it elsewhere.

## Install

```bash
# Prebuilt binary (Linux glibc / macOS, amd64 / arm64), sha256-checked, into ~/.local/bin
curl -fsSL https://raw.githubusercontent.com/goodput-dev/route-switch/main/install.sh | sh

# Or with Go 1.26+ and a C toolchain (DuckDB needs cgo)
go install github.com/goodput-dev/route-switch@latest

# Or Docker
docker run --rm ghcr.io/goodput-dev/route-switch:latest --help
```

## Quickstart in 60 seconds

The demo config uses route-switch's built-in `mock` provider, so no API keys are needed.

```bash
git clone https://github.com/goodput-dev/route-switch.git
cd route-switch
go build -o route-switch .

# Start the gateway with two combinations (gpt-4 and gpt-3.5-turbo, round-robin)
./route-switch --config scripts/screenshots/demo.yaml --provider mock --gateway --addr 127.0.0.1:8080
```

In a second terminal:

```bash
# Send an OpenAI-style request; the gateway picks the combination
curl -s localhost:8080/v1/chat/completions \
  -d '{"messages":[{"role":"user","content":"Where is my order?"}]}'

# Pin a request to one combination's template
curl -s localhost:8080/v1/chat/completions \
  -d '{"messages":[{"role":"user","content":"Hi"}],"metadata":{"template_id":"support-reply"}}'

# See what each combination has done so far
curl -s localhost:8080/status
curl -s localhost:8080/v1/system/analytics
```

The mock provider answers by echoing the prompt it received (`Response from gpt-4 to prompt: SYSTEM: …`),
which makes it easy to see which combination and which system prompt served each request.
Runtime data goes to `./data/` (SQLite datasets and the DuckDB file).

<p align="center">
  <img src="docs/assets/analytics.png" alt="Analytics endpoints after 20 requests: system totals, per-combination request counts and success rates, and per-template stats from DuckDB" width="900">
</p>

### Optimise a prompt

Register a template, then run MIPROv2 on it:

```bash
./route-switch template register --config scripts/screenshots/demo.yaml \
  --template-id ticket-summary --name "Ticket summary" \
  --prompt-text "Summarise the ticket from {customer_name} about {issue} in one sentence." \
  --variables customer_name,issue --default-model gpt-4 --default-provider mock

./route-switch --config scripts/screenshots/demo.yaml --template-id ticket-summary --optimize-prompt
```

<p align="center">
  <img src="docs/assets/optimize.png" alt="route-switch registering a template and running --optimize-prompt: six Bayesian trials, then the selected prompt, model and estimated cost" width="900">
</p>

With the mock provider the "optimised" instruction is just the echo of the optimiser's own meta-prompt;
against a real model it is the best instruction candidate found. Use `--find-best-model` instead of
`--optimize-prompt` to search across every model configured for the provider.

### Use a real provider

Put the provider in your config and give each combination that provider's name. The key can come from the
config or from the environment (`OPENAI_API_KEY`, `ANTHROPIC_API_KEY`, or `ROUTE_SWITCH_<PROVIDER>_API_KEY`):

```yaml
model_providers:
  openai:
    models: ["gpt-4o-mini", "gpt-4o"]

gateway:
  strategy: "performance_based"
  combinations:
    - id: "support"
      template_id: "support-reply"
      prompt: "You are a support agent. Answer in two sentences."
      model: "gpt-4o-mini"
      provider: "openai"
      weight: 10
      enabled: true
```

```bash
export OPENAI_API_KEY=sk-...
./route-switch --config config.yaml --provider openai --gateway --addr :8080
```

One gateway process serves one provider alias (the `--provider` flag), and combinations need a `weight`
above zero to be selected. See [`example-config.yaml`](example-config.yaml) for every section.

### Use any OpenAI-compatible server (simllm, vLLM, a local proxy)

Give the provider a `base_url` and route-switch calls `<base_url>/chat/completions` directly. For example,
against [simllm](https://github.com/goodput-dev/simllm) for offline tests:

```yaml
model_providers:
  simllm:
    base_url: "http://127.0.0.1:8080/v1"
    models: ["gpt-4o-mini", "gpt-4o"]
```

```bash
./route-switch --config config.yaml --provider simllm --gateway --addr :8081
```

## Features

| Area | What you get |
|---|---|
| **Gateway** | `POST /v1/chat/completions` (OpenAI request/response shape, `stream: true` as SSE); `{var}` substitution from a `variables` object; route by `metadata.combination_id`, `metadata.template_id` or `model`; per-request `metadata.model` / `metadata.provider` overrides |
| **Load balancing** | `round_robin`, `random`, `weighted_round_robin`, `least_connections`, `performance_based` |
| **Fallbacks** | Per-combination `fallbacks`; below `gateway.fallback_threshold` success rate (after 10 requests) the combination's weight is halved and its fallbacks gain weight |
| **Prompt optimisation** | MIPROv2 with goptuna Bayesian search: `--optimize-prompt`, `--find-best-model`, at gateway startup for combinations not marked `optimized: true`, and in the background on `gateway.optimization.interval_seconds` |
| **Evaluation** | `similarity` (default), `keyword`, `exact`; set in config, per template, or with `--evaluation-strategy` |
| **Providers** | Built-in `mock`, plus OpenAI, Anthropic, Google, Cohere, Mistral, Hugging Face and Ollama through [gollm](https://github.com/teilomillet/gollm); per-provider `rate_limit` (requests per minute) |
| **Prompt registry** | `template register` / `template list`; manifests under `dataset.base_path`; use a template's prompt, model and provider with `--template-id` |
| **Datasets** | Every gateway and optimiser call stored in a per-template SQLite file (`data/prompts/<template>.db`), capped by `dataset.max_records` |
| **Analytics** | DuckDB store (`analytics.path`); `GET /status`, `GET /v1/system/analytics`, `GET /v1/prompts/{id}/stats`, `GET /health`, `GET /health/storage` |
| **Packages** | `package export` (manifest, dataset, recent logs as JSONL, optional DuckDB snapshot) and `package import` |
| **Cost** | Per-call cost estimates from LiteLLM's public pricing table, with a fallback per-token estimate |

### Known limitations

- The gateway flattens the chat messages into one `ROLE: content` prompt and sends it to the provider as a
  single user message; `stream: true` replays the finished answer as SSE rather than streaming upstream tokens.
- The token counts the gateway reports are estimates (about four characters per token).

## How it fits

route-switch is part of the Goodput open-source toolkit.

| tool | what it does |
|---|---|
| **[ultrallm](https://github.com/goodput-dev/ultrallm)** | Run every LLM provider behind one gateway your security team will approve: OpenAI-compatible, virtual keys, budgets, caching, guardrails, tamper-evident audit and signed builds. |
| **[LMStore](https://github.com/goodput-dev/lmstore)** | See what your models actually did: store every trace over OTLP and query it with **LMQL**, a query language built for LLM traces. |
| **[simllm](https://github.com/goodput-dev/simllm)** | Test your LLM stack without paying for tokens: a synthetic provider with realistic streaming, latency, refusals and errors, fully offline. |
| **[lmdistill](https://github.com/goodput-dev/lmdistill)** | Research automated distillation end to end: find the workloads worth distilling, generate data from a teacher, train a student and check it before it ships. |
| **route-switch** (this repo) | Route across providers and let prompts improve themselves: an OpenAI-compatible router with MIPROv2 prompt optimisation and per-route analytics. |
| **[goodput](https://goodput.dev)** CLI | Goodput's outcome router: point any OpenAI SDK at it and every request is routed by what actually got the job done. |

route-switch works at the prompt layer: it decides which prompt and model answer a request and tunes the
prompt from recorded traffic, while ultrallm handles provider access, keys and policy, and LMStore keeps
the traces.

## Docs and configuration

- [Installation](documentation/docs/getting-started/installation.md) and [quickstart](documentation/docs/getting-started/quickstart.md)
- [Gateway](documentation/docs/user-guide/gateway.md), [templates](documentation/docs/user-guide/templates.md), [optimisation](documentation/docs/user-guide/optimization.md) and [packages](documentation/docs/user-guide/packages.md)
- Reference: [configuration](documentation/docs/reference/configuration.md), [CLI](documentation/docs/reference/cli.md), [HTTP API](documentation/docs/reference/api.md), [architecture](documentation/docs/architecture.md)

Build the docs site locally with `pip install -r documentation/requirements.txt && mkdocs serve -f documentation/mkdocs.yml`.

## Contributing

Issues and pull requests are welcome. Before opening a PR:

```bash
gofmt -l .          # must print nothing
go vet ./...
go test ./...
```

To regenerate the screenshots in `docs/assets/` (offline; needs `jq` and a headless Chromium), run
`scripts/screenshots/run.sh`.

### Releasing

Add the changes to `CHANGELOG.md` under a new `## [X.Y.Z] - YYYY-MM-DD` section, merge to `main`, then tag and push:
`git tag vX.Y.Z && git push origin vX.Y.Z`. The release workflow uses that section as the release notes; if it is missing,
the GitHub release is not created.

## Security

Please report vulnerabilities privately through
[GitHub security advisories](https://github.com/goodput-dev/route-switch/security/advisories/new) rather than in a public issue.

## Licence

MIT, © Goodput. See [LICENSE](LICENSE).
