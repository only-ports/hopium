#!/bin/sh
# Tries Hopium in containers: a clean system with systemd as the node, another one as the machine of the owner and
# the internet. Needs Docker. Nothing is opened on this machine. Usage: run.sh [debian:12 [TestRoutes]]
set -eu
cd "$(dirname "$0")/../.."
image=${1:-debian:12}
test=${2:-TestHopium}
nodes=node
[ "$test" != TestRoutes ] || nodes="node node2 node3"
arch=$(docker info --format '{{.Architecture}}')
case $arch in
    aarch64 | arm64) goarch=arm64 zip=Xray-linux-arm64-v8a.zip ;;
    *) goarch=amd64 zip=Xray-linux-64.zip ;;
esac
VERSION="test" ./build.sh > /dev/null
name=hopium-e2e-$(echo "$image-$test" | tr 'A-Z' 'a-z' | tr -c 'a-z0-9\n' '-')
all="$name-owner"
for n in $nodes; do all="$all $name-$n"; done
[ "$test" != TestPages ] || all="$all $name-authority"
work=$(pwd)/build/$name
docker rm -f $all > /dev/null 2>&1 || true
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
trap 'docker rm -f $all > /dev/null 2>&1; rm -rf "$work"' EXIT
addresses=
for n in $nodes; do
    docker run -d --name "$name-$n" --network hopium-e2e --privileged --cgroupns=private --tmpfs /run --tmpfs /tmp "$name" > /dev/null
    addresses="$addresses $(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$name-$n")"
done
docker run -d --name "$name-owner" --network hopium-e2e --add-host site.example.com:127.0.0.1 --add-host other.example.com:127.0.0.1 -v "$work:/work" -w /work -e HOPIUM_DIR=/work/fleet \
    -e HOPIUM_XRAY=/work/xray -e "HOPIUM_NODES=${addresses# }" "$name" sleep 3600 > /dev/null
owner=$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$name-owner")
allow=$(docker exec "$name-owner" ./hopium init | grep 'mkdir -p')
for n in $nodes; do
    echo "$allow" | docker exec -i "$name-$n" sh
    docker exec "$name-$n" sh -c "echo $owner site.example.com other.example.com >> /etc/hosts"
    docker exec "$name-$n" sh -c 'for i in $(seq 50); do ss -Hltn "sport = :22" | grep -q . && exit; sleep 0.2; done; systemctl status ssh; exit 1'
done
if [ "$test" = TestPages ]; then
    # An authority that gives out certificates like the real one.
    printf '{"pebble": {"listenAddress": "0.0.0.0:14000", "managementListenAddress": "0.0.0.0:15000", "certificate": "/test/certs/localhost/cert.pem", "privateKey": "/test/certs/localhost/key.pem", "httpPort": 80, "tlsPort": 443, "profiles": {"default": {"description": "usual", "validityPeriod": 7776000}}}}' > "$work/pebble.json"
    docker run -d --name "$name-authority" --network hopium-e2e --add-host "one.example.com:${addresses# }" -v "$work:/work:ro" -e PEBBLE_VA_NOSLEEP=1 \
        ghcr.io/letsencrypt/pebble:latest -config /work/pebble.json > /dev/null
    docker cp "$name-authority:/test/certs/pebble.minica.pem" "$work/authority.pem" > /dev/null
    docker cp "$work/authority.pem" "$name-node:/etc/authority.pem" > /dev/null
    authority=$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$name-authority")
    docker exec "$name-node" sh -c "echo $authority pebble >> /etc/hosts; chmod 644 /etc/authority.pem; mkdir -p /etc/systemd/system/hopium-node-gate.service.d
        printf '[Service]\nEnvironment=HOPIUM_ACME=https://pebble:14000/dir SSL_CERT_FILE=/etc/authority.pem\n' > /etc/systemd/system/hopium-node-gate.service.d/test.conf"
fi
docker exec "$name-owner" ./e2e.test -test.v -test.run "^$test\$" -test.timeout 5m || {
    for n in $nodes; do
        echo "--- $n"
        docker exec "$name-$n" journalctl -u hopium-node-xray -u hopium-node-gate -n 40 --no-pager -o cat
    done
    exit 1
}
