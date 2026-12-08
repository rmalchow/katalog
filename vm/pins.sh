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

# Python layer: Alpine's python3, pip and pytest (from ALPINE_BRANCH, like the
# base's packages; bumping the branch bumps them).

# Java layer: Eclipse Temurin's JDK for Alpine aarch64
# (https://api.adoptium.net/v3/assets/latest/25/hotspot?os=alpine-linux&architecture=aarch64&image_type=jdk)
# and Apache Maven (https://dlcdn.apache.org/maven/maven-3/VERSION/binaries/, .sha512).
JDK_VERSION=25.0.5.1+2
JDK_SHA256=0501ef55ea9ec19b14987def7a73e044cd1748f7f3b97237b49007d387a84a1a
MAVEN_VERSION=3.9.16
MAVEN_SHA512=831a8591fe20c8243b1dbe7d71e3244f31d1665b0804b2e825e38cbbe5ce0cafb8338851f90780735568773e0a6cd07bbec107cda0b896b008b861075358b6f6

# Rust and SQL layers: Alpine's packages (rust, cargo, rustfmt, clippy; postgresql18,
# sqlite), from ALPINE_BRANCH like the python layer.

# Kotlin layer: JetBrains' compiler (https://github.com/JetBrains/kotlin/releases), on
# the java layer's JDK.
KOTLIN_VERSION=2.5.0
KOTLIN_SHA256=eed3e0c994d7588d27f74e80c5623a97118006d78ed2c5bb756af97903815a27
