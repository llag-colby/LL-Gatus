# syntax=docker/dockerfile:1
# Three steps: build the pages, build the server with the pages inside it, and
# copy that one file into an empty image.

FROM node:22-slim AS web
WORKDIR /ops/web
COPY web/package.json web/package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci --no-audit --no-fund
COPY web/ ./
# Type-checks, then writes to /ops/server/dist.
RUN npm run build

FROM golang:1.26-alpine AS server
WORKDIR /ops/server
COPY server/ ./
COPY --from=web /ops/server/dist ./dist
ARG VERSION=dev
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.Version=${VERSION}" -o /opsd .

FROM scratch
COPY --from=server /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=server /opsd /opsd
USER 65532:65532
EXPOSE 8090
HEALTHCHECK --interval=15s --timeout=4s --start-period=10s CMD ["/opsd", "health"]
ENTRYPOINT ["/opsd"]
