# Runs on a node as root and turns BBR on, now and after a restart. The last line is the way that is on now.
set -eu
modprobe tcp_bbr 2> /dev/null || true
if grep -qw bbr /proc/sys/net/ipv4/tcp_available_congestion_control; then
    printf 'net.core.default_qdisc=fq\nnet.ipv4.tcp_congestion_control=bbr\n' > /etc/sysctl.d/90-bbr.conf
    sysctl -q -e -p /etc/sysctl.d/90-bbr.conf > /dev/null
fi
cat /proc/sys/net/ipv4/tcp_congestion_control
