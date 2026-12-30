# syntax=docker/dockerfile:1

FROM --platform=$BUILDPLATFORM node:22-bookworm-slim AS frontend
WORKDIR /src/web
COPY web/package*.json ./
RUN --mount=type=cache,target=/root/.npm npm ci --no-audit --no-fund
COPY web/ ./
# 前端入口引用共享设计令牌；其他设计文件不进入上下文。
COPY design/tokens.css /src/design/tokens.css
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27.5-bookworm AS backend
WORKDIR /src
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
ARG COMMIT
ARG BUILD_TIME
ENV CGO_ENABLED=0
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY cmd/ ./cmd/
COPY CHANGELOG.md ./cmd/smail/changelog.md
COPY internal/ ./internal/
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    GOOS="$TARGETOS" GOARCH="$TARGETARCH" go build -buildvcs=false -trimpath \
    -ldflags="-s -w -X main.version=$VERSION -X main.commit=$COMMIT -X main.builtAt=$BUILD_TIME" -o /out/smail ./cmd/smail \
    && install -d -o 65532 -g 65532 -m 0700 /out/data

FROM gcr.io/distroless/static-debian12:nonroot
ARG VERSION=dev
ARG SOURCE=urn:smail:source
LABEL org.opencontainers.image.title="SMail" \
      org.opencontainers.image.version="$VERSION" \
      org.opencontainers.image.source="$SOURCE" \
      org.opencontainers.image.licenses="MIT"
WORKDIR /app
COPY --from=backend /out/smail /app/smail
COPY --from=frontend /src/web/dist/ /app/web/
COPY --from=backend --chown=65532:65532 /out/data/ /data/
ENV SMAIL_DATA_DIR=/data SMAIL_WEB_DIR=/app/web
USER 65532:65532
VOLUME ["/data"]
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=3s --start-period=10s --retries=3 \
  CMD ["/app/smail", "healthcheck"]
ENTRYPOINT ["/app/smail"]
