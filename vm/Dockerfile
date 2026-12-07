# syntax=docker/dockerfile:1
#
# The workbench VM images: erofs disk images for unkernel (aarch64 Linux in the
# browser), not container images. vm/build.sh drives it; read vm/README.md.
#
#   docker build -f vm/Dockerfile --target out --output type=local,dest=vm/out/VERSION \
#     --build-arg VERSION=... (+ every pin of vm/pins.sh) .
#
# Context: the repository root, narrowed by Dockerfile.dockerignore to backend/,
# vm/ and the example kata.
#
# Stages (all native to the build host except go-warm):
#   erofs        Fedora with erofs-utils built with zstd (Alpine's lacks it)
#   upstream     unkernel's released alpine.erofs (pinned, sha256-checked), unpacked to a tar
#   gobuild      katalog (the CLI) and gopls, cross-compiled for linux/arm64
#   base         the base root: upstream + apk packages installed for aarch64 without
#                emulation (apk --arch) + Claude Code + katalog + vm/base/rootfs
#   go-layer     the Go toolchain + gopls
#   go-warm      linux/arm64 (QEMU binfmt on the build host): fills the go layer's
#                build cache; WARM=0 skips it (empty cache)
#   node-layer   Node.js (musl build), npm with its global prefix in ~/.local
#   pack         mkfs.erofs for each, the unkernel distro header, index.json
#   out          the files only (for --output)

ARG ALPINE_IMAGE=alpine:3.24
ARG FEDORA_IMAGE=fedora:45
ARG GO_IMAGE=golang:1.27.4-alpine

FROM ${FEDORA_IMAGE} AS erofs
RUN dnf -y -q install erofs-utils tar && dnf -y -q clean all

FROM erofs AS upstream
ARG UNKERNEL_VERSION
ARG UNKERNEL_ALPINE_SHA256
RUN set -eu; \
	curl -fsSL -o /alpine.erofs "https://github.com/pithings/unkernel/releases/download/v${UNKERNEL_VERSION}/alpine.erofs"; \
	echo "${UNKERNEL_ALPINE_SHA256}  /alpine.erofs" | sha256sum -c -; \
	mkdir /tree; fsck.erofs --extract=/tree /alpine.erofs; \
	tar -C /tree --numeric-owner -cf /upstream.tar .

FROM ${GO_IMAGE} AS gobuild
ARG VERSION
ARG GOPLS_VERSION
ENV CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOFLAGS=-buildvcs=false GOTOOLCHAIN=local
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY backend/ ./
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
	go build -trimpath -ldflags="-s -w -X gitlab.rand0m.me/share/katalog/backend/internal/cli.version=${VERSION}" \
		-o /out/katalog ./cmd/katalog \
	&& GOBIN= go install -trimpath -ldflags="-s -w" "golang.org/x/tools/gopls@${GOPLS_VERSION}" \
	&& cp /go/bin/linux_arm64/gopls /out/gopls

FROM ${ALPINE_IMAGE} AS base
ARG VERSION
ARG ALPINE_BRANCH
ARG CLAUDE_VERSION
ARG CLAUDE_SHA256
RUN apk add --no-cache tar zstd curl
COPY --from=upstream /upstream.tar /
# Packages for aarch64, installed from this x86-64 container: apk --arch, no
# emulation. --no-scripts: none of these needs its install script in this image
# except bash's /etc/shells entry, added below; the build fails if a package with
# other scripts is added (see the check).
ENV PACKAGES="bash ca-certificates-bundle curl git less libgcc libstdc++ make nano ripgrep"
RUN set -eu; \
	mkdir /tree; tar -C /tree --numeric-owner -xpf /upstream.tar; rm /upstream.tar; \
	repo=https://dl-cdn.alpinelinux.org/alpine/${ALPINE_BRANCH}; \
	scripts() { tar -tzf /tree/lib/apk/db/scripts.tar.gz | sed 's/-[0-9].*//' | sort -u; }; \
	scripts > /scripts.before; \
	apk --root /tree --arch aarch64 --no-scripts --no-cache -X "$repo/main" -X "$repo/community" add $PACKAGES; \
	scripts | comm -13 /scripts.before - > /scripts.new; \
	if grep -vx bash /scripts.new; then echo "new packages with install scripts not handled here" >&2; exit 1; fi; \
	grep -qx /bin/bash /tree/etc/shells || echo /bin/bash >> /tree/etc/shells; \
	rm -rf /tree/var/cache/apk/* /tree/var/log/apk.log
# Claude Code: the native build for musl, checked against the release manifest's checksum.
RUN set -eu; \
	mkdir -p /tree/usr/local/lib/claude; \
	curl -fsSL "https://downloads.claude.ai/claude-code-releases/${CLAUDE_VERSION}/linux-arm64-musl/claude.zst" \
		| zstd -dcq > /tree/usr/local/lib/claude/claude; \
	echo "${CLAUDE_SHA256}  /tree/usr/local/lib/claude/claude" | sha256sum -c -; \
	chmod 755 /tree/usr/local/lib/claude/claude
COPY --from=gobuild /out/katalog /tree/usr/local/bin/katalog
COPY vm/base/rootfs/ /tree/
RUN set -eu; \
	# No distro name: unkernel then keeps no root changes on the data disk; only
	# /home/user persists (katalog-home; workbench-images design.md Decision 2).
	rm -f /tree/usr/lib/kw-distro; \
	echo "katalog-base-${VERSION}" > /tree/usr/lib/kw-image; \
	# Home and layers before the terminal server and the console shell start.
	sed -i 's|^::sysinit:/etc/kw-binfmt.sh$|&\n::sysinit:/usr/local/sbin/katalog-home\n::sysinit:/usr/local/sbin/katalog-layers|' /tree/etc/inittab; \
	grep -q katalog-home /tree/etc/inittab; grep -q katalog-layers /tree/etc/inittab; \
	install -d -o 1000 -g 1000 /tree/work; \
	# katalog-home makes a new home from /etc/skel (Alpine's image has none).
	mkdir -p /tree/etc/skel; \
	mkdir -p /tree/opt/katalog /tree/var/cache/katalog; \
	printf 'name=base\nversion=%s\nclaude=%s\n' "${VERSION}" "${CLAUDE_VERSION}" > /tree/etc/katalog-image; \
	tar -C /tree --numeric-owner --sort=name --mtime=@0 -cf /base.tar .

FROM ${ALPINE_IMAGE} AS go-layer
ARG VERSION
ARG GO_VERSION
ARG GO_SHA256
RUN apk add --no-cache curl tar
RUN set -eu; \
	curl -fsSL -o /go.tgz "https://go.dev/dl/go${GO_VERSION}.linux-arm64.tar.gz"; \
	echo "${GO_SHA256}  /go.tgz" | sha256sum -c -; \
	mkdir -p /layer; tar -C /layer -xzf /go.tgz; rm /go.tgz; \
	# Not needed to build or test user code: docs, the Go project's own tests,
	# test data of the standard library and commands, wasm support files.
	rm -rf /layer/go/api /layer/go/doc /layer/go/test /layer/go/misc /layer/go/lib/wasm; \
	find /layer/go/src -type d -name testdata -prune -exec rm -rf {} +; \
	# Never download another toolchain (GOTOOLCHAIN=auto would, on a newer go line).
	sed -i 's/^GOTOOLCHAIN=.*/GOTOOLCHAIN=local/' /layer/go/go.env; \
	grep -qx GOTOOLCHAIN=local /layer/go/go.env
COPY --from=gobuild /out/gopls /layer/bin/gopls
COPY vm/layers/go/bin/ /layer/bin/
RUN set -eu; \
	ln -s ../go/bin/gofmt /layer/bin/gofmt; \
	printf 'name=go\nversion=%s\ngo=%s\n' "${VERSION}" "${GO_VERSION}" > /layer/.katalog-layer; \
	mkdir -p /layer/cache/go-build; \
	printf 'go-build\n' > /layer/cache/LIST

# Fill the build cache by running the layer as the workbench does: mounted at
# /opt/katalog/go, as uid 1000, on aarch64 (QEMU user emulation; same binaries,
# same paths, so the same cache keys as in unkernel).
FROM --platform=linux/arm64 ${ALPINE_IMAGE} AS go-warm
ARG WARM=1
COPY --from=go-layer /layer/ /opt/katalog/go/
COPY vm/layers/go/warm/ /warm/warm/
COPY examples/katas/go-worker-pool/ /warm/kata/
RUN set -eu; \
	adduser -D -u 1000 user; chown -R 1000:1000 /warm /opt/katalog/go/cache; \
	ln -s /opt/katalog/go/bin/go /opt/katalog/go/bin/gopls /usr/local/bin/; \
	mkdir -p /var/cache/katalog; \
	ln -sfn /opt/katalog/go/cache/go-build /var/cache/katalog/go-build; \
	if [ "${WARM}" = 1 ]; then \
		su user -s /bin/sh -c 'set -eu; export HOME=/home/user GOFLAGS=-buildvcs=false; \
			for m in /warm/warm /warm/kata; do cd $m; go vet ./...; go test -count=1 ./... >/dev/null; done; \
			go version; du -sh /var/cache/katalog/go-build/'; \
	fi; \
	# Each action entry (*-a) ends with the time it was written: a fixed one (2100,
	# same width) for reproducible bytes; go reads it only to expire test results.
	find /opt/katalog/go/cache/go-build -name '*-a' -exec sed -i 's/ [ 0-9]\{20\}$/  4102444800000000000/' {} +; \
	# trim.txt: the time of go's last cache trim; a fixed value here for reproducible
	# bytes. katalog-layers writes the boot time over it: go trims (stats every entry,
	# 13 s) when the last trim is a day old or more than an hour in the future.
	printf 4102444800 > /opt/katalog/go/cache/go-build/trim.txt; chown 1000:1000 /opt/katalog/go/cache/go-build/trim.txt; \
	# Entries far in the future: go then never touches them (a touch would copy the
	# file up into the overlay), and its trim never deletes them.
	find /opt/katalog/go/cache -exec touch -h -d '2100-01-01 00:00:00' {} +

FROM ${ALPINE_IMAGE} AS go-pack
RUN apk add --no-cache tar
COPY --from=go-layer /layer/ /layer/
COPY --from=go-warm /opt/katalog/go/cache/ /cache/
RUN set -eu; rm -rf /layer/cache; \
	find /layer -exec touch -h -d "1970-01-01 00:00:00" {} +; mv /cache /layer/cache; \
	tar -C /layer --numeric-owner --sort=name -cf /go.tar .

FROM ${ALPINE_IMAGE} AS node-layer
ARG VERSION
ARG NODE_VERSION
ARG NODE_SHA256
RUN apk add --no-cache curl tar
RUN set -eu; \
	t=node-v${NODE_VERSION}-linux-arm64-musl; \
	curl -fsSL -o /node.tgz "https://unofficial-builds.nodejs.org/download/release/v${NODE_VERSION}/$t.tar.gz"; \
	echo "${NODE_SHA256}  /node.tgz" | sha256sum -c -; \
	mkdir -p /layer/bin; tar -C /layer -xzf /node.tgz; rm /node.tgz; mv "/layer/$t" /layer/node; \
	rm -rf /layer/node/include /layer/node/share/doc; \
	# The layer is read-only: npm install -g goes to ~/.local (bin on every PATH).
	printf 'prefix=${HOME}/.local\n' > /layer/node/lib/node_modules/npm/npmrc; \
	for b in node npm npx corepack; do [ -e "/layer/node/bin/$b" ] && ln -s "../node/bin/$b" "/layer/bin/$b"; done; \
	printf 'name=node\nversion=%s\nnode=%s\n' "${VERSION}" "${NODE_VERSION}" > /layer/.katalog-layer; \
	tar -C /layer --numeric-owner --sort=name --mtime=@0 -cf /node.tar .

FROM erofs AS pack
ARG VERSION
ARG SOURCE_DATE_EPOCH=0
ARG UNKERNEL_VERSION
COPY --from=base /base.tar /in/base.tar
COPY --from=go-pack /go.tar /in/go.tar
COPY --from=node-layer /node.tar /in/node.tar
COPY vm/pack.sh /pack.sh
RUN sh /pack.sh /in /out

FROM scratch AS out
COPY --from=pack /out/ /
