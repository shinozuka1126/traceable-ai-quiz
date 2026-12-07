# check=skip=InvalidDefaultArgInFrom
# Base images are required Compose build arguments sourced from .env.
ARG GO_IMAGE
ARG NODE_IMAGE
ARG NGINX_IMAGE
ARG ALPINE_IMAGE
# GOPROXY 允许受限网络下切换到可达的代理；默认保持 Go 官方行为。
ARG GOPROXY=https://proxy.golang.org,direct

FROM ${GO_IMAGE} AS go-build
# 全局 ARG 在阶段内必须重新声明才能用于 ENV。
ARG GOPROXY=https://proxy.golang.org,direct
ENV CGO_ENABLED=0 GOTOOLCHAIN=local GOPROXY=${GOPROXY}
WORKDIR /src
COPY backend/ ./
# toolchain 行在 GOTOOLCHAIN=local 下不单独强制补丁版本；这里显式断言镜像版本。
RUN go version && go version | grep -q 'go version go1\.26\.11 ' || (echo 'GO_TOOLCHAIN_MISMATCH' >&2; exit 1)
RUN go build -trimpath -o /out/api ./cmd/api && go build -trimpath -o /out/web-log ./cmd/web-log && go build -trimpath -o /out/worker ./cmd/worker

FROM go-build AS backend-test
RUN go test ./... && go vet ./...

# 依赖安全扫描复用同一 GO_IMAGE，扫描器版本固定，避免宿主机 Go 漂移。
FROM ${GO_IMAGE} AS go-security
# 受限网络下与 go-build 一样允许切换模块代理，否则 govulncheck 无法安装。
ARG GOPROXY=https://proxy.golang.org,direct
ENV GOTOOLCHAIN=local GOPROXY=${GOPROXY}
# 与 go-build 使用同一版本断言，旧补丁镜像不得进入扫描。
RUN go version && go version | grep -q 'go version go1\.26\.11 ' || (echo 'GO_TOOLCHAIN_MISMATCH' >&2; exit 1)
RUN go install golang.org/x/vuln/cmd/govulncheck@v1.9.0
WORKDIR /src
COPY backend/ ./
# 每次扫描传入新的 SCAN_EPOCH，避免 Docker 层缓存复用旧漏洞库结果。
ARG SCAN_EPOCH=0
RUN echo "scan epoch: ${SCAN_EPOCH}" && go version && govulncheck -version && govulncheck ./...

FROM ${NODE_IMAGE} AS frontend-build
WORKDIR /src
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci --ignore-scripts --no-audit --no-fund
COPY frontend/ ./
RUN npm run build

FROM ${ALPINE_IMAGE} AS api
COPY --from=go-build /out/api /app/api
RUN mkdir -p /app/uploads && chown -R 65532:65532 /app
USER 65532:65532
ENTRYPOINT ["/app/api"]

# 索引 worker 与 api 共用镜像内容；上传目录以只读卷挂载，正文写入仍由 api 完成。
FROM ${ALPINE_IMAGE} AS worker
COPY --from=go-build /out/worker /app/worker
RUN mkdir -p /app/uploads && chown -R 65532:65532 /app
USER 65532:65532
ENTRYPOINT ["/app/worker"]

FROM ${NGINX_IMAGE} AS web
STOPSIGNAL SIGTERM
COPY --from=go-build /out/web-log /usr/local/bin/web-log
COPY --from=frontend-build /src/dist/ /usr/share/nginx/html/
USER 101:101
ENTRYPOINT ["/usr/local/bin/web-log"]
