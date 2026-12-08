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
#   python-layer Alpine's python3, pip, pytest: installed for aarch64 onto the base
#                (apk --arch), the new files kept under root/ (linked into / at boot)
#   java-layer   Temurin's JDK (Alpine aarch64) + Apache Maven
#   java-warm    fills the java layer's Maven repository (Java bytecode: runs natively)
#   rust-layer   Alpine's rust, cargo, rustfmt, clippy (vm/apk-layer.sh, as python)
#   sql-layer    Alpine's PostgreSQL 18 and SQLite, katalog-pg
#   kotlin-layer JetBrains' Kotlin compiler (needs the java layer)
#   pack         mkfs.erofs for each, the unkernel distro header, index.json
#   out          the files only (for --output)

ARG ALPINE_IMAGE=alpine:3.24
ARG FEDORA_IMAGE=fedora:45
ARG GO_IMAGE=golang:1.27.4-alpine
ARG JDK_IMAGE=eclipse-temurin:25-jdk-alpine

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

# Python: Alpine's packages, installed for aarch64 onto a copy of the base (so their
# dependencies already in the base are not repeated). The files they add, outside
# apk's own database, become the layer's root/: katalog-layers links them into /
# (python3 in /usr/bin, its library in /usr/lib/python3.x), so the packages work at
# the paths they were built for. Bytecode: the packages' own *-pyc subpackages; the
# files keep the packages' times, which the .pyc files are checked against.
FROM ${ALPINE_IMAGE} AS python-layer
ARG VERSION
ARG ALPINE_BRANCH
RUN apk add --no-cache tar
COPY --from=base /base.tar /
ENV PY_PACKAGES="python3 python3-pyc py3-pip py3-pip-pyc py3-pytest py3-pytest-pyc"
RUN set -eu; \
	mkdir /tree; tar -C /tree --numeric-owner -xpf /base.tar; rm /base.tar; \
	repo=https://dl-cdn.alpinelinux.org/alpine/${ALPINE_BRANCH}; \
	files() { (cd /tree && find . ! -type d | LC_ALL=C sort); }; \
	files > /before; \
	tar -tzf /tree/lib/apk/db/scripts.tar.gz | LC_ALL=C sort > /scripts.before; \
	apk --root /tree --arch aarch64 --no-scripts --no-cache -X "$repo/main" -X "$repo/community" add $PY_PACKAGES; \
	if tar -tzf /tree/lib/apk/db/scripts.tar.gz | LC_ALL=C sort | comm -13 /scripts.before - | grep .; then \
		echo "python packages with install scripts: not handled here" >&2; exit 1; fi; \
	files | LC_ALL=C comm -13 /before - | grep -v -e '^\./lib/apk/' -e '^\./etc/apk/' -e '^\./var/cache/' -e '^\./var/log/' > /new; \
	grep -qx './usr/bin/python3' /new; \
	mkdir -p /layer/root; \
	(cd /tree && tar --numeric-owner --no-recursion -cf - -T /new) | tar -C /layer/root --numeric-owner -xpf -; \
	py=$(ls /layer/root/usr/lib | grep -x 'python3\.[0-9]*'); \
	printf 'name=python\nversion=%s\npython=%s\n' "${VERSION}" "${py#python}" > /layer/.katalog-layer
# A fast `python3 -m venv`: ensurepip copies pip installed and compiled here instead of
# running pip from its wheel (50 s under unkernel; ensurepip-prebuilt.py). The build
# host's python3 is the same package version (same branch, checked), and bytecode does
# not depend on the architecture. Bytecode in checked-hash mode: no file times in it.
COPY vm/layers/python/ensurepip-prebuilt.py /ensurepip-prebuilt.py
RUN set -eu; \
	repo=https://dl-cdn.alpinelinux.org/alpine/${ALPINE_BRANCH}; \
	apk add --no-cache -X "$repo/main" python3; \
	ver() { awk '/^P:python3$/ { p = 1 } p && /^V:/ { print substr($0, 3); exit }' "$1/lib/apk/db/installed"; }; \
	[ "$(ver /tree)" = "$(ver /)" ] || { echo "python3 here $(ver /), in the layer $(ver /tree)" >&2; exit 1; }; \
	py=$(ls /layer/root/usr/lib | grep -x 'python3\.[0-9]*'); e=/layer/root/usr/lib/$py/ensurepip; \
	python3 -m venv /kv; \
	mkdir "$e/_prebuilt"; cp -a /kv/lib/$py/site-packages/pip /kv/lib/$py/site-packages/pip-*.dist-info "$e/_prebuilt/"; \
	# Its scripts are written per venv (they name the venv's python).
	sed -i '\|^\.\./\.\./\.\./bin/|d' "$e"/_prebuilt/pip-*.dist-info/RECORD; \
	find "$e/_prebuilt" -name __pycache__ -prune -exec rm -rf {} +; \
	find "$e/_prebuilt" -exec touch -h -d "1970-01-01 00:00:00" {} +; \
	python3 -m compileall -q -j1 --invalidation-mode checked-hash -d "/usr/lib/$py/ensurepip/_prebuilt" "$e/_prebuilt"; \
	python3 /ensurepip-prebuilt.py "$e/__init__.py"; \
	rm -f "$e"/__pycache__/__init__.*.pyc; \
	python3 -m compileall -q --invalidation-mode checked-hash -o 0 -o 1 -o 2 -d "/usr/lib/$py/ensurepip" "$e/__init__.py"; \
	# Directories and links (apk gives them the install time): fixed times; the files
	# keep theirs (see above).
	find /layer \( -type d -o -type l \) -exec touch -h -d "1970-01-01 00:00:00" {} +; touch -h -d "1970-01-01 00:00:00" /layer/.katalog-layer "$e/__init__.py"; \
	find "$e/_prebuilt" "$e/__pycache__" -exec touch -h -d "1970-01-01 00:00:00" {} +; \
	tar -C /layer --numeric-owner --sort=name -cf /python.tar .

# Java: Temurin's JDK for musl/aarch64 (with its own cacerts) and Maven. Maven's
# local repository is the layer's cache m2 (writable overlay at /var/cache/katalog/m2,
# see katalog-layers), set in Maven's global settings.
FROM ${ALPINE_IMAGE} AS java-layer
ARG VERSION
ARG JDK_VERSION
ARG JDK_SHA256
ARG MAVEN_VERSION
ARG MAVEN_SHA512
RUN apk add --no-cache curl tar
RUN set -eu; \
	major=${JDK_VERSION%%.*}; tag=$(printf %s "${JDK_VERSION}" | sed 's/+/%2B/'); \
	curl -fsSL -o /jdk.tgz "https://github.com/adoptium/temurin${major}-binaries/releases/download/jdk-${tag}/OpenJDK${major}U-jdk_aarch64_alpine-linux_hotspot_$(printf %s "${JDK_VERSION}" | tr + _).tar.gz"; \
	echo "${JDK_SHA256}  /jdk.tgz" | sha256sum -c -; \
	mkdir -p /layer/jdk /layer/maven /layer/bin; tar -C /layer/jdk --strip-components=1 -xzf /jdk.tgz; rm /jdk.tgz; \
	# Not needed to build or run user code: the JDK's sources, man pages, demos.
	rm -rf /layer/jdk/lib/src.zip /layer/jdk/man /layer/jdk/demo /layer/jdk/sample; \
	curl -fsSL -o /mvn.tgz "https://archive.apache.org/dist/maven/maven-3/${MAVEN_VERSION}/binaries/apache-maven-${MAVEN_VERSION}-bin.tar.gz"; \
	echo "${MAVEN_SHA512}  /mvn.tgz" | sha512sum -c -; \
	tar -C /layer/maven --strip-components=1 -xzf /mvn.tgz; rm /mvn.tgz; \
	# The tests' JVM: C1 only, serial GC (see vm/layers/java/bin/mvn); a kata's own
	# argLine in its surefire configuration still wins.
	sed -i -e 's|^  </profiles>$|    <profile><id>katalog-workbench</id><properties><argLine>-XX:TieredStopAtLevel=1 -XX:CICompilerCount=1 -XX:+UseSerialGC -XX:-UsePerfData</argLine></properties></profile>\n&|' \
		-e 's|^</settings>|  <localRepository>/var/cache/katalog/m2</localRepository>\n  <activeProfiles><activeProfile>katalog-workbench</activeProfile></activeProfiles>\n&|' /layer/maven/conf/settings.xml; \
	grep -q '<id>katalog-workbench</id>' /layer/maven/conf/settings.xml; \
	grep -q '<localRepository>/var/cache/katalog/m2</localRepository>' /layer/maven/conf/settings.xml; \
	for b in /layer/jdk/bin/*; do ln -s "../jdk/bin/${b##*/}" "/layer/bin/${b##*/}"; done; \
	printf 'name=java\nversion=%s\njdk=%s\nmaven=%s\n' "${VERSION}" "${JDK_VERSION}" "${MAVEN_VERSION}" > /layer/.katalog-layer; \
	mkdir -p /layer/cache/m2; printf 'm2\n' > /layer/cache/LIST
COPY vm/layers/java/bin/mvn /layer/bin/mvn

# The Maven repository a kata's `mvn -B test` / `verify` needs (default plugins of
# this Maven, JUnit 5, the plugin versions the katas pin): Java bytecode, so the
# build host's JDK fills it. Then without Maven's bookkeeping, which carries times
# (*.lastUpdated, resolver-status, metadata) or ties a file to a remote
# (_remote.repositories: without it Maven uses a file offline as if installed).
FROM ${JDK_IMAGE} AS java-warm
COPY --from=java-layer /layer/maven/ /maven/
COPY vm/layers/java/warm/ /warm/
RUN set -eu; \
	for p in plain pinned; do (cd /warm/$p && /maven/bin/mvn -B -q -Dmaven.repo.local=/m2 clean install); done; \
	find /m2 \( -name '*.lastUpdated' -o -name 'resolver-status.properties' -o -name '_remote.repositories' -o -name 'maven-metadata-*.xml' \) -delete; \
	rm -rf /m2/katalog; \
	# What is left must do: offline, as the workbench without a route to Maven Central.
	for p in plain pinned; do (cd /warm/$p && /maven/bin/mvn -B -q -o -Dmaven.repo.local=/m2 clean install); done; \
	rm -rf /m2/katalog; du -sh /m2

FROM ${ALPINE_IMAGE} AS java-pack
RUN apk add --no-cache tar
COPY --from=java-layer /layer/ /layer/
COPY --from=java-warm /m2/ /layer/cache/m2/
RUN set -eu; chown -R 1000:1000 /layer/cache/m2; \
	tar -C /layer --numeric-owner --sort=name --mtime=@0 -cf /java.tar .

# Rust: Alpine's toolchain (rustc, cargo, rustfmt, clippy, and gcc as the linker), as
# the python layer: installed onto the base, the new files under root/. Without gcc's LTO
# compiler (lto1, lto-dump: 70 MB; Rust's LTO is LLVM's, inside rustc).
FROM ${ALPINE_IMAGE} AS rust-layer
ARG VERSION
ARG ALPINE_BRANCH
RUN apk add --no-cache tar coreutils
COPY --from=base /base.tar /
COPY vm/apk-layer.sh /apk-layer.sh
RUN set -eu; \
	mkdir /tree; tar -C /tree --numeric-owner -xpf /base.tar; rm /base.tar; \
	sh /apk-layer.sh /tree /layer "${ALPINE_BRANCH}" rust cargo rustfmt rust-clippy; \
	test -x /layer/root/usr/bin/cargo; \
	rm /layer/root/usr/bin/lto-dump /layer/root/usr/libexec/gcc/*/*/lto1; \
	rustc=$(awk '/^P:rust$/ { p = 1 } p && /^V:/ { print substr($0, 3); exit }' /tree/lib/apk/db/installed); \
	printf 'name=rust\nversion=%s\nrust=%s\n' "${VERSION}" "$rustc" > /layer/.katalog-layer; \
	touch -h -d "1970-01-01 00:00:00" /layer/.katalog-layer; \
	tar -C /layer --numeric-owner --sort=name -cf /rust.tar .

# SQL: PostgreSQL 18 (server and client) and SQLite. Alpine links the PostgreSQL
# programs into /usr/bin from an install script (not run here); the layer carries those
# links itself. katalog-pg starts a throwaway server for the learner.
FROM ${ALPINE_IMAGE} AS sql-layer
ARG VERSION
ARG ALPINE_BRANCH
RUN apk add --no-cache tar coreutils
COPY --from=base /base.tar /
COPY vm/apk-layer.sh /apk-layer.sh
RUN set -eu; \
	mkdir /tree; tar -C /tree --numeric-owner -xpf /base.tar; rm /base.tar; \
	APK_LAYER_ALLOW_SCRIPTS="postgresql-common postgresql18 icu-data-en" \
		sh /apk-layer.sh /tree /layer "${ALPINE_BRANCH}" postgresql18 postgresql18-client sqlite; \
	pg=/layer/root/usr/libexec/postgresql18; test -x $pg/postgres; \
	for b in psql pg_ctl initdb createdb dropdb createuser pg_dump pg_restore pg_isready postgres; do \
		[ -e /layer/root/usr/bin/$b ] || ln -s ../libexec/postgresql18/$b /layer/root/usr/bin/$b; done; \
	find /layer/root/usr/bin -type l -exec touch -h -d "1970-01-01 00:00:00" {} +; \
	printf 'name=sql\nversion=%s\npostgresql=18\n' "${VERSION}" > /layer/.katalog-layer
COPY vm/layers/sql/bin/ /layer/bin/
RUN set -eu; touch -h -d "1970-01-01 00:00:00" /layer/.katalog-layer /layer/bin /layer/bin/*; \
	tar -C /layer --numeric-owner --sort=name -cf /sql.tar .

# Kotlin: JetBrains' compiler (a JVM program: it runs on the java layer's JDK, which
# index.json names as required); bin/kotlinc sets JVM flags for the emulated machine.
FROM ${ALPINE_IMAGE} AS kotlin-layer
ARG VERSION
ARG KOTLIN_VERSION
ARG KOTLIN_SHA256
RUN apk add --no-cache curl tar unzip
RUN set -eu; \
	curl -fsSL -o /k.zip "https://github.com/JetBrains/kotlin/releases/download/v${KOTLIN_VERSION}/kotlin-compiler-${KOTLIN_VERSION}.zip"; \
	echo "${KOTLIN_SHA256}  /k.zip" | sha256sum -c -; \
	mkdir -p /layer/bin; unzip -q /k.zip -d /layer; rm /k.zip; \
	rm -f /layer/kotlinc/bin/*.bat; \
	test -x /layer/kotlinc/bin/kotlinc; ln -s kotlinc /layer/bin/kotlin; ln -s kotlinc /layer/bin/kotlinc-jvm; \
	printf 'name=kotlin\nversion=%s\nkotlin=%s\n' "${VERSION}" "${KOTLIN_VERSION}" > /layer/.katalog-layer
COPY vm/layers/kotlin/bin/kotlinc /layer/bin/kotlinc
RUN tar -C /layer --numeric-owner --sort=name --mtime=@0 -cf /kotlin.tar .

FROM erofs AS pack
ARG VERSION
ARG SOURCE_DATE_EPOCH=0
ARG UNKERNEL_VERSION
COPY --from=base /base.tar /in/base.tar
COPY --from=go-pack /go.tar /in/go.tar
COPY --from=node-layer /node.tar /in/node.tar
COPY --from=python-layer /python.tar /in/python.tar
COPY --from=java-pack /java.tar /in/java.tar
COPY --from=rust-layer /rust.tar /in/rust.tar
COPY --from=sql-layer /sql.tar /in/sql.tar
COPY --from=kotlin-layer /kotlin.tar /in/kotlin.tar
COPY vm/pack.sh vm/provides /
RUN sh /pack.sh /in /out

FROM scratch AS out
COPY --from=pack /out/ /
