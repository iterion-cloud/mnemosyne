#!/usr/bin/env bash
# Stage the distribution's tc and its loader for a read-only test mount.
# This script does not invoke tc or change the host's network.
set -euo pipefail
[[ $(uname -sm) == 'Linux x86_64' && -x /usr/sbin/tc ]]
dir=$(mktemp -d)
umask 022
cp -L /usr/sbin/tc "$dir/"
ldd /usr/sbin/tc |
    awk '$3 ~ "^/lib/" {print $3} $1 ~ "^/lib64/" {print $1}' |
    while IFS= read -r lib; do
        cp -L "$lib" "$dir/"
    done
test -x "$dir/ld-linux-x86-64.so.2"
cat > "$dir/pilot-tc" <<'EOF'
#!/bin/sh
exec /netem/ld-linux-x86-64.so.2 --library-path /netem /netem/tc "$@"
EOF
chmod 755 "$dir/pilot-tc"
# Optional local HAProxy from the distribution. No system configuration or
# service files are mounted. The test only supplies a private TCP config.
if [[ -n ${PILOT_HAPROXY:-} ]]; then
    test -x "$PILOT_HAPROXY"
    cp -L "$PILOT_HAPROXY" "$dir/haproxy.bin"
    ldd "$PILOT_HAPROXY" |
        awk '/not found/ {exit 1} $3 ~ "^/(usr/)?lib/" {print $3}' |
        while IFS= read -r lib; do
            cp -L "$lib" "$dir/"
        done
    cat > "$dir/haproxy" <<'EOF'
#!/bin/sh
exec /netem/ld-linux-x86-64.so.2 --library-path /netem /netem/haproxy.bin "$@"
EOF
    chmod 755 "$dir/haproxy"
fi
# The container drops DAC_OVERRIDE. Allow traversal of this tool-only mount.
chmod 711 "$dir"
printf '%s\n' "$dir"
