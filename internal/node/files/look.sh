# Runs on a node as root and changes nothing. Arguments: this name, the list, the manifest and the paths to hash.
set -u
list=$2
manifest=$3
shift 3
. /etc/os-release
echo "OS $PRETTY_NAME"
echo "SYSTEM ${ID:-unknown} ${VERSION_ID:-0}"
echo "ARCH $(uname -m)"
echo "TIME $(date -u +%s)"
if [ -d /run/systemd/system ]; then echo "SYSTEMD yes"; fi
echo "BBR $(cat /proc/sys/net/ipv4/tcp_congestion_control 2> /dev/null)"
for unit in hopium-node-xray hopium-node-gate; do
    echo "UNIT $unit.service $(systemctl is-active $unit.service 2> /dev/null) $(systemctl show $unit.service -p MainPID --value 2> /dev/null)"
done
{
    printf '%s\n' "$@"
    [ ! -f "$manifest" ] || cut -d' ' -f3- "$manifest"
} | sort -u | while read -r path; do
    if [ -f "$path" ]; then
        echo "FILE $(sha256sum < "$path" | cut -d' ' -f1) $path"
    else
        echo "FILE - $path"
    fi
done
[ ! -f "$list" ] || echo "LIST $(base64 -w0 < "$list")"
[ ! -f "${list%/*}/description.yaml" ] || echo "DESCRIPTION $(gzip -c "${list%/*}/description.yaml" | base64 -w0)"
[ ! -f /run/hopium-node/taken.json ] || echo "TAKEN $(base64 -w0 < /run/hopium-node/taken.json)"
if command -v ufw > /dev/null && ufw status | grep -q '^Status: active'; then
    echo "FIREWALL ufw"
    ufw status | awk '$2 == "ALLOW" || $2 == "LIMIT" {print "OPEN", $1}'
elif command -v firewall-cmd > /dev/null && firewall-cmd --state > /dev/null 2>&1; then
    echo "FIREWALL firewalld"
    for port in $(firewall-cmd --list-ports); do echo "OPEN $port"; done
    for service in $(firewall-cmd --list-services); do
        for port in $(firewall-cmd --permanent --service="$service" --get-ports); do echo "OPEN $port"; done
    done
fi
ss -Hltnp | awk '{n = split($4, a, ":"); print "LISTEN tcp", a[n], $4, $6}'
ss -Hlunp | awk '{n = split($4, a, ":"); print "LISTEN udp", a[n], $4, $6}'
true
