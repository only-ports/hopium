#!/bin/bash
# Runs on a node as root: apply.sh <stage dir>. The stage holds
#   files/   new content under its absolute path
#   want     "<sha256> <mode> <path>" of every file, the new manifest
#   had      "<sha256 or -> <path>" of the state the plan was made for
#   ports    "<tcp|udp> <port>" that must be open afterwards
#   restart  units to restart, one per line
# On the way it says "STEP <code> <detail>".
# Either everything is applied or the previous state comes back. The last line says what has happened:
# "RESULT <code> <detail>".
set -euo pipefail
umask 077
# A lost SSH connection does not stop it halfway.
trap '' HUP PIPE
stage=$1
etc=/etc/hopium-node
lib=/usr/local/lib/hopium-node
run=/run/hopium-node
state=/var/lib/hopium-node
manifest=$etc/manifest
user=hopium-node
xray_unit=hopium-node-xray.service
gate_unit=hopium-node-gate.service
units=("$xray_unit" "$gate_unit")

result() { echo "RESULT $*" || true; }
step() { echo "STEP $*" || true; }
sha() { if [ -f "$1" ]; then sha256sum < "$1" | cut -d' ' -f1; else echo -; fi; }
restarts() { grep -qx "$1" "$stage/restart"; }

# The stage holds keys.
try=
trap 'rm -rf "$stage" "$try"' EXIT
exec 9> /run/hopium-node.lock
flock -n 9 || { result busy; exit 3; }

while read -r hash path; do
    [ "$(sha "$path")" = "$hash" ] || { result changed "$path"; exit 3; }
done < "$stage/had"
while read -r hash _ path; do
    new=$stage/files$path
    [ -f "$new" ] || new=$path
    [ "$(sha "$new")" = "$hash" ] || { result damaged "$path"; exit 3; }
done < "$stage/want"

pick() { if [ -f "$stage/files$1" ]; then echo "$stage/files$1"; else echo "$1"; fi; }
# Next to the place where they will live: /tmp often forbids running programs.
install -d -m 755 /usr/local/lib
try=$(mktemp -d /usr/local/lib/hopium-node-try.XXXXXX)
refused() { result refused "$1: $(tail -n 1 "$stage/test.log")"; exit 4; }
if [ -s "$stage/want" ]; then
    step check
    for program in xray hopium-gate; do
        cp "$(pick $lib/$program)" "$try/$program"
        chmod 700 "$try/$program"
    done
    for list in geosite.dat geoip.dat; do
        ! grep -q " $lib/$list\$" "$stage/want" || ln -s "$(pick $lib/$list)" "$try/$list"
    done
    "$try/xray" run -test -config "$(pick $etc/xray.json)" > "$stage/test.log" 2>&1 || refused Xray
    "$try/hopium-gate" check -config "$(pick $etc/gate.json)" > "$stage/test.log" 2>&1 || refused gate
fi

if [ -s "$stage/want" ]; then step files; else step remove; fi
backup=$stage/backup.tar
existing=()
while read -r _ path; do
    [ ! -f "$path" ] || existing+=("${path#/}")
done < "$stage/had"
[ ! -f "$manifest" ] || existing+=("${manifest#/}")
tar -C / -cf "$backup" --files-from /dev/null
[ ${#existing[@]} -eq 0 ] || tar -C / -rf "$backup" "${existing[@]}"
was_active=()
for unit in "${units[@]}"; do
    ! systemctl is-active -q "$unit" || was_active+=("$unit")
done
had_user=1
id "$user" > /dev/null 2>&1 || had_user=

remove_files() {
    while read -r _ path; do rm -f "$path"; done < "$stage/had"
    while read -r _ _ path; do rm -f "$path"; done < "$stage/want"
    rm -f "$manifest"
}
remove_user() {
    rm -rf "$run" "$state"
    rmdir "$etc" "$lib" 2> /dev/null
    userdel "$user" 2> /dev/null
}

# The gate writes which config it uses.
wait_gate() {
    local hash
    hash=$(sha "$etc/gate.json")
    for _ in $(seq 50); do
        [ "$(cat "$run/gate.state" 2> /dev/null)" != "$hash" ] || return 0
        sleep 0.1
    done
    return 1
}
# A gate that has just started has read its config already.
people() {
    { restarts "$gate_unit" || systemctl reload "$gate_unit"; } && wait_gate && "$lib/hopium-gate" sync
}
listening() {
    local flag=-Hltn
    [ "$1" = tcp ] || flag=-Hlun
    [ -n "$(ss $flag "sport = :$2")" ]
}

# What the services themselves say about it, without the long way through their parts.
complaint() {
    local text
    text=$(journalctl -u "$xray_unit" -u "$gate_unit" -n 30 --no-pager -o cat 2> /dev/null | grep -iE 'failed to|error|refused|denied' | grep -v 'Failed with result' | tail -n 1)
    echo "${text##* > }"
}

why=
rollback() {
    trap - ERR
    set +e
    step back
    [ -n "$why" ] || why=$(complaint)
    if [ ! -s "$stage/restart" ] && [ ${#was_active[@]} -eq ${#units[@]} ]; then
        remove_files
        tar -C / -xpf "$backup"
        people
    else
        for unit in "${units[@]}"; do systemctl disable --now "$unit" 2> /dev/null; done
        remove_files
        tar -C / -xpf "$backup"
        systemctl daemon-reload
        systemctl reset-failed "${units[@]}" 2> /dev/null
        for unit in "${was_active[@]}"; do systemctl enable -q --now "$unit"; done
    fi
    [ -n "$had_user" ] || remove_user
    result returned "$why"
    exit 5
}
trap rollback ERR

if [ ! -s "$stage/want" ]; then
    for unit in "${units[@]}"; do systemctl disable --now "$unit" 2> /dev/null || true; done
    trap - ERR
    set +e
    remove_files
    systemctl daemon-reload
    systemctl reset-failed "${units[@]}" 2> /dev/null
    remove_user
    result removed
    exit 0
fi

[ -n "$had_user" ] || useradd --system --no-create-home --home-dir / --shell /usr/sbin/nologin "$user"
install -d -m 755 "$lib"
install -d -m 750 -g "$user" "$etc"
declare -A keep
while read -r _ mode path; do
    keep[$path]=1
    [ -f "$stage/files$path" ] || continue
    # What the services read belongs to their group, the rest is for root.
    group=root
    [ "$mode" != 640 ] || group=$user
    install -D -m "$mode" -g "$group" "$stage/files$path" "$path.new"
    mv "$path.new" "$path"
done < "$stage/want"
while read -r _ path; do
    [ -n "${keep[$path]:-}" ] || rm -f "$path"
done < "$stage/had"
install -m 600 "$stage/want" "$manifest"

if [ -s "$stage/restart" ]; then
    step restart
    systemctl daemon-reload
    ! restarts "$gate_unit" || rm -f "$run/gate.state"
    for unit in "${units[@]}"; do
        ! restarts "$unit" || { systemctl enable -q "$unit"; systemctl restart "$unit"; }
    done
fi
step ports "$(awk '{printf "%s%s/%s", comma, $2, $1; comma = ", "}' "$stage/ports")"
ready=0
for _ in $(seq 20); do
    ready=1
    while read -r proto port; do listening "$proto" "$port" || { ready=0; missing="$port/$proto"; }; done < "$stage/ports"
    [ -S "$run/api.sock" ] || { ready=0; missing="the control socket of Xray"; }
    [ $ready = 0 ] || break
    sleep 0.5
done
[ $ready = 1 ] || { why="Nothing listens on $missing. $(complaint)"; false; }
step people
people || false # a failure inside a function would end the script without the way back
for unit in "${units[@]}"; do systemctl is-active -q "$unit"; done
trap - ERR
result applied
