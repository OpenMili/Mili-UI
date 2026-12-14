ARG SINGBOX_VERSION=latest
FROM node:22-alpine AS web-builder
WORKDIR /src/web
RUN npm install -g pnpm@12.10.1
COPY web/package.json web/pnpm-lock.yaml web/pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile
COPY web/ ./
RUN pnpm build

FROM golang:1.27.5-alpine AS go-builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . ./
COPY --from=web-builder /src/web/dist ./web/dist
ARG PANEL_VERSION=dev
ARG PANEL_REPO=Hmily-01/Mili-sing-box-ui
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X github.com/openmili/openmili-vpn/internal/config.Version=$PANEL_VERSION -X github.com/openmili/openmili-vpn/internal/updates.DefaultRepo=$PANEL_REPO" -o /out/openmili-panel ./cmd/openmili-panel && \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/openmili-partner-hub ./cmd/openmili-partner-hub

FROM ghcr.io/sagernet/sing-box:${SINGBOX_VERSION}
ENV TMPDIR=/var/lib/openmili-vpn
ENV OPENMILI_SINGBOX_BIN=/usr/local/bin/sing-box
WORKDIR /var/lib/openmili-vpn
COPY --from=go-builder --chmod=0755 /out/openmili-panel /usr/local/bin/openmili-panel
COPY --from=go-builder --chmod=0755 /out/openmili-partner-hub /usr/local/bin/openmili-partner-hub
COPY --chmod=0755 deploy/openmili.sh /usr/local/bin/mili
RUN ln -sf /usr/local/bin/mili /usr/local/bin/openmili && ln -sf /usr/local/bin/mili /usr/local/bin/om

VOLUME ["/var/lib/openmili-vpn/data"]
EXPOSE 8080 443
ENTRYPOINT ["/usr/local/bin/openmili-panel", "--data-dir", "/var/lib/openmili-vpn/data"]
