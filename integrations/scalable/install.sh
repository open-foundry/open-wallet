#!/bin/sh
set -eu

case "$TARGETARCH" in
    amd64) arch=x86_64; checksum=d11dc95137ad15b0eef7bc75677e4633e72332832c73593360f29bb790582e04 ;;
    arm64) arch=aarch64; checksum=e1404e0befe2d6452038fab2ede6a7c609a2b0c0522dbc0a76bad95b42ea688f ;;
    *) echo "Scalable CLI requires Linux amd64 or arm64" >&2; exit 1 ;;
esac
curl -fsSL "https://github.com/ScalableCapital/scalable-cli/releases/download/v1.5.1/sc-v1.5.1-linux-${arch}-gnu.tar.gz" -o /tmp/sc.tar.gz
echo "$checksum  /tmp/sc.tar.gz" | sha256sum -c -
mkdir /opt/sc
tar -xzf /tmp/sc.tar.gz -C /opt/sc --strip-components=1
