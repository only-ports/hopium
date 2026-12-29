#!/bin/sh
# Tries Hopium in containers: a clean system with systemd as the node, another one as the machine of the owner and
# the internet. Needs Docker. Nothing is opened on this machine. Usage: run.sh [debian:12]
set -eu
cd "$(dirname "$0")/../.."
image=${1:-debian:12}
arch=$(docker info --format '{{.Architecture}}')
case $arch in
    aarch64 | arm64) goarch=arm64 zip=Xray-linux-arm64-v8a.zip ;;
    *) goarch=amd64 zip=Xray-linux-64.zip ;;
esac
VERSION="test" ./build.sh > /dev/null
name=hopium-e2e-$(echo "$image" | tr -c 'a-z0-9\n' '-')
work=$(pwd)/build/$name
docker rm -f "$name-node" "$name-owner" > /dev/null 2>&1 || true
rm -rf "$work"
mkdir -p "$work/fleet/cache"
CGO_ENABLED=0 GOOS=linux GOARCH=$goarch go build -o "$work/hopium" ./cmd/hopium
CGO_ENABLED=0 GOOS=linux GOARCH=$goarch go test -c -o "$work/e2e.test" ./internal/e2e
file=xray-$(sed -n 's/^const XrayVersion = "\(.*\)"/\1/p' internal/programs/programs.go)-$zip
[ -f "build/$file" ] || curl -fsSL -o "build/$file" "https://github.com/XTLS/Xray-core/releases/download/v$(echo "$file" | cut -d- -f2)/$zip"
cp "build/$file" "$work/fleet/cache/"
unzip -qo "build/$file" xray -d "$work"

docker build -q -t "$name" --build-arg "IMAGE=$image" - > /dev/null << 'EOF'
ARG IMAGE
FROM $IMAGE
RUN apt-get update -qq && apt-get install -y -qq --no-install-recommends systemd systemd-sysv openssh-server sudo iproute2 netcat-openbsd ufw > /dev/null
RUN systemctl enable ssh && mkdir -p -m 700 /root/.ssh
CMD ["/sbin/init"]
EOF
# The addresses look public to the rules of a node. Two runs at once may both try to create the network.
docker network create --subnet 203.0.113.0/24 hopium-e2e > /dev/null 2>&1 || docker network inspect hopium-e2e > /dev/null
trap 'docker rm -f "$name-node" "$name-owner" > /dev/null 2>&1; rm -rf "$work"' EXIT
docker run -d --name "$name-node" --network hopium-e2e --privileged --cgroupns=private --tmpfs /run --tmpfs /tmp "$name" > /dev/null
docker run -d --name "$name-owner" --network hopium-e2e --network-alias site.example.com -v "$work:/work" -w /work -e HOPIUM_DIR=/work/fleet \
    -e HOPIUM_XRAY=/work/xray -e "HOPIUM_NODE=$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$name-node")" "$name" sleep 3600 > /dev/null
docker exec "$name-owner" ./hopium init | grep 'mkdir -p' | docker exec -i "$name-node" sh
docker exec "$name-node" sh -c 'for i in $(seq 50); do ss -Hltn "sport = :22" | grep -q . && exit; sleep 0.2; done; systemctl status ssh; exit 1'
docker exec "$name-owner" ./e2e.test -test.v -test.failfast=false -test.timeout 5m || {
    docker exec "$name-node" journalctl -u hopium-node-xray -u hopium-node-gate -n 40 --no-pager -o cat
    exit 1
}
