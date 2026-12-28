# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Changed

- The gateway logs one structured line per chat completion.
- The gateway uses `gateway.addr` from the config when `--addr` is not given.
- The gateway's write timeout is now longer than the upstream timeout, so slow upstream answers are no longer cut off (#41).
- Go 1.26 or newer is required.

### Security

- Updated `golang.org/x/crypto`, `golang.org/x/net`, `golang.org/x/text`, `klauspost/compress` and `buger/jsonparser` to fixed versions.

## [0.1.1] - 2026-12-12

### Fixed

- Release publishing downloads only the binary artifacts (#7).

## [0.1.0] - 2026-12-12

### Added

- OpenAI-compatible gateway (`POST /v1/chat/completions`, including `stream: true`) that routes by combination, template or model, with load balancing and fallbacks.
- MIPROv2 prompt optimisation, a prompt registry, per-template datasets and DuckDB analytics.
- Prebuilt binaries for Linux and macOS (amd64 and arm64) with SHA-256 checksums, `install.sh`, and a Docker image at `ghcr.io/goodput-dev/route-switch`.
- Providers' `base_url` setting is honoured.

### Fixed

- `--config` works with every subcommand.

[Unreleased]: https://github.com/goodput-dev/route-switch/compare/v0.1.1...HEAD
[0.1.1]: https://github.com/goodput-dev/route-switch/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/goodput-dev/route-switch/tree/v0.1.0
