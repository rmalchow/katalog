# Pinned inputs of the VM images (vm/build.sh sources this; each goes to the
# Dockerfile as a build argument). Bump a pin, rebuild, run vm/test.sh.
#
# unkernel: the npm package the page loads and the release whose Alpine image
# the base derives from. They are one pin: the image's init contract (abi) is
# the package's. Bump UNKERNEL_VERSION in the frontend together with this.
UNKERNEL_VERSION=0.3.0-261202-b033dc7
UNKERNEL_ALPINE_SHA256=2826402c876e22d1ac0fa07d9324eb66273234aaaf8e81b8b8521db517e3c395
ALPINE_BRANCH=v3.24

# Claude Code, native build for linux-arm64-musl
# (https://downloads.claude.ai/claude-code-releases/VERSION/manifest.json).
CLAUDE_VERSION=2.1.337
CLAUDE_SHA256=7ba572ed08c0ff12023ac1e21a5f774b2a6b07b092594514b7e6ba03c53b017d

# Go layer: the official linux-arm64 toolchain (https://go.dev/dl/?mode=json)
# and gopls, built with that same Go version.
GO_VERSION=1.27.4
GO_SHA256=3392582988a273a87ab5043ee1b2c9c17a2c3c00580bf9326c47a2e0aaaeac92
GOPLS_VERSION=v0.24.0

# Node layer: the Node.js project's musl build (unofficial-builds.nodejs.org).
NODE_VERSION=26.14.0
NODE_SHA256=3102e33c2381663ffe9fca5627d3ded194e3bb7aaf28ca23426155491baa1d69
