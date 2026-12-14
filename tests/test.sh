#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
arch=${1:-$(docker version --format '{{.Server.Arch}}')}
case "$arch" in
    arm64) ha_arch=aarch64 ;;
    amd64) ha_arch=amd64 ;;
    *) echo "Use arm64 or amd64" >&2; exit 1 ;;
esac
version=$(awk -F'"' '/^version:/ { print $2 }' openai_mcp_tunnel/config.yaml)
test -n "$version"
image="private-mcp-tunnels:$version-$arch"
platform=linux/$arch
docker build --platform "$platform" --build-arg BUILD_ARCH="$ha_arch" \
    --build-arg BUILD_VERSION="$version" -t "$image" openai_mcp_tunnel
python3 tests/check-image.py "$platform" "$image"
docker build --platform "$platform" --build-arg APP="$image" -t "private-mcp-tunnels:tests-$arch" tests
docker run --rm --network none --security-opt no-new-privileges --platform "$platform" \
    "private-mcp-tunnels:tests-$arch"
