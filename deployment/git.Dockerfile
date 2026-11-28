# syntax=docker/dockerfile:1
#
# git: the smart-HTTP git server (cmd/git). It runs `git http-backend` (package
# git-daemon) and git plumbing, and git runs this same binary as its hooks
# (`git hook <name>`). Repositories live in /var/lib/katalog/git (a volume).
# COPY-only: deployment/build.sh compiles deployment/out/bin/git.
#
#   docker build -f deployment/git.Dockerfile deployment/out
FROM alpine:3.22
RUN apk add --no-cache ca-certificates git git-daemon \
 && adduser -D -u 1000 katalog \
 && mkdir -p /var/lib/katalog/git \
 && chown katalog:katalog /var/lib/katalog/git
COPY bin/git /usr/local/bin/katalog-git
ENV KATALOG_LISTEN_ADDR=:8082 \
    KATALOG_GIT_REPO_ROOT=/var/lib/katalog/git \
    HOME=/tmp
USER katalog
EXPOSE 8082
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s CMD wget -qO- http://127.0.0.1:8082/readyz >/dev/null || exit 1
ENTRYPOINT ["/usr/local/bin/katalog-git"]
