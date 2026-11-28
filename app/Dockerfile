# syntax=docker/dockerfile:1

# ---- Stage 1: build a static Go binary ----
# Base images are pinned by digest (a tag can be moved; a digest can't).
# Dependabot opens a PR when a new digest is published.
FROM golang:1.27.4@sha256:5f1b98fa02fe396ebce2a0227a0e08309e11792915b9dd2e1f71053d7e7e6666 AS build
WORKDIR /src
# Download modules first so this layer is cached when only code changes.
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
# CGO_ENABLED=0 -> fully static binary (no libc needed at runtime).
# -trimpath and -ldflags "-s -w" -> reproducible, smaller binary.
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o /out/nodes-api .

# ---- Stage 2: minimal runtime image ----
# distroless/static: no shell, no package manager; "nonroot" runs as UID 65532.
FROM gcr.io/distroless/static:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
COPY --from=build /out/nodes-api /nodes-api
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/nodes-api"]
