# syntax=docker/dockerfile:1
#
# api: the HTTP api (cmd/api). COPY-only: deployment/build.sh compiles the static
# binary into deployment/out/bin/api and the CLI builds into
# deployment/out/downloads/, which is this image's build context.
#
#   docker build -f deployment/api.Dockerfile deployment/out
FROM alpine:3.22
RUN apk add --no-cache ca-certificates tzdata \
 && adduser -D -u 1000 katalog
COPY bin/api /usr/local/bin/api
# The CLI build of the same commit: /install.sh and /downloads/ serve it.
COPY downloads/ /usr/share/katalog/downloads/
ENV KATALOG_DOWNLOADS_DIR=/usr/share/katalog/downloads \
    KATALOG_LISTEN_ADDR=:8080
USER katalog
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=30s CMD wget -qO- http://127.0.0.1:8080/readyz >/dev/null || exit 1
ENTRYPOINT ["/usr/local/bin/api"]
