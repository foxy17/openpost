# Runs workflow Python scripts away from OpenPost. See apps/docs, Workflows.
FROM docker.io/library/golang:1.27.5-alpine@sha256:116c17d8c68fa18fe4d06e6701246279c4640780f2b45d91282fa33b3bc8e3b1 AS builder

WORKDIR /app
COPY apps/server/go.mod apps/server/go.sum ./
RUN go mod download
COPY apps/server/ ./
RUN CGO_ENABLED=0 go build -buildvcs=false -trimpath -ldflags="-s -w" -o /openpost-python-runner ./cmd/openpost-python-runner

FROM docker.io/library/python:3.12-slim@sha256:df5f432ededef71dda688441d1e57f631b2427541ac6cce5cf65da41745d3f76 AS runtime

LABEL org.opencontainers.image.title="OpenPost Python runner" \
      org.opencontainers.image.source="https://github.com/foxy17/openpost"

COPY --from=builder /openpost-python-runner /usr/local/bin/openpost-python-runner
RUN mkdir -p /packages /work /run/openpost-python

ENTRYPOINT ["/usr/local/bin/openpost-python-runner"]
CMD ["serve"]
