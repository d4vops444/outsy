# Image of the API (cmd/api). Build context: backend/ (docker build backend). ADR 0006.
# Keep the golang tag and digest equal to .github/workflows/ci.yml, README.md and CLAUDE.md.
FROM golang:1.27.5@sha256:69a66737734b5ce5a8fd0d5f4a6f2cfa052d4c5771d9617947b0603680551deb AS build
WORKDIR /src
COPY go.mod go.sum ./
COPY cmd/api cmd/api
COPY internal internal

# The cache mounts live in the builder, not in a layer. No "go mod download" step: the
# build fetches only what cmd/api imports, not the modules of the tests.
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    set -eu; \
    want="go$(go list -m -f '{{.GoVersion}}')"; \
    have="$(go env GOVERSION)"; \
    if [ "$have" != "$want" ]; then \
        echo "Go version mismatch: the image has $have, go.mod wants $want. Update the FROM line." >&2; \
        exit 1; \
    fi; \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api

# Only the binary: no shell, no package manager, no migrations. The healthcheck is the
# binary itself (api -healthcheck), set in the compose file, not here.
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
COPY --from=build /out/api /api
USER 65532:65532
ENTRYPOINT ["/api"]
