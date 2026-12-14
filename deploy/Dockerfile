# Default: build from source. CI reuses the same verified binaries as the Linux release.
ARG INPUT=source
FROM --platform=$BUILDPLATFORM node:22-alpine AS web-builder
WORKDIR /src/web
RUN npm install -g pnpm@12.10.1
COPY web/package.json web/pnpm-lock.yaml web/pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile
COPY web/ ./
RUN pnpm build

FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine AS source
WORKDIR /src
RUN apk add --no-cache ca-certificates curl jq
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY web/embed.go ./web/
COPY --from=web-builder /src/web/dist ./web/dist
COPY deploy/fetch-core.sh ./deploy/
ARG TARGETARCH
ARG TARGETVARIANT
ARG PANEL_VERSION=dev
ARG PANEL_REPO=OpenMili/Mili-UI
ARG SINGBOX_VERSION=latest
RUN set -eu; arch="$TARGETARCH"; \
    if [ "$TARGETARCH" = arm ]; then [ "$TARGETVARIANT" = v7 ]; arch=armv7; fi; \
    export CGO_ENABLED=0 GOOS=linux GOARCH="$TARGETARCH" GOARM=7; \
    sh deploy/fetch-core.sh "/packages/$TARGETARCH" "$arch-musl" "$SINGBOX_VERSION"; \
    go build -trimpath -ldflags="-s -w -X github.com/openmili/openmili-vpn/internal/config.Version=$PANEL_VERSION -X github.com/openmili/openmili-vpn/internal/updates.DefaultRepo=$PANEL_REPO" -o "/packages/$TARGETARCH/openmili-panel" ./cmd/openmili-panel; \
    go build -trimpath -ldflags="-s -w" -o "/packages/$TARGETARCH/openmili-partner-hub" ./cmd/openmili-partner-hub

FROM scratch AS prebuilt
COPY docker-context/ /packages/
FROM ${INPUT} AS assets

FROM alpine:3.22
ARG TARGETARCH
ARG PANEL_VERSION=dev
ARG PANEL_REPO=OpenMili/Mili-UI
LABEL org.opencontainers.image.title="Mili-UI" \
      org.opencontainers.image.source="https://github.com/${PANEL_REPO}" \
      org.opencontainers.image.version="${PANEL_VERSION}"
ENV MILI_CONTAINER=1 OPENMILI_DATA_DIR=/var/lib/openmili-vpn/data \
    OPENMILI_SINGBOX_BIN=/usr/local/bin/sing-box
WORKDIR /var/lib/openmili-vpn
COPY --from=assets --chmod=0755 /packages/${TARGETARCH}/openmili-panel /packages/${TARGETARCH}/openmili-partner-hub /packages/${TARGETARCH}/sing-box /usr/local/bin/
COPY --from=assets /packages/${TARGETARCH}/sing-box.LICENSE /packages/${TARGETARCH}/sing-box.version /usr/share/doc/mili-ui/
COPY --chmod=0755 deploy/openmili.sh /usr/local/bin/mili
COPY --chmod=0755 deploy/openmili.sh /usr/local/bin/openmili
COPY --chmod=0755 deploy/openmili.sh /usr/local/bin/om
VOLUME ["/var/lib/openmili-vpn/data"]
EXPOSE 8080 443
HEALTHCHECK --interval=30s --timeout=5s --start-period=30s --retries=3 \
  CMD port=$(openmili-panel --show-info | sed -n 's/^LISTEN_PORT=//p') && wget -q -T 3 -O - "http://127.0.0.1:$port/api/v1/health" | grep -q '"core":"applied"' || exit 1
ENTRYPOINT ["/usr/local/bin/openmili-panel"]
