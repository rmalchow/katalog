# katalog-vm: the workbench VM images served at /vm/ (workbench-images design.md
# Decision 5). Built by deployment/build.sh (target vm) from a staging directory:
#   vm-out/VERSION/      this build (vm/build.sh), and the previous one if there was one
#   vm-out/latest        -> VERSION
#   serve.sh, nginx.conf from vm/serve/
FROM nginxinc/nginx-unprivileged:1.29-alpine
COPY vm-out/ /vm-out/
COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY serve.sh /serve/serve.sh
USER root
RUN mkdir -p /srv/vm && chown 101:101 /srv/vm
USER 101
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s CMD wget -qO- http://127.0.0.1:8080/healthz >/dev/null || exit 1
ENTRYPOINT ["/serve/serve.sh"]
