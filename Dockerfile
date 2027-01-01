FROM --platform=$BUILDPLATFORM node:24-bookworm-slim AS web
WORKDIR /apps/web
COPY apps/web/package*.json ./
RUN npm ci
COPY apps/web/ .
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.26-bookworm AS build
ARG TARGETOS TARGETARCH
WORKDIR /src
COPY go.* ./
RUN go mod download
COPY . .
COPY --from=web /apps/web/dist apps/web/dist
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -o /wallet ./cmd/server

FROM debian:trixie-slim AS scalable
ARG TARGETARCH
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates curl
COPY integrations/scalable/install.sh /tmp/install.sh
RUN sh /tmp/install.sh

FROM debian:trixie-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates poppler-utils util-linux libssl3t64 libdbus-1-3 && rm -rf /var/lib/apt/lists/*
COPY --from=scalable /opt/sc /opt/sc
ENV HOME=/home/broker
RUN ln -s /opt/sc/sc /usr/local/bin/sc && sc --version \
    && useradd -m -u 1000 broker && mkdir -p "$HOME/.config/scalable-cli" \
    && printf '[auth]\nsession_backend = "file"\n' > "$HOME/.config/scalable-cli/config.toml" \
    && chmod 700 "$HOME/.config/scalable-cli" && chmod 600 "$HOME/.config/scalable-cli/config.toml" \
    && chown -R broker:broker "$HOME/.config"
COPY --from=build /wallet /usr/local/bin/wallet
COPY LICENSE /usr/share/doc/openwallet/LICENSE
USER 1000:1000
EXPOSE 8080
ENTRYPOINT ["wallet"]
