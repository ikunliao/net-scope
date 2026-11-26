#!/bin/sh
set -eu

SOURCE_DIR=${1:-.}
mkdir -p /usr/sbin /etc/init.d /etc/config /etc/netscope /usr/share/netscope
cp "$SOURCE_DIR/bin/netscope-agent" /usr/sbin/netscope-agent
cp "$SOURCE_DIR/openwrt/files/etc/init.d/netscope-agent" /etc/init.d/netscope-agent
cp "$SOURCE_DIR/openwrt/files/usr/share/netscope/firewall-reload.sh" /usr/share/netscope/firewall-reload.sh
[ -f /etc/config/netscope-agent ] || cp "$SOURCE_DIR/openwrt/files/etc/config/netscope-agent" /etc/config/netscope-agent
chmod 0755 /usr/sbin/netscope-agent /etc/init.d/netscope-agent /usr/share/netscope/firewall-reload.sh
chmod 0600 /etc/config/netscope-agent
uci -q batch <<'UCI'
set firewall.netscope_agent=include
set firewall.netscope_agent.enabled='1'
set firewall.netscope_agent.type='script'
set firewall.netscope_agent.path='/usr/share/netscope/firewall-reload.sh'
set firewall.netscope_agent.fw4_compatible='1'
commit firewall
UCI
/etc/init.d/netscope-agent enable
/etc/init.d/netscope-agent restart
