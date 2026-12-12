# syntax=docker/dockerfile:1
# route-switch needs cgo (DuckDB), so build and run on glibc (Debian).
FROM golang:1.24-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=1 go build -trimpath \
      -ldflags "-s -w -X github.com/goodput-dev/route-switch/internal/cli.version=${VERSION}" \
      -o /out/route-switch .

FROM debian:bookworm-slim
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates \
 && rm -rf /var/lib/apt/lists/* \
 && useradd --create-home --uid 10001 route-switch \
 && mkdir -p /data && chown route-switch /data
COPY --from=build /out/route-switch /usr/local/bin/route-switch
USER route-switch
# Runtime data (data/prompts, data/analytics) is written relative to /data.
WORKDIR /data
EXPOSE 8080
ENTRYPOINT ["route-switch"]
CMD ["--help"]
