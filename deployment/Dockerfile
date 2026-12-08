# syntax=docker/dockerfile:1
#
# Every production image, one file, one target each: api, mcp, git, relay, web.
# deployment/build.sh builds them (`docker build --target <name>`); CI calls that script.
#
#   docker build -f deployment/Dockerfile --target api --build-arg VERSION=dev .
#
# Build context: the repository root, narrowed to backend/, frontend/, the documentation
# (docs/site, docs/learn, docs/write, docs/about) and deployment/web/ by Dockerfile.dockerignore
# next to this file.
#
# Stages:
#   gobuild   compiles api, mcp, git and relay (static, linux/amd64) and the CLI for the four
#             installer platforms, stamped with VERSION, plus SHA256SUMS and `current`.
#             The four Go targets share it, so BuildKit compiles once per build.
#   webbuild  builds both Angular apps.
#   docsbuild builds the documentation site (docs/site, Astro) with its link check; it reads the
#             design tokens from frontend/projects/shared/src/styles.
#   api/mcp/git/relay/web   minimal runtime images that only COPY from those stages.

FROM golang:1.26-alpine AS gobuild
ARG VERSION=dev
ENV CGO_ENABLED=0 GOFLAGS=-buildvcs=false GOTOOLCHAIN=local
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN --mount=type=cache,target=/root/go/pkg/mod go mod download
COPY backend/ ./
RUN --mount=type=cache,target=/root/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build <<'EOF'
set -eu
for c in api mcp git relay; do
	GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o "/out/bin/$c" "./cmd/$c"
done
dl=/out/downloads/katalog
mkdir -p "$dl/$VERSION"
for os in linux darwin; do
	for arch in amd64 arm64; do
		GOOS=$os GOARCH=$arch go build -trimpath \
			-ldflags="-s -w -X gitlab.rand0m.me/share/katalog/backend/internal/cli.version=$VERSION" \
			-o "$dl/$VERSION/katalog-$os-$arch" ./cmd/katalog
	done
done
(cd "$dl/$VERSION" && sha256sum katalog-* >SHA256SUMS)
echo "$VERSION" >"$dl/current"
EOF

FROM node:24-bookworm-slim AS webbuild
ENV NG_CLI_ANALYTICS=false
WORKDIR /src
COPY frontend/package.json frontend/package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci --no-audit --no-fund
COPY frontend/ ./
RUN node_modules/.bin/ng build www \
 && node_modules/.bin/ng build admin

# The paths match the repository's, so the site's relative imports (../../../../frontend/…, ../learn)
# resolve as in a checkout.
FROM node:24-bookworm-slim AS docsbuild
ENV ASTRO_TELEMETRY_DISABLED=1
WORKDIR /src/docs/site
COPY docs/site/package.json docs/site/package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci --no-audit --no-fund
COPY frontend/projects/shared/src/styles/ /src/frontend/projects/shared/src/styles/
COPY docs/learn/ /src/docs/learn/
COPY docs/write/ /src/docs/write/
COPY docs/about/ /src/docs/about/
COPY docs/site/ ./
RUN node_modules/.bin/astro build

# api: the HTTP api. It also serves the CLI build of the same source: /install.sh and /downloads/.
FROM alpine:3.22 AS api
RUN apk add --no-cache ca-certificates tzdata \
 && adduser -D -u 1000 katalog
COPY --from=gobuild /out/bin/api /usr/local/bin/api
COPY --from=gobuild /out/downloads/ /usr/share/katalog/downloads/
ENV KATALOG_DOWNLOADS_DIR=/usr/share/katalog/downloads \
    KATALOG_LISTEN_ADDR=:8080
USER katalog
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=30s CMD wget -qO- http://127.0.0.1:8080/readyz >/dev/null || exit 1
ENTRYPOINT ["/usr/local/bin/api"]

# mcp: the MCP server. Reaches data only through the api.
FROM alpine:3.22 AS mcp
RUN apk add --no-cache ca-certificates \
 && adduser -D -u 1000 katalog
COPY --from=gobuild /out/bin/mcp /usr/local/bin/mcp
ENV KATALOG_LISTEN_ADDR=:8081
USER katalog
EXPOSE 8081
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s CMD wget -qO- http://127.0.0.1:8081/readyz >/dev/null || exit 1
ENTRYPOINT ["/usr/local/bin/mcp"]

# git: the smart-HTTP git server. It runs `git http-backend` (package git-daemon) and git
# plumbing, and git runs this same binary as its hooks (`git hook <name>`).
# Repositories live in /var/lib/katalog/git (a volume).
FROM alpine:3.22 AS git
RUN apk add --no-cache ca-certificates git git-daemon \
 && adduser -D -u 1000 katalog \
 && mkdir -p /var/lib/katalog/git \
 && chown katalog:katalog /var/lib/katalog/git
COPY --from=gobuild /out/bin/git /usr/local/bin/katalog-git
ENV KATALOG_LISTEN_ADDR=:8082 \
    KATALOG_GIT_REPO_ROOT=/var/lib/katalog/git \
    HOME=/tmp
USER katalog
EXPOSE 8082
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s CMD wget -qO- http://127.0.0.1:8082/readyz >/dev/null || exit 1
ENTRYPOINT ["/usr/local/bin/katalog-git"]

# relay: the browser workbench's network relay (Wisp tunnels, egress policy, auth bridge).
# Reaches Katalog only through the api; no database credentials, no internal secret.
FROM alpine:3.22 AS relay
RUN apk add --no-cache ca-certificates \
 && adduser -D -u 1000 katalog
COPY --from=gobuild /out/bin/relay /usr/local/bin/relay
ENV KATALOG_LISTEN_ADDR=:8083
USER katalog
EXPOSE 8083
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s CMD wget -qO- http://127.0.0.1:8083/readyz >/dev/null || exit 1
ENTRYPOINT ["/usr/local/bin/relay"]

# web: both Angular apps, served by nginx as static files with SPA fallback, and the documentation.
#   /          the public app (www)
#   /admin/    the admin app (base href /admin/, set in angular.json)
#   /docs/     the documentation site (static pages, no fallback)
FROM nginxinc/nginx-unprivileged:1.29-alpine AS web
COPY deployment/web/nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=webbuild /src/dist/www/browser/ /usr/share/nginx/html/
COPY --from=webbuild /src/dist/admin/browser/ /usr/share/nginx/admin/
COPY --from=docsbuild /src/docs/site/dist/ /usr/share/nginx/docs/
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s CMD wget -qO- http://127.0.0.1:8080/healthz >/dev/null || exit 1
