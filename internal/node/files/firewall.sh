# Runs on a node as root and lets ports through its firewall. Arguments: this name and ports like 443/tcp.
set -eu
shift
if command -v ufw > /dev/null && ufw status | grep -q '^Status: active'; then
    for port in "$@"; do ufw allow "$port" comment Hopium > /dev/null; done
elif command -v firewall-cmd > /dev/null && firewall-cmd --state > /dev/null 2>&1; then
    for port in "$@"; do
        firewall-cmd -q --permanent --add-port="$port"
        firewall-cmd -q --add-port="$port"
    done
fi
