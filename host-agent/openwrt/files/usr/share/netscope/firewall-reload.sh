#!/bin/sh

# firewall4 executes compatible script includes after a successful start/reload.
# Signal the agent; it will inspect the live fw4 layout before restoring its own table.
[ -x /etc/init.d/netscope-agent ] || exit 0
/etc/init.d/netscope-agent reload
exit 0
