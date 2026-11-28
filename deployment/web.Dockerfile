# syntax=docker/dockerfile:1
#
# web: both Angular apps, served by nginx as static files with SPA fallback.
#   /          the public app (www)
#   /admin/    the admin app (base href /admin/, set in angular.json)
# Build context: the repository root, narrowed to frontend/ (minus node_modules,
# dist and caches) by web.Dockerfile.dockerignore next to this file.
#
#   docker build -f deployment/web.Dockerfile .

FROM node:24-bookworm-slim AS build
WORKDIR /src
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY frontend/ ./
ENV NG_CLI_ANALYTICS=false
RUN node_modules/.bin/ng build www \
 && node_modules/.bin/ng build admin

FROM nginxinc/nginx-unprivileged:1.29-alpine
COPY deployment/web/nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /src/dist/www/browser/ /usr/share/nginx/html/
COPY --from=build /src/dist/admin/browser/ /usr/share/nginx/admin/
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s CMD wget -qO- http://127.0.0.1:8080/healthz >/dev/null || exit 1
