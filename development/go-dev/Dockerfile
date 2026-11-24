# The development image every Go service runs in: Go with air baked in, so a
# service starts by compiling itself and nobody's toolchain drifts. gcc and
# musl-dev are for `go test -race`, which needs cgo. git-daemon carries
# `git http-backend`, which the git service runs.
# Built locally by development/dev (tag in KATALOG_GO_DEV_IMAGE there); bump
# the tag when this file changes so the next `dev up` rebuilds it.
FROM golang:1.26-alpine
RUN apk add --no-cache git git-daemon gcc musl-dev \
 && GOBIN=/usr/local/bin go install github.com/air-verse/air@v1.67.4 \
 && rm -rf /root/go /root/.cache
