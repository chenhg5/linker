#!/bin/sh
# Installs the OpenWrt package in the official OpenWrt image, booted with
# procd (/sbin/init) and no network, and checks the service end to end:
#
#   sh scripts/openwrt-package-test.sh dist/linker_<v>_openwrt_amd64.ipk   (opkg, OpenWrt 24.10)
#   sh scripts/openwrt-package-test.sh dist/linker_<v>_openwrt_amd64.apk   (apk, OpenWrt 25.12)
#
# Needs Docker. The package must be built with OPENWRT_DEPENDS=libc: the
# container uses the host's kernel and has no kernel module packages.
# OPENWRT_IMAGE overrides the image picked for the package type.
# OPENWRT_WRONG_ARCH_PKG (or OPENWRT_WRONG_ARCH_IPK), a package of the same
# type (in the same folder) whose binary cannot run here, checks that
# postinst refuses it.
# Prints PASS/FAIL per check and "RESULT pass=N fail=M"; exits 1 on a FAIL.
set -u
PKG=${1:?usage: scripts/openwrt-package-test.sh <ipk or apk>}
WRONG=${OPENWRT_WRONG_ARCH_PKG:-${OPENWRT_WRONG_ARCH_IPK:-}}
case "$PKG" in
*.ipk)
	IMAGE=${OPENWRT_IMAGE:-openwrt/rootfs:x86-64-24.10.4}
	PM=opkg
	INSTALL="opkg install"
	REMOVE="opkg remove linker"
	HINT="opkg remove linker" ;;
*.apk)
	# Local packages are unsigned: --allow-untrusted, as for any package
	# not from OpenWrt's feeds. No network here: no feed index updates.
	IMAGE=${OPENWRT_IMAGE:-openwrt/rootfs:x86-64-25.12.6}
	PM=apk
	INSTALL="apk add --no-network --allow-untrusted"
	REMOVE="apk del --no-network linker"
	HINT="apk del linker" ;;
*) echo "not an .ipk or .apk: $PKG" >&2; exit 2 ;;
esac
NAME=linker-openwrt-test-$$
[ -f "$PKG" ] || { echo "no package at $PKG" >&2; exit 2; }
command -v docker > /dev/null || { echo "needs docker" >&2; exit 2; }
DIR=$(cd "$(dirname "$PKG")" && pwd)
echo "# $PM: $(basename "$PKG") in $IMAGE"
trap 'docker rm -f "$NAME" > /dev/null 2>&1' EXIT
docker run -d --name "$NAME" --privileged --network none -v "$DIR:/dist:ro" "$IMAGE" /sbin/init > /dev/null || exit 2
sleep 6
X() { docker exec "$NAME" sh -c "$1"; }
pass=0; fail=0
ok()  { echo "PASS $1"; pass=$((pass+1)); }
bad() { echo "FAIL $1"; fail=$((fail+1)); }
running() { X 'linker --home /etc/linker --json status 2>/dev/null' | grep -q '"running": true'; }

X 'pidof procd > /dev/null' || { echo "procd did not start" >&2; exit 2; }
X "$INSTALL /dist/$(basename "$PKG")" > /dev/null 2>&1 && ok "$PM install" || bad "$PM install"
sleep 5
X '/etc/init.d/linker enabled' && ok "service enabled at boot" || bad "not enabled"
X '/etc/init.d/linker running' && ok "service running under procd" || bad "not running"
X 'ls -ld /etc/linker | grep -q "^drwx------"' && ok "/etc/linker is private (700)" || bad "/etc/linker mode"
X 'tr "\0" "\n" < /proc/$(pidof linker)/environ | grep -q "^GOMEMLIMIT=[0-9]*MiB$"' && ok "GOMEMLIMIT set from the RAM" || bad "no GOMEMLIMIT"
# No network here: a profile that needs no downloads.
X 'printf "mode: rule\nlisten: 127.0.0.1:7890\ndns: {direct: [system], remote: []}\nrules:\n  - MATCH,DIRECT\n" > /etc/linker/profile.yaml; /etc/init.d/linker restart'
sleep 5
running && ok "after restart the core runs" || bad "core not running after restart"
X 'tr "\0" " " < /proc/$(pidof linker)/cmdline | grep -q -- "--web-addr br-lan:9099"' && ok "web page on the lan network's device by default (br-lan:9099)" || bad "web not on br-lan by default"
# No br-lan in this container: the page on loopback instead.
X 'printf "openwrt-test-pw\n" | linker web password > /dev/null; ls -l /etc/linker/web-password | grep -q "^-rw-------"' && ok "linker web password (no --home): stored in /etc/linker, private (600)" || bad "web password file"
X 'uci set linker.main.lan_dns=1; uci set linker.main.web=127.0.0.1:9099; uci commit linker; /etc/init.d/linker restart'
sleep 5
X 'wget -q -O - http://127.0.0.1:9099/login' | grep -q '<title>Linker</title>' && ok "web: sign-in page served" || bad "web: no sign-in page"
X 'wget -q -O - http://127.0.0.1:9099/v1/web/state' | grep -q '"password_set":true' && ok "web: the daemon sees the password" || bad "web: password not seen"
X 'wget -q -O /dev/null http://127.0.0.1:9099/v1/status' && bad "web: API answered without signing in" || ok "web: API refuses a browser that has not signed in"
X 'wget -q -O - --header="Content-Type: application/json" --post-data="{\"password\":\"nope\"}" http://127.0.0.1:9099/v1/web/login' && bad "web: wrong password accepted" || ok "web: wrong password refused"
X 'wget -q -O - --header="Content-Type: application/json" --post-data="{\"password\":\"openwrt-test-pw\"}" http://127.0.0.1:9099/v1/web/login' | grep -q '"signed_in":true' && ok "web: right password signs in" || bad "web: right password refused"
# LuCI's Services > Linker: the menu, its ACL, the view, and the rpcd plugin
# that makes a one-time sign-in link (this image has rpcd, not LuCI).
X '[ "$(jsonfilter -i /usr/share/luci/menu.d/luci-app-linker.json -e "@[\"admin/services/linker\"].action.path")" = linker ] && [ -s /www/luci-static/resources/view/linker.js ]' && ok "luci: Services > Linker menu entry and view" || bad "luci: no menu entry or view"
X '[ "$(jsonfilter -i /usr/share/rpcd/acl.d/luci-app-linker.json -e "@[\"luci-app-linker\"].write.ubus[\"luci.linker\"][0]")" = login_link ] && [ -x /usr/libexec/rpcd/luci.linker ]' && ok "luci: ACL and rpcd plugin" || bad "luci: no ACL or rpcd plugin"
code=$(X 'ubus call luci.linker login_link' | sed -n 's/.*"code": "\([0-9a-f]*\)".*/\1/p')
X 'ubus call luci.linker login_link' | grep -q '"port": "9099"' && ok "luci: the plugin gives the web port" || bad "luci: no web port"
[ ${#code} = 64 ] && ok "luci: the plugin makes a sign-in code" || bad "luci: no sign-in code"
X "wget -q -O - --header='Content-Type: application/json' --post-data='{\"code\":\"$code\"}' http://127.0.0.1:9099/v1/web/login" | grep -q '"signed_in":true' && ok "web: the sign-in link signs in" || bad "web: sign-in link refused"
X "wget -q -O - --header='Content-Type: application/json' --post-data='{\"code\":\"$code\"}' http://127.0.0.1:9099/v1/web/login" && bad "web: a sign-in link worked twice" || ok "web: a sign-in link works once"
X 'wget -q -O - --header="Content-Type: application/json" --post-data="{}" http://127.0.0.1:9099/v1/web/login-link' && bad "web: the LAN address made a sign-in link" || ok "web: the LAN address cannot make sign-in links"
X 'uci set linker.main.web=off; ubus call luci.linker login_link; uci revert linker' | grep -q '"error": "web_off"' && ok "luci: web page off is reported" || bad "luci: web off not reported"
X 'grep -q "^server=127.0.0.1#1053$" /tmp/dnsmasq*.d/linker.conf' && ok "lan_dns: dnsmasq forwards to Linker" || bad "no dnsmasq drop-in"
X '/etc/init.d/dnsmasq running' && ok "dnsmasq still runs" || bad "dnsmasq stopped"
X 'linker --home /etc/linker --json update check --force' | grep -q '"disabled": "this Linker is updated by its package manager"' && ok "no update checks: $PM updates this Linker" || bad "update checks not off"
# sysupgrade keeps the changed UCI settings (listed as the package's
# conffiles: opkg's status, or apk's /lib/apk/packages/linker.conffiles_static)
# and Linker's data (/lib/upgrade/keep.d/linker).
X 'sysupgrade -l | grep -qx /etc/config/linker && sysupgrade -l | grep -qx /etc/linker/profile.yaml' && ok "sysupgrade keeps /etc/config/linker and /etc/linker" || bad "sysupgrade would drop the settings or data"
# The daemon dies: dnsmasq goes back to its usual upstream at once (procd
# restarts the daemon after 5 seconds, and then the forwarding is back).
X 'kill -9 $(pidof linker)'
sleep 2
X 'ls /tmp/dnsmasq*.d/linker.conf > /dev/null 2>&1' && bad "dnsmasq still forwards to a dead Linker" || ok "daemon gone: dnsmasq forwarding removed"
X '/etc/init.d/dnsmasq running' && ok "dnsmasq runs on its own upstream" || bad "dnsmasq stopped"
sleep 8
running && ok "kill -9: procd restarts the daemon and the core runs again" || bad "core not back after kill -9"
X 'grep -q "^server=127.0.0.1#1053$" /tmp/dnsmasq*.d/linker.conf' && ok "daemon back: dnsmasq forwards to Linker again" || bad "forwarding not back"
X '/etc/init.d/linker stop'
sleep 2
X 'pidof linker > /dev/null' && bad "daemon still running after stop" || ok "stop: no daemon left"
X 'ls /tmp/dnsmasq*.d/linker.conf > /dev/null 2>&1' && bad "dnsmasq drop-in left after stop" || ok "stop: dnsmasq forwarding removed"
X '/etc/init.d/linker start'
sleep 5
running && ok "start again: the core runs" || bad "core not running after start"
X "$REMOVE" > /dev/null 2>&1
X '[ ! -e /usr/bin/linker ] && [ ! -e /etc/init.d/linker ] && ! ls /etc/rc.d | grep -q linker' && ok "$PM remove: files and boot links gone" || bad "files left after remove"
X '[ ! -e /usr/share/luci/menu.d/luci-app-linker.json ] && [ ! -e /usr/libexec/rpcd/luci.linker ] && ! ubus list luci.linker > /dev/null 2>&1' && ok "$PM remove: LuCI entry and rpcd plugin gone" || bad "LuCI files left after remove"
# The prerm stop can return before the daemon has exited: give it up to 10s.
X 'i=0; while pidof linker > /dev/null && [ $i -lt 10 ]; do sleep 1; i=$((i+1)); done; pidof linker > /dev/null' && bad "daemon still running after remove" || ok "$PM remove: daemon stopped"

# A package for another CPU: the manager takes it ("Architecture: all" /
# "noarch"), postinst finds the binary cannot run and fails the install
# with what to get instead.
if [ -n "$WRONG" ]; then
	out=$(X "$INSTALL /dist/$(basename "$WRONG") 2>&1")
	echo "$out" | grep -q "this package is for .* CPUs and cannot run on this device (x86_64)" && ok "wrong CPU: postinst says which package to get" || { bad "wrong CPU not reported"; echo "$out"; }
	echo "$out" | grep -q "remove it ($HINT)" && ok "wrong CPU: says how to remove it with $PM" || bad "wrong CPU: no $PM remove hint"
	X '/etc/init.d/linker enabled' && bad "wrong CPU: service enabled anyway" || ok "wrong CPU: service not enabled"
	X "$REMOVE" > /dev/null 2>&1
fi

echo "RESULT pass=$pass fail=$fail"
[ "$fail" = 0 ] || exit 1
