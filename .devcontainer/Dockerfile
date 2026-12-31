FROM swift:6.1-bookworm AS swift
FROM node:24-bookworm-slim AS node
FROM golang:1.26-bookworm
COPY --from=node /usr/local/ /usr/local/
COPY --from=swift /usr/bin/swift* /usr/bin/
COPY --from=swift /usr/lib/clang/17 /usr/lib/clang/17
COPY --from=swift /usr/lib/swift /usr/lib/swift
COPY --from=swift /usr/lib/swift_static /usr/lib/swift_static
COPY --from=swift /usr/share/swift /usr/share/swift
RUN apt-get update && apt-get install -y --no-install-recommends \
    clang \
    libblocksruntime-dev \
    libcurl4-openssl-dev \
    libedit-dev \
    libicu-dev \
    libncurses-dev \
    libsqlite3-dev \
    libxml2-dev \
    pkg-config \
    poppler-utils \
    uuid-dev \
    zlib1g-dev \
    && rm -rf /var/lib/apt/lists/* \
    && useradd --create-home --shell /bin/bash vscode \
    && echo 'export PATH="/usr/local/go/bin:/go/bin:$PATH"' > /etc/profile.d/go.sh

ENV GOMODCACHE=/home/vscode/.cache/go-mod \
    npm_config_cache=/home/vscode/.cache/npm
