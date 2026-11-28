# syntax=docker/dockerfile:1
#
# mcp: the MCP server (cmd/mcp). Reaches data only through the api. COPY-only:
# deployment/build.sh compiles deployment/out/bin/mcp.
#
#   docker build -f deployment/mcp.Dockerfile deployment/out
FROM alpine:3.22
RUN apk add --no-cache ca-certificates \
 && adduser -D -u 1000 katalog
COPY bin/mcp /usr/local/bin/mcp
ENV KATALOG_LISTEN_ADDR=:8081
USER katalog
EXPOSE 8081
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s CMD wget -qO- http://127.0.0.1:8081/readyz >/dev/null || exit 1
ENTRYPOINT ["/usr/local/bin/mcp"]
